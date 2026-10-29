package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"projectzero.local/zero/core/runtime"
	"projectzero.local/zero/core/storage"
)

type auditRec struct{ Principal, Action, Target, Decision, Correlation string }

type fakeRuntime struct {
	mu       sync.Mutex
	projects []runtime.Project
	grants   []runtime.Grant
	audits   []auditRec
	puts     []runtime.Grant
}

func (f *fakeRuntime) RecordAudit(_ context.Context, principal, action, target, decision, correlation string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.audits = append(f.audits, auditRec{principal, action, target, decision, correlation})
	return nil
}

func (f *fakeRuntime) OwnerGrants(_ context.Context, capability, prefix string) ([]runtime.Grant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []runtime.Grant
	for _, g := range f.grants {
		if g.Capability == capability && strings.HasPrefix(g.Target, prefix) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (f *fakeRuntime) PutOwnerGrant(_ context.Context, capability, target, state, correlation string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := runtime.Grant{Capability: capability, Target: target, State: state, Expires: correlation}
	f.puts = append(f.puts, g)
	f.grants = append(f.grants, g)
	return nil
}

func (f *fakeRuntime) ProjectByID(_ context.Context, id string) (runtime.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.projects {
		if p.ID == id {
			return p, nil
		}
	}
	return runtime.Project{}, errorString("VALIDATION: unknown project")
}

func (f *fakeRuntime) Projects(context.Context) ([]runtime.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]runtime.Project(nil), f.projects...), nil
}

func (f *fakeRuntime) auditLog() []auditRec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]auditRec(nil), f.audits...)
}

type errorString string

func (e errorString) Error() string { return string(e) }

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type hubEnv struct {
	t       *testing.T
	h       *Hub
	rt      *fakeRuntime
	db      *sql.DB
	clock   *testClock
	cfg     Config
	proj    string // project root
	release chan struct{}
	sleep   func(time.Duration)
}

var hubLimits = StoreLimits{20000, 32 << 20, 512 << 20, 64 << 10, 5 * time.Millisecond, 64}

func newHubEnv(t *testing.T, script string) *hubEnv {
	t.Helper()
	return newHubEnvModel(t, script, "")
}

// newHubEnvModel routes "code" to the fake with the given model.
func newHubEnvModel(t *testing.T, script, model string) *hubEnv {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	proj := t.TempDir()
	e := &hubEnv{t: t, db: db, proj: proj, release: make(chan struct{}),
		clock: &testClock{t: time.Date(2026, 10, 29, 9, 0, 0, 0, time.UTC)},
		rt:    &fakeRuntime{projects: []runtime.Project{{ID: "p1", Name: "p1", Path: proj}}},
		cfg: Config{Adapters: map[string]AdapterConfig{"fake": fakeAgentCommand(t, script)},
			Routes: map[string]Route{"code": {Adapter: "fake", Model: model}}}}
	done := make(chan struct{})
	e.sleep = func(d time.Duration) {
		if d != cancelGrace {
			return
		}
		select {
		case <-e.release:
		case <-done:
		}
	}
	e.h = e.start()
	t.Cleanup(func() { close(done) }) // runs before the Close registered by start
	return e
}

func (e *hubEnv) start() *Hub {
	h := NewHub(e.db, hubLimits, e.cfg, e.rt, e.clock.now, e.sleep)
	if err := h.Start(context.Background()); err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { h.Close() })
	return h
}

func (e *hubEnv) exec(op string, body any) (map[string]any, error) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	v, err := e.h.Execute(context.Background(), "owner", op, b)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m, nil
}

func (e *hubEnv) must(op string, body any) map[string]any {
	e.t.Helper()
	m, err := e.exec(op, body)
	if err != nil {
		e.t.Fatalf("%s: %v", op, err)
	}
	return m
}

func (e *hubEnv) newSession() SessionID {
	e.t.Helper()
	return SessionID(e.must("agent.session.new", map[string]any{"project": "p1"})["session"].(string))
}

func (e *hubEnv) events(id SessionID) []Event {
	e.t.Helper()
	evs, err := e.h.Events(context.Background(), id, 0, 0)
	if err != nil {
		e.t.Fatal(err)
	}
	return evs
}

