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

//go:embed schema-0.153.4/CommandExecutionRequestApprovalParams.json
var commandApprovalParams []byte

//go:embed schema-0.153.4/CommandExecutionRequestApprovalResponse.json
var commandApprovalResponse []byte

//go:embed schema-0.153.4/FileChangeRequestApprovalParams.json
var fileApprovalParams []byte

//go:embed schema-0.153.4/FileChangeRequestApprovalResponse.json
var fileApprovalResponse []byte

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

func TestPinnedApprovalSchemasMatchBoundedDecisionBridge(t *testing.T) {
	want := map[string]struct {
		body []byte
		hash string
	}{
		"command params":   {commandApprovalParams, "16a71816c2d66e319c2c4aa83dd636dfdc43c61e72b6d5475e421ce08d8e6558"},
		"command response": {commandApprovalResponse, "6d0767113e22f311381809b6b236b0dde2b99b01992879c26bf7b1ea0e003cb7"},
		"file params":      {fileApprovalParams, "13848b26814c286ad6425a20d01c1691c86790e1f9e2529399677a8a22fe0d18"},
		"file response":    {fileApprovalResponse, "b95b03ee6be674e25cee2e863cc135a28620e1070addd2f34685aadee27cde08"},
	}
	for name, fixture := range want {
		digest := sha256.Sum256(fixture.body)
		if got := hex.EncodeToString(digest[:]); got != fixture.hash {
			t.Fatalf("%s digest = %s, want %s", name, got, fixture.hash)
		}
	}
	for _, response := range [][]byte{commandApprovalResponse, fileApprovalResponse} {
		for _, decision := range []string{`"accept"`, `"decline"`} {
			if !bytes.Contains(response, []byte(decision)) {
				t.Fatalf("pinned approval response does not contain %s", decision)
			}
		}
	}
}
