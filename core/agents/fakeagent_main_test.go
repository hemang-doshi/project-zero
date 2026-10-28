package agents

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"

	"projectzero.local/zero/core/agents/internal/fakeagent"
)

// TestMain turns the test binary into the scripted fake ACP agent when
// ZERO_FAKE_AGENT is set; otherwise it runs the tests.
func TestMain(m *testing.M) {
	if script := os.Getenv("ZERO_FAKE_AGENT"); script != "" {
		if err := fakeagent.Serve(script, os.Stdin, os.Stdout); err != nil {
			os.Stderr.WriteString("fakeagent: " + err.Error() + "\n")
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeAgentCommand returns an AdapterConfig that re-executes this test binary
// as the fake agent running the named script.
func fakeAgentCommand(t *testing.T, script string) AdapterConfig {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	return AdapterConfig{Command: exe, Env: map[string]string{"ZERO_FAKE_AGENT": script}}
}

type smokeClient struct {
	mu      sync.Mutex
	chunks  []string
	updates []acp.SessionUpdate
	options []acp.PermissionOption
	choose  string // option id to select; empty means cancelled
}

func (c *smokeClient) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	c.mu.Lock()
	c.updates = append(c.updates, n.Update)
	c.mu.Unlock()
	if m := n.Update.AgentMessageChunk; m != nil && m.Content.Text != nil {
		c.mu.Lock()
		c.chunks = append(c.chunks, m.Content.Text.Text)
		c.mu.Unlock()
	}
	return nil
}
func (c *smokeClient) RequestPermission(_ context.Context, r acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	c.mu.Lock()
	c.options = r.Options
	choose := c.choose
	c.mu.Unlock()
	if choose == "" {
		return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Cancelled: &acp.RequestPermissionOutcomeCancelled{}}}, nil
	}
	return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{
		Selected: &acp.RequestPermissionOutcomeSelected{OptionId: acp.PermissionOptionId(choose)}}}, nil
}
func (*smokeClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, acp.NewMethodNotFound("fs/read_text_file")
}
func (*smokeClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, acp.NewMethodNotFound("fs/write_text_file")
}
func (*smokeClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, acp.NewMethodNotFound("terminal/create")
}
func (*smokeClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, acp.NewMethodNotFound("terminal/kill")
}
func (*smokeClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, acp.NewMethodNotFound("terminal/output")
}
func (*smokeClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, acp.NewMethodNotFound("terminal/release")
}
func (*smokeClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, acp.NewMethodNotFound("terminal/wait_for_exit")
}

// startFake launches the fake agent running script and connects an SDK client.
func startFake(t *testing.T, script string) (*acp.ClientSideConnection, *smokeClient, *exec.Cmd, context.Context) {
	t.Helper()
	cfg := fakeAgentCommand(t, script)
	cmd := exec.Command(cfg.Command, cfg.Args...)
	cmd.Env = cfg.Environ(os.Environ())
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() })
	client := &smokeClient{}
	conn := acp.NewClientSideConnection(client, stdin, stdout)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return conn, client, cmd, ctx
}

func initFake(t *testing.T, conn *acp.ClientSideConnection, ctx context.Context) acp.InitializeResponse {
	t.Helper()
	resp, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	return resp
}

func promptFake(t *testing.T, conn *acp.ClientSideConnection, ctx context.Context) (acp.PromptResponse, error) {
	t.Helper()
	sess, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir(), McpServers: []acp.McpServer{}})
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	return conn.Prompt(ctx, acp.PromptRequest{SessionId: sess.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
}

func (c *smokeClient) got() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.chunks...)
}

func (c *smokeClient) ups() []acp.SessionUpdate {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]acp.SessionUpdate(nil), c.updates...)
}

func (c *smokeClient) opts() []acp.PermissionOption {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]acp.PermissionOption(nil), c.options...)
}

