package api

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"projectzero.local/zero/core/runtime"
	codexbridge "projectzero.local/zero/integrations/codex"
)

type codexDispatcher struct {
	ctx         context.Context
	runtime     *runtime.Runtime
	provider    CodexProvider
	privateRoot string
	// Fail closed until the adversarial isolation gate is implemented and
	// passes against the pinned App Server.
	lunaEnabled bool
}

func newCodexDispatcher(ctx context.Context, r *runtime.Runtime, provider CodexProvider, dataDirectory string) *codexDispatcher {
	d := &codexDispatcher{ctx: ctx, runtime: r, provider: provider, privateRoot: filepath.Join(dataDirectory, "codex", "luna-empty")}
	if provider != nil {
		if bindings, err := r.CodexBindings(ctx); err == nil {
			for _, binding := range bindings {
				_ = provider.ClaimOwned(binding.ThreadID, binding.Root)
			}
		}
	}
	return d
}

func (d *codexDispatcher) Submit(request runtime.Request) {
	if d == nil || d.provider == nil {
		return
	}
	go d.dispatch(request)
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

func (d *codexDispatcher) startThread(record runtime.CodexOperation) (any, bool, error) {
	var body struct {
		ProjectID string `json:"project_id"`
		Workload  string `json:"workload"`
		ThreadID  string `json:"thread_id"`
	}
	if err := json.Unmarshal(record.Payload, &body); err != nil {
		return nil, false, err
	}
	workload, root, err := d.resolveBoundary(body.Workload, body.ProjectID)
	if err != nil {
		return nil, false, err
	}
	if body.ThreadID != "" {
		binding, ok := d.binding(body.ThreadID)
		if !ok || binding.Root != root || binding.Workload != body.Workload {
			return nil, false, fmt.Errorf("Codex thread binding mismatch")
		}
		thread, callErr := d.provider.ResumeThread(d.ctx, body.ThreadID, workload, root)
		return map[string]string{"thread_id": thread.ID}, true, callErr
	}
	thread, callErr := d.provider.StartThread(d.ctx, workload, root)
	if callErr != nil {
		return nil, true, callErr
	}
	binding := runtime.CodexBinding{ThreadID: thread.ID, ProjectID: body.ProjectID, Root: root, Workload: body.Workload}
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
	turn, err := d.provider.StartTurn(d.ctx, body.ThreadID, body.Prompt, record.ID, workload, schema)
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
