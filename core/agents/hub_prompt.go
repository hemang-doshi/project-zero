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
			return nil, storeErr(err)
		}
		h.audit(principal, "agent.prompt", b.Session, "HOLD", id)
		return promptResult{State: "held", Hold: id, Categories: cats}, nil
	}
	state, err := h.dispatch(ctx, principal, l, rec, b, nil)
	if err != nil {
		return nil, err
	}
	return promptResult{State: state}, nil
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
	state, err := h.dispatch(ctx, principal, l, rec, p, func() error {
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
	return promptResult{State: state}, nil
}

func (h *Hub) answerHold(principal string, id SessionID, hold, decision string) {
	_, _ = h.store.Append(id, KindHoldAnswer, HoldAnswerData{Hold: hold, Decision: decision})
	h.audit(principal, "agent.hold."+decision, id, strings.ToUpper(decision), hold)
}

// dispatch reserves the session, binds an agent session, records the user
// event and starts the turn. before runs after binding, ahead of the user event.
// A cancel that arrives before the prompt is sent ends the turn undispatched;
// the returned state is then "cancelled".
func (h *Hub) dispatch(ctx context.Context, principal string, l *live, rec SessionRecord, b promptBody, before func() error) (string, error) {
	h.mu.Lock()
	if l.status == "running" || l.status == "waiting" {
		h.mu.Unlock()
		return "", errors.New("CONFLICT: prompt already running")
	}
	prev := l.status
	l.status, l.cancel, l.ad, l.start = "running", false, nil, h.now()
	l.turn++
	turn, done := l.turn, make(chan struct{})
	l.done = done
	clear(l.tools)
	h.mu.Unlock()
	fail := func(err error) (string, error) {
		h.mu.Lock()
		if l.turn == turn {
			l.status = prev
		}
		h.mu.Unlock()
		close(done)
		return "", err
	}
	ad, err := h.sup.Get(ctx, l.adapter)
	if err != nil {
		return fail(h.getErr(l.adapter, err))
	}
	aid, model, err := h.bindAgent(ctx, l, rec, ad)
	if err != nil {
		return fail(err)
	}
	if before != nil {
		if err := before(); err != nil {
			return fail(err)
		}
	}
	blocks, atts := b.blocks()
	if _, err := h.store.Append(l.id, KindUser, UserData{Text: b.Text, Attachments: atts}); err != nil {
		return fail(storeErr(err))
	}
	// Publishing ad under mu pairs with cancelTurn: either it sees ad and
	// cancels the agent, or this sees the flag and never sends the prompt.
	h.mu.Lock()
	cancelled := l.cancel
	if !cancelled {
		l.ad = ad
	}
	h.mu.Unlock()
	if cancelled {
		h.audit(principal, "agent.prompt", l.id, fmt.Sprintf("CANCELLED:%d", len(b.Text)), rec.Adapter+"/"+model)
		h.endTurn(l, turn, "cancelled", "idle")
		close(done)
		return "cancelled", nil
	}
	h.persist(l.id)
	h.audit(principal, "agent.prompt", l.id, fmt.Sprintf("DISPATCH:%d", len(b.Text)), rec.Adapter+"/"+model)
	if !h.goTrack(func() { defer close(done); h.runTurn(l, turn, ad, aid, blocks) }) {
		return fail(errors.New("CONFLICT: hub closed"))
	}
	return "dispatched", nil
}

// bindAgent returns the session's agent session and applied model, loading the
// stored session when the adapter supports it, or creating a fresh one.
func (h *Hub) bindAgent(ctx context.Context, l *live, rec SessionRecord, ad Adapter) (AgentSessionID, string, error) {
	h.mu.Lock()
	aid, bound := l.agent, l.bound
	h.mu.Unlock()
	if aid != "" && bound == ad {
		return aid, rec.Model, nil
	}
	if aid != "" { // bound to an earlier adapter process (exit not yet drained)
		h.setBinding(l, "", false, nil)
	}
	var caps Capabilities
	for _, s := range h.sup.States() {
		if s.Name == l.adapter {
			caps = s.Capabilities
		}
	}
	var opts []ConfigOption
	loaded := false
	if rec.AgentSessionID != "" && caps.LoadSession {
		h.setBinding(l, rec.AgentSessionID, true, ad)
		o, err := ad.LoadSession(ctx, rec.AgentSessionID, rec.Cwd)
		h.mu.Lock()
		l.loading = false
		h.mu.Unlock()
		if errors.Is(err, ErrAuthRequired) {
			h.setBinding(l, "", false, nil)
			return "", "", h.agentErr(l.adapter, err, "")
		}
		if err == nil {
			aid, opts, loaded = rec.AgentSessionID, o, true
		} else {
			h.setBinding(l, "", false, nil)
		}
	}
	if !loaded {
		id, o, err := ad.NewSession(ctx, rec.Cwd)
		if err != nil {
			return "", "", h.agentErr(l.adapter, err, "session setup failed")
		}
		aid, opts = id, o
		h.setBinding(l, aid, false, ad)
	}
	model, err := h.applyModel(ctx, l.adapter, ad, aid, opts)
	if err != nil {
		h.setBinding(l, "", false, nil)
		return "", "", err
	}
	h.mu.Lock()
	l.options = opts
	h.mu.Unlock()
	if err := h.updateSession(l.id, func(r *SessionRecord) { r.AgentSessionID, r.Model = aid, model }); err != nil {
		h.setBinding(l, "", false, nil)
		return "", "", storeErr(err)
	}
	if !loaded && rec.AgentSessionID != "" {
		_, _ = h.store.Append(l.id, KindDivider, DividerData{Text: "Agent context restarted"})
	}
	if len(opts) > 0 {
		_, _ = h.store.Append(l.id, KindConfig, ConfigData{Options: opts})
	}
	return aid, model, nil
}

// applyModel selects the code route's model when the adapter advertises it as
// a value of a model-category option, updating opts; otherwise the agent's
// default stays and the applied model is "".
func (h *Hub) applyModel(ctx context.Context, adapter string, ad Adapter, aid AgentSessionID, opts []ConfigOption) (string, error) {
	route := h.routes["code"]
	if route.Adapter != adapter || route.Model == "" {
		return "", nil
	}
	for i, o := range opts {
		if o.Category != "model" {
			continue
		}
		for _, v := range o.Values {
			if v.Value != route.Model {
				continue
			}
			if err := ad.SetConfigOption(ctx, aid, o.ID, v.Value); err != nil {
				return "", h.agentErr(adapter, err, "model selection failed")
			}
			opts[i].CurrentValue = v.Value
			return v.Value, nil
		}
	}
	return "", nil
}

// setBinding binds l to aid of adapter instance ad ("" unbinds).
func (h *Hub) setBinding(l *live, aid AgentSessionID, loading bool, ad Adapter) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if l.agent != "" && h.bind[l.adapter][l.agent] == l.id {
		delete(h.bind[l.adapter], l.agent)
	}
	l.agent, l.loading, l.bound = aid, loading, ad
	if aid == "" {
		l.bound = nil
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
		h.setBinding(l, "", false, nil) // the agent session may be gone; rebind next prompt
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

// endTurn writes turn_end; after a cancel request it first marks open tool
// calls cancelled, whatever the stop reason.
func (h *Hub) endTurn(l *live, turn uint64, reason, status string) {
	h.mu.Lock()
	tools, perms, dur, ok := h.finish(l, turn, status)
	cancelled := l.cancel
	h.mu.Unlock()
	if !ok {
		return
	}
	for _, p := range perms {
		h.resolve(l, p, "", "agent", "zerod")
	}
	if cancelled {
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
	h.setBinding(l, "", false, nil)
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
				l.agent, l.bound = "", nil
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
