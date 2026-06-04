package downstream

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"localhost-mcp-relay/internal/jsonrpc"
	"localhost-mcp-relay/internal/version"
)

type HttpSseClient struct {
	sseURL     string
	messageURL string
	headers    map[string]string

	http *http.Client

	mu      sync.Mutex
	pending map[string]chan jsonrpc.Response
	nextID  atomic.Int64

	cancel context.CancelFunc
	done   chan struct{}
}

func StartHttpSse(sseURL string, headers map[string]string) (*HttpSseClient, error) {
	sseURL = strings.TrimRight(sseURL, "/")
	msgURL := sseURL
	if strings.HasSuffix(msgURL, "/sse") {
		msgURL = strings.TrimSuffix(msgURL, "/sse") + "/message"
	} else {
		msgURL = msgURL + "/message"
	}
	if headers == nil {
		headers = map[string]string{}
	}

	ctx, cancel := context.WithCancel(context.Background())
	c := &HttpSseClient{
		sseURL:     sseURL,
		messageURL: msgURL,
		headers:    headers,
		http: &http.Client{
			Timeout: 0, // SSE is long-lived; per-request contexts handle timeouts
		},
		pending: map[string]chan jsonrpc.Response{},
		cancel:  cancel,
		done:    make(chan struct{}),
	}
	c.nextID.Store(1)

	go c.sseLoop(ctx)
	return c, nil
}

func (c *HttpSseClient) sseLoop(ctx context.Context) {
	defer close(c.done)

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.sseURL, nil)
	req.Header.Set("Accept", "text/event-stream")
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	br := bufio.NewReader(resp.Body)
	var event bytes.Buffer
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				return
			}
			return
		}
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			c.handleSseEvent(event.Bytes())
			event.Reset()
			continue
		}
		event.Write(line)
		event.WriteByte('\n')
	}
}

func (c *HttpSseClient) handleSseEvent(b []byte) {
	// Parse multi-line "data:" payload, join with \n.
	var payloadLines []string
	for _, ln := range strings.Split(string(b), "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "data:") {
			payloadLines = append(payloadLines, strings.TrimSpace(strings.TrimPrefix(ln, "data:")))
		}
	}
	payload := strings.TrimSpace(strings.Join(payloadLines, "\n"))
	if payload == "" {
		return
	}
	var resp jsonrpc.Response
	if err := json.Unmarshal([]byte(payload), &resp); err != nil {
		return
	}
	if len(resp.ID) == 0 {
		return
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

func (c *HttpSseClient) request(ctx context.Context, method string, params any) (jsonrpc.Response, error) {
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
	reqObj := jsonrpc.Request{
		JSONRPC: "2.0",
		ID:      rawID,
		Method:  method,
		Params:  rawParams,
	}
	body, _ := json.Marshal(reqObj)

	httpReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.messageURL, bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range c.headers {
		httpReq.Header.Set(k, v)
	}
	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return jsonrpc.Response{}, err
	}
	_ = httpResp.Body.Close()

	select {
	case <-ctx.Done():
		return jsonrpc.Response{}, ctx.Err()
	case <-c.done:
		return jsonrpc.Response{}, io.EOF
	case resp := <-ch:
		if resp.Error != nil {
			return resp, fmt.Errorf("%w: %d %s", ErrDownstream, resp.Error.Code, resp.Error.Message)
		}
		return resp, nil
	}
}

func (c *HttpSseClient) Initialize(ctx context.Context) error {
	// Not all SSE implementations require it, but it is safe.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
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

func (c *HttpSseClient) ToolsList(ctx context.Context) ([]Tool, error) {
	resp, err := c.request(ctx, "tools/list", nil)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Tools []Tool `json:"tools"`
	}
	b, _ := json.Marshal(resp.Result)
	if err := json.Unmarshal(b, &parsed); err != nil {
		return nil, err
	}
	return parsed.Tools, nil
}

func (c *HttpSseClient) CallTool(ctx context.Context, tool string, arguments json.RawMessage) (any, error) {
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

func (c *HttpSseClient) Close() error {
	c.cancel()
	<-c.done
	return nil
}

