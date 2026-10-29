package agents

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type SessionRecord struct {
	ID             SessionID      `json:"id"`
	Adapter        string         `json:"adapter"`
	AgentSessionID AgentSessionID `json:"agentSessionId"`
	Project        string         `json:"project"`
	Cwd            string         `json:"cwd"`
	Title          string         `json:"title"`
	Model          string         `json:"model"`
	Mode           string         `json:"mode"`
	Status         string         `json:"status"`
	Bytes          int64          `json:"bytes"`
	Created        time.Time      `json:"created"`
	Updated        time.Time      `json:"updated"`
}

type StoreLimits struct {
	SessionEvents            int
	SessionBytes, TotalBytes int64
	RowBytes                 int
	FlushEvery               time.Duration
	FlushBatch               int
}

var DefaultLimits = StoreLimits{20000, 32 << 20, 512 << 20, 64 << 10, 250 * time.Millisecond, 64}

const prunedText = "Earlier history removed"

// timeFormat is RFC3339Nano with a fixed-width fraction so stored strings sort chronologically.
const timeFormat = "2006-01-02T15:04:05.000000000Z07:00"

// Store batches agent events in memory and writes them to SQLite in bounded transactions.
type Store struct {
	db      *sql.DB
	now     func() time.Time
	lim     StoreLimits
	onFlush func([]Event)
	kick    chan struct{}
	flushMu sync.Mutex // serializes Flush

	mu      sync.Mutex // guards pending, seqs and fails; never held during SQL
	pending []Event
	seqs    map[SessionID]int64
	fails   map[SessionID]int // consecutive failed flushes
}

// NewStore returns a store over a migrated database. onFlush receives committed rows in seq order per
// session; it runs while Flush is serialized, so it must not call Flush (Append is fine).
func NewStore(db *sql.DB, now func() time.Time, lim StoreLimits, onFlush func([]Event)) *Store {
	return &Store{db: db, now: now, lim: lim, onFlush: onFlush, kick: make(chan struct{}, 1), seqs: map[SessionID]int64{}, fails: map[SessionID]int{}}
}

func ts(t time.Time) string { return t.UTC().Format(timeFormat) }

func parseTS(s string) time.Time { t, _ := time.Parse(time.RFC3339Nano, s); return t }

const sessionCols = "id,adapter,COALESCE(agent_session_id,''),COALESCE(project,''),cwd,title,model,mode,status,bytes,created,updated"

func scanSession(row interface{ Scan(...any) error }) (SessionRecord, error) {
	var r SessionRecord
	var created, updated string
	err := row.Scan(&r.ID, &r.Adapter, &r.AgentSessionID, &r.Project, &r.Cwd, &r.Title, &r.Model, &r.Mode, &r.Status, &r.Bytes, &created, &updated)
	r.Created, r.Updated = parseTS(created), parseTS(updated)
	return r, err
}

func (s *Store) CreateSession(ctx context.Context, r SessionRecord) error {
	if r.Created.IsZero() {
		r.Created = s.now()
	}
	if r.Updated.IsZero() {
		r.Updated = r.Created
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO agent_sessions(id,adapter,agent_session_id,project,cwd,title,model,mode,status,bytes,created,updated) VALUES(?,?,?,?,?,?,?,?,?,0,?,?)",
		r.ID, r.Adapter, r.AgentSessionID, r.Project, r.Cwd, r.Title, r.Model, r.Mode, r.Status, ts(r.Created), ts(r.Updated))
	return err
}

