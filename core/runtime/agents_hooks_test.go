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

func TestPutOwnerGrantRepeatAndChange(t *testing.T) {
	r := openTest(t, t.TempDir()+"/z.db")
	ctx := context.Background()
	put := func(target, state, corr string) {
		t.Helper()
		if e := r.PutOwnerGrant(ctx, "agent.tool.execute", target, state, corr); e != nil {
			t.Fatal(e)
		}
	}
	states := func() map[string]string {
		gs, e := r.OwnerGrants(ctx, "agent.tool.execute", "")
		if e != nil {
			t.Fatal(e)
		}
		m := map[string]string{}
		for _, g := range gs {
			m[g.Target] = g.State
		}
		return m
	}
	put("zero:go test", "ALWAYS_ALLOWED", "c1")
	put("zero:go build", "DENIED", "c1")
	if m := states(); m["zero:go test"] != "ALWAYS_ALLOWED" || m["zero:go build"] != "DENIED" {
		t.Fatalf("%v", m)
	}
	command(t, r, "revoke", "grants.set", map[string]string{"principal": "owner", "capability": "agent.tool.execute", "target": "zero:go test", "state": "ASK"})
	put("zero:go test", "ALWAYS_ALLOWED", "c2")
	if m := states(); m["zero:go test"] != "ALWAYS_ALLOWED" {
		t.Fatalf("%v", m)
	}
	if e := r.PutOwnerGrant(ctx, "agent.tool.execute", "zero:x y", "SESSION_ALLOWED", "c3"); e == nil || !strings.Contains(e.Error(), "unsupported agent grant state") {
		t.Fatalf("%v", e)
	}
}

func TestProjectByIDUnknown(t *testing.T) {
	r := openTest(t, t.TempDir()+"/z.db")
	if _, e := r.ProjectByID(context.Background(), "nope"); e == nil || !strings.HasPrefix(e.Error(), "VALIDATION: unknown project") {
		t.Fatalf("%v", e)
	}
}

func TestIdempotentRejectsIntegrationPrincipal(t *testing.T) {
	r := openTest(t, t.TempDir()+"/z.db")
	ran := false
	_, e := r.Idempotent(context.Background(), "integration:x", Request{ID: "i1", Op: "o"}, func() (Response, error) { ran = true; return Response{}, nil })
	if e == nil || !strings.HasPrefix(e.Error(), "AUTHORIZATION: integration capability ceiling") || ran {
		t.Fatalf("%v ran=%v", e, ran)
	}
}

func TestPutOwnerGrantLongTarget(t *testing.T) {
	r := openTest(t, t.TempDir()+"/z.db")
	target := "zero:" + strings.Repeat("d/", 200)
	if e := r.PutOwnerGrant(context.Background(), "agent.tool.edit", target, "ALWAYS_ALLOWED", "c1"); e != nil {
		t.Fatal(e)
	}
	gs, e := r.OwnerGrants(context.Background(), "agent.tool.edit", "zero:")
	if e != nil || len(gs) != 1 || gs[0].Target != target {
		t.Fatalf("%v %v", gs, e)
	}
}
