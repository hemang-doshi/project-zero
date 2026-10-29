package agents

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	acp "github.com/coder/acp-go-sdk"

	"projectzero.local/zero/core/release"
)

// maxTrackedTools bounds the per-adapter tool-call memory used to enrich
// permission requests; tool calls that never finish would otherwise leak.
const maxTrackedTools = 1024

type toolInfo struct {
	kind, title, command string
	paths                []string
}

// ACPAdapter runs one ACP agent process over stdio.
type ACPAdapter struct {
	name string
	cfg  AdapterConfig
	cb   Callbacks

	mu     sync.Mutex
	cmd    *exec.Cmd
	conn   *acp.ClientSideConnection
	stdin  io.Closer
	stdout *os.File
	active map[AgentSessionID]int
	tools  map[acp.ToolCallId]toolInfo
	closed bool

	exited     chan error
	done       chan struct{}
	closeOnce  sync.Once
	stdoutOnce sync.Once
}

var _ Adapter = (*ACPAdapter)(nil)

func NewACPAdapter(name string, cfg AdapterConfig, cb Callbacks) *ACPAdapter {
	return &ACPAdapter{name: name, cfg: cfg, cb: cb,
		active: map[AgentSessionID]int{}, tools: map[acp.ToolCallId]toolInfo{},
		exited: make(chan error, 1), done: make(chan struct{})}
}

// Exited receives the process exit error (nil on clean exit) once, then closes.
func (a *ACPAdapter) Exited() <-chan error { return a.exited }

func (a *ACPAdapter) Start(ctx context.Context) (Capabilities, error) {
	a.mu.Lock()
	if a.cmd != nil || a.closed {
		a.mu.Unlock()
		return Capabilities{}, fmt.Errorf("agent %s: already started", a.name)
	}
	cmd := exec.Command(a.cfg.Command, a.cfg.Args...)
	cmd.Env = a.cfg.Environ(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		a.mu.Unlock()
		return Capabilities{}, fmt.Errorf("agent %s: %w", a.name, err)
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		_ = stdin.Close()
		a.mu.Unlock()
		return Capabilities{}, fmt.Errorf("agent %s: %w", a.name, err)
	}
	cmd.Stdout = pw
	if err := cmd.Start(); err != nil {
		_, _ = pr.Close(), pw.Close()
		a.mu.Unlock()
		return Capabilities{}, fmt.Errorf("agent %s: start: %w", a.name, err)
	}
	_ = pw.Close()
	a.cmd, a.stdin, a.stdout = cmd, stdin, pr
	a.conn = acp.NewClientSideConnection((*acpClient)(a), stdin, pr)
	// The SDK logs raw lines it cannot parse; they may carry prompt text.
	a.conn.SetLogger(slog.New(slog.DiscardHandler))
	conn := a.conn
	a.mu.Unlock()
	pid := cmd.Process.Pid
	go func() {
		err := cmd.Wait()
		// Reap the whole group: grandchildren would outlive the agent and hold
		// stdout open, so in-flight requests would never see EOF.
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		close(a.done)
		a.exited <- err
		close(a.exited)
		// Let the reader drain what the agent wrote, then force EOF in case a
		// process outside the group still holds the pipe.
		select {
		case <-conn.Done():
		case <-time.After(time.Second):
		}
		a.closeStdout()
	}()

	resp, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{
			Fs:       acp.FileSystemCapabilities{ReadTextFile: false, WriteTextFile: false},
			Terminal: false,
		},
		ClientInfo: &acp.Implementation{Name: "project-zero", Version: release.Current().Version},
	})
	if err != nil {
		_ = a.Close()
		return Capabilities{}, a.fail("initialize", err)
	}
	caps := Capabilities{LoadSession: resp.AgentCapabilities.LoadSession, Image: resp.AgentCapabilities.PromptCapabilities.Image,
		AuthMethods: []AuthMethod{}}
	for _, m := range resp.AuthMethods {
		switch {
		case m.Agent != nil:
			caps.AuthMethods = append(caps.AuthMethods, AuthMethod{ID: m.Agent.Id, Type: "agent"})
		case m.EnvVar != nil:
			caps.AuthMethods = append(caps.AuthMethods, AuthMethod{ID: m.EnvVar.Id, Type: "env_var"})
		case m.Terminal != nil:
			argv := append(append([]string{a.cfg.Command}, a.cfg.Args...), m.Terminal.Args...)
			caps.AuthMethods = append(caps.AuthMethods, AuthMethod{ID: m.Terminal.Id, Type: "terminal", Command: strings.Join(argv, " ")})
		}
	}
	return caps, nil
}