func waitUntil(t *testing.T, within time.Duration, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitEvent waits for a stored event of kind satisfying pred and returns it.
func (e *hubEnv) waitEvent(id SessionID, kind Kind, pred func(json.RawMessage) bool) Event {
	e.t.Helper()
	var found Event
	waitUntil(e.t, 10*time.Second, string(kind), func() bool {
		for _, ev := range e.events(id) {
			if ev.Kind == kind && (pred == nil || pred(ev.Data)) {
				found = ev
				return true
			}
		}
		return false
	})
	return found
}

func (e *hubEnv) status(id SessionID) string {
	r, err := e.h.store.Session(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return r.Status
}

func (e *hubEnv) waitStatus(id SessionID, st string) {
	e.t.Helper()
	waitUntil(e.t, 10*time.Second, "status "+st, func() bool { return e.status(id) == st })
}

func (e *hubEnv) waitReady() {
	e.t.Helper()
	waitUntil(e.t, 10*time.Second, "adapter ready", func() bool {
		for _, s := range e.h.Agents() {
			if s.Name == "fake" && s.Status == StatusReady {
				return true
			}
		}
		return false
	})
}

func has(s string) func(json.RawMessage) bool {
	return func(d json.RawMessage) bool { return strings.Contains(string(d), s) }
}

func kindsOf(evs []Event) []Kind {
	out := make([]Kind, len(evs))
	for i, ev := range evs {
		out[i] = ev.Kind
	}
	return out
}

func wantErr(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("err = %v, want prefix %q", err, prefix)
	}
}

const heldText = "please mail ops@example.com the report"

func TestPromptEchoProducesUserAgentTurnEnd(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	if r := e.must("agent.prompt", map[string]any{"session": id, "text": "hi"}); r["state"] != "dispatched" {
		t.Fatalf("prompt = %v", r)
	}
	e.waitEvent(id, KindTurnEnd, has(`"end_turn"`))
	e.waitStatus(id, "idle")
	evs := e.events(id)
	if got := kindsOf(evs); len(got) != 3 || got[0] != KindUser || got[1] != KindAgent || got[2] != KindTurnEnd {
		t.Fatalf("kinds = %v", got)
	}
	if a := decode[AgentData](t, evs[1]); a.Text != "hello world" {
		t.Fatalf("agent = %+v", a)
	}
	if u := decode[UserData](t, evs[0]); u.Text != "hi" {
		t.Fatalf("user = %+v", u)
	}
}

func TestPromptHeldThenSendOnce(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	r := e.must("agent.prompt", map[string]any{"session": id, "text": heldText})
	if r["state"] != "held" || r["hold"] == "" || len(r["categories"].([]any)) != 1 {
		t.Fatalf("prompt = %v", r)
	}
	e.waitEvent(id, KindHold, nil)
	if r := e.must("agent.hold.answer", map[string]any{"session": id, "hold": r["hold"], "decision": "send_once", "text": heldText}); r["state"] != "dispatched" {
		t.Fatalf("answer = %v", r)
	}
	e.waitEvent(id, KindTurnEnd, nil)
	if got := kindsOf(e.events(id)); len(got) != 5 || got[0] != KindHold || got[1] != KindHoldAnswer || got[2] != KindUser {
		t.Fatalf("kinds = %v", got)
	}
	if _, err := e.exec("agent.hold.answer", map[string]any{"session": id, "hold": r["hold"], "decision": "send_once", "text": heldText}); err == nil {
		t.Fatal("hold reused")
	}
}

func TestHoldCancelNeverDispatches(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	r := e.must("agent.prompt", map[string]any{"session": id, "text": heldText})
	e.must("agent.hold.answer", map[string]any{"session": id, "hold": r["hold"], "decision": "cancel"})
	e.waitEvent(id, KindHoldAnswer, has(`"cancel"`))
	time.Sleep(50 * time.Millisecond)
	if got := kindsOf(e.events(id)); len(got) != 2 {
		t.Fatalf("kinds = %v", got)
	}
	for _, s := range e.h.Agents() {
		if s.Status != StatusStopped {
			t.Fatalf("adapter started: %+v", s)
		}
	}
}

func TestHoldExpiredOrTextChanged(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	r := e.must("agent.prompt", map[string]any{"session": id, "text": heldText})
	_, err := e.exec("agent.hold.answer", map[string]any{"session": id, "hold": r["hold"], "decision": "send_once", "text": heldText + "!"})
	wantErr(t, err, "VALIDATION: hold expired")
	r = e.must("agent.prompt", map[string]any{"session": id, "text": heldText})
	e.clock.advance(10*time.Minute + time.Second)
	_, err = e.exec("agent.hold.answer", map[string]any{"session": id, "hold": r["hold"], "decision": "send_once", "text": heldText})
	wantErr(t, err, "VALIDATION: hold expired")
	for _, ev := range e.events(id) {
		if ev.Kind == KindUser {
			t.Fatal("held prompt dispatched")
		}
	}
}

func TestGrantAutoAnswersPermission(t *testing.T) {
	e := newHubEnv(t, "permission")
	e.rt.grants = []runtime.Grant{{Capability: "agent.tool.execute", Target: "p1:go test", State: "ALWAYS_ALLOWED"}}
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "run tests"})
	e.waitEvent(id, KindTurnEnd, nil)
	ans := decode[PermissionAnswerData](t, e.waitEvent(id, KindPermissionAnswer, nil))
	if ans.Option != "allow" || ans.By != "grant" || ans.GrantID != "p1:go test" {
		t.Fatalf("answer = %+v", ans)
	}
	e.waitEvent(id, KindAgent, has("selected:allow"))
	var ok bool
	for _, a := range e.rt.auditLog() {
		ok = ok || a.Action == "agent.permission" && a.Decision == "allow_once:grant"
	}
	if !ok {
		t.Fatalf("audit = %+v", e.rt.auditLog())
	}
}