func TestFakeAgentEchoOverSDK(t *testing.T) {
	conn, client, _, ctx := startFake(t, "echo")
	initFake(t, conn, ctx)
	resp, err := promptFake(t, conn, ctx)
	if err != nil {
		t.Fatalf("prompt: %v", err)
	}
	if resp.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("stop reason = %q", resp.StopReason)
	}
	if len(client.got()) != 2 || client.got()[0] != "hello" || client.got()[1] != " world" {
		t.Fatalf("chunks = %q", client.got())
	}
	a, b := client.ups()[0].AgentMessageChunk.MessageId, client.ups()[1].AgentMessageChunk.MessageId
	if a == nil || b == nil || *a != *b {
		t.Fatalf("chunks must share a messageId: %v %v", a, b)
	}
}

func TestFakeAgentMalformedLineThenEcho(t *testing.T) {
	conn, client, _, ctx := startFake(t, "malformed")
	initFake(t, conn, ctx)
	if _, err := promptFake(t, conn, ctx); err != nil {
		t.Fatalf("prompt: %v", err)
	}
	if len(client.got()) != 2 {
		t.Fatalf("chunks = %q", client.got())
	}
}

func TestFakeAgentCapsReportsClientCapabilities(t *testing.T) {
	conn, client, _, ctx := startFake(t, "caps")
	initFake(t, conn, ctx)
	if _, err := promptFake(t, conn, ctx); err != nil {
		t.Fatalf("prompt: %v", err)
	}
	var got acp.ClientCapabilities
	if len(client.got()) != 1 || json.Unmarshal([]byte(client.got()[0]), &got) != nil {
		t.Fatalf("chunks = %q", client.got())
	}
	if got.Fs.ReadTextFile || got.Fs.WriteTextFile || got.Terminal {
		t.Fatalf("caps = %+v", got)
	}
}

func TestFakeAgentTools(t *testing.T) {
	conn, client, _, ctx := startFake(t, "tools")
	initFake(t, conn, ctx)
	if _, err := promptFake(t, conn, ctx); err != nil {
		t.Fatalf("prompt: %v", err)
	}
	var reads, edits, execs int
	for _, u := range client.ups() {
		tc := u.ToolCall
		if tc == nil {
			continue
		}
		switch tc.Kind {
		case acp.ToolKindRead:
			reads++
		case acp.ToolKindEdit:
			edits++
			d := tc.Content[0].Diff
			if d == nil || d.Path != "core/x.go" || d.OldText == nil || *d.OldText != "a" || d.NewText != "b" {
				t.Fatalf("edit diff = %+v", d)
			}
		case acp.ToolKindExecute:
			execs++
			if tc.Title != "go test ./..." || tc.Content[0].Content.Content.Text.Text != "ok" {
				t.Fatalf("execute = %+v", tc)
			}
		}
	}
	if reads != 3 || edits != 1 || execs != 1 {
		t.Fatalf("reads=%d edits=%d execs=%d", reads, edits, execs)
	}
}

func TestFakeAgentPermission(t *testing.T) {
	for choose, want := range map[string]string{"allow_always": "selected:allow_always", "": "cancelled"} {
		conn, client, _, ctx := startFake(t, "permission")
		client.mu.Lock()
		client.choose = choose
		client.mu.Unlock()
		initFake(t, conn, ctx)
		if _, err := promptFake(t, conn, ctx); err != nil {
			t.Fatalf("prompt: %v", err)
		}
		if len(client.opts()) != 4 {
			t.Fatalf("options = %+v", client.opts())
		}
		if got := client.got()[len(client.got())-1]; got != want {
			t.Fatalf("choose %q: final chunk = %q, want %q", choose, got, want)
		}
	}
}

