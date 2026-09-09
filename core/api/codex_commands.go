package api

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"projectzero.local/zero/core/runtime"
	coreskills "projectzero.local/zero/core/skills"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type codexDispatcher struct {
	ctx         context.Context
	runtime     *runtime.Runtime
	provider    CodexProvider
	privateRoot string
	skillsRoot  string
	// Fail closed until the adversarial isolation gate is implemented and
	// passes against the pinned App Server.
	lunaEnabled bool
}

func newCodexDispatcher(ctx context.Context, r *runtime.Runtime, provider CodexProvider, dataDirectory string) *codexDispatcher {
	d := &codexDispatcher{ctx: ctx, runtime: r, provider: provider, privateRoot: filepath.Join(dataDirectory, "codex", "luna-empty"), skillsRoot: filepath.Join(dataDirectory, "skills")}
	_, _ = r.RecoverInterruptedSkillWork(ctx)
	if provider != nil {
		_ = r.ExpirePendingCodexApprovals(ctx, "Codex App Server restarted")
		provider.SetApprovalHandlers(func(value codexbridge.PendingApproval) {
			approval := runtime.CodexApproval{ID: value.ID, Method: value.Method, ThreadID: value.ThreadID, TurnID: value.TurnID, ItemID: value.ItemID, Summary: value.Summary, Status: runtime.CodexApprovalPending, CreatedAt: value.CreatedAt}
			if err := r.CreateCodexApproval(context.Background(), approval); err != nil {
				_ = provider.RespondApproval(value.ID, "deny")
			}
		}, func(_ []string) {
			_ = r.ExpirePendingCodexApprovals(context.Background(), "Codex App Server request expired")
		})
		if bindings, err := r.CodexBindings(ctx); err == nil {
			for _, binding := range bindings {
				_ = provider.ClaimOwned(binding.ThreadID, binding.Root)
			}
		}
	}
	return d
}

func (d *codexDispatcher) Submit(request runtime.Request) {
	if d == nil || (d.provider == nil && !strings.HasPrefix(request.Op, "skill.candidate.")) {
		return
	}
	if request.Op == "skill.evolution.start" {
		go d.dispatchSkill(request)
	} else if strings.HasPrefix(request.Op, "skill.candidate.") {
		go d.dispatchSkillMutation(request)
	} else {
		go d.dispatch(request)
	}
}

func (d *codexDispatcher) dispatchSkillMutation(request runtime.Request) {
	var body struct {
		CandidateID string `json:"candidate_id"`
	}
	if json.Unmarshal(request.Body, &body) != nil || body.CandidateID == "" {
		return
	}
	candidate, acquired, err := d.runtime.AcquireSkillMutation(d.ctx, request.ID, body.CandidateID, request.Op)
	if err != nil || !acquired {
		return
	}
	store := coreskills.NewArtifactStore(d.skillsRoot)
	switch request.Op {
	case "skill.candidate.activate":
		err = store.ActivateProject(candidate.ProjectID, candidate.Skill, candidate.CandidateDigest)
	case "skill.candidate.rollback":
		err = store.RollbackProject(candidate.ProjectID, candidate.Skill)
	case "skill.candidate.promote_global":
		err = store.ActivateGlobal(candidate.Skill, candidate.CandidateDigest)
	default:
		err = fmt.Errorf("unsupported skill mutation")
	}
	message := ""
	if err != nil {
		message = err.Error()
	}
	_ = d.runtime.CompleteSkillMutation(context.Background(), request.ID, candidate.ID, request.Op, message)
}

