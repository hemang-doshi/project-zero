package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestIdempotentReplayAndConflict(t *testing.T) {
	r := openTest(t, t.TempDir()+"/z.db")
	ctx := context.Background()
	body := json.RawMessage(`{"a":1}`)
	runs := 0
	run := func() (Response, error) {
		runs++
		return Response{Version: "0.1", ID: "c1", Status: "SUCCEEDED", Data: "x"}, nil
	}
	q := Request{ID: "c1", Op: "agent.start", Body: body}
	if _, e := r.Idempotent(ctx, "owner", q, run); e != nil {
		t.Fatal(e)
	}
	v, e := r.Idempotent(ctx, "owner", q, run)
	if e != nil || runs != 1 || v.Data != "x" {
		t.Fatalf("runs=%d v=%+v e=%v", runs, v, e)
	}
	q.Body = json.RawMessage(`{"a":2}`)
	if _, e = r.Idempotent(ctx, "owner", q, run); e == nil || !strings.Contains(e.Error(), "CONFLICT") || runs != 1 {
		t.Fatalf("runs=%d e=%v", runs, e)
	}
}

func TestRecordAuditChains(t *testing.T) {
	r := openTest(t, t.TempDir()+"/z.db")
	ctx := context.Background()
	for _, id := range []string{"c1", "c2"} {
		if e := r.RecordAudit(ctx, "agent:x", "agent.permission", "zero", "ALLOW", id); e != nil {
			t.Fatal(e)
		}
	}
	rows, e := r.db.Query("SELECT previous_hash,hash FROM audit_entries ORDER BY seq")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	var prevs, hashes []string
	for rows.Next() {
		var p, h string
		rows.Scan(&p, &h)
		prevs, hashes = append(prevs, p), append(hashes, h)
	}
	if len(hashes) != 2 || prevs[1] != hashes[0] {
		t.Fatalf("%v %v", prevs, hashes)
	}
}
