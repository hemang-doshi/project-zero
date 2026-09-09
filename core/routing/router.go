package routing

import (
	"fmt"
	"strings"
)

type Route string
type Model string
type Reasoning string
type Origin string

const (
	LocalCommand   Route = "local_command"
	Conversation   Route = "conversation"
	CodingProposal Route = "coding_proposal"
	CodingTask     Route = "coding_task"
	Clarify        Route = "clarify"

	NoModel   Model = "none"
	LunaModel Model = "gpt-5.6-luna"
	SolModel  Model = "gpt-5.6-sol"

	NoReasoning Reasoning = "none"
	Medium      Reasoning = "medium"

	Typed Origin = "typed"
	Voice Origin = "voice"
)

type Project struct {
	ID      string
	Name    string
	Path    string
	Aliases []string
}

type Input struct {
	Text      string
	Origin    Origin
	ProjectID string
}

type Decision struct {
	Route                Route     `json:"route"`
	Model                Model     `json:"model"`
	Reasoning            Reasoning `json:"reasoning"`
	ProjectID            string    `json:"project_id,omitempty"`
	Operation            string    `json:"operation,omitempty"`
	TaskPrompt           string    `json:"task_prompt,omitempty"`
	RequiresConfirmation bool      `json:"requires_confirmation"`
}

type Router struct{ projects map[string]Project }

func New(projects []Project) *Router {
	byID := make(map[string]Project, len(projects))
	for _, project := range projects {
		byID[project.ID] = project
	}
	return &Router{projects: byID}
}

func (r *Router) Decide(input Input) (Decision, error) {
	text := strings.TrimSpace(input.Text)
	if text == "" || len(text) > 4096 {
		return Decision{}, fmt.Errorf("VALIDATION: input must be 1..4096 bytes")
	}
	normalized := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if operation, projectID, ok := r.local(normalized); ok {
		confirmation := input.Origin == Voice && operation == "session.end"
		return Decision{Route: LocalCommand, Model: NoModel, Reasoning: NoReasoning, ProjectID: projectID, Operation: operation, RequiresConfirmation: confirmation}, nil
	}

	explicitPrompt, explicitCodex := trimInvocation(text, "codex")
	coding := isCodingRequest(explicitPrompt)
	if !explicitCodex {
		coding = isCodingProblem(text)
		explicitPrompt = text
	}
	if coding {
		if _, ok := r.projects[input.ProjectID]; !ok {
			return Decision{Route: Clarify, Model: NoModel, Reasoning: NoReasoning, RequiresConfirmation: true}, nil
		}
		route := CodingProposal
		confirmation := true
		if explicitCodex && input.Origin == Typed && isCodingImperative(explicitPrompt) {
			route = CodingTask
			confirmation = false
		}
		return Decision{Route: route, Model: SolModel, Reasoning: Medium, ProjectID: input.ProjectID, TaskPrompt: explicitPrompt, RequiresConfirmation: confirmation}, nil
	}

	return Decision{Route: Conversation, Model: LunaModel, Reasoning: Medium}, nil
}

func (r *Router) local(normalized string) (string, string, bool) {
	switch normalized {
	case "pause", "pause focus":
		return "session.pause", "", true
	case "resume", "resume focus":
		return "session.resume", "", true
	case "end focus", "stop focus":
		return "session.end", "", true
	case "show focus", "show session":
		return "session.show", "", true
	}
	for _, prefix := range []string{"work on ", "start focus on ", "focus on "} {
		if !strings.HasPrefix(normalized, prefix) {
			continue
		}
		name := strings.TrimPrefix(normalized, prefix)
		match := ""
		for _, project := range r.projects {
			for _, alias := range append([]string{project.ID, project.Name}, project.Aliases...) {
				if strings.ToLower(strings.Join(strings.Fields(alias), " ")) == name {
					if match != "" && match != project.ID {
						return "", "", false
					}
					match = project.ID
				}
			}
		}
		if match != "" {
			return "session.start", match, true
		}
	}
	return "", "", false
}

func trimInvocation(text, invocation string) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(strings.TrimSuffix(fields[0], ","), invocation) {
		return text, false
	}
	return strings.TrimSpace(strings.Join(fields[1:], " ")), true
}

func firstWord(text string) string {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], ":,.;!? ")
}

func isCodingImperative(text string) bool {
	switch firstWord(text) {
	case "add", "build", "create", "debug", "delete", "fix", "implement", "refactor", "remove", "test", "update", "write":
		return true
	default:
		return false
	}
}

func isCodingRequest(text string) bool { return isCodingImperative(text) || isCodingProblem(text) }

func isCodingProblem(text string) bool {
	normalized := strings.ToLower(text)
	for _, marker := range []string{"bug", "build fail", "failing test", "test fail", "compile error", "crash", "doesn't work", "does not work", "regression", "socket reconnect"} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}
