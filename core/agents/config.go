// Package agents hosts the daemon-owned agent layer.
package agents

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AdapterConfig describes how to launch one ACP adapter process.
type AdapterConfig struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// Route maps a purpose (code, chat) to an adapter and optional model.
type Route struct {
	Adapter string `json:"adapter"`
	Model   string `json:"model,omitempty"`
}

type Config struct {
	Adapters map[string]AdapterConfig `json:"adapters"`
	Routes   map[string]Route         `json:"routes"`
}

var envAllowlist = []string{"PATH", "HOME", "USER", "LANG", "TMPDIR"}

// LoadConfig reads and strictly validates the config file. A missing file
// returns an error wrapping fs.ErrNotExist. lookPath is reserved for callers
// that resolve defaults; the file's commands must already be absolute.
func LoadConfig(path string, lookPath func(string) (string, error)) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("VALIDATION: agent config %s: %w", path, err)
	}
	for name, a := range c.Adapters {
		if !filepath.IsAbs(a.Command) {
			return Config{}, fmt.Errorf("VALIDATION: adapter %s command must be absolute", name)
		}
	}
	for name, r := range c.Routes {
		if _, ok := c.Adapters[r.Adapter]; !ok {
			return Config{}, fmt.Errorf("VALIDATION: route %s references unknown adapter %s", name, r.Adapter)
		}
	}
	return c, nil
}

// DefaultConfig returns the built-in adapters: the pinned Claude ACP adapter
// under toolchains, plus opencode when it is on PATH.
func DefaultConfig(lookPath func(string) (string, error), toolchains string) Config {
	c := Config{
		Adapters: map[string]AdapterConfig{
			"claude": {Command: filepath.Join(toolchains, "claude-agent-acp-0.99.0/node_modules/.bin/claude-agent-acp")},
		},
		Routes: map[string]Route{"code": {Adapter: "claude"}, "chat": {Adapter: "claude"}},
	}
	if p, err := lookPath("opencode"); err == nil {
		c.Adapters["opencode"] = AdapterConfig{Command: p, Args: []string{"acp"}}
	}
	return c
}

// Environ builds a child environment: allowlisted entries of base, overridden
// by c.Env, one entry per key, sorted by key.
func (c AdapterConfig) Environ(base []string) []string {
	m := map[string]string{}
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		for _, a := range envAllowlist {
			if k == a {
				m[k] = v
				break
			}
		}
	}
	for k, v := range c.Env {
		m[k] = v
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+m[k])
	}
	return out
}