func TestRememberWritesGrant(t *testing.T) {
	e := newHubEnv(t, "permission")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "run tests"})
	p := decode[PermissionData](t, e.waitEvent(id, KindPermission, nil))
	e.waitStatus(id, "waiting")
	_, err := e.exec("agent.permission.answer", map[string]any{"session": id, "request": p.Request, "option": "nope"})
	wantErr(t, err, "VALIDATION:")
	e.must("agent.permission.answer", map[string]any{"session": id, "request": p.Request, "option": "allow_always", "remember": "project"})
	e.waitEvent(id, KindAgent, has(`"selected:allow"`))
	e.waitEvent(id, KindTurnEnd, nil)
	e.rt.mu.Lock()
	puts := e.rt.puts
	e.rt.mu.Unlock()
	if len(puts) != 1 || puts[0] != (runtime.Grant{Capability: "agent.tool.execute", Target: "p1:go test", State: "ALWAYS_ALLOWED", Expires: p.Request}) {
		t.Fatalf("puts = %+v", puts)
	}
	ans := decode[PermissionAnswerData](t, e.waitEvent(id, KindPermissionAnswer, nil))
	if ans.By != "user" || ans.Option != "allow" {
		t.Fatalf("answer = %+v", ans)
	}
}

func TestCancelWhilePermissionPending(t *testing.T) {
	e := newHubEnv(t, "permission")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "run tests"})
	e.waitEvent(id, KindPermission, nil)
	e.waitStatus(id, "waiting")
	// The fake's own chunk cannot report its outcome: the SDK cancels its prompt
	// context first. A second request through the hub's callback shows what the
	// agent receives.
	outcome := make(chan bool, 1)
	go func() {
		_, cancelled := e.h.permission(context.Background(), "fake", "sess-1", PermissionRequest{ID: "r2", ToolKind: "edit",
			Options: []PermissionOption{{ID: "allow", Kind: "allow_once"}}})
		outcome <- cancelled
	}()
	waitUntil(t, 10*time.Second, "second request", func() bool { return countText(e.events(id), KindPermission, `"r2"`) == 1 })
	start := time.Now()
	e.must("agent.cancel", map[string]any{"session": id})
	end := decode[TurnEndData](t, e.waitEvent(id, KindTurnEnd, nil))
	if d := time.Since(start); d > time.Second {
		t.Fatalf("turn_end after %v", d)
	}
	if end.StopReason != "cancelled" {
		t.Fatalf("turn_end = %+v", end)
	}
	if !<-outcome {
		t.Fatal("agent did not see cancelled")
	}
	if n := countText(e.events(id), KindPermissionAnswer, `"option":"cancelled"`); n != 2 {
		t.Fatalf("cancelled answers = %d", n)
	}
	if u := decode[ToolData](t, e.waitEvent(id, KindToolUpdate, nil)); u.ToolCallID != "perm-1" || u.Status != "cancelled" {
		t.Fatalf("tool_update = %+v", u)
	}
	e.waitStatus(id, "idle")
}

func TestSlowCancelMarksToolsCancelledAfter10s(t *testing.T) {
	e := newHubEnv(t, "slow_cancel")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "wait"})
	e.waitStatus(id, "running")
	e.h.update("fake", "sess-1", KindTool, ToolData{ToolCallID: "t1", Title: "Run", Status: "in_progress"})
	e.h.update("fake", "sess-1", KindTool, ToolData{ToolCallID: "t2", Title: "Done", Status: "completed"})
	e.must("agent.cancel", map[string]any{"session": id})
	time.Sleep(100 * time.Millisecond)
	if st := e.status(id); st != "running" {
		t.Fatalf("status before grace = %s", st)
	}
	close(e.release)
	end := decode[TurnEndData](t, e.waitEvent(id, KindTurnEnd, nil))
	if end.StopReason != "cancelled" {
		t.Fatalf("turn_end = %+v", end)
	}
	u := decode[ToolData](t, e.waitEvent(id, KindToolUpdate, nil))
	if u.ToolCallID != "t1" || u.Status != "cancelled" {
		t.Fatalf("tool_update = %+v", u)
	}
	e.waitStatus(id, "idle")
	n := 0
	for _, ev := range e.events(id) {
		if ev.Kind == KindToolUpdate {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("tool updates = %d", n)
	}
}

