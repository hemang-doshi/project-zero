package codex

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type SupervisorState struct {
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
	Status  Status `json:"status"`
}

type PendingApproval struct {
	ID        string    `json:"id"`
	Method    string    `json:"method"`
	ThreadID  string    `json:"thread_id"`
	TurnID    string    `json:"turn_id"`
	ItemID    string    `json:"item_id"`
	Summary   string    `json:"summary,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type pendingApprovalResponse struct {
	client *Client
	id     json.RawMessage
	method string
}

type Supervisor struct {
	executable string
	mu         sync.RWMutex
	bridge     *Bridge
	client     *Client
	state      SupervisorState
	onChange   func(string, any)
	onApproval func(PendingApproval)
	onExpired  func([]string)
	owned      map[string]string
	pending    map[string]pendingApprovalResponse
}

func NewSupervisor(executable string, onChange func(string, any)) *Supervisor {
	return &Supervisor{executable: executable, onChange: onChange, owned: map[string]string{}, pending: map[string]pendingApprovalResponse{}}
}

func (s *Supervisor) SetChangePublisher(publish func(string, any)) {
	s.mu.Lock()
	s.onChange = publish
	s.mu.Unlock()
}

func (s *Supervisor) SetApprovalHandlers(created func(PendingApproval), expired func([]string)) {
	s.mu.Lock()
	s.onApproval, s.onExpired = created, expired
	s.mu.Unlock()
}

func (s *Supervisor) publish(kind string, value any) {
	s.mu.RLock()
	publish := s.onChange
	s.mu.RUnlock()
	if publish != nil {
		publish(kind, value)
	}
}

func restartBackoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	delay := time.Second << min(attempt, 4)
	if delay > 30*time.Second {
		return 30 * time.Second
	}
	if attempt >= 5 {
		return 30 * time.Second
	}
	return delay
}

func (s *Supervisor) Run(ctx context.Context) {
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return
		}
		client, err := StartProcess(ctx, s.executable, "app-server", "--stdio")
		if err == nil {
			bridge := NewBridge(client)
			initCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			status, initErr := bridge.Initialize(initCtx)
			cancel()
			if initErr == nil {
				s.setReady(client, bridge, status)
				s.publish("codex.thread.changed", map[string]string{"state": "connected"})
				serving := true
				for serving {
					select {
					case <-ctx.Done():
						client.Close()
						s.expireClient(client)
						return
					case <-client.Done():
						err = fmt.Errorf("Codex App Server exited")
						serving = false
					case note := <-client.Notifications():
						s.handleNotification(note)
					case request := <-client.Requests():
						s.handleRequest(client, request)
					}
				}
				s.expireClient(client)
			} else {
				err = initErr
				client.Close()
			}
		}
		s.setUnavailable(err)
		s.publish("codex.thread.changed", map[string]string{"state": "unavailable"})
		timer := time.NewTimer(restartBackoff(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Supervisor) handleNotification(note RPCNotification) {
	kind := "codex.thread.changed"
	if strings.HasPrefix(note.Method, "turn/") || strings.HasPrefix(note.Method, "item/") {
		kind = "codex.turn.changed"
	}
	s.publish(kind, map[string]any{"method": note.Method, "params": note.Params})
}

func approvalDecision(method, decision string) (map[string]string, error) {
	if method != "item/commandExecution/requestApproval" && method != "item/fileChange/requestApproval" {
		return nil, fmt.Errorf("unsupported Codex approval method")
	}
	switch decision {
	case "approve":
		return map[string]string{"decision": "accept"}, nil
	case "deny":
		return map[string]string{"decision": "decline"}, nil
	default:
		return nil, fmt.Errorf("Codex approval decision must be approve or deny")
	}
}

func (s *Supervisor) handleRequest(client *Client, request RPCRequest) {
	decision, supported := approvalDecision(request.Method, "deny")
	if supported != nil {
		_ = client.Respond(request.ID, nil, &rpcErrorBody{Code: -32601, Message: "unsupported Project Zero App Server request"})
		return
	}
	var params struct {
		ThreadID  string `json:"threadId"`
		TurnID    string `json:"turnId"`
		ItemID    string `json:"itemId"`
		Reason    string `json:"reason"`
		Command   string `json:"command"`
		StartedAt int64  `json:"startedAtMs"`
	}
	if len(request.Params) > 64*1024 || json.Unmarshal(request.Params, &params) != nil || params.ThreadID == "" || params.TurnID == "" || params.ItemID == "" {
		_ = client.Respond(request.ID, decision, nil)
		return
	}
	s.mu.RLock()
	_, owned := s.owned[params.ThreadID]
	s.mu.RUnlock()
	if !owned {
		_ = client.Respond(request.ID, decision, nil)
		return
	}
	created := time.UnixMilli(params.StartedAt).UTC()
	if params.StartedAt <= 0 {
		created = time.Now().UTC()
	}
	summary := strings.TrimSpace(params.Reason)
	if command := strings.TrimSpace(params.Command); command != "" {
		if summary != "" {
			summary += " — "
		}
		summary += command
	}
	if len(summary) > 4096 {
		summary = summary[:4096]
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		_ = client.Respond(request.ID, decision, nil)
		return
	}
	approval := PendingApproval{ID: "codex-" + hex.EncodeToString(random[:]), Method: request.Method, ThreadID: params.ThreadID, TurnID: params.TurnID, ItemID: params.ItemID, Summary: summary, CreatedAt: created}
	s.mu.Lock()
	s.pending[approval.ID] = pendingApprovalResponse{client: client, id: append(json.RawMessage(nil), request.ID...), method: request.Method}
	createdHandler := s.onApproval
	s.mu.Unlock()
	if createdHandler != nil {
		createdHandler(approval)
	}
	s.publish("approval.changed", approval)
}

func (s *Supervisor) RespondApproval(id, decision string) error {
	s.mu.Lock()
	pending, ok := s.pending[id]
	if ok {
		delete(s.pending, id)
	}
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("Codex approval is no longer live")
	}
	result, err := approvalDecision(pending.method, decision)
	if err != nil {
		return err
	}
	if err = pending.client.Respond(pending.id, result, nil); err != nil {
		return fmt.Errorf("Codex approval response delivery uncertain: %w", err)
	}
	return nil
}

func (s *Supervisor) expireClient(client *Client) {
	s.mu.Lock()
	var ids []string
	for id, pending := range s.pending {
		if pending.client == client {
			ids = append(ids, id)
			delete(s.pending, id)
		}
	}
	expired := s.onExpired
	s.mu.Unlock()
	if len(ids) != 0 && expired != nil {
		expired(ids)
	}
}

func (s *Supervisor) setReady(client *Client, bridge *Bridge, status Status) {
	s.mu.Lock()
	for threadID, root := range s.owned {
		_ = bridge.ClaimOwned(threadID, root)
	}
	s.client = client
	s.bridge = bridge
	s.state = SupervisorState{Running: true, Status: status}
	s.mu.Unlock()
}

func (s *Supervisor) ClaimOwned(threadID, root string) error {
	s.mu.Lock()
	if threadID == "" || !filepath.IsAbs(root) {
		s.mu.Unlock()
		return fmt.Errorf("invalid Codex thread binding")
	}
	s.owned[threadID] = filepath.Clean(root)
	bridge := s.bridge
	s.mu.Unlock()
	if bridge != nil {
		return bridge.ClaimOwned(threadID, root)
	}
	return nil
}

func (s *Supervisor) setUnavailable(err error) {
	message := "Codex App Server unavailable"
	if err != nil {
		message = err.Error()
	}
	s.mu.Lock()
	s.client = nil
	s.bridge = nil
	s.state = SupervisorState{Running: false, Error: message, Status: Status{APIKey: false}}
	s.mu.Unlock()
}

func (s *Supervisor) Snapshot() SupervisorState { s.mu.RLock(); defer s.mu.RUnlock(); return s.state }

func (s *Supervisor) ready() (*Bridge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.bridge == nil {
		return nil, fmt.Errorf("Codex App Server unavailable")
	}
	return s.bridge, nil
}

func (s *Supervisor) ListThreads(ctx context.Context, archived bool, cursor string, cwds []string) (ThreadPage, error) {
	b, err := s.ready()
	if err != nil {
		return ThreadPage{}, err
	}
	return b.ListThreads(ctx, archived, cursor, cwds)
}
func (s *Supervisor) ReadThread(ctx context.Context, id string) (Thread, error) {
	b, err := s.ready()
	if err != nil {
		return Thread{}, err
	}
	return b.ReadThread(ctx, id)
}
func (s *Supervisor) ListTurns(ctx context.Context, id, cursor string) (TurnPage, error) {
	b, err := s.ready()
	if err != nil {
		return TurnPage{}, err
	}
	return b.ListTurns(ctx, id, cursor)
}
func (s *Supervisor) ListItems(ctx context.Context, id, turn, cursor string) (ItemPage, error) {
	b, err := s.ready()
	if err != nil {
		return ItemPage{}, err
	}
	return b.ListItems(ctx, id, turn, cursor)
}

func (s *Supervisor) CanMutate(thread Thread) bool {
	b, err := s.ready()
	return err == nil && b.CanMutate(thread)
}

func (s *Supervisor) StartThread(ctx context.Context, workload Workload, cwd string, selection ModelSelection) (Thread, error) {
	b, err := s.ready()
	if err != nil {
		return Thread{}, err
	}
	thread, err := b.StartThread(ctx, workload, cwd, selection)
	if err == nil {
		_ = s.ClaimOwned(thread.ID, cwd)
	}
	return thread, err
}

func (s *Supervisor) ResumeThread(ctx context.Context, id string, workload Workload, cwd string, selection ModelSelection) (Thread, error) {
	b, err := s.ready()
	if err != nil {
		return Thread{}, err
	}
	thread, err := b.ResumeThread(ctx, id, workload, cwd, selection)
	if err == nil {
		_ = s.ClaimOwned(id, cwd)
	}
	return thread, err
}

func (s *Supervisor) StartTurn(ctx context.Context, threadID, prompt, commandID string, workload Workload, selection ModelSelection, schema any) (StartedTurn, error) {
	b, err := s.ready()
	if err != nil {
		return StartedTurn{}, err
	}
	return b.StartTurn(ctx, threadID, prompt, commandID, workload, selection, schema)
}

func (s *Supervisor) SteerTurn(ctx context.Context, threadID, turnID, prompt, commandID string) error {
	b, err := s.ready()
	if err != nil {
		return err
	}
	return b.SteerTurn(ctx, threadID, turnID, prompt, commandID)
}

func (s *Supervisor) InterruptTurn(ctx context.Context, threadID, turnID string) error {
	b, err := s.ready()
	if err != nil {
		return err
	}
	return b.InterruptTurn(ctx, threadID, turnID)
}