func (d *codexDispatcher) dispatchSkill(request runtime.Request) {
	var body struct {
		CandidateID string `json:"candidate_id"`
	}
	if json.Unmarshal(request.Body, &body) != nil || body.CandidateID == "" {
		return
	}
	candidate, acquired, err := d.runtime.AcquireSkillRun(d.ctx, body.CandidateID)
	if err != nil || !acquired {
		return
	}
	fail := func(message string) {
		_ = d.runtime.CompleteSkillRun(context.Background(), candidate.ID, runtime.SkillCandidateFailed, "", nil, message)
	}
	if !d.provider.Snapshot().Running {
		fail("Codex App Server unavailable")
		return
	}
	root, err := d.projectRoot(candidate.ProjectID)
	if err != nil {
		fail(err.Error())
		return
	}
	store := coreskills.NewArtifactStore(d.skillsRoot)
	baseline, err := store.Get(candidate.BaselineDigest)
	if err != nil || len(baseline) > 32*1024 {
		fail("bounded baseline skill artifact unavailable")
		return
	}
	references, err := d.runtime.SkillEvidence(d.ctx, candidate.ProjectID, candidate.Skill)
	if err != nil {
		fail(err.Error())
		return
	}
	evidence, err := d.skillEvidencePayload(references, candidate.EvidenceIDs)
	if err != nil {
		fail(err.Error())
		return
	}
	thread, err := d.provider.StartThread(d.ctx, codexbridge.SolCoding, root, codexbridge.ModelSelection{})
	if err != nil {
		fail(err.Error())
		return
	}
	if err = d.runtime.BindCodexThread(context.Background(), request.ID+":skill-binding", runtime.CodexBinding{ThreadID: thread.ID, ProjectID: candidate.ProjectID, Root: root, Workload: string(codexbridge.SolCoding)}); err != nil {
		fail(err.Error())
		return
	}
	dataset := coreskills.Split(evidence, 1)
	prompt, _ := json.Marshal(map[string]any{"instruction": "Produce an improved SKILL.md only. Preserve the YAML name, remain project-scoped, and address the bounded train and validation evidence. Do not use the holdout evidence.", "baseline": string(baseline), "train": dataset.Train, "validation": dataset.Validation})
	turn, err := d.provider.StartTurn(d.ctx, thread.ID, string(prompt), request.ID+":generate", codexbridge.SolCoding, codexbridge.ModelSelection{}, skillCandidateSchema())
	if err != nil {
		fail(err.Error())
		return
	}
	if err = d.runtime.SetSkillRunBoundary(context.Background(), candidate.ID, thread.ID, turn.ID, 1); err != nil {
		fail(err.Error())
		return
	}
	generated, err := d.waitForStructuredAgentMessage(thread.ID, turn.ID)
	if err != nil {
		fail(err.Error())
		return
	}
	var generation struct {
		Candidate string `json:"candidate"`
	}
	if json.Unmarshal([]byte(generated), &generation) != nil || generation.Candidate == "" {
		fail("Codex returned an invalid bounded skill candidate")
		return
	}
	constraints := coreskills.ValidateCandidate(string(baseline), generation.Candidate, 64*1024, .50)
	constraintsPassed := true
	for _, result := range constraints {
		constraintsPassed = constraintsPassed && result.Passed
	}
	if candidate.Budget < 2 {
		fail("approved turn budget was exhausted before holdout evaluation")
		return
	}
	evaluationPrompt, _ := json.Marshal(map[string]any{"instruction": "Evaluate baseline and candidate against each bounded holdout record. Return aggregate scores from 0 to 1 and the count of critical regressions. Do not propose another candidate or use tools.", "baseline": string(baseline), "candidate": generation.Candidate, "holdout": dataset.Holdout})
	evaluationTurn, err := d.provider.StartTurn(d.ctx, thread.ID, string(evaluationPrompt), request.ID+":evaluate", codexbridge.SolCoding, codexbridge.ModelSelection{}, skillEvaluationSchema())
	if err != nil {
		fail(err.Error())
		return
	}
	if err = d.runtime.SetSkillRunBoundary(context.Background(), candidate.ID, thread.ID, evaluationTurn.ID, 2); err != nil {
		fail(err.Error())
		return
	}
	evaluated, err := d.waitForStructuredAgentMessage(thread.ID, evaluationTurn.ID)
	if err != nil {
		fail(err.Error())
		return
	}
	evaluation := coreskills.Evaluation{ConstraintsPassed: constraintsPassed}
	if json.Unmarshal([]byte(evaluated), &evaluation) != nil {
		fail("Codex returned an invalid skill evaluation")
		return
	}
	evaluation.ConstraintsPassed = constraintsPassed
	digest, err := store.Put([]byte(generation.Candidate))
	if err != nil {
		fail(err.Error())
		return
	}
	status := runtime.SkillCandidateRejected
	if evaluation.Activatable() {
		status = runtime.SkillCandidateReady
	}
	if err = d.runtime.CompleteSkillRun(context.Background(), candidate.ID, status, digest, &evaluation, ""); err != nil {
		return
	}
}

