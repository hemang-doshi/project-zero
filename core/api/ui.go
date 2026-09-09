package api

import (
	"context"
	"fmt"
	"net/http"
	"projectzero.local/zero/core/release"
	"projectzero.local/zero/core/runtime"
	"projectzero.local/zero/core/updates"
	"strconv"
	"time"
)

type UICodexState struct {
	Authentication string `json:"authentication"`
	APIKey         bool   `json:"api_key"`
	Models         []any  `json:"models"`
	Threads        []any  `json:"threads"`
}

type UISnapshot struct {
	Cursor           uint64            `json:"cursor"`
	Release          release.Info      `json:"release"`
	Focus            runtime.Session   `json:"focus"`
	Projects         []runtime.Project `json:"projects"`
	Nodes            []map[string]any  `json:"nodes"`
	Deliveries       []map[string]any  `json:"deliveries"`
	PendingApprovals []map[string]any  `json:"pending_approvals"`
	Codex            UICodexState      `json:"codex"`
	SkillSuggestions []any             `json:"skill_suggestions"`
}

func registerUIRoutes(mux *http.ServeMux, r *runtime.Runtime, hub *updates.Hub, reply func(http.ResponseWriter, any), fail func(http.ResponseWriter, error)) {
	mux.HandleFunc("GET /v0.1/ui/snapshot", func(w http.ResponseWriter, q *http.Request) {
		focus, err := r.Session(q.Context())
		if err != nil {
			fail(w, err)
			return
		}
		projects, err := r.Projects(q.Context())
		if err != nil {
			fail(w, err)
			return
		}
		nodes, err := r.List(q.Context(), "nodes")
		if err != nil {
			fail(w, err)
			return
		}
		deliveries, err := r.List(q.Context(), "delivery_traces")
		if err != nil {
			fail(w, err)
			return
		}
		approvals, err := r.List(q.Context(), "approvals")
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, UISnapshot{Cursor: hub.Current(), Release: release.Current(), Focus: focus, Projects: projects, Nodes: nodes, Deliveries: deliveries, PendingApprovals: approvals, Codex: UICodexState{Authentication: "unavailable", APIKey: false, Models: []any{}, Threads: []any{}}, SkillSuggestions: []any{}})
	})
	mux.HandleFunc("GET /v0.1/ui/changes", func(w http.ResponseWriter, q *http.Request) {
		after, err := strconv.ParseUint(q.URL.Query().Get("after"), 10, 64)
		if err != nil {
			fail(w, fmt.Errorf("VALIDATION: after cursor required"))
			return
		}
		waitMS := int64(25000)
		if raw := q.URL.Query().Get("wait_ms"); raw != "" {
			waitMS, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || waitMS < 0 || waitMS > 25000 {
				fail(w, fmt.Errorf("VALIDATION: wait_ms must be 0..25000"))
				return
			}
		}
		ctx, cancel := context.WithTimeout(q.Context(), time.Duration(waitMS)*time.Millisecond)
		defer cancel()
		reply(w, hub.Wait(ctx, after))
	})
}