func crashThenReprompt(t *testing.T, script string) (*hubEnv, SessionID) {
	e := newHubEnv(t, script)
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "go"})
	end := decode[TurnEndData](t, e.waitEvent(id, KindTurnEnd, nil))
	if end.StopReason != "agent_exited" {
		t.Fatalf("turn_end = %+v", end)
	}
	e.waitEvent(id, KindDivider, has("Agent stopped unexpectedly"))
	e.waitStatus(id, "failed")
	e.waitReady()
	// The stored agent session id distinguishes load (kept) from new (replaced).
	if _, err := e.h.store.UpdateSession(context.Background(), id, func(r *SessionRecord) { r.AgentSessionID = "sess-old" }); err != nil {
		t.Fatal(err)
	}
	e.must("agent.prompt", map[string]any{"session": id, "text": "again"})
	waitUntil(t, 10*time.Second, "second turn_end", func() bool {
		n := 0
		for _, ev := range e.events(id) {
			if ev.Kind == KindTurnEnd {
				n++
			}
		}
		return n == 2
	})
	return e, id
}

func countText(evs []Event, kind Kind, s string) int {
	n := 0
	for _, ev := range evs {
		if ev.Kind == kind && strings.Contains(string(ev.Data), s) {
			n++
		}
	}
	return n
}

func TestCrashMidTurnThenFreshSession(t *testing.T) {
	e, id := crashThenReprompt(t, "crash")
	evs := e.events(id)
	if countText(evs, KindDivider, "Agent context restarted") != 1 {
		t.Fatalf("kinds = %v", kindsOf(evs))
	}
	r, _ := e.h.store.Session(context.Background(), id)
	if r.AgentSessionID != "sess-1" {
		t.Fatalf("agent session = %q", r.AgentSessionID)
	}
}

func TestCrashMidTurnThenLoadSession(t *testing.T) {
	e, id := crashThenReprompt(t, "load_crash")
	evs := e.events(id)
	if countText(evs, KindDivider, "Agent context restarted") != 0 || countText(evs, KindAgent, "replayed:") != 0 {
		t.Fatalf("events = %v", kindsOf(evs))
	}
	r, _ := e.h.store.Session(context.Background(), id)
	if r.AgentSessionID != "sess-old" {
		t.Fatalf("agent session = %q", r.AgentSessionID)
	}
}

func TestRestartMarksRunningInterrupted(t *testing.T) {
	e := newHubEnv(t, "slow_cancel")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "wait"})
	e.waitStatus(id, "running")
	e.waitEvent(id, KindUser, nil)
	e.h.update("fake", "sess-1", KindTool, ToolData{ToolCallID: "t1", Status: "pending"})
	e.h.update("fake", "sess-1", KindToolUpdate, ToolData{ToolCallID: "t1", Status: "in_progress"})
	e.h.update("fake", "sess-1", KindTool, ToolData{ToolCallID: "t2", Status: "in_progress"})
	e.h.update("fake", "sess-1", KindToolUpdate, ToolData{ToolCallID: "t2", Status: "completed"})
	if err := e.h.Close(); err != nil {
		t.Fatal(err)
	}
	if st := e.status(id); st != "running" {
		t.Fatalf("status after close = %s", st)
	}
	e.h = e.start()
	if st := e.status(id); st != "interrupted" {
		t.Fatalf("status after restart = %s", st)
	}
	e.waitEvent(id, KindDivider, has("Daemon restarted during this turn"))
	evs := e.events(id)
	if got := fmt.Sprint(kindsOf(evs)); got != "[user tool tool_update tool tool_update tool_update turn_end divider]" {
		t.Fatalf("events = %s", got)
	}
	if u := decode[ToolData](t, evs[5]); u.ToolCallID != "t1" || u.Status != "cancelled" {
		t.Fatalf("tool_update = %+v", u)
	}
	if end := decode[TurnEndData](t, evs[6]); end.StopReason != "interrupted" {
		t.Fatalf("turn_end = %+v", end)
	}
}

