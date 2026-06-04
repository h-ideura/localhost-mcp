package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"localhost-mcp-relay/internal/config"
	"localhost-mcp-relay/internal/downstream"
	"localhost-mcp-relay/internal/jsonrpc"
	"localhost-mcp-relay/internal/tools"
	"localhost-mcp-relay/internal/transport"
	"localhost-mcp-relay/internal/version"
)

func main() {
	var configPath string
	var eager bool
	var showVersion bool
	flag.StringVar(&configPath, "config", "", "path to relay config json (with mcpServers)")
	flag.BoolVar(&eager, "eager", false, "eagerly connect to all downstream servers at startup")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("%s %s\n", version.Name, version.Version)
		return
	}

	if configPath == "" {
		fmt.Fprintln(os.Stderr, "ERROR: --config is required")
		os.Exit(2)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(2)
	}

	ds := downstream.NewManager(cfg.McpServers)
	defer ds.CloseAll()

	reg := tools.NewRegistry(ds)
	if eager {
		if err := ds.StartAll(); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR eager start:", err)
			os.Exit(2)
		}
	}

	in := transport.NewLineReader(os.Stdin)
	out := transport.NewLineWriter(os.Stdout)

	for {
		line, err := in.ReadLine()
		if err != nil {
			return
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}

		var req jsonrpc.Request
		if err := json.Unmarshal(line, &req); err != nil || req.Method == "" {
			resp := jsonrpc.InvalidRequest(nil, "Invalid JSON-RPC request")
			write(out, resp)
			continue
		}

		// notifications: ignore for now
		if len(req.ID) == 0 {
			continue
		}

		resp := handle(req, ds, reg)
		write(out, resp)
	}
}

func write(out *transport.LineWriter, resp jsonrpc.Response) {
	b, _ := json.Marshal(resp)
	_ = out.WriteLine(b)
}

func handle(req jsonrpc.Request, ds *downstream.Manager, reg *tools.Registry) jsonrpc.Response {
	switch req.Method {
	case "initialize":
		return jsonrpc.Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    version.Name,
					"version": version.Version,
				},
			},
		}

	case "tools/list":
		list, err := reg.ListTools()
		if err != nil {
			return jsonrpc.InternalError(req.ID, err.Error())
		}
		return jsonrpc.Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": list,
			},
		}

	case "tools/call":
		server, tool, args, err := tools.ParseToolsCallParams(req.Params)
		if err != nil {
			return jsonrpc.InvalidRequest(req.ID, err.Error())
		}
		client, err := ds.Get(server)
		if err != nil {
			return jsonrpc.InternalError(req.ID, err.Error())
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := client.CallTool(ctx, tool, args)
		if err != nil {
			return jsonrpc.InternalError(req.ID, err.Error())
		}
		return jsonrpc.Response{JSONRPC: "2.0", ID: req.ID, Result: res}

	default:
		return jsonrpc.MethodNotFound(req.ID, req.Method)
	}
}

