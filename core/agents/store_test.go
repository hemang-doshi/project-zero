package agents

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"projectzero.local/zero/core/storage"
)

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Millisecond)
	return c.t
}

func newTestStore(t *testing.T, lim StoreLimits, onFlush func([]Event)) *Store {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	c := &testClock{t: time.Date(2026, 10, 29, 9, 0, 0, 0, time.UTC)}
	return NewStore(db, c.now, lim, onFlush)
}

func createSession(t *testing.T, s *Store, id SessionID, status string) {
	t.Helper()
	if err := s.CreateSession(context.Background(), SessionRecord{ID: id, Adapter: "test", Cwd: "/tmp", Status: status}); err != nil {
		t.Fatal(err)
	}
}

func flush(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func events(t *testing.T, s *Store, id SessionID) []Event {
	t.Helper()
	evs, err := s.Events(context.Background(), id, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func decode[T any](t *testing.T, ev Event) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(ev.Data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAppendMergesChunksWithinBatch(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "running")
	for _, c := range []string{"Hel", "lo, ", "world"} {
		s.Append("s1", KindAgent, AgentData{MessageID: "m1", Text: c})
	}
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) != 1 || evs[0].Seq != 1 {
		t.Fatalf("events = %+v", evs)
	}
	if d := decode[AgentData](t, evs[0]); d.Text != "Hello, world" || d.MessageID != "m1" {
		t.Fatalf("data = %+v", d)
	}
}

func TestChunksAcrossFlushesBecomeSeparateRows(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "running")
	s.Append("s1", KindAgent, AgentData{MessageID: "m1", Text: "a"})
	flush(t, s)
	s.Append("s1", KindAgent, AgentData{MessageID: "m1", Text: "b"})
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) != 2 || evs[0].Seq != 1 || evs[1].Seq != 2 {
		t.Fatalf("events = %+v", evs)
	}
	for _, ev := range evs {
		if decode[AgentData](t, ev).MessageID != "m1" {
			t.Fatalf("messageId lost: %s", ev.Data)
		}
	}
}

func TestLongMessageSpansRowsWithinBound(t *testing.T) {
	lim := DefaultLimits
	lim.RowBytes = 64 << 10
	s := newTestStore(t, lim, nil)
	createSession(t, s, "s1", "running")
	var in strings.Builder
	for i := range 300 {
		c := strings.Repeat(string(rune('a'+i%26)), 1024)
		in.WriteString(c)
		s.Append("s1", KindAgent, AgentData{MessageID: "m1", Text: c})
	}
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) < 2 {
		t.Fatalf("rows = %d, want several", len(evs))
	}
	var out strings.Builder
	for _, ev := range evs {
		raw, _ := json.Marshal(ev)
		if len(raw) > 65536 {
			t.Fatalf("row %d is %d bytes", ev.Seq, len(raw))
		}
		out.WriteString(decode[AgentData](t, ev).Text)
	}
	if out.String() != in.String() {
		t.Fatal("concatenated text differs from input")
	}
}

func TestToolOutputTruncatedAtRowBound(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "running")
	code := 0
	out := strings.Repeat("output line é\n", 200<<10/15)
	s.Append("s1", KindToolUpdate, ToolData{ToolCallID: "t1", Content: []ToolContent{{Type: "terminal", Output: out, ExitCode: &code}}})
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) != 1 {
		t.Fatalf("rows = %d", len(evs))
	}
	raw, _ := json.Marshal(evs[0])
	if len(raw) > 64<<10 {
		t.Fatalf("row is %d bytes", len(raw))
	}
	d := decode[ToolData](t, evs[0])
	if !d.Truncated || !strings.HasPrefix(out, d.Content[0].Output) || len(d.Content[0].Output) == 0 {
		t.Fatalf("truncated=%v len=%d", d.Truncated, len(d.Content[0].Output))
	}
}