func TestNewSessionRejectsSymlinkEscape(t *testing.T) {
	e := newHubEnv(t, "echo")
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(e.proj, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(e.proj, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := e.exec("agent.session.new", map[string]any{"cwd": filepath.Join(e.proj, "link")})
	wantErr(t, err, "VALIDATION:")
	_, err = e.exec("agent.session.new", map[string]any{"cwd": outside})
	wantErr(t, err, "VALIDATION:")
	_, err = e.exec("agent.session.new", map[string]any{"project": "p1", "cwd": filepath.Join(e.proj, "link")})
	wantErr(t, err, "VALIDATION:")
	r := e.must("agent.session.new", map[string]any{"cwd": filepath.Join(e.proj, "sub")})
	rec, _ := e.h.store.Session(context.Background(), SessionID(r["session"].(string)))
	if rec.Project != "p1" || rec.Adapter != "fake" || rec.Status != "idle" {
		t.Fatalf("record = %+v", rec)
	}
}

func TestSecondPromptWhileRunningRejected(t *testing.T) {
	e := newHubEnv(t, "slow_cancel")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "wait"})
	_, err := e.exec("agent.prompt", map[string]any{"session": id, "text": "again"})
	wantErr(t, err, "CONFLICT: prompt already running")
}

func TestPromptLimits(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	att := func(n int) map[string]any {
		return map[string]any{"type": "image", "mimeType": "image/png", "data": make([]byte, n)}
	}
	many := make([]any, 11)
	for i := range many {
		many[i] = att(1)
	}
	for name, body := range map[string]map[string]any{
		"text":    {"session": id, "text": strings.Repeat("a", 1<<20+1)},
		"count":   {"session": id, "text": "x", "attachments": many},
		"size":    {"session": id, "text": "x", "attachments": []any{att(5<<20 + 1)}},
		"unknown": {"session": id, "text": "x", "extra": 1},
		"badtype": {"session": id, "text": "x", "attachments": []any{map[string]any{"type": "video"}}},
		"session": {"session": "nope", "text": "x"},
		"no-text": {"session": id},
	} {
		if _, err := e.exec("agent.prompt", body); err == nil || !strings.HasPrefix(err.Error(), "VALIDATION:") {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	if evs := e.events(id); len(evs) != 0 {
		t.Fatalf("events = %v", kindsOf(evs))
	}
}

func TestAuditNeverContainsPromptText(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	const clear = "zebra-quartz-marker"
	e.must("agent.prompt", map[string]any{"session": id, "text": clear})
	e.waitEvent(id, KindTurnEnd, nil)
	r := e.must("agent.prompt", map[string]any{"session": id, "text": heldText})
	e.must("agent.hold.answer", map[string]any{"session": id, "hold": r["hold"], "decision": "cancel"})
	var dispatch bool
	for _, a := range e.rt.auditLog() {
		s := strings.Join([]string{a.Principal, a.Action, a.Target, a.Decision, a.Correlation}, "|")
		if strings.Contains(s, "zebra") || strings.Contains(s, "example.com") {
			t.Fatalf("audit leaks text: %s", s)
		}
		dispatch = dispatch || a.Action == "agent.prompt" && a.Decision == "DISPATCH:19"
	}
	if !dispatch {
		t.Fatalf("audit = %+v", e.rt.auditLog())
	}
}

func TestConfigSetRejectsUnadvertisedValue(t *testing.T) {
	e := newHubEnv(t, "plan_usage")
	id := e.newSession()
	_, err := e.exec("agent.config.set", map[string]any{"session": id, "option": "model", "value": "smart"})
	wantErr(t, err, "VALIDATION:")
	e.must("agent.prompt", map[string]any{"session": id, "text": "plan"})
	e.waitEvent(id, KindTurnEnd, nil)
	e.waitStatus(id, "idle")
	_, err = e.exec("agent.config.set", map[string]any{"session": id, "option": "model", "value": "huge"})
	wantErr(t, err, "VALIDATION:")
	_, err = e.exec("agent.config.set", map[string]any{"session": id, "option": "mode", "value": "fast"})
	wantErr(t, err, "VALIDATION:")
	e.must("agent.config.set", map[string]any{"session": id, "option": "model", "value": "smart"})
}

func TestLoginAuthRequired(t *testing.T) {
	e := newHubEnv(t, "auth")
	id := e.newSession()
	_, err := e.exec("agent.prompt", map[string]any{"session": id, "text": "hi"})
	wantErr(t, err, "AUTHORIZATION: adapter fake requires login")
	if st := e.h.Agents()[0].Status; st != StatusAuthRequired {
		t.Fatalf("adapter status = %s", st)
	}
	if r := e.must("agent.login", map[string]any{"adapter": "fake"}); r["status"] != "ready" {
		t.Fatalf("login = %v", r)
	}
	if st := e.status(id); st != "idle" {
		t.Fatalf("session status = %s", st)
	}
}

func TestSubscribeAndListFanOut(t *testing.T) {
	e := newHubEnv(t, "echo")
	list, stopList := e.h.SubscribeList()
	defer stopList()
	id := e.newSession()
	evs, stop := e.h.Subscribe(id)
	defer stop()
	e.must("agent.prompt", map[string]any{"session": id, "text": "hi"})
	var got []Kind
	timeout := time.After(10 * time.Second)
	for len(got) < 3 {
		select {
		case ev := <-evs:
			got = append(got, ev.Kind)
		case <-timeout:
			t.Fatalf("got %v", got)
		}
	}
	if got[2] != KindTurnEnd {
		t.Fatalf("got %v", got)
	}
	var statuses []string
	for !slices.Contains(statuses, "running") || statuses[len(statuses)-1] != "idle" {
		select {
		case r := <-list:
			statuses = append(statuses, r.Status)
		case <-timeout:
			t.Fatalf("statuses %v", statuses)
		}
	}
	if statuses[0] != "idle" {
		t.Fatalf("statuses %v", statuses)
	}
}

func (e *hubEnv) liveStatus(id SessionID) string {
	e.h.mu.Lock()
	defer e.h.mu.Unlock()
	if l := e.h.live[id]; l != nil {
		return l.status
	}
	return ""
}

func TestCancelDuringBindingNeverDispatches(t *testing.T) {
	e := newHubEnv(t, "slow_new")
	id := e.newSession()
	res := make(chan error, 1)
	go func() {
		_, err := e.exec("agent.prompt", map[string]any{"session": id, "text": "hi"})
		res <- err
	}()
	waitUntil(t, 10*time.Second, "binding", func() bool { return e.liveStatus(id) == "running" })
	e.must("agent.cancel", map[string]any{"session": id})
	if err := <-res; err != nil {
		t.Fatal(err)
	}
	end := decode[TurnEndData](t, e.waitEvent(id, KindTurnEnd, nil))
	if end.StopReason != "cancelled" {
		t.Fatalf("turn_end = %+v", end)
	}
	e.waitStatus(id, "idle")
	time.Sleep(300 * time.Millisecond)
	if n := countText(e.events(id), KindAgent, "model:"); n != 0 {
		t.Fatalf("agent received the prompt: %v", kindsOf(e.events(id)))
	}
}

func TestCancelThenEndTurnMarksOpenToolsCancelled(t *testing.T) {
	e := newHubEnv(t, "slow_end")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "work"})
	e.waitStatus(id, "running")
	e.h.update("fake", "sess-1", KindTool, ToolData{ToolCallID: "t1", Title: "Run", Status: "in_progress"})
	e.must("agent.cancel", map[string]any{"session": id})
	end := decode[TurnEndData](t, e.waitEvent(id, KindTurnEnd, nil))
	if end.StopReason != "end_turn" {
		t.Fatalf("turn_end = %+v", end)
	}
	u := decode[ToolData](t, e.waitEvent(id, KindToolUpdate, nil))
	if u.ToolCallID != "t1" || u.Status != "cancelled" {
		t.Fatalf("tool_update = %+v", u)
	}
	e.waitStatus(id, "idle")
}