// UpdateSession applies f to the stored record and saves it; ID, Bytes and Created are not writable.
// f runs inside a transaction on the single database connection, so it must not call other Store methods.
func (s *Store) UpdateSession(ctx context.Context, id SessionID, f func(*SessionRecord)) (SessionRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionRecord{}, err
	}
	defer tx.Rollback()
	r, err := scanSession(tx.QueryRowContext(ctx, "SELECT "+sessionCols+" FROM agent_sessions WHERE id=?", id))
	if err != nil {
		return SessionRecord{}, fmt.Errorf("session %s: %w", id, err)
	}
	f(&r)
	r.ID, r.Updated = id, s.now()
	if _, err = tx.ExecContext(ctx, "UPDATE agent_sessions SET adapter=?,agent_session_id=?,project=?,cwd=?,title=?,model=?,mode=?,status=?,updated=? WHERE id=?",
		r.Adapter, r.AgentSessionID, r.Project, r.Cwd, r.Title, r.Model, r.Mode, r.Status, ts(r.Updated), id); err != nil {
		return SessionRecord{}, err
	}
	return r, tx.Commit()
}

func (s *Store) Session(ctx context.Context, id SessionID) (SessionRecord, error) {
	r, err := scanSession(s.db.QueryRowContext(ctx, "SELECT "+sessionCols+" FROM agent_sessions WHERE id=?", id))
	if err != nil {
		return SessionRecord{}, fmt.Errorf("session %s: %w", id, err)
	}
	return r, nil
}

// ListSessions pages sessions by most recent update; an empty project lists all projects.
func (s *Store) ListSessions(ctx context.Context, project string, limit int, cursor string) ([]SessionRecord, string, error) {
	if limit <= 0 {
		limit = 100
	}
	var after, afterID string
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return nil, "", fmt.Errorf("bad cursor: %w", err)
		}
		var ok bool
		if after, afterID, ok = strings.Cut(string(raw), "|"); !ok {
			return nil, "", errors.New("bad cursor")
		}
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+sessionCols+" FROM agent_sessions WHERE (?='' OR project=?) AND (?='' OR updated<? OR (updated=? AND id<?)) ORDER BY updated DESC,id DESC LIMIT ?",
		project, project, cursor, after, after, afterID, limit+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []SessionRecord
	for rows.Next() {
		r, err := scanSession(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, r)
	}
	if err = rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		last := out[limit-1]
		next = base64.RawURLEncoding.EncodeToString([]byte(ts(last.Updated) + "|" + string(last.ID)))
	}
	return out, next, nil
}