func TestFlushOnBatchSize(t *testing.T) {
	lim := DefaultLimits
	lim.FlushBatch, lim.FlushEvery = 64, time.Hour
	flushed := make(chan []Event, 4)
	s := newTestStore(t, lim, func(evs []Event) { flushed <- evs })
	createSession(t, s, "s1", "running")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for range 63 {
		s.Append("s1", KindUser, UserData{Text: "hi"})
	}
	select {
	case <-flushed:
		t.Fatal("flushed before batch size")
	case <-time.After(50 * time.Millisecond):
	}
	s.Append("s1", KindUser, UserData{Text: "hi"})
	select {
	case evs := <-flushed:
		if len(evs) != 64 {
			t.Fatalf("flushed %d events", len(evs))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("64th append did not trigger a flush")
	}
}

func TestSessionEventBoundPrunesOldest(t *testing.T) {
	lim := DefaultLimits
	lim.SessionEvents = 10
	s := newTestStore(t, lim, nil)
	createSession(t, s, "s1", "running")
	for range 15 {
		s.Append("s1", KindUser, UserData{Text: "hi"})
	}
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) != 10 {
		t.Fatalf("rows = %d", len(evs))
	}
	if evs[0].Kind != KindDivider || decode[DividerData](t, evs[0]).Text != "Earlier history removed" {
		t.Fatalf("oldest = %s %s", evs[0].Kind, evs[0].Data)
	}
	for i := 1; i < len(evs); i++ {
		if evs[i].Seq <= evs[i-1].Seq || evs[i].Kind == KindDivider {
			t.Fatalf("seq %d after %d (%s)", evs[i].Seq, evs[i-1].Seq, evs[i].Kind)
		}
	}
	if evs[len(evs)-1].Seq != 15 {
		t.Fatalf("newest seq = %d", evs[len(evs)-1].Seq)
	}
	// A second prune keeps a single divider.
	for range 5 {
		s.Append("s1", KindUser, UserData{Text: "hi"})
	}
	flush(t, s)
	evs = events(t, s, "s1")
	if len(evs) != 10 || evs[0].Kind != KindDivider || evs[1].Kind == KindDivider || evs[9].Seq != 20 {
		t.Fatalf("after second prune: %d rows, first %s, last seq %d", len(evs), evs[0].Kind, evs[len(evs)-1].Seq)
	}
	r, err := s.Session(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, ev := range evs {
		sum += int64(len(ev.Data))
	}
	if r.Bytes != sum {
		t.Fatalf("bytes = %d, want %d", r.Bytes, sum)
	}
}

func TestTotalBoundPrunesLeastRecentlyUpdated(t *testing.T) {
	lim := DefaultLimits
	lim.TotalBytes = 3000
	s := newTestStore(t, lim, nil)
	createSession(t, s, "old", "idle")
	createSession(t, s, "new", "idle")
	text := strings.Repeat("x", 1000)
	s.Append("old", KindUser, UserData{Text: text})
	flush(t, s)
	s.Append("new", KindUser, UserData{Text: text})
	flush(t, s)
	if len(events(t, s, "old")) != 1 {
		t.Fatal("pruned below the bound")
	}
	s.Append("new", KindUser, UserData{Text: text})
	flush(t, s)
	old := events(t, s, "old")
	if len(old) != 1 || old[0].Kind != KindDivider || old[0].Seq != 1 {
		t.Fatalf("old = %+v", old)
	}
	if n := len(events(t, s, "new")); n != 2 {
		t.Fatalf("new rows = %d", n)
	}
	// The seq counter survives pruning and reload.
	s2 := NewStore(s.db, s.now, lim, nil)
	if ev := s2.Append("old", KindUser, UserData{Text: "x"}); ev.Seq != 2 {
		t.Fatalf("next seq = %d", ev.Seq)
	}
}

func TestDeleteRemovesEvents(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	ctx := context.Background()
	createSession(t, s, "s1", "idle")
	s.Append("s1", KindUser, UserData{Text: "hi"})
	flush(t, s)
	s.Append("s1", KindUser, UserData{Text: "pending"})
	if err := s.Delete(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	flush(t, s)
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM agent_events").Scan(&n); err != nil || n != 0 {
		t.Fatalf("events left = %d (%v)", n, err)
	}
	if _, err := s.Session(ctx, "s1"); err == nil {
		t.Fatal("session still exists")
	}
}

func TestMarkRunningInterrupted(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	ctx := context.Background()
	for id, st := range map[SessionID]string{"a": "running", "b": "waiting", "c": "idle"} {
		createSession(t, s, id, st)
	}
	n, err := s.MarkRunningInterrupted(ctx)
	if err != nil || n != 2 {
		t.Fatalf("n = %d, err = %v", n, err)
	}
	for id, want := range map[SessionID]string{"a": "interrupted", "b": "interrupted", "c": "idle"} {
		r, err := s.Session(ctx, id)
		if err != nil || r.Status != want {
			t.Fatalf("%s: %q %v", id, r.Status, err)
		}
	}
}

func TestStoreSessionsUpdateAndList(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	ctx := context.Background()
	for _, id := range []SessionID{"a", "b", "c"} {
		if err := s.CreateSession(ctx, SessionRecord{ID: id, Adapter: "test", Project: "p", Cwd: "/tmp", Status: "idle"}); err != nil {
			t.Fatal(err)
		}
	}
	createSession(t, s, "other", "idle")
	r, err := s.UpdateSession(ctx, "a", func(r *SessionRecord) { r.Title = "renamed" })
	if err != nil || r.Title != "renamed" {
		t.Fatalf("%+v %v", r, err)
	}
	var got []SessionID
	cursor := ""
	for {
		page, next, err := s.ListSessions(ctx, "p", 2, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range page {
			got = append(got, r.ID)
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if strings.Join([]string{string(got[0]), string(got[1]), string(got[2])}, ",") != "a,c,b" || len(got) != 3 {
		t.Fatalf("order = %v", got)
	}
	if _, err := s.Session(ctx, "missing"); err == nil {
		t.Fatal("missing session found")
	}
}