func (d *codexDispatcher) projectRoot(projectID string) (string, error) {
	projects, err := d.runtime.Projects(d.ctx)
	if err != nil {
		return "", err
	}
	for _, project := range projects {
		if project.ID == projectID && !project.Removed {
			return project.Path, nil
		}
	}
	return "", fmt.Errorf("registered project required")
}

func (d *codexDispatcher) skillEvidencePayload(references []runtime.SkillEvidenceReference, selected []string) ([]coreskills.Evidence, error) {
	wanted := make(map[string]bool, len(selected))
	for _, id := range selected {
		wanted[id] = true
	}
	result := make([]coreskills.Evidence, 0, len(selected))
	for _, reference := range references {
		if !wanted[reference.ID] {
			continue
		}
		content, err := d.findItem(reference.TaskID, reference.TurnID, reference.ItemID)
		if err != nil {
			return nil, err
		}
		if content == "" {
			return nil, fmt.Errorf("skill evidence item %s is unavailable", reference.ID)
		}
		if len(content) > 4096 {
			content = content[:4096]
		}
		result = append(result, coreskills.Evidence{ID: reference.ID, ProjectID: reference.ProjectID, TaskID: reference.TaskID, Skill: reference.Skill, Kind: reference.Kind, Input: content})
	}
	if len(result) != len(selected) {
		return nil, fmt.Errorf("skill evidence references changed")
	}
	return result, nil
}

func (d *codexDispatcher) findItem(threadID, turnID, itemID string) (string, error) {
	cursor := ""
	seen := map[string]bool{}
	for pageNumber := 0; pageNumber < 32; pageNumber++ {
		page, err := d.provider.ListItems(d.ctx, threadID, turnID, cursor)
		if err != nil {
			return "", err
		}
		for _, item := range page.Data {
			var identity struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(item.Item, &identity)
			if identity.ID == itemID {
				return string(item.Item), nil
			}
		}
		if page.NextCursor == "" {
			return "", nil
		}
		if seen[page.NextCursor] {
			return "", fmt.Errorf("Codex item pagination repeated a cursor")
		}
		seen[page.NextCursor] = true
		cursor = page.NextCursor
	}
	return "", fmt.Errorf("Codex item pagination exceeded the bounded scan")
}

func (d *codexDispatcher) turnStatus(threadID, turnID string) (string, error) {
	cursor := ""
	seen := map[string]bool{}
	for pageNumber := 0; pageNumber < 32; pageNumber++ {
		page, err := d.provider.ListTurns(d.ctx, threadID, cursor)
		if err != nil {
			return "", err
		}
		for _, raw := range page.Data {
			var turn struct{ ID, Status string }
			if json.Unmarshal(raw, &turn) == nil && turn.ID == turnID {
				return turn.Status, nil
			}
		}
		if page.NextCursor == "" {
			return "", nil
		}
		if seen[page.NextCursor] {
			return "", fmt.Errorf("Codex turn pagination repeated a cursor")
		}
		seen[page.NextCursor] = true
		cursor = page.NextCursor
	}
	return "", fmt.Errorf("Codex turn pagination exceeded the bounded scan")
}

