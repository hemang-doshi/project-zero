package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestGitObservationScopedAndRevoked(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	path := t.TempDir()
	if out, e := exec.Command("git", "init", path).CombinedOutput(); e != nil {
		t.Fatalf("%s %v", out, e)
	}
	command(t, r, "project", "projects.add", map[string]any{"id": "zero", "name": "Zero", "path": path})
	command(t, r, "start", "session.start", map[string]any{"project_id": "zero"})
	command(t, r, "connect", "integrations.connect", map[string]any{"id": "git"})
	if e := r.SyncIntegration(context.Background(), "git"); e != nil {
		t.Fatal(e)
	}
	views, e := r.Integrations(context.Background())
	if e != nil || views[0].Status != "ONLINE" {
		t.Fatalf("%+v %v", views, e)
	}
	command(t, r, "disconnect", "integrations.disconnect", map[string]any{"id": "git"})
	_, e = r.Execute(context.Background(), "integration:git", Request{ID: "late", Op: "integration.observed", Body: json.RawMessage(`{"id":"git","status":"ONLINE"}`)})
	if e == nil {
		t.Fatal("revoked integration accepted observation")
	}
	_, e = r.Execute(context.Background(), "integration:git", Request{ID: "escape", Op: "session.pause", Body: json.RawMessage(`{}`)})
	if e == nil {
		t.Fatal("integration impersonated owner")
	}
}

func TestUnchangedSpotifyObservationDoesNotSupersedeDisplayDelivery(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	now := time.Date(2026, 9, 9, 17, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	if err := r.Enroll(context.Background(), "desk", "fp", []string{"display.render"}); err != nil {
		t.Fatal(err)
	}
	command(t, r, "grant", "grants.set", map[string]any{"principal": "owner", "capability": "display.render", "target": "desk", "state": "ALWAYS_ALLOWED"})
	command(t, r, "spotify-connect", "integrations.connect", map[string]any{"id": "spotify"})

	observe := func(id string) {
		body, _ := json.Marshal(Integration{ID: "spotify", Enabled: true, Status: "ONLINE", ObservedAt: now, Data: map[string]string{"state": "paused", "track": "Same", "artist": "Artist"}})
		if _, err := r.Execute(context.Background(), "integration:spotify", Request{ID: id, Op: "integration.observed", Body: body}); err != nil {
			t.Fatal(err)
		}
	}
	observe("first")
	now = now.Add(2 * time.Second)
	observe("second")

	var count int
	if err := r.db.QueryRow("SELECT count(*) FROM invocations WHERE node='desk'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("unchanged observation queued %d renders, want 1", count)
	}
	var status string
	if err := r.db.QueryRow("SELECT status FROM invocations WHERE node='desk'").Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "QUEUED" {
		t.Fatalf("original delivery status = %q, want QUEUED", status)
	}
}

func TestCodexDisplayStatusQueuesOnlyActualChanges(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	ctx := context.Background()
	if err := r.Enroll(ctx, "desk", "fp", []string{"display.render"}); err != nil {
		t.Fatal(err)
	}
	command(t, r, "grant", "grants.set", map[string]any{"principal": "owner", "capability": "display.render", "target": "desk", "state": "ALWAYS_ALLOWED"})
	if err := r.Advertise(ctx, "desk", json.RawMessage(`{"capabilities":["display.render"],"render_schema":"0.2"}`)); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateCodexDisplay(ctx, "READY"); err != nil {
		t.Fatal(err)
	}
	pending, err := r.Pending(ctx, "desk")
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending = %d, err = %v", len(pending), err)
	}
	var payload map[string]any
	if err := json.Unmarshal(pending[0].Input, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["agent"] != "READY" {
		t.Fatalf("agent = %v, want READY", payload["agent"])
	}
	var before int
	if err := r.db.QueryRow("SELECT count(*) FROM invocations WHERE node='desk'").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateCodexDisplay(ctx, "READY"); err != nil {
		t.Fatal(err)
	}
	var after int
	if err := r.db.QueryRow("SELECT count(*) FROM invocations WHERE node='desk'").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("unchanged Codex status queued another render: %d -> %d", before, after)
	}
}

func TestChangedGitObservationRefreshesDeskPayload(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	ctx := context.Background()
	now := time.Date(2026, 9, 10, 1, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	registerProject(t, r, "zero")
	if err := r.Enroll(ctx, "desk", "fp", []string{"display.render"}); err != nil {
		t.Fatal(err)
	}
	command(t, r, "grant", "grants.set", map[string]any{"principal": "owner", "capability": "display.render", "target": "desk", "state": "ALWAYS_ALLOWED"})
	if err := r.Advertise(ctx, "desk", json.RawMessage(`{"capabilities":["display.render"],"render_schema":"0.2"}`)); err != nil {
		t.Fatal(err)
	}
	command(t, r, "start", "session.start", map[string]any{"project_id": "zero"})
	command(t, r, "git-connect", "integrations.connect", map[string]any{"id": "git"})
	observe := func(id, branch string, dirty bool) {
		body, _ := json.Marshal(Integration{ID: "git", Enabled: true, Status: "ONLINE", ProjectID: "zero", ObservedAt: now, Data: map[string]string{"branch": branch, "dirty": fmt.Sprint(dirty)}})
		if _, err := r.Execute(ctx, "integration:git", Request{ID: id, Op: "integration.observed", Body: body}); err != nil {
			t.Fatal(err)
		}
	}
	observe("git-main", "main", false)
	now = now.Add(time.Second)
	observe("git-feature", "feature/fresh", true)
	pending, err := r.Pending(ctx, "desk")
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending = %d, err = %v", len(pending), err)
	}
	var payload map[string]any
	if err := json.Unmarshal(pending[0].Input, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["git"] != "FEATURE/FRESH DIRTY" {
		t.Fatalf("git = %v", payload["git"])
	}
}
