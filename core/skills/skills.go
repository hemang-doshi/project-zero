// Package skills implements Project Zero's bounded Phase-1 skill evolution
// contract. Its dataset, parsing, constraint, fitness-gate, and immutable
// lineage semantics are adapted from NousResearch/hermes-agent-self-evolution
// commit 0a929e3aa20e15cf04dc7c28492a7d41a5139125. No Hermes runtime, provider,
// SessionDB, monitoring, messaging, DSPy, or OpenAI SDK code is included.
package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
)

type EvidenceKind string

const (
	Correction EvidenceKind = "correction"
	Outcome    EvidenceKind = "outcome"
)

type Evidence struct {
	ID        string       `json:"id"`
	ProjectID string       `json:"project_id"`
	TaskID    string       `json:"task_id"`
	Skill     string       `json:"skill"`
	Kind      EvidenceKind `json:"kind"`
	Input     string       `json:"input,omitempty"`
	Rubric    string       `json:"rubric,omitempty"`
}

func Eligible(records []Evidence, projectID, skill string) bool {
	ids := map[string]bool{}
	corrections, count := 0, 0
	for _, record := range records {
		if record.ProjectID != projectID || record.Skill != skill {
			continue
		}
		count++
		ids[record.TaskID] = true
		if record.Kind == Correction {
			corrections++
		}
	}
	return count >= 5 && len(ids) >= 3 && corrections >= 2
}

type Dataset struct {
	Train      []Evidence `json:"train"`
	Validation []Evidence `json:"validation"`
	Holdout    []Evidence `json:"holdout"`
}

func Split(records []Evidence, seed int64) Dataset {
	shuffled := append([]Evidence(nil), records...)
	rand.New(rand.NewSource(seed)).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	if len(shuffled) < 3 {
		return Dataset{Train: shuffled}
	}
	train := max(1, len(shuffled)/2)
	validation := max(1, len(shuffled)/4)
	if train+validation >= len(shuffled) {
		validation = 1
		train = len(shuffled) - 2
	}
	return Dataset{Train: shuffled[:train], Validation: shuffled[train : train+validation], Holdout: shuffled[train+validation:]}
}

type ParsedSkill struct {
	Name, Description, Frontmatter, Body string
}

func ParseSkill(text string) (ParsedSkill, error) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "---\n") {
		return ParsedSkill{}, fmt.Errorf("skill missing YAML frontmatter")
	}
	parts := strings.SplitN(trimmed, "---", 3)
	if len(parts) != 3 {
		return ParsedSkill{}, fmt.Errorf("skill frontmatter is not closed")
	}
	parsed := ParsedSkill{Frontmatter: strings.TrimSpace(parts[1]), Body: strings.TrimSpace(parts[2])}
	for _, line := range strings.Split(parsed.Frontmatter, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), ":")
		if !found {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), "'\"")
		switch key {
		case "name":
			parsed.Name = value
		case "description":
			parsed.Description = value
		}
	}
	if parsed.Name == "" || parsed.Description == "" || parsed.Body == "" {
		return ParsedSkill{}, fmt.Errorf("skill requires name, description, and Markdown body")
	}
	return parsed, nil
}

type ConstraintResult struct {
	Name, Message string
	Passed        bool
}

func ValidateCandidate(baseline, candidate string, maxBytes int, maxGrowth float64) []ConstraintResult {
	results := []ConstraintResult{{Name: "non_empty", Passed: strings.TrimSpace(candidate) != "", Message: "candidate must be non-empty"}}
	_, parseErr := ParseSkill(candidate)
	results = append(results, ConstraintResult{Name: "skill_structure", Passed: parseErr == nil, Message: "frontmatter name/description and body required"})
	results = append(results, ConstraintResult{Name: "size_limit", Passed: len(candidate) <= maxBytes, Message: fmt.Sprintf("%d/%d bytes", len(candidate), maxBytes)})
	growth := float64(len(candidate)-len(baseline)) / float64(max(1, len(baseline)))
	results = append(results, ConstraintResult{Name: "growth_limit", Passed: growth <= maxGrowth, Message: fmt.Sprintf("growth %.3f max %.3f", growth, maxGrowth)})
	return results
}

