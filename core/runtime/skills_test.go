package runtime

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	coreskills "projectzero.local/zero/core/skills"
)

func TestSkillSuggestionRequiresZeroOwnedEvidenceThreshold(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	if err := r.BindCodexThread(context.Background(), "binding", CodexBinding{ThreadID: "task-1", ProjectID: "zero", Root: "/tmp/zero", Workload: "sol_coding"}); err != nil {
		t.Fatal(err)
	}
	bound := map[string]bool{"task-1": true}
	for index, task := range []string{"task-1", "task-1", "task-2", "task-3", "task-3"} {
		if !bound[task] {
			if err := r.BindCodexThread(context.Background(), "binding-"+task, CodexBinding{ThreadID: task, ProjectID: "zero", Root: "/tmp/zero", Workload: "sol_coding"}); err != nil {
				t.Fatal(err)
			}
			bound[task] = true
		}
		kind := coreskills.Outcome
		if index < 2 {
			kind = coreskills.Correction
		}
		evidence := SkillEvidenceReference{ID: commandID(index), ProjectID: "zero", TaskID: task, TurnID: "turn-" + commandID(index), ItemID: "item-" + commandID(index), Skill: "implementation", Kind: kind}
		if err := r.RecordSkillEvidence(context.Background(), "evidence-event-"+commandID(index), evidence); err != nil {
			t.Fatal(err)
		}
	}
	candidate, err := r.SuggestSkillCandidate(context.Background(), "suggest-event", "candidate-1", "zero", "implementation", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if err != nil || candidate.Status != SkillCandidateSuggested || len(candidate.EvidenceIDs) != 5 {
		t.Fatalf("candidate: %#v %v", candidate, err)
	}
	if _, err = r.SuggestSkillCandidate(context.Background(), "bad-event", "candidate-2", "zero", "unseen", candidate.BaselineDigest); err == nil {
		t.Fatal("ineligible skill suggestion accepted")
	}
}

func TestEmptySkillCollectionsSerializeAsArrays(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	candidates, err := r.SkillCandidates(context.Background())
	if err != nil || candidates == nil || len(candidates) != 0 {
		t.Fatalf("candidates=%#v err=%v", candidates, err)
	}
	evidence, err := r.SkillEvidence(context.Background(), "zero", "implementation")
	if err != nil || evidence == nil || len(evidence) != 0 {
		t.Fatalf("evidence=%#v err=%v", evidence, err)
	}
}

func TestSkillEvolutionStartNeedsExplicitApprovalAndTwelveTurnCap(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	seedSkillCandidate(t, r)
	if _, err := r.Execute(context.Background(), "owner", skillRequest("start-unapproved", "skill.evolution.start", map[string]any{"candidate_id": "candidate-1", "approved": false, "budget": 12})); err == nil {
		t.Fatal("unapproved evolution started")
	}
	if _, err := r.Execute(context.Background(), "owner", skillRequest("start-over-budget", "skill.evolution.start", map[string]any{"candidate_id": "candidate-1", "approved": true, "budget": 13})); err == nil {
		t.Fatal("over-budget evolution started")
	}
	response, err := r.Execute(context.Background(), "owner", skillRequest("start-approved", "skill.evolution.start", map[string]any{"candidate_id": "candidate-1", "approved": true, "budget": 12}))
	if err != nil || response.Status != "QUEUED" {
		t.Fatalf("start: %#v %v", response, err)
	}
	candidate, err := r.SkillCandidate(context.Background(), "candidate-1")
	if err != nil || candidate.Status != SkillCandidateRunRequested || candidate.Budget != 12 {
		t.Fatalf("candidate: %#v %v", candidate, err)
	}
}

func TestInterruptedSkillWorkFailsClosedWithoutAutomaticRetry(t *testing.T) {
	r := openTest(t, filepath.Join(t.TempDir(), "zero.db"))
	for index, status := range []string{SkillCandidateRunRequested, SkillCandidateRunning, "ACTIVATION_IN_PROGRESS", SkillCandidatePromotionRequested} {
		candidate := SkillCandidate{ID: "candidate-" + commandID(index), ProjectID: "zero", Skill: "implementation", Status: status, BaselineDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
		if err := r.SaveSkillCandidate(context.Background(), "seed-"+commandID(index), candidate); err != nil {
			t.Fatal(err)
		}
	}
	count, err := r.RecoverInterruptedSkillWork(context.Background())
	if err != nil || count != 4 {
		t.Fatalf("recovery count=%d err=%v", count, err)
	}
	for index := range 4 {
		candidate, readErr := r.SkillCandidate(context.Background(), "candidate-"+commandID(index))
		if readErr != nil || candidate.Status != SkillCandidateFailed || candidate.Error == "" {
			t.Fatalf("candidate %d: %#v err=%v", index, candidate, readErr)
		}
	}
	count, err = r.RecoverInterruptedSkillWork(context.Background())
	if err != nil || count != 0 {
		t.Fatalf("recovery was not idempotent: count=%d err=%v", count, err)
	}
}

func seedSkillCandidate(t *testing.T, r *Runtime) {
	t.Helper()
	candidate := SkillCandidate{ID: "candidate-1", ProjectID: "zero", Skill: "implementation", Status: SkillCandidateSuggested, BaselineDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	if err := r.SaveSkillCandidate(context.Background(), "seed", candidate); err != nil {
		t.Fatal(err)
	}
}

func commandID(index int) string { return string(rune('a' + index)) }

func skillRequest(id, operation string, body any) Request {
	encoded, _ := json.Marshal(body)
	return Request{ID: id, Op: operation, Body: encoded}
}
