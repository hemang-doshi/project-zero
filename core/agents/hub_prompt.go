package agents

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	maxAttachments     = 10
	maxAttachmentBytes = 5 << 20
	holdTTL            = 10 * time.Minute
	cancelGrace        = 10 * time.Second
	exitWait           = 2 * time.Second // how long a failed prompt waits to learn the agent exited
	maxOpenTools       = 1024
)

type promptAttachment struct {
	Type     string `json:"type"`
	URI      string `json:"uri,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
	Name     string `json:"name,omitempty"`
	Data     []byte `json:"data,omitempty"`
}

type promptBody struct {
	Session     SessionID          `json:"session"`
	Text        string             `json:"text"`
	Attachments []promptAttachment `json:"attachments"`
}

func (b promptBody) validate() error {
	if b.Text == "" && len(b.Attachments) == 0 {
		return errors.New("VALIDATION: empty prompt")
	}
	if len(b.Text) > maxPromptBytes {
		return errors.New("VALIDATION: prompt text exceeds 1 MiB")
	}
	if len(b.Attachments) > maxAttachments {
		return errors.New("VALIDATION: more than 10 attachments")
	}
	for _, a := range b.Attachments {
		switch {
		case len(a.Data)+len(a.URI) > maxAttachmentBytes:
			return errors.New("VALIDATION: attachment exceeds 5 MiB")
		case a.Type == "image" && (len(a.Data) == 0 || a.MIMEType == ""):
			return errors.New("VALIDATION: image attachment needs data and mimeType")
		case a.Type == "resource_link" && a.URI == "":
			return errors.New("VALIDATION: resource_link attachment needs uri")
		case a.Type != "image" && a.Type != "resource_link":
			return errors.New("VALIDATION: unsupported attachment type")
		}
	}
	return nil
}

func (b promptBody) blocks() ([]Block, []Attachment) {
	var blocks []Block
	var atts []Attachment
	if b.Text != "" {
		blocks = append(blocks, Block{Type: "text", Text: b.Text})
	}
	for _, a := range b.Attachments {
		blocks = append(blocks, Block{Type: a.Type, URI: a.URI, MimeType: a.MIMEType, Data: a.Data})
		atts = append(atts, Attachment{Type: a.Type, URI: a.URI, MIMEType: a.MIMEType, Name: a.Name})
	}
	return blocks, atts
}

// hold is an Airlock-held prompt, bound to the digest of its exact content.
type hold struct {
	session SessionID
	digest  [32]byte
	expires time.Time
}

func digest(text string, atts []promptAttachment) [32]byte {
	b, _ := json.Marshal(struct {
		T string
		A []promptAttachment
	}{text, atts})
	return sha256.Sum256(b)
}

type promptResult struct {
	State      string   `json:"state"`
	Hold       string   `json:"hold,omitempty"`
	Categories []string `json:"categories,omitempty"`
}

func (h *Hub) prompt(ctx context.Context, principal string, body []byte) (any, error) {
	var b promptBody
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	if err := b.validate(); err != nil {
		return nil, err
	}
	l, rec, err := h.session(ctx, b.Session)
	if err != nil {
		return nil, err
	}
	scan := ScanPrompt(b.Text)
	switch scan.State {
	case "blocked":
		return nil, fmt.Errorf("VALIDATION: prompt blocked: %s", scan.Reason)
	case "held":
		seen := map[string]bool{}
		cats := []string{}
		for _, hit := range scan.Hits {
			if !seen[hit.Category] {
				seen[hit.Category] = true
				cats = append(cats, hit.Category)
			}
		}
		sort.Strings(cats)
		id := randomID()
		now := h.now()
		h.mu.Lock()
		for k, v := range h.holds {
			if !now.Before(v.expires) {
				delete(h.holds, k)
			}
		}
		h.holds[id] = &hold{session: b.Session, digest: digest(b.Text, b.Attachments), expires: now.Add(holdTTL)}
		h.mu.Unlock()
		if _, err := h.store.Append(b.Session, KindHold, HoldData{Hold: id, Categories: cats}); err != nil {
			return nil, err
		}
		h.audit(principal, "agent.prompt", b.Session, "HOLD", id)
		return promptResult{State: "held", Hold: id, Categories: cats}, nil
	}
	if err := h.dispatch(ctx, principal, l, rec, b, nil); err != nil {
		return nil, err
	}
	return promptResult{State: "dispatched"}, nil
}

func (h *Hub) holdAnswer(ctx context.Context, principal string, body []byte) (any, error) {
	var b struct {
		Session     SessionID          `json:"session"`
		Hold        string             `json:"hold"`
		Decision    string             `json:"decision"`
		Text        string             `json:"text"`
		Attachments []promptAttachment `json:"attachments"`
	}
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	if b.Decision != "send_once" && b.Decision != "cancel" {
		return nil, errors.New("VALIDATION: decision must be send_once or cancel")
	}
	expired := errors.New("VALIDATION: hold expired")
	h.mu.Lock()
	hd := h.holds[b.Hold]
	if hd == nil || hd.session != b.Session {
		h.mu.Unlock()
		return nil, expired
	}
	if !h.now().Before(hd.expires) {
		delete(h.holds, b.Hold)
		h.mu.Unlock()
		return nil, expired
	}
	if b.Decision == "cancel" {
		delete(h.holds, b.Hold)
		h.mu.Unlock()
		h.answerHold(principal, b.Session, b.Hold, b.Decision)
		return promptResult{State: "cancelled"}, nil
	}
	h.mu.Unlock()
	if digest(b.Text, b.Attachments) != hd.digest {
		return nil, expired
	}
	l, rec, err := h.session(ctx, b.Session)
	if err != nil {
		return nil, err
	}
	p := promptBody{Session: b.Session, Text: b.Text, Attachments: b.Attachments}
	err = h.dispatch(ctx, principal, l, rec, p, func() error {
		h.mu.Lock()
		ok := h.holds[b.Hold] == hd
		delete(h.holds, b.Hold)
		h.mu.Unlock()
		if !ok {
			return expired
		}
		h.answerHold(principal, b.Session, b.Hold, b.Decision)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return promptResult{State: "dispatched"}, nil
}

func (h *Hub) answerHold(principal string, id SessionID, hold, decision string) {
	_, _ = h.store.Append(id, KindHoldAnswer, HoldAnswerData{Hold: hold, Decision: decision})
	h.audit(principal, "agent.hold."+decision, id, strings.ToUpper(decision), hold)
}

// dispatch reserves the session, binds an agent session, records the user
// event and starts the turn. before runs after binding, ahead of the user event.
func (h *Hub) dispatch(ctx context.Context, principal string, l *live, rec SessionRecord, b promptBody, before func() error) error {
	h.mu.Lock()
	if l.status == "running" || l.status == "waiting" {
		h.mu.Unlock()
		return errors.New("CONFLICT: prompt already running")
	}
	prev := l.status
	l.status, l.cancel, l.ad = "running", false, nil
	l.turn++
	turn, done := l.turn, make(chan struct{})
	l.done = done
	clear(l.tools)
	h.mu.Unlock()
	fail := func(err error) error {
		h.mu.Lock()
		if l.turn == turn {
			l.status = prev
		}
		h.mu.Unlock()
		close(done)
		return err
	}
	ad, err := h.sup.Get(ctx, l.adapter)
	if err != nil {
		if strings.HasPrefix(err.Error(), "VALIDATION:") {
			return fail(err)
		}
		return fail(fmt.Errorf("VALIDATION: adapter %s unavailable: %s", l.adapter, strings.TrimPrefix(err.Error(), "CONFLICT: ")))
	}
	aid, err := h.bindAgent(ctx, l, rec, ad)
	if err != nil {
		return fail(h.agentErr(l.adapter, err))
	}
	if before != nil {
		if err := before(); err != nil {
			return fail(err)
		}
	}
	blocks, atts := b.blocks()
	if _, err := h.store.Append(l.id, KindUser, UserData{Text: b.Text, Attachments: atts}); err != nil {
		return fail(err)
	}
	h.mu.Lock()
	l.ad, l.start = ad, h.now()
	h.mu.Unlock()
	h.persist(l.id)
	h.audit(principal, "agent.prompt", l.id, fmt.Sprintf("DISPATCH:%d", len(b.Text)), rec.Adapter+"/"+rec.Model)
	if !h.goTrack(func() { defer close(done); h.runTurn(l, turn, ad, aid, blocks) }) {
		return fail(errors.New("CONFLICT: hub closed"))
	}
	return nil
}

// bindAgent returns the session's agent session, loading the stored one when
// the adapter supports it, or creating a fresh one.
func (h *Hub) bindAgent(ctx context.Context, l *live, rec SessionRecord, ad Adapter) (AgentSessionID, error) {
	h.mu.Lock()
	aid := l.agent
	h.mu.Unlock()
	if aid != "" {
		return aid, nil
	}
	var caps Capabilities
	for _, s := range h.sup.States() {
		if s.Name == l.adapter {
			caps = s.Capabilities
		}
	}
	if rec.AgentSessionID != "" && caps.LoadSession {
		h.setBinding(l, rec.AgentSessionID, true)
		err := ad.LoadSession(ctx, rec.AgentSessionID, rec.Cwd)
		h.mu.Lock()
		l.loading = false
		h.mu.Unlock()
		if err == nil {
			return rec.AgentSessionID, nil
		}
		h.setBinding(l, "", false)
		if errors.Is(err, ErrAuthRequired) {
			return "", err
		}
	}
	aid, err := ad.NewSession(ctx, rec.Cwd)
	if err != nil {
		return "", err
	}
	h.setBinding(l, aid, false)
	if err := h.updateSession(l.id, func(r *SessionRecord) { r.AgentSessionID = aid }); err != nil {
		return "", err
	}
	if rec.AgentSessionID != "" {
		_, _ = h.store.Append(l.id, KindDivider, DividerData{Text: "Agent context restarted"})
	}
	return aid, nil
}

// setBinding binds l to aid ("" unbinds).
func (h *Hub) setBinding(l *live, aid AgentSessionID, loading bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if l.agent != "" && h.bind[l.adapter][l.agent] == l.id {
		delete(h.bind[l.adapter], l.agent)
	}
	l.agent, l.loading = aid, loading
	if aid == "" {
		return
	}
	if h.bind[l.adapter] == nil {
		h.bind[l.adapter] = map[AgentSessionID]SessionID{}
	}
	h.bind[l.adapter][aid] = l.id
}

func (h *Hub) runTurn(l *live, turn uint64, ad Adapter, aid AgentSessionID, blocks []Block) {
	stop, err := ad.Prompt(h.ctx, aid, blocks)
	if h.ctx.Err() != nil {
		return // shutdown: the session stays running and becomes interrupted on restart
	}
	if err == nil {
		h.endTurn(l, turn, string(stop), "idle")
		return
	}
	if errors.Is(err, ErrAuthRequired) {
		h.sup.MarkAuthRequired(l.adapter)
		h.endTurn(l, turn, "auth_required", "idle")
		return
	}
	h.mu.Lock()
	cancelled := l.cancel
	h.mu.Unlock()
	wait := exitWait
	if cancelled {
		wait = 0
	}
	switch {
	case adapterExited(ad, wait):
		h.agentExited(l, turn)
	case cancelled:
		h.endTurn(l, turn, "cancelled", "idle")
	default:
		h.endTurn(l, turn, "error", "failed")
	}
}

func adapterExited(ad Adapter, wait time.Duration) bool {
	a, ok := ad.(*ACPAdapter)
	if !ok {
		return false
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-a.done:
		return true
	case <-t.C:
		return false
	}
}

// finish claims the end of turn: it returns false when the turn already ended.
// Otherwise it sets status, takes the open tools and pending permissions, and
// returns the turn duration. Caller holds mu.
func (h *Hub) finish(l *live, turn uint64, status string) (tools []string, perms []*pending, dur time.Duration, ok bool) {
	if l.turn != turn || l.status != "running" && l.status != "waiting" {
		return nil, nil, 0, false
	}
	for id := range l.tools {
		tools = append(tools, id)
	}
	sort.Strings(tools)
	for _, p := range l.perms {
		perms = append(perms, p)
	}
	clear(l.tools)
	clear(l.perms)
	l.status = status
	return tools, perms, h.now().Sub(l.start), true
}

// endTurn writes turn_end; a cancelled turn also marks open tool calls cancelled.
func (h *Hub) endTurn(l *live, turn uint64, reason, status string) {
	h.mu.Lock()
	tools, perms, dur, ok := h.finish(l, turn, status)
	h.mu.Unlock()
	if !ok {
		return
	}
	for _, p := range perms {
		h.resolve(l, p, "", "agent", "zerod")
	}
	if reason == "cancelled" {
		for _, id := range tools {
			_, _ = h.store.Append(l.id, KindToolUpdate, ToolData{ToolCallID: id, Status: "cancelled"})
		}
	}
	_, _ = h.store.Append(l.id, KindTurnEnd, TurnEndData{StopReason: reason, DurationMS: dur.Milliseconds()})
	h.persist(l.id)
}

// agentExited fails the turn and forgets the agent session so the next prompt
// rebinds.
func (h *Hub) agentExited(l *live, turn uint64) {
	h.mu.Lock()
	tools, perms, dur, ok := h.finish(l, turn, "failed")
	h.mu.Unlock()
	if !ok {
		return
	}
	h.setBinding(l, "", false)
	for _, p := range perms {
		h.resolve(l, p, "", "agent", "zerod")
	}
	for _, id := range tools {
		_, _ = h.store.Append(l.id, KindToolUpdate, ToolData{ToolCallID: id, Status: "failed"})
	}
	_, _ = h.store.Append(l.id, KindTurnEnd, TurnEndData{StopReason: "agent_exited", DurationMS: dur.Milliseconds()})
	_, _ = h.store.Append(l.id, KindDivider, DividerData{Text: "Agent stopped unexpectedly"})
	h.persist(l.id)
}

func (h *Hub) drainExits() {
	for {
		select {
		case <-h.ctx.Done():
			return
		case name := <-h.sup.Exits():
			type hit struct {
				l    *live
				turn uint64
			}
			var hits []hit
			h.mu.Lock()
			for _, l := range h.live {
				if l.adapter != name {
					continue
				}
				l.agent = ""
				if l.status == "running" || l.status == "waiting" {
					hits = append(hits, hit{l, l.turn})
				}
			}
			delete(h.bind, name)
			h.mu.Unlock()
			for _, x := range hits {
				h.agentExited(x.l, x.turn)
			}
		}
	}
}

func (h *Hub) cancelTurn(ctx context.Context, principal string, body []byte) (any, error) {
	var b struct {
		Session SessionID `json:"session"`
	}
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	l, _, err := h.session(ctx, b.Session)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	if l.status != "running" && l.status != "waiting" {
		h.mu.Unlock()
		return empty{}, nil
	}
	l.cancel = true
	ad, aid, turn, done := l.ad, l.agent, l.turn, l.done
	var perms []*pending
	for k, p := range l.perms {
		perms = append(perms, p)
		delete(l.perms, k)
	}
	h.mu.Unlock()
	if ad != nil && aid != "" {
		_ = ad.Cancel(ctx, aid)
	}
	for _, p := range perms {
		h.resolve(l, p, "", "user", principal)
	}
	h.goTrack(func() {
		grace := make(chan struct{})
		go func() { h.sleep(cancelGrace); close(grace) }()
		select {
		case <-done:
		case <-h.ctx.Done():
		case <-grace:
			h.endTurn(l, turn, "cancelled", "idle")
		}
	})
	return empty{}, nil
}

func (h *Hub) callbacks(adapter string) Callbacks {
	return Callbacks{
		Update: func(aid AgentSessionID, k Kind, d any) { h.update(adapter, aid, k, d) },
		Permission: func(ctx context.Context, aid AgentSessionID, req PermissionRequest) (string, bool) {
			return h.permission(ctx, adapter, aid, req)
		},
	}
}

// update runs on the SDK notification goroutine: bookkeeping and an in-memory
// append only, never blocking.
func (h *Hub) update(adapter string, aid AgentSessionID, k Kind, d any) {
	h.mu.Lock()
	id, ok := h.bind[adapter][aid]
	l := h.live[id]
	if !ok || l == nil || l.loading {
		h.mu.Unlock()
		return
	}
	switch v := d.(type) {
	case ToolData:
		switch v.Status {
		case "completed", "failed", "cancelled":
			delete(l.tools, v.ToolCallID)
		case "":
			if k == KindTool && len(l.tools) < maxOpenTools {
				l.tools[v.ToolCallID] = true
			}
		default:
			if len(l.tools) < maxOpenTools {
				l.tools[v.ToolCallID] = true
			}
		}
	case ConfigData:
		l.options = v.Options
	}
	h.mu.Unlock()
	_, _ = h.store.Append(id, k, d)
}