func routeModelTurn(t *testing.T, model string) (*hubEnv, SessionID) {
	e := newHubEnvModel(t, "models", model)
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "which"})
	e.waitEvent(id, KindTurnEnd, nil)
	cfg := decode[ConfigData](t, e.waitEvent(id, KindConfig, nil))
	if len(cfg.Options) != 1 || cfg.Options[0].Category != "model" || len(cfg.Options[0].Values) != 2 {
		t.Fatalf("config = %+v", cfg)
	}
	return e, id
}

func TestRouteModelAppliedWhenAdvertised(t *testing.T) {
	e, id := routeModelTurn(t, "smart")
	e.waitEvent(id, KindAgent, has("model:smart"))
	if r, _ := e.h.store.Session(context.Background(), id); r.Model != "smart" {
		t.Fatalf("model = %q", r.Model)
	}
	var ok bool
	for _, a := range e.rt.auditLog() {
		ok = ok || a.Action == "agent.prompt" && a.Correlation == "fake/smart"
	}
	if !ok {
		t.Fatalf("audit = %+v", e.rt.auditLog())
	}
}

func TestRouteModelIgnoredWhenNotAdvertised(t *testing.T) {
	e, id := routeModelTurn(t, "huge")
	e.waitEvent(id, KindAgent, has("model:fast"))
	if r, _ := e.h.store.Session(context.Background(), id); r.Model != "" {
		t.Fatalf("model = %q", r.Model)
	}
}

func TestConfigSetUsesInitialOptions(t *testing.T) {
	e, id := routeModelTurn(t, "")
	e.waitStatus(id, "idle")
	e.must("agent.config.set", map[string]any{"session": id, "option": "model", "value": "smart"})
	e.must("agent.prompt", map[string]any{"session": id, "text": "which"})
	e.waitEvent(id, KindAgent, has("model:smart"))
}

