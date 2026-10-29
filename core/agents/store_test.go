package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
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

func add(t *testing.T, s *Store, id SessionID, kind Kind, data any) []Event {
	t.Helper()
	evs, err := s.Append(id, kind, data)
	if err != nil {
		t.Fatal(err)
	}
	return evs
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
		add(t, s, "s1", KindAgent, AgentData{MessageID: "m1", Text: c})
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
	add(t, s, "s1", KindAgent, AgentData{MessageID: "m1", Text: "a"})
	flush(t, s)
	add(t, s, "s1", KindAgent, AgentData{MessageID: "m1", Text: "b"})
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
		add(t, s, "s1", KindAgent, AgentData{MessageID: "m1", Text: c})
	}
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) < 2 {
		t.Fatalf("rows = %d, want several", len(evs))
	}
	var out strings.Builder
	for _, ev := range evs {
		if len(ev.Data) > 65536 {
			t.Fatalf("row %d is %d bytes", ev.Seq, len(ev.Data))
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
	add(t, s, "s1", KindToolUpdate, ToolData{ToolCallID: "t1", Content: []ToolContent{{Type: "terminal", Output: out, ExitCode: &code}}})
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) != 1 {
		t.Fatalf("rows = %d", len(evs))
	}
	if len(evs[0].Data) > 64<<10 {
		t.Fatalf("row is %d bytes", len(evs[0].Data))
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
		add(t, s, "s1", KindUser, UserData{Text: "hi"})
	}
	select {
	case <-flushed:
		t.Fatal("flushed before batch size")
	case <-time.After(50 * time.Millisecond):
	}
	add(t, s, "s1", KindUser, UserData{Text: "hi"})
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
	var delivered []Event
	s := newTestStore(t, lim, func(evs []Event) { delivered = append(delivered, evs...) })
	ctx := context.Background()
	createSession(t, s, "s1", "running")
	for i := range 8 {
		add(t, s, "s1", KindUser, UserData{Text: fmt.Sprint("old ", i)})
	}
	flush(t, s)
	stored := map[int64]string{}
	for _, ev := range events(t, s, "s1") {
		stored[ev.Seq] = string(ev.Data)
	}
	// A batch larger than the bound is kept whole; only older rows are pruned.
	for i := range 12 {
		add(t, s, "s1", KindUser, UserData{Text: fmt.Sprint("new ", i)})
	}
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) != 13 || evs[0].Seq != 9 {
		t.Fatalf("rows = %d, first seq %d", len(evs), evs[0].Seq)
	}
	last := evs[len(evs)-1]
	if last.Kind != KindDivider || last.Seq != 21 {
		t.Fatalf("newest = %d %s", last.Seq, last.Kind)
	}
	if d := decode[DividerData](t, last); d.Text != "Earlier history removed" || d.BeforeSeq != 9 {
		t.Fatalf("divider = %+v", d)
	}
	if got := delivered[len(delivered)-1]; got.Seq != 21 || got.Kind != KindDivider {
		t.Fatalf("divider not delivered: %+v", got)
	}
	for _, ev := range evs {
		stored[ev.Seq] = string(ev.Data)
	}
	// Bounded prune of older rows when the batch fits.
	for range 3 {
		add(t, s, "s1", KindUser, UserData{Text: "more"})
	}
	flush(t, s)
	evs = events(t, s, "s1")
	if len(evs) != 10 || evs[len(evs)-1].Kind != KindDivider || decode[DividerData](t, evs[len(evs)-1]).BeforeSeq != evs[0].Seq {
		t.Fatalf("after second prune: %d rows, last %s", len(evs), evs[len(evs)-1].Kind)
	}
	for i := 1; i < len(evs); i++ {
		if evs[i].Seq <= evs[i-1].Seq {
			t.Fatalf("seq %d after %d", evs[i].Seq, evs[i-1].Seq)
		}
	}
	for _, ev := range evs {
		if prev, ok := stored[ev.Seq]; ok && prev != string(ev.Data) {
			t.Fatalf("row %d changed", ev.Seq)
		}
	}
	r, err := s.Session(ctx, "s1")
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
	var delivered []Event
	s := newTestStore(t, lim, func(evs []Event) { delivered = append(delivered, evs...) })
	createSession(t, s, "old", "idle")
	createSession(t, s, "new", "idle")
	text := strings.Repeat("x", 900)
	add(t, s, "old", KindUser, UserData{Text: text})
	add(t, s, "old", KindUser, UserData{Text: text})
	flush(t, s)
	add(t, s, "new", KindUser, UserData{Text: text})
	flush(t, s)
	if len(events(t, s, "old")) != 2 {
		t.Fatal("pruned below the bound")
	}
	delivered = nil
	add(t, s, "new", KindUser, UserData{Text: text})
	flush(t, s)
	old := events(t, s, "old")
	if len(old) != 2 || old[0].Seq != 2 || old[1].Kind != KindDivider || decode[DividerData](t, old[1]).BeforeSeq != 2 {
		t.Fatalf("old = %+v", old)
	}
	newEvs := events(t, s, "new")
	if len(newEvs) != 2 {
		t.Fatalf("new rows = %d (touched session pruned)", len(newEvs))
	}
	exists := map[string]bool{}
	for _, ev := range append(old, newEvs...) {
		exists[fmt.Sprint(ev.Session, ev.Seq)] = true
	}
	if len(delivered) != 2 {
		t.Fatalf("delivered %d rows", len(delivered))
	}
	for _, ev := range delivered {
		if !exists[fmt.Sprint(ev.Session, ev.Seq)] {
			t.Fatalf("delivered missing row %s/%d", ev.Session, ev.Seq)
		}
	}
	// The seq counter survives pruning and reload.
	s2 := NewStore(s.db, s.now, lim, nil)
	if evs := add(t, s2, "old", KindUser, UserData{Text: "x"}); evs[0].Seq != 4 {
		t.Fatalf("next seq = %d", evs[0].Seq)
	}
}

