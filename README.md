# localhost-mcp-relay (Go)

複数の MCP サーバー（**stdio / HTTP(SSE)** が混在していてもOK）を、**1つの stdio MCP サーバー**としてまとめて公開する「中継（リレー）」です。

クライアント（Claude Code / Cursor など）側には **この中継だけ**を登録すればよく、背後の下流 MCP サーバーは中継が **自動起動 / 自動接続**します。

## できること
- **下流をまとめる**: 複数 MCP を 1つの stdio MCP として扱える
- **プロトコル混在OK**: 下流が stdio / http_sse でも同じ設定で束ねられる
- **ツール名衝突を回避**: ツール名は常に `server__tool` 形式で公開（例: `fs__readFile`）

## 最短で動かす（3ステップ）
### 1) バイナリを取得する
[GitHub Releases](https://github.com/h-ideura/localhost-mcp/releases) から OS / アーキテクチャに合ったアーカイブをダウンロードし、展開します。

| 環境 | ファイル |
|------|----------|
| macOS (Apple Silicon) | `relay_darwin_arm64.tar.gz` |
| macOS (Intel) | `relay_darwin_amd64.tar.gz` |
| macOS (Universal) | `relay_darwin_universal.tar.gz` |
| Linux (amd64) | `relay_linux_amd64.tar.gz` |
| Linux (arm64) | `relay_linux_arm64.tar.gz` |
| Windows (amd64) | `relay_windows_amd64.exe.zip` |

展開後、実行ファイルを任意の場所に置いてください（以降の例では `relay` / `relay.exe` と呼びます）。

### 2) 中継の設定ファイルを作る（下流 MCP の定義）
任意の場所に `relay.mcp.json` を作成します。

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

- **`mcpServers`**: 下流 MCP を名前（`fs` / `linear` など）で列挙します
- **`transport: "stdio"`**: `command` と `args` を指定してプロセス起動します
- **`transport: "http_sse"`**: SSE エンドポイントの `url` に接続します

### 3) クライアント側に「中継」を 1つだけ追加する
Claude Code の設定ファイル（例: `~/.claude.json`）のトップレベル `mcpServers` に、この中継を `type: "stdio"` で追加します。

```json
{
  "mcpServers": {
    "localhost-relay-go": {
      "type": "stdio",
      "command": "C:/path/to/relay.exe",
      "args": [
        "--config",
        "C:/path/to/relay.mcp.json",
        "--eager"
      ]
    }
  }
}
```

macOS の設定例（Claude Code の `~/.claude.json`）:

```json
{
  "mcpServers": {
    "localhost-relay-go": {
      "type": "stdio",
      "command": "/Applications/localhost-mcp-relay/relay",
      "args": [
        "--config",
        "/Applications/localhost-mcp-relay/relay.mcp.json",
        "--eager"
      ]
    }
  }
}
```

- **`--config`**: 2) で作った `relay.mcp.json` のパス
- **`--eager`**: 起動時に全下流へ接続（省略すると必要になった時に接続する lazy）

これでクライアントからは `localhost-relay-go` だけが見え、ツールは `fs__...` / `linear__...` のように並びます。

## 使い方（どう動いているか）
- **`tools/list`**: 全下流の `tools/list` を集約し、`server__tool` 名にして返します
- **`tools/call`**: `server__tool` の `server` 部分から該当下流へ転送します

## よくあるつまずき
- **Windows パスの書き方**: JSON では `\` がエスケープになるため、Windows でも `C:/...` 表記が楽です
- **stdio 下流が起動しない**: `command` が PATH にあるか、`args` が正しいか、単体で起動できるかを確認してください
- **http_sse が繋がらない**: `url` に到達できるか（ポート、FW、起動順）を確認してください

## macOS での配布メモ（署名・notarize）
macOS では、配布形態や配布先によっては Gatekeeper 対策として **コード署名 / notarize** が必要になります。

- 署名（Developer ID Application を使う例）:

```bash
codesign --force --options runtime --timestamp --sign "Developer ID Application: <YOUR TEAM>" ./relay
codesign -dv --verbose=4 ./relay
```

- notarize（ZIPで提出する例）:

```bash
ditto -c -k --sequesterRsrc --keepParent ./relay relay.zip
xcrun notarytool submit relay.zip --wait --apple-id "<APPLE_ID>" --team-id "<TEAM_ID>" --password "<APP_SPECIFIC_PASSWORD>"
xcrun stapler staple ./relay
```

- 配布物の最小構成例: `relay`（バイナリ）＋ `relay.mcp.json`（設定）を同じフォルダに置き、クライアント側の `command` / `--config` で絶対パス指定するのがシンプルです。

## 開発者向け情報

### バージョン管理

バージョン番号の正（source of truth）は **Git タグのみ** です。コード内に `0.1.0` などの番号を直接書かないでください。

- **形式**: [Semantic Versioning](https://semver.org/) に従い、`vMAJOR.MINOR.PATCH`（例: `v0.1.0`）
- **定義場所**: `internal/version/version.go` の `Version`（ローカルビルド時のデフォルトは `dev`）
- **Release ビルド**: GitHub Actions がタグ名から先頭の `v` を除いた値を `-ldflags` で注入します（`v0.1.0` → バイナリ上は `0.1.0`）
- **確認**: `relay --version` または MCP の `serverInfo.version` / 下流への `clientInfo.version`

#### リリース手順

```bash
git checkout main && git pull
git tag v0.1.0
git push origin v0.1.0
```

タグを push すると [Release ワークフロー](.github/workflows/release.yml) が走り、GitHub Releases にバイナリが公開されます。

#### バージョンを上げる目安

| 変更 | 例 |
|------|-----|
| バグ修正のみ | `v0.1.0` → `v0.1.1` |
| 後方互換の機能追加 | `v0.1.0` → `v0.2.0` |
| 破壊的変更 | `v0.x` → `v1.0.0` |

#### 運用上の注意

- タグは **main の先端**（またはリリース用ブランチの先端）に付ける
- 一度 push したタグは付け直さない（問題があれば `v0.1.1` など **新しいタグ** で対応）
- ローカルで `go build ./cmd/relay` したバイナリは `relay --version` で `dev` と表示される

### ローカル開発

```bash
go test ./...
go build ./cmd/relay
```