func (d *codexDispatcher) waitForStructuredAgentMessage(threadID, turnID string) (string, error) {
	deadline := time.NewTimer(5 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-d.ctx.Done():
			return "", d.ctx.Err()
		case <-deadline.C:
			return "", fmt.Errorf("Codex skill turn timed out without automatic retry")
		case <-ticker.C:
			status, err := d.turnStatus(threadID, turnID)
			if err != nil {
				return "", err
			}
			if status == "failed" || status == "interrupted" || status == "cancelled" {
				return "", fmt.Errorf("Codex skill turn ended with %s", status)
			}
			if status != "completed" {
				continue
			}
			cursor := ""
			seen := map[string]bool{}
			for pageNumber := 0; pageNumber < 32; pageNumber++ {
				items, listErr := d.provider.ListItems(d.ctx, threadID, turnID, cursor)
				if listErr != nil {
					return "", listErr
				}
				for index := len(items.Data) - 1; index >= 0; index-- {
					var item struct{ Type, Text string }
					if json.Unmarshal(items.Data[index].Item, &item) == nil && item.Type == "agentMessage" && strings.TrimSpace(item.Text) != "" {
						return strings.TrimSpace(item.Text), nil
					}
				}
				if items.NextCursor == "" {
					break
				}
				if seen[items.NextCursor] {
					return "", fmt.Errorf("Codex item pagination repeated a cursor")
				}
				seen[items.NextCursor] = true
				cursor = items.NextCursor
			}
			return "", fmt.Errorf("Codex skill turn completed without structured output")
		}
	}
}

func skillCandidateSchema() map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "required": []string{"candidate"}, "properties": map[string]any{"candidate": map[string]any{"type": "string", "maxLength": 65536}}}
}

func skillEvaluationSchema() map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "required": []string{"baseline_holdout", "candidate_holdout", "critical_regressions"}, "properties": map[string]any{"baseline_holdout": map[string]any{"type": "number", "minimum": 0, "maximum": 1}, "candidate_holdout": map[string]any{"type": "number", "minimum": 0, "maximum": 1}, "critical_regressions": map[string]any{"type": "integer", "minimum": 0}}}
}

func (d *codexDispatcher) dispatch(request runtime.Request) {
	record, acquired, err := d.runtime.AcquireCodexOperation(d.ctx, request.ID)
	if err != nil || !acquired {
		return
	}
	if !d.provider.Snapshot().Running {
		_ = d.runtime.CompleteCodexOperation(context.Background(), record.ID, runtime.CodexFailed, nil, "Codex App Server unavailable")
		return
	}
	var result any
	sent := false
	switch record.Operation {
	case "codex.thread.start":
		result, sent, err = d.startThread(record)
	case "codex.turn.start":
		result, sent, err = d.startTurn(record)
	case "codex.turn.steer":
		result, sent, err = d.steer(record)
	case "codex.turn.interrupt":
		result, sent, err = d.interrupt(record)
	case "codex.approval.respond":
		result, sent, err = d.respondApproval(record)
	default:
		err = fmt.Errorf("Codex operation is not implemented")
	}
	status := runtime.CodexSucceeded
	message := ""
	if err != nil {
		status = runtime.CodexFailed
		if sent {
			status = runtime.CodexUncertain
		}
		message = err.Error()
	}
	encoded, _ := json.Marshal(result)
	_ = d.runtime.CompleteCodexOperation(context.Background(), record.ID, status, encoded, message)
}

func (d *codexDispatcher) respondApproval(record runtime.CodexOperation) (any, bool, error) {
	var body struct {
		ApprovalID string `json:"approval_id"`
		Decision   string `json:"decision"`
	}
	if err := json.Unmarshal(record.Payload, &body); err != nil {
		return nil, false, err
	}
	approval, err := d.runtime.CodexApproval(d.ctx, body.ApprovalID)
	if err != nil || approval.Status != runtime.CodexApprovalPending {
		return nil, false, fmt.Errorf("Codex approval is no longer pending")
	}
	if body.Decision != "approve" && body.Decision != "deny" {
		return nil, false, fmt.Errorf("Codex approval decision must be approve or deny")
	}
	if err = d.provider.RespondApproval(body.ApprovalID, body.Decision); err != nil {
		return nil, true, err
	}
	status := runtime.CodexApprovalDenied
	if body.Decision == "approve" {
		status = runtime.CodexApprovalApproved
	}
	if err = d.runtime.ResolveCodexApproval(context.Background(), body.ApprovalID, status); err != nil {
		return nil, true, err
	}
	return map[string]string{"approval_id": body.ApprovalID, "decision": body.Decision}, true, nil
}

