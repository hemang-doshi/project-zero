// Package fakeagent is a scripted ACP agent used by the agents package tests.
// The test binary re-executes itself and calls Serve on stdio; each script name
// selects a fixed, deterministic behaviour (see scripts.go).
package fakeagent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

// slowCancelDelay is how long slow_cancel ignores the first session/cancel.
const slowCancelDelay = 12 * time.Second

// slowNewDelay is how long slow_new takes to answer session/new.
const slowNewDelay = 500 * time.Millisecond

// messageID is the shared (UUID-format) id of every message the fake streams.
const messageID = "00000000-0000-4000-8000-000000000001"

type agent struct {
	script string
	conn   *acp.AgentSideConnection

	mu      sync.Mutex
	caps    acp.ClientCapabilities
	cancels int
	release chan struct{} // slow_cancel, slow_end: closed when the prompt may finish
	model   string        // models, slow_new: current "model" config value
	stalled chan struct{} // stall: closed after initialize; input is never read again
}

// stallReader blocks forever once stalled is closed, so the peer's writes back
// up and the process never sees stdin EOF.
type stallReader struct {
	r       io.Reader
	stalled chan struct{}
}

func (s stallReader) Read(p []byte) (int, error) {
	select {
	case <-s.stalled:
		for { // sleep, not select{}: the runtime would abort a fully blocked process
			time.Sleep(time.Hour)
		}
	default:
		return s.r.Read(p)
	}
}

// spawnChild starts a long-lived child that inherits stdout, reports its pid
// as "child:<pid>", then exits without answering the prompt.
func spawnChild(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	exe, err := os.Executable()
	if err != nil {
		return acp.PromptResponse{}, err
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "ZERO_FAKE_AGENT=sleep")
	cmd.Stdout = os.Stdout
	if err := cmd.Start(); err != nil {
		return acp.PromptResponse{}, err
	}
	_ = a.chunk(ctx, sid, "child:"+strconv.Itoa(cmd.Process.Pid))
	os.Exit(0)
	return acp.PromptResponse{}, nil
}

var (
	_ acp.Agent       = (*agent)(nil)
	_ acp.AgentLoader = (*agent)(nil)
)

// Serve runs the named script as an ACP agent over in/out until the peer
// disconnects. An unknown script is an error.
func Serve(script string, in io.Reader, out io.Writer) error {
	if script == "sleep" { // spawn_child's long-lived child
		time.Sleep(time.Minute)
		return nil
	}
	if script == "crash_start" { // exits before answering initialize
		return fmt.Errorf("crash_start")
	}
	if _, ok := scripts[script]; !ok {
		return fmt.Errorf("unknown fake agent script %q", script)
	}
	if script == "malformed" {
		if _, err := io.WriteString(out, "{not json\n"); err != nil {
			return err
		}
	}
	a := &agent{script: script, release: make(chan struct{}), stalled: make(chan struct{}), model: "fast"}
	if script == "stall" {
		in = stallReader{in, a.stalled}
	}
	a.conn = acp.NewAgentSideConnection(a, out, in)
	<-a.conn.Done()
	return nil
}

func (a *agent) Initialize(_ context.Context, p acp.InitializeRequest) (acp.InitializeResponse, error) {
	a.mu.Lock()
	a.caps = p.ClientCapabilities
	a.mu.Unlock()
	if a.script == "stall" {
		close(a.stalled)
	}
	if a.script == "slow_init" {
		time.Sleep(3 * time.Second)
	}
	resp := acp.InitializeResponse{
		ProtocolVersion:   acp.ProtocolVersionNumber,
		AgentCapabilities: acp.AgentCapabilities{LoadSession: a.script == "load" || a.script == "load_crash"},
		AgentInfo:         &acp.Implementation{Name: "zero-fake-agent", Version: "0.0.0"},
	}
	if a.script == "auth" {
		resp.AuthMethods = []acp.AuthMethod{{Agent: &acp.AuthMethodAgent{Id: "claude-ai-login", Name: "Claude AI login"}}}
	}
	switch a.script {
	case "auth_terminal":
		resp.AuthMethods = []acp.AuthMethod{{Terminal: &acp.AuthMethodTerminalInline{Id: "term", Name: "Terminal", Type: "terminal", Args: []string{"--login"}}}}
	case "auth_env":
		resp.AuthMethods = []acp.AuthMethod{{EnvVar: &acp.AuthMethodEnvVarInline{Id: "key", Name: "API key", Type: "env_var",
			Vars: []acp.AuthEnvVar{{Name: "FAKE_API_KEY"}}}}}
	}
	return resp, nil
}

