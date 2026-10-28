package agents

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type SessionRecord struct {
	ID                                       SessionID
	Adapter                                  string
	AgentSessionID                           AgentSessionID
	Project, Cwd, Title, Model, Mode, Status string
	Bytes                                    int64
	Created, Updated                         time.Time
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

	mu      sync.Mutex // guards pending and seqs; never held during SQL
	pending []Event
	seqs    map[SessionID]int64
}

func NewStore(db *sql.DB, now func() time.Time, lim StoreLimits, onFlush func([]Event)) *Store {
	return &Store{db: db, now: now, lim: lim, onFlush: onFlush, kick: make(chan struct{}, 1), seqs: map[SessionID]int64{}}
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

// Append queues an event, merging agent/thought chunks of the same message into the last unflushed event.
func (s *Store) Append(session SessionID, kind Kind, data any) Event {
	raw, err := json.Marshal(data)
	if err != nil {
		raw, _ = json.Marshal(UnknownData{Type: err.Error()})
		kind = KindUnknown
	}
	ev := Event{Session: session, Kind: kind, Time: s.now().UTC(), Data: raw}
	if kind == KindTool || kind == KindToolUpdate {
		ev.Data = s.truncateTool(ev)
	}
	s.mu.Lock()
	_, known := s.seqs[session]
	s.mu.Unlock()
	if !known {
		var max int64
		if err := s.db.QueryRow("SELECT COALESCE(MAX(seq),0) FROM agent_events WHERE session=?", session).Scan(&max); err != nil {
			log.Printf("agents: load seq for %s: %v", session, err)
		}
		s.mu.Lock()
		if _, ok := s.seqs[session]; !ok {
			s.seqs[session] = max
		}
		s.mu.Unlock()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if merged, ok := s.merge(ev); ok {
		return merged
	}
	s.seqs[session]++
	ev.Seq = s.seqs[session]
	s.pending = append(s.pending, ev)
	if s.lim.FlushBatch > 0 && len(s.pending) >= s.lim.FlushBatch {
		select {
		case s.kick <- struct{}{}:
		default:
		}
	}
	return ev
}

// merge concatenates ev into the session's last pending event when it continues the same message. Caller holds mu.
func (s *Store) merge(ev Event) (Event, bool) {
	if ev.Kind != KindAgent && ev.Kind != KindThought {
		return Event{}, false
	}
	i := len(s.pending) - 1
	for i >= 0 && s.pending[i].Session != ev.Session {
		i--
	}
	if i < 0 || s.pending[i].Kind != ev.Kind {
		return Event{}, false
	}
	var prev, next AgentData
	if json.Unmarshal(s.pending[i].Data, &prev) != nil || json.Unmarshal(ev.Data, &next) != nil || prev.MessageID != next.MessageID {
		return Event{}, false
	}
	var data any = AgentData{MessageID: prev.MessageID, Text: prev.Text + next.Text}
	if ev.Kind == KindThought {
		data = ThoughtData{Text: prev.Text + next.Text}
	}
	cand := s.pending[i]
	cand.Data, _ = json.Marshal(data)
	if raw, _ := json.Marshal(cand); len(raw) > s.lim.RowBytes {
		return Event{}, false
	}
	s.pending[i] = cand
	return cand, true
}

// truncateTool shortens the longest content strings, keeping their beginnings, until the event fits RowBytes.
func (s *Store) truncateTool(ev Event) json.RawMessage {
	size := func() int { raw, _ := json.Marshal(ev); return len(raw) }
	over := size() - s.lim.RowBytes
	if over <= 0 {
		return ev.Data
	}
	var d ToolData
	if json.Unmarshal(ev.Data, &d) != nil {
		return ev.Data
	}
	for over > 0 {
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
		ev.Data, _ = json.Marshal(d)
		over = size() - s.lim.RowBytes
	}
	return ev.Data
}

// Flush writes pending events in one transaction, enforces the bounds, then reports the written rows.
func (s *Store) Flush(ctx context.Context) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	s.mu.Lock()
	batch := s.pending
	s.pending = nil
	s.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	written, err := s.write(ctx, batch)
	if err != nil {
		s.mu.Lock()
		s.pending = append(batch, s.pending...)
		s.mu.Unlock()
		return err
	}
	if s.onFlush != nil && len(written) > 0 {
		s.onFlush(written)
	}
	return nil
}

func (s *Store) write(ctx context.Context, batch []Event) ([]Event, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var written []Event
	var touched []SessionID
	seen := map[SessionID]bool{}
	for _, ev := range batch {
		// Events of a deleted session are dropped.
		res, err := tx.ExecContext(ctx, "INSERT INTO agent_events(session,seq,kind,data,time) SELECT ?,?,?,?,? WHERE EXISTS(SELECT 1 FROM agent_sessions WHERE id=?)",
			ev.Session, ev.Seq, ev.Kind, []byte(ev.Data), ts(ev.Time), ev.Session)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		written = append(written, ev)
		if !seen[ev.Session] {
			seen[ev.Session] = true
			touched = append(touched, ev.Session)
		}
	}
	now := ts(s.now())
	for _, id := range touched {
		if err = s.pruneSession(ctx, tx, id); err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE agent_sessions SET updated=? WHERE id=?", now, id); err != nil {
			return nil, err
		}
	}
	if err = s.pruneTotal(ctx, tx); err != nil {
		return nil, err
	}
	return written, tx.Commit()
}

