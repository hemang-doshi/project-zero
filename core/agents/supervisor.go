package agents

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"sort"
	"sync"
	"time"
)

type AdapterStatus string

const (
	StatusStopped      AdapterStatus = "stopped"
	StatusStarting     AdapterStatus = "starting"
	StatusReady        AdapterStatus = "ready"
	StatusAuthRequired AdapterStatus = "auth_required"
	StatusFailed       AdapterStatus = "failed"
)

type AdapterState struct {
	Name         string        `json:"name"`
	Status       AdapterStatus `json:"status"`
	Reason       string        `json:"reason"`
	Capabilities Capabilities  `json:"capabilities"`
}

const (
	crashWindow   = 5 * time.Minute
	maxCrashes    = 5
	maxBackoff    = time.Minute
	reasonGaveUp  = "crashed 5 times in 5m; retry required"
	reasonMissing = "not installed"
)

type entry struct {
	name    string
	startMu sync.Mutex // serialises launches

	// guarded by Supervisor.mu
	state   AdapterState
	adapter *ACPAdapter
	crashes []time.Time
	gen     int // bumped by Retry to cancel pending restarts
}

// Supervisor owns the adapter processes: it starts them on first use and
// restarts them with exponential backoff after an unexpected exit.
type Supervisor struct {
	cb         func(string) Callbacks
	adapterCfg map[string]AdapterConfig
	now        func() time.Time
	sleep      func(time.Duration)

	mu      sync.Mutex
	entries map[string]*entry
	closed  bool
	done    chan struct{}
	ctx     context.Context // cancelled by Close; bounds background launches
	cancel  context.CancelFunc
	exits   chan string
}

func NewSupervisor(cfg Config, cb func(adapter string) Callbacks, now func() time.Time, sleep func(time.Duration)) *Supervisor {
	s := &Supervisor{cb: cb, now: now, sleep: sleep, entries: map[string]*entry{},
		done: make(chan struct{}), exits: make(chan string, 16)}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if s.sleep == nil {
		s.sleep = func(d time.Duration) {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-t.C:
			case <-s.done:
			}
		}
	}
	for name := range cfg.Adapters {
		s.entries[name] = &entry{name: name, state: AdapterState{Name: name, Status: StatusStopped,
			Capabilities: Capabilities{AuthMethods: []AuthMethod{}}}}
	}
	s.adapterCfg = cfg.Adapters
	return s
}

// installed reports whether command is an existing executable regular file.
func installed(command string) bool {
	info, err := os.Stat(command)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

// Exits emits an adapter's name after it exited without being closed.
func (s *Supervisor) Exits() <-chan string { return s.exits }

func (s *Supervisor) States() []AdapterState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AdapterState, 0, len(s.entries))
	for _, e := range s.entries {
		st := e.state
		switch ok := installed(s.adapterCfg[e.name].Command); {
		case !ok:
			st.Status, st.Reason = StatusFailed, reasonMissing
		case st.Status == StatusFailed && st.Reason == reasonMissing:
			st.Status, st.Reason = StatusStopped, "" // installed since; the next Get starts it
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Get returns the running adapter, starting it first if needed.
func (s *Supervisor) Get(ctx context.Context, name string) (Adapter, error) {
	s.mu.Lock()
	e := s.entries[name]
	s.mu.Unlock()
	if e == nil {
		return nil, fmt.Errorf("VALIDATION: unknown adapter %s", name)
	}
	e.startMu.Lock()
	defer e.startMu.Unlock()
	s.mu.Lock()
	switch {
	case s.closed:
		s.mu.Unlock()
		return nil, errors.New("CONFLICT: supervisor closed")
	case e.adapter != nil:
		a := e.adapter
		s.mu.Unlock()
		return a, nil
	case e.state.Status == StatusFailed && e.state.Reason == reasonMissing && installed(s.adapterCfg[name].Command):
		// "not installed" is never sticky; crash give-ups stay until Retry.
	case e.state.Status == StatusFailed:
		reason := e.state.Reason
		s.mu.Unlock()
		return nil, fmt.Errorf("CONFLICT: adapter %s failed: %s", name, reason)
	case e.state.Status == StatusStarting:
		s.mu.Unlock()
		return nil, fmt.Errorf("CONFLICT: adapter %s restarting", name)
	}
	s.mu.Unlock()
	a, err := s.launch(ctx, e)
	if err == nil {
		return a, nil
	}
	switch {
	case ctx.Err() != nil: // the caller gave up (cancelled or past its deadline): not a crash
		s.mu.Lock()
		if e.state.Status == StatusStarting {
			e.state.Status, e.state.Reason = StatusStopped, ""
		}
		s.mu.Unlock()
	case !s.markedFailed(e): // a missing command is not a crash
		s.recordCrash(e)
	}
	return nil, err
}

// launch starts e's adapter. The caller holds e.startMu. On failure other than
// a missing command the caller must record a crash.
func (s *Supervisor) launch(ctx context.Context, e *entry) (*ACPAdapter, error) {
	s.mu.Lock()
	e.state.Status, e.state.Reason = StatusStarting, ""
	s.mu.Unlock()
	a := NewACPAdapter(e.name, s.adapterCfg[e.name], s.cb(e.name))
	caps, err := a.Start(ctx)
	if err != nil {
		_ = a.Close()
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			s.mu.Lock()
			e.state.Status, e.state.Reason = StatusFailed, reasonMissing
			s.mu.Unlock()
		}
		return nil, err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = a.Close()
		return nil, errors.New("CONFLICT: supervisor closed")
	}
	e.adapter = a
	e.state.Status, e.state.Capabilities = StatusReady, caps
	s.mu.Unlock()
	go s.watch(e, a)
	return a, nil
}

func (s *Supervisor) markedFailed(e *entry) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return e.state.Status == StatusFailed
}

