package runtime

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"projectzero.local/zero/core/protocol"
)

// Hooks for the agent layer. The agents package imports runtime, never the reverse.

// Grant is an owner grant row as seen by the agent policy.
type Grant struct{ Capability, Target, State, Expires string }

// DB exposes the database handle to the agent store.
func (r *Runtime) DB() *sql.DB { return r.db }

// RecordAudit appends one hash-chained audit entry in its own transaction.
func (r *Runtime) RecordAudit(ctx context.Context, principal, action, target, decision, correlation string) error {
	r.mu.Lock()
	committed := false
	defer r.unlockAndPublish(&committed, "audit")
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = r.audit(ctx, tx, principal, action, target, decision, correlation); e != nil {
		return e
	}
	e = tx.Commit()
	committed = e == nil
	return e
}

// OwnerGrants lists the owner's grants for a capability whose target starts with
// targetPrefix. Expired SESSION_ALLOWED grants are omitted.
func (r *Runtime) OwnerGrants(ctx context.Context, capability, targetPrefix string) ([]Grant, error) {
	rows, e := r.db.QueryContext(ctx, "SELECT capability,target,state,expires FROM grants WHERE principal='owner' AND capability=?", capability)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		var g Grant
		if e = rows.Scan(&g.Capability, &g.Target, &g.State, &g.Expires); e != nil {
			return nil, e
		}
		if !strings.HasPrefix(g.Target, targetPrefix) {
			continue
		}
		if g.State == "SESSION_ALLOWED" {
			t, err := time.Parse(time.RFC3339Nano, g.Expires)
			if err != nil || !r.Now().Before(t) {
				continue
			}
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// PutOwnerGrant sets an ALWAYS_ALLOWED or DENIED owner grant through the same
// validated, audited grants.set operation. The command id is a fixed-length digest of
// correlation, capability, target and state, so repeats are idempotent and
// distinct changes never collide.
func (r *Runtime) PutOwnerGrant(ctx context.Context, capability, target, state, correlation string) error {
	if state != "ALWAYS_ALLOWED" && state != "DENIED" {
		return fmt.Errorf("VALIDATION: unsupported agent grant state")
	}
	b, _ := json.Marshal(grant{Principal: "owner", Capability: capability, Target: target, State: state})
	sum := sha256.Sum256([]byte(strings.Join([]string{correlation, capability, target, state}, "\x00")))
	id := "agent-grant:" + hex.EncodeToString(sum[:])
	_, e := r.Execute(ctx, "owner", Request{ID: id, Op: "grants.set", Body: b})
	return e
}

// Idempotent runs run at most once per command id, outside r.mu. The signature
// matches Execute's. Only successful runs are recorded, in a short transaction
// after run returns. Two concurrent callers with the same id that both start
// before the first records may both run; the later record is ignored. The body
// is not size-capped here: the caller's transport bounds it (agent prompts
// exceed Execute's 4 KiB), and only its hash is stored.
func (r *Runtime) Idempotent(ctx context.Context, principal string, q Request, run func() (Response, error)) (Response, error) {
	v := Response{Version: "0.1", ID: q.ID, Status: "SUCCEEDED"}
	if len(q.ID) == 0 || len(q.ID) > 128 {
		return v, fmt.Errorf("VALIDATION: request bounds")
	}
	var body map[string]json.RawMessage
	if len(q.Body) > 0 {
		if e := protocol.ValidateJSON(q.Body); e != nil {
			return v, fmt.Errorf("VALIDATION: %w", e)
		}
		if e := json.Unmarshal(q.Body, &body); e != nil {
			return v, fmt.Errorf("VALIDATION: body")
		}
	}
	if strings.HasPrefix(principal, "integration:") {
		return v, fmt.Errorf("AUTHORIZATION: integration capability ceiling")
	}
	signature := hash(struct {
		P, O string
		B    map[string]json.RawMessage
	}{principal, q.Op, body})
	var oldHash string
	var old []byte
	e := r.db.QueryRowContext(ctx, "SELECT hash,response FROM commands WHERE id=?", q.ID).Scan(&oldHash, &old)
	if e == nil {
		if signature != oldHash {
			return v, fmt.Errorf("CONFLICT: id reused for different effect")
		}
		return v, json.Unmarshal(old, &v)
	}
	if e != sql.ErrNoRows {
		return v, e
	}
	out, e := run()
	if e != nil {
		return out, e
	}
	b, _ := json.Marshal(out)
	r.mu.Lock()
	defer r.mu.Unlock()
	_, e = r.db.ExecContext(ctx, "INSERT OR IGNORE INTO commands VALUES(?,?,?,?)", q.ID, principal, signature, b)
	return out, e
}

// ProjectByID returns one registered, non-removed project.
func (r *Runtime) ProjectByID(ctx context.Context, id string) (Project, error) {
	all, e := projects(ctx, r.db)
	if e != nil {
		return Project{}, e
	}
	for _, p := range all {
		if p.ID == id {
			return p, nil
		}
	}
	return Project{}, fmt.Errorf("VALIDATION: unknown project")
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func latestAgentStatus(ctx context.Context, q rowQuerier) string {
	var status string
	if q.QueryRowContext(ctx, "SELECT status FROM agent_sessions ORDER BY updated DESC,id DESC LIMIT 1").Scan(&status) != nil || status == "" {
		return "NONE"
	}
	return strings.ToUpper(status)
}

// LatestAgentStatus is the upper-cased status of the most recently updated agent session, or NONE.
func (r *Runtime) LatestAgentStatus(ctx context.Context) string { return latestAgentStatus(ctx, r.db) }
