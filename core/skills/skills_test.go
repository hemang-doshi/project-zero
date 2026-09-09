package skills

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSuggestionRequiresFiveRecordsThreeTasksAndTwoCorrections(t *testing.T) {
	evidence := []Evidence{
		{ID: "1", ProjectID: "p", TaskID: "a", Skill: "review", Kind: Correction},
		{ID: "2", ProjectID: "p", TaskID: "a", Skill: "review", Kind: Outcome},
		{ID: "3", ProjectID: "p", TaskID: "b", Skill: "review", Kind: Correction},
		{ID: "4", ProjectID: "p", TaskID: "b", Skill: "review", Kind: Outcome},
	}
	if Eligible(evidence, "p", "review") {
		t.Fatal("candidate suggested before threshold")
	}
	evidence = append(evidence, Evidence{ID: "5", ProjectID: "p", TaskID: "c", Skill: "review", Kind: Outcome})
	if !Eligible(evidence, "p", "review") {
		t.Fatal("eligible evidence did not suggest candidate")
	}
}

func TestSplitIsSeededAndKeepsHoldout(t *testing.T) {
	var records []Evidence
	for i := 0; i < 12; i++ {
		records = append(records, Evidence{ID: string(rune('a' + i))})
	}
	one := Split(records, 42)
	two := Split(records, 42)
	if !reflect.DeepEqual(one, two) || len(one.Train) == 0 || len(one.Validation) == 0 || len(one.Holdout) == 0 {
		t.Fatalf("non-deterministic or empty split: %#v %#v", one, two)
	}
}

func TestCandidateGateRequiresTenPointHoldoutGainAndNoCriticalRegression(t *testing.T) {
	valid := Evaluation{ConstraintsPassed: true, BaselineHoldout: .60, CandidateHoldout: .70}
	if !valid.Activatable() {
		t.Fatal("valid ten-point improvement rejected")
	}
	valid.CriticalRegressions = 1
	if valid.Activatable() {
		t.Fatal("critical regression accepted")
	}
	valid = Evaluation{ConstraintsPassed: true, BaselineHoldout: .60, CandidateHoldout: .699}
	if valid.Activatable() {
		t.Fatal("sub-threshold improvement accepted")
	}
}

func TestArtifactActivationIsAtomicScopedAndRollbackable(t *testing.T) {
	store := NewArtifactStore(t.TempDir())
	baseline, err := store.Put([]byte("---\nname: review\ndescription: base\n---\nbase\n"))
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := store.Put([]byte("---\nname: review\ndescription: improved\n---\nimproved\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.ActivateProject("p", "review", baseline); err != nil {
		t.Fatal(err)
	}
	if err = store.ActivateProject("p", "review", candidate); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.ActiveProject("p", "review"); got != candidate {
		t.Fatalf("active = %s", got)
	}
	if got, _ := store.ActiveProject("q", "review"); got != "" {
		t.Fatalf("project scope leaked: %s", got)
	}
	if err = store.RollbackProject("p", "review"); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.ActiveProject("p", "review"); got != baseline {
		t.Fatalf("rollback = %s", got)
	}
	if _, err = os.Stat(filepath.Join(store.Root(), "objects", candidate)); err != nil {
		t.Fatal("immutable object missing")
	}
	if body, err := store.Get(candidate); err != nil || string(body) != "---\nname: review\ndescription: improved\n---\nimproved\n" {
		t.Fatalf("immutable object read: %q %v", body, err)
	}
	if err = store.ActivateGlobal("review", candidate); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(store.Root(), "active", "global", "review")); err != nil || string(body) != candidate {
		t.Fatalf("global pointer: %q %v", body, err)
	}
}

func TestArtifactStoreRejectsNonHexDigestAndUnsafeSegments(t *testing.T) {
	store := NewArtifactStore(t.TempDir())
	badDigest := "../../" + strings.Repeat("a", 58)
	if validDigest(badDigest) {
		t.Fatal("path-like digest accepted")
	}
	if validDigest(strings.Repeat("z", 64)) {
		t.Fatal("non-hex digest accepted")
	}
	if err := store.ActivateProject("../project", "review", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err == nil {
		t.Fatal("unsafe project accepted")
	}
	if err := store.ActivateGlobal("review", "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"); err == nil {
		t.Fatal("non-hex digest accepted")
	}
}

func TestRunBudgetNeverExceedsTwelveAndRequiresApproval(t *testing.T) {
	run := NewRun("candidate")
	if run.CanCall() {
		t.Fatal("call allowed before approval")
	}
	if err := run.Approve(13); err == nil {
		t.Fatal("oversized budget accepted")
	}
	if err := run.Approve(12); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		if err := run.RecordCall(); err != nil {
			t.Fatal(err)
		}
	}
	if run.CanCall() || run.RecordCall() == nil {
		t.Fatal("budget exceeded")
	}
}
