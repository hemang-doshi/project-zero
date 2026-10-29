package fakeagent

import (
	"context"
	"os"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

type scriptFunc func(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error)

var endTurn = acp.PromptResponse{StopReason: acp.StopReasonEndTurn}

// scripts maps script names to prompt behaviour. initialize/new/load behaviour
// that differs per script (auth, load, malformed) lives in fakeagent.go.
var scripts map[string]scriptFunc

func init() {
	scripts = map[string]scriptFunc{
		"echo":          echo,
		"malformed":     echo,
		"load":          echo,
		"auth":          echo,
		"auth_terminal": echo, // advertises a terminal auth method
		"auth_env":      echo, // advertises an env-var auth method
		"caps":          caps,
		"tools":         tools,
		"permission":    permission,
		"plan_usage":    planUsage,
		"crash":         crash,
		"load_crash":    crash, // crash, advertising loadSession
		"models":        models,
		"slow_new":      models, // session/new takes slowNewDelay
		"slow_end":      slowEnd,
		"slow_cancel":   slowCancel,
		"huge":          huge,
		"stall":         echo, // never reached: input stops after initialize
		"spawn_child":   spawnChild,
		"slow_init":     echo, // initialize takes 3 s
	}
}

// echo: two chunks sharing a messageId ("hello", " world"), then end_turn.
func echo(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	for _, s := range []string{"hello", " world"} {
		if err := a.chunk(ctx, sid, s); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return endTurn, nil
}

// caps: one chunk whose text is the JSON of the ClientCapabilities received on
// initialize.
func caps(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	if err := a.chunk(ctx, sid, a.clientCapsJSON()); err != nil {
		return acp.PromptResponse{}, err
	}
	return endTurn, nil
}

// tools: three completed read calls, one edit with a diff, one execute with a
// text block "ok" and rawOutput exitCode 0.
func tools(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	for i, f := range []string{"a.go", "b.go", "c.go"} {
		u := acp.StartReadToolCall(acp.ToolCallId("read-"+string(rune('1'+i))), "Read "+f, f,
			acp.WithStartStatus(acp.ToolCallStatusCompleted))
		if err := a.update(ctx, sid, u); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	edit := acp.StartToolCall("edit-1", "Edit core/x.go",
		acp.WithStartKind(acp.ToolKindEdit),
		acp.WithStartStatus(acp.ToolCallStatusCompleted),
		acp.WithStartLocations([]acp.ToolCallLocation{{Path: "core/x.go"}}),
		acp.WithStartContent([]acp.ToolCallContent{acp.ToolDiffContent("core/x.go", "b", "a")}))
	exec := acp.StartToolCall("exec-1", "go test ./...",
		acp.WithStartKind(acp.ToolKindExecute),
		acp.WithStartStatus(acp.ToolCallStatusCompleted),
		acp.WithStartRawOutput(map[string]any{"exitCode": 0}),
		acp.WithStartContent([]acp.ToolCallContent{acp.ToolContent(acp.TextBlock("ok"))}))
	for _, u := range []acp.SessionUpdate{edit, exec} {
		if err := a.update(ctx, sid, u); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return endTurn, nil
}

// permission: a pending execute tool call, then request_permission with all
// four option kinds (ids allow, allow_always, reject, reject_always), then one
// chunk "selected:<optionId>" or "cancelled".
func permission(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	start := acp.StartToolCall("perm-1", "go test ./...",
		acp.WithStartKind(acp.ToolKindExecute),
		acp.WithStartStatus(acp.ToolCallStatusPending),
		acp.WithStartRawInput(map[string]any{"command": "go test ./..."}))
	if err := a.update(ctx, sid, start); err != nil {
		return acp.PromptResponse{}, err
	}
	resp, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: sid,
		ToolCall: acp.ToolCallUpdate{
			ToolCallId: "perm-1",
			Title:      acp.Ptr("go test ./..."),
			Kind:       acp.Ptr(acp.ToolKindExecute),
			Status:     acp.Ptr(acp.ToolCallStatusPending),
		},
		Options: []acp.PermissionOption{
			{Kind: acp.PermissionOptionKindAllowOnce, Name: "Allow once", OptionId: "allow"},
			{Kind: acp.PermissionOptionKindAllowAlways, Name: "Always allow", OptionId: "allow_always"},
			{Kind: acp.PermissionOptionKindRejectOnce, Name: "Reject once", OptionId: "reject"},
			{Kind: acp.PermissionOptionKindRejectAlways, Name: "Always reject", OptionId: "reject_always"},
		},
	})
	text := "cancelled"
	if err == nil && resp.Outcome.Selected != nil {
		text = "selected:" + string(resp.Outcome.Selected.OptionId)
	}
	if err := a.chunk(ctx, sid, text); err != nil {
		return acp.PromptResponse{}, err
	}
	return endTurn, nil
}

// planUsage: a 3-entry plan, usage_update 76000/200000, a config_option_update.
func planUsage(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	plan := acp.UpdatePlan(
		acp.PlanEntry{Content: "Read the code", Priority: acp.PlanEntryPriorityHigh, Status: acp.PlanEntryStatusCompleted},
		acp.PlanEntry{Content: "Write the fix", Priority: acp.PlanEntryPriorityMedium, Status: acp.PlanEntryStatusInProgress},
		acp.PlanEntry{Content: "Run the tests", Priority: acp.PlanEntryPriorityLow, Status: acp.PlanEntryStatusPending},
	)
	usage := acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Used: 76000, Size: 200000}}
	cfg := acp.SessionUpdate{ConfigOptionUpdate: &acp.SessionConfigOptionUpdate{
		ConfigOptions: []acp.SessionConfigOption{{Select: &acp.SessionConfigOptionSelect{
			Id:           "model",
			Name:         "Model",
			Type:         "select",
			CurrentValue: "fast",
			Options: acp.SessionConfigSelectOptions{Ungrouped: &acp.SessionConfigSelectOptionsUngrouped{
				{Name: "Fast", Value: "fast"},
				{Name: "Smart", Value: "smart"},
			}},
		}}},
	}}
	for _, u := range []acp.SessionUpdate{plan, usage, cfg} {
		if err := a.update(ctx, sid, u); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return endTurn, nil
}

// crash: one chunk, then the process exits with status 3.
func crash(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	_ = a.chunk(ctx, sid, "about to crash")
	os.Exit(3)
	return acp.PromptResponse{}, nil
}

// slowCancel: stream nothing and block. The SDK cancels the prompt context on
// the first session/cancel, so the context is deliberately ignored: the prompt
// returns "cancelled" only 12 s after the first cancel (or at once on a second
// cancel).
func slowCancel(_ context.Context, a *agent, _ acp.SessionId) (acp.PromptResponse, error) {
	<-a.release
	return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
}

// huge: one execute tool call whose text content is exactly 200 KiB. Terminal
// content only references a client terminal id, which Zero does not advertise,
// so the output is carried as a text block instead.
func huge(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	out := strings.Repeat("0123456789abcdef", 200*1024/16)
	u := acp.StartToolCall("huge-1", "cat big.log",
		acp.WithStartKind(acp.ToolKindExecute),
		acp.WithStartStatus(acp.ToolCallStatusCompleted),
		acp.WithStartContent([]acp.ToolCallContent{acp.ToolContent(acp.TextBlock(out))}))
	if err := a.update(ctx, sid, u); err != nil {
		return acp.PromptResponse{}, err
	}
	return endTurn, nil
}

// models: one chunk "model:<current model value>" (see sessionConfig).
func models(ctx context.Context, a *agent, sid acp.SessionId) (acp.PromptResponse, error) {
	a.mu.Lock()
	m := a.model
	a.mu.Unlock()
	if err := a.chunk(ctx, sid, "model:"+m); err != nil {
		return acp.PromptResponse{}, err
	}
	return endTurn, nil
}

// slowEnd: block until the first session/cancel, then finish with end_turn
// (an agent that completes its turn despite the cancel).
func slowEnd(_ context.Context, a *agent, _ acp.SessionId) (acp.PromptResponse, error) {
	<-a.release
	return endTurn, nil
}
