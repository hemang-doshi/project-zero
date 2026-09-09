package api

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"projectzero.local/zero/core/runtime"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type CodexProvider interface {
	SetChangePublisher(func(string, any))
	Snapshot() codexbridge.SupervisorState
	ListThreads(context.Context, bool, string) (codexbridge.ThreadPage, error)
	ReadThread(context.Context, string) (codexbridge.Thread, error)
	ListTurns(context.Context, string, string) (codexbridge.TurnPage, error)
	ListItems(context.Context, string, string, string) (codexbridge.ItemPage, error)
	CanMutate(codexbridge.Thread) bool
}

type CodexThreadSummary struct {
	codexbridge.Thread
	ProjectID string `json:"project_id,omitempty"`
	Inbox     bool   `json:"inbox"`
	ReadOnly  bool   `json:"read_only"`
}

func groupCodexThreads(threads []codexbridge.Thread, projects []runtime.Project, provider CodexProvider) []CodexThreadSummary {
	paths := make(map[string]string, len(projects))
	for _, project := range projects {
		if clean, err := filepath.Abs(project.Path); err == nil {
			paths[filepath.Clean(clean)] = project.ID
		}
	}
	out := make([]CodexThreadSummary, 0, len(threads))
	for _, thread := range threads {
		clean, err := filepath.Abs(thread.Cwd)
		projectID := ""
		if err == nil {
			projectID = paths[filepath.Clean(clean)]
		}
		out = append(out, CodexThreadSummary{Thread: thread, ProjectID: projectID, Inbox: projectID == "", ReadOnly: !provider.CanMutate(thread)})
	}
	return out
}

func registerCodexRoutes(mux *http.ServeMux, r *runtime.Runtime, provider CodexProvider, reply func(http.ResponseWriter, any), fail func(http.ResponseWriter, error)) {
	mux.HandleFunc("GET /v0.1/codex/threads", func(w http.ResponseWriter, q *http.Request) {
		if provider == nil || !provider.Snapshot().Running {
			fail(w, fmt.Errorf("UNAVAILABLE: Codex App Server unavailable"))
			return
		}
		page, err := provider.ListThreads(q.Context(), q.URL.Query().Get("archived") == "true", q.URL.Query().Get("cursor"))
		if err != nil {
			fail(w, err)
			return
		}
		projects, err := r.Projects(q.Context())
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, map[string]any{"data": groupCodexThreads(page.Data, projects, provider), "next_cursor": page.NextCursor})
	})

	mux.HandleFunc("GET /v0.1/codex/threads/{thread_id}", func(w http.ResponseWriter, q *http.Request) {
		if provider == nil || !provider.Snapshot().Running {
			fail(w, fmt.Errorf("UNAVAILABLE: Codex App Server unavailable"))
			return
		}
		threadID := q.PathValue("thread_id")
		thread, err := provider.ReadThread(q.Context(), threadID)
		if err != nil {
			fail(w, err)
			return
		}
		turns, err := provider.ListTurns(q.Context(), threadID, q.URL.Query().Get("turn_cursor"))
		if err != nil {
			fail(w, err)
			return
		}
		items, err := provider.ListItems(q.Context(), threadID, q.URL.Query().Get("turn_id"), q.URL.Query().Get("item_cursor"))
		if err != nil {
			fail(w, err)
			return
		}
		activities := make([]codexbridge.Activity, 0, len(items.Data))
		for _, item := range items.Data {
			activities = append(activities, codexbridge.NormalizeItem(item.Item))
		}
		reply(w, map[string]any{
			"thread": thread, "read_only": !provider.CanMutate(thread),
			"turns": turns.Data, "turns_next_cursor": turns.NextCursor,
			"items": items.Data, "activities": activities, "items_next_cursor": items.NextCursor,
		})
	})
}