func TestConfigErrorReportedAsReason(t *testing.T) {
	e := newHubEnv(t, "echo")
	e.h.SetConfigError("agents.json invalid")
	for _, s := range e.h.Agents() {
		if s.Reason != "agents.json invalid" || s.Status != StatusStopped {
			t.Fatalf("%+v", s)
		}
	}
	e.h.sup.mu.Lock()
	for _, en := range e.h.sup.entries {
		en.state.Reason = reasonMissing
	}
	e.h.sup.mu.Unlock()
	if s := e.h.Agents()[0]; s.Reason != "agents.json invalid; not installed" {
		t.Fatalf("%+v", s)
	}
}

func TestSubscribeCancelLeavesNoEntry(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	_, stop1 := e.h.Subscribe(id)
	_, stop2 := e.h.Subscribe(id)
	stop1()
	stop2()
	stop2() // idempotent
	e.h.subMu.Lock()
	_, ok := e.h.subs[id]
	e.h.subMu.Unlock()
	if ok {
		t.Fatal("empty subscriber map left behind")
	}
}

func TestHasSession(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	if ok, err := e.h.HasSession(context.Background(), id); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if ok, err := e.h.HasSession(context.Background(), "missing"); ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
}

// alwaysAnswer answers the fake's request with option and returns the agent's
// selection text and the grants written.
func alwaysAnswer(t *testing.T, option string) (string, []runtime.Grant) {
	e := newHubEnv(t, "permission")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "run tests"})
	p := decode[PermissionData](t, e.waitEvent(id, KindPermission, nil))
	e.waitStatus(id, "waiting")
	e.must("agent.permission.answer", map[string]any{"session": id, "request": p.Request, "option": option})
	e.waitEvent(id, KindTurnEnd, nil)
	var sel string
	for _, ev := range e.events(id) {
		if ev.Kind == KindAgent {
			sel = decode[AgentData](t, ev).Text
		}
	}
	e.rt.mu.Lock()
	defer e.rt.mu.Unlock()
	return sel, append([]runtime.Grant(nil), e.rt.puts...)
}

func TestAllowAlwaysSendsAllowOnceAndWritesGrant(t *testing.T) {
	sel, puts := alwaysAnswer(t, "allow_always")
	if sel != "selected:allow" {
		t.Fatalf("agent got %q", sel)
	}
	if len(puts) != 1 || puts[0].Target != "p1:go test" || puts[0].State != "ALWAYS_ALLOWED" {
		t.Fatalf("puts = %+v", puts)
	}
}

func TestRejectAlwaysSendsRejectOnceAndWritesDenied(t *testing.T) {
	sel, puts := alwaysAnswer(t, "reject_always")
	if sel != "selected:reject" {
		t.Fatalf("agent got %q", sel)
	}
	if len(puts) != 1 || puts[0].Target != "p1:go test" || puts[0].State != "DENIED" {
		t.Fatalf("puts = %+v", puts)
	}
}

func TestGrantNeverAnswersAfterCancel(t *testing.T) {
	e := newHubEnv(t, "slow_cancel")
	e.rt.grants = []runtime.Grant{{Capability: "agent.tool.execute", Target: "p1:go test", State: "ALWAYS_ALLOWED"}}
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "wait"})
	e.waitStatus(id, "running")
	e.must("agent.cancel", map[string]any{"session": id})
	opt, cancelled := e.h.permission(context.Background(), "fake", "sess-1", PermissionRequest{ID: "r1", ToolKind: "execute",
		Command: "go test ./...", Options: []PermissionOption{{ID: "allow", Kind: "allow_once"}}})
	if !cancelled || opt != "" {
		t.Fatalf("answered %q after cancel", opt)
	}
	ans := decode[PermissionAnswerData](t, e.waitEvent(id, KindPermissionAnswer, nil))
	if ans.Option != "cancelled" || ans.By == "grant" {
		t.Fatalf("answer = %+v", ans)
	}
	close(e.release)
}

func TestAdapterRetryOp(t *testing.T) {
	e := newHubEnv(t, "crash_start")
	id := e.newSession()
	_, err := e.exec("agent.prompt", map[string]any{"session": id, "text": "hi"})
	wantErr(t, err, "VALIDATION: adapter fake unavailable")
	waitUntil(t, 10*time.Second, "give up", func() bool { return e.h.Agents()[0].Status == StatusFailed })
	if r := e.must("agent.adapter.retry", map[string]any{"adapter": "fake"}); len(r) != 0 {
		t.Fatalf("retry = %v", r)
	}
	if st := e.h.Agents()[0]; st.Status != StatusStopped || st.Reason != "" {
		t.Fatalf("state = %+v", st)
	}
	if !slices.Contains(e.rt.auditLog(), auditRec{"owner", "agent.adapter.retry", "fake", "RETRY", ""}) {
		t.Fatalf("audit = %+v", e.rt.auditLog())
	}
	_, err = e.exec("agent.adapter.retry", map[string]any{"adapter": "nope"})
	wantErr(t, err, "VALIDATION: unknown adapter nope")
}

