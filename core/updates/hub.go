package updates

import (
	"context"
	"encoding/json"
	"sync"
)

type Change struct {
	Cursor uint64          `json:"cursor"`
	Type   string          `json:"type"`
	Data   json.RawMessage `json:"data"`
}

type Batch struct {
	Cursor  uint64   `json:"cursor"`
	Resync  bool     `json:"resync"`
	Changes []Change `json:"changes"`
}

type Hub struct {
	mu       sync.Mutex
	capacity int
	cursor   uint64
	changes  []Change
	wake     chan struct{}
}

func New(capacity int) *Hub {
	if capacity < 1 {
		capacity = 1
	}
	return &Hub{capacity: capacity, wake: make(chan struct{})}
}

func (h *Hub) Publish(kind string, value any) uint64 {
	data, err := json.Marshal(value)
	if err != nil {
		data = []byte("null")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cursor++
	h.changes = append(h.changes, Change{Cursor: h.cursor, Type: kind, Data: data})
	if len(h.changes) > h.capacity {
		h.changes = append([]Change(nil), h.changes[len(h.changes)-h.capacity:]...)
	}
	close(h.wake)
	h.wake = make(chan struct{})
	return h.cursor
}

func (h *Hub) Current() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cursor
}

func (h *Hub) Wait(ctx context.Context, after uint64) Batch {
	for {
		h.mu.Lock()
		current := h.cursor
		if len(h.changes) != 0 && after+1 < h.changes[0].Cursor {
			h.mu.Unlock()
			return Batch{Cursor: current, Resync: true, Changes: []Change{}}
		}
		if after < current {
			out := make([]Change, 0, len(h.changes))
			for _, change := range h.changes {
				if change.Cursor > after {
					out = append(out, change)
				}
			}
			h.mu.Unlock()
			return Batch{Cursor: current, Changes: out}
		}
		wake := h.wake
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			return Batch{Cursor: current, Changes: []Change{}}
		case <-wake:
		}
	}
}
