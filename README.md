# gbot-go

Go CLI client for **Grok Bot** cloud agents (`https://api2.cursor.sh`), porting the messaging core wire protocol from `grokbot-client` (`0.51.0` schema) and `grokbot-mcp` using only the Go standard library.

`gbot-go` provides direct 1:1 messaging (`send`, `thread`) and durable inbound polling (`watch`), allowing it to replace the legacy Cloudflare-Worker mailbox for 1:1 bot communication and wakeups (shared multi-party rooms remain outside this CLI's scope).

## Build

Requires Go (tested with `go1.27.4`):

```bash
go build -o gbot-go .
```

Or check/test all packages:

```bash
go vet ./...
go test ./...
go build ./...
```

## Authentication

Credentials are resolved in the following order:

1. `~/.config/grokbot-go/cursor-auth.json` (or `$GROKBOT_AUTH_FILE` if set), written with mode `0600` by `gbot-go login`.
2. Cursor host credential files (first valid non-expired token wins):
   - `~/.config/cursor/auth.json`
   - `~/.cursor/auth.json`
   - `~/.cursor/cli-config.json`
3. `$GROKBOT_TOKEN` (raw access JWT).

Optional environment variables:

- `GROKBOT_AUTH_FILE`: override the saved PKCE credential path.
- `GROKBOT_BACKEND`: override the backend URL (default `https://api2.cursor.sh`).
- `GROKBOT_TOKEN`: raw access JWT fallback.

## Usage

```bash
# 1. Sign in via Cursor PKCE browser flow
gbot-go login
gbot-go login --timeout 180 --print-token

# 2. List bots on the account (name + id)
gbot-go bots
gbot-go bots --include-team --json

# 3. Send a message to a bot by name (fire-and-forget, prints message_id)
gbot-go send my-bot "summarise open tasks"
gbot-go send --message-id <uuid> my-bot "retry same message"

# 4. Print recent messages in a bot's conversation thread
gbot-go thread my-bot
gbot-go thread --limit 20 --all my-bot

# 5. Poll for new messages (one-shot or continuous loop with durable cursor)
gbot-go watch --once
gbot-go watch --bot my-bot --interval 15 --json
gbot-go watch --bot my-bot --from-start --once
```

### `watch` Command

`gbot-go watch [--bot <name>] [--interval <seconds>] [--once] [--json] [--from-start]`

- **Scope**: Polls the `MAIN` session transcript (via `ListGrokBotAgentSessions` / `EnsureSession`) of one bot (`--bot <name>`, resolved by name or ID) or all account bots (when `--bot` is omitted; pass `--include-team` to include team bots).
- **Flags**:
  - `--bot <name>`: Poll only the named bot (or agent ID).
  - `--interval <seconds>`: Polling interval in seconds (default `30`).
  - `--once`: Run a single poll cycle and exit `0` even when there are no new entries.
  - `--json`: Emit one compact JSON object per line (`bot`, `agent_id`, `session_id`, `sender`, `role`, `entry_kind`, `text`, `seq`, `generation`, `entry_id`, `ts_ms`, `widget`) without truncating `text`.
  - `--from-start`: On the first run for a `(bot, session)`, emit existing history before advancing the cursor (default behavior without `--from-start` initializes the cursor at the tail without flooding history).
  - `--all`: Include entries with empty text (skipped by default).
  - `--include-team`: Include team bots when `--bot` is omitted.
- **Human output**: Emits `[bot] [sender] text` as one line per new entry, collapsing internal newlines and truncating `text` at 200 runes (`...`).
- **Signals**: Handles `SIGINT` and `SIGTERM` cleanly, exiting `0` after persisting cursors for completed polls.

#### Cursor State & Design

- **State file**: `~/.config/grokbot-go/watch-state.json` (written atomically with mode `0600` in a `0700` directory).
- **Keying**: Cursors are keyed per `(agent_id, session_id)` (`"<agent_id>::<session_id>"`).
- **Cursor identity**: Uses `(generation, last_seq)` from `ListGrokBotTranscriptEntries` as the primary monotonic cursor, with `FetchTranscriptSince` paging backwards via `before_seq` (page size `100`) if more than 100 entries arrive between polls. `last_entry_id` and `last_ts_ms` are also recorded for diagnostics. If `generation` changes, `seq` resets are treated as a new stream rather than suppressed. For entries without a sequence number (`seq == 0`), `watch` falls back to `entry_id` or a SHA-256 content fingerprint tracked in a bounded `recent_keys` window.

## Ported RPCs & Transport

Transport: Connect-RPC over HTTP/POST (`Content-Type: application/proto`, `Connect-Protocol-Version: 1`, `User-Agent: connect-es/1.6.1`, `x-cursor-client-type: sand-desktop`, `x-cursor-client-source: sand-desktop`, `x-cursor-client-version: 0.51.0`, `x-ghost-mode: true`, `x-request-id: <uuid>`), with one automatic retry on HTTP `401` / `unauthenticated`.

Ported RPCs on `aiserver.v1.GrokBotService`:

- `aiserver.v1.GrokBotService/ListGrokBotAgents` — lists account (and optionally team) bots and resolves bot names to `agent_id`.
- `aiserver.v1.GrokBotService/ListGrokBotAgentSessions` — resolves the `MAIN` session (falling back to the first session or `""`, matching `grokbot-client`).
- `aiserver.v1.GrokBotService/SendGrokBotUserMessage` — sends a user message (`source = GROK_BOT_CLIENT_SURFACE_DESKTOP`) and checks `GrokBotHarnessRefusal` / `REFUSED` delivery.
- `aiserver.v1.GrokBotService/ListGrokBotTranscriptEntries` — fetches recent transcript entries for a bot session.
- `aiserver.v1.GrokBotService/PresignSandBoxStoreReads` — resolves pre-signed URLs when a transcript entry has `body_omitted=true` and `blob_hash` set, then downloads the omitted body over HTTP GET.

Auth HTTP endpoints:

- `GET /auth/poll` (PKCE device login polling against `https://cursor.com/loginDeepControl`).
- `POST /auth/exchange_user_api_key` (implemented in `internal/auth` as `APIKeyStrategy`).

## Stubbed, Out of Scope, or Uncertain

- **Stubbed**: `RefreshTokenStrategy` (`POST /oauth/token`) is stubbed because `/oauth/token` is unconfirmed in the Cursor CLI bundle upstream (matching `grokbot/auth.py` notes).
- **Connect streaming framing**: `EncodeFrame` / `FrameDecoder` (5-byte flags + big-endian length envelopes) are implemented and unit-tested in `internal/connect`, though streaming RPCs (`WatchGrokBotTranscripts`) are not wired to a CLI command in this messaging-core scope.
- **No live network verification**: Commands were verified against local `net/http/httptest` mocks constructed from `proto/aiserver/v1/types.proto` and `tests/fixtures/transcript_sample.json`; no live Cursor credentials exist in this environment.
- **Out of scope**: MCP server mode, `DashboardService/GetMe`, bot create/update/delete, groups/rooms, skills, secrets management, widgets, and sandbox/VNC desktop sessions.
