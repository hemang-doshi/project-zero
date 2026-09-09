package api

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"projectzero.local/zero/core/routing"
	"projectzero.local/zero/core/runtime"
	codexbridge "projectzero.local/zero/integrations/codex"
)

const maxVisibleCodexThreads = 100

type CodexProvider interface {
	SetChangePublisher(func(string, any))
	SetApprovalHandlers(func(codexbridge.PendingApproval), func([]string))
	RespondApproval(string, string) error
	Snapshot() codexbridge.SupervisorState
	ListThreads(context.Context, bool, string, []string) (codexbridge.ThreadPage, error)
	ReadThread(context.Context, string) (codexbridge.Thread, error)
	ListTurns(context.Context, string, string) (codexbridge.TurnPage, error)
	ListItems(context.Context, string, string, string) (codexbridge.ItemPage, error)
	CanMutate(codexbridge.Thread) bool
	ClaimOwned(string, string) error
	StartThread(context.Context, codexbridge.Workload, string, codexbridge.ModelSelection) (codexbridge.Thread, error)
	ResumeThread(context.Context, string, codexbridge.Workload, string, codexbridge.ModelSelection) (codexbridge.Thread, error)
	StartTurn(context.Context, string, string, string, codexbridge.Workload, codexbridge.ModelSelection, any) (codexbridge.StartedTurn, error)
	SteerTurn(context.Context, string, string, string, string) error
	InterruptTurn(context.Context, string, string) error
}

type CodexThreadSummary struct {
	codexbridge.Thread
	ProjectID string `json:"project_id,omitempty"`
	Inbox     bool   `json:"inbox"`
	ReadOnly  bool   `json:"read_only"`
}

func canonicalProjectPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(absolute); resolveErr == nil {
		absolute = resolved
	}
	return filepath.Clean(absolute)
}

func groupCodexThreads(threads []codexbridge.Thread, projects []runtime.Project, provider CodexProvider) []CodexThreadSummary {
	paths := make(map[string]string, len(projects))
	for _, project := range projects {
		paths[canonicalProjectPath(project.Path)] = project.ID
	}
	out := make([]CodexThreadSummary, 0, len(threads))
	for _, thread := range threads {
		projectID := paths[canonicalProjectPath(thread.Cwd)]
		out = append(out, CodexThreadSummary{Thread: thread, ProjectID: projectID, Inbox: projectID == "", ReadOnly: projectID == "" || !provider.CanMutate(thread)})
	}
	return out
}

func listVisibleCodexThreads(ctx context.Context, provider CodexProvider, projects []runtime.Project, archived bool) (codexbridge.ThreadPage, error) {
	visible := make([]codexbridge.Thread, 0, maxVisibleCodexThreads)
	seen := make(map[string]bool, maxVisibleCodexThreads)
	appendPage := func(page codexbridge.ThreadPage, perQuery int) {
		added := 0
		for _, thread := range page.Data {
			if len(visible) >= maxVisibleCodexThreads || added >= perQuery || seen[thread.ID] {
				continue
			}
			seen[thread.ID] = true
			visible = append(visible, thread)
			added++
		}
	}
	for _, project := range projects {
		if project.Removed || len(visible) >= maxVisibleCodexThreads {
			continue
		}
		page, err := provider.ListThreads(ctx, archived, "", []string{project.Path})
		if err != nil {
			return codexbridge.ThreadPage{}, err
		}
		appendPage(page, 20)
	}
	page, err := provider.ListThreads(ctx, archived, "", nil)
	if err != nil {
		return codexbridge.ThreadPage{}, err
	}
	appendPage(page, maxVisibleCodexThreads)
	return codexbridge.ThreadPage{Data: visible, NextCursor: page.NextCursor}, nil
}

