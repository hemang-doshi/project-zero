package agents

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"testing"
)

func TestFixtureRoundTrip(t *testing.T) {
	raw, err := os.ReadFile("../../proto/fixtures/agent-events.json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, entry := range entries {
		var ev Event
		if err := json.Unmarshal(entry, &ev); err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
		got = append(got, string(ev.Kind))
		data := DataFor(ev.Kind)
		dec := json.NewDecoder(bytes.NewReader(ev.Data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(data); err != nil {
			t.Fatalf("entry %d (%s) data: %v", i, ev.Kind, err)
		}
		ev.Data, err = json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		var a, b any
		if err := json.Unmarshal(entry, &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(out, &b); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("entry %d (%s) round trip mismatch:\n in: %s\nout: %s", i, ev.Kind, entry, out)
		}
	}
	var want []string
	for _, k := range allKinds {
		want = append(want, string(k))
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fixture kinds %v, want %v", got, want)
	}
}