func TestAppendSeqLoadFailureDoesNotPoison(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "running")
	for range 3 {
		add(t, s, "s1", KindUser, UserData{Text: "hi"})
	}
	flush(t, s)
	s2 := NewStore(s.db, s.now, DefaultLimits, nil)
	if _, err := s.db.Exec("ALTER TABLE agent_events RENAME TO agent_events_off"); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Append("s1", KindUser, UserData{Text: "lost"}); err == nil {
		t.Fatal("append succeeded without a seq")
	}
	if _, err := s.db.Exec("ALTER TABLE agent_events_off RENAME TO agent_events"); err != nil {
		t.Fatal(err)
	}
	if evs := add(t, s2, "s1", KindUser, UserData{Text: "kept"}); evs[0].Seq != 4 {
		t.Fatalf("seq = %d", evs[0].Seq)
	}
	flush(t, s2)
	evs := events(t, s2, "s1")
	if len(evs) != 4 || evs[3].Seq != 4 || decode[UserData](t, evs[3]).Text != "kept" {
		t.Fatalf("events = %+v", evs)
	}
}

func TestOversizedAgentChunkSplitsRows(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "running")
	in := strings.Repeat("ab\"c é ", 200<<10/10)
	add(t, s, "s1", KindAgent, AgentData{MessageID: "m1", Text: in})
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) < 3 {
		t.Fatalf("rows = %d", len(evs))
	}
	var out strings.Builder
	for _, ev := range evs {
		d := decode[AgentData](t, ev)
		if len(ev.Data) > 64<<10 || d.MessageID != "m1" {
			t.Fatalf("row %d: %d bytes, id %q", ev.Seq, len(ev.Data), d.MessageID)
		}
		out.WriteString(d.Text)
	}
	if out.String() != in {
		t.Fatal("concatenated text differs from input")
	}
}

func TestOversizedUserTextSplitsWithContinued(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "running")
	in := strings.Repeat("user text ", 200<<10/10)
	got := add(t, s, "s1", KindUser, UserData{Text: in, Attachments: []Attachment{{Type: "file", URI: "file:///a"}}})
	flush(t, s)
	evs := events(t, s, "s1")
	if len(evs) < 4 || len(got) != len(evs) {
		t.Fatalf("rows = %d, returned %d", len(evs), len(got))
	}
	var out strings.Builder
	for i, ev := range evs {
		d := decode[UserData](t, ev)
		if len(ev.Data) > 64<<10 || d.Continued != (i > 0) || (len(d.Attachments) == 1) != (i == 0) {
			t.Fatalf("row %d: %d bytes, continued %v, attachments %d", i, len(ev.Data), d.Continued, len(d.Attachments))
		}
		out.WriteString(d.Text)
	}
	if out.String() != in {
		t.Fatal("concatenated text differs from input")
	}
}

func TestOversizedPlanRejected(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "running")
	_, err := s.Append("s1", KindPlan, PlanData{Entries: []PlanEntry{{Content: strings.Repeat("x", 70<<10)}}})
	if err == nil || !strings.HasPrefix(err.Error(), "VALIDATION: event exceeds row bound") {
		t.Fatalf("err = %v", err)
	}
	flush(t, s)
	if n := len(events(t, s, "s1")); n != 0 {
		t.Fatalf("rows = %d", n)
	}
}

