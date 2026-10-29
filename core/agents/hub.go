package agents

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"projectzero.local/zero/core/runtime"
)

// Runtime is the slice of core/runtime the hub needs.
type Runtime interface {
	RecordAudit(ctx context.Context, principal, action, target, decision, correlation string) error
	OwnerGrants(ctx context.Context, capability, targetPrefix string) ([]runtime.Grant, error)
	PutOwnerGrant(ctx context.Context, capability, target, state, correlation string) error
	ProjectByID(ctx context.Context, id string) (runtime.Project, error)
	Projects(ctx context.Context) ([]runtime.Project, error)
}

var _ Runtime = (*runtime.Runtime)(nil)

const (
	eventBuffer = 256
	listBuffer  = 64
)

// live is the in-memory state of one session; guarded by Hub.mu.
type live struct {
	id      SessionID
	adapter string
	agent   AgentSessionID // bound agent session; empty until bound in this process
	bound   Adapter        // the adapter instance agent belongs to
	loading bool           // LoadSession in flight: replayed updates are dropped
	status  string
	turn    uint64 // bumped per prompt so stale completions are ignored
	start   time.Time
	ad      Adapter
	done    chan struct{}   // closed when the prompt goroutine returns
	cancel  bool            // agent.cancel requested for this turn
	tools   map[string]bool // open tool call ids
	perms   map[string]*pending
	options []ConfigOption
}

// Hub owns agent sessions: prompt dispatch, policy, cancellation and fan-out.
type Hub struct {
	store  *Store
	sup    *Supervisor
	rt     Runtime
	routes map[string]Route
	now    func() time.Time
	sleep  func(time.Duration)
	ctx    context.Context // lifetime; cancelled by Close
	stop   context.CancelFunc
	wg     sync.WaitGroup

	statusMu sync.Mutex // serializes status writes so the latest always lands last

	mu     sync.Mutex
	closed bool
	cfgErr string // reported as every adapter's reason; see SetConfigError
	live   map[SessionID]*live
	bind   map[string]map[AgentSessionID]SessionID // adapter → agent session → session
	holds  map[string]*hold

	subMu sync.Mutex
	subs  map[SessionID]map[chan Event]struct{}
	lists map[chan SessionRecord]struct{}
}

func NewHub(db *sql.DB, lim StoreLimits, cfg Config, rt Runtime, now func() time.Time, sleep func(time.Duration)) *Hub {
	if sleep == nil {
		sleep = time.Sleep
	}
	h := &Hub{rt: rt, routes: cfg.Routes, now: now, sleep: sleep,
		live: map[SessionID]*live{}, bind: map[string]map[AgentSessionID]SessionID{}, holds: map[string]*hold{},
		subs: map[SessionID]map[chan Event]struct{}{}, lists: map[chan SessionRecord]struct{}{}}
	h.ctx, h.stop = context.WithCancel(context.Background())
	h.store = NewStore(db, now, lim, h.fanOut)
	h.sup = NewSupervisor(cfg, h.callbacks, now, sleep)
	return h
}

// Start marks sessions left running as interrupted (closing their open tools
// and turn), then runs the store writer
// and the exit drainer until ctx ends or Close.
func (h *Hub) Start(ctx context.Context) error {
	ids, err := h.store.MarkRunningInterrupted(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids { // close the turn the previous daemon left open
		tools, _ := h.store.OpenTools(ctx, id)
		for _, t := range tools {
			_, _ = h.store.Append(id, KindToolUpdate, ToolData{ToolCallID: t, Status: "cancelled"})
		}
		_, _ = h.store.Append(id, KindTurnEnd, TurnEndData{StopReason: "interrupted"})
		_, _ = h.store.Append(id, KindDivider, DividerData{Text: "Daemon restarted during this turn"})
	}
	context.AfterFunc(ctx, h.stop)
	h.goTrack(func() { h.store.Run(h.ctx) })
	h.goTrack(h.drainExits)
	return nil
}

// Close stops prompts and adapters, then flushes the store.
func (h *Hub) Close() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	h.mu.Unlock()
	h.stop()
	_ = h.sup.Close()
	h.wg.Wait()
	return h.store.Flush(context.Background())
}

