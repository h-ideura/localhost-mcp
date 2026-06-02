package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"localhost-mcp-relay/internal/config"
	"localhost-mcp-relay/internal/downstream"
)

type Registry struct {
	ds *downstream.Manager
}

func NewRegistry(ds *downstream.Manager) *Registry {
	return &Registry{ds: ds}
}

type PublicTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

func (r *Registry) ListTools() ([]PublicTool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var out []PublicTool
	for _, server := range r.ds.Names() {
		cl, err := r.ds.Get(server)
		if err != nil {
			return nil, err
		}
		tools, err := cl.ToolsList(ctx)
		if err != nil {
			return nil, fmt.Errorf("tools/list failed for %s: %w", server, err)
		}
		for _, t := range tools {
			out = append(out, PublicTool{
				Name:        server + "__" + t.Name,
				Description: t.Description,
				InputSchema: t.InputSchema,
			})
		}
	}
	return out, nil
}

type toolsCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func ParseToolsCallParams(raw json.RawMessage) (server string, tool string, arguments json.RawMessage, err error) {
	var p toolsCallParams
	if len(raw) == 0 {
		return "", "", nil, fmt.Errorf("tools/call missing params")
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", "", nil, fmt.Errorf("tools/call invalid params: %w", err)
	}
	if p.Name == "" {
		return "", "", nil, fmt.Errorf("tools/call missing name")
	}
	server, tool, err = config.ParsePrefixedToolName(p.Name)
	if err != nil {
		return "", "", nil, err
	}
	return server, tool, p.Arguments, nil
}