// Append queues an event and returns the rows it created or extended. Agent/thought chunks of the same
// message merge into the session's last unflushed row; user, agent and thought text longer than RowBytes
// spans consecutive rows; tool output is truncated; any other oversized event is rejected.
func (s *Store) Append(session SessionID, kind Kind, data any) ([]Event, error) {
	if err := s.loadSeq(session); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	switch kind {
	case KindUser, KindAgent, KindThought:
		return s.appendText(session, kind, raw, now)
	case KindTool, KindToolUpdate:
		raw = s.truncateTool(raw)
	}
	if len(raw) > s.lim.RowBytes {
		return nil, fmt.Errorf("VALIDATION: event exceeds row bound (%s, %d bytes)", kind, len(raw))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return []Event{s.enqueue(Event{Session: session, Kind: kind, Time: now, Data: raw})}, nil
}

// loadSeq loads the session's seq counter from MAX(seq) once; a failure caches nothing.
func (s *Store) loadSeq(session SessionID) error {
	s.mu.Lock()
	_, known := s.seqs[session]
	s.mu.Unlock()
	if known {
		return nil
	}
	var max int64
	if err := s.db.QueryRow("SELECT COALESCE(MAX(seq),0) FROM agent_events WHERE session=?", session).Scan(&max); err != nil {
		return fmt.Errorf("load seq for %s: %w", session, err)
	}
	s.mu.Lock()
	if _, ok := s.seqs[session]; !ok {
		s.seqs[session] = max
	}
	s.mu.Unlock()
	return nil
}

// enqueue assigns the next seq and queues ev. Caller holds mu.
func (s *Store) enqueue(ev Event) Event {
	s.seqs[ev.Session]++
	ev.Seq = s.seqs[ev.Session]
	s.pending = append(s.pending, ev)
	if s.lim.FlushBatch > 0 && len(s.pending) >= s.lim.FlushBatch {
		select {
		case s.kick <- struct{}{}:
		default:
		}
	}
	return ev
}

// textRow is the union of the user, agent and thought payloads.
type textRow struct {
	MessageID   string       `json:"messageId"`
	Text        string       `json:"text"`
	Attachments []Attachment `json:"attachments"`
	Continued   bool         `json:"continued"`
}

func encodeText(kind Kind, r textRow) []byte {
	var v any
	switch kind {
	case KindAgent:
		v = AgentData{MessageID: r.MessageID, Text: r.Text}
	case KindThought:
		v = ThoughtData{Text: r.Text, Continued: r.Continued}
	default:
		v = UserData{Text: r.Text, Attachments: r.Attachments, Continued: r.Continued}
	}
	raw, _ := json.Marshal(v)
	return raw
}

func (s *Store) appendText(session SessionID, kind Kind, raw []byte, now time.Time) ([]Event, error) {
	var in textRow
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	last := -1
	if kind != KindUser {
		i := len(s.pending) - 1
		for i >= 0 && s.pending[i].Session != session {
			i--
		}
		var prev textRow
		if i >= 0 && s.pending[i].Kind == kind && json.Unmarshal(s.pending[i].Data, &prev) == nil && prev.MessageID == in.MessageID {
			last, in.Text, in.Continued = i, prev.Text+in.Text, prev.Continued
		}
	}
	rows, err := s.splitText(kind, in)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for j, data := range rows {
		if j == 0 && last >= 0 {
			s.pending[last].Data = data
			out = append(out, s.pending[last])
			continue
		}
		out = append(out, s.enqueue(Event{Session: session, Kind: kind, Time: now, Data: data}))
	}
	return out, nil
}

// splitText cuts r.Text on rune boundaries into payloads of at most RowBytes; rows after the first
// carry no attachments and are marked continued.
func (s *Store) splitText(kind Kind, r textRow) ([][]byte, error) {
	var rows [][]byte
	text := r.Text
	for first := true; first || text != ""; first = false {
		row := r
		if !first {
			row.Attachments, row.Continued = nil, true
		}
		fits := func(n int) bool { row.Text = text[:n]; return len(encodeText(kind, row)) <= s.lim.RowBytes }
		n := len(text)
		if !fits(n) {
			lo, hi := 0, n
			for hi-lo > 1 {
				if mid := (lo + hi) / 2; fits(mid) {
					lo = mid
				} else {
					hi = mid
				}
			}
			for n = lo; n > 0 && !utf8.RuneStart(text[n]); n-- {
			}
			if n == 0 || !fits(n) {
				return nil, fmt.Errorf("VALIDATION: event exceeds row bound (%s)", kind)
			}
		}
		row.Text = text[:n]
		rows = append(rows, encodeText(kind, row))
		text = text[n:]
	}
	return rows, nil
}

// truncateTool shortens the longest content strings, keeping their beginnings, until the payload fits RowBytes.
func (s *Store) truncateTool(raw []byte) []byte {
	var d ToolData
	if len(raw) <= s.lim.RowBytes || json.Unmarshal(raw, &d) != nil {
		return raw
	}
	for over := len(raw) - s.lim.RowBytes; over > 0; over = len(raw) - s.lim.RowBytes {
		var longest *string
		for i := range d.Content {
			c := &d.Content[i]
			for _, f := range []*string{&c.Output, &c.Text, &c.OldText, &c.NewText} {
				if longest == nil || len(*f) > len(*longest) {
					longest = f
				}
			}
		}
		if longest == nil || *longest == "" {
			break
		}
		n := max(len(*longest)-over, 0)
		for n > 0 && !utf8.RuneStart((*longest)[n]) {
			n--
		}
		*longest = (*longest)[:n]
		d.Truncated = true
		raw, _ = json.Marshal(d)
	}
	return raw
}

const maxFlushFailures = 5

// prune marks a session whose rows before seq were removed; a divider is queued for it.
type prune struct {
	id     SessionID
	before int64
}

// Flush writes each session's pending events in its own transaction, enforces the bounds, and passes the
// written rows (and any dividers) to onFlush. A session batch that fails maxFlushFailures times is dropped.
// Sessions written by this Flush are never pruned by the total bound, and per-session pruning never removes
// rows written by this Flush, so every delivered row exists when onFlush runs.
func (s *Store) Flush(ctx context.Context) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	touched, failed := map[SessionID]bool{}, map[SessionID]bool{}
	var errs []error
	// Dividers queued by one round are written by the next; dividers alone never prune.
	for range 3 {
		more, err := s.flushRound(ctx, touched, failed)
		errs = append(errs, err)
		if !more {
			break
		}
	}
	return errors.Join(errs...)
}

