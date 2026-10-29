package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"projectzero.local/zero/core/agents"
	"projectzero.local/zero/core/runtime"
)

// heldText is held by the Airlock (an email address), so agent.prompt appends
// one hold event without needing a running agent.
const heldText = "please mail ops@example.com the report"

type agentEnv struct {
	r      *runtime.Runtime
	hub    *agents.Hub
	socket string
	client *http.Client
	server *http.Server
}

// agentServer serves the socket with a hub whose only adapter is never
// started: every test path stays on the hub's no-agent operations.
func agentServer(t *testing.T, withHub bool) *agentEnv {
	t.Helper()
	if !withHub {
		return agentServerWith(t, nil)
	}
	return agentServerWith(t, &agents.Config{Adapters: map[string]agents.AdapterConfig{"fake": {Command: "/nonexistent/fake-agent"}},
		Routes: map[string]agents.Route{"code": {Adapter: "fake"}}})
}

// agentServerWith serves the socket with a hub over cfg, or without a hub when cfg is nil.
func agentServerWith(t *testing.T, cfg *agents.Config) *agentEnv {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "zero-agents-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	r, err := runtime.Open(filepath.Join(dir, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err = os.Mkdir(filepath.Join(dir, ".git"), 0700); err != nil { // a registered project must be a checkout
		t.Fatal(err)
	}
	if _, err = r.Execute(ctx, "owner", runtime.Request{ID: "project", Op: "projects.add", Body: json.RawMessage(fmt.Sprintf(`{"id":"p1","name":"p1","path":%q}`, dir))}); err != nil {
		t.Fatal(err)
	}
	var hub *agents.Hub
	if cfg != nil {
		lim := agents.DefaultLimits
		lim.FlushEvery = 20 * time.Millisecond
		hub = agents.NewHub(r.DB(), lim, *cfg, r, time.Now, nil)
		if err = hub.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { hub.Close() }) // before r.Close
	}
	socket := filepath.Join(dir, "zero.sock")
	server, err := ServeUnix(ctx, r, hub, socket, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	client := &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}}}
	t.Cleanup(client.CloseIdleConnections)
	return &agentEnv{r: r, hub: hub, socket: socket, client: client, server: server}
}

// post sends raw bytes to path and returns the status and decoded JSON body.
func (e *agentEnv) post(t *testing.T, path string, body []byte) (int, map[string]any) {
	t.Helper()
	res, err := e.client.Post("http://zero"+path, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err = json.Unmarshal(data, &out); err != nil {
		t.Fatalf("%d %s: %v", res.StatusCode, data, err)
	}
	return res.StatusCode, out
}

func (e *agentEnv) command(t *testing.T, id, op string, body any) (int, map[string]any) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := json.Marshal(map[string]any{"id": id, "op": op, "body": json.RawMessage(b)})
	return e.post(t, "/v0.1/agents/commands", req)
}

// must runs a command that has to succeed and returns its data object.
func (e *agentEnv) must(t *testing.T, id, op string, body any) map[string]any {
	t.Helper()
	code, out := e.command(t, id, op, body)
	if code != 200 || out["status"] != "SUCCEEDED" || out["version"] != "0.1" || out["id"] != id {
		t.Fatalf("%s: %d %v", op, code, out)
	}
	data, _ := out["data"].(map[string]any)
	return data
}

func (e *agentEnv) newSession(t *testing.T, id string) string {
	t.Helper()
	s, _ := e.must(t, id, "agent.session.new", map[string]any{"project": "p1"})["session"].(string)
	if s == "" {
		t.Fatal("no session id")
	}
	return s
}

// readSSE returns the next frame's event name and data, skipping comments.
func readSSE(t *testing.T, reader *bufio.Reader) (string, string) {
	t.Helper()
	name, data := "", ""
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "" && name == "" && data == "":
			continue // after a comment
		case line == "":
			return name, data
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		}
	}
}

