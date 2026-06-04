package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"localhost-mcp-relay/internal/jsonrpc"
)

func TestRelay_VersionFlag(t *testing.T) {
	relay := filepath.Join(t.TempDir(), "relay"+exeSuffix())
	run(t, "go", "build", "-o", relay, "./cmd/relay")

	out, err := exec.Command(relay, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("--version failed: %v\n%s", err, out)
	}
	got := strings.TrimSpace(string(out))
	if got != "localhost-mcp-relay-go dev" {
		t.Fatalf("unexpected --version output: %q", got)
	}
}

func TestRelay_ListAndCall_RoutedByPrefix(t *testing.T) {
	tmp := t.TempDir()
	downA := filepath.Join(tmp, "dummy-a"+exeSuffix())
	downB := filepath.Join(tmp, "dummy-b"+exeSuffix())
	relay := filepath.Join(tmp, "relay"+exeSuffix())

	run(t, "go", "build", "-o", downA, "./cmd/dummy-downstream")
	run(t, "go", "build", "-o", downB, "./cmd/dummy-downstream")
	run(t, "go", "build", "-o", relay, "./cmd/relay")

	cfg := `{
  "mcpServers": {
    "a": { "transport": "stdio", "command": "` + escapeJSON(downA) + `", "args": ["--name","a"] },
    "b": { "transport": "stdio", "command": "` + escapeJSON(downB) + `", "args": ["--name","b"] }
  }
}`
	cfgPath := filepath.Join(tmp, "relay.mcp.json")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, relay, "--config", cfgPath, "--eager")
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()

	w := bufio.NewWriter(stdin)
	r := bufio.NewReader(stdout)

	send := func(req jsonrpc.Request) {
		b, _ := json.Marshal(req)
		w.Write(b)
		w.WriteString("\n")
		w.Flush()
	}
	recv := func() jsonrpc.Response {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		var resp jsonrpc.Response
		if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &resp); err != nil {
			t.Fatalf("decode resp: %v (%s)", err, line)
		}
		return resp
	}

	send(jsonrpc.Request{JSONRPC: "2.0", ID: json.RawMessage([]byte("1")), Method: "initialize", Params: json.RawMessage(`{}`)})
	_ = recv()

	send(jsonrpc.Request{JSONRPC: "2.0", ID: json.RawMessage([]byte("2")), Method: "tools/list", Params: json.RawMessage(`{}`)})
	list := recv()
	listStr, _ := json.Marshal(list.Result)
	if !strings.Contains(string(listStr), `"a__echo"`) {
		t.Fatalf("expected a__echo in tools/list: %s", string(listStr))
	}
	if !strings.Contains(string(listStr), `"b__echo"`) {
		t.Fatalf("expected b__echo in tools/list: %s", string(listStr))
	}

	send(jsonrpc.Request{JSONRPC: "2.0", ID: json.RawMessage([]byte("3")), Method: "tools/call", Params: json.RawMessage(`{"name":"a__echo","arguments":{"x":"y"}}`)})
	call := recv()
	callStr, _ := json.Marshal(call.Result)
	if !strings.Contains(string(callStr), `a:echo`) {
		t.Fatalf("expected call routed to a: %s", string(callStr))
	}
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// .../<repo>/cmd/relay
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func escapeJSON(s string) string {
	return strings.ReplaceAll(s, `\`, `\\`)
}

