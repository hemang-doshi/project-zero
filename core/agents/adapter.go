package agents

import (
	"context"
	"errors"
)

// Adapter is one agent process speaking a session protocol. Updates and
// permission requests arrive through the Callbacks given at construction.
type Adapter interface {
	Start(ctx context.Context) (Capabilities, error)
	// NewSession and LoadSession return the session's advertised config options.
	NewSession(ctx context.Context, cwd string) (AgentSessionID, []ConfigOption, error)
	LoadSession(ctx context.Context, id AgentSessionID, cwd string) ([]ConfigOption, error) // only when Capabilities.LoadSession
	Prompt(ctx context.Context, id AgentSessionID, blocks []Block) (StopReason, error)
	Cancel(ctx context.Context, id AgentSessionID) error
	SetConfigOption(ctx context.Context, id AgentSessionID, option, value string) error
	Close() error
}

type Capabilities struct {
	LoadSession bool         `json:"loadSession"`
	Image       bool         `json:"image"`
	AuthMethods []AuthMethod `json:"authMethods"` // never nil once reported
}

// AuthMethod is one advertised login method; Type is agent, terminal or env_var.
type AuthMethod struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Command string `json:"-"` // terminal: the command line the user runs to log in
}

// Block is one prompt content item: text, image (Data, MimeType) or
// resource_link (URI).
type Block struct {
	Type, Text, URI, MimeType string
	Data                      []byte
}

type StopReason string

type PermissionRequest struct {
	ID, ToolCallID, Title, ToolKind, Command string
	Paths                                    []string
	Options                                  []PermissionOption
}

type Callbacks struct {
	// Update is called synchronously, in the agent's notification order, on the
	// SDK's notification goroutine. It must not block: a full notification
	// queue closes the connection.
	Update func(AgentSessionID, Kind, any)
	// Permission returns the chosen option id, or cancelled=true.
	Permission func(context.Context, AgentSessionID, PermissionRequest) (optionID string, cancelled bool)
}

var ErrAuthRequired = errors.New("auth required")
