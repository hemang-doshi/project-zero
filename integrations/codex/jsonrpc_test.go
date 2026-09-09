package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func TestJSONRPCMatchesInterleavedResponseAndNotification(t *testing.T) {
	clientInput, serverOutput := io.Pipe()
	serverInput, clientOutput := io.Pipe()
	client := NewStream(clientInput, clientOutput, func() error { return nil })
	defer client.Close()
	go func() {
		line, _ := bufio.NewReader(serverInput).ReadString('\n')
		var request map[string]any
		json.Unmarshal([]byte(line), &request)
		if _, present := request["jsonrpc"]; present {
			t.Errorf("pinned 0.153.4 request unexpectedly included jsonrpc: %s", line)
		}
		io.WriteString(serverOutput, `{"method":"thread/status/changed","params":{"threadId":"t"}}`+"\n")
		response, _ := json.Marshal(map[string]any{"id": request["id"], "result": map[string]any{"ok": true}})
		serverOutput.Write(append(response, '\n'))
	}()
	var result struct {
		OK bool `json:"ok"`
	}
	if err := client.Call(context.Background(), "test/read", map[string]any{}, &result); err != nil || !result.OK {
		t.Fatalf("call: %+v %v", result, err)
	}
	select {
	case note := <-client.Notifications():
		if note.Method != "thread/status/changed" {
			t.Fatalf("notification: %+v", note)
		}
	case <-time.After(time.Second):
		t.Fatal("notification not delivered")
	}
}

func TestJSONRPCMalformedFrameFailsPendingCall(t *testing.T) {
	clientInput, serverOutput := io.Pipe()
	serverInput, clientOutput := io.Pipe()
	client := NewStream(clientInput, clientOutput, func() error { return nil })
	defer client.Close()
	go func() {
		bufio.NewReader(serverInput).ReadString('\n')
		io.WriteString(serverOutput, "not-json\n")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var result map[string]any
	err := client.Call(ctx, "test/read", nil, &result)
	if err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestJSONRPCDeliversServerApprovalRequest(t *testing.T) {
	clientInput, serverOutput := io.Pipe()
	serverInput, clientOutput := io.Pipe()
	client := NewStream(clientInput, clientOutput, func() error { return nil })
	defer client.Close()
	go func() {
		bufio.NewReader(serverInput).ReadString('\n')
		io.WriteString(serverOutput, `{"jsonrpc":"2.0","id":99,"method":"item/commandExecution/requestApproval","params":{"threadId":"t","turnId":"u"}}`+"\n")
		io.WriteString(serverOutput, `{"jsonrpc":"2.0","id":1,"result":{}}`+"\n")
	}()
	var result map[string]any
	if err := client.Call(context.Background(), "test/read", nil, &result); err != nil {
		t.Fatal(err)
	}
	select {
	case request := <-client.Requests():
		if request.Method != "item/commandExecution/requestApproval" || string(request.ID) != "99" {
			t.Fatalf("request: %+v", request)
		}
	case <-time.After(time.Second):
		t.Fatal("approval request not delivered")
	}
}

func TestJSONRPCProcessDeathFailsPendingCall(t *testing.T) {
	clientInput, serverOutput := io.Pipe()
	serverInput, clientOutput := io.Pipe()
	client := NewStream(clientInput, clientOutput, func() error { return nil })
	defer client.Close()
	go func() {
		bufio.NewReader(serverInput).ReadString('\n')
		serverOutput.Close()
	}()
	var result map[string]any
	err := client.Call(context.Background(), "thread/read", nil, &result)
	if err == nil || !strings.Contains(err.Error(), "exited") {
		t.Fatalf("process death: %v", err)
	}
}
