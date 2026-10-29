package agents

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

// pending is a permission request waiting for the owner. Whoever removes it
// from live.perms answers it exactly once on ch; "" means cancelled.
type pending struct {
	req PermissionRequest
	ch  chan string
}

func optionKind(req PermissionRequest, id string) string {
	for _, o := range req.Options {
		if o.ID == id {
			return o.Kind
		}
	}
	return ""
}

// resolve records the answer to a claimed request and releases its waiter.
func (h *Hub) resolve(l *live, p *pending, option, by, principal string) {
	opt, decision := option, optionKind(p.req, option)
	if option == "" {
		opt, decision = "cancelled", "cancelled"
	}
	_, _ = h.store.Append(l.id, KindPermissionAnswer, PermissionAnswerData{Request: p.req.ID, Option: opt, By: by})
	h.audit(principal, "agent.permission", l.id, decision, p.req.ID)
	p.ch <- option
}

// projectRoot returns the session's project id and resolved root, or "" when
// the session has no usable project.
func (h *Hub) projectRoot(ctx context.Context, id SessionID) (string, string) {
	rec, err := h.store.Session(ctx, id)
	if err != nil || rec.Project == "" {
		return "", ""
	}
	p, err := h.rt.ProjectByID(ctx, rec.Project)
	if err != nil {
		return "", ""
	}
	root, err := filepath.EvalSymlinks(p.Path)
	if err != nil {
		return "", ""
	}
	return rec.Project, root
}

// permission answers from grants when they decide, else waits for the owner,
// agent.cancel, the agent withdrawing the request, or shutdown.
func (h *Hub) permission(ctx context.Context, adapter string, aid AgentSessionID, req PermissionRequest) (string, bool) {
	h.mu.Lock()
	id, ok := h.bind[adapter][aid]
	l := h.live[id]
	h.mu.Unlock()
	if !ok || l == nil {
		return "", true
	}
	if _, err := h.store.Append(id, KindPermission, PermissionData{Request: req.ID, ToolCallID: req.ToolCallID, Title: req.Title, Options: req.Options}); err != nil {
		return "", true
	}
	h.mu.Lock()
	open := (l.status == "running" || l.status == "waiting") && !l.cancel
	h.mu.Unlock()
	if !open { // after agent.cancel or outside a turn no grant may answer
		h.resolve(l, &pending{req: req, ch: make(chan string, 1)}, "", "agent", "zerod")
		return "", true
	}
	if project, root := h.projectRoot(ctx, id); root != "" {
		if capability, _, ok := Pattern(req, root); ok {
			if grants, err := h.rt.OwnerGrants(ctx, capability, project+":"); err == nil {
				if d := Decide(grants, project, req, root); !d.Ask {
					_, _ = h.store.Append(id, KindPermissionAnswer, PermissionAnswerData{Request: req.ID, Option: d.Option, By: "grant", GrantID: d.GrantTarget})
					h.audit("zerod", "agent.permission", id, optionKind(req, d.Option)+":grant", req.ID)
					return d.Option, false
				}
			}
		}
	}
	p := &pending{req: req, ch: make(chan string, 1)}
	h.mu.Lock()
	if l.status != "running" && l.status != "waiting" || l.cancel {
		h.mu.Unlock()
		h.resolve(l, p, "", "agent", "zerod")
		return "", true
	}
	turn := l.turn
	l.perms[req.ID] = p
	l.status = "waiting"
	h.mu.Unlock()
	h.persist(id)

	var opt string
	select {
	case opt = <-p.ch:
	case <-ctx.Done():
		opt = h.withdraw(l, p, "agent")
	case <-h.ctx.Done():
		opt = h.withdraw(l, p, "")
	}
	h.mu.Lock()
	resumed := l.turn == turn && l.status == "waiting" && len(l.perms) == 0
	if resumed {
		l.status = "running"
	}
	h.mu.Unlock()
	if resumed {
		h.persist(id)
	}
	return opt, opt == ""
}

// withdraw claims p for its own waiter; by "" records nothing (shutdown).
func (h *Hub) withdraw(l *live, p *pending, by string) string {
	h.mu.Lock()
	claimed := l.perms[p.req.ID] == p
	if claimed {
		delete(l.perms, p.req.ID)
	}
	h.mu.Unlock()
	if !claimed {
		return <-p.ch // another path claimed it and answers promptly
	}
	if by != "" {
		h.resolve(l, p, "", by, "zerod")
	}
	return ""
}

func (h *Hub) permissionAnswer(ctx context.Context, principal string, body []byte) (any, error) {
	var b struct {
		Session  SessionID `json:"session"`
		Request  string    `json:"request"`
		Option   string    `json:"option"`
		Remember string    `json:"remember"`
	}
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	if b.Remember != "" && b.Remember != "project" {
		return nil, errors.New("VALIDATION: remember must be project")
	}
	l, _, err := h.session(ctx, b.Session)
	if err != nil {
		return nil, err
	}
	unknown := errors.New("VALIDATION: unknown permission request")
	h.mu.Lock()
	p := l.perms[b.Request]
	h.mu.Unlock()
	if p == nil {
		return nil, unknown
	}
	kind := optionKind(p.req, b.Option)
	if kind == "" {
		return nil, errors.New("VALIDATION: unknown option")
	}
	// Zero never sends an *_always option: its own grant records "always" and
	// the agent gets the matching once option.
	send, remember := b.Option, b.Remember == "project"
	switch kind {
	case "allow_always":
		if send = firstOption(p.req.Options, "allow_once"); send == "" {
			return nil, errors.New("VALIDATION: agent offers no allow_once option")
		}
	case "reject_always":
		if o := firstOption(p.req.Options, "reject_once"); o != "" {
			send = o
		}
	}
	var capability, target, state string
	if remember || strings.HasSuffix(kind, "_always") {
		project, root := h.projectRoot(ctx, b.Session)
		c, pattern, ok := Pattern(p.req, root)
		switch {
		case root != "" && ok:
			capability, target, state = c, project+":"+pattern, "DENIED"
			if strings.HasPrefix(kind, "allow") {
				state = "ALWAYS_ALLOWED"
			}
		case remember:
			return nil, errors.New("VALIDATION: request is not grantable")
		}
	}
	h.mu.Lock()
	claimed := l.perms[b.Request] == p
	if claimed {
		delete(l.perms, b.Request)
	}
	h.mu.Unlock()
	if !claimed {
		return nil, unknown
	}
	var grantErr error
	if target != "" {
		// The request is claimed, so it is answered either way; a failed grant
		// write applies the choice once and reports the failure.
		grantErr = specErr(h.rt.PutOwnerGrant(ctx, capability, target, state, b.Request), "CONFLICT: grant store unavailable")
	}
	h.resolve(l, p, send, "user", principal)
	if grantErr != nil {
		return nil, grantErr
	}
	return empty{}, nil
}
