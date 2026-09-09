package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVoiceModelStateRequiresCompleteFluidAudioCache(t *testing.T) {
	data := t.TempDir()
	cache := filepath.Join(data, "models", "parakeet-unified-en-0.6b")
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	if got := voiceModelState(data); got != "missing" {
		t.Fatalf("empty cache state = %q", got)
	}
	for _, asset := range voiceModelAssets {
		path := filepath.Join(cache, asset)
		if filepath.Ext(asset) == ".mlmodelc" {
			if err := os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := voiceModelState(data); got != "installed" {
		t.Fatalf("complete cache state = %q", got)
	}
}