func TestAgentsCommandIdempotentReplay(t *testing.T) {
	e := agentServer(t, true)
	first := e.newSession(t, "new-1")
	if again := e.newSession(t, "new-1"); again != first {
		t.Fatalf("replay created %s, want %s", again, first)
	}
	sessions, _, err := e.hub.Sessions(context.Background(), "", 10, "")
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions %v %v", sessions, err)
	}
	code, out := e.command(t, "new-1", "agent.session.new", map[string]any{"project": "p1", "cwd": filepath.Dir(e.socket)})
	if code != 400 || !strings.HasPrefix(fmt.Sprint(out["error"]), "CONFLICT:") {
		t.Fatalf("reused id: %d %v", code, out)
	}
	// Failures are not recorded: the same id may run again once valid.
	code, out = e.command(t, "bad-1", "agent.session.rename", map[string]any{"session": "missing"})
	if code != 400 || !strings.HasPrefix(fmt.Sprint(out["error"]), "VALIDATION:") {
		t.Fatalf("rename missing: %d %v", code, out)
	}
	e.must(t, "bad-1", "agent.session.rename", map[string]any{"session": first, "title": "t"})
	for path, key := range map[string]string{"/v0.1/agents": "agents", "/v0.1/agents/sessions?project=p1&limit=5": "sessions"} {
		res, err := e.client.Get("http://zero" + path)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]json.RawMessage
		err = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || !strings.Contains(string(out[key]), first+`"`) && key == "sessions" || !strings.Contains(string(out[key]), `"fake"`) && key == "agents" {
			t.Fatalf("%s: %d %s %v", path, res.StatusCode, out[key], err)
		}
	}
	code, out = e.command(t, "other-1", "session.start", map[string]any{"project": "Zero"})
	if code != 400 || !strings.HasPrefix(fmt.Sprint(out["error"]), "VALIDATION: unknown op") {
		t.Fatalf("non-agent op: %d %v", code, out)
	}
}

func TestAgentsCommandBodyLimit(t *testing.T) {
	e := agentServer(t, true)
	id := e.newSession(t, "new")
	// Larger than /v0.1/commands and Execute allow: the agent route takes it.
	big := heldText + " " + strings.Repeat("x", 200<<10)
	if data := e.must(t, "big", "agent.prompt", map[string]any{"session": id, "text": big}); data["state"] != "held" {
		t.Fatalf("big prompt: %v", data)
	}
	prefix := []byte(`{"id":"huge","op":"agent.prompt","body":{"session":"` + id + `","text":"`)
	body := make([]byte, 64<<20+1)
	copy(body, prefix)
	for i := len(prefix); i < len(body); i++ {
		body[i] = 'x'
	}
	code, out := e.post(t, "/v0.1/agents/commands", body)
	if code != 413 && !strings.HasPrefix(fmt.Sprint(out["error"]), "VALIDATION:") {
		t.Fatalf("oversized body: %d %v", code, out)
	}
}

func TestAgentsCommandStrictBody(t *testing.T) {
	e := agentServer(t, true)
	for _, body := range []string{
		`{"id":"a","op":"agent.session.new","body":{"project":"p1"},"extra":1}`,
		`{"id":"a","op":"agent.session.new","body":{"project":"p1"},"dry_run":true}`,
		`{"id":"a","op":"agent.session.new","body":{"project":"p1","bogus":true}}`,
		`{"id":"a","op":"agent.session.new","body":{"project":"p1"}} {}`,
	} {
		code, out := e.post(t, "/v0.1/agents/commands", []byte(body))
		if code != 400 || !strings.HasPrefix(fmt.Sprint(out["error"]), "VALIDATION:") {
			t.Fatalf("%s: %d %v", body, code, out)
		}
	}
	if sessions, _, _ := e.hub.Sessions(context.Background(), "", 10, ""); len(sessions) != 0 {
		t.Fatalf("rejected bodies created %d sessions", len(sessions))
	}
}

