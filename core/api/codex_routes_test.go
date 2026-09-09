package api

import (
	"context"
	"testing"

	"projectzero.local/zero/core/runtime"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type fakeCodexProvider struct{ owned map[string]bool }

func (f fakeCodexProvider) SetChangePublisher(func(string, any))                                  {}
func (f fakeCodexProvider) SetApprovalHandlers(func(codexbridge.PendingApproval), func([]string)) {}
func (f fakeCodexProvider) RespondApproval(string, string) error                                  { return nil }
func (f fakeCodexProvider) ClaimOwned(string, string) error                                       { return nil }
func (f fakeCodexProvider) StartThread(context.Context, codexbridge.Workload, string) (codexbridge.Thread, error) {
	return codexbridge.Thread{}, nil
}
func (f fakeCodexProvider) ResumeThread(context.Context, string, codexbridge.Workload, string) (codexbridge.Thread, error) {
	return codexbridge.Thread{}, nil
}
func (f fakeCodexProvider) StartTurn(context.Context, string, string, string, codexbridge.Workload, any) (codexbridge.StartedTurn, error) {
	return codexbridge.StartedTurn{}, nil
}
func (f fakeCodexProvider) SteerTurn(context.Context, string, string, string, string) error {
	return nil
}
func (f fakeCodexProvider) InterruptTurn(context.Context, string, string) error { return nil }
func (f fakeCodexProvider) Snapshot() codexbridge.SupervisorState {
	return codexbridge.SupervisorState{Running: true}
}
func (f fakeCodexProvider) ListThreads(context.Context, bool, string) (codexbridge.ThreadPage, error) {
	return codexbridge.ThreadPage{}, nil
}
func (f fakeCodexProvider) ReadThread(context.Context, string) (codexbridge.Thread, error) {
	return codexbridge.Thread{}, nil
}
func (f fakeCodexProvider) ListTurns(context.Context, string, string) (codexbridge.TurnPage, error) {
	return codexbridge.TurnPage{}, nil
}
func (f fakeCodexProvider) ListItems(context.Context, string, string, string) (codexbridge.ItemPage, error) {
	return codexbridge.ItemPage{}, nil
}
func (f fakeCodexProvider) CanMutate(thread codexbridge.Thread) bool { return f.owned[thread.ID] }

func TestGroupCodexThreadsRequiresExactRegisteredPath(t *testing.T) {
	provider := fakeCodexProvider{owned: map[string]bool{"owned": true}}
	projects := []runtime.Project{{ID: "zero", Path: "/tmp/project-zero"}}
	threads := []codexbridge.Thread{
		{ID: "owned", Cwd: "/tmp/project-zero", Status: codexbridge.ThreadStatus{Type: "active"}},
		{ID: "nested", Cwd: "/tmp/project-zero/subdirectory", Status: codexbridge.ThreadStatus{Type: "idle"}},
		{ID: "external", Cwd: "/tmp/project-zero", Status: codexbridge.ThreadStatus{Type: "active"}},
	}

	grouped := groupCodexThreads(threads, projects, provider)
	if grouped[0].ProjectID != "zero" || grouped[0].Inbox || grouped[0].ReadOnly {
		t.Fatalf("owned exact-path thread grouped incorrectly: %#v", grouped[0])
	}
	if !grouped[1].Inbox || grouped[1].ProjectID != "" {
		t.Fatalf("nested cwd must remain in Inbox: %#v", grouped[1])
	}
	if !grouped[2].ReadOnly {
		t.Fatalf("external active thread must be read-only: %#v", grouped[2])
	}
}