func (a *agent) Authenticate(context.Context, acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, nil
}

func (a *agent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	switch a.script {
	case "auth":
		return acp.NewSessionResponse{}, acp.NewAuthRequired(nil)
	case "slow_new":
		time.Sleep(slowNewDelay)
	}
	return acp.NewSessionResponse{SessionId: "sess-1", ConfigOptions: a.sessionConfig()}, nil
}

// sessionConfig advertises, for models and slow_new, a "model"-category
// select option with values fast and smart.
func (a *agent) sessionConfig() []acp.SessionConfigOption {
	if a.script != "models" && a.script != "slow_new" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return []acp.SessionConfigOption{{Select: &acp.SessionConfigOptionSelect{
		Id:           "model",
		Name:         "Model",
		Type:         "select",
		Category:     acp.Ptr(acp.SessionConfigOptionCategoryModel),
		CurrentValue: acp.SessionConfigValueId(a.model),
		Options: acp.SessionConfigSelectOptions{Ungrouped: &acp.SessionConfigSelectOptionsUngrouped{
			{Name: "Fast", Value: "fast"},
			{Name: "Smart", Value: "smart"},
		}},
	}}}
}

func (a *agent) LoadSession(ctx context.Context, p acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	if err := a.chunk(ctx, p.SessionId, "replayed:"+string(p.SessionId)); err != nil {
		return acp.LoadSessionResponse{}, err
	}
	return acp.LoadSessionResponse{}, nil
}

func (a *agent) Prompt(ctx context.Context, p acp.PromptRequest) (acp.PromptResponse, error) {
	return scripts[a.script](ctx, a, p.SessionId)
}

// Cancel implements slow_cancel: the first cancel is ignored for
// slowCancelDelay, after which the pending prompt returns "cancelled"; a second
// cancel releases it immediately. Other scripts ignore cancel.
func (a *agent) Cancel(context.Context, acp.CancelNotification) error {
	if a.script == "slow_end" {
		a.releasePrompt()
		return nil
	}
	if a.script != "slow_cancel" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancels++
	switch a.cancels {
	case 1:
		time.AfterFunc(slowCancelDelay, a.releasePrompt)
	case 2:
		go a.releasePrompt()
	}
	return nil
}

func (a *agent) releasePrompt() {
	a.mu.Lock()
	defer a.mu.Unlock()
	select {
	case <-a.release:
	default:
		close(a.release)
	}
}

func (a *agent) CloseSession(context.Context, acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	return acp.CloseSessionResponse{}, nil
}
func (a *agent) ListSessions(context.Context, acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, nil
}
func (a *agent) Logout(context.Context, acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, nil
}
func (a *agent) ResumeSession(context.Context, acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, nil
}
func (a *agent) SetSessionConfigOption(_ context.Context, r acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	if v := r.ValueId; v != nil && v.ConfigId == "model" {
		a.mu.Lock()
		a.model = string(v.Value)
		a.mu.Unlock()
	}
	return acp.SetSessionConfigOptionResponse{}, nil
}
func (a *agent) SetSessionMode(context.Context, acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, nil
}

// update sends one session/update notification.
func (a *agent) update(ctx context.Context, sid acp.SessionId, u acp.SessionUpdate) error {
	return a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: sid, Update: u})
}

// chunk streams one agent_message_chunk carrying the shared messageId.
func (a *agent) chunk(ctx context.Context, sid acp.SessionId, text string) error {
	u := acp.UpdateAgentMessageText(text)
	u.AgentMessageChunk.MessageId = acp.Ptr(messageID)
	return a.update(ctx, sid, u)
}

func (a *agent) clientCapsJSON() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, _ := json.Marshal(a.caps)
	return string(b)
}
