package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"projectzero.local/zero/core/agents"
)

// agentConfig loads <data>/agents.json. A missing file is created from the
// defaults (mode 0600). An unreadable or invalid file is left untouched: the
// defaults are used and the returned reason is reported on every adapter.
func agentConfig(data string, lookPath func(string) (string, error)) (agents.Config, string) {
	path := filepath.Join(data, "agents.json")
	defaults := agents.DefaultConfig(lookPath, filepath.Join(data, "toolchains"))
	cfg, err := agents.LoadConfig(path, lookPath)
	if err == nil {
		return cfg, ""
	}
	if errors.Is(err, fs.ErrNotExist) {
		if err := writeConfig(path, defaults); err != nil {
			fmt.Fprintln(os.Stderr, "zerod: could not write default agents.json:", err)
		}
		return defaults, ""
	}
	fmt.Fprintln(os.Stderr, "zerod: agents.json rejected, using defaults:", err)
	return defaults, "invalid agents.json: " + err.Error()
}

func writeConfig(path string, cfg agents.Config) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
