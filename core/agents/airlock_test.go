package agents

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type airlockCase struct {
	Name   string `json:"name"`
	Text   string `json:"text"`
	Repeat *struct {
		Prefix string `json:"prefix"`
		Char   string `json:"char"`
		Count  int    `json:"count"`
		Suffix string `json:"suffix"`
	} `json:"repeat"`
	State  string    `json:"state"`
	Reason string    `json:"reason"`
	Hits   []ScanHit `json:"hits"`
}

func TestAirlockSharedFixture(t *testing.T) {
	raw, err := os.ReadFile("../../proto/fixtures/airlock-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []airlockCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("fixture is empty")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			text := c.Text
			if c.Repeat != nil {
				text = c.Repeat.Prefix + strings.Repeat(c.Repeat.Char, c.Repeat.Count) + c.Repeat.Suffix
			}
			got := ScanPrompt(text)
			if got.State != c.State || got.Reason != c.Reason {
				t.Fatalf("state/reason = %q/%q, want %q/%q", got.State, got.Reason, c.State, c.Reason)
			}
			want := c.Hits
			if want == nil {
				want = []ScanHit{}
			}
			if !reflect.DeepEqual(got.Hits, want) {
				t.Fatalf("hits = %+v, want %+v", got.Hits, want)
			}
		})
	}
}

func TestAirlockClearMarshalsEmptyHitsArray(t *testing.T) {
	out, err := json.Marshal(ScanPrompt("version 1.2.3"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"state":"clear","hits":[]}` {
		t.Fatalf("got %s", out)
	}
}

func TestAirlockInvalidUTF8FailsClosed(t *testing.T) {
	got := ScanPrompt("abc\xff")
	if got.State != "blocked" || got.Reason != "invalid-input" {
		t.Fatalf("got %+v", got)
	}
}

func TestAirlockExactlyOneMiBIsScanned(t *testing.T) {
	if got := ScanPrompt(strings.Repeat("a", 1<<20)); got.State != "clear" {
		t.Fatalf("got %+v", got)
	}
}