// flushRound writes the pending batch. A session that failed earlier in this Flush is not retried, so
// failures count once per Flush call.
func (s *Store) flushRound(ctx context.Context, touched, failedIDs map[SessionID]bool) (bool, error) {
	s.mu.Lock()
	batch := s.pending
	s.pending = nil
	s.mu.Unlock()
	if len(batch) == 0 {
		return false, nil
	}
	var order []SessionID
	groups := map[SessionID][]Event{}
	for _, ev := range batch {
		if groups[ev.Session] == nil {
			order = append(order, ev.Session)
		}
		groups[ev.Session] = append(groups[ev.Session], ev)
	}
	var delivered, failed []Event
	var prunes []prune
	var errs []error
	for _, id := range order {
		evs := groups[id]
		if failedIDs[id] {
			failed = append(failed, evs...)
			continue
		}
		written, before, err := s.writeSession(ctx, id, evs)
		s.mu.Lock()
		if err == nil {
			delete(s.fails, id)
		} else if s.fails[id]++; s.fails[id] >= maxFlushFailures {
			delete(s.fails, id)
			log.Printf("agents: dropped %d events of session %s after %d failed flushes", len(evs), id, maxFlushFailures)
		} else {
			failed = append(failed, evs...)
		}
		s.mu.Unlock()
		if err != nil {
			failedIDs[id] = true
			errs = append(errs, fmt.Errorf("session %s: %w", id, err))
			continue
		}
		touched[id] = true
		delivered = append(delivered, written...)
		if before > 0 {
			prunes = append(prunes, prune{id, before})
		}
	}
	total, err := s.pruneTotal(ctx, touched)
	if err != nil {
		errs = append(errs, err)
	}
	prunes = append(prunes, total...)
	s.mu.Lock()
	s.pending = append(failed, s.pending...)
	for _, p := range prunes {
		raw, _ := json.Marshal(DividerData{Text: prunedText, BeforeSeq: p.before})
		s.enqueue(Event{Session: p.id, Kind: KindDivider, Time: s.now().UTC(), Data: raw})
	}
	s.mu.Unlock()
	if s.onFlush != nil && len(delivered) > 0 {
		s.onFlush(delivered)
	}
	return len(prunes) > 0, errors.Join(errs...)
}

