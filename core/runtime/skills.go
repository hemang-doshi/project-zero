package runtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	coreskills "projectzero.local/zero/core/skills"
)

const (
	SkillCandidateSuggested           = "SUGGESTED"
	SkillCandidateRunRequested        = "RUN_REQUESTED"
	SkillCandidateRunning             = "RUNNING"
	SkillCandidateReady               = "READY"
	SkillCandidateActivationRequested = "ACTIVATION_REQUESTED"
	SkillCandidateActive              = "ACTIVE"
	SkillCandidateRejected            = "REJECTED"
	SkillCandidateRollbackRequested   = "ROLLBACK_REQUESTED"
	SkillCandidateRolledBack          = "ROLLED_BACK"
	SkillCandidatePromotionRequested  = "PROMOTION_REQUESTED"
	SkillCandidateFailed              = "FAILED"
)

type SkillEvidenceReference struct {
	ID        string                  `json:"id"`
	ProjectID string                  `json:"project_id"`
	TaskID    string                  `json:"task_id"`
	TurnID    string                  `json:"turn_id"`
	ItemID    string                  `json:"item_id"`
	Skill     string                  `json:"skill"`
	Kind      coreskills.EvidenceKind `json:"kind"`
	CreatedAt time.Time               `json:"created_at"`
}

type SkillCandidate struct {
	ID               string                 `json:"id"`
	ProjectID        string                 `json:"project_id"`
	Skill            string                 `json:"skill"`
	Status           string                 `json:"status"`
	EvidenceIDs      []string               `json:"evidence_ids"`
	BaselineDigest   string                 `json:"baseline_digest"`
	CandidateDigest  string                 `json:"candidate_digest,omitempty"`
	Budget           int                    `json:"budget,omitempty"`
	TurnsUsed        int                    `json:"turns_used,omitempty"`
	ThreadID         string                 `json:"thread_id,omitempty"`
	TurnID           string                 `json:"turn_id,omitempty"`
	Evaluation       *coreskills.Evaluation `json:"evaluation,omitempty"`
	Error            string                 `json:"error,omitempty"`
	GloballyPromoted bool                   `json:"globally_promoted,omitempty"`
	CreatedAt        time.Time              `json:"created_at"`
	UpdatedAt        time.Time              `json:"updated_at"`
}

func validSkillIdentity(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, char := range value {
		if !(char == '-' || char == '_' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9') {
			return false
		}
	}
	return true
}

