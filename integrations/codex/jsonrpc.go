package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

const maxRPCFrame = 2 << 20

type RPCNotification struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type RPCRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcErrorBody struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcErrorBody   `json:"error,omitempty"`
}

type rpcResult struct {
	result json.RawMessage
	err    error
}

type Client struct {
	input         io.Reader
	output        io.Writer
	closeFn       func() error
	writeMu       sync.Mutex
	mu            sync.Mutex
	nextID        uint64
	pending       map[string]chan rpcResult
	notifications chan RPCNotification
	requests      chan RPCRequest
	done          chan struct{}
	closeOnce     sync.Once
	terminalErr   error
}

func NewStream(input io.Reader, output io.Writer, closeFn func() error) *Client {
	c := &Client{input: input, output: output, closeFn: closeFn, pending: map[string]chan rpcResult{}, notifications: make(chan RPCNotification, 128), requests: make(chan RPCRequest, 32), done: make(chan struct{})}
	go c.readLoop()
	return c
}

func StartProcess(ctx context.Context, executable string, args ...string) (*Client, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	return NewStream(stdout, stdin, func() error {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return cmd.Wait()
	}), nil
}

func (c *Client) Notifications() <-chan RPCNotification { return c.notifications }
func (c *Client) Requests() <-chan RPCRequest           { return c.requests }
func (c *Client) Done() <-chan struct{}                 { return c.done }

func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	c.mu.Lock()
	if c.terminalErr != nil {
		err := c.terminalErr
		c.mu.Unlock()
		return err
	}
	c.nextID++
	id := fmt.Sprintf("%d", c.nextID)
	response := make(chan rpcResult, 1)
	c.pending[id] = response
	c.mu.Unlock()
	// Codex App Server 0.153.4 uses newline-delimited JSON-RPC messages but its
	// generated schema deliberately omits the optional "jsonrpc" member.
	message := map[string]any{"id": c.nextID, "method": method}
	if params != nil {
		message["params"] = params
	}
	if err := c.write(message); err != nil {
		c.removePending(id)
		return err
	}
	select {
	case <-ctx.Done():
		c.removePending(id)
		return ctx.Err()
	case result := <-response:
		if result.err != nil {
			return result.err
		}
		if out == nil {
			return nil
		}
		if len(result.result) == 0 {
			result.result = json.RawMessage(`{}`)
		}
		if err := json.Unmarshal(result.result, out); err != nil {
			return fmt.Errorf("codex response %s: %w", method, err)
		}
		return nil
	}
}

func (c *Client) Notify(method string, params any) error {
	message := map[string]any{"method": method}
	if params != nil {
		message["params"] = params
	}
	return c.write(message)
}

func (c *Client) Respond(id json.RawMessage, result any, rpcErr *rpcErrorBody) error {
	message := map[string]any{"id": id}
	if rpcErr != nil {
		message["error"] = rpcErr
	} else {
		message["result"] = result
	}
	return c.write(message)
}

func (c *Client) Close() error {
	c.fail(fmt.Errorf("codex app server closed"))
	if c.closeFn != nil {
		return c.closeFn()
	}
	return nil
}

func (c *Client) write(message any) error {
	encoded, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(encoded) > maxRPCFrame {
		return fmt.Errorf("codex request exceeds %d bytes", maxRPCFrame)
	}
	encoded = append(encoded, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err = c.output.Write(encoded); err != nil {
		c.fail(fmt.Errorf("codex write: %w", err))
		return err
	}
	return nil
}

func (c *Client) readLoop() {
	reader := bufio.NewReaderSize(c.input, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > maxRPCFrame {
			c.fail(fmt.Errorf("codex malformed frame: exceeds %d bytes", maxRPCFrame))
			return
		}
		if err != nil {
			if err == io.EOF {
				c.fail(fmt.Errorf("codex app server exited"))
			} else {
				c.fail(fmt.Errorf("codex read: %w", err))
			}
			return
		}
		var message rpcMessage
		if json.Unmarshal(line, &message) != nil || (message.JSONRPC != "" && message.JSONRPC != "2.0") {
			c.fail(fmt.Errorf("codex malformed JSON-RPC frame"))
			return
		}
		if message.Method != "" {
			if len(message.ID) != 0 {
				select {
				case c.requests <- RPCRequest{ID: message.ID, Method: message.Method, Params: message.Params}:
				default:
					c.fail(fmt.Errorf("codex approval request overflow"))
					return
				}
			} else {
				select {
				case c.notifications <- RPCNotification{Method: message.Method, Params: message.Params}:
				default:
					c.fail(fmt.Errorf("codex notification overflow"))
					return
				}
			}
			continue
		}
		if len(message.ID) == 0 {
			c.fail(fmt.Errorf("codex malformed JSON-RPC response"))
			return
		}
		key := string(message.ID)
		c.mu.Lock()
		pending := c.pending[key]
		delete(c.pending, key)
		c.mu.Unlock()
		if pending == nil {
			continue
		}
		if message.Error != nil {
			pending <- rpcResult{err: fmt.Errorf("codex RPC %d: %s", message.Error.Code, message.Error.Message)}
		} else {
			pending <- rpcResult{result: message.Result}
		}
	}
}

func (c *Client) removePending(id string) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *Client) fail(err error) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.terminalErr = err
		pending := c.pending
		c.pending = map[string]chan rpcResult{}
		c.mu.Unlock()
		for _, call := range pending {
			call <- rpcResult{err: err}
		}
		close(c.done)
	})
}