func registerCodexRoutes(mux *http.ServeMux, r *runtime.Runtime, provider CodexProvider, reply func(http.ResponseWriter, any), fail func(http.ResponseWriter, error)) {
	mux.HandleFunc("GET /v0.1/skills", func(w http.ResponseWriter, q *http.Request) {
		candidates, err := r.SkillCandidates(q.Context())
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, map[string]any{"data": candidates})
	})
	mux.HandleFunc("GET /v0.1/skills/{candidate_id}", func(w http.ResponseWriter, q *http.Request) {
		candidate, err := r.SkillCandidate(q.Context(), q.PathValue("candidate_id"))
		if err != nil {
			fail(w, fmt.Errorf("VALIDATION: skill candidate not found"))
			return
		}
		reply(w, candidate)
	})
	mux.HandleFunc("POST /v0.1/routing/decision", func(w http.ResponseWriter, q *http.Request) {
		var body struct {
			Text      string `json:"text"`
			Origin    string `json:"origin"`
			ProjectID string `json:"project_id"`
		}
		q.Body = http.MaxBytesReader(w, q.Body, 8192)
		if err := decodeStrict(q.Body, &body); err != nil {
			fail(w, err)
			return
		}
		projects, err := r.Projects(q.Context())
		if err != nil {
			fail(w, err)
			return
		}
		routeProjects := make([]routing.Project, 0, len(projects))
		for _, project := range projects {
			routeProjects = append(routeProjects, routing.Project{ID: project.ID, Name: project.Name, Path: project.Path, Aliases: project.Aliases})
		}
		origin := routing.Origin(body.Origin)
		if origin != routing.Typed && origin != routing.Voice {
			fail(w, fmt.Errorf("VALIDATION: origin must be typed or voice"))
			return
		}
		decision, err := routing.New(routeProjects).Decide(routing.Input{Text: body.Text, Origin: origin, ProjectID: body.ProjectID})
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, decision)
	})

	mux.HandleFunc("GET /v0.1/codex/threads", func(w http.ResponseWriter, q *http.Request) {
		if provider == nil || !provider.Snapshot().Running {
			fail(w, fmt.Errorf("UNAVAILABLE: Codex App Server unavailable"))
			return
		}
		projects, err := r.Projects(q.Context())
		if err != nil {
			fail(w, err)
			return
		}
		var cwds []string
		if projectID := q.URL.Query().Get("project_id"); projectID != "" {
			for _, project := range projects {
				if project.ID == projectID && !project.Removed {
					cwds = []string{project.Path}
				}
			}
			if len(cwds) == 0 {
				fail(w, fmt.Errorf("VALIDATION: registered project not found"))
				return
			}
		}
		archived := q.URL.Query().Get("archived") == "true"
		cursor := q.URL.Query().Get("cursor")
		if len(cwds) == 0 && cursor == "" {
			page, listErr := listVisibleCodexThreads(q.Context(), provider, projects, archived)
			if listErr != nil {
				fail(w, listErr)
				return
			}
			reply(w, map[string]any{"data": groupCodexThreads(page.Data, projects, provider), "next_cursor": page.NextCursor})
			return
		}
		page, err := provider.ListThreads(q.Context(), archived, cursor, cwds)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, map[string]any{"data": groupCodexThreads(page.Data, projects, provider), "next_cursor": page.NextCursor})
	})

	mux.HandleFunc("GET /v0.1/codex/operations/{operation_id}", func(w http.ResponseWriter, q *http.Request) {
		record, err := r.CodexOperation(q.Context(), q.PathValue("operation_id"))
		if err != nil {
			fail(w, fmt.Errorf("VALIDATION: Codex operation not found"))
			return
		}
		reply(w, record)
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
		projects, err := r.Projects(q.Context())
		if err != nil {
			fail(w, err)
			return
		}
		grouped := groupCodexThreads([]codexbridge.Thread{thread}, projects, provider)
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
			"thread": grouped[0], "read_only": grouped[0].ReadOnly,
			"turns": turns.Data, "turns_next_cursor": turns.NextCursor,
			"items": items.Data, "activities": activities, "items_next_cursor": items.NextCursor,
		})
	})
}
