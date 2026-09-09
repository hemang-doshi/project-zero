package runtime

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestPendingQueriesDriveFromBoundedOutbox(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	queries := []struct {
		query string
		args  []any
	}{{inFlightQuery, []any{"desk", "9999"}}, {pendingControlQuery, []any{"desk"}}}
	for _, test := range queries {
		rows, err := r.db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+test.query, test.args...)
		if err != nil {
			t.Fatal(err)
		}
		var details []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			details = append(details, detail)
		}
		rows.Close()
		plan := strings.Join(details, "\n")
		if strings.Contains(plan, "SCAN i") || !strings.Contains(plan, "SCAN o") {
			t.Fatalf("query scans invocation history instead of bounded outbox:\n%s", plan)
		}
	}
}
