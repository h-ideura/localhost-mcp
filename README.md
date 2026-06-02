# localhost-mcp-relay (Go)

複数のMCPサーバー（stdio / HTTP(SSE)混在）を **1つのMCPサーバー（stdio）** として公開する中継です。  
Claude Code 側には「中継」だけ追加すればOKで、背後のMCPは中継が自動起動/自動接続します。

## 要件
- Go（ビルド時のみ）

## ビルド（単体バイナリ）

```bash
go test ./...
go build ./cmd/relay
```

クロスビルド例:

```bash
# Windows
GOOS=windows GOARCH=amd64 go build -o relay.exe ./cmd/relay

# macOS (Intel)
GOOS=darwin GOARCH=amd64 go build -o relay-macos-amd64 ./cmd/relay

# macOS (Apple Silicon)
GOOS=darwin GOARCH=arm64 go build -o relay-macos-arm64 ./cmd/relay
```

## 中継の設定（下流MCPの定義）

`relay.mcp.json` 例:

```json
{
  "mcpServers": {
    "fs": {
      "transport": "stdio",
      "command": "python",
      "args": ["-m", "mcp_fs"]
    },
    "linear": {
      "transport": "http_sse",
      "url": "http://127.0.0.1:7001/sse"
    }
  }
}
```

ツールは衝突を避けるため、常に `server__tool` に正規化して公開します（例: `fs__readFile`）。

## Claude Code 側に追加（中継1つだけ登録）

Claude Code の `C:\Users\matty\.claude.json` のトップレベル `mcpServers` に、中継を `type: "stdio"` で追加します。

例（概念）:

```json
{
  "mcpServers": {
    "localhost-relay-go": {
      "type": "stdio",
      "command": "C:\\\\path\\\\to\\\\relay.exe",
      "args": [
        "--config",
        "C:\\\\path\\\\to\\\\relay.mcp.json",
        "--eager"
      ]
    }
  }
}
```

- `--eager`: 起動時に全下流へ接続（省略すると lazy 起動）

## 動作
- `tools/list`: 全下流の `tools/list` を集約し、`server__tool` で返します
- `tools/call`: `server__tool` の prefix から該当下流へ転送します

