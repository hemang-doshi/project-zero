package api

import (
	"sync"
	"time"
)

// controlWindow bounds reliable control traffic independently of replaceable
// telemetry. Firmware currently has a two-slot control queue, so the runtime
// never places a second capability invocation on the wire before the first is
// resolved.
type controlWindow struct {
	mu       sync.Mutex
	id       string
	deadline time.Time
}

func (w *controlWindow) available(now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.id != "" && !now.Before(w.deadline) {
		w.id = ""
		w.deadline = time.Time{}
	}
	return w.id == ""
}

func (w *controlWindow) start(id string, now time.Time, timeout time.Duration) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.id != "" && now.Before(w.deadline) {
		return false
	}
	w.id = id
	w.deadline = now.Add(timeout)
	return true
}

func (w *controlWindow) complete(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.id != id {
		return false
	}
	w.id = ""
	w.deadline = time.Time{}
	return true
}