func (s *Supervisor) watch(e *entry, a *ACPAdapter) {
	select {
	case <-a.Exited():
	case <-s.done:
		return
	}
	s.mu.Lock()
	if s.closed || e.adapter != a {
		s.mu.Unlock()
		return
	}
	e.adapter = nil
	s.crashLocked(e) // account before anyone can observe the gap
	s.mu.Unlock()
	select {
	case s.exits <- e.name:
	default: // the hub is not draining; never block the supervisor
	}
}

// recordCrash is crashLocked for a launch that never produced an adapter.
func (s *Supervisor) recordCrash(e *entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.crashLocked(e)
}

// crashLocked counts a crash in the sliding window and either schedules a
// restart after the backoff delay or gives up. s.mu is held and e.adapter is nil.
func (s *Supervisor) crashLocked(e *entry) {
	now := s.now()
	kept := e.crashes[:0]
	for _, t := range e.crashes {
		if now.Sub(t) < crashWindow {
			kept = append(kept, t)
		}
	}
	e.crashes = append(kept, now)
	if s.closed {
		return
	}
	if len(e.crashes) >= maxCrashes {
		e.state.Status, e.state.Reason = StatusFailed, reasonGaveUp
		return
	}
	e.state.Status, e.state.Reason = StatusStarting, ""
	delay := min(time.Second<<(len(e.crashes)-1), maxBackoff)
	go s.restart(e, delay, e.gen)
}

func (s *Supervisor) restart(e *entry, delay time.Duration, gen int) {
	s.sleep(delay)
	e.startMu.Lock()
	defer e.startMu.Unlock()
	s.mu.Lock()
	stale := s.closed || e.gen != gen
	s.mu.Unlock()
	if stale {
		return
	}
	// The command existed once, so a failure here is another crash unless it
	// is now missing (launch marks that failed).
	if _, err := s.launch(s.ctx, e); err != nil {
		if !s.markedFailed(e) {
			s.recordCrash(e)
		}
	}
}

// Retry clears the crash history and failed state so the next Get starts the
// adapter again.
func (s *Supervisor) Retry(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[name]
	if e == nil || e.adapter != nil {
		return
	}
	e.gen++
	e.crashes = nil
	e.state.Status, e.state.Reason = StatusStopped, ""
}

// MarkAuthRequired records that a running adapter needs authentication.
func (s *Supervisor) MarkAuthRequired(name string) { s.mark(name, StatusReady, StatusAuthRequired) }

// MarkReady records that a running adapter authenticated.
func (s *Supervisor) MarkReady(name string) { s.mark(name, StatusAuthRequired, StatusReady) }

func (s *Supervisor) mark(name string, from, to AdapterStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.entries[name]; e != nil && e.adapter != nil && e.state.Status == from {
		e.state.Status = to
	}
}

// Close stops every adapter concurrently and waits for them.
func (s *Supervisor) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.done)
	s.cancel()
	var running []*ACPAdapter
	for _, e := range s.entries {
		if e.adapter != nil {
			running = append(running, e.adapter)
		}
		e.state.Status, e.state.Reason = StatusStopped, ""
		e.adapter = nil
	}
	s.mu.Unlock()
	var wg sync.WaitGroup
	for _, a := range running {
		wg.Add(1)
		go func() { defer wg.Done(); _ = a.Close() }()
	}
	wg.Wait()
	return nil
}
