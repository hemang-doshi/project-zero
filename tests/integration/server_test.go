package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"projectzero.local/zero/core/api"
	"projectzero.local/zero/core/runtime"
	"projectzero.local/zero/core/updates"
	"projectzero.local/zero/sdk/go/client"
	"testing"
	"time"
)

func TestUnixAPIAndRestart(t *testing.T) {
	dir := t.TempDir()
	r, e := runtime.Open(filepath.Join(dir, "zero.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(os.TempDir(), fmt.Sprintf("zero-ui-%d.sock", time.Now().UnixNano()))
	t.Cleanup(func() { os.Remove(sock) })
	srv, e := api.ServeUnix(ctx, r, sock, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer srv.Close()
	c := client.New(sock)
	var status map[string]any
	if e = c.Get(ctx, "status", &status); e != nil {
		t.Fatal(e)
	}
	if status["version"] != "0.1" {
		t.Fatalf("%v", status)
	}
	_, e = c.Execute(ctx, runtime.Request{ID: "first", Op: "session.start", Body: json.RawMessage(`{"project":"Project Zero"}`)})
	if e != nil {
		t.Fatal(e)
	}
	var s runtime.Session
	if e = c.Get(ctx, "session", &s); e != nil || s.Project != "Project Zero" || s.State != "RUNNING" {
		t.Fatalf("%+v %v", s, e)
	}
}

func TestUISnapshotAndLongPollWakeAfterCommit(t *testing.T) {
	dir := t.TempDir()
	r, err := runtime.Open(filepath.Join(dir, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(os.TempDir(), fmt.Sprintf("zero-ui-changes-%d.sock", time.Now().UnixNano()))
	t.Cleanup(func() { os.Remove(sock) })
	srv, err := api.ServeUnix(ctx, r, sock, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	c := client.New(sock)
	var snapshot api.UISnapshot
	if err = c.Get(ctx, "ui/snapshot", &snapshot); err != nil {
		t.Fatal(err)
	}
	done := make(chan updates.Batch, 1)
	go func() {
		var batch updates.Batch
		if getErr := c.Get(ctx, "ui/changes?after=0&wait_ms=1000", &batch); getErr != nil {
			t.Errorf("changes: %v", getErr)
		}
		done <- batch
	}()
	_, err = c.Execute(ctx, runtime.Request{ID: "ui-session", Op: "session.start", Body: json.RawMessage(`{"project":"Project Zero"}`)})
	if err != nil {
		t.Fatal(err)
	}
	batch := <-done
	if len(batch.Changes) != 1 || batch.Changes[0].Type != "session.changed" {
		t.Fatalf("unexpected changes: %+v", batch)
	}
}
