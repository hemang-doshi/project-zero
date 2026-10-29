package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"projectzero.local/zero/core/agents"
	"projectzero.local/zero/core/runtime"
)

const (
	agentBodyLimit = 64 << 20
	agentPageMax   = 1000 // rows per events page and per stream backfill query
	sessionPageMax = 500
	commandTimeout = 2 * time.Minute
	loginTimeout   = 10 * time.Minute
)

// agentRequest is runtime.Request without dry_run: agent ops have no dry run.
type agentRequest struct {
	ID   string          `json:"id"`
	Op   string          `json:"op"`
	Body json.RawMessage `json:"body"`
}

// registerAgents adds the agent routes. Without a hub they answer 503.
func registerAgents(mux *http.ServeMux, r *runtime.Runtime, hub *agents.Hub, streams context.Context, reply func(http.ResponseWriter, any), fail func(http.ResponseWriter, error)) {
	routes := []string{"GET /v0.1/agents", "GET /v0.1/agents/sessions", "GET /v0.1/agents/sessions/{id}/events",
		"GET /v0.1/agents/sessions/{id}/stream", "GET /v0.1/agents/stream", "POST /v0.1/agents/commands"}
	if hub == nil {
		for _, route := range routes {
			mux.HandleFunc(route, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				json.NewEncoder(w).Encode(map[string]string{"error": "UNAVAILABLE: agents disabled"})
			})
		}
		return
	}
	mux.HandleFunc(routes[0], func(w http.ResponseWriter, q *http.Request) {
		reply(w, map[string]any{"version": "0.1", "agents": hub.Agents()})
	})
	mux.HandleFunc(routes[1], func(w http.ResponseWriter, q *http.Request) {
		limit, err := intParam(q, "limit", 100, sessionPageMax)
		if err != nil {
			fail(w, err)
			return
		}
		sessions, next, err := hub.Sessions(q.Context(), q.URL.Query().Get("project"), int(limit), q.URL.Query().Get("cursor"))
		if err != nil {
			if strings.HasPrefix(err.Error(), "bad cursor") {
				fail(w, errors.New("VALIDATION: bad cursor"))
			} else {
				fail(w, errors.New("CONFLICT: session store unavailable"))
			}
			return
		}
		if sessions == nil {
			sessions = []agents.SessionRecord{}
		}
		reply(w, map[string]any{"version": "0.1", "sessions": sessions, "cursor": next})
	})
	mux.HandleFunc(routes[2], func(w http.ResponseWriter, q *http.Request) {
		after, err := intParam(q, "after", 0, -1)
		if err != nil {
			fail(w, err)
			return
		}
		limit, err := intParam(q, "limit", agentPageMax, agentPageMax)
		if err != nil {
			fail(w, err)
			return
		}
		if limit == 0 {
			limit = agentPageMax // the store reads 0 as unbounded
		}
		id := agents.SessionID(q.PathValue("id"))
		if err := knownSession(q, hub, id); err != nil {
			fail(w, err)
			return
		}
		events, err := hub.Events(q.Context(), id, after, int(limit))
		if err != nil {
			fail(w, errors.New("CONFLICT: session store unavailable"))
			return
		}
		if events == nil {
			events = []agents.Event{}
		}
		reply(w, map[string]any{"version": "0.1", "events": events})
	})
	mux.HandleFunc(routes[3], func(w http.ResponseWriter, q *http.Request) {
		after, err := intParam(q, "after", 0, -1)
		if err != nil {
			fail(w, err)
			return
		}
		id := agents.SessionID(q.PathValue("id"))
		if err := knownSession(q, hub, id); err != nil {
			fail(w, err)
			return
		}
		// Subscribe before reading stored rows: a row committed in between
		// arrives on the channel and is dropped by seq if already sent.
		live, cancel := hub.Subscribe(id)
		defer cancel()
		send, ok := openSSE(w, fail)
		if !ok {
			return
		}
		streamEvents(streamDone(q, streams), send, func(after int64) ([]agents.Event, error) {
			return hub.Events(q.Context(), id, after, agentPageMax)
		}, live, after)
	})
	mux.HandleFunc(routes[4], func(w http.ResponseWriter, q *http.Request) {
		live, cancel := hub.SubscribeList()
		defer cancel()
		send, ok := openSSE(w, fail)
		if !ok {
			return
		}
		done := streamDone(q, streams)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case rec, ok := <-live:
				if !ok {
					return
				}
				if err := send("session", rec); err != nil {
					return
				}
			case <-ticker.C:
				if err := send("", nil); err != nil {
					return
				}
			}
		}
	})
	mux.HandleFunc(routes[5], func(w http.ResponseWriter, q *http.Request) {
		var v agentRequest
		q.Body = http.MaxBytesReader(w, q.Body, agentBodyLimit)
		if err := decodeStrict(q.Body, &v); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				json.NewEncoder(w).Encode(map[string]string{"error": "VALIDATION: body exceeds 64 MiB"})
				return
			}
			fail(w, err)
			return
		}
		if !strings.HasPrefix(v.Op, "agent.") {
			fail(w, fmt.Errorf("VALIDATION: unknown op %s", v.Op))
			return
		}
		// Commands are synchronous and may start an agent or wait on a login:
		// extend past the server's write timeout.
		d := commandTimeout
		if v.Op == "agent.login" {
			d = loginTimeout
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d))
		request := runtime.Request{ID: v.ID, Op: v.Op, Body: v.Body}
		out, err := r.Idempotent(q.Context(), "owner", request, func() (runtime.Response, error) {
			data, err := hub.Execute(q.Context(), "owner", v.Op, v.Body)
			return runtime.Response{Version: "0.1", ID: v.ID, Status: "SUCCEEDED", Data: data}, err
		})
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, out)
	})
}