func TestFailingSessionDoesNotBlockOthers(t *testing.T) {
	lim := DefaultLimits
	lim.SessionEvents = 2 // "good" prunes on most flushes, so each Flush runs a divider round
	s := newTestStore(t, lim, nil)
	ctx := context.Background()
	createSession(t, s, "bad", "running")
	createSession(t, s, "good", "running")
	failing := func(on bool) {
		t.Helper()
		q := "DROP TRIGGER fail"
		if on {
			q = `CREATE TRIGGER fail BEFORE INSERT ON agent_events WHEN NEW.session='bad' BEGIN SELECT RAISE(ABORT,'boom'); END`
		}
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	failFlushes := func(n int) {
		t.Helper()
		for i := range n {
			want := add(t, s, "good", KindUser, UserData{Text: fmt.Sprint("y", i)})[0].Seq
			if err := s.Flush(ctx); err == nil {
				t.Fatalf("flush %d succeeded", i)
			}
			if evs, err := s.Events(ctx, "good", want-1, 1); err != nil || len(evs) != 1 || evs[0].Seq != want {
				t.Fatalf("flush %d: good row %d not written (%v)", i, want, err)
			}
		}
	}

	// Four failed Flush calls keep the batch.
	failing(true)
	add(t, s, "bad", KindUser, UserData{Text: "x"})
	failFlushes(4)
	failing(false)
	flush(t, s)
	if evs := events(t, s, "bad"); len(evs) != 1 || evs[0].Seq != 1 {
		t.Fatalf("batch dropped before the 5th flush: %+v", evs)
	}

	// The 5th failed Flush call drops it.
	failing(true)
	add(t, s, "bad", KindUser, UserData{Text: "z"})
	failFlushes(5)
	failing(false)
	flush(t, s)
	if n := len(events(t, s, "bad")); n != 1 {
		t.Fatalf("dropped batch was retried: %d rows", n)
	}
	add(t, s, "bad", KindUser, UserData{Text: "w"})
	flush(t, s)
	if evs := events(t, s, "bad"); len(evs) != 2 || evs[1].Seq != 3 {
		t.Fatalf("bad = %+v", evs)
	}
}

func TestTotalPruneDividerKeepsUpdatedAndOrder(t *testing.T) {
	lim := DefaultLimits
	lim.TotalBytes = 3000
	s := newTestStore(t, lim, nil)
	ctx := context.Background()
	for _, id := range []SessionID{"a", "b", "c"} {
		createSession(t, s, id, "idle")
	}
	text := strings.Repeat("x", 900)
	add(t, s, "a", KindUser, UserData{Text: text})
	add(t, s, "a", KindUser, UserData{Text: text})
	flush(t, s)
	add(t, s, "b", KindUser, UserData{Text: "b"})
	flush(t, s)
	add(t, s, "c", KindUser, UserData{Text: "c"})
	flush(t, s)
	order := func() string {
		page, _, err := s.ListSessions(ctx, "", 10, "")
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, r := range page {
			ids = append(ids, string(r.ID))
		}
		return strings.Join(ids, ",")
	}
	before, err := s.Session(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if got := order(); got != "c,b,a" {
		t.Fatalf("order before = %s", got)
	}
	add(t, s, "c", KindUser, UserData{Text: text})
	add(t, s, "c", KindUser, UserData{Text: text})
	flush(t, s)
	evs := events(t, s, "a")
	if len(evs) != 2 || evs[1].Kind != KindDivider {
		t.Fatalf("a was not pruned: %+v", evs)
	}
	after, err := s.Session(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !after.Updated.Equal(before.Updated) {
		t.Fatalf("updated moved from %v to %v", before.Updated, after.Updated)
	}
	if got := order(); got != "c,b,a" {
		t.Fatalf("order after = %s", got)
	}
}

func TestDeleteRemovesEvents(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	ctx := context.Background()
	createSession(t, s, "s1", "idle")
	add(t, s, "s1", KindUser, UserData{Text: "hi"})
	flush(t, s)
	add(t, s, "s1", KindUser, UserData{Text: "pending"})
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
	ids, err := s.MarkRunningInterrupted(ctx)
	slices.Sort(ids)
	if err != nil || !slices.Equal(ids, []SessionID{"a", "b"}) {
		t.Fatalf("ids = %v, err = %v", ids, err)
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

func TestEventsPageStopsAtByteCap(t *testing.T) {
	s := newTestStore(t, DefaultLimits, nil)
	createSession(t, s, "s1", "idle")
	big := strings.Repeat("x", 60000)
	for i := range 200 {
		add(t, s, "s1", KindTool, ToolData{ToolCallID: fmt.Sprint("t", i), Content: []ToolContent{{Type: "text", Text: big}}})
	}
	flush(t, s)
	var after int64
	rows := 0
	for pages := 0; ; pages++ {
		evs, err := s.Events(context.Background(), "s1", after, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(evs) == 0 {
			if pages < 2 {
				t.Fatalf("one page held all rows")
			}
			break
		}
		n := 0
		for _, ev := range evs {
			n += len(ev.Data)
		}
		if n > maxEventsPageBytes+64<<10 {
			t.Fatalf("page of %d bytes", n)
		}
		rows += len(evs)
		after = evs[len(evs)-1].Seq
	}
	if rows != 200 {
		t.Fatalf("rows = %d", rows)
	}
}
