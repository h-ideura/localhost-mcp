package downstream

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"sync/atomic"

	"localhost-mcp-relay/internal/jsonrpc"
	"localhost-mcp-relay/internal/version"
	"localhost-mcp-relay/internal/transport"
)

type StdioClient struct {
	cmd *exec.Cmd

	in  *transport.LineReader
	out *transport.LineWriter

	mu      sync.Mutex
	pending map[string]chan jsonrpc.Response
	nextID  atomic.Int64
	closed  chan struct{}
}

func StartStdio(command string, args []string, env map[string]string, cwd string) (*StdioClient, error) {
	c := exec.Command(command, args...)
	if cwd != "" {
		c.Dir = cwd
	}
	if len(env) > 0 {
		// inherit environment + override
		c.Env = append([]string{}, c.Environ()...)
		for k, v := range env {
			c.Env = append(c.Env, k+"="+v)
		}
	}
	stderr, _ := c.StderrPipe() // ignore error; inherit is ok
	stdout, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	_ = stderr // left for future: tee to parent stderr

	cl := &StdioClient{
		cmd:     c,
		in:      transport.NewLineReader(stdout),
		out:     transport.NewLineWriter(stdin),
		pending: map[string]chan jsonrpc.Response{},
		closed:  make(chan struct{}),
	}
	cl.nextID.Store(1)
	go cl.readLoop()
	return cl, nil
}

func (c *StdioClient) readLoop() {
	defer close(c.closed)
	for {
		line, err := c.in.ReadLine()
		if err != nil {
			return
		}
		var resp jsonrpc.Response
		if err := json.Unmarshal(line, &resp); err != nil {
			continue
		}
		if len(resp.ID) == 0 {
			continue
		}
		key := string(resp.ID)

		c.mu.Lock()
		ch := c.pending[key]
		if ch != nil {
			delete(c.pending, key)
		}
		c.mu.Unlock()

		if ch != nil {
			ch <- resp
			close(ch)
		}
	}
}

func (c *StdioClient) request(ctx context.Context, method string, params any) (jsonrpc.Response, error) {
	id := c.nextID.Add(1)
	rawID, _ := json.Marshal(id)
	key := string(rawID)

	ch := make(chan jsonrpc.Response, 1)
	c.mu.Lock()
	c.pending[key] = ch
	c.mu.Unlock()

	var rawParams json.RawMessage
	if params != nil {
		b, _ := json.Marshal(params)
		rawParams = b
	}

	req := jsonrpc.Request{
		JSONRPC: "2.0",
		ID:      rawID,
		Method:  method,
		Params:  rawParams,
	}
	b, _ := json.Marshal(req)
	if err := c.out.WriteLine(b); err != nil {
		return jsonrpc.Response{}, err
	}

	select {
	case <-ctx.Done():
		return jsonrpc.Response{}, ctx.Err()
	case <-c.closed:
		return jsonrpc.Response{}, io.EOF
	case resp := <-ch:
		if resp.Error != nil {
			return resp, fmt.Errorf("%w: %d %s", ErrDownstream, resp.Error.Code, resp.Error.Message)
		}
		return resp, nil
	}
}

func (c *StdioClient) Initialize(ctx context.Context) error {
	_, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    version.Name,
			"version": version.Version,
		},
	})
	return err
}

func (c *StdioClient) ToolsList(ctx context.Context) ([]Tool, error) {
	resp, err := c.request(ctx, "tools/list", nil)
	if err != nil {
		return nil, err
	}
	// result: { tools: [...] }
	var parsed struct {
		Tools []Tool `json:"tools"`
	}
	b, _ := json.Marshal(resp.Result)
	if err := json.Unmarshal(b, &parsed); err != nil {
		// resp.Result might be raw map; try again via raw JSON
		var raw struct {
			Tools []Tool `json:"tools"`
		}
		if err2 := json.Unmarshal(asRawJSON(resp.Result), &raw); err2 != nil {
			return nil, err
		}
		return raw.Tools, nil
	}
	return parsed.Tools, nil
}

func (c *StdioClient) CallTool(ctx context.Context, tool string, arguments json.RawMessage) (any, error) {
	if len(arguments) == 0 {
		arguments = []byte(`{}`)
	}
	var argAny any
	_ = json.Unmarshal(arguments, &argAny)
	resp, err := c.request(ctx, "tools/call", map[string]any{
		"name":      tool,
		"arguments": argAny,
	})
	if err != nil {
		return nil, err
	}
	return resp.Result, nil
}

func (c *StdioClient) Close() error {
	_ = c.cmd.Process.Kill()
	_, _ = c.cmd.Process.Wait()
	return nil
}

func asRawJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

