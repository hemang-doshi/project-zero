package codex

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type SupervisorState struct {
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
	Status  Status `json:"status"`
}

type Supervisor struct {
	executable string
	mu         sync.RWMutex
	bridge     *Bridge
	client     *Client
	state      SupervisorState
	onChange   func(string, any)
}

func NewSupervisor(executable string, onChange func(string, any)) *Supervisor {
	return &Supervisor{executable: executable, onChange: onChange}
}

func (s *Supervisor) SetChangePublisher(publish func(string, any)) {
	s.mu.Lock()
	s.onChange = publish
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
				select {
				case <-ctx.Done():
					client.Close()
					return
				case <-client.Done():
					err = fmt.Errorf("Codex App Server exited")
				}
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

func (s *Supervisor) setReady(client *Client, bridge *Bridge, status Status) {
	s.mu.Lock()
	s.client = client
	s.bridge = bridge
	s.state = SupervisorState{Running: true, Status: status}
	s.mu.Unlock()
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

func (s *Supervisor) ListThreads(ctx context.Context, archived bool, cursor string) (ThreadPage, error) {
	b, err := s.ready()
	if err != nil {
		return ThreadPage{}, err
	}
	return b.ListThreads(ctx, archived, cursor)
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
