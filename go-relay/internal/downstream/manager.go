package downstream

import (
	"context"
	"fmt"
	"sync"
	"time"

	"localhost-mcp-relay/internal/config"
)

type Manager struct {
	cfg map[string]config.DownstreamConfig

	mu      sync.Mutex
	clients map[string]Client
}

func NewManager(cfg map[string]config.DownstreamConfig) *Manager {
	if cfg == nil {
		cfg = map[string]config.DownstreamConfig{}
	}
	return &Manager{cfg: cfg, clients: map[string]Client{}}
}

func (m *Manager) Names() []string {
	out := make([]string, 0, len(m.cfg))
	for k := range m.cfg {
		out = append(out, k)
	}
	return out
}

func (m *Manager) StartAll() error {
	for name := range m.cfg {
		if _, err := m.Get(name); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) Get(name string) (Client, error) {
	m.mu.Lock()
	if c := m.clients[name]; c != nil {
		m.mu.Unlock()
		return c, nil
	}
	cfg, ok := m.cfg[name]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("unknown downstream: %s", name)
	}

	var c Client
	var err error
	switch cfg.Transport {
	case "stdio":
		c, err = StartStdio(cfg.Command, cfg.Args, cfg.Env, cfg.Cwd)
	case "http_sse":
		c, err = StartHttpSse(cfg.URL, cfg.Headers)
	default:
		return nil, fmt.Errorf("unsupported transport for %s: %s", name, cfg.Transport)
	}
	if err != nil {
		return nil, err
	}

	// Best-effort initialize; many MCP servers require it before tools/list
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = c.Initialize(ctx) // some servers may error; ignore

	m.mu.Lock()
	// another goroutine might have created already; close ours if so
	if existing := m.clients[name]; existing != nil {
		m.mu.Unlock()
		_ = c.Close()
		return existing, nil
	}
	m.clients[name] = c
	m.mu.Unlock()
	return c, nil
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.clients {
		_ = c.Close()
	}
	m.clients = map[string]Client{}
}

