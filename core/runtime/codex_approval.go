package runtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

const (
	CodexApprovalPending  = "PENDING"
	CodexApprovalApproved = "APPROVED"
	CodexApprovalDenied   = "DENIED"
	CodexApprovalExpired  = "EXPIRED"
)

type CodexApproval struct {
	ID            string     `json:"id"`
	Method        string     `json:"method"`
	ThreadID      string     `json:"thread_id"`
	TurnID        string     `json:"turn_id"`
	ItemID        string     `json:"item_id"`
	Summary       string     `json:"summary,omitempty"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	ResolvedAt    *time.Time `json:"resolved_at,omitempty"`
	ExpiredReason string     `json:"expired_reason,omitempty"`
}

func validCodexApprovalMethod(method string) bool {
	return method == "item/commandExecution/requestApproval" || method == "item/fileChange/requestApproval"
}

func (r *Runtime) CreateCodexApproval(ctx context.Context, approval CodexApproval) error {
	if approval.ID == "" || approval.ThreadID == "" || approval.TurnID == "" || approval.ItemID == "" || !validCodexApprovalMethod(approval.Method) || len(approval.Summary) > 4096 {
		return fmt.Errorf("VALIDATION: bounded Codex approval")
	}
	if approval.Status == "" {
		approval.Status = CodexApprovalPending
	}
	if approval.Status != CodexApprovalPending {
		return fmt.Errorf("VALIDATION: new Codex approval must be pending")
	}
	if approval.CreatedAt.IsZero() {
		approval.CreatedAt = r.Now().UTC()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM entities WHERE kind='codex_approval' AND key=?", approval.ID).Scan(&exists); err != nil {
		return err
	}
	if exists != 0 {
		return fmt.Errorf("CONFLICT: Codex approval already exists")
	}
	if err = saveEntity(ctx, tx, approval.ID+":created", "codex_approval", approval.ID, approval, approval.CreatedAt); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.PublishChange("approval.changed", map[string]string{"approval_id": approval.ID, "state": approval.Status})
	return nil
}

func readCodexApproval(ctx context.Context, tx *sql.Tx, id string) (CodexApproval, error) {
	var encoded []byte
	if err := tx.QueryRowContext(ctx, "SELECT value FROM entities WHERE kind='codex_approval' AND key=?", id).Scan(&encoded); err != nil {
		return CodexApproval{}, err
	}
	var approval CodexApproval
	if err := json.Unmarshal(encoded, &approval); err != nil {
		return approval, err
	}
	return approval, nil
}

func (r *Runtime) CodexApproval(ctx context.Context, id string) (CodexApproval, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return CodexApproval{}, err
	}
	defer tx.Rollback()
	return readCodexApproval(ctx, tx, id)
}

func (r *Runtime) ResolveCodexApproval(ctx context.Context, id, status string) error {
	if status != CodexApprovalApproved && status != CodexApprovalDenied {
		return fmt.Errorf("VALIDATION: Codex approval decision")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	approval, err := readCodexApproval(ctx, tx, id)
	if err != nil {
		return err
	}
	if approval.Status != CodexApprovalPending {
		return fmt.Errorf("CONFLICT: Codex approval is no longer pending")
	}
	now := r.Now().UTC()
	approval.Status, approval.ResolvedAt = status, &now
	if err = saveEntity(ctx, tx, id+":resolved:"+status, "codex_approval", id, approval, now); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.PublishChange("approval.changed", map[string]string{"approval_id": id, "state": status})
	return nil
}

func (r *Runtime) ExpirePendingCodexApprovals(ctx context.Context, reason string) error {
	if reason == "" || len(reason) > 512 {
		return fmt.Errorf("VALIDATION: Codex approval expiry reason")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT key,value FROM entities WHERE kind='codex_approval'")
	if err != nil {
		return err
	}
	var pending []CodexApproval
	for rows.Next() {
		var id string
		var encoded []byte
		var approval CodexApproval
		if err = rows.Scan(&id, &encoded); err == nil {
			err = json.Unmarshal(encoded, &approval)
		}
		if err != nil {
			rows.Close()
			return err
		}
		if approval.Status == CodexApprovalPending {
			pending = append(pending, approval)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	now := r.Now().UTC()
	for _, approval := range pending {
		approval.Status, approval.ResolvedAt, approval.ExpiredReason = CodexApprovalExpired, &now, reason
		if err = saveEntity(ctx, tx, approval.ID+":expired:"+fmt.Sprint(now.UnixNano()), "codex_approval", approval.ID, approval, now); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, approval := range pending {
		r.PublishChange("approval.changed", map[string]string{"approval_id": approval.ID, "state": CodexApprovalExpired})
	}
	return nil
}

func (r *Runtime) CodexApprovals(ctx context.Context, pendingOnly bool) ([]CodexApproval, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT value FROM entities WHERE kind='codex_approval'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var approvals []CodexApproval
	for rows.Next() {
		var encoded []byte
		var approval CodexApproval
		if err = rows.Scan(&encoded); err == nil {
			err = json.Unmarshal(encoded, &approval)
		}
		if err != nil {
			return nil, err
		}
		if !pendingOnly || approval.Status == CodexApprovalPending {
			approvals = append(approvals, approval)
		}
	}
	sort.Slice(approvals, func(i, j int) bool { return approvals[i].CreatedAt.Before(approvals[j].CreatedAt) })
	return approvals, rows.Err()
}
