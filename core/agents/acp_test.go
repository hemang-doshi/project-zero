package agents

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

type recorded struct {
	sid  AgentSessionID
	kind Kind
	data any
}

type recorder struct {
	mu     sync.Mutex
	events []recorded
	perms  []PermissionRequest
	choose string // option kind to select; empty means cancelled
}

func (r *recorder) callbacks() Callbacks {
	return Callbacks{
		Update: func(sid AgentSessionID, k Kind, d any) {
			r.mu.Lock()
			r.events = append(r.events, recorded{sid, k, d})
			r.mu.Unlock()
		},
		Permission: func(_ context.Context, _ AgentSessionID, req PermissionRequest) (string, bool) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.perms = append(r.perms, req)
			for _, o := range req.Options {
				if r.choose != "" && o.Kind == r.choose {
					return o.ID, false
				}
			}
			return "", true
		},
	}
}

func (r *recorder) all() []recorded {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recorded(nil), r.events...)
}

func (r *recorder) agentText() []string {
	var out []string
	for _, e := range r.all() {
		if e.kind == KindAgent {
			out = append(out, e.data.(AgentData).Text)
		}
	}
	return out
}

func startAdapter(t *testing.T, script string, r *recorder) (*ACPAdapter, Capabilities, context.Context) {
	t.Helper()
	a := NewACPAdapter("fake", fakeAgentCommand(t, script), r.callbacks())
	t.Cleanup(func() { _ = a.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	caps, err := a.Start(ctx)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return a, caps, ctx
}

func promptOnce(t *testing.T, a *ACPAdapter, ctx context.Context) StopReason {
	t.Helper()
	sid, _, err := a.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	sr, err := a.Prompt(ctx, sid, []Block{{Type: "text", Text: "hi"}})
	if err != nil {
		t.Fatalf("prompt: %v", err)
	}
	return sr
}

func TestAdapterEchoEmitsAgentChunks(t *testing.T) {
	r := &recorder{}
	a, _, ctx := startAdapter(t, "echo", r)
	if sr := promptOnce(t, a, ctx); sr != "end_turn" {
		t.Fatalf("stop reason = %q", sr)
	}
	ev := r.all()
	if len(ev) != 2 || ev[0].kind != KindAgent || ev[1].kind != KindAgent || ev[0].sid != "sess-1" {
		t.Fatalf("events = %+v", ev)
	}
	a0, a1 := ev[0].data.(AgentData), ev[1].data.(AgentData)
	if a0.Text != "hello" || a1.Text != " world" || a0.MessageID == "" || a0.MessageID != a1.MessageID {
		t.Fatalf("chunks = %+v %+v", a0, a1)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	select {
	case <-a.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("process did not exit after Close")
	}
	if err := a.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}

func TestAdapterMapsToolDiffAndTerminal(t *testing.T) {
	r := &recorder{}
	a, _, ctx := startAdapter(t, "tools", r)
	promptOnce(t, a, ctx)
	var reads int
	var diff, term *ToolContent
	for _, e := range r.all() {
		if e.kind != KindTool {
			continue
		}
		d := e.data.(ToolData)
		switch d.Kind {
		case "read":
			reads++
			if d.Status != "completed" || len(d.Locations) != 1 {
				t.Fatalf("read = %+v", d)
			}
		case "edit":
			diff = &d.Content[0]
		case "execute":
			if d.Title != "go test ./..." {
				t.Fatalf("execute = %+v", d)
			}
			term = &d.Content[0]
		}
	}
	if reads != 3 {
		t.Fatalf("reads = %d", reads)
	}
	if diff == nil || diff.Type != "diff" || diff.Path != "core/x.go" || diff.OldText != "a" || diff.NewText != "b" {
		t.Fatalf("diff = %+v", diff)
	}
	if term == nil || term.Type != "terminal" || term.Output != "ok" || term.ExitCode == nil || *term.ExitCode != 0 {
		t.Fatalf("terminal = %+v", term)
	}
}

func lastAgentText(t *testing.T, r *recorder) string {
	t.Helper()
	txt := r.agentText()
	if len(txt) == 0 {
		t.Fatal("no agent text")
	}
	return txt[len(txt)-1]
}

func TestAdapterPermissionRoundTrip(t *testing.T) {
	r := &recorder{choose: "allow_once"}
	a, _, ctx := startAdapter(t, "permission", r)
	promptOnce(t, a, ctx)
	if got := lastAgentText(t, r); got != "selected:allow" {
		t.Fatalf("final chunk = %q", got)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.perms) != 1 {
		t.Fatalf("perms = %+v", r.perms)
	}
	p := r.perms[0]
	if p.ID == "" || p.ToolCallID != "perm-1" || p.ToolKind != "execute" || p.Command != "go test ./..." || len(p.Options) != 4 {
		t.Fatalf("perm = %+v", p)
	}
}

func TestAdapterPermissionCancelled(t *testing.T) {
	r := &recorder{}
	a, _, ctx := startAdapter(t, "permission", r)
	promptOnce(t, a, ctx)
	if got := lastAgentText(t, r); got != "cancelled" {
		t.Fatalf("final chunk = %q", got)
	}
}

func TestAdapterAuthRequired(t *testing.T) {
	r := &recorder{}
	a, caps, ctx := startAdapter(t, "auth", r)
	if len(caps.AuthMethods) != 1 || caps.AuthMethods[0] != (AuthMethod{ID: "claude-ai-login", Type: "agent"}) {
		t.Fatalf("auth methods = %v", caps.AuthMethods)
	}
	_, _, err := a.NewSession(ctx, t.TempDir())
	if !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("err = %v", err)
	}
}

func TestAdapterMalformedLineDoesNotPanic(t *testing.T) {
	r := &recorder{}
	a, _, ctx := startAdapter(t, "malformed", r)
	if sr := promptOnce(t, a, ctx); sr != "end_turn" {
		t.Fatalf("stop reason = %q", sr)
	}
	if got := r.agentText(); len(got) != 2 {
		t.Fatalf("chunks = %q", got)
	}
}

func TestAdapterUnknownUpdateType(t *testing.T) {
	r := &recorder{}
	a := NewACPAdapter("fake", AdapterConfig{}, r.callbacks())
	n := acp.SessionNotification{SessionId: "s", Update: acp.SessionUpdate{
		CurrentModeUpdate: &acp.SessionCurrentModeUpdate{CurrentModeId: "plan", SessionUpdate: "current_mode_update"}}}
	if err := (*acpClient)(a).SessionUpdate(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	ev := r.all()
	if len(ev) != 1 || ev[0].kind != KindUnknown {
		t.Fatalf("events = %+v", ev)
	}
	if d := ev[0].data.(UnknownData); d != (UnknownData{Type: "current_mode_update"}) {
		t.Fatalf("data = %+v", d)
	}
}

func TestAdapterAdvertisesNoFsOrTerminal(t *testing.T) {
	r := &recorder{}
	a, _, ctx := startAdapter(t, "caps", r)
	promptOnce(t, a, ctx)
	var got acp.ClientCapabilities
	txt := r.agentText()
	if len(txt) != 1 || json.Unmarshal([]byte(txt[0]), &got) != nil {
		t.Fatalf("chunks = %q", txt)
	}
	if got.Fs.ReadTextFile || got.Fs.WriteTextFile || got.Terminal {
		t.Fatalf("caps = %+v", got)
	}
}

func (a *ACPAdapter) pid() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cmd.Process.Pid
}

func gone(pid int, within time.Duration) bool {
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
	}
	return false
}

func TestAdapterCloseBoundedWhenAgentStalls(t *testing.T) {
	r := &recorder{}
	a, _, ctx := startAdapter(t, "stall", r)
	pid := a.pid()
	prompted := make(chan error, 1)
	go func() {
		// 6 MiB of image data far exceeds the pipe buffer, so this write blocks
		// while holding the SDK's write lock.
		_, err := a.Prompt(ctx, "sess-1", []Block{{Type: "image", MimeType: "image/png", Data: make([]byte, 6<<20)}})
		prompted <- err
	}()
	time.Sleep(200 * time.Millisecond)
	t0 := time.Now()
	_ = a.Close()
	if d := time.Since(t0); d > 3*time.Second {
		t.Fatalf("Close took %v", d)
	}
	select {
	case <-a.Exited():
	case <-time.After(time.Second):
		t.Fatal("Exited did not fire")
	}
	if !gone(pid, time.Second) {
		t.Fatal("agent process still alive")
	}
	select {
	case err := <-prompted:
		if err == nil {
			t.Fatal("prompt succeeded on a stalled agent")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("prompt still blocked after Close")
	}
}

func TestAdapterExitKillsProcessGroup(t *testing.T) {
	r := &recorder{}
	a, _, ctx := startAdapter(t, "spawn_child", r)
	sid, _, err := a.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	prompted := make(chan error, 1)
	go func() { _, err := a.Prompt(ctx, sid, []Block{{Type: "text", Text: "hi"}}); prompted <- err }()
	select {
	case <-a.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("Exited did not fire")
	}
	select {
	case err := <-prompted:
		if err == nil {
			t.Fatal("prompt succeeded after agent exit")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("prompt hung after agent exit")
	}
	var child int
	for _, s := range r.agentText() {
		if n, ok := strings.CutPrefix(s, "child:"); ok {
			child, _ = strconv.Atoi(n)
		}
	}
	if child == 0 {
		t.Fatalf("no child pid in %q", r.agentText())
	}
	if !gone(child, 2*time.Second) {
		_ = syscall.Kill(child, syscall.SIGKILL)
		t.Fatal("grandchild outlived the agent")
	}
}

func TestAdapterNewSessionReturnsConfigOptions(t *testing.T) {
	a, _, ctx := startAdapter(t, "models", &recorder{})
	_, opts, err := a.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := []ConfigOption{{ID: "model", Name: "Model", Category: "model", CurrentValue: "fast",
		Values: []ConfigValue{{Value: "fast", Name: "Fast"}, {Value: "smart", Name: "Smart"}}}}
	if !reflect.DeepEqual(opts, want) {
		t.Fatalf("options = %+v", opts)
	}
}
