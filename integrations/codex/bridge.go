package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

const (
	PinnedVersion = "0.153.4"
	LunaModel     = "gpt-5.6-luna"
	SolModel      = "gpt-5.6-sol"
	MediumEffort  = "medium"
)

type RPC interface {
	Call(context.Context, string, any, any) error
	Notify(string, any) error
}

type Model struct {
	ID                        string            `json:"id"`
	Model                     string            `json:"model"`
	DisplayName               string            `json:"displayName"`
	Hidden                    bool              `json:"hidden"`
	DefaultReasoningEffort    string            `json:"defaultReasoningEffort"`
	SupportedReasoningEfforts []ReasoningOption `json:"supportedReasoningEfforts"`
}

type ReasoningOption struct {
	ReasoningEffort string `json:"reasoningEffort"`
}

type Status struct {
	Authentication string  `json:"authentication"`
	APIKey         bool    `json:"api_key"`
	LunaAvailable  bool    `json:"luna_available"`
	SolAvailable   bool    `json:"sol_available"`
	Models         []Model `json:"models"`
}

type ThreadStatus struct {
	Type        string   `json:"type"`
	ActiveFlags []string `json:"activeFlags,omitempty"`
}

type Thread struct {
	ID              string       `json:"id"`
	Name            *string      `json:"name"`
	Preview         string       `json:"preview"`
	Cwd             string       `json:"cwd"`
	Model           *string      `json:"model"`
	ReasoningEffort *string      `json:"reasoningEffort"`
	Status          ThreadStatus `json:"status"`
	CreatedAt       int64        `json:"createdAt"`
	UpdatedAt       int64        `json:"updatedAt"`
}

type ThreadPage struct {
	Data       []Thread `json:"data"`
	NextCursor string   `json:"nextCursor"`
}

type TurnEntry struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Raw    json.RawMessage `json:"-"`
}

type TurnPage struct {
	Data       []json.RawMessage `json:"data"`
	NextCursor string            `json:"nextCursor"`
}

type ItemEntry struct {
	ThreadID string          `json:"threadId"`
	TurnID   string          `json:"turnId"`
	Item     json.RawMessage `json:"item"`
}

type ItemPage struct {
	Data       []ItemEntry `json:"data"`
	NextCursor string      `json:"nextCursor"`
}

type Activity struct {
	Kind  string          `json:"kind"`
	Title string          `json:"title"`
	Raw   json.RawMessage `json:"raw"`
}

type Bridge struct {
	rpc   RPC
	mu    sync.RWMutex
	state Status
	owned map[string]bool
}

func NewBridge(rpc RPC) *Bridge { return &Bridge{rpc: rpc, owned: map[string]bool{}} }

func (b *Bridge) Initialize(ctx context.Context) (Status, error) {
	var initialized struct {
		UserAgent string `json:"userAgent"`
	}
	if err := b.rpc.Call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "project-zero", "title": "Project Zero", "version": "0.3.0"}}, &initialized); err != nil {
		return Status{}, err
	}
	if initialized.UserAgent == "" {
		return Status{}, fmt.Errorf("codex initialize response missing userAgent")
	}
	if err := b.rpc.Notify("initialized", nil); err != nil {
		return Status{}, err
	}
	var account struct {
		Account *struct {
			Type string `json:"type"`
		} `json:"account"`
		RequiresOpenAIAuth bool `json:"requiresOpenaiAuth"`
	}
	if err := b.rpc.Call(ctx, "account/read", map[string]bool{"refreshToken": false}, &account); err != nil {
		return Status{}, err
	}
	if account.Account == nil || account.Account.Type != "chatgpt" {
		return Status{}, fmt.Errorf("codex authentication must be ChatGPT-backed; API keys and other providers are rejected")
	}
	var models struct {
		Data []Model `json:"data"`
	}
	if err := b.rpc.Call(ctx, "model/list", map[string]any{"limit": 100, "includeHidden": false}, &models); err != nil {
		return Status{}, err
	}
	state := Status{Authentication: "chatgpt", APIKey: false, Models: models.Data}
	for _, model := range models.Data {
		if model.Hidden || !supportsEffort(model, MediumEffort) {
			continue
		}
		if model.Model == LunaModel {
			state.LunaAvailable = true
		}
		if model.Model == SolModel {
			state.SolAvailable = true
		}
	}
	if !state.LunaAvailable || !state.SolAvailable {
		return Status{}, fmt.Errorf("required exact Codex models with medium reasoning are unavailable; no fallback is permitted")
	}
	b.mu.Lock()
	b.state = state
	b.mu.Unlock()
	return state, nil
}

func supportsEffort(model Model, effort string) bool {
	for _, option := range model.SupportedReasoningEfforts {
		if option.ReasoningEffort == effort {
			return true
		}
	}
	return false
}

func (b *Bridge) Status() Status { b.mu.RLock(); defer b.mu.RUnlock(); return b.state }

func (b *Bridge) ListThreads(ctx context.Context, archived bool, cursor string) (ThreadPage, error) {
	params := map[string]any{"archived": archived, "limit": 100, "useStateDbOnly": true}
	if cursor != "" {
		params["cursor"] = cursor
	}
	var page ThreadPage
	err := b.rpc.Call(ctx, "thread/list", params, &page)
	return page, err
}

func (b *Bridge) ReadThread(ctx context.Context, id string) (Thread, error) {
	var response struct {
		Thread Thread `json:"thread"`
	}
	err := b.rpc.Call(ctx, "thread/read", map[string]any{"threadId": id, "includeTurns": false}, &response)
	return response.Thread, err
}

func (b *Bridge) ListTurns(ctx context.Context, threadID, cursor string) (TurnPage, error) {
	params := map[string]any{"threadId": threadID, "limit": 20, "sortDirection": "desc"}
	if cursor != "" {
		params["cursor"] = cursor
	}
	var page TurnPage
	err := b.rpc.Call(ctx, "thread/turns/list", params, &page)
	return page, err
}

func (b *Bridge) ListItems(ctx context.Context, threadID, turnID, cursor string) (ItemPage, error) {
	params := map[string]any{"threadId": threadID, "limit": 100, "sortDirection": "asc"}
	if turnID != "" {
		params["turnId"] = turnID
	}
	if cursor != "" {
		params["cursor"] = cursor
	}
	var page ItemPage
	err := b.rpc.Call(ctx, "thread/items/list", params, &page)
	return page, err
}

func (b *Bridge) CanMutate(thread Thread) bool {
	if thread.Status.Type != "active" {
		return true
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.owned[thread.ID]
}

func (b *Bridge) markOwned(threadID string) { b.mu.Lock(); b.owned[threadID] = true; b.mu.Unlock() }

func NormalizeItem(raw json.RawMessage) Activity {
	var header struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &header) != nil {
		return Activity{Kind: "unknown", Title: "Malformed Codex item", Raw: raw}
	}
	known := map[string]string{
		"agentMessage": "Agent message", "commandExecution": "Command", "fileChange": "File change", "plan": "Plan", "reasoning": "Reasoning", "userMessage": "User message", "turnDiff": "Diff",
	}
	if title, ok := known[header.Type]; ok {
		return Activity{Kind: header.Type, Title: title, Raw: raw}
	}
	return Activity{Kind: "unknown", Title: "Unsupported Codex item", Raw: raw}
}
