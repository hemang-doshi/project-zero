package runtime

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestDeliveryTraceCorrelatesCommitSendAndRenderResult(t *testing.T) {
	ctx := context.Background()
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	r.Enroll(ctx, "desk", "fp", []string{"display.render"})
	command(t, r, "delivery-grant", "grants.set", map[string]any{"principal": "owner", "capability": "display.render", "target": "desk", "state": "ALWAYS_ALLOWED"})
	command(t, r, "delivery-render", "capabilities.invoke", map[string]any{"node": "desk", "capability": "display.render", "input": map[string]any{"project": "Zero", "revision": 9}})

	trace, err := r.Delivery(ctx, "delivery-render")
	if err != nil || trace.State != DeliveryQueued || trace.CommandCommittedAt.IsZero() {
		t.Fatalf("commit trace: %+v %v", trace, err)
	}
	work, err := r.Pending(ctx, "desk")
	if err != nil || len(work) != 1 {
		t.Fatalf("pending: %+v %v", work, err)
	}
	if err = r.MarkDeliverySent(ctx, "desk", work[0].ID); err != nil {
		t.Fatal(err)
	}
	trace, _ = r.Delivery(ctx, "delivery-render")
	if trace.State != DeliveryConnected || trace.TransportSentAt == nil {
		t.Fatalf("sent trace: %+v", trace)
	}
	result := json.RawMessage(`{"revision":9,"render_completed_ms":1788960000123,"render_duration_ms":14}`)
	if err = r.Result(ctx, "desk", "delivery-render", "SUCCEEDED", result); err != nil {
		t.Fatal(err)
	}
	trace, _ = r.Delivery(ctx, "delivery-render")
	if trace.State != DeliveryAcknowledged || trace.ResultReceivedAt == nil || trace.DeviceRenderCompletedAt == nil || trace.RenderDurationMS != 14 || trace.Revision != 9 {
		t.Fatalf("result trace: %+v", trace)
	}
}

func TestDeliveryTraceMarksExpiredCommandFailed(t *testing.T) {
	ctx := context.Background()
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	now := time.Unix(1_788_960_000, 0)
	r.Now = func() time.Time { return now }
	r.Enroll(ctx, "desk", "fp", []string{"display.render"})
	command(t, r, "expiry-grant", "grants.set", map[string]any{"principal": "owner", "capability": "display.render", "target": "desk", "state": "ALWAYS_ALLOWED"})
	command(t, r, "expiry-render", "capabilities.invoke", map[string]any{"node": "desk", "capability": "display.render", "input": map[string]any{"project": "Zero"}})
	now = now.Add(25 * time.Hour)
	work, err := r.Pending(ctx, "desk")
	if err != nil || len(work) != 0 {
		t.Fatalf("expired work dispatched: %+v %v", work, err)
	}
	trace, err := r.Delivery(ctx, "expiry-render")
	if err != nil || trace.State != DeliveryFailed {
		t.Fatalf("expired trace: %+v %v", trace, err)
	}
}

func TestMarkDeliverySentAdoptsLegacyQueuedInvocation(t *testing.T) {
	ctx := context.Background()
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	now := r.Now().UTC()
	if _, err := r.db.Exec("INSERT INTO invocations(id,principal,node,capability,input,hash,status,approved,deadline,attempts) VALUES('legacy','owner','desk','display.render','{}','legacy','DISPATCHED',1,?,1)", now.Add(time.Hour).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if err := r.MarkDeliverySent(ctx, "desk", "legacy"); err != nil {
		t.Fatal(err)
	}
	trace, err := r.Delivery(ctx, "legacy")
	if err != nil || trace.State != DeliveryConnected || trace.CommandCommittedAt.IsZero() {
		t.Fatalf("legacy trace: %+v %v", trace, err)
	}
}