// knownSession rejects ids the store does not have.
func knownSession(q *http.Request, hub *agents.Hub, id agents.SessionID) error {
	ok, err := hub.HasSession(q.Context(), id)
	switch {
	case err != nil:
		return errors.New("CONFLICT: session store unavailable")
	case !ok:
		return errors.New("VALIDATION: unknown session")
	}
	return nil
}

// streamEvents sends stored rows after after, page by page, then live rows.
// live was subscribed before the first page, so a row committed meanwhile
// arrives both ways; anything at or below the last sent seq is dropped.
// It returns when done closes, a write fails, or the hub closes live
// (a slow subscriber; the client resumes from its last seq).
func streamEvents(done <-chan struct{}, send func(string, any) error, page func(int64) ([]agents.Event, error), live <-chan agents.Event, after int64) {
	last := after
	for {
		events, err := page(last)
		if err != nil {
			log.Printf("agents: stream page read failed after seq %d: %v", last, err)
			return
		}
		if len(events) == 0 { // pages may be cut short by the store's byte cap
			break
		}
		for _, ev := range events {
			if err = send("agent", ev); err != nil {
				return
			}
			last = ev.Seq
		}
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case ev, ok := <-live:
			if !ok {
				return
			}
			if ev.Seq <= last {
				continue
			}
			if err := send("agent", ev); err != nil {
				return
			}
			last = ev.Seq
		case <-ticker.C:
			if err := send("", nil); err != nil {
				return
			}
		}
	}
}

// openSSE starts an event stream and returns its frame writer. The response
// outlives the server's write timeout; each frame gets its own 5 s deadline so
// a stalled reader cannot pin the handler. An empty name writes a keep-alive comment.
func openSSE(w http.ResponseWriter, fail func(http.ResponseWriter, error)) (func(string, any) error, bool) {
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Time{}); err != nil {
		fail(w, err)
		return nil, false
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	write := func(frame func() error) error {
		if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		if err := frame(); err != nil {
			return err
		}
		if err := controller.Flush(); err != nil {
			return err
		}
		return controller.SetWriteDeadline(time.Time{})
	}
	send := func(name string, value any) error {
		return write(func() error {
			if name == "" {
				_, err := fmt.Fprint(w, ": keepalive\n\n")
				return err
			}
			data, err := json.Marshal(value)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data)
			return err
		})
	}
	// Send headers now so the client knows the subscription is live.
	if err := write(func() error { w.WriteHeader(http.StatusOK); return nil }); err != nil {
		return nil, false
	}
	return send, true
}

// intParam parses a non-negative integer query parameter; max < 0 means no cap,
// otherwise larger values are clamped to max.
func intParam(q *http.Request, name string, def, max int64) (int64, error) {
	s := q.URL.Query().Get(name)
	if s == "" {
		return def, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("VALIDATION: %s must be a non-negative integer", name)
	}
	if max >= 0 && v > max {
		v = max
	}
	return v, nil
}