func divider() []byte { raw, _ := json.Marshal(DividerData{Text: prunedText}); return raw }

func (s *Store) setBytes(ctx context.Context, tx *sql.Tx, id SessionID) error {
	_, err := tx.ExecContext(ctx, "UPDATE agent_sessions SET bytes=(SELECT COALESCE(SUM(length(data)),0) FROM agent_events WHERE session=?) WHERE id=?", id, id)
	return err
}

// pruneSession replaces the oldest rows with one divider when the session exceeds its event or byte bound.
func (s *Store) pruneSession(ctx context.Context, tx *sql.Tx, id SessionID) error {
	var count int
	var size int64
	if err := tx.QueryRowContext(ctx, "SELECT count(*),COALESCE(SUM(length(data)),0) FROM agent_events WHERE session=?", id).Scan(&count, &size); err != nil {
		return err
	}
	if count <= s.lim.SessionEvents && size <= s.lim.SessionBytes {
		return s.setBytes(ctx, tx, id)
	}
	type row struct {
		seq  int64
		size int64
	}
	rows, err := tx.QueryContext(ctx, "SELECT seq,length(data) FROM agent_events WHERE session=? ORDER BY seq DESC", id)
	if err != nil {
		return err
	}
	var all []row
	for rows.Next() {
		var r row
		if err = rows.Scan(&r.seq, &r.size); err != nil {
			rows.Close()
			return err
		}
		all = append(all, r)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	div := divider()
	kept, keptBytes := 0, int64(len(div))
	for kept < len(all)-1 && kept < s.lim.SessionEvents-1 && keptBytes+all[kept].size <= s.lim.SessionBytes {
		keptBytes += all[kept].size
		kept++
	}
	// The divider reuses the oldest pruned seq, which is below every kept row; with nothing kept it takes
	// the newest so the counter resumes after a restart.
	cutoff, seq := all[kept].seq, all[len(all)-1].seq
	if kept == 0 {
		seq = cutoff
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM agent_events WHERE session=? AND seq<=?", id, cutoff); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO agent_events(session,seq,kind,data,time) VALUES(?,?,?,?,?)", id, seq, KindDivider, div, ts(s.now())); err != nil {
		return err
	}
	return s.setBytes(ctx, tx, id)
}

// pruneTotal clears the least recently updated sessions down to a divider until total history fits.
func (s *Store) pruneTotal(ctx context.Context, tx *sql.Tx) error {
	div := divider()
	for {
		var total int64
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(bytes),0) FROM agent_sessions").Scan(&total); err != nil {
			return err
		}
		if total <= s.lim.TotalBytes {
			return nil
		}
		var id SessionID
		var last int64
		err := tx.QueryRowContext(ctx, "SELECT id,(SELECT MAX(seq) FROM agent_events WHERE session=id) FROM agent_sessions WHERE bytes>? ORDER BY updated,id LIMIT 1", len(div)).Scan(&id, &last)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// The divider keeps the newest seq so the counter resumes after a restart.
		if _, err = tx.ExecContext(ctx, "DELETE FROM agent_events WHERE session=?", id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO agent_events(session,seq,kind,data,time) VALUES(?,?,?,?,?)", id, last, KindDivider, div, ts(s.now())); err != nil {
			return err
		}
		if err = s.setBytes(ctx, tx, id); err != nil {
			return err
		}
	}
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

// Events returns committed rows after seq; limit <= 0 means no limit.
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
	for rows.Next() {
		ev := Event{Session: id}
		var data []byte
		var t string
		if err = rows.Scan(&ev.Seq, &ev.Kind, &data, &t); err != nil {
			return nil, err
		}
		ev.Data, ev.Time = data, parseTS(t)
		out = append(out, ev)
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
	s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "DELETE FROM agent_sessions WHERE id=?", id)
	return err
}

// MarkRunningInterrupted marks sessions left running or waiting by a previous daemon as interrupted.
func (s *Store) MarkRunningInterrupted(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE agent_sessions SET status='interrupted' WHERE status IN('running','waiting')")
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
