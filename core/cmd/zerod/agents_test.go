package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"projectzero.local/zero/core/agents"
)

func noOpencode(string) (string, error) { return "", errors.New("not found") }

func TestAgentConfigWritesDefaultsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	cfg, reason := agentConfig(dir, noOpencode)
	if reason != "" || cfg.Adapters["claude"].Command != filepath.Join(dir, "toolchains", "claude-agent-acp-0.99.0/node_modules/.bin/claude-agent-acp") {
		t.Fatalf("%+v %q", cfg, reason)
	}
	info, err := os.Stat(filepath.Join(dir, "agents.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("%v %v", info, err)
	}
	loaded, err := agents.LoadConfig(filepath.Join(dir, "agents.json"), noOpencode)
	if err != nil || loaded.Routes["code"].Adapter != "claude" {
		t.Fatalf("%+v %v", loaded, err)
	}
}

func TestAgentConfigInvalidKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agents.json")
	if err := os.WriteFile(path, []byte(`{"adapters":{"x":{"command":"relative"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, reason := agentConfig(dir, noOpencode)
	if _, ok := cfg.Adapters["claude"]; !ok || len(cfg.Adapters) != 1 || !strings.HasPrefix(reason, "invalid agents.json: ") {
		t.Fatalf("%+v %q", cfg, reason)
	}
	if b, _ := os.ReadFile(path); string(b) != `{"adapters":{"x":{"command":"relative"}}}` {
		t.Fatalf("invalid config overwritten: %s", b)
	}
}
