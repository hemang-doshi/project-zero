package agents

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCfg(t *testing.T, body string) string {
	p := filepath.Join(t.TempDir(), "agents.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func noLook(string) (string, error) { return "", errors.New("not found") }

func TestLoadConfigRejectsRelativeCommand(t *testing.T) {
	p := writeCfg(t, `{"adapters":{"opencode":{"command":"opencode"}}}`)
	_, err := LoadConfig(p, noLook)
	if err == nil || !strings.Contains(err.Error(), "VALIDATION: adapter opencode command must be absolute") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadConfigRejectsUnknownRouteAdapter(t *testing.T) {
	p := writeCfg(t, `{"adapters":{"a":{"command":"/bin/a"}},"routes":{"code":{"adapter":"nope"}}}`)
	_, err := LoadConfig(p, noLook)
	if err == nil || !strings.Contains(err.Error(), "unknown adapter nope") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadConfigMissingFileReturnsErrNotExist(t *testing.T) {
	_, err := LoadConfig(filepath.Join(t.TempDir(), "missing.json"), noLook)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}

func TestDefaultConfigUsesInstalledOpenCode(t *testing.T) {
	look := func(n string) (string, error) {
		if n == "opencode" {
			return "/opt/homebrew/bin/opencode", nil
		}
		return "", errors.New("nf")
	}
	c := DefaultConfig(look, "/tc")
	oc := c.Adapters["opencode"]
	if oc.Command != "/opt/homebrew/bin/opencode" || len(oc.Args) != 1 || oc.Args[0] != "acp" {
		t.Fatalf("opencode = %+v", oc)
	}
	if c.Routes["code"].Adapter != "claude" || c.Routes["chat"].Adapter != "claude" {
		t.Fatalf("routes = %+v", c.Routes)
	}
	want := filepath.Join("/tc", "claude-agent-acp-0.99.0/node_modules/.bin/claude-agent-acp")
	if c.Adapters["claude"].Command != want {
		t.Fatalf("claude = %q", c.Adapters["claude"].Command)
	}
	if _, ok := DefaultConfig(noLook, "/tc").Adapters["opencode"]; ok {
		t.Fatal("opencode present without binary")
	}
}

func TestEnvironKeepsOnlyAllowlist(t *testing.T) {
	got := AdapterConfig{Env: map[string]string{"FOO": "1"}}.Environ([]string{"PATH=/a", "HOME=/h", "SECRET=x", "LANG=en"})
	want := []string{"FOO=1", "HOME=/h", "LANG=en", "PATH=/a"} // sorted by key
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v", got)
	}
}

func TestEnvironConfigOverridesInheritedKey(t *testing.T) {
	got := AdapterConfig{Env: map[string]string{"PATH": "/b"}}.Environ([]string{"PATH=/a"})
	if len(got) != 1 || got[0] != "PATH=/b" {
		t.Fatalf("got %v", got)
	}
}

func TestLoadConfigRejectsUnknownField(t *testing.T) {
	_, err := LoadConfig(writeCfg(t, `{"bogus":1}`), noLook)
	if err == nil || !strings.HasPrefix(err.Error(), "VALIDATION:") {
		t.Fatalf("err = %v", err)
	}
}