// writeSession inserts one session's events and enforces its bounds; before > 0 means rows below it were pruned.
func (s *Store) writeSession(ctx context.Context, id SessionID, evs []Event) (written []Event, before int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	dividers := true
	for _, ev := range evs {
		// Events of a deleted session are dropped.
		res, err := tx.ExecContext(ctx, "INSERT INTO agent_events(session,seq,kind,data,time) SELECT ?,?,?,?,? WHERE EXISTS(SELECT 1 FROM agent_sessions WHERE id=?)",
			ev.Session, ev.Seq, ev.Kind, []byte(ev.Data), ts(ev.Time), ev.Session)
		if err != nil {
			return nil, 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			written = append(written, ev)
			dividers = dividers && ev.Kind == KindDivider
		}
	}
	if len(written) == 0 {
		return nil, 0, tx.Commit()
	}
	if !dividers {
		if before, err = s.pruneSession(ctx, tx, id, written[0].Seq); err != nil {
			return nil, 0, err
		}
	}
	if err = s.setBytes(ctx, tx, id); err != nil {
		return nil, 0, err
	}
	// Dividers alone are bookkeeping and keep the session's recency.
	if !dividers {
		if _, err = tx.ExecContext(ctx, "UPDATE agent_sessions SET updated=? WHERE id=?", ts(s.now()), id); err != nil {
			return nil, 0, err
		}
	}
	return written, before, tx.Commit()
}

func (s *Store) setBytes(ctx context.Context, tx *sql.Tx, id SessionID) error {
	_, err := tx.ExecContext(ctx, "UPDATE agent_sessions SET bytes=(SELECT COALESCE(SUM(length(data)),0) FROM agent_events WHERE session=?) WHERE id=?", id, id)
	return err
}

// pruneSession deletes the oldest rows below firstNew so the session, plus the divider to come, fits its
// bounds. It returns the lowest surviving seq, or 0 when nothing was pruned.
func (s *Store) pruneSession(ctx context.Context, tx *sql.Tx, id SessionID, firstNew int64) (int64, error) {
	var count int
	var size int64
	if err := tx.QueryRowContext(ctx, "SELECT count(*),COALESCE(SUM(length(data)),0) FROM agent_events WHERE session=?", id).Scan(&count, &size); err != nil {
		return 0, err
	}
	if count <= s.lim.SessionEvents && size <= s.lim.SessionBytes {
		return 0, nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT seq,length(data) FROM agent_events WHERE session=? ORDER BY seq DESC", id)
	if err != nil {
		return 0, err
	}
	var seqs, sizes []int64
	for rows.Next() {
		var seq, n int64
		if err = rows.Scan(&seq, &n); err != nil {
			rows.Close()
			return 0, err
		}
		seqs, sizes = append(seqs, seq), append(sizes, n)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}
	div, _ := json.Marshal(DividerData{Text: prunedText, BeforeSeq: math.MaxInt64})
	kept, keptBytes := 0, int64(len(div))
	for kept < len(seqs) && (seqs[kept] >= firstNew || kept < s.lim.SessionEvents-1 && keptBytes+sizes[kept] <= s.lim.SessionBytes) {
		keptBytes += sizes[kept]
		kept++
	}
	if kept == len(seqs) {
		return 0, nil
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM agent_events WHERE session=? AND seq<=?", id, seqs[kept]); err != nil {
		return 0, err
	}
	return seqs[kept-1], nil
}

// pruneTotal reduces the least recently updated sessions not written by this Flush to their newest row
// until total history fits.
func (s *Store) pruneTotal(ctx context.Context, touched map[SessionID]bool) ([]prune, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	skip, args := "", []any{}
	for id := range touched {
		skip += ",?"
		args = append(args, id)
	}
	q := "SELECT id,(SELECT MAX(seq) FROM agent_events WHERE session=id) FROM agent_sessions WHERE (SELECT count(*) FROM agent_events WHERE session=id)>1"
	if skip != "" {
		q += " AND id NOT IN(" + skip[1:] + ")"
	}
	q += " ORDER BY updated,id LIMIT 1"
	var out []prune
	for {
		var total int64
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(bytes),0) FROM agent_sessions").Scan(&total); err != nil {
			return nil, err
		}
		if total <= s.lim.TotalBytes {
			break
		}
		var p prune
		err := tx.QueryRowContext(ctx, q, args...).Scan(&p.id, &p.before)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM agent_events WHERE session=? AND seq<?", p.id, p.before); err != nil {
			return nil, err
		}
		if err = s.setBytes(ctx, tx, p.id); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, tx.Commit()
}

