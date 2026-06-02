package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type RelayConfig struct {
	McpServers map[string]DownstreamConfig `json:"mcpServers"`
}

type DownstreamConfig struct {
	Transport string            `json:"transport"` // "stdio" | "http_sse"
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Cwd       string            `json:"cwd,omitempty"`

	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

func Load(path string) (*RelayConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg RelayConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.McpServers == nil {
		cfg.McpServers = map[string]DownstreamConfig{}
	}
	return &cfg, nil
}

func ParsePrefixedToolName(name string) (server string, tool string, err error) {
	// expected: server__tool
	for i := 0; i+1 < len(name); i++ {
		if name[i] == '_' && name[i+1] == '_' && i > 0 && i+2 < len(name) {
			return name[:i], name[i+2:], nil
		}
	}
	return "", "", fmt.Errorf("invalid tool name (expected server__tool): %q", name)
}

