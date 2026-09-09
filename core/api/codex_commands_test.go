package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"projectzero.local/zero/core/runtime"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type recordingCodex struct {
	fakeCodexProvider
	mu          sync.Mutex
	threadCalls int
	turnCalls   int
}

func (f *recordingCodex) Snapshot() codexbridge.SupervisorState {
	return codexbridge.SupervisorState{Running: true, Status: codexbridge.Status{Authentication: "chatgpt", SolAvailable: true, LunaAvailable: true}}
}
func (f *recordingCodex) StartThread(_ context.Context, workload codexbridge.Workload, root string) (codexbridge.Thread, error) {
	f.mu.Lock()
	f.threadCalls++
	f.mu.Unlock()
	return codexbridge.Thread{ID: "owned-thread", Cwd: root, Status: codexbridge.ThreadStatus{Type: "idle"}}, nil
}
func (f *recordingCodex) StartTurn(context.Context, string, string, string, codexbridge.Workload, any) (codexbridge.StartedTurn, error) {
	f.mu.Lock()
	f.turnCalls++
	f.mu.Unlock()
	return codexbridge.StartedTurn{ID: "turn-1"}, nil
}

func TestCodexDispatcherAcquiresThreadStartOnlyOnce(t *testing.T) {
	data := t.TempDir()
	repo := filepath.Join(data, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	executeAPICommand(t, r, "project", "projects.add", map[string]any{"id": "zero", "name": "Zero", "path": repo})
	request := executeAPICommand(t, r, "start-thread", "codex.thread.start", map[string]any{"project_id": "zero", "workload": "sol_coding"})
	provider := &recordingCodex{}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	dispatcher.Submit(request)
	dispatcher.Submit(request)
	waitCodexOperation(t, r, request.ID, runtime.CodexSucceeded)
	provider.mu.Lock()
	calls := provider.threadCalls
	provider.mu.Unlock()
	if calls != 1 {
		t.Fatalf("thread/start calls = %d, want 1", calls)
	}
	bindings, err := r.CodexBindings(context.Background())
	canonicalRepo, _ := filepath.EvalSymlinks(repo)
	if err != nil || len(bindings) != 1 || bindings[0].ThreadID != "owned-thread" || bindings[0].Root != canonicalRepo {
		t.Fatalf("bindings: %#v %v", bindings, err)
	}
}

func TestCodexDispatcherMakesZeroCallsBeforeConfirmationOrLunaIsolation(t *testing.T) {
	data := t.TempDir()
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	provider := &recordingCodex{}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	luna := executeAPICommand(t, r, "luna", "codex.thread.start", map[string]any{"workload": "luna_classifier"})
	dispatcher.Submit(luna)
	waitCodexOperation(t, r, luna.ID, runtime.CodexFailed)
	provider.mu.Lock()
	threadCalls, turnCalls := provider.threadCalls, provider.turnCalls
	provider.mu.Unlock()
	if threadCalls != 0 || turnCalls != 0 {
		t.Fatalf("model boundary called before gate: thread=%d turn=%d", threadCalls, turnCalls)
	}
}

func executeAPICommand(t *testing.T, r *runtime.Runtime, id, operation string, body any) runtime.Request {
	t.Helper()
	encoded, _ := json.Marshal(body)
	request := runtime.Request{ID: id, Op: operation, Body: encoded}
	if _, err := r.Execute(context.Background(), "owner", request); err != nil {
		t.Fatal(err)
	}
	return request
}

func waitCodexOperation(t *testing.T, r *runtime.Runtime, id, status string) runtime.CodexOperation {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		record, err := r.CodexOperation(context.Background(), id)
		if err == nil && record.Status == status {
			return record
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, _ := r.CodexOperation(context.Background(), id)
	t.Fatalf("operation %s status = %s, want %s", id, record.Status, status)
	return record
}