func (d *codexDispatcher) startThread(record runtime.CodexOperation) (any, bool, error) {
	var body struct {
		ProjectID string `json:"project_id"`
		Workload  string `json:"workload"`
		ThreadID  string `json:"thread_id"`
		Model     string `json:"model"`
		Reasoning string `json:"reasoning"`
	}
	if err := json.Unmarshal(record.Payload, &body); err != nil {
		return nil, false, err
	}
	workload, root, err := d.resolveBoundary(body.Workload, body.ProjectID)
	if err != nil {
		return nil, false, err
	}
	selection := codexbridge.ModelSelection{Model: body.Model, Effort: body.Reasoning}
	if body.ThreadID != "" {
		binding, ok := d.binding(body.ThreadID)
		if ok {
			if canonicalProjectPath(binding.Root) != canonicalProjectPath(root) || binding.Workload != body.Workload {
				return nil, false, fmt.Errorf("Codex thread binding mismatch")
			}
			if selection.Model == "" && selection.Effort == "" {
				selection = codexbridge.ModelSelection{Model: binding.Model, Effort: binding.Reasoning}
			}
		} else {
			thread, readErr := d.provider.ReadThread(d.ctx, body.ThreadID)
			if readErr != nil {
				return nil, false, readErr
			}
			if thread.Status.Type != "idle" || canonicalProjectPath(thread.Cwd) != canonicalProjectPath(root) {
				return nil, false, fmt.Errorf("externally active or mismatched Codex thread is read-only")
			}
		}
		thread, callErr := d.provider.ResumeThread(d.ctx, body.ThreadID, workload, root, selection)
		if callErr != nil {
			return map[string]string{"thread_id": body.ThreadID}, true, callErr
		}
		binding = runtime.CodexBinding{ThreadID: thread.ID, ProjectID: body.ProjectID, Root: root, Workload: body.Workload, Model: selection.Model, Reasoning: selection.Effort}
		if err = d.runtime.BindCodexThread(context.Background(), record.ID+":binding", binding); err != nil {
			return map[string]string{"thread_id": thread.ID}, true, err
		}
		return map[string]string{"thread_id": thread.ID}, true, nil
	}
	thread, callErr := d.provider.StartThread(d.ctx, workload, root, selection)
	if callErr != nil {
		return nil, true, callErr
	}
	binding := runtime.CodexBinding{ThreadID: thread.ID, ProjectID: body.ProjectID, Root: root, Workload: body.Workload, Model: selection.Model, Reasoning: selection.Effort}
	if err = d.runtime.BindCodexThread(context.Background(), record.ID+":binding", binding); err != nil {
		return nil, true, err
	}
	return map[string]string{"thread_id": thread.ID}, true, nil
}

