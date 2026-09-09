package runtime

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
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
