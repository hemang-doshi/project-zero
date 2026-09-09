package runtime

import (
	"context"
	"encoding/json"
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
