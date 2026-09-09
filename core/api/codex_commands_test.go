package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"projectzero.local/zero/core/runtime"
	coreskills "projectzero.local/zero/core/skills"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type recordingCodex struct {
	fakeCodexProvider
	mu            sync.Mutex
	threadCalls   int
	turnCalls     int
	approvalCalls int
	threadModel   codexbridge.ModelSelection
	turnModel     codexbridge.ModelSelection
}

type skillCodex struct {
	recordingCodex
	turn              int
	paginatedEvidence bool
}

type resumableCodex struct {
	recordingCodex
	thread      codexbridge.Thread
	resumeCalls int
}

func (f *resumableCodex) ReadThread(context.Context, string) (codexbridge.Thread, error) {
	return f.thread, nil
}

func (f *resumableCodex) ResumeThread(_ context.Context, threadID string, _ codexbridge.Workload, root string, _ codexbridge.ModelSelection) (codexbridge.Thread, error) {
	f.resumeCalls++
	f.thread.ID, f.thread.Cwd = threadID, root
	return f.thread, nil
}

func (f *skillCodex) StartTurn(context.Context, string, string, string, codexbridge.Workload, codexbridge.ModelSelection, any) (codexbridge.StartedTurn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turn++
	return codexbridge.StartedTurn{ID: []string{"generate-turn", "evaluate-turn"}[f.turn-1]}, nil
}
func (f *skillCodex) ListTurns(context.Context, string, string) (codexbridge.TurnPage, error) {
	return codexbridge.TurnPage{Data: []json.RawMessage{json.RawMessage(`{"id":"generate-turn","status":"completed"}`), json.RawMessage(`{"id":"evaluate-turn","status":"completed"}`)}}, nil
}
func (f *skillCodex) ListItems(_ context.Context, threadID, turnID, cursor string) (codexbridge.ItemPage, error) {
	var item json.RawMessage
	if threadID == "owned-thread" && turnID == "generate-turn" {
		item = json.RawMessage(`{"id":"answer","type":"agentMessage","text":"{\"candidate\":\"---\\nname: implementation\\ndescription: bounded implementation discipline\\n---\\nVerify outputs, failures, boundaries, and regression evidence.\"}"}`)
	} else if threadID == "owned-thread" && turnID == "evaluate-turn" {
		item = json.RawMessage(`{"id":"answer","type":"agentMessage","text":"{\"baseline_holdout\":0.6,\"candidate_holdout\":0.75,\"critical_regressions\":0}"}`)
	} else if f.paginatedEvidence && cursor == "" {
		return codexbridge.ItemPage{Data: []codexbridge.ItemEntry{{ThreadID: threadID, TurnID: turnID, Item: json.RawMessage(`{"id":"other","type":"agentMessage","text":"other"}`)}}, NextCursor: "evidence-next"}, nil
	} else {
		item = json.RawMessage(`{"id":"item","type":"agentMessage","text":"bounded correction evidence"}`)
	}
	return codexbridge.ItemPage{Data: []codexbridge.ItemEntry{{ThreadID: threadID, TurnID: turnID, Item: item}}}, nil
}

func TestSkillEvidenceFollowsBoundedItemPagination(t *testing.T) {
	dispatcher := &codexDispatcher{ctx: context.Background(), provider: &skillCodex{paginatedEvidence: true}}
	references := []runtime.SkillEvidenceReference{{ID: "e", ProjectID: "zero", TaskID: "task", TurnID: "turn", ItemID: "item", Skill: "implementation", Kind: coreskills.Correction}}
	evidence, err := dispatcher.skillEvidencePayload(references, []string{"e"})
	if err != nil || len(evidence) != 1 || evidence[0].Input == "" {
		t.Fatalf("paginated evidence: %#v %v", evidence, err)
	}
}

func (f *recordingCodex) RespondApproval(string, string) error {
	f.mu.Lock()
	f.approvalCalls++
	f.mu.Unlock()
	return nil
}

func (f *recordingCodex) Snapshot() codexbridge.SupervisorState {
	return codexbridge.SupervisorState{Running: true, Status: codexbridge.Status{Authentication: "chatgpt", SolAvailable: true, LunaAvailable: true}}
}

