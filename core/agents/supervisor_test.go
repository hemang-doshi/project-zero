package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type sleeps struct {
	mu sync.Mutex
	d  []time.Duration
}

func (s *sleeps) sleep(d time.Duration) { s.mu.Lock(); s.d = append(s.d, d); s.mu.Unlock() }
func (s *sleeps) got() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.d...)
}

func newTestSupervisor(t *testing.T, name string, cfg AdapterConfig, sl *sleeps) *Supervisor {
	t.Helper()
	s := NewSupervisor(Config{Adapters: map[string]AdapterConfig{name: cfg}},
		func(string) Callbacks { return Callbacks{Update: func(AgentSessionID, Kind, any) {}} },
		time.Now, sl.sleep)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func state(t *testing.T, s *Supervisor, name string) AdapterState {
	t.Helper()
	for _, st := range s.States() {
		if st.Name == name {
			return st
		}
	}
	t.Fatalf("no state for %s", name)
	return AdapterState{}
}

func waitStatus(t *testing.T, s *Supervisor, name string, want AdapterStatus) AdapterState {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if st := state(t, s, name); st.Status == want {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("status = %+v, want %s", state(t, s, name), want)
	return AdapterState{}
}

func TestSupervisorBackoffSequence(t *testing.T) {
	sl := &sleeps{}
	s := newTestSupervisor(t, "a", fakeAgentCommand(t, "crash_start"), sl)
	if _, err := s.Get(context.Background(), "a"); err == nil {
		t.Fatal("Get succeeded for a crashing agent")
	}
	st := waitStatus(t, s, "a", StatusFailed)
	if st.Reason != "crashed 5 times in 5m; retry required" {
		t.Fatalf("reason = %q", st.Reason)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	got := sl.got()
	if len(got) != len(want) {
		t.Fatalf("sleeps = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sleeps = %v, want %v", got, want)
		}
	}
	if _, err := s.Get(context.Background(), "a"); err == nil {
		t.Fatal("Get succeeded while failed")
	}
}

func TestSupervisorRetryResetsAfterGiveUp(t *testing.T) {
	sl := &sleeps{}
	cfg := fakeAgentCommand(t, "crash_start")
	s := newTestSupervisor(t, "a", cfg, sl)
	_, _ = s.Get(context.Background(), "a")
	waitStatus(t, s, "a", StatusFailed)
	s.Retry("a")
	if st := state(t, s, "a"); st.Status != StatusStopped || st.Reason != "" {
		t.Fatalf("after Retry = %+v", st)
	}
	_, _ = s.Get(context.Background(), "a")
	waitStatus(t, s, "a", StatusFailed)
	if got := sl.got(); len(got) != 8 || got[4] != time.Second {
		t.Fatalf("sleeps = %v, want the sequence restarted from 1s", got)
	}
}

func TestSupervisorMissingCommand(t *testing.T) {
	sl := &sleeps{}
	s := newTestSupervisor(t, "a", AdapterConfig{Command: "/nonexistent/zero-agent"}, sl)
	if _, err := s.Get(context.Background(), "a"); err == nil {
		t.Fatal("Get succeeded")
	}
	if st := state(t, s, "a"); st.Status != StatusFailed || st.Reason != "not installed" {
		t.Fatalf("state = %+v", st)
	}
	if len(sl.got()) != 0 {
		t.Fatalf("slept for a missing command: %v", sl.got())
	}
}

func TestSupervisorAuthRequiredStatus(t *testing.T) {
	sl := &sleeps{}
	s := newTestSupervisor(t, "a", fakeAgentCommand(t, "auth"), sl)
	a, err := s.Get(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	st := state(t, s, "a")
	if st.Status != StatusReady || len(st.Capabilities.AuthMethods) != 1 || st.Capabilities.AuthMethods[0].ID != "claude-ai-login" {
		t.Fatalf("state = %+v", st)
	}
	s.MarkAuthRequired("a")
	if st := state(t, s, "a"); st.Status != StatusAuthRequired {
		t.Fatalf("state = %+v", st)
	}
	if b, err := s.Get(context.Background(), "a"); err != nil || b != a {
		t.Fatalf("Get while auth_required = %v, %v", b, err)
	}
	s.MarkReady("a")
	s.Retry("a")
	if st := state(t, s, "a"); st.Status != StatusReady {
		t.Fatalf("state = %+v", st)
	}
	if b, err := s.Get(context.Background(), "a"); err != nil || b != a {
		t.Fatalf("Get after MarkReady = %v, %v", b, err)
	}
}

func TestSupervisorUnknownAdapter(t *testing.T) {
	s := newTestSupervisor(t, "a", fakeAgentCommand(t, "echo"), &sleeps{})
	if _, err := s.Get(context.Background(), "b"); err == nil || err.Error() != "VALIDATION: unknown adapter b" {
		t.Fatalf("err = %v", err)
	}
}

func TestSupervisorRunningCrashEmitsExitAndRestarts(t *testing.T) {
	sl := &sleeps{}
	s := newTestSupervisor(t, "a", fakeAgentCommand(t, "crash"), sl)
	a, err := s.Get(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	sid, _, err := a.NewSession(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = a.Prompt(context.Background(), sid, []Block{{Type: "text", Text: "hi"}})
	select {
	case n := <-s.Exits():
		if n != "a" {
			t.Fatalf("exit = %q", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no exit event")
	}
	// Accounting precedes the exit event, so the status can no longer be stale.
	waitStatus(t, s, "a", StatusReady)
	if got := sl.got(); len(got) != 1 || got[0] != time.Second {
		t.Fatalf("sleeps = %v", got)
	}
	if b, err := s.Get(context.Background(), "a"); err != nil || b == a {
		t.Fatalf("Get after restart = %v, %v (same adapter: %v)", b, err, b == a)
	}
}

func TestSupervisorCloseKillsChildren(t *testing.T) {
	s := newTestSupervisor(t, "a", fakeAgentCommand(t, "echo"), &sleeps{})
	a, err := s.Get(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	pid := a.(*ACPAdapter).pid()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !gone(pid, 3*time.Second) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatal("agent process outlived Close")
	}
	if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		t.Fatal("process still present")
	}
	if _, err := s.Get(context.Background(), "a"); err == nil || err.Error() != "CONFLICT: supervisor closed" {
		t.Fatalf("Get after Close: %v", err)
	}
	select {
	case n := <-s.Exits():
		t.Fatalf("Close produced exit event %q", n)
	default:
	}
}

func TestSupervisorGetRacingExitLeavesNoOrphan(t *testing.T) {
	marker := fmt.Sprintf("-zero-marker=%d", time.Now().UnixNano())
	cfg := fakeAgentCommand(t, "crash")
	cfg.Args = []string{marker}
	sl := &sleeps{}
	s := newTestSupervisor(t, "a", cfg, sl)
	for round := 0; round < 3; round++ {
		a, err := s.Get(context.Background(), "a")
		if err != nil {
			t.Fatal(err)
		}
		sid, _, err := a.NewSession(context.Background(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-stop:
						return
					default:
						_, _ = s.Get(context.Background(), "a")
					}
				}
			}()
		}
		_, _ = a.Prompt(context.Background(), sid, []Block{{Type: "text", Text: "hi"}})
		select {
		case <-s.Exits():
		case <-time.After(10 * time.Second):
			t.Fatal("no exit event")
		}
		waitStatus(t, s, "a", StatusReady)
		close(stop)
		wg.Wait()
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		out, _ := exec.Command("pgrep", "-f", marker).Output()
		if strings.TrimSpace(string(out)) == "" {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("orphaned agent processes: %s", out)
		}
	}
}

func TestStatesReportsNotInstalled(t *testing.T) {
	dir := t.TempDir()
	plain, exe := filepath.Join(dir, "plain"), filepath.Join(dir, "exe")
	if err := os.WriteFile(plain, []byte("#!/bin/sh\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	s := NewSupervisor(Config{Adapters: map[string]AdapterConfig{
		"missing": {Command: "/nonexistent/zero-agent"}, "plain": {Command: plain}, "dir": {Command: dir}, "exe": {Command: exe}}},
		func(string) Callbacks { return Callbacks{} }, time.Now, nil)
	t.Cleanup(func() { _ = s.Close() })
	for _, name := range []string{"missing", "plain", "dir"} {
		if st := state(t, s, name); st.Status != StatusFailed || st.Reason != "not installed" {
			t.Fatalf("%s: %+v", name, st)
		}
	}
	if st := state(t, s, "exe"); st.Status != StatusStopped || st.Reason != "" {
		t.Fatalf("exe: %+v", st)
	}
}

func TestNotInstalledClearsWhenCommandAppears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent")
	cfg := fakeAgentCommand(t, "echo")
	target := cfg.Command
	cfg.Command = path
	s := newTestSupervisor(t, "a", cfg, &sleeps{})
	if _, err := s.Get(context.Background(), "a"); err == nil {
		t.Fatal("Get succeeded without a command")
	}
	if st := state(t, s, "a"); st.Status != StatusFailed || st.Reason != "not installed" {
		t.Fatalf("missing: %+v", st)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if st := state(t, s, "a"); st.Status != StatusStopped || st.Reason != "" {
		t.Fatalf("installed: %+v", st)
	}
	if _, err := s.Get(context.Background(), "a"); err != nil {
		t.Fatalf("Get after install: %v", err)
	}
	if st := state(t, s, "a"); st.Status != StatusReady {
		t.Fatalf("started: %+v", st)
	}
}

func TestSupervisorCallerCancelIsNotACrash(t *testing.T) {
	s := newTestSupervisor(t, "a", fakeAgentCommand(t, "slow_init"), &sleeps{})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := s.Get(ctx, "a"); err == nil {
		t.Fatal("Get succeeded past its deadline")
	}
	s.mu.Lock()
	n := len(s.entries["a"].crashes)
	s.mu.Unlock()
	if st := state(t, s, "a"); n != 0 || st.Status != StatusStopped {
		t.Fatalf("crashes = %d, state = %+v", n, st)
	}
}