func TestStreamResumeNoGapNoDup(t *testing.T) {
	e := agentServer(t, true)
	id := e.newSession(t, "new")
	hold := func(n int) error {
		b, _ := json.Marshal(map[string]any{"id": fmt.Sprintf("p%d", n), "op": "agent.prompt", "body": map[string]any{"session": id, "text": heldText}})
		res, err := e.client.Post("http://zero/v0.1/agents/commands", "application/json", bytes.NewReader(b))
		if err != nil {
			return err
		}
		defer res.Body.Close()
		var out struct{ Data struct{ State string } }
		if err = json.NewDecoder(res.Body).Decode(&out); err != nil || out.Data.State != "held" {
			return fmt.Errorf("prompt %d: %d %+v %v", n, res.StatusCode, out, err)
		}
		return nil
	}
	for n := range 10 {
		if err := hold(n); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		evs, err := e.hub.Events(context.Background(), agents.SessionID(id), 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(evs) == 10 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d events flushed", len(evs))
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Appends race the handler's stored-row paging; flushes (20 ms) land
	// between some appends and not others.
	errs := make(chan error, 1)
	go func() {
		for i := range 10 {
			if err := hold(10 + i); err != nil {
				errs <- err
				return
			}
			if i%3 == 0 {
				time.Sleep(30 * time.Millisecond)
			}
		}
		errs <- nil
	}()
	_, response := cockpitGET(t, e.socket, "/v0.1/agents/sessions/"+id+"/stream?after=4")
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%v", response)
	}
	reader := bufio.NewReader(response.Body)
	var seqs []int64
	for len(seqs) == 0 || seqs[len(seqs)-1] < 20 {
		name, data := readSSE(t, reader)
		if name != "agent" {
			t.Fatalf("frame %q %s", name, data)
		}
		var ev agents.Event
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.Session != agents.SessionID(id) || ev.Kind != agents.KindHold {
			t.Fatalf("event %+v", ev)
		}
		seqs = append(seqs, ev.Seq)
	}
	for i, s := range seqs {
		if s != int64(i+5) {
			t.Fatalf("seqs %v", seqs)
		}
	}
	if len(seqs) != 16 {
		t.Fatalf("seqs %v", seqs)
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	// The paged endpoint agrees with the stream.
	res, err := e.client.Get("http://zero/v0.1/agents/sessions/" + id + "/events?after=4&limit=3")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var page struct {
		Version string         `json:"version"`
		Events  []agents.Event `json:"events"`
	}
	if err = json.NewDecoder(res.Body).Decode(&page); err != nil || page.Version != "0.1" || len(page.Events) != 3 || page.Events[0].Seq != 5 || page.Events[2].Seq != 7 {
		t.Fatalf("page %+v %v", page, err)
	}
}

func TestListStreamEmitsStatusChanges(t *testing.T) {
	e := agentServer(t, true)
	conn, response := cockpitGET(t, e.socket, "/v0.1/agents/stream")
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%v", response)
	}
	reader := bufio.NewReader(response.Body)
	id := e.newSession(t, "new")
	next := func() agents.SessionRecord {
		t.Helper()
		name, data := readSSE(t, reader)
		var r agents.SessionRecord
		if err := json.Unmarshal([]byte(data), &r); name != "session" || err != nil {
			t.Fatalf("frame %q %s %v", name, data, err)
		}
		return r
	}
	if r := next(); string(r.ID) != id || r.Status != "idle" || r.Project != "p1" {
		t.Fatalf("created %+v", r)
	}
	e.must(t, "rename", "agent.session.rename", map[string]any{"session": id, "title": "Renamed"})
	if r := next(); string(r.ID) != id || r.Title != "Renamed" || r.Status != "idle" {
		t.Fatalf("renamed %+v", r)
	}
	conn.Close()
}

func TestAgentsRoutesUnavailableWithoutHub(t *testing.T) {
	e := agentServer(t, false)
	for _, path := range []string{"/v0.1/agents", "/v0.1/agents/sessions", "/v0.1/agents/sessions/x/events",
		"/v0.1/agents/sessions/x/stream", "/v0.1/agents/stream"} {
		res, err := e.client.Get("http://zero" + path)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 503 || strings.TrimSpace(string(data)) != `{"error":"UNAVAILABLE: agents disabled"}` {
			t.Fatalf("%s: %d %s", path, res.StatusCode, data)
		}
	}
	code, out := e.post(t, "/v0.1/agents/commands", []byte(`{"id":"a","op":"agent.session.new","body":{}}`))
	if code != 503 || out["error"] != "UNAVAILABLE: agents disabled" {
		t.Fatalf("commands: %d %v", code, out)
	}
}

// TestStreamEventsMergesPagesAndLive drives the merge deterministically: live
// already holds rows the pages also return (committed between Subscribe and
// the read), the backfill spans several full pages, and a closed live channel
// ends the stream.
func TestStreamEventsMergesPagesAndLive(t *testing.T) {
	const stored = 7 + agentPageMax*2 + 3 // two full pages after seq 7, a short one, then an empty one
	ev := func(seq int64) agents.Event { return agents.Event{Session: "s", Seq: seq, Kind: agents.KindInfo} }
	live := make(chan agents.Event, 16)
	for _, seq := range []int64{stored - 1, stored, stored + 1, stored, stored + 2} {
		live <- ev(seq)
	}
	close(live)
	var pages []int64
	page := func(after int64) ([]agents.Event, error) {
		pages = append(pages, after)
		var out []agents.Event
		for seq := after + 1; seq <= stored && len(out) < agentPageMax; seq++ {
			out = append(out, ev(seq))
		}
		return out, nil
	}
	var got []int64
	send := func(name string, v any) error {
		if name != "agent" {
			t.Fatalf("frame %q", name)
		}
		got = append(got, v.(agents.Event).Seq)
		return nil
	}
	streamEvents(make(chan struct{}), send, page, live, 7)
	if len(got) != stored+2-7 {
		t.Fatalf("got %d frames", len(got))
	}
	for i, seq := range got {
		if seq != int64(8+i) {
			t.Fatalf("frame %d seq %d", i, seq)
		}
	}
	if fmt.Sprint(pages) != fmt.Sprint([]int64{7, 7 + agentPageMax, 7 + 2*agentPageMax, stored}) {
		t.Fatalf("pages after %v", pages)
	}
}

func (e *agentEnv) get(t *testing.T, path string) (int, []byte) {
	t.Helper()
	res, err := e.client.Get("http://zero" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, data
}

func TestAgentsListUsesCamelCase(t *testing.T) {
	e := agentServer(t, true)
	code, data := e.get(t, "/v0.1/agents")
	want := `{"agents":[{"name":"fake","status":"failed","reason":"not installed","capabilities":{"loadSession":false,"image":false,"authMethods":null}}],"version":"0.1"}`
	if code != 200 || strings.TrimSpace(string(data)) != want {
		t.Fatalf("%d %s", code, data)
	}
	id := e.newSession(t, "new")
	code, data = e.get(t, "/v0.1/agents/sessions")
	var page struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if err := json.Unmarshal(data, &page); err != nil || code != 200 || len(page.Sessions) != 1 {
		t.Fatalf("%d %s %v", code, data, err)
	}
	var keys []string
	for k := range page.Sessions[0] {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if fmt.Sprint(keys) != "[adapter agentSessionId bytes created cwd id mode model project status title updated]" || page.Sessions[0]["id"] != id {
		t.Fatalf("session keys %v: %s", keys, data)
	}
}

func TestEventsUnknownSession(t *testing.T) {
	e := agentServer(t, true)
	code, data := e.get(t, "/v0.1/agents/sessions/missing/events")
	if code != 400 || strings.TrimSpace(string(data)) != `{"error":"VALIDATION: unknown session"}` {
		t.Fatalf("%d %s", code, data)
	}
}

func TestStreamUnknownSession(t *testing.T) {
	e := agentServer(t, true)
	code, data := e.get(t, "/v0.1/agents/sessions/missing/stream")
	if code != 400 || strings.TrimSpace(string(data)) != `{"error":"VALIDATION: unknown session"}` {
		t.Fatalf("%d %s", code, data)
	}
}

// Shutdown waits for in-flight commands but must not wait on open streams.
func TestShutdownEndsStreams(t *testing.T) {
	e := agentServer(t, true)
	id := e.newSession(t, "new")
	for _, path := range []string{"/v0.1/agents/stream", "/v0.1/agents/sessions/" + id + "/stream", "/v0.1/cockpit/stream"} {
		if _, res := cockpitGET(t, e.socket, path); res.StatusCode != 200 {
			t.Fatalf("%s: %v", path, res.Status)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := e.server.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

// TestSlowCommandOutlivesServerTimeouts: a command slower than the server's
// read/write timeouts (here an adapter that never answers initialize and exits
// after 1 s) still gets its response.
func TestSlowCommandOutlivesServerTimeouts(t *testing.T) {
	old := serverTimeout
	serverTimeout = 200 * time.Millisecond
	t.Cleanup(func() { serverTimeout = old })
	script := filepath.Join(t.TempDir(), "slow-agent")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	e := agentServerWith(t, &agents.Config{Adapters: map[string]agents.AdapterConfig{"fake": {Command: script}},
		Routes: map[string]agents.Route{"code": {Adapter: "fake"}}})
	s := e.newSession(t, "c1")
	start := time.Now()
	code, out := e.command(t, "c2", "agent.prompt", map[string]any{"session": s, "text": "hi"})
	if code != 400 || !strings.HasPrefix(fmt.Sprint(out["error"]), "VALIDATION: adapter fake unavailable") {
		t.Fatalf("%d %v", code, out)
	}
	// The request context must not end at the read timeout either.
	if d := time.Since(start); d < 900*time.Millisecond {
		t.Fatalf("command ended after %v, before the adapter exited", d)
	}
}

// A page cut short by the store's byte cap is not the end of the backlog.
func TestStreamEventsContinuesAfterShortPage(t *testing.T) {
	page := func(after int64) ([]agents.Event, error) {
		var out []agents.Event
		for seq := after + 1; seq <= 5 && len(out) < 2; seq++ {
			out = append(out, agents.Event{Session: "s", Seq: seq, Kind: agents.KindInfo})
		}
		return out, nil
	}
	live := make(chan agents.Event)
	close(live)
	var got []int64
	streamEvents(make(chan struct{}), func(_ string, v any) error { got = append(got, v.(agents.Event).Seq); return nil }, page, live, 0)
	if fmt.Sprint(got) != "[1 2 3 4 5]" {
		t.Fatalf("got %v", got)
	}
}
