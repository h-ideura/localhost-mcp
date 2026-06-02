package downstream

import (
	"context"
	"encoding/json"
	"errors"
)

type Client interface {
	Initialize(ctx context.Context) error
	ToolsList(ctx context.Context) ([]Tool, error)
	CallTool(ctx context.Context, tool string, arguments json.RawMessage) (any, error)
	Close() error
}

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

var ErrDownstream = errors.New("downstream error")