func (d *codexDispatcher) startTurn(record runtime.CodexOperation) (any, bool, error) {
	var body struct {
		ThreadID  string `json:"thread_id"`
		Prompt    string `json:"prompt"`
		Workload  string `json:"workload"`
		Confirmed bool   `json:"confirmed"`
		Origin    string `json:"origin"`
		Model     string `json:"model"`
		Reasoning string `json:"reasoning"`
	}
	if err := json.Unmarshal(record.Payload, &body); err != nil {
		return nil, false, err
	}
	binding, ok := d.binding(body.ThreadID)
	if !ok || binding.Workload != body.Workload {
		return nil, false, fmt.Errorf("Codex thread is not owned by Zero")
	}
	workload := codexbridge.Workload(body.Workload)
	if workload == codexbridge.LunaClassifier && !d.lunaEnabled {
		return nil, false, fmt.Errorf("Luna routing unavailable until isolation verification passes")
	}
	if workload == codexbridge.SolCoding && (!body.Confirmed || body.Origin == "voice") {
		return nil, false, fmt.Errorf("Sol coding proposal requires editable typed confirmation")
	}
	var schema any
	if workload == codexbridge.LunaClassifier {
		schema = codexbridge.RouteDecisionSchema()
	}
	selection := codexbridge.ModelSelection{Model: body.Model, Effort: body.Reasoning}
	if selection.Model == "" && selection.Effort == "" {
		selection = codexbridge.ModelSelection{Model: binding.Model, Effort: binding.Reasoning}
	}
	turn, err := d.provider.StartTurn(d.ctx, body.ThreadID, body.Prompt, record.ID, workload, selection, schema)
	return map[string]string{"thread_id": body.ThreadID, "turn_id": turn.ID}, true, err
}

func (d *codexDispatcher) steer(record runtime.CodexOperation) (any, bool, error) {
	var body struct {
		ThreadID string `json:"thread_id"`
		TurnID   string `json:"turn_id"`
		Prompt   string `json:"prompt"`
	}
	if err := json.Unmarshal(record.Payload, &body); err != nil {
		return nil, false, err
	}
	if _, ok := d.binding(body.ThreadID); !ok {
		return nil, false, fmt.Errorf("Codex thread is not owned by Zero")
	}
	err := d.provider.SteerTurn(d.ctx, body.ThreadID, body.TurnID, body.Prompt, record.ID)
	return map[string]string{"thread_id": body.ThreadID, "turn_id": body.TurnID}, true, err
}

func (d *codexDispatcher) interrupt(record runtime.CodexOperation) (any, bool, error) {
	var body struct {
		ThreadID string `json:"thread_id"`
		TurnID   string `json:"turn_id"`
	}
	if err := json.Unmarshal(record.Payload, &body); err != nil {
		return nil, false, err
	}
	if _, ok := d.binding(body.ThreadID); !ok {
		return nil, false, fmt.Errorf("Codex thread is not owned by Zero")
	}
	err := d.provider.InterruptTurn(d.ctx, body.ThreadID, body.TurnID)
	return map[string]string{"thread_id": body.ThreadID, "turn_id": body.TurnID}, true, err
}

func (d *codexDispatcher) resolveBoundary(workloadName, projectID string) (codexbridge.Workload, string, error) {
	workload := codexbridge.Workload(workloadName)
	if workload == codexbridge.LunaClassifier {
		if !d.lunaEnabled {
			return "", "", fmt.Errorf("Luna routing unavailable until isolation verification passes")
		}
		if err := os.MkdirAll(d.privateRoot, 0700); err != nil {
			return "", "", err
		}
		entries, err := os.ReadDir(d.privateRoot)
		if err != nil || len(entries) != 0 {
			return "", "", fmt.Errorf("Luna private working directory is not empty")
		}
		return workload, d.privateRoot, nil
	}
	if workload != codexbridge.SolCoding || projectID == "" {
		return "", "", fmt.Errorf("registered project and supported workload required")
	}
	projects, err := d.runtime.Projects(d.ctx)
	if err != nil {
		return "", "", err
	}
	for _, project := range projects {
		if project.ID == projectID && !project.Removed {
			return workload, project.Path, nil
		}
	}
	return "", "", fmt.Errorf("registered project required")
}

func (d *codexDispatcher) binding(threadID string) (runtime.CodexBinding, bool) {
	bindings, err := d.runtime.CodexBindings(d.ctx)
	if err != nil {
		return runtime.CodexBinding{}, false
	}
	for _, binding := range bindings {
		if binding.ThreadID == threadID {
			return binding, true
		}
	}
	return runtime.CodexBinding{}, false
}
