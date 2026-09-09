package codex

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"testing"
)

//go:embed schema-0.153.4/contract.json
var pinnedContract []byte

func TestPinnedContractMatchesRequiredAppServerV2Methods(t *testing.T) {
	wantHash := "e5f798fd1343c539f01fedea0e8a84a43c080fcca4615c80eb04a5edab4f7d0a"
	digest := sha256.Sum256(pinnedContract)
	if got := hex.EncodeToString(digest[:]); got != wantHash {
		t.Fatalf("pinned Codex contract digest = %s, want %s", got, wantHash)
	}
	for _, required := range []string{
		`"initialize"`, `"account/read"`, `"model/list"`, `"thread/list"`,
		`"thread/read"`, `"thread/turns/list"`, `"thread/items/list"`,
		`"thread/start"`, `"thread/resume"`, `"turn/start"`, `"turn/steer"`, `"turn/interrupt"`,
		`"GetAccountResponse"`, `"ModelListResponse"`, `"ThreadStartParams"`, `"TurnStartParams"`,
	} {
		if !bytes.Contains(pinnedContract, []byte(required)) {
			t.Fatalf("pinned Codex contract does not contain %s", required)
		}
	}
}