func TestCodexDispatcherPersistsApprovalDecisionAfterLiveResponse(t *testing.T) {
	data := t.TempDir()
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	provider := &recordingCodex{}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	approval := runtime.CodexApproval{ID: "approval-1", Method: "item/fileChange/requestApproval", ThreadID: "thread-1", TurnID: "turn-1", ItemID: "item-1", Status: runtime.CodexApprovalPending, CreatedAt: time.Now().UTC()}
	if err = r.CreateCodexApproval(context.Background(), approval); err != nil {
		t.Fatal(err)
	}
	request := executeAPICommand(t, r, "respond-1", "codex.approval.respond", map[string]any{"approval_id": approval.ID, "decision": "deny"})
	dispatcher.Submit(request)
	waitCodexOperation(t, r, request.ID, runtime.CodexSucceeded)
	resolved, err := r.CodexApproval(context.Background(), approval.ID)
	if err != nil || resolved.Status != runtime.CodexApprovalDenied {
		t.Fatalf("approval: %#v %v", resolved, err)
	}
	provider.mu.Lock()
	calls := provider.approvalCalls
	provider.mu.Unlock()
	if calls != 1 {
		t.Fatalf("approval response calls = %d", calls)
	}
}

func TestExplicitSkillEvolutionUsesTwoBoundedSolTurnsAndProducesReadyCandidate(t *testing.T) {
	data := t.TempDir()
	repo := filepath.Join(data, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	executeAPICommand(t, r, "project", "projects.add", map[string]any{"id": "zero", "name": "Zero", "path": repo})
	baseline := "---\nname: implementation\ndescription: bounded implementation discipline\n---\nVerify outputs, failures, and boundaries."
	digest, err := coreskills.NewArtifactStore(filepath.Join(data, "skills")).Put([]byte(baseline))
	if err != nil {
		t.Fatal(err)
	}
	tasks := []string{"task-1", "task-1", "task-2", "task-3", "task-3"}
	bound := map[string]bool{}
	for index, task := range tasks {
		if !bound[task] {
			if err = r.BindCodexThread(context.Background(), "binding-"+task, runtime.CodexBinding{ThreadID: task, ProjectID: "zero", Root: repo, Workload: "sol_coding"}); err != nil {
				t.Fatal(err)
			}
			bound[task] = true
		}
		kind := coreskills.Outcome
		if index < 2 {
			kind = coreskills.Correction
		}
		id := string(rune('a' + index))
		if err = r.RecordSkillEvidence(context.Background(), "evidence-"+id, runtime.SkillEvidenceReference{ID: id, ProjectID: "zero", TaskID: task, TurnID: "turn", ItemID: "item", Skill: "implementation", Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = r.SuggestSkillCandidate(context.Background(), "suggest", "candidate-1", "zero", "implementation", digest); err != nil {
		t.Fatal(err)
	}
	provider := &skillCodex{}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	request := executeAPICommand(t, r, "evolve", "skill.evolution.start", map[string]any{"candidate_id": "candidate-1", "approved": true, "budget": 12})
	dispatcher.Submit(request)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		candidate, readErr := r.SkillCandidate(context.Background(), "candidate-1")
		if readErr == nil && candidate.Status == runtime.SkillCandidateReady {
			if candidate.TurnsUsed != 2 || candidate.Evaluation == nil || !candidate.Evaluation.Activatable() || candidate.CandidateDigest == "" {
				t.Fatalf("candidate: %#v", candidate)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	candidate, _ := r.SkillCandidate(context.Background(), "candidate-1")
	t.Fatalf("skill evolution did not finish: %#v", candidate)
}

func TestSkillActivationPromotionAndRollbackAreScopedAndExplicit(t *testing.T) {
	data := t.TempDir()
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	store := coreskills.NewArtifactStore(filepath.Join(data, "skills"))
	baseline, _ := store.Put([]byte("---\nname: implementation\ndescription: baseline\n---\nbaseline"))
	candidateDigest, _ := store.Put([]byte("---\nname: implementation\ndescription: improved\n---\nimproved"))
	if err = store.ActivateProject("zero", "implementation", baseline); err != nil {
		t.Fatal(err)
	}
	evaluation := &coreskills.Evaluation{ConstraintsPassed: true, BaselineHoldout: .5, CandidateHoldout: .7}
	candidate := runtime.SkillCandidate{ID: "candidate-1", ProjectID: "zero", Skill: "implementation", Status: runtime.SkillCandidateReady, BaselineDigest: baseline, CandidateDigest: candidateDigest, Evaluation: evaluation}
	if err = r.SaveSkillCandidate(context.Background(), "seed", candidate); err != nil {
		t.Fatal(err)
	}
	dispatcher := newCodexDispatcher(context.Background(), r, nil, data)
	activate := executeAPICommand(t, r, "activate", "skill.candidate.activate", map[string]any{"candidate_id": "candidate-1", "confirmed": true})
	dispatcher.Submit(activate)
	waitSkillStatus(t, r, candidate.ID, runtime.SkillCandidateActive)
	if active, _ := store.ActiveProject("zero", "implementation"); active != candidateDigest {
		t.Fatalf("active digest = %s", active)
	}
	promote := executeAPICommand(t, r, "promote", "skill.candidate.promote_global", map[string]any{"candidate_id": "candidate-1", "confirmed": true})
	dispatcher.Submit(promote)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		current, _ := r.SkillCandidate(context.Background(), candidate.ID)
		if current.Status == runtime.SkillCandidateActive && current.GloballyPromoted {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	rollback := executeAPICommand(t, r, "rollback", "skill.candidate.rollback", map[string]any{"candidate_id": "candidate-1", "confirmed": true})
	dispatcher.Submit(rollback)
	waitSkillStatus(t, r, candidate.ID, runtime.SkillCandidateRolledBack)
	if active, _ := store.ActiveProject("zero", "implementation"); active != baseline {
		t.Fatalf("rollback digest = %s", active)
	}
}

func waitSkillStatus(t *testing.T, r *runtime.Runtime, id, status string) runtime.SkillCandidate {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		candidate, err := r.SkillCandidate(context.Background(), id)
		if err == nil && candidate.Status == status {
			return candidate
		}
		time.Sleep(10 * time.Millisecond)
	}
	candidate, _ := r.SkillCandidate(context.Background(), id)
	t.Fatalf("skill candidate status = %s, want %s", candidate.Status, status)
	return candidate
}
func (f *recordingCodex) StartThread(_ context.Context, workload codexbridge.Workload, root string, selection codexbridge.ModelSelection) (codexbridge.Thread, error) {
	f.mu.Lock()
	f.threadCalls++
	f.threadModel = selection
	f.mu.Unlock()
	return codexbridge.Thread{ID: "owned-thread", Cwd: root, Status: codexbridge.ThreadStatus{Type: "idle"}}, nil
}
func (f *recordingCodex) StartTurn(_ context.Context, _, _, _ string, _ codexbridge.Workload, selection codexbridge.ModelSelection, _ any) (codexbridge.StartedTurn, error) {
	f.mu.Lock()
	f.turnCalls++
	f.turnModel = selection
	f.mu.Unlock()
	return codexbridge.StartedTurn{ID: "turn-1"}, nil
}

func TestConfiguredExecutionModelAndReasoningReachCodex(t *testing.T) {
	data := t.TempDir()
	repo := filepath.Join(data, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	executeAPICommand(t, r, "project-model", "projects.add", map[string]any{"id": "zero", "name": "Zero", "path": repo})
	provider := &recordingCodex{}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	start := executeAPICommand(t, r, "start-model", "codex.thread.start", map[string]any{"project_id": "zero", "workload": "sol_coding", "model": "gpt-6-astra", "reasoning": "high"})
	dispatcher.Submit(start)
	waitCodexOperation(t, r, start.ID, runtime.CodexSucceeded)
	turn := executeAPICommand(t, r, "turn-model", "codex.turn.start", map[string]any{"thread_id": "owned-thread", "prompt": "fix it", "workload": "sol_coding", "project_id": "zero", "confirmed": true, "origin": "typed", "model": "gpt-6-astra", "reasoning": "high"})
	dispatcher.Submit(turn)
	waitCodexOperation(t, r, turn.ID, runtime.CodexSucceeded)
	provider.mu.Lock()
	defer provider.mu.Unlock()
	want := (codexbridge.ModelSelection{Model: "gpt-6-astra", Effort: "high"})
	if provider.threadModel != want || provider.turnModel != want {
		t.Fatalf("selection thread=%#v turn=%#v want=%#v", provider.threadModel, provider.turnModel, want)
	}
}

func TestCodexDispatcherAcquiresThreadStartOnlyOnce(t *testing.T) {
	data := t.TempDir()
	repo := filepath.Join(data, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	executeAPICommand(t, r, "project", "projects.add", map[string]any{"id": "zero", "name": "Zero", "path": repo})
	request := executeAPICommand(t, r, "start-thread", "codex.thread.start", map[string]any{"project_id": "zero", "workload": "sol_coding"})
	provider := &recordingCodex{}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	dispatcher.Submit(request)
	dispatcher.Submit(request)
	waitCodexOperation(t, r, request.ID, runtime.CodexSucceeded)
	provider.mu.Lock()
	calls := provider.threadCalls
	provider.mu.Unlock()
	if calls != 1 {
		t.Fatalf("thread/start calls = %d, want 1", calls)
	}
	bindings, err := r.CodexBindings(context.Background())
	canonicalRepo, _ := filepath.EvalSymlinks(repo)
	if err != nil || len(bindings) != 1 || bindings[0].ThreadID != "owned-thread" || bindings[0].Root != canonicalRepo {
		t.Fatalf("bindings: %#v %v", bindings, err)
	}
}

func TestCodexDispatcherMayClaimExactProjectIdleThreadButNotExternalActiveThread(t *testing.T) {
	data := t.TempDir()
	repo := filepath.Join(data, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	executeAPICommand(t, r, "project", "projects.add", map[string]any{"id": "zero", "name": "Zero", "path": repo})
	provider := &resumableCodex{thread: codexbridge.Thread{ID: "idle-thread", Cwd: repo, Status: codexbridge.ThreadStatus{Type: "idle"}}}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	request := executeAPICommand(t, r, "resume-idle", "codex.thread.start", map[string]any{"project_id": "zero", "workload": "sol_coding", "thread_id": "idle-thread"})
	dispatcher.Submit(request)
	waitCodexOperation(t, r, request.ID, runtime.CodexSucceeded)
	bindings, err := r.CodexBindings(context.Background())
	if err != nil || len(bindings) != 1 || bindings[0].ThreadID != "idle-thread" || provider.resumeCalls != 1 {
		t.Fatalf("idle claim: %#v calls=%d err=%v", bindings, provider.resumeCalls, err)
	}

	provider.thread = codexbridge.Thread{ID: "active-thread", Cwd: repo, Status: codexbridge.ThreadStatus{Type: "active"}}
	request = executeAPICommand(t, r, "resume-active", "codex.thread.start", map[string]any{"project_id": "zero", "workload": "sol_coding", "thread_id": "active-thread"})
	dispatcher.Submit(request)
	waitCodexOperation(t, r, request.ID, runtime.CodexFailed)
	if provider.resumeCalls != 1 {
		t.Fatalf("external active thread was resumed")
	}
}

func TestCodexDispatcherMakesZeroCallsBeforeConfirmationOrLunaIsolation(t *testing.T) {
	data := t.TempDir()
	r, err := runtime.Open(filepath.Join(data, "zero.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	provider := &recordingCodex{}
	dispatcher := newCodexDispatcher(context.Background(), r, provider, data)
	luna := executeAPICommand(t, r, "luna", "codex.thread.start", map[string]any{"workload": "luna_classifier"})
	dispatcher.Submit(luna)
	waitCodexOperation(t, r, luna.ID, runtime.CodexFailed)
	provider.mu.Lock()
	threadCalls, turnCalls := provider.threadCalls, provider.turnCalls
	provider.mu.Unlock()
	if threadCalls != 0 || turnCalls != 0 {
		t.Fatalf("model boundary called before gate: thread=%d turn=%d", threadCalls, turnCalls)
	}
}

func executeAPICommand(t *testing.T, r *runtime.Runtime, id, operation string, body any) runtime.Request {
	t.Helper()
	encoded, _ := json.Marshal(body)
	request := runtime.Request{ID: id, Op: operation, Body: encoded}
	if _, err := r.Execute(context.Background(), "owner", request); err != nil {
		t.Fatal(err)
	}
	return request
}

func waitCodexOperation(t *testing.T, r *runtime.Runtime, id, status string) runtime.CodexOperation {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		record, err := r.CodexOperation(context.Background(), id)
		if err == nil && record.Status == status {
			return record
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, _ := r.CodexOperation(context.Background(), id)
	t.Fatalf("operation %s status = %s, want %s: %s", id, record.Status, status, record.Error)
	return record
}
