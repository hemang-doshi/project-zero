package api

import (
	"context"
	"reflect"
	"testing"

	"projectzero.local/zero/core/runtime"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type fakeCodexProvider struct{ owned map[string]bool }

type projectListingCodex struct {
	fakeCodexProvider
	cwds [][]string
}

func (f *projectListingCodex) ListThreads(_ context.Context, _ bool, _ string, cwds []string) (codexbridge.ThreadPage, error) {
	f.cwds = append(f.cwds, append([]string(nil), cwds...))
	if len(cwds) == 0 {
		return codexbridge.ThreadPage{Data: []codexbridge.Thread{{ID: "inbox", Cwd: "/elsewhere", UpdatedAt: 30, Status: codexbridge.ThreadStatus{Type: "idle"}}}, NextCursor: "next-page"}, nil
	}
	return codexbridge.ThreadPage{Data: []codexbridge.Thread{{ID: "task:" + cwds[0], Cwd: cwds[0], UpdatedAt: 20, Status: codexbridge.ThreadStatus{Type: "idle"}}}}, nil
}

func (f fakeCodexProvider) SetChangePublisher(func(string, any))                                  {}
func (f fakeCodexProvider) SetApprovalHandlers(func(codexbridge.PendingApproval), func([]string)) {}
func (f fakeCodexProvider) RespondApproval(string, string) error                                  { return nil }
func (f fakeCodexProvider) ClaimOwned(string, string) error                                       { return nil }
func (f fakeCodexProvider) StartThread(context.Context, codexbridge.Workload, string, codexbridge.ModelSelection) (codexbridge.Thread, error) {
	return codexbridge.Thread{}, nil
}
func (f fakeCodexProvider) ResumeThread(context.Context, string, codexbridge.Workload, string, codexbridge.ModelSelection) (codexbridge.Thread, error) {
	return codexbridge.Thread{}, nil
}
func (f fakeCodexProvider) StartTurn(context.Context, string, string, string, codexbridge.Workload, codexbridge.ModelSelection, any) (codexbridge.StartedTurn, error) {
	return codexbridge.StartedTurn{}, nil
}
func (f fakeCodexProvider) SteerTurn(context.Context, string, string, string, string) error {
	return nil
}
func (f fakeCodexProvider) InterruptTurn(context.Context, string, string) error { return nil }
func (f fakeCodexProvider) Snapshot() codexbridge.SupervisorState {
	return codexbridge.SupervisorState{Running: true}
}
func (f fakeCodexProvider) ListThreads(context.Context, bool, string, []string) (codexbridge.ThreadPage, error) {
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
	provider := fakeCodexProvider{owned: map[string]bool{"owned": true, "unregistered-idle": true}}
	projects := []runtime.Project{{ID: "zero", Path: "/tmp/project-zero"}}
	threads := []codexbridge.Thread{
		{ID: "owned", Cwd: "/tmp/project-zero", Status: codexbridge.ThreadStatus{Type: "active"}},
		{ID: "nested", Cwd: "/tmp/project-zero/subdirectory", Status: codexbridge.ThreadStatus{Type: "idle"}},
		{ID: "unregistered-idle", Cwd: "/tmp/other", Status: codexbridge.ThreadStatus{Type: "idle"}},
		{ID: "external", Cwd: "/tmp/project-zero", Status: codexbridge.ThreadStatus{Type: "active"}},
	}

	grouped := groupCodexThreads(threads, projects, provider)
	if grouped[0].ProjectID != "zero" || grouped[0].Inbox || grouped[0].ReadOnly {
		t.Fatalf("owned exact-path thread grouped incorrectly: %#v", grouped[0])
	}
	if !grouped[1].Inbox || grouped[1].ProjectID != "" {
		t.Fatalf("nested cwd must remain in Inbox: %#v", grouped[1])
	}
	if !grouped[1].ReadOnly || !grouped[2].ReadOnly {
		t.Fatalf("unregistered threads must be read-only: %#v %#v", grouped[1], grouped[2])
	}
	if !grouped[3].ReadOnly {
		t.Fatalf("external active thread must be read-only: %#v", grouped[3])
	}
}

func TestVisibleThreadsLoadsEachRegisteredProjectBeforeRecentInbox(t *testing.T) {
	provider := &projectListingCodex{}
	projects := []runtime.Project{{ID: "zero", Path: "/repo/zero"}, {ID: "site", Path: "/repo/site"}}
	page, err := listVisibleCodexThreads(context.Background(), provider, projects, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := []string{page.Data[0].ID, page.Data[1].ID, page.Data[2].ID}; !reflect.DeepEqual(got, []string{"task:/repo/zero", "task:/repo/site", "inbox"}) {
		t.Fatalf("visible ids = %v", got)
	}
	if page.NextCursor != "next-page" {
		t.Fatalf("next cursor = %q", page.NextCursor)
	}
	if !reflect.DeepEqual(provider.cwds, [][]string{{"/repo/zero"}, {"/repo/site"}, nil}) {
		t.Fatalf("cwd queries = %#v", provider.cwds)
	}
}
