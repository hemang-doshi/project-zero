package routing

import "testing"

func TestDeterministicCommandsNeverSelectAModel(t *testing.T) {
	router := New([]Project{{ID: "zero", Name: "Project Zero", Path: "/tmp/zero", Aliases: []string{"zero"}}})
	decision, err := router.Decide(Input{Text: "pause focus", Origin: Typed})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Route != LocalCommand || decision.Model != NoModel || decision.Operation != "session.pause" || decision.RequiresConfirmation {
		t.Fatalf("decision = %#v", decision)
	}
}

func TestExplicitTypedCodexCodingImperativeCanDispatchSolDirectly(t *testing.T) {
	router := New([]Project{{ID: "zero", Name: "Project Zero", Path: "/tmp/zero"}})
	decision, err := router.Decide(Input{Text: "Codex fix the failing tests", Origin: Typed, ProjectID: "zero"})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Route != CodingTask || decision.Model != SolModel || decision.Reasoning != Medium || decision.RequiresConfirmation || decision.ProjectID != "zero" {
		t.Fatalf("decision = %#v", decision)
	}
}

func TestInferredAndVoiceCodingAlwaysStopAsEditableProposals(t *testing.T) {
	router := New([]Project{{ID: "zero", Name: "Project Zero", Path: "/tmp/zero"}})
	for _, input := range []Input{
		{Text: "the build fails when the socket reconnects", Origin: Typed, ProjectID: "zero"},
		{Text: "Codex fix the failing tests", Origin: Voice, ProjectID: "zero"},
	} {
		decision, err := router.Decide(input)
		if err != nil {
			t.Fatal(err)
		}
		if decision.Route != CodingProposal || decision.Model != SolModel || !decision.RequiresConfirmation {
			t.Fatalf("decision = %#v", decision)
		}
	}
}

func TestUnknownConversationUsesExactLunaWithoutProjectContext(t *testing.T) {
	router := New([]Project{{ID: "zero", Name: "Project Zero", Path: "/tmp/zero"}})
	decision, err := router.Decide(Input{Text: "help me think through my afternoon", Origin: Typed, ProjectID: "zero"})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Route != Conversation || decision.Model != LunaModel || decision.Reasoning != Medium || decision.ProjectID != "" || decision.TaskPrompt != "" {
		t.Fatalf("decision = %#v", decision)
	}
}

func TestCodingRequiresRegisteredProject(t *testing.T) {
	router := New(nil)
	decision, err := router.Decide(Input{Text: "Codex implement this", Origin: Typed, ProjectID: "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Route != Clarify || !decision.RequiresConfirmation || decision.Model != NoModel {
		t.Fatalf("decision = %#v", decision)
	}
}
