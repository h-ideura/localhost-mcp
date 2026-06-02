package testutil

import (
	"context"
	"encoding/json"
	"os"

	"localhost-mcp-relay/internal/jsonrpc"
	"localhost-mcp-relay/internal/transport"
)

// RunDummyDownstream is a minimal MCP server for integration tests.
// It supports:
// - initialize
// - tools/list: one tool "echo"
// - tools/call: returns MCP-like content text with serverName/tool/arguments
func RunDummyDownstream(serverName string) int {
	in := transport.NewLineReader(os.Stdin)
	out := transport.NewLineWriter(os.Stdout)
	_ = context.Background()

	for {
		line, err := in.ReadLine()
		if err != nil {
			return 0
		}
		if len(line) == 0 {
			continue
		}
		var req jsonrpc.Request
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		if len(req.ID) == 0 {
			continue
		}

		resp := jsonrpc.Response{JSONRPC: "2.0", ID: req.ID}
		switch req.Method {
		case "initialize":
			resp.Result = map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{},
				"serverInfo": map[string]any{
					"name":    serverName,
					"version": "0.0-test",
				},
			}
		case "tools/list":
			resp.Result = map[string]any{
				"tools": []any{
					map[string]any{
						"name":        "echo",
						"description": "Echo tool for tests",
						"inputSchema": map[string]any{"type": "object"},
					},
				},
			}
		case "tools/call":
			var p struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			text := serverName + ":" + p.Name + ":" + string(p.Arguments)
			resp.Result = map[string]any{
				"content": []any{
					map[string]any{"type": "text", "text": text},
				},
			}
		default:
			resp.Result = map[string]any{}
		}

		b, _ := json.Marshal(resp)
		_ = out.WriteLine(b)
	}
}