func TestFakeAgentPlanUsage(t *testing.T) {
	conn, client, _, ctx := startFake(t, "plan_usage")
	initFake(t, conn, ctx)
	if _, err := promptFake(t, conn, ctx); err != nil {
		t.Fatalf("prompt: %v", err)
	}
	var plan, usage, cfg bool
	for _, u := range client.ups() {
		switch {
		case u.Plan != nil:
			plan = len(u.Plan.Entries) == 3
		case u.UsageUpdate != nil:
			usage = u.UsageUpdate.Used == 76000 && u.UsageUpdate.Size == 200000
		case u.ConfigOptionUpdate != nil:
			cfg = len(u.ConfigOptionUpdate.ConfigOptions) == 1
		}
	}
	if !plan || !usage || !cfg {
		t.Fatalf("plan=%v usage=%v config=%v", plan, usage, cfg)
	}
}

func TestFakeAgentAuth(t *testing.T) {
	conn, _, _, ctx := startFake(t, "auth")
	resp := initFake(t, conn, ctx)
	if len(resp.AuthMethods) != 1 || resp.AuthMethods[0].Agent == nil || resp.AuthMethods[0].Agent.Id != "claude-ai-login" {
		t.Fatalf("auth methods = %+v", resp.AuthMethods)
	}
	_, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir(), McpServers: []acp.McpServer{}})
	var re *acp.RequestError
	if !errors.As(err, &re) || re.Code != -32000 {
		t.Fatalf("new session err = %v", err)
	}
}

func TestFakeAgentLoad(t *testing.T) {
	conn, client, _, ctx := startFake(t, "load")
	if !initFake(t, conn, ctx).AgentCapabilities.LoadSession {
		t.Fatal("loadSession not advertised")
	}
	if _, err := conn.LoadSession(ctx, acp.LoadSessionRequest{SessionId: "abc", Cwd: t.TempDir(), McpServers: []acp.McpServer{}}); err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(client.got()) != 1 || client.got()[0] != "replayed:abc" {
		t.Fatalf("chunks = %q", client.got())
	}
}

func TestFakeAgentCrash(t *testing.T) {
	conn, client, cmd, ctx := startFake(t, "crash")
	initFake(t, conn, ctx)
	_, _ = promptFake(t, conn, ctx)
	err := cmd.Wait()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 3 {
		t.Fatalf("wait err = %v", err)
	}
	if len(client.got()) != 1 {
		t.Fatalf("chunks = %q", client.got())
	}
}

func TestFakeAgentHuge(t *testing.T) {
	conn, client, _, ctx := startFake(t, "huge")
	initFake(t, conn, ctx)
	if _, err := promptFake(t, conn, ctx); err != nil {
		t.Fatalf("prompt: %v", err)
	}
	tc := client.ups()[0].ToolCall
	if tc == nil || len(tc.Content[0].Content.Content.Text.Text) != 200*1024 {
		t.Fatalf("huge update = %+v", tc)
	}
}

// slow_cancel's 12 s delay is exercised by the supervisor tests; here a second
// cancel releases the prompt at once.
func TestFakeAgentSlowCancelSecondCancelReleases(t *testing.T) {
	conn, _, _, ctx := startFake(t, "slow_cancel")
	initFake(t, conn, ctx)
	sess, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir(), McpServers: []acp.McpServer{}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan acp.PromptResponse, 1)
	go func() {
		r, _ := conn.Prompt(ctx, acp.PromptRequest{SessionId: sess.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
		done <- r
	}()
	time.Sleep(200 * time.Millisecond)
	_ = conn.Cancel(ctx, acp.CancelNotification{SessionId: sess.SessionId})
	select {
	case <-done:
		t.Fatal("prompt returned after first cancel")
	case <-time.After(500 * time.Millisecond):
	}
	_ = conn.Cancel(ctx, acp.CancelNotification{SessionId: sess.SessionId})
	select {
	case r := <-done:
		if r.StopReason != acp.StopReasonCancelled {
			t.Fatalf("stop reason = %q", r.StopReason)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("prompt not released by second cancel")
	}
}
