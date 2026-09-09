package updates

import (
	"context"
	"testing"
	"time"
)

func TestWaitWakesOnPublish(t *testing.T) {
	hub := New(8)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	done := make(chan Batch, 1)
	go func() { done <- hub.Wait(ctx, 0) }()
	time.Sleep(10 * time.Millisecond)
	hub.Publish("session.changed", map[string]string{"state": "PAUSED"})
	batch := <-done
	if batch.Resync || len(batch.Changes) != 1 || batch.Changes[0].Cursor != 1 || batch.Cursor != 1 {
		t.Fatalf("unexpected batch: %+v", batch)
	}
}

func TestWaitTimesOutWithoutChanges(t *testing.T) {
	hub := New(8)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	batch := hub.Wait(ctx, 0)
	if batch.Resync || len(batch.Changes) != 0 || batch.Cursor != 0 {
		t.Fatalf("unexpected timeout batch: %+v", batch)
	}
}

func TestStaleCursorRequiresResync(t *testing.T) {
	hub := New(2)
	for i := 0; i < 3; i++ {
		hub.Publish("node.changed", i)
	}
	batch := hub.Wait(context.Background(), 0)
	if !batch.Resync || batch.Cursor != 3 || len(batch.Changes) != 0 {
		t.Fatalf("expected resync: %+v", batch)
	}
}

func TestUnknownChangePayloadRemainsOpaqueJSON(t *testing.T) {
	hub := New(8)
	hub.Publish("codex.thread.changed", map[string]any{"future_field": true})
	batch := hub.Wait(context.Background(), 0)
	if string(batch.Changes[0].Data) != `{"future_field":true}` {
		t.Fatalf("payload changed: %s", batch.Changes[0].Data)
	}
}