func (a *ACPAdapter) connection() (*acp.ClientSideConnection, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn == nil || a.closed {
		return nil, fmt.Errorf("agent %s: not running", a.name)
	}
	return a.conn, nil
}

// fail maps an SDK error; RequestError data is dropped because agents may echo
// request content in it.
func (a *ACPAdapter) fail(op string, err error) error {
	var re *acp.RequestError
	if errors.As(err, &re) {
		if re.Code == -32000 {
			return fmt.Errorf("agent %s %s: %w", a.name, op, ErrAuthRequired)
		}
		return fmt.Errorf("agent %s %s: code %d: %s", a.name, op, re.Code, re.Message)
	}
	return fmt.Errorf("agent %s %s: %w", a.name, op, err)
}

func (a *ACPAdapter) NewSession(ctx context.Context, cwd string) (AgentSessionID, []ConfigOption, error) {
	conn, err := a.connection()
	if err != nil {
		return "", nil, err
	}
	resp, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	if err != nil {
		return "", nil, a.fail("session/new", err)
	}
	return AgentSessionID(resp.SessionId), configOptions(resp.ConfigOptions), nil
}

func (a *ACPAdapter) LoadSession(ctx context.Context, id AgentSessionID, cwd string) ([]ConfigOption, error) {
	conn, err := a.connection()
	if err != nil {
		return nil, err
	}
	resp, err := conn.LoadSession(ctx, acp.LoadSessionRequest{SessionId: acp.SessionId(id), Cwd: cwd, McpServers: []acp.McpServer{}})
	if err != nil {
		return nil, a.fail("session/load", err)
	}
	return configOptions(resp.ConfigOptions), nil
}

func (a *ACPAdapter) Prompt(ctx context.Context, id AgentSessionID, blocks []Block) (StopReason, error) {
	conn, err := a.connection()
	if err != nil {
		return "", err
	}
	content := make([]acp.ContentBlock, 0, len(blocks))
	for _, b := range blocks {
		switch b.Type {
		case "text":
			content = append(content, acp.TextBlock(b.Text))
		case "image":
			content = append(content, acp.ImageBlock(base64.StdEncoding.EncodeToString(b.Data), b.MimeType))
		case "resource_link":
			rl := acp.ResourceLinkBlock(path.Base(b.URI), b.URI)
			if b.MimeType != "" {
				rl.ResourceLink.MimeType = &b.MimeType
			}
			content = append(content, rl)
		default:
			return "", fmt.Errorf("agent %s: unsupported block type %q", a.name, b.Type)
		}
	}
	a.track(id, 1)
	defer a.track(id, -1)
	resp, err := conn.Prompt(ctx, acp.PromptRequest{SessionId: acp.SessionId(id), Prompt: content})
	if err != nil {
		return "", a.fail("session/prompt", err)
	}
	return StopReason(resp.StopReason), nil
}

func (a *ACPAdapter) track(id AgentSessionID, d int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active[id] += d; a.active[id] <= 0 {
		delete(a.active, id)
	}
}

func (a *ACPAdapter) Cancel(ctx context.Context, id AgentSessionID) error {
	conn, err := a.connection()
	if err != nil {
		return err
	}
	if err := conn.Cancel(ctx, acp.CancelNotification{SessionId: acp.SessionId(id)}); err != nil {
		return a.fail("session/cancel", err)
	}
	return nil
}

