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
	CodexRequested   = "REQUESTED"
	CodexDispatching = "DISPATCHING"
	CodexSucceeded   = "SUCCEEDED"
	CodexFailed      = "FAILED"
	CodexUncertain   = "UNCERTAIN"
)

type CodexOperation struct {
	ID        string          `json:"id"`
	Operation string          `json:"operation"`
	Status    string          `json:"status"`
	Payload   json.RawMessage `json:"payload"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     string          `json:"error,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type CodexBinding struct {
	ThreadID  string `json:"thread_id"`
	ProjectID string `json:"project_id,omitempty"`
	Root      string `json:"root"`
	Workload  string `json:"workload"`
	Model     string `json:"model,omitempty"`
	Reasoning string `json:"reasoning,omitempty"`
}

func (r *Runtime) codexAction(ctx context.Context, tx *sql.Tx, q Request, response *Response) error {
	switch q.Op {
	case "codex.thread.start", "codex.turn.start", "codex.turn.steer", "codex.turn.interrupt", "codex.approval.respond":
	default:
		return fmt.Errorf("VALIDATION: unsupported Codex operation")
	}
	if len(q.Body) == 0 || string(q.Body) == "null" {
		return fmt.Errorf("VALIDATION: Codex operation body required")
	}
	var value map[string]any
	if err := json.Unmarshal(q.Body, &value); err != nil || value == nil {
		return fmt.Errorf("VALIDATION: Codex operation body")
	}
	now := r.Now().UTC()
	record := CodexOperation{ID: q.ID, Operation: q.Op, Status: CodexRequested, Payload: append(json.RawMessage(nil), q.Body...), CreatedAt: now, UpdatedAt: now}
	if err := saveEntity(ctx, tx, q.ID+":codex:requested", "codex_operation", q.ID, record, now); err != nil {
		return err
	}
	response.Status = "QUEUED"
	response.Data = record
	return nil
}

func (r *Runtime) AcquireCodexOperation(ctx context.Context, id string) (CodexOperation, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return CodexOperation{}, false, err
	}
	defer tx.Rollback()
	record, err := readCodexOperation(ctx, tx, id)
	if err != nil {
		return record, false, err
	}
	if record.Status != CodexRequested {
		return record, false, nil
	}
	record.Status = CodexDispatching
	record.UpdatedAt = r.Now().UTC()
	if err = saveEntity(ctx, tx, id+":codex:dispatch", "codex_operation", id, record, record.UpdatedAt); err != nil {
		return record, false, err
	}
	if err = tx.Commit(); err != nil {
		return record, false, err
	}
	r.PublishChange("codex.turn.changed", map[string]string{"operation_id": id, "state": CodexDispatching})
	return record, true, nil
}

func (r *Runtime) CompleteCodexOperation(ctx context.Context, id, status string, result json.RawMessage, message string) error {
	if status != CodexSucceeded && status != CodexFailed && status != CodexUncertain {
		return fmt.Errorf("VALIDATION: terminal Codex operation state")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	record, err := readCodexOperation(ctx, tx, id)
	if err != nil {
		return err
	}
	if record.Status != CodexDispatching {
		return fmt.Errorf("CONFLICT: Codex operation is not dispatching")
	}
	record.Status = status
	record.Result = append(json.RawMessage(nil), result...)
	record.Error = message
	record.UpdatedAt = r.Now().UTC()
	if err = saveEntity(ctx, tx, id+":codex:result", "codex_operation", id, record, record.UpdatedAt); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.PublishChange("codex.turn.changed", map[string]string{"operation_id": id, "state": status})
	return nil
}

func readCodexOperation(ctx context.Context, tx *sql.Tx, id string) (CodexOperation, error) {
	var encoded []byte
	if err := tx.QueryRowContext(ctx, "SELECT value FROM entities WHERE kind='codex_operation' AND key=?", id).Scan(&encoded); err != nil {
		return CodexOperation{}, err
	}
	var record CodexOperation
	if err := json.Unmarshal(encoded, &record); err != nil {
		return record, err
	}
	return record, nil
}

func (r *Runtime) CodexOperation(ctx context.Context, id string) (CodexOperation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return CodexOperation{}, err
	}
	defer tx.Rollback()
	return readCodexOperation(ctx, tx, id)
}

func (r *Runtime) BindCodexThread(ctx context.Context, eventID string, binding CodexBinding) error {
	if eventID == "" || binding.ThreadID == "" || binding.Root == "" || (binding.Workload != "sol_coding" && binding.Workload != "luna_classifier") {
		return fmt.Errorf("VALIDATION: Codex binding")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = saveEntity(ctx, tx, eventID, "codex_binding", binding.ThreadID, binding, r.Now().UTC()); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Runtime) CodexBindings(ctx context.Context) ([]CodexBinding, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT value FROM entities WHERE kind='codex_binding'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bindings []CodexBinding
	for rows.Next() {
		var encoded []byte
		var binding CodexBinding
		if err = rows.Scan(&encoded); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(encoded, &binding); err != nil {
			return nil, err
		}
		bindings = append(bindings, binding)
	}
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].ThreadID < bindings[j].ThreadID })
	return bindings, rows.Err()
}
