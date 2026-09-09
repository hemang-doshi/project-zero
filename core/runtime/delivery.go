package runtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

const (
	DeliveryQueued       = "queued"
	DeliveryConnected    = "connected"
	DeliveryRetrying     = "retrying"
	DeliveryFailed       = "failed"
	DeliveryAcknowledged = "acknowledged"
)

type DeliveryTrace struct {
	ID                      string     `json:"id"`
	Node                    string     `json:"node"`
	State                   string     `json:"state"`
	CommandCommittedAt      time.Time  `json:"command_committed_at"`
	TransportSentAt         *time.Time `json:"transport_sent_at,omitempty"`
	DeviceRenderCompletedAt *time.Time `json:"device_render_completed_at,omitempty"`
	ResultReceivedAt        *time.Time `json:"result_received_at,omitempty"`
	RenderDurationMS        int64      `json:"render_duration_ms,omitempty"`
	Revision                int64      `json:"revision,omitempty"`
	Attempt                 int        `json:"attempt"`
}

func loadDelivery(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (DeliveryTrace, error) {
	var raw []byte
	var trace DeliveryTrace
	if err := q.QueryRowContext(ctx, "SELECT value FROM entities WHERE kind='delivery_trace' AND key=?", id).Scan(&raw); err != nil {
		return trace, err
	}
	return trace, json.Unmarshal(raw, &trace)
}

func (r *Runtime) Delivery(ctx context.Context, id string) (DeliveryTrace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return loadDelivery(ctx, r.db, id)
}

func (r *Runtime) MarkDeliverySent(ctx context.Context, node, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	trace, err := loadDelivery(ctx, tx, id)
	if err == sql.ErrNoRows {
		trace = DeliveryTrace{ID: id, Node: node, State: DeliveryQueued, CommandCommittedAt: r.Now().UTC()}
	} else if err != nil || trace.Node != node {
		return fmt.Errorf("CONFLICT: delivery trace")
	}
	if err = tx.QueryRowContext(ctx, "SELECT attempts FROM invocations WHERE id=? AND node=?", id, node).Scan(&trace.Attempt); err != nil {
		return err
	}
	now := r.Now().UTC()
	trace.TransportSentAt = &now
	trace.State = DeliveryConnected
	if trace.Attempt > 1 {
		trace.State = DeliveryRetrying
	}
	if err = saveEntity(ctx, tx, id+fmt.Sprintf(":delivery:send:%d", trace.Attempt), "delivery_trace", id, trace, now); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.PublishChange("delivery.changed", trace)
	return nil
}
