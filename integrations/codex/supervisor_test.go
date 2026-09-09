package codex

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestRestartBackoffIsCapped(t *testing.T) {
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second}
	for attempt, expected := range want {
		if got := restartBackoff(attempt); got != expected {
			t.Fatalf("attempt %d: got %s want %s", attempt, got, expected)
		}
	}
}

func TestSupervisorRoutesOnlyOwnedBoundedApprovals(t *testing.T) {
	var created PendingApproval
	s := NewSupervisor("codex", nil)
	s.SetApprovalHandlers(func(value PendingApproval) { created = value }, nil)
	s.owned["thread-1"] = "/tmp/project"
	var output bytes.Buffer
	client := &Client{output: &output}
	params := json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","itemId":"item-1","command":"go test ./...","reason":"run tests","startedAtMs":1000}`)
	s.handleRequest(client, RPCRequest{ID: json.RawMessage(`7`), Method: "item/commandExecution/requestApproval", Params: params})
	if created.ID == "" || created.ThreadID != "thread-1" || created.Summary != "run tests — go test ./..." {
		t.Fatalf("created approval: %#v", created)
	}
	if err := s.RespondApproval(created.ID, "approve"); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &response); err != nil || response["id"].(float64) != 7 || response["result"].(map[string]any)["decision"] != "accept" {
		t.Fatalf("approval response: %s (%v)", output.String(), err)
	}
}

func TestSupervisorDeclinesUnownedApprovalWithoutSurfacingIt(t *testing.T) {
	called := false
	s := NewSupervisor("codex", nil)
	s.SetApprovalHandlers(func(PendingApproval) { called = true }, nil)
	var output bytes.Buffer
	client := &Client{output: &output}
	params := json.RawMessage(`{"threadId":"external","turnId":"turn-1","itemId":"item-1","startedAtMs":1000}`)
	s.handleRequest(client, RPCRequest{ID: json.RawMessage(`8`), Method: "item/fileChange/requestApproval", Params: params})
	if called || !bytes.Contains(output.Bytes(), []byte(`"decision":"decline"`)) {
		t.Fatalf("unowned approval was not declined: called=%v response=%s", called, output.String())
	}
}
