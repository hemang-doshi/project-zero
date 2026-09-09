package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

type fakeRPC struct {
	responses map[string]json.RawMessage
	calls     []string
	notes     []string
	params    map[string][]map[string]any
}

func (f *fakeRPC) Call(_ context.Context, method string, params any, out any) error {
	f.calls = append(f.calls, method)
	if f.params == nil {
		f.params = map[string][]map[string]any{}
	}
	encoded, _ := json.Marshal(params)
	var captured map[string]any
	_ = json.Unmarshal(encoded, &captured)
	f.params[method] = append(f.params[method], captured)
	value, ok := f.responses[method]
	if !ok {
		return fmt.Errorf("unexpected method %s", method)
	}
	return json.Unmarshal(value, out)
}

func TestSolStartAndTurnUseExactWorkspaceBoundary(t *testing.T) {
	fake := &fakeRPC{responses: map[string]json.RawMessage{
		"thread/start": json.RawMessage(`{"thread":{"id":"owned","name":null,"preview":"","cwd":"/repo","status":{"type":"idle"},"createdAt":1,"updatedAt":1},"model":"gpt-6-astra","modelProvider":"openai","cwd":"/repo","approvalPolicy":"on-request","approvalsReviewer":"user","sandbox":{"type":"workspaceWrite","writableRoots":["/repo"],"networkAccess":false}}`),
		"turn/start":   json.RawMessage(`{"turn":{"id":"turn-1","items":[],"status":"inProgress","error":null}}`),
	}}
	bridge := NewBridge(fake)
	bridge.state = Status{Authentication: "chatgpt", SolAvailable: true, LunaAvailable: true, Models: []Model{{Model: "gpt-6-astra", SupportedReasoningEfforts: []ReasoningOption{{ReasoningEffort: "high"}}}}}
	selection := ModelSelection{Model: "gpt-6-astra", Effort: "high"}
	thread, err := bridge.StartThread(context.Background(), SolCoding, "/repo", selection)
	if err != nil || thread.ID != "owned" || !bridge.CanMutate(thread) {
		t.Fatalf("start: %#v %v", thread, err)
	}
	if _, err = bridge.StartTurn(context.Background(), thread.ID, "fix it", "command-1", SolCoding, selection, nil); err != nil {
		t.Fatal(err)
	}
	start := fake.params["thread/start"][0]
	config := start["config"].(map[string]any)
	if start["model"] != "gpt-6-astra" || config["model_reasoning_effort"] != "high" || start["sandbox"] != "workspace-write" || start["allowProviderModelFallback"] != false || start["approvalPolicy"] != "on-request" {
		t.Fatalf("unsafe Sol thread params: %#v", start)
	}
	turn := fake.params["turn/start"][0]
	policy := turn["sandboxPolicy"].(map[string]any)
	if turn["model"] != "gpt-6-astra" || turn["effort"] != "high" || policy["networkAccess"] != false || policy["type"] != "workspaceWrite" {
		t.Fatalf("unsafe Sol turn params: %#v", turn)
	}
}