func (a *ACPAdapter) SetConfigOption(ctx context.Context, id AgentSessionID, option, value string) error {
	conn, err := a.connection()
	if err != nil {
		return err
	}
	_, err = conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: acp.SessionId(id), ConfigId: acp.SessionConfigId(option), Value: acp.SessionConfigValueId(value)}})
	if err != nil {
		return a.fail("session/set_config_option", err)
	}
	return nil
}

// Authenticate runs the agent's advertised auth method; Zero never sees tokens.
func (a *ACPAdapter) Authenticate(ctx context.Context, method string) error {
	conn, err := a.connection()
	if err != nil {
		return err
	}
	if _, err := conn.Authenticate(ctx, acp.AuthenticateRequest{MethodId: method}); err != nil {
		return a.fail("authenticate", err)
	}
	return nil
}

func (a *ACPAdapter) closeStdout() {
	a.stdoutOnce.Do(func() { _ = a.stdout.Close() })
}

// Close cancels active prompts, closes stdin, waits up to 2 s for exit, then
// kills the process group. It returns within about 2.5 s and is idempotent.
func (a *ACPAdapter) Close() error {
	a.closeOnce.Do(func() {
		a.mu.Lock()
		a.closed = true
		cmd, conn, stdin := a.cmd, a.conn, a.stdin
		active := make([]AgentSessionID, 0, len(a.active))
		for id := range a.active {
			active = append(active, id)
		}
		a.mu.Unlock()
		if cmd == nil {
			return
		}
		// The SDK writes without a deadline under one lock, so a hung agent can
		// block a cancel indefinitely; closing stdin below unblocks it.
		sent := make(chan struct{})
		go func() {
			defer close(sent)
			for _, id := range active {
				_ = conn.Cancel(context.Background(), acp.CancelNotification{SessionId: acp.SessionId(id)})
			}
		}()
		select {
		case <-sent:
		case <-time.After(500 * time.Millisecond):
		}
		_ = stdin.Close()
		select {
		case <-a.done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-a.done
		}
		a.closeStdout()
	})
	return nil
}

// acpClient is the client side of the connection; a separate type keeps the
// acp.Client methods off ACPAdapter's API.
type acpClient ACPAdapter

func (c *acpClient) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	a := (*ACPAdapter)(c)
	k, d := a.mapUpdate(n.Update)
	if a.cb.Update != nil {
		a.cb.Update(AgentSessionID(n.SessionId), k, d)
	}
	return nil
}

func (c *acpClient) RequestPermission(ctx context.Context, r acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	a := (*ACPAdapter)(c)
	cancelled := acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Cancelled: &acp.RequestPermissionOutcomeCancelled{}}}
	if a.cb.Permission == nil {
		return cancelled, nil
	}
	opt, no := a.cb.Permission(ctx, AgentSessionID(r.SessionId), a.permissionRequest(r))
	if no {
		return cancelled, nil
	}
	return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{
		Selected: &acp.RequestPermissionOutcomeSelected{OptionId: acp.PermissionOptionId(opt)}}}, nil
}

func (*acpClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, acp.NewMethodNotFound("fs/read_text_file")
}
func (*acpClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, acp.NewMethodNotFound("fs/write_text_file")
}
func (*acpClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, acp.NewMethodNotFound("terminal/create")
}
func (*acpClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, acp.NewMethodNotFound("terminal/kill")
}
func (*acpClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, acp.NewMethodNotFound("terminal/output")
}
func (*acpClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, acp.NewMethodNotFound("terminal/release")
}
func (*acpClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, acp.NewMethodNotFound("terminal/wait_for_exit")
}