type Evaluation struct {
	ConstraintsPassed   bool    `json:"constraints_passed"`
	CriticalRegressions int     `json:"critical_regressions"`
	BaselineHoldout     float64 `json:"baseline_holdout"`
	CandidateHoldout    float64 `json:"candidate_holdout"`
}

func (e Evaluation) Activatable() bool {
	return e.ConstraintsPassed && e.CriticalRegressions == 0 && e.CandidateHoldout-e.BaselineHoldout >= 0.10-1e-9
}

type Run struct {
	CandidateID string
	Approved    bool
	Budget      int
	Calls       int
	Cancelled   bool
}

func NewRun(candidateID string) *Run { return &Run{CandidateID: candidateID} }
func (r *Run) Approve(budget int) error {
	if budget < 1 || budget > 12 {
		return fmt.Errorf("turn budget must be 1..12")
	}
	r.Approved, r.Budget = true, budget
	return nil
}
func (r *Run) CanCall() bool { return r.Approved && !r.Cancelled && r.Calls < r.Budget }
func (r *Run) RecordCall() error {
	if !r.CanCall() {
		return fmt.Errorf("skill evolution call is not authorized")
	}
	r.Calls++
	return nil
}
func (r *Run) Cancel() { r.Cancelled = true }

type ArtifactStore struct{ root string }

func NewArtifactStore(root string) *ArtifactStore { return &ArtifactStore{root: root} }
func (s *ArtifactStore) Root() string             { return s.root }
func validDigest(digest string) bool {
	if len(digest) != sha256.Size*2 {
		return false
	}
	decoded, err := hex.DecodeString(digest)
	return err == nil && len(decoded) == sha256.Size
}
func (s *ArtifactStore) Get(digest string) ([]byte, error) {
	if !validDigest(digest) {
		return nil, fmt.Errorf("invalid artifact digest")
	}
	return os.ReadFile(filepath.Join(s.root, "objects", digest))
}
func (s *ArtifactStore) Put(content []byte) (string, error) {
	digestBytes := sha256.Sum256(content)
	digest := hex.EncodeToString(digestBytes[:])
	directory := filepath.Join(s.root, "objects")
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(directory, digest)
	if _, err := os.Stat(path); err == nil {
		return digest, nil
	}
	temporary, err := os.CreateTemp(directory, ".candidate-")
	if err != nil {
		return "", err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err = temporary.Chmod(0600); err == nil {
		_, err = temporary.Write(content)
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err = os.Rename(temporaryName, path); err != nil {
		return "", err
	}
	return digest, nil
}
func safeSegment(value string) bool {
	return value != "" && filepath.Base(value) == value && value != "." && value != ".."
}
func (s *ArtifactStore) ActivateProject(project, skill, digest string) error {
	if !safeSegment(project) || !safeSegment(skill) || !validDigest(digest) {
		return fmt.Errorf("invalid activation target")
	}
	if _, err := os.Stat(filepath.Join(s.root, "objects", digest)); err != nil {
		return err
	}
	directory := filepath.Join(s.root, "active", "projects", project)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	pointer := filepath.Join(directory, skill)
	if old, err := os.ReadFile(pointer); err == nil {
		if err = os.WriteFile(pointer+".previous", old, 0600); err != nil {
			return err
		}
	}
	temporary, err := os.CreateTemp(directory, ".pointer-")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err = temporary.Chmod(0600); err == nil {
		_, err = temporary.WriteString(digest)
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, pointer)
}
func (s *ArtifactStore) ActiveProject(project, skill string) (string, error) {
	data, err := os.ReadFile(filepath.Join(s.root, "active", "projects", project, skill))
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(data), err
}
func (s *ArtifactStore) RollbackProject(project, skill string) error {
	directory := filepath.Join(s.root, "active", "projects", project)
	previous, err := os.ReadFile(filepath.Join(directory, skill+".previous"))
	if err != nil {
		return err
	}
	return s.ActivateProject(project, skill, string(previous))
}

func (s *ArtifactStore) ActivateGlobal(skill, digest string) error {
	if !safeSegment(skill) || !validDigest(digest) {
		return fmt.Errorf("invalid global activation target")
	}
	if _, err := os.Stat(filepath.Join(s.root, "objects", digest)); err != nil {
		return err
	}
	directory := filepath.Join(s.root, "active", "global")
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".pointer-")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err = temporary.Chmod(0600); err == nil {
		_, err = temporary.WriteString(digest)
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(directory, skill))
}
