package runtime

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestCodexOperationIsDurableIdempotentAndNeverReacquired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zero.db")
	r := openTest(t, path)
	body := map[string]any{"project_id": "zero", "workload": "sol_coding"}
	first := command(t, r, "codex-command", "codex.thread.start", body)
	second := command(t, r, "codex-command", "codex.thread.start", body)
	if first.Status != "QUEUED" || second.Status != first.Status {
		t.Fatalf("responses: %#v %#v", first, second)
	}
	op, acquired, err := r.AcquireCodexOperation(context.Background(), "codex-command")
	if err != nil || !acquired || op.Status != CodexDispatching {
		t.Fatalf("acquire: %#v %v %v", op, acquired, err)
	}
	if _, acquired, err = r.AcquireCodexOperation(context.Background(), "codex-command"); err != nil || acquired {
		t.Fatalf("duplicate acquire: %v %v", acquired, err)
	}
	r.Close()
	r = openTest(t, path)
	if _, acquired, err = r.AcquireCodexOperation(context.Background(), "codex-command"); err != nil || acquired {
		t.Fatalf("restart retried uncertain operation: %v %v", acquired, err)
	}
	if err = r.CompleteCodexOperation(context.Background(), "codex-command", CodexUncertain, nil, "process exited before response"); err != nil {
		t.Fatal(err)
	}
}

func TestCodexApprovalPersistsAndExpiresAcrossAppServerRestart(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	approval := CodexApproval{ID: "approval-1", Method: "item/commandExecution/requestApproval", ThreadID: "thread-1", TurnID: "turn-1", ItemID: "item-1", Summary: "run tests", Status: CodexApprovalPending, CreatedAt: time.Unix(100, 0).UTC()}
	if err := r.CreateCodexApproval(context.Background(), approval); err != nil {
		t.Fatal(err)
	}
	pending, err := r.CodexApprovals(context.Background(), true)
	if err != nil || len(pending) != 1 || pending[0].Status != CodexApprovalPending {
		t.Fatalf("pending approvals: %#v %v", pending, err)
	}
	if err = r.ExpirePendingCodexApprovals(context.Background(), "app server restarted"); err != nil {
		t.Fatal(err)
	}
	pending, err = r.CodexApprovals(context.Background(), true)
	if err != nil || len(pending) != 0 {
		t.Fatalf("expired approval remained pending: %#v %v", pending, err)
	}
	all, err := r.CodexApprovals(context.Background(), false)
	if err != nil || len(all) != 1 || all[0].Status != CodexApprovalExpired {
		t.Fatalf("approval lineage: %#v %v", all, err)
	}
}

func TestCodexApprovalResolutionIsTerminal(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	approval := CodexApproval{ID: "approval-1", Method: "item/fileChange/requestApproval", ThreadID: "thread-1", TurnID: "turn-1", ItemID: "item-1", Status: CodexApprovalPending, CreatedAt: time.Now().UTC()}
	if err := r.CreateCodexApproval(context.Background(), approval); err != nil {
		t.Fatal(err)
	}
	if err := r.ResolveCodexApproval(context.Background(), approval.ID, CodexApprovalDenied); err != nil {
		t.Fatal(err)
	}
	if err := r.ResolveCodexApproval(context.Background(), approval.ID, CodexApprovalApproved); err == nil {
		t.Fatal("terminal approval was resolved twice")
	}
}

func TestCodexThreadBindingSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zero.db")
	r := openTest(t, path)
	binding := CodexBinding{ThreadID: "thread-1", ProjectID: "zero", Root: "/tmp/zero", Workload: "sol_coding"}
	if err := r.BindCodexThread(context.Background(), "binding-event", binding); err != nil {
		t.Fatal(err)
	}
	r.Close()
	r = openTest(t, path)
	bindings, err := r.CodexBindings(context.Background())
	if err != nil || len(bindings) != 1 || bindings[0] != binding {
		t.Fatalf("bindings: %#v %v", bindings, err)
	}
}

func TestCodexOperationRejectsUnknownFields(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	_, err := r.Execute(context.Background(), "owner", Request{ID: "bad", Op: "codex.thread.start", Body: json.RawMessage(`{"project_id":"zero","credential":"secret"}`)})
	if err == nil {
		t.Fatal("unknown Codex operation field accepted")
	}
}