func (a *ACPAdapter) mapUpdate(u acp.SessionUpdate) (Kind, any) {
	switch {
	case u.UserMessageChunk != nil:
		return KindUser, userData(u.UserMessageChunk.Content)
	case u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil:
		m := u.AgentMessageChunk
		return KindAgent, AgentData{MessageID: deref(m.MessageId), Text: m.Content.Text.Text}
	case u.AgentThoughtChunk != nil && u.AgentThoughtChunk.Content.Text != nil:
		return KindThought, ThoughtData{Text: u.AgentThoughtChunk.Content.Text.Text}
	case u.ToolCall != nil:
		t := u.ToolCall
		return KindTool, a.toolData(t.ToolCallId, string(t.Kind), t.Title, string(t.Status), t.Locations, t.Content, t.RawInput, t.RawOutput)
	case u.ToolCallUpdate != nil:
		t := u.ToolCallUpdate
		return KindToolUpdate, a.toolData(t.ToolCallId, string(deref(t.Kind)), deref(t.Title), string(deref(t.Status)),
			t.Locations, t.Content, t.RawInput, t.RawOutput)
	case u.Plan != nil:
		return KindPlan, PlanData{Entries: planEntries(u.Plan.Entries)}
	case u.PlanUpdate != nil && u.PlanUpdate.Plan.Items != nil:
		return KindPlan, PlanData{Entries: planEntries(u.PlanUpdate.Plan.Items.Entries)}
	case u.AvailableCommandsUpdate != nil:
		cmds := make([]Command, 0, len(u.AvailableCommandsUpdate.AvailableCommands))
		for _, c := range u.AvailableCommandsUpdate.AvailableCommands {
			cmd := Command{Name: c.Name, Description: c.Description}
			if c.Input != nil && c.Input.Unstructured != nil {
				cmd.Hint = c.Input.Unstructured.Hint
			}
			cmds = append(cmds, cmd)
		}
		return KindInfo, InfoData{Commands: cmds}
	case u.SessionInfoUpdate != nil && u.SessionInfoUpdate.Title != nil:
		return KindInfo, InfoData{Title: *u.SessionInfoUpdate.Title}
	case u.UsageUpdate != nil:
		d := UsageData{Used: int64(u.UsageUpdate.Used), Size: int64(u.UsageUpdate.Size)}
		if c := u.UsageUpdate.Cost; c != nil {
			d.Cost = &Cost{Amount: c.Amount, Currency: c.Currency}
		}
		return KindUsage, d
	case u.ConfigOptionUpdate != nil:
		return KindConfig, ConfigData{Options: configOptions(u.ConfigOptionUpdate.ConfigOptions)}
	}
	return KindUnknown, UnknownData{Type: updateType(u)}
}

// updateType returns only the wire discriminator; the payload is never kept.
func updateType(u acp.SessionUpdate) string {
	var v struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	if b, err := json.Marshal(u); err == nil && json.Unmarshal(b, &v) == nil && v.SessionUpdate != "" {
		return v.SessionUpdate
	}
	return "unknown"
}

func userData(c acp.ContentBlock) UserData {
	switch {
	case c.Text != nil:
		return UserData{Text: c.Text.Text}
	case c.Image != nil:
		return UserData{Attachments: []Attachment{{Type: "image", URI: deref(c.Image.Uri), MIMEType: c.Image.MimeType}}}
	case c.ResourceLink != nil:
		return UserData{Attachments: []Attachment{{Type: "resource_link", URI: c.ResourceLink.Uri,
			MIMEType: deref(c.ResourceLink.MimeType), Name: c.ResourceLink.Name}}}
	}
	return UserData{}
}

