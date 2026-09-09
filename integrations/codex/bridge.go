package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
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
	Authentication string        `json:"authentication"`
	APIKey         bool          `json:"api_key"`
	LunaAvailable  bool          `json:"luna_available"`
	SolAvailable   bool          `json:"sol_available"`
	Models         []Model       `json:"models"`
	Usage          *UsageSummary `json:"usage,omitempty"`
}

type UsageSummary struct {
	PlanType           string `json:"plan_type,omitempty"`
	UsedPercent        *int   `json:"used_percent,omitempty"`
	ResetsAt           *int64 `json:"resets_at,omitempty"`
	WindowDurationMins *int64 `json:"window_duration_mins,omitempty"`
	AvailableResets    int    `json:"available_resets"`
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
	ID         string          `json:"id,omitempty"`
	Kind       string          `json:"kind"`
	Title      string          `json:"title"`
	Detail     string          `json:"detail,omitempty"`
	Status     string          `json:"status,omitempty"`
	DurationMS int64           `json:"duration_ms,omitempty"`
	Raw        json.RawMessage `json:"raw"`
}

type Workload string

type ModelSelection struct {
	Model  string `json:"model"`
	Effort string `json:"reasoning"`
}

const (
	LunaClassifier Workload = "luna_classifier"
	SolCoding      Workload = "sol_coding"
)

type StartedTurn struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type Bridge struct {
	rpc   RPC
	mu    sync.RWMutex
	state Status
	owned map[string]string
}