// Run flushes every FlushEvery, when Append fills a batch, and once more when ctx ends.
func (s *Store) Run(ctx context.Context) {
	t := time.NewTicker(s.lim.FlushEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			if err := s.Flush(context.WithoutCancel(ctx)); err != nil {
				log.Printf("agents: final flush: %v", err)
			}
			return
		case <-t.C:
		case <-s.kick:
		}
		if err := s.Flush(ctx); err != nil {
			log.Printf("agents: flush: %v", err)
		}
	}
}

// maxEventsPageBytes bounds one Events page's data so a response stays well
// under the client's 16 MiB cap; callers continue from the last seq.
const maxEventsPageBytes = 8 << 20

// Events returns committed rows after seq; limit <= 0 means no row limit. A
// page ends once its data reaches maxEventsPageBytes (always at least one row).
func (s *Store) Events(ctx context.Context, id SessionID, after int64, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = -1
	}
	rows, err := s.db.QueryContext(ctx, "SELECT seq,kind,data,time FROM agent_events WHERE session=? AND seq>? ORDER BY seq LIMIT ?", id, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	size := 0
	for size < maxEventsPageBytes && rows.Next() {
		ev := Event{Session: id}
		var data []byte
		var t string
		if err = rows.Scan(&ev.Seq, &ev.Kind, &data, &t); err != nil {
			return nil, err
		}
		ev.Data, ev.Time = data, parseTS(t)
		out = append(out, ev)
		size += len(data)
	}
	return out, rows.Err()
}

// Delete removes the session, its rows and its unflushed events.
func (s *Store) Delete(ctx context.Context, id SessionID) error {
	s.mu.Lock()
	kept := s.pending[:0:0]
	for _, ev := range s.pending {
		if ev.Session != id {
			kept = append(kept, ev)
		}
	}
	s.pending = kept
	delete(s.seqs, id)
	delete(s.fails, id)
	s.mu.Unlock()
	if _, err := s.db.ExecContext(ctx, "DELETE FROM agent_sessions WHERE id=?", id); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)") // best effort: the delete already committed
	return nil
}

// MarkRunningInterrupted marks sessions left running or waiting by a previous
// daemon as interrupted and returns their ids.
func (s *Store) MarkRunningInterrupted(ctx context.Context) ([]SessionID, error) {
	rows, err := s.db.QueryContext(ctx, "UPDATE agent_sessions SET status='interrupted' WHERE status IN('running','waiting') RETURNING id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []SessionID
	for rows.Next() {
		var id SessionID
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// OpenTools returns the tool calls of the session's last turn whose latest
// status is pending or in_progress (a tool without a status is pending).
func (s *Store) OpenTools(ctx context.Context, id SessionID) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind,data FROM agent_events WHERE session=? AND kind IN('tool','tool_update')
		AND seq>(SELECT COALESCE(MAX(seq),0) FROM agent_events WHERE session=? AND kind='turn_end') ORDER BY seq`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var order []string
	status := map[string]string{}
	for rows.Next() {
		var kind Kind
		var data []byte
		if err = rows.Scan(&kind, &data); err != nil {
			return nil, err
		}
		var d ToolData
		if json.Unmarshal(data, &d) != nil || d.ToolCallID == "" {
			continue
		}
		if _, seen := status[d.ToolCallID]; !seen {
			order = append(order, d.ToolCallID)
			status[d.ToolCallID] = "pending"
		}
		if d.Status != "" {
			status[d.ToolCallID] = d.Status
		} else if kind == KindTool {
			status[d.ToolCallID] = "pending"
		}
	}
	var open []string
	for _, t := range order {
		if st := status[t]; st == "pending" || st == "in_progress" {
			open = append(open, t)
		}
	}
	return open, rows.Err()
}
