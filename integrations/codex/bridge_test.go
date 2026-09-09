package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

type fakeRPC struct {
	responses map[string]json.RawMessage
	calls     []string
	notes     []string
}

func (f *fakeRPC) Call(_ context.Context, method string, _ any, out any) error {
	f.calls = append(f.calls, method)
	value, ok := f.responses[method]
	if !ok {
		return fmt.Errorf("unexpected method %s", method)
	}
	return json.Unmarshal(value, out)
}
func (f *fakeRPC) Notify(method string, _ any) error { f.notes = append(f.notes, method); return nil }

func TestBootstrapAcceptsChatGPTAndExactModels(t *testing.T) {
	fake := &fakeRPC{responses: map[string]json.RawMessage{
		"initialize":   json.RawMessage(`{"userAgent":"codex-cli/0.153.4","codexHome":"/private","platformFamily":"unix","platformOs":"macos"}`),
		"account/read": json.RawMessage(`{"account":{"type":"chatgpt","email":"x@example.test","planType":"plus"},"requiresOpenaiAuth":true}`),
		"model/list":   json.RawMessage(`{"data":[{"id":"luna","model":"gpt-5.6-luna","displayName":"Luna","description":"","hidden":false,"isDefault":false,"defaultReasoningEffort":"medium","supportedReasoningEfforts":[{"reasoningEffort":"medium","description":""}]},{"id":"sol","model":"gpt-5.6-sol","displayName":"Sol","description":"","hidden":false,"isDefault":false,"defaultReasoningEffort":"low","supportedReasoningEfforts":[{"reasoningEffort":"medium","description":""}]}]}`),
	}}
	bridge := NewBridge(fake)
	status, err := bridge.Initialize(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Authentication != "chatgpt" || status.APIKey || !status.LunaAvailable || !status.SolAvailable {
		t.Fatalf("status: %+v", status)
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
	page, err := bridge.ListThreads(context.Background(), false, "")
	if err != nil || len(page.Data) != 1 || page.NextCursor != "next" {
		t.Fatalf("page: %+v %v", page, err)
	}
	if bridge.CanMutate(page.Data[0]) {
		t.Fatal("externally active thread became mutable")
	}
	if _, err = bridge.ListTurns(context.Background(), "external", ""); err != nil {
		t.Fatal(err)
	}
	items, err := bridge.ListItems(context.Background(), "external", "", "")
	if err != nil || len(items.Data) != 1 || NormalizeItem(items.Data[0].Item).Kind != "unknown" {
		t.Fatalf("items: %+v %v", items, err)
	}
}