func NewBridge(rpc RPC) *Bridge { return &Bridge{rpc: rpc, owned: map[string]string{}} }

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
	var usage struct {
		RateLimits struct {
			PlanType string `json:"planType"`
			Primary  *struct {
				UsedPercent        int    `json:"usedPercent"`
				ResetsAt           *int64 `json:"resetsAt"`
				WindowDurationMins *int64 `json:"windowDurationMins"`
			} `json:"primary"`
		} `json:"rateLimits"`
		ResetCredits *struct {
			AvailableCount int `json:"availableCount"`
		} `json:"rateLimitResetCredits"`
	}
	if err := b.rpc.Call(ctx, "account/rateLimits/read", nil, &usage); err == nil {
		summary := &UsageSummary{PlanType: usage.RateLimits.PlanType}
		if usage.RateLimits.Primary != nil {
			used := usage.RateLimits.Primary.UsedPercent
			summary.UsedPercent, summary.ResetsAt, summary.WindowDurationMins = &used, usage.RateLimits.Primary.ResetsAt, usage.RateLimits.Primary.WindowDurationMins
		}
		if usage.ResetCredits != nil {
			summary.AvailableResets = usage.ResetCredits.AvailableCount
		}
		state.Usage = summary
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

func (b *Bridge) ListThreads(ctx context.Context, archived bool, cursor string, cwds []string) (ThreadPage, error) {
	params := map[string]any{"archived": archived, "limit": 100, "useStateDbOnly": true}
	if cursor != "" {
		params["cursor"] = cursor
	}
	if len(cwds) != 0 {
		params["cwd"] = cwds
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

func (b *Bridge) StartThread(ctx context.Context, workload Workload, cwd string, requested ModelSelection) (Thread, error) {
	if !filepath.IsAbs(cwd) {
		return Thread{}, fmt.Errorf("Codex cwd must be an absolute path")
	}
	selection, sandbox, approval, err := b.workloadSettings(workload, requested)
	if err != nil {
		return Thread{}, err
	}
	roots := []string{}
	if workload == SolCoding {
		roots = []string{cwd}
	}
	params := map[string]any{
		"model": selection.Model, "cwd": cwd, "sandbox": sandbox,
		"config":         map[string]any{"model_reasoning_effort": selection.Effort},
		"approvalPolicy": approval, "approvalsReviewer": "user",
		"allowProviderModelFallback": false, "dynamicTools": []any{},
		"environments": []any{}, "runtimeWorkspaceRoots": roots,
		"selectedCapabilityRoots": []any{},
	}
	if workload == LunaClassifier {
		params["ephemeral"] = true
		params["developerInstructions"] = "Return only the requested structured classification. Never request tools, files, capabilities, environments, network, or approvals."
	}
	var response struct {
		Thread Thread `json:"thread"`
		Model  string `json:"model"`
		Cwd    string `json:"cwd"`
	}
	if err := b.rpc.Call(ctx, "thread/start", params, &response); err != nil {
		return Thread{}, err
	}
	if response.Thread.ID == "" || response.Model != selection.Model || filepath.Clean(response.Cwd) != filepath.Clean(cwd) {
		return Thread{}, fmt.Errorf("Codex thread boundary mismatch")
	}
	b.markOwned(response.Thread.ID, cwd)
	return response.Thread, nil
}

func (b *Bridge) ClaimOwned(threadID, root string) error {
	if threadID == "" || !filepath.IsAbs(root) {
		return fmt.Errorf("invalid Codex thread binding")
	}
	b.markOwned(threadID, filepath.Clean(root))
	return nil
}

func (b *Bridge) ResumeThread(ctx context.Context, threadID string, workload Workload, cwd string, requested ModelSelection) (Thread, error) {
	if threadID == "" || !filepath.IsAbs(cwd) {
		return Thread{}, fmt.Errorf("invalid Codex resume boundary")
	}
	selection, sandbox, approval, err := b.workloadSettings(workload, requested)
	if err != nil {
		return Thread{}, err
	}
	roots := []string{}
	if workload == SolCoding {
		roots = []string{cwd}
	}
	params := map[string]any{
		"threadId": threadID, "excludeTurns": true,
		"model": selection.Model, "cwd": cwd, "sandbox": sandbox,
		"config":         map[string]any{"model_reasoning_effort": selection.Effort},
		"approvalPolicy": approval, "approvalsReviewer": "user",
		"environments": []any{}, "runtimeWorkspaceRoots": roots,
	}
	var response struct {
		Thread Thread `json:"thread"`
		Model  string `json:"model"`
		Cwd    string `json:"cwd"`
	}
	if err := b.rpc.Call(ctx, "thread/resume", params, &response); err != nil {
		return Thread{}, err
	}
	if response.Thread.ID != threadID || response.Model != selection.Model || filepath.Clean(response.Cwd) != filepath.Clean(cwd) {
		return Thread{}, fmt.Errorf("Codex resumed thread boundary mismatch")
	}
	b.markOwned(threadID, cwd)
	return response.Thread, nil
}

func (b *Bridge) workloadSettings(workload Workload, requested ModelSelection) (ModelSelection, string, string, error) {
	state := b.Status()
	switch workload {
	case LunaClassifier:
		if state.Authentication == "chatgpt" && state.LunaAvailable {
			return ModelSelection{Model: LunaModel, Effort: MediumEffort}, "read-only", "never", nil
		}
	case SolCoding:
		if state.Authentication != "chatgpt" {
			break
		}
		if requested.Model == "" && requested.Effort == "" && state.SolAvailable {
			return ModelSelection{Model: SolModel, Effort: MediumEffort}, "workspace-write", "on-request", nil
		}
		for _, model := range state.Models {
			if !model.Hidden && model.Model == requested.Model && supportsEffort(model, requested.Effort) {
				return requested, "workspace-write", "on-request", nil
			}
		}
	}
	return ModelSelection{}, "", "", fmt.Errorf("requested Codex model and reasoning effort are unavailable; no fallback is permitted")
}

func (b *Bridge) StartTurn(ctx context.Context, threadID, prompt, commandID string, workload Workload, requested ModelSelection, outputSchema any) (StartedTurn, error) {
	if threadID == "" || prompt == "" || len(prompt) > 64*1024 || commandID == "" {
		return StartedTurn{}, fmt.Errorf("invalid bounded Codex turn")
	}
	selection, _, approval, err := b.workloadSettings(workload, requested)
	if err != nil {
		return StartedTurn{}, err
	}
	params := map[string]any{
		"threadId":            threadID,
		"input":               []any{map[string]any{"type": "text", "text": prompt}},
		"clientUserMessageId": commandID,
		"model":               selection.Model, "effort": selection.Effort,
		"approvalPolicy": approval, "approvalsReviewer": "user",
		"environments": []any{}, "additionalContext": nil,
	}
	if workload == LunaClassifier {
		params["runtimeWorkspaceRoots"] = []any{}
		params["sandboxPolicy"] = map[string]any{"type": "readOnly", "networkAccess": false}
	} else {
		b.mu.RLock()
		root, owned := b.owned[threadID]
		b.mu.RUnlock()
		if !owned || root == "" {
			return StartedTurn{}, fmt.Errorf("externally active Codex thread is read-only")
		}
		params["cwd"] = root
		params["runtimeWorkspaceRoots"] = []string{root}
		params["sandboxPolicy"] = map[string]any{"type": "workspaceWrite", "writableRoots": []string{root}, "networkAccess": false, "excludeTmpdirEnvVar": false, "excludeSlashTmp": false}
	}
	if outputSchema != nil {
		params["outputSchema"] = outputSchema
	}
	var response struct {
		Turn StartedTurn `json:"turn"`
	}
	if err := b.rpc.Call(ctx, "turn/start", params, &response); err != nil {
		return StartedTurn{}, err
	}
	if response.Turn.ID == "" {
		return StartedTurn{}, fmt.Errorf("Codex turn response missing identity")
	}
	return response.Turn, nil
}

func (b *Bridge) SteerTurn(ctx context.Context, threadID, turnID, prompt, commandID string) error {
	if threadID == "" || turnID == "" || prompt == "" || commandID == "" {
		return fmt.Errorf("invalid Codex steer request")
	}
	b.mu.RLock()
	_, owned := b.owned[threadID]
	b.mu.RUnlock()
	if !owned {
		return fmt.Errorf("externally active Codex thread is read-only")
	}
	var response struct {
		TurnID string `json:"turnId"`
	}
	err := b.rpc.Call(ctx, "turn/steer", map[string]any{
		"threadId": threadID, "expectedTurnId": turnID,
		"input":               []any{map[string]any{"type": "text", "text": prompt}},
		"clientUserMessageId": commandID, "additionalContext": nil,
	}, &response)
	if err != nil {
		return err
	}
	if response.TurnID != turnID {
		return fmt.Errorf("Codex steer turn identity mismatch")
	}
	return nil
}

func (b *Bridge) InterruptTurn(ctx context.Context, threadID, turnID string) error {
	if threadID == "" || turnID == "" {
		return fmt.Errorf("invalid Codex interrupt request")
	}
	b.mu.RLock()
	_, owned := b.owned[threadID]
	b.mu.RUnlock()
	if !owned {
		return fmt.Errorf("externally active Codex thread is read-only")
	}
	return b.rpc.Call(ctx, "turn/interrupt", map[string]string{"threadId": threadID, "turnId": turnID}, &struct{}{})
}

func RouteDecisionSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"route", "model", "reasoning", "requires_confirmation"},
		"properties": map[string]any{
			"route":                 map[string]any{"type": "string", "enum": []string{"local_command", "conversation", "coding_proposal", "coding_task", "clarify"}},
			"model":                 map[string]any{"type": "string", "enum": []string{"none", LunaModel, SolModel}},
			"reasoning":             map[string]any{"type": "string", "enum": []string{"none", MediumEffort}},
			"project_id":            map[string]any{"type": "string"},
			"operation":             map[string]any{"type": "string"},
			"task_prompt":           map[string]any{"type": "string"},
			"requires_confirmation": map[string]any{"type": "boolean"},
		},
	}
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
	_, owned := b.owned[thread.ID]
	return owned
}