// goTrack runs f in a goroutine that Close waits for; it is a no-op after Close.
func (h *Hub) goTrack(f func()) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return false
	}
	h.wg.Add(1)
	go func() { defer h.wg.Done(); f() }()
	return true
}

// SetConfigError records that the agent config was rejected and defaults are in
// use. Agents then reports reason on every adapter, ahead of its own reason.
func (h *Hub) SetConfigError(reason string) {
	h.mu.Lock()
	h.cfgErr = reason
	h.mu.Unlock()
}

func (h *Hub) Agents() []AdapterState {
	out := h.sup.States()
	h.mu.Lock()
	reason := h.cfgErr
	h.mu.Unlock()
	for i := range out {
		switch {
		case reason == "":
		case out[i].Reason == "":
			out[i].Reason = reason
		default:
			out[i].Reason = reason + "; " + out[i].Reason
		}
	}
	return out
}

func (h *Hub) Sessions(ctx context.Context, project string, limit int, cursor string) ([]SessionRecord, string, error) {
	return h.store.ListSessions(ctx, project, limit, cursor)
}

// HasSession reports whether the session exists in the store.
func (h *Hub) HasSession(ctx context.Context, id SessionID) (bool, error) {
	_, err := h.store.Session(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (h *Hub) Events(ctx context.Context, id SessionID, after int64, limit int) ([]Event, error) {
	return h.store.Events(ctx, id, after, limit)
}

// Subscribe receives the session's committed events. A subscriber that falls
// behind is dropped: its channel is closed.
func (h *Hub) Subscribe(session SessionID) (<-chan Event, func()) {
	ch := make(chan Event, eventBuffer)
	h.subMu.Lock()
	if h.subs[session] == nil {
		h.subs[session] = map[chan Event]struct{}{}
	}
	h.subs[session][ch] = struct{}{}
	h.subMu.Unlock()
	return ch, func() {
		h.subMu.Lock()
		defer h.subMu.Unlock()
		if _, ok := h.subs[session][ch]; ok {
			h.dropLocked(session, ch)
		}
	}
}

// SubscribeList receives each session record after a status, title or
// creation change; slow subscribers are dropped like Subscribe's.
func (h *Hub) SubscribeList() (<-chan SessionRecord, func()) {
	ch := make(chan SessionRecord, listBuffer)
	h.subMu.Lock()
	h.lists[ch] = struct{}{}
	h.subMu.Unlock()
	return ch, func() {
		h.subMu.Lock()
		defer h.subMu.Unlock()
		if _, ok := h.lists[ch]; ok {
			delete(h.lists, ch)
			close(ch)
		}
	}
}

// fanOut is the store's onFlush; it never blocks.
func (h *Hub) fanOut(evs []Event) {
	h.subMu.Lock()
	defer h.subMu.Unlock()
	for _, ev := range evs {
		for ch := range h.subs[ev.Session] {
			select {
			case ch <- ev:
			default:
				h.dropLocked(ev.Session, ch)
			}
		}
	}
}

// dropLocked closes a session subscriber and removes the session's entry once
// empty. Caller holds subMu.
func (h *Hub) dropLocked(session SessionID, ch chan Event) {
	delete(h.subs[session], ch)
	close(ch)
	if len(h.subs[session]) == 0 {
		delete(h.subs, session)
	}
}

func (h *Hub) publish(r SessionRecord) {
	h.subMu.Lock()
	defer h.subMu.Unlock()
	for ch := range h.lists {
		select {
		case ch <- r:
		default:
			delete(h.lists, ch)
			close(ch)
		}
	}
}

// updateSession persists f and publishes the record.
func (h *Hub) updateSession(id SessionID, f func(*SessionRecord)) error {
	r, err := h.store.UpdateSession(context.Background(), id, f)
	if err == nil {
		h.publish(r)
	}
	return err
}

// persist writes the session's current in-memory status. Callers change
// live.status under mu first; serializing here makes the latest status land
// last. After Close nothing is written, so running sessions stay running and
// the next Start marks them interrupted.
func (h *Hub) persist(id SessionID) {
	h.statusMu.Lock()
	defer h.statusMu.Unlock()
	if h.ctx.Err() != nil {
		return
	}
	h.mu.Lock()
	l := h.live[id]
	if l == nil {
		h.mu.Unlock()
		return
	}
	st := l.status
	h.mu.Unlock()
	_ = h.updateSession(id, func(r *SessionRecord) { r.Status = st })
}

// session returns the session's live state, loading it from the store once.
func (h *Hub) session(ctx context.Context, id SessionID) (*live, SessionRecord, error) {
	r, err := h.store.Session(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, r, errors.New("VALIDATION: unknown session")
	}
	if err != nil {
		return nil, r, storeErr(err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.live[id]
	if l == nil {
		l = &live{id: id, adapter: r.Adapter, status: r.Status, tools: map[string]bool{}, perms: map[string]*pending{}}
		h.live[id] = l
	}
	return l, r, nil
}

func (h *Hub) audit(principal, action string, id SessionID, decision, correlation string) {
	_ = h.rt.RecordAudit(context.Background(), principal, action, string(id), decision, correlation)
}

func decodeStrict(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("VALIDATION: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("VALIDATION: trailing JSON")
	}
	return nil
}

// Execute runs one agent command op.
func (h *Hub) Execute(ctx context.Context, principal string, op string, body json.RawMessage) (any, error) {
	if h.ctx.Err() != nil {
		return nil, errors.New("CONFLICT: hub closed")
	}
	switch op {
	case "agent.session.new":
		return h.newSession(ctx, body)
	case "agent.prompt":
		return h.prompt(ctx, principal, body)
	case "agent.hold.answer":
		return h.holdAnswer(ctx, principal, body)
	case "agent.cancel":
		return h.cancelTurn(ctx, principal, body)
	case "agent.permission.answer":
		return h.permissionAnswer(ctx, principal, body)
	case "agent.config.set":
		return h.configSet(ctx, body)
	case "agent.session.rename":
		return h.rename(ctx, body)
	case "agent.session.delete":
		return h.deleteSession(ctx, principal, body)
	case "agent.login":
		return h.login(ctx, principal, body)
	case "agent.adapter.retry":
		return h.retry(principal, body)
	}
	return nil, fmt.Errorf("VALIDATION: unknown op %s", op)
}

type empty struct{}

func (h *Hub) newSession(ctx context.Context, body []byte) (any, error) {
	var b struct{ Adapter, Project, Cwd string }
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	if b.Adapter == "" {
		b.Adapter = h.routes["code"].Adapter
	}
	known := false
	for _, s := range h.sup.States() {
		known = known || s.Name == b.Adapter
	}
	if !known {
		return nil, fmt.Errorf("VALIDATION: unknown adapter %s", b.Adapter)
	}
	project, cwd, err := h.resolveCwd(ctx, b.Project, b.Cwd)
	if err != nil {
		return nil, err
	}
	r := SessionRecord{ID: newSessionID(h.now()), Adapter: b.Adapter, Project: project, Cwd: cwd, Status: "idle"}
	if err := h.store.CreateSession(ctx, r); err != nil {
		return nil, storeErr(err)
	}
	if r, err = h.store.Session(ctx, r.ID); err == nil {
		h.publish(r)
	}
	return struct {
		Session SessionID `json:"session"`
	}{r.ID}, nil
}

// resolveCwd returns the project id and resolved cwd. cwd defaults to the
// project path and must resolve to a registered project's path or below it.
func (h *Hub) resolveCwd(ctx context.Context, project, cwd string) (string, string, error) {
	var candidates []runtime.Project
	if project != "" {
		p, err := h.rt.ProjectByID(ctx, project)
		if err != nil {
			return "", "", specErr(err, "CONFLICT: project registry unavailable")
		}
		candidates = []runtime.Project{p}
		if cwd == "" {
			cwd = p.Path
		}
	} else {
		if cwd == "" {
			return "", "", errors.New("VALIDATION: project or cwd required")
		}
		all, err := h.rt.Projects(ctx)
		if err != nil {
			return "", "", specErr(err, "CONFLICT: project registry unavailable")
		}
		candidates = all
	}
	if !filepath.IsAbs(cwd) {
		return "", "", errors.New("VALIDATION: cwd must be absolute")
	}
	real, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", "", errors.New("VALIDATION: cwd does not exist")
	}
	best, bestLen := "", -1
	for _, p := range candidates {
		if p.Removed {
			continue
		}
		root, err := filepath.EvalSymlinks(p.Path)
		if err != nil {
			continue
		}
		if within(real, root) && len(root) > bestLen {
			best, bestLen = p.ID, len(root)
		}
	}
	if bestLen < 0 {
		return "", "", errors.New("VALIDATION: cwd is not inside a registered project")
	}
	return best, real, nil
}

func within(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../") && !filepath.IsAbs(rel)
}

// newSessionID returns a UUIDv7.
func newSessionID(t time.Time) SessionID {
	var b [16]byte
	_, _ = rand.Read(b[:])
	ms := uint64(t.UnixMilli())
	for i := range 6 {
		b[i] = byte(ms >> (40 - 8*i))
	}
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	x := hex.EncodeToString(b[:])
	return SessionID(x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:])
}

func randomID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (h *Hub) rename(ctx context.Context, body []byte) (any, error) {
	var b struct {
		Session SessionID
		Title   string
	}
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	if len(b.Title) > 200 {
		return nil, errors.New("VALIDATION: title too long")
	}
	if _, _, err := h.session(ctx, b.Session); err != nil {
		return nil, err
	}
	return empty{}, storeErr(h.updateSession(b.Session, func(r *SessionRecord) { r.Title = b.Title }))
}

func (h *Hub) deleteSession(ctx context.Context, principal string, body []byte) (any, error) {
	var b struct{ Session SessionID }
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	l, _, err := h.session(ctx, b.Session)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	if l.status == "running" || l.status == "waiting" {
		h.mu.Unlock()
		return nil, errors.New("CONFLICT: prompt running")
	}
	delete(h.live, b.Session)
	if l.agent != "" {
		delete(h.bind[l.adapter], l.agent)
	}
	for k, v := range h.holds {
		if v.session == b.Session {
			delete(h.holds, k)
		}
	}
	h.mu.Unlock()
	if err := h.store.Delete(ctx, b.Session); err != nil {
		return nil, storeErr(err)
	}
	h.audit(principal, "agent.session.delete", b.Session, "DELETE", "")
	return empty{}, nil
}

func (h *Hub) configSet(ctx context.Context, body []byte) (any, error) {
	var b struct {
		Session       SessionID
		Option, Value string
	}
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	l, _, err := h.session(ctx, b.Session)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	ok, agent := false, l.agent
	for _, o := range l.options {
		for _, v := range o.Values {
			ok = ok || o.ID == b.Option && v.Value == b.Value
		}
	}
	h.mu.Unlock()
	if !ok || agent == "" {
		return nil, errors.New("VALIDATION: config value not advertised")
	}
	ad, err := h.sup.Get(ctx, l.adapter)
	if err != nil {
		return nil, h.getErr(l.adapter, err)
	}
	if err := ad.SetConfigOption(ctx, agent, b.Option, b.Value); err != nil {
		return nil, h.agentErr(l.adapter, err, "config change failed")
	}
	return empty{}, nil
}

// retry clears an adapter's crash give-up so the next use starts it again.
func (h *Hub) retry(principal string, body []byte) (any, error) {
	var b struct{ Adapter string }
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(h.sup.States(), func(s AdapterState) bool { return s.Name == b.Adapter }) {
		return nil, fmt.Errorf("VALIDATION: unknown adapter %s", b.Adapter)
	}
	h.sup.Retry(b.Adapter)
	_ = h.rt.RecordAudit(context.Background(), principal, "agent.adapter.retry", b.Adapter, "RETRY", "")
	return empty{}, nil
}

func (h *Hub) login(ctx context.Context, principal string, body []byte) (any, error) {
	var b struct{ Adapter string }
	if err := decodeStrict(body, &b); err != nil {
		return nil, err
	}
	ad, err := h.sup.Get(ctx, b.Adapter)
	if err != nil {
		return nil, h.getErr(b.Adapter, err)
	}
	var method, terminal, env *AuthMethod
	for _, s := range h.sup.States() {
		if s.Name != b.Adapter {
			continue
		}
		for i, m := range s.Capabilities.AuthMethods {
			switch {
			case m.Type == "agent" && method == nil:
				method = &s.Capabilities.AuthMethods[i]
			case m.Type == "terminal" && terminal == nil:
				terminal = &s.Capabilities.AuthMethods[i]
			case m.Type == "env_var":
				env = &s.Capabilities.AuthMethods[i]
			}
		}
	}
	auth, ok := ad.(interface {
		Authenticate(context.Context, string) error
	})
	switch {
	case method != nil && ok:
	case terminal != nil:
		return nil, fmt.Errorf("VALIDATION: adapter %s requires terminal login: %s", b.Adapter, terminal.Command)
	case env != nil:
		return nil, fmt.Errorf("VALIDATION: adapter %s requires an API key, which Zero does not manage", b.Adapter)
	default:
		return nil, fmt.Errorf("VALIDATION: adapter %s advertises no login", b.Adapter)
	}
	err = auth.Authenticate(ctx, method.ID)
	decision := "OK"
	if err != nil {
		decision = "FAILED"
	}
	_ = h.rt.RecordAudit(context.Background(), principal, "agent.login", b.Adapter, decision, "")
	if err != nil {
		return nil, h.agentErr(b.Adapter, err, "login failed")
	}
	h.sup.MarkReady(b.Adapter)
	status := StatusStopped
	for _, s := range h.sup.States() {
		if s.Name == b.Adapter {
			status = s.Status
		}
	}
	return struct {
		Status AdapterStatus `json:"status"`
	}{status}, nil
}

// agentErr maps an adapter error to a fixed message: agent-supplied text
// never reaches the caller. ErrAuthRequired also marks the adapter.
func (h *Hub) agentErr(adapter string, err error, reason string) error {
	if errors.Is(err, ErrAuthRequired) {
		h.sup.MarkAuthRequired(adapter)
		return fmt.Errorf("AUTHORIZATION: adapter %s requires login", adapter)
	}
	return unavailable(adapter, reason)
}

// getErr maps a Supervisor.Get failure, using only the supervisor's own reasons.
func (h *Hub) getErr(adapter string, err error) error {
	if strings.HasPrefix(err.Error(), "VALIDATION:") {
		return err // unknown adapter
	}
	reason := "start failed"
	for _, s := range h.sup.States() {
		switch {
		case s.Name != adapter:
		case s.Status == StatusFailed && s.Reason != "":
			reason = s.Reason
		case s.Status == StatusStarting:
			reason = "restarting"
		case s.Status == StatusStopped && h.ctx.Err() != nil:
			reason = "shutting down"
		}
	}
	return unavailable(adapter, reason)
}

func unavailable(adapter, reason string) error {
	return fmt.Errorf("VALIDATION: adapter %s unavailable: %s", adapter, reason)
}

// specErr keeps errors that already carry a spec prefix and replaces the rest.
func specErr(err error, fallback string) error {
	if err == nil {
		return nil
	}
	for _, p := range []string{"VALIDATION:", "AUTHORIZATION:", "CONFLICT:"} {
		if strings.HasPrefix(err.Error(), p) {
			return err
		}
	}
	return errors.New(fallback)
}

func storeErr(err error) error { return specErr(err, "CONFLICT: session store unavailable") }