func (r *Runtime) RecordSkillEvidence(ctx context.Context, eventID string, evidence SkillEvidenceReference) error {
	if eventID == "" || !validSkillIdentity(evidence.ID) || !validSkillIdentity(evidence.ProjectID) || !validSkillIdentity(evidence.Skill) || evidence.TaskID == "" || evidence.TurnID == "" || evidence.ItemID == "" || (evidence.Kind != coreskills.Correction && evidence.Kind != coreskills.Outcome) {
		return fmt.Errorf("VALIDATION: bounded skill evidence reference")
	}
	bindings, err := r.CodexBindings(ctx)
	if err != nil {
		return err
	}
	owned := false
	for _, binding := range bindings {
		if binding.ThreadID == evidence.TaskID && binding.ProjectID == evidence.ProjectID {
			owned = true
			break
		}
	}
	if !owned {
		return fmt.Errorf("AUTHORIZATION: skill evidence must reference a Zero-owned task")
	}
	if evidence.CreatedAt.IsZero() {
		evidence.CreatedAt = r.Now().UTC()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM entities WHERE kind='skill_evidence' AND key=?", evidence.ID).Scan(&exists); err != nil {
		return err
	}
	if exists != 0 {
		return fmt.Errorf("CONFLICT: skill evidence already exists")
	}
	if err = saveEntity(ctx, tx, eventID, "skill_evidence", evidence.ID, evidence, evidence.CreatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Runtime) skillEvidence(ctx context.Context, projectID, skill string) ([]SkillEvidenceReference, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT value FROM entities WHERE kind='skill_evidence'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := make([]SkillEvidenceReference, 0)
	for rows.Next() {
		var encoded []byte
		var record SkillEvidenceReference
		if err = rows.Scan(&encoded); err == nil {
			err = json.Unmarshal(encoded, &record)
		}
		if err != nil {
			return nil, err
		}
		if record.ProjectID == projectID && record.Skill == skill {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records, rows.Err()
}

func (r *Runtime) SkillEvidence(ctx context.Context, projectID, skill string) ([]SkillEvidenceReference, error) {
	return r.skillEvidence(ctx, projectID, skill)
}

func (r *Runtime) SuggestSkillCandidate(ctx context.Context, eventID, id, projectID, skill, baselineDigest string) (SkillCandidate, error) {
	if eventID == "" || !validSkillIdentity(id) || !validSkillIdentity(projectID) || !validSkillIdentity(skill) || len(baselineDigest) != 64 {
		return SkillCandidate{}, fmt.Errorf("VALIDATION: skill suggestion identity")
	}
	references, err := r.skillEvidence(ctx, projectID, skill)
	if err != nil {
		return SkillCandidate{}, err
	}
	evidence := make([]coreskills.Evidence, 0, len(references))
	ids := make([]string, 0, len(references))
	for _, reference := range references {
		evidence = append(evidence, coreskills.Evidence{ID: reference.ID, ProjectID: reference.ProjectID, TaskID: reference.TaskID, Skill: reference.Skill, Kind: reference.Kind})
		ids = append(ids, reference.ID)
	}
	if !coreskills.Eligible(evidence, projectID, skill) {
		return SkillCandidate{}, fmt.Errorf("CONFLICT: skill evidence threshold not met")
	}
	now := r.Now().UTC()
	candidate := SkillCandidate{ID: id, ProjectID: projectID, Skill: skill, Status: SkillCandidateSuggested, EvidenceIDs: ids, BaselineDigest: baselineDigest, CreatedAt: now, UpdatedAt: now}
	if err = r.SaveSkillCandidate(ctx, eventID, candidate); err != nil {
		return SkillCandidate{}, err
	}
	r.PublishChange("skill.candidate.changed", candidate)
	return candidate, nil
}

func (r *Runtime) SaveSkillCandidate(ctx context.Context, eventID string, candidate SkillCandidate) error {
	if eventID == "" || !validSkillIdentity(candidate.ID) || !validSkillIdentity(candidate.ProjectID) || !validSkillIdentity(candidate.Skill) || len(candidate.BaselineDigest) != 64 || candidate.Status == "" {
		return fmt.Errorf("VALIDATION: skill candidate")
	}
	now := r.Now().UTC()
	if candidate.CreatedAt.IsZero() {
		candidate.CreatedAt = now
	}
	candidate.UpdatedAt = now
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = saveEntity(ctx, tx, eventID, "skill_candidate", candidate.ID, candidate, now); err != nil {
		return err
	}
	return tx.Commit()
}

func readSkillCandidate(ctx context.Context, query interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (SkillCandidate, error) {
	var encoded []byte
	if err := query.QueryRowContext(ctx, "SELECT value FROM entities WHERE kind='skill_candidate' AND key=?", id).Scan(&encoded); err != nil {
		return SkillCandidate{}, err
	}
	var candidate SkillCandidate
	if err := json.Unmarshal(encoded, &candidate); err != nil {
		return candidate, err
	}
	return candidate, nil
}

func (r *Runtime) SkillCandidate(ctx context.Context, id string) (SkillCandidate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return readSkillCandidate(ctx, r.db, id)
}

func (r *Runtime) SkillCandidates(ctx context.Context) ([]SkillCandidate, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT value FROM entities WHERE kind='skill_candidate'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := make([]SkillCandidate, 0)
	for rows.Next() {
		var encoded []byte
		var candidate SkillCandidate
		if err = rows.Scan(&encoded); err == nil {
			err = json.Unmarshal(encoded, &candidate)
		}
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].UpdatedAt.After(candidates[j].UpdatedAt) })
	if len(candidates) > 100 {
		candidates = candidates[:100]
	}
	return candidates, rows.Err()
}

func (r *Runtime) skillAction(ctx context.Context, tx *sql.Tx, q Request, response *Response) error {
	var body struct {
		CandidateID string `json:"candidate_id"`
		Approved    bool   `json:"approved"`
		Confirmed   bool   `json:"confirmed"`
		Budget      int    `json:"budget"`
	}
	if err := json.Unmarshal(q.Body, &body); err != nil || body.CandidateID == "" {
		return fmt.Errorf("VALIDATION: skill candidate operation")
	}
	candidate, err := readSkillCandidate(ctx, tx, body.CandidateID)
	if err != nil {
		return fmt.Errorf("VALIDATION: skill candidate not found")
	}
	switch q.Op {
	case "skill.evolution.start":
		if !body.Approved || body.Budget < 1 || body.Budget > 12 {
			return fmt.Errorf("AUTHORIZATION: skill evolution requires explicit approval and a 1..12 turn budget")
		}
		if candidate.Status != SkillCandidateSuggested {
			return fmt.Errorf("CONFLICT: skill candidate cannot start")
		}
		rows, queryErr := tx.QueryContext(ctx, "SELECT value FROM entities WHERE kind='skill_candidate'")
		if queryErr != nil {
			return queryErr
		}
		for rows.Next() {
			var encoded []byte
			var other SkillCandidate
			if queryErr = rows.Scan(&encoded); queryErr == nil {
				queryErr = json.Unmarshal(encoded, &other)
			}
			if queryErr != nil {
				rows.Close()
				return queryErr
			}
			if other.ID != candidate.ID && (other.Status == SkillCandidateRunRequested || other.Status == SkillCandidateRunning) {
				rows.Close()
				return fmt.Errorf("CONFLICT: another skill evolution run is active")
			}
		}
		if queryErr = rows.Err(); queryErr != nil {
			rows.Close()
			return queryErr
		}
		rows.Close()
		candidate.Status, candidate.Budget = SkillCandidateRunRequested, body.Budget
		response.Status = "QUEUED"
	case "skill.candidate.reject":
		if candidate.Status != SkillCandidateSuggested && candidate.Status != SkillCandidateReady {
			return fmt.Errorf("CONFLICT: skill candidate cannot be rejected")
		}
		candidate.Status = SkillCandidateRejected
	case "skill.candidate.activate":
		if !body.Confirmed || candidate.Status != SkillCandidateReady || candidate.Evaluation == nil || !candidate.Evaluation.Activatable() {
			return fmt.Errorf("AUTHORIZATION: activation requires confirmation and a passing candidate")
		}
		candidate.Status, response.Status = SkillCandidateActivationRequested, "QUEUED"
	case "skill.candidate.rollback":
		if !body.Confirmed || candidate.Status != SkillCandidateActive {
			return fmt.Errorf("AUTHORIZATION: rollback requires confirmation of an active candidate")
		}
		candidate.Status, response.Status = SkillCandidateRollbackRequested, "QUEUED"
	case "skill.candidate.promote_global":
		if !body.Confirmed || candidate.Status != SkillCandidateActive {
			return fmt.Errorf("AUTHORIZATION: global promotion requires separate confirmation")
		}
		candidate.Status, response.Status = SkillCandidatePromotionRequested, "QUEUED"
	default:
		return fmt.Errorf("VALIDATION: unsupported skill operation")
	}
	candidate.UpdatedAt = r.Now().UTC()
	response.Data = candidate
	return saveEntity(ctx, tx, q.ID+":candidate", "skill_candidate", candidate.ID, candidate, candidate.UpdatedAt)
}

func (r *Runtime) AcquireSkillRun(ctx context.Context, id string) (SkillCandidate, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return SkillCandidate{}, false, err
	}
	defer tx.Rollback()
	candidate, err := readSkillCandidate(ctx, tx, id)
	if err != nil || candidate.Status != SkillCandidateRunRequested {
		return candidate, false, err
	}
	candidate.Status, candidate.UpdatedAt = SkillCandidateRunning, r.Now().UTC()
	if err = saveEntity(ctx, tx, id+":run:acquired", "skill_candidate", id, candidate, candidate.UpdatedAt); err != nil {
		return candidate, false, err
	}
	if err = tx.Commit(); err != nil {
		return candidate, false, err
	}
	r.PublishChange("skill.candidate.changed", candidate)
	return candidate, true, nil
}

func (r *Runtime) SetSkillRunBoundary(ctx context.Context, id, threadID, turnID string, turnsUsed int) error {
	if threadID == "" || turnID == "" || turnsUsed < 1 || turnsUsed > 12 {
		return fmt.Errorf("VALIDATION: skill run boundary")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	candidate, err := readSkillCandidate(ctx, tx, id)
	if err != nil || candidate.Status != SkillCandidateRunning || turnsUsed > candidate.Budget {
		return fmt.Errorf("CONFLICT: skill run is not active within budget")
	}
	candidate.ThreadID, candidate.TurnID, candidate.TurnsUsed, candidate.UpdatedAt = threadID, turnID, turnsUsed, r.Now().UTC()
	if err = saveEntity(ctx, tx, fmt.Sprintf("%s:run:turn:%d", id, turnsUsed), "skill_candidate", id, candidate, candidate.UpdatedAt); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.PublishChange("skill.candidate.changed", candidate)
	return nil
}

func (r *Runtime) CompleteSkillRun(ctx context.Context, id, status, digest string, evaluation *coreskills.Evaluation, message string) error {
	if status != SkillCandidateReady && status != SkillCandidateRejected && status != SkillCandidateFailed {
		return fmt.Errorf("VALIDATION: terminal skill run status")
	}
	if status == SkillCandidateReady && (len(digest) != 64 || evaluation == nil || !evaluation.Activatable()) {
		return fmt.Errorf("VALIDATION: ready skill candidate must pass the gate")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	candidate, err := readSkillCandidate(ctx, tx, id)
	if err != nil || candidate.Status != SkillCandidateRunning {
		return fmt.Errorf("CONFLICT: skill run is not active")
	}
	if len(message) > 512 {
		message = message[:512]
	}
	candidate.Status, candidate.CandidateDigest, candidate.Evaluation, candidate.Error, candidate.UpdatedAt = status, digest, evaluation, message, r.Now().UTC()
	if err = saveEntity(ctx, tx, id+":run:complete:"+status, "skill_candidate", id, candidate, candidate.UpdatedAt); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.PublishChange("skill.candidate.changed", candidate)
	return nil
}

func (r *Runtime) AcquireSkillMutation(ctx context.Context, eventID, id, operation string) (SkillCandidate, bool, error) {
	expected := map[string]string{
		"skill.candidate.activate":       SkillCandidateActivationRequested,
		"skill.candidate.rollback":       SkillCandidateRollbackRequested,
		"skill.candidate.promote_global": SkillCandidatePromotionRequested,
	}[operation]
	if expected == "" || eventID == "" {
		return SkillCandidate{}, false, fmt.Errorf("VALIDATION: skill mutation")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return SkillCandidate{}, false, err
	}
	defer tx.Rollback()
	candidate, err := readSkillCandidate(ctx, tx, id)
	if err != nil || candidate.Status != expected {
		return candidate, false, err
	}
	candidate.Status, candidate.UpdatedAt = strings.TrimSuffix(expected, "_REQUESTED")+"_IN_PROGRESS", r.Now().UTC()
	if err = saveEntity(ctx, tx, eventID+":acquired", "skill_candidate", id, candidate, candidate.UpdatedAt); err != nil {
		return candidate, false, err
	}
	if err = tx.Commit(); err != nil {
		return candidate, false, err
	}
	r.PublishChange("skill.candidate.changed", candidate)
	return candidate, true, nil
}

func (r *Runtime) CompleteSkillMutation(ctx context.Context, eventID, id, operation, message string) error {
	want, final := map[string]string{
		"skill.candidate.activate":       "ACTIVATION_IN_PROGRESS",
		"skill.candidate.rollback":       "ROLLBACK_IN_PROGRESS",
		"skill.candidate.promote_global": "PROMOTION_IN_PROGRESS",
	}[operation], map[string]string{
		"skill.candidate.activate":       SkillCandidateActive,
		"skill.candidate.rollback":       SkillCandidateRolledBack,
		"skill.candidate.promote_global": SkillCandidateActive,
	}[operation]
	if want == "" || eventID == "" {
		return fmt.Errorf("VALIDATION: skill mutation completion")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	candidate, err := readSkillCandidate(ctx, tx, id)
	if err != nil || candidate.Status != want {
		return fmt.Errorf("CONFLICT: skill mutation is not active")
	}
	if len(message) > 512 {
		message = message[:512]
	}
	if message != "" {
		final = SkillCandidateFailed
	}
	candidate.Status, candidate.Error, candidate.UpdatedAt = final, message, r.Now().UTC()
	if operation == "skill.candidate.promote_global" && message == "" {
		candidate.GloballyPromoted = true
	}
	if err = saveEntity(ctx, tx, eventID+":complete", "skill_candidate", id, candidate, candidate.UpdatedAt); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.PublishChange("skill.candidate.changed", candidate)
	return nil
}

func (r *Runtime) RecoverInterruptedSkillWork(ctx context.Context) (int, error) {
	interrupted := map[string]bool{
		SkillCandidateRunRequested: true, SkillCandidateRunning: true,
		SkillCandidateActivationRequested: true, "ACTIVATION_IN_PROGRESS": true,
		SkillCandidateRollbackRequested: true, "ROLLBACK_IN_PROGRESS": true,
		SkillCandidatePromotionRequested: true, "PROMOTION_IN_PROGRESS": true,
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT value FROM entities WHERE kind='skill_candidate'")
	if err != nil {
		return 0, err
	}
	var candidates []SkillCandidate
	for rows.Next() {
		var encoded []byte
		var candidate SkillCandidate
		if err = rows.Scan(&encoded); err == nil {
			err = json.Unmarshal(encoded, &candidate)
		}
		if err != nil {
			rows.Close()
			return 0, err
		}
		if interrupted[candidate.Status] {
			candidates = append(candidates, candidate)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	now := r.Now().UTC()
	for index := range candidates {
		candidates[index].Status = SkillCandidateFailed
		candidates[index].Error = "Interrupted by runtime restart; no automatic retry was attempted. Inspect artifact lineage before starting a new candidate."
		candidates[index].UpdatedAt = now
		eventID := fmt.Sprintf("%s:recovery:%d", candidates[index].ID, now.UnixNano())
		if err = saveEntity(ctx, tx, eventID, "skill_candidate", candidates[index].ID, candidates[index], now); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	for _, candidate := range candidates {
		r.PublishChange("skill.candidate.changed", candidate)
	}
	return len(candidates), nil
}