func (a *ACPAdapter) toolData(id acp.ToolCallId, kind, title, status string, locs []acp.ToolCallLocation,
	content []acp.ToolCallContent, rawIn, rawOut any) ToolData {
	a.mu.Lock()
	info := a.tools[id]
	if kind != "" {
		info.kind = kind
	}
	if title != "" {
		info.title = title
	}
	if c := rawCommand(rawIn); c != "" {
		info.command = c
	}
	if len(locs) > 0 {
		info.paths = locationPaths(locs)
	}
	if status == string(acp.ToolCallStatusCompleted) || status == string(acp.ToolCallStatusFailed) {
		delete(a.tools, id)
	} else {
		if len(a.tools) >= maxTrackedTools {
			clear(a.tools)
		}
		a.tools[id] = info
	}
	a.mu.Unlock()

	d := ToolData{ToolCallID: string(id), Title: title, Kind: kind, Status: status}
	for _, l := range locs {
		d.Locations = append(d.Locations, Location{Path: l.Path, Line: l.Line})
	}
	exit := exitCode(rawOut)
	for _, c := range content {
		switch {
		case c.Diff != nil:
			d.Content = append(d.Content, ToolContent{Type: "diff", Path: c.Diff.Path, OldText: deref(c.Diff.OldText), NewText: c.Diff.NewText})
		case c.Content != nil && c.Content.Content.Text != nil:
			txt := c.Content.Content.Text.Text
			if info.kind == string(acp.ToolKindExecute) {
				d.Content = append(d.Content, ToolContent{Type: "terminal", Output: txt, ExitCode: exit})
			} else {
				d.Content = append(d.Content, ToolContent{Type: "text", Text: txt})
			}
		}
	}
	return d
}

func (a *ACPAdapter) permissionRequest(r acp.RequestPermissionRequest) PermissionRequest {
	t := r.ToolCall
	a.mu.Lock()
	info := a.tools[t.ToolCallId]
	a.mu.Unlock()
	if t.Kind != nil {
		info.kind = string(*t.Kind)
	}
	if t.Title != nil {
		info.title = *t.Title
	}
	if c := rawCommand(t.RawInput); c != "" {
		info.command = c
	}
	if len(t.Locations) > 0 {
		info.paths = locationPaths(t.Locations)
	}
	p := PermissionRequest{ID: requestID(), ToolCallID: string(t.ToolCallId), Title: info.title, ToolKind: info.kind, Paths: info.paths}
	if info.kind == string(acp.ToolKindExecute) {
		p.Command = info.command
		if p.Command == "" {
			p.Command = info.title
		}
	}
	for _, o := range r.Options {
		p.Options = append(p.Options, PermissionOption{ID: string(o.OptionId), Name: o.Name, Kind: string(o.Kind)})
	}
	return p
}

func requestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func rawCommand(raw any) string {
	if m, ok := raw.(map[string]any); ok {
		if s, ok := m["command"].(string); ok {
			return s
		}
	}
	return ""
}

func exitCode(raw any) *int {
	if m, ok := raw.(map[string]any); ok {
		for _, k := range []string{"exitCode", "exit_code"} {
			if f, ok := m[k].(float64); ok {
				n := int(f)
				return &n
			}
		}
	}
	return nil
}

func locationPaths(locs []acp.ToolCallLocation) []string {
	out := make([]string, 0, len(locs))
	for _, l := range locs {
		out = append(out, l.Path)
	}
	return out
}

func planEntries(es []acp.PlanEntry) []PlanEntry {
	out := make([]PlanEntry, 0, len(es))
	for _, e := range es {
		out = append(out, PlanEntry{Content: e.Content, Priority: string(e.Priority), Status: string(e.Status)})
	}
	return out
}

// configOptions maps select options; boolean options are skipped because
// SetConfigOption only sends value ids.
func configOptions(opts []acp.SessionConfigOption) []ConfigOption {
	out := make([]ConfigOption, 0, len(opts))
	for _, o := range opts {
		s := o.Select
		if s == nil {
			continue
		}
		c := ConfigOption{ID: string(s.Id), Name: s.Name, Category: string(deref(s.Category)), CurrentValue: string(s.CurrentValue), Values: []ConfigValue{}}
		var vals []acp.SessionConfigSelectOption
		if s.Options.Ungrouped != nil {
			vals = *s.Options.Ungrouped
		}
		if s.Options.Grouped != nil {
			for _, g := range *s.Options.Grouped {
				vals = append(vals, g.Options...)
			}
		}
		for _, v := range vals {
			c.Values = append(c.Values, ConfigValue{Value: string(v.Value), Name: v.Name})
		}
		out = append(out, c)
	}
	return out
}

func deref[T any](p *T) T {
	var z T
	if p == nil {
		return z
	}
	return *p
}
