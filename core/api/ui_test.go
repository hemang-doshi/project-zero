package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"projectzero.local/zero/core/runtime"
	"projectzero.local/zero/core/updates"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type snapshotOnlyCodex struct {
	fakeCodexProvider
	listCalls int
}

func (f *snapshotOnlyCodex) ListThreads(context.Context, bool, string, []string) (codexbridge.ThreadPage, error) {
	f.listCalls++
	return codexbridge.ThreadPage{}, nil
}

func TestUISnapshotDoesNotSynchronouslyListCodexThreads(t *testing.T) {
	r, err := runtime.Open(filepath.Join(t.TempDir(), "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	provider := &snapshotOnlyCodex{}
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, value any) { _ = json.NewEncoder(w).Encode(value) }
	fail := func(w http.ResponseWriter, err error) { http.Error(w, err.Error(), http.StatusBadRequest) }
	registerUIRoutes(mux, r, updates.New(8), provider, reply, fail)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v0.1/ui/snapshot", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("snapshot status = %d: %s", response.Code, response.Body.String())
	}
	if provider.listCalls != 0 {
		t.Fatalf("snapshot made %d synchronous Codex thread calls", provider.listCalls)
	}
}

func TestCodexDeskStatusTracksOnlyLifecycleChanges(t *testing.T) {
	tests := []struct {
		kind   string
		value  any
		status string
		ok     bool
	}{
		{"codex.thread.changed", map[string]string{"state": "connected"}, "READY", true},
		{"codex.thread.changed", map[string]string{"state": "unavailable"}, "OFFLINE", true},
		{"codex.turn.changed", map[string]any{"method": "turn/started"}, "RUNNING", true},
		{"codex.turn.changed", map[string]any{"method": "turn/completed"}, "READY", true},
		{"codex.turn.changed", map[string]any{"method": "item/agentMessage/delta"}, "", false},
	}
	for _, test := range tests {
		status, ok := codexDeskStatus(test.kind, test.value)
		if status != test.status || ok != test.ok {
			t.Fatalf("%s %#v = %q,%v; want %q,%v", test.kind, test.value, status, ok, test.status, test.ok)
		}
	}
}