func TestLunaClassifierHasNoToolsContextOrWorkspace(t *testing.T) {
	fake := &fakeRPC{responses: map[string]json.RawMessage{
		"thread/start": json.RawMessage(`{"thread":{"id":"luna","name":null,"preview":"","cwd":"/private/empty","status":{"type":"idle"},"createdAt":1,"updatedAt":1},"model":"gpt-5.6-luna","modelProvider":"openai","cwd":"/private/empty","approvalPolicy":"never","approvalsReviewer":"user","sandbox":{"type":"readOnly","networkAccess":false}}`),
		"turn/start":   json.RawMessage(`{"turn":{"id":"turn-luna","items":[],"status":"inProgress","error":null}}`),
	}}
	bridge := NewBridge(fake)
	bridge.state = Status{Authentication: "chatgpt", SolAvailable: true, LunaAvailable: true, Models: []Model{{Model: LunaModel, SupportedReasoningEfforts: []ReasoningOption{{ReasoningEffort: MediumEffort}}}}}
	thread, err := bridge.StartThread(context.Background(), LunaClassifier, "/private/empty", ModelSelection{Model: "gpt-6-astra", Effort: "ultra"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = bridge.StartTurn(context.Background(), thread.ID, "unknown input", "command-2", LunaClassifier, ModelSelection{Model: "gpt-6-astra", Effort: "ultra"}, RouteDecisionSchema()); err != nil {
		t.Fatal(err)
	}
	start := fake.params["thread/start"][0]
	if start["model"] != LunaModel || start["sandbox"] != "read-only" || start["approvalPolicy"] != "never" {
		t.Fatalf("unsafe Luna thread params: %#v", start)
	}
	for _, field := range []string{"dynamicTools", "environments", "runtimeWorkspaceRoots", "selectedCapabilityRoots"} {
		if values, ok := start[field].([]any); !ok || len(values) != 0 {
			t.Fatalf("Luna %s not explicitly empty: %#v", field, start[field])
		}
	}
	turn := fake.params["turn/start"][0]
	policy := turn["sandboxPolicy"].(map[string]any)
	if policy["type"] != "readOnly" || policy["networkAccess"] != false || turn["additionalContext"] != nil {
		t.Fatalf("unsafe Luna turn params: %#v", turn)
	}
}

func TestExecutionSelectionRejectsUnavailableHiddenOrUnsupportedModels(t *testing.T) {
	bridge := NewBridge(&fakeRPC{})
	bridge.state = Status{Authentication: "chatgpt", Models: []Model{
		{Model: "visible", SupportedReasoningEfforts: []ReasoningOption{{ReasoningEffort: "medium"}}},
		{Model: "hidden", Hidden: true, SupportedReasoningEfforts: []ReasoningOption{{ReasoningEffort: "medium"}}},
	}}
	for _, selection := range []ModelSelection{
		{Model: "missing", Effort: "medium"},
		{Model: "hidden", Effort: "medium"},
		{Model: "visible", Effort: "ultra"},
	} {
		if _, _, _, err := bridge.workloadSettings(SolCoding, selection); err == nil {
			t.Fatalf("unsupported selection accepted: %#v", selection)
		}
	}
}
func (f *fakeRPC) Notify(method string, _ any) error { f.notes = append(f.notes, method); return nil }

func TestBootstrapAcceptsChatGPTAndExactModels(t *testing.T) {
	fake := &fakeRPC{responses: map[string]json.RawMessage{
		"initialize":              json.RawMessage(`{"userAgent":"codex-cli/0.153.4","codexHome":"/private","platformFamily":"unix","platformOs":"macos"}`),
		"account/read":            json.RawMessage(`{"account":{"type":"chatgpt","email":"x@example.test","planType":"plus"},"requiresOpenaiAuth":true}`),
		"model/list":              json.RawMessage(`{"data":[{"id":"luna","model":"gpt-5.6-luna","displayName":"Luna","description":"","hidden":false,"isDefault":false,"defaultReasoningEffort":"medium","supportedReasoningEfforts":[{"reasoningEffort":"medium","description":""}]},{"id":"sol","model":"gpt-5.6-sol","displayName":"Sol","description":"","hidden":false,"isDefault":false,"defaultReasoningEffort":"low","supportedReasoningEfforts":[{"reasoningEffort":"medium","description":""}]}]}`),
		"account/rateLimits/read": json.RawMessage(`{"accountId":"private-account","rateLimits":{"planType":"plus","primary":{"usedPercent":42,"resetsAt":123,"windowDurationMins":10080}},"rateLimitResetCredits":{"availableCount":2,"credits":[{"id":"private-credit"}]}}`),
	}}
	bridge := NewBridge(fake)
	status, err := bridge.Initialize(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Authentication != "chatgpt" || status.APIKey || !status.LunaAvailable || !status.SolAvailable {
		t.Fatalf("status: %+v", status)
	}
	encoded, _ := json.Marshal(status)
	if status.Usage == nil || status.Usage.UsedPercent == nil || *status.Usage.UsedPercent != 42 || string(encoded) == "" || bytes.Contains(encoded, []byte("private-account")) || bytes.Contains(encoded, []byte("private-credit")) {
		t.Fatalf("usage was unavailable or leaked account identifiers: %s", encoded)
	}
	if len(fake.notes) != 1 || fake.notes[0] != "initialized" {
		t.Fatalf("notes: %v", fake.notes)
	}
}

func TestBootstrapRejectsAPIKeyAndMissingExactModel(t *testing.T) {
	for name, values := range map[string][2]string{
		"api-key":        {`{"account":{"type":"apiKey"},"requiresOpenaiAuth":true}`, `{"data":[]}`},
		"fallback-model": {`{"account":{"type":"chatgpt","email":null,"planType":"plus"},"requiresOpenaiAuth":true}`, `{"data":[{"id":"terra","model":"gpt-5.6-terra","displayName":"Terra","description":"","hidden":false,"isDefault":true,"defaultReasoningEffort":"medium","supportedReasoningEfforts":[{"reasoningEffort":"medium","description":""}]}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			account, models := values[0], values[1]
			fake := &fakeRPC{responses: map[string]json.RawMessage{"initialize": json.RawMessage(`{"userAgent":"codex-cli/0.153.4","codexHome":"/private","platformFamily":"unix","platformOs":"macos"}`), "account/read": json.RawMessage(account), "model/list": json.RawMessage(models)}}
			_, err := NewBridge(fake).Initialize(context.Background())
			if err == nil {
				t.Fatal("unsupported authentication/model accepted")
			}
		})
	}
}

func TestThreadPagesAreBoundedAndExternalActiveIsReadOnly(t *testing.T) {
	fake := &fakeRPC{responses: map[string]json.RawMessage{
		"thread/list":       json.RawMessage(`{"data":[{"id":"external","name":"External","preview":"","cwd":"/repo","status":{"type":"active"},"createdAt":1,"updatedAt":2,"cliVersion":"0.153.4","ephemeral":false,"modelProvider":"openai","projectId":null,"sessionId":"s","source":"appServer","turns":[]}],"nextCursor":"next"}`),
		"thread/turns/list": json.RawMessage(`{"data":[],"nextCursor":null}`),
		"thread/items/list": json.RawMessage(`{"data":[{"threadId":"external","turnId":"u","item":{"type":"futureItem"}}],"nextCursor":null}`),
	}}
	bridge := NewBridge(fake)
	page, err := bridge.ListThreads(context.Background(), false, "", []string{"/repo"})
	if err != nil || len(page.Data) != 1 || page.NextCursor != "next" {
		t.Fatalf("page: %+v %v", page, err)
	}
	if bridge.CanMutate(page.Data[0]) {
		t.Fatal("externally active thread became mutable")
	}
	if cwd, ok := fake.params["thread/list"][0]["cwd"].([]any); !ok || len(cwd) != 1 || cwd[0] != "/repo" {
		t.Fatalf("thread cwd filter missing: %#v", fake.params["thread/list"][0])
	}
	if _, err = bridge.ListTurns(context.Background(), "external", ""); err != nil {
		t.Fatal(err)
	}
	items, err := bridge.ListItems(context.Background(), "external", "", "")
	if err != nil || len(items.Data) != 1 || NormalizeItem(items.Data[0].Item).Kind != "unknown" {
		t.Fatalf("items: %+v %v", items, err)
	}
}

func TestNormalizeItemProducesNarrativeActivityWithoutDroppingRawData(t *testing.T) {
	command := NormalizeItem(json.RawMessage(`{"id":"cmd-1","type":"commandExecution","command":"go test ./...","status":"completed","durationMs":1250,"aggregatedOutput":"ok"}`))
	if command.ID != "cmd-1" || command.Kind != "commandExecution" || command.Title != "Command completed" || command.Detail != "go test ./..." || command.Status != "completed" || command.DurationMS != 1250 || len(command.Raw) == 0 {
		t.Fatalf("command activity: %#v", command)
	}
	agent := NormalizeItem(json.RawMessage(`{"id":"msg-1","type":"agentMessage","text":"Implemented the bounded fix."}`))
	if agent.Title != "Codex" || agent.Detail != "Implemented the bounded fix." {
		t.Fatalf("agent activity: %#v", agent)
	}
	files := NormalizeItem(json.RawMessage(`{"id":"patch-1","type":"fileChange","status":"completed","changes":[{"path":"core/runtime.go","kind":"update"},{"path":"apps/ZeroApp.swift","kind":"update"}]}`))
	if files.Title != "2 files changed" || files.Detail != "core/runtime.go\napps/ZeroApp.swift" {
		t.Fatalf("file activity: %#v", files)
	}
}