func TestLoginTerminalMethodNeedsTerminal(t *testing.T) {
	e := newHubEnv(t, "auth_terminal")
	_, err := e.exec("agent.login", map[string]any{"adapter": "fake"})
	wantErr(t, err, "VALIDATION: adapter fake requires terminal login: "+e.cfg.Adapters["fake"].Command+" --login")
	b, _ := json.Marshal(e.h.Agents()[0].Capabilities)
	if !strings.Contains(string(b), `"authMethods":[{"id":"term","type":"terminal"}]`) {
		t.Fatalf("capabilities = %s", b)
	}
}

func TestLoginEnvVarMethodUnmanaged(t *testing.T) {
	e := newHubEnv(t, "auth_env")
	_, err := e.exec("agent.login", map[string]any{"adapter": "fake"})
	wantErr(t, err, "VALIDATION: adapter fake requires an API key, which Zero does not manage")
}

// errAdapter is an adapter instance other than the running one whose prompts fail.
type errAdapter struct{ Adapter }

func (errAdapter) Prompt(context.Context, AgentSessionID, []Block) (StopReason, error) {
	return "", errorString("boom")
}

func (e *hubEnv) binding(id SessionID) (AgentSessionID, Adapter) {
	e.h.mu.Lock()
	defer e.h.mu.Unlock()
	l := e.h.live[id]
	return l.agent, l.bound
}

func (e *hubEnv) turns(id SessionID, n int) {
	e.t.Helper()
	waitUntil(e.t, 10*time.Second, "turn_end", func() bool { return countText(e.events(id), KindTurnEnd, "") == n })
	e.waitStatus(id, "idle")
}

func TestStaleBindingFromOldProcessRebinds(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "hi"})
	e.turns(id, 1)
	// A crash/restart race: the exit was not drained, so the binding still
	// names a session of the previous process.
	e.h.mu.Lock()
	l := e.h.live[id]
	delete(e.h.bind["fake"], l.agent)
	l.agent, l.bound = "sess-stale", errAdapter{}
	e.h.bind["fake"]["sess-stale"] = id
	e.h.mu.Unlock()
	e.must("agent.prompt", map[string]any{"session": id, "text": "again"})
	e.turns(id, 2)
	if aid, ad := e.binding(id); aid != "sess-1" || ad == Adapter(errAdapter{}) {
		t.Fatalf("binding = %q %T", aid, ad)
	}
	if n := countText(e.events(id), KindAgent, "hello world"); n != 2 {
		t.Fatalf("replies = %d", n)
	}
}

func TestPromptErrorClearsBinding(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "hi"})
	e.turns(id, 1)
	e.h.mu.Lock()
	l := e.h.live[id]
	l.status = "running"
	l.turn++
	turn := l.turn
	e.h.mu.Unlock()
	e.h.runTurn(l, turn, errAdapter{}, "sess-1", nil)
	if end := decode[TurnEndData](t, e.waitEvent(id, KindTurnEnd, has(`"error"`))); end.StopReason != "error" {
		t.Fatalf("turn_end = %+v", end)
	}
	if aid, _ := e.binding(id); aid != "" {
		t.Fatalf("binding kept: %q", aid)
	}
	e.waitStatus(id, "failed")
	e.must("agent.prompt", map[string]any{"session": id, "text": "again"})
	e.turns(id, 3)
}

func TestDeleteSessionAuditedAndCheckpointed(t *testing.T) {
	e := newHubEnv(t, "echo")
	id := e.newSession()
	e.must("agent.prompt", map[string]any{"session": id, "text": "hi"})
	e.turns(id, 1)
	e.must("agent.session.delete", map[string]any{"session": id})
	if !slices.Contains(e.rt.auditLog(), auditRec{"owner", "agent.session.delete", string(id), "DELETE", ""}) {
		t.Fatalf("audit = %+v", e.rt.auditLog())
	}
	var busy, frames, done int
	if err := e.db.QueryRow("PRAGMA wal_checkpoint(PASSIVE)").Scan(&busy, &frames, &done); err != nil {
		t.Fatal(err)
	}
	if frames != 0 {
		t.Fatalf("wal frames after delete = %d", frames)
	}
}