func (b *Bridge) markOwned(threadID, root string) {
	b.mu.Lock()
	b.owned[threadID] = root
	b.mu.Unlock()
}

func NormalizeItem(raw json.RawMessage) Activity {
	var item struct {
		ID               string            `json:"id"`
		Type             string            `json:"type"`
		Text             string            `json:"text"`
		Command          string            `json:"command"`
		AggregatedOutput string            `json:"aggregatedOutput"`
		Status           string            `json:"status"`
		DurationMS       int64             `json:"durationMs"`
		Summary          []string          `json:"summary"`
		Content          []json.RawMessage `json:"content"`
		Changes          []struct {
			Path string `json:"path"`
		} `json:"changes"`
	}
	if json.Unmarshal(raw, &item) != nil {
		return Activity{Kind: "unknown", Title: "Malformed Codex item", Raw: raw}
	}
	activity := Activity{ID: item.ID, Kind: item.Type, Status: item.Status, DurationMS: item.DurationMS, Raw: raw}
	switch item.Type {
	case "agentMessage":
		activity.Title, activity.Detail = "Codex", item.Text
	case "plan":
		activity.Title, activity.Detail = "Plan", item.Text
	case "reasoning":
		activity.Title, activity.Detail = "Reasoning", strings.Join(item.Summary, "\n")
	case "commandExecution":
		activity.Title, activity.Detail = "Command", item.Command
		if item.Status != "" {
			activity.Title += " " + item.Status
		}
	case "fileChange":
		paths := make([]string, 0, len(item.Changes))
		for _, change := range item.Changes {
			if change.Path != "" {
				paths = append(paths, change.Path)
			}
		}
		activity.Title = fmt.Sprintf("%d files changed", len(paths))
		activity.Detail = strings.Join(paths, "\n")
	case "userMessage":
		activity.Title = "You"
		var parts []string
		for _, rawContent := range item.Content {
			var content struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(rawContent, &content) == nil && content.Text != "" {
				parts = append(parts, content.Text)
			}
		}
		activity.Detail = strings.Join(parts, "\n")
	case "turnDiff":
		activity.Title = "Diff"
	default:
		return Activity{ID: item.ID, Kind: "unknown", Title: "Unsupported Codex item", Raw: raw}
	}
	if len(activity.Detail) > 8192 {
		activity.Detail = activity.Detail[:8192]
	}
	return activity
}
