# agent-bridge

> **Renamed and merged (2026-11-29).** This repo was `gbot-go`; it now also
> contains the former `muse-cli` as the `muse` command group. One binary:
>
> - `agent-bridge gbot <command>` — the Grok Bot toolset below (formerly `gbot-go`)
> - `agent-bridge muse <command>` — post into Muse (muse.ai) chats from the
>   shell: `status|login|chats|open|read|send` (see `internal/muse`)
>
> Invoked under the name `gbot-go` or `muse-cli` (e.g. via symlink), the
> binary routes to the matching group, so existing scripts keep working.
> Build: `go build -o agent-bridge .`

# gbot-go (the `gbot` group)

Go CLI client for **Grok Bot** cloud agents (`https://api2.cursor.sh`), porting the messaging core wire protocol from `grokbot-client` (`0.51.0` schema) and `grokbot-mcp` using only the Go standard library.

`gbot-go` provides direct 1:1 messaging (`send`, `thread`), shared rooms (`room create`, `room list`, `room send`, `room thread`), durable inbound watching via polling or Connect server streaming (`watch`, `watch --stream`), agent lifecycle management (`agent create`, `update`, `delete`, `main`, `sessions`), and management/store inspection (`admin`, `store`).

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

## Authentication & Multi-Account Support

Credentials are resolved in the following order when `--account` is **not** passed:

1. `~/.config/grokbot-go/cursor-auth.json` (or `$GROKBOT_AUTH_FILE` if set), written with mode `0600` by `gbot-go login`.
2. Cursor host credential files (first valid non-expired token wins):
   - `~/.config/cursor/auth.json`
   - `~/.cursor/auth.json`
   - `~/.cursor/cli-config.json`
3. `$GROKBOT_TOKEN` (raw access JWT).

Optional environment variables:

- `GROKBOT_AUTH_FILE`: override the saved PKCE credential path when `--account` is omitted.
- `GROKBOT_BACKEND`: override the backend URL (default `https://api2.cursor.sh`).
- `GROKBOT_TOKEN`: raw access JWT fallback.

### Named Accounts (`accounts`, `--account`, `login --account`)

Named accounts are registered in `~/.config/grokbot-go/accounts.json` (JSON map of `<name> -> <auth-file-path>`, mode `0600`). Even before `accounts.json` exists, two accounts are predefined:

- `main`: `~/.config/grokbot-go/cursor-auth.json`
- `grok2`: `~/.config/grokbot-go/cursor-auth-grok2.json`

Pass `--account <name>` globally (before or after the command) on any command (`bots`, `send`, `thread`, `watch`, `status`, `computers`, `sandbox`, `room *`, `admin *`, `store *`, `agent *`, `accounts`) to scope that invocation exclusively to the named account's auth file (without falling back to host files or `$GROKBOT_TOKEN`). Passing an unknown account name fails with a list of known account names.

Note: For `admin automations`, bare `--account` remains the boolean flag for `ListGrokBotAccountAutomations`; pass `--account <name>` before `admin` / `automations` (e.g. `gbot-go --account grok2 admin automations --account`) or use `--account=<name>` to select a named account.

```bash
# List known accounts (name, auth file path, exists, signed-in user id; never prints tokens)
gbot-go accounts
gbot-go accounts --json

# Run commands against the second account
gbot-go --account grok2 bots
gbot-go send --account grok2 my-bot "hello"
gbot-go watch --account grok2 --once

# Add and sign into a third account (creates ~/.config/grokbot-go/cursor-auth-work.json
# and registers "work" in ~/.config/grokbot-go/accounts.json)
gbot-go login --account work
gbot-go bots --account work
```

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

# 5. Watch for new messages (polling or Connect server streaming with durable cursor)
gbot-go watch --once
gbot-go watch --bot my-bot --interval 15 --json
gbot-go watch --bot my-bot --from-start --once
gbot-go watch --stream --bot my-bot
gbot-go watch --stream --once --json

# 6. Shared rooms (create, list, send, thread)
gbot-go room create standup --member bot-a --member bot-b
gbot-go room list
gbot-go room send standup "status update?"
gbot-go room thread standup

# 7. Check delivery status of a sent message
gbot-go status <message-id>
gbot-go status --bot my-bot --json <message-id>

# 8. List user computers registered on the account
gbot-go computers
gbot-go computers --json

# 9. Inspect read-only sandbox state for a bot's MAIN session computer
gbot-go sandbox my-bot
gbot-go sandbox --json my-bot

# 10. Management & inspection (`admin`)
gbot-go admin definition my-bot
gbot-go admin todos my-bot
gbot-go admin automations my-bot
gbot-go admin automations --account
gbot-go admin skills my-bot
gbot-go admin skills add my-bot my-skill --file ./SKILL.md
gbot-go admin skills remove my-bot my-skill
gbot-go admin secrets my-bot
gbot-go admin memory my-bot
gbot-go admin plugins my-bot
gbot-go admin capabilities
gbot-go admin templates

# 11. Sandbox object store (`store`)
gbot-go store list my-bot
gbot-go store put my-bot ./local.txt work/remote.txt

# 12. Agent management (`agent`)
gbot-go agent create --name my-bot --instructions-file ./instructions.txt
gbot-go agent create --name my-bot --instructions-file ./instructions.txt --send-instructions
gbot-go agent update my-bot --title "Lead Designer" --description "Design partner"
gbot-go agent delete my-bot
gbot-go agent main my-bot
gbot-go agent sessions my-bot

# 13. Usage, billing and identity (`usage`, `me`; DashboardService)
gbot-go usage sand [--json]
gbot-go usage plan [--team-id N] [--include-pooled] [--json]
gbot-go usage cycle [--team-id N] [--json]
gbot-go usage events [--from RFC3339] [--to RFC3339] [--team-id N] [--user-id N] [--json]
gbot-go usage daily [--from RFC3339] [--to RFC3339] [--group-by model|usage-type] [--spend-type on-demand|included|all] [--team-id N] [--user-id N] [--json]
gbot-go usage limit [--team-id N] [--json]
gbot-go me [--team-id N] [--mobile] [--json]
gbot-go --account grok2 usage plan

# 14. Widgets (`widget`)
gbot-go widget respond my-bot <entry-id> --value approve
gbot-go widget respond --bot my-bot --value approve --session <session-id> <entry-id>
gbot-go widget dismiss my-bot <entry-id> [--session <id>] [--json]
gbot-go widget submit-secret my-bot <entry-id> --value-stdin
gbot-go widget submit-secret my-bot <entry-id> --value-file ./secret.txt --json

# 15. Secrets and memory write path (`admin secrets put|delete`, `admin memory put`)
gbot-go admin secrets put my-bot --name API_KEY --value-stdin
gbot-go admin secrets put --bot my-bot --name API_KEY --description "API key" --value-file ./secret.txt --json
gbot-go admin secrets delete my-bot --name API_KEY
gbot-go admin memory put my-bot --profile-file ./profile.md --log notes=./notes.md --json
gbot-go admin memory put my-bot --profile-stdin

# 16. Automations and skills write path (`admin automations delete|enable|disable`, `admin skills update|publish-snapshot|invalidate-cache`)
gbot-go admin automations delete my-bot <automation-id> [--time-zone America/Chicago]
gbot-go admin automations enable my-bot <automation-id> --json
gbot-go admin automations disable --bot my-bot <automation-id>
gbot-go admin skills update my-bot --name my-skill --content-file ./SKILL.md
gbot-go admin skills publish-snapshot --fingerprint <hex> [--json]
gbot-go admin skills invalidate-cache

# 17. Transcript write (`admin transcript commit`)
gbot-go admin transcript commit my-bot --generation 7 --session <session-id> --file ./transcript.json
gbot-go admin transcript commit --bot my-bot --generation 7 --session <session-id> --file ./transcript.json --json

# 18. Chat extras (`chat`)
gbot-go chat react my-bot <entry-id> <emoji>
gbot-go chat interrupt my-bot --reason "stop"
gbot-go chat draft-send my-bot <entry-id> --email-file ./email.json
gbot-go chat draft-send my-bot <entry-id> --slack-file ./slack.json --json
gbot-go chat draft-discard my-bot <entry-id>
gbot-go chat attach-upload my-bot ./report.pdf --name report.pdf
gbot-go chat attach-read <path> -o ./report.pdf
gbot-go chat attach-read <path> --chunk-size 65536 --json -o out.bin

# 19. User computers (`computers credential|poll|submit|cancel|open`)
gbot-go computers credential <machine-id> [--show] [--json]
gbot-go computers poll <machine-id> --credential-stdin [--ack id,id] [--limit N] [--json]
gbot-go computers submit <machine-id> --credential-file ./cred.txt --frames-file ./frames.json [--json]
gbot-go computers cancel <machine-id> <request-id> [--json]
gbot-go computers open <machine-id> --exec-json '{"type":"exec"}'
gbot-go computers open <machine-id> --download /remote/path [--request-id <id>] [--timeout 30s] [--json]
gbot-go computers open <machine-id> --cancel --idempotency-key <key>

# 20. Store extras (`store stat|get|presign-read`)
gbot-go store stat work/remote.txt [--json]
gbot-go store get work/remote.txt -o ./local.txt [--json]
gbot-go store presign-read work/remote.txt [--show-urls] [--json]
```

### `watch` Command

`gbot-go watch [--stream] [--bot <name>] [--interval <seconds>] [--once] [--json] [--from-start]`

- **Modes**:
  - **Polling (default)**: Polls the `MAIN` (or `GROUP` for a room) session transcript (via `ListGrokBotAgentSessions` / `EnsureSession`) of one bot (`--bot <name>`, resolved by name or ID) or all account bots (when `--bot` is omitted; pass `--include-team` to include team bots).
  - **Streaming (`--stream`)**: Opens `WatchGrokBotTranscripts` over Connect server streaming (`Content-Type: application/connect+proto` with 5-byte length-prefixed envelopes). Reconnects with exponential backoff (`1s`..`15s`) in loop mode (and before `connected.absolute_lifetime_ms` expiry), or exits cleanly when the stream ends in `--once` mode. Hydrates any `body_omitted=true` entries via `PresignSandBoxStoreReads` and handles `cleared` and `cursor_too_old` (resync via `ListGrokBotTranscriptEntries`).
- **Flags**:
  - `--stream`: Use `WatchGrokBotTranscripts` server-streaming RPC instead of polling.
  - `--bot <name>`: Watch only the named bot (or agent ID).
  - `--interval <seconds>`: Polling interval in seconds (default `30`, polling mode).
  - `--once`: Run a single poll cycle (or read a single stream until it closes) and exit `0`.
  - `--json`: Emit one compact JSON object per line (`bot`, `agent_id`, `session_id`, `sender`, `role`, `entry_kind`, `text`, `seq`, `generation`, `entry_id`, `ts_ms`, `widget`) without truncating `text`.
  - `--from-start`: On the first run for a `(bot, session)`, emit existing history (including `replay=true` frames in `--stream` mode) before advancing the cursor (default behavior without `--from-start` initializes the cursor at the tail without flooding history).
  - `--all`: Include entries with empty text (skipped by default).
  - `--include-team`: Include team bots when `--bot` is omitted.
- **Human output**: Emits `[bot] [sender] text` as one line per new entry, collapsing internal newlines and truncating `text` at 200 runes (`...`).
- **Signals**: Handles `SIGINT` and `SIGTERM` cleanly, exiting `0` after persisting cursors for completed polls/frames.

#### Cursor State & Design

- **State file**: `~/.config/grokbot-go/watch-state.json` (written atomically with mode `0600` in a `0700` directory).
- **Per-account isolation & migration**: Version 2 stores cursors partitioned per account under `accounts.<name>.cursors` (`main` by default, `<name>` when `--account <name>` is passed, or the matching/hashed `GROKBOT_AUTH_FILE` key when `--account` is omitted). Existing version 1 `watch-state.json` files without an `accounts` dimension are automatically migrated on load into `accounts.main.cursors`, preserving all cursors so `main` never re-emits history.
- **Keying**: Within each account, cursors are keyed per `(agent_id, session_id)` (`"<agent_id>::<session_id>"`).
- **Cursor identity**: Shares one cursor state across polling and `--stream` sessions so switching modes does not double-emit. Uses `(generation, last_seq)` for transcript deduplication plus `after_updated_seq` (`GrokBotTranscriptCursor.after_updated_seq`) for `WatchGrokBotTranscripts` resume requests. In polling mode, `FetchTranscriptSince` pages backwards via `before_seq` (page size `100`) if more than 100 entries arrive between polls. `last_entry_id` and `last_ts_ms` are also recorded for diagnostics. If `generation` changes, `seq` resets are treated as a new stream rather than suppressed. For entries without a sequence number (`seq == 0`), `watch` falls back to `entry_id` or a SHA-256 content fingerprint tracked in a bounded `recent_keys` window.

### `room` Command

- `gbot-go room create <name> [--member <bot-name>]... [--description <text>] [--json]`
  - Resolves each `--member` bot name via `ListGrokBotAgents`, generates a room UUIDv4, calls `CreateGrokBotRoom` (including `member_agent_ids`; follows up with `SetGrokBotRoomMembers` if the created room response omits `member_agent_ids`), saves `room_id -> name` to `~/.config/grokbot-go/rooms.json` (mode `0600`), and prints the room ID.
- `gbot-go room list [--include-team] [--json]`
  - Calls `ListGrokBotAgents` and filters entries with `kind == GROK_BOT_AGENT_KIND_ROOM`.
- `gbot-go room send <room-id-or-name> <message>` (`--session`, `--message-id`, `--json`)
  - Resolves `<room-id-or-name>` via `~/.config/grokbot-go/rooms.json` and `ListGrokBotAgents` (`kind=ROOM`), resolves the room session (`GROUP` -> `MAIN` -> first -> `viewer_session_id` -> `""`), and calls `SendGrokBotUserMessage`.
- `gbot-go room thread <room-id-or-name>` (`--session`, `--limit`, `--all`, `--json`)
  - Resolves room + session and reads transcript entries via `ListGrokBotTranscriptEntries` (plus `PresignSandBoxStoreReads` for omitted blobs), reusing `thread`'s rendering.

### `agent` Command

- `gbot-go agent create --name <name> --instructions-file <path> [--description <text>] [--send-instructions] [--json]`
  - Calls `CreateGrokBotTemporalAgent` (`harness = TEMPORAL`) **without** the `purpose` field. `--instructions-file` is still required and validated non-empty, and a note is printed confirming the file was **not** attached as preset instructions.
  - Pass `--send-instructions` to send the instructions file's contents as the first message to the newly created agent via the normal send path (`EnsureSession` + `SendGrokBotUserMessage`) and print the resulting `message_id`.
- `gbot-go agent update <name-or-id> [--name <name>] [--description <text>] [--title <text>] [--json]`
  - Fetches the agent first and preserves unchanged fields (including `avatar_shape` and `avatar_color`) when calling `UpdateGrokBotAgent`. `--purpose-file` is rejected because `UpdateGrokBotAgentRequest` has no `purpose` field.
- `gbot-go agent delete <name-or-id> [--json]`
  - Resolves via `ResolveAgentExact` (exact case-sensitive name, exact `"<name> · <title>"` base name, or exact `agent_id`/`id`) and calls `DeleteGrokBotAgent` with the internal `id`.
- `gbot-go agent main [<name>] [--json]`
  - Views or sets the per-account default (`main_agent`) in `~/.config/grokbot-go/config.json` (mode `0600`), used as fallback by `send`, `thread`, `status`, `sandbox`, and `watch`.
- `gbot-go agent sessions <name-or-id> [--json]`
  - Resolves the agent and calls `ListGrokBotAgentSessions` with its `agent_id`.
- `gbot-go agent probe-create [--json]`
  - Diagnostic matrix probing `CreateGrokBotTemporalAgent` / `CreateGrokBotAgent` request variants.

#### Known Platform Limits (Verified Against Live Backend)

- **Temporal create rejects `purpose`**: Calling `CreateGrokBotTemporalAgent` with `purpose` returns HTTP 400. Temporal agents must be created without `purpose`; use `--send-instructions` (or `gbot-go send`) to deliver initial instructions as a message.
- **Update has no `purpose` field**: `UpdateGrokBotAgentRequest` in schema `0.51.0` only carries `id`, `name`, `description`, `title`, `avatar_shape`, and `avatar_color`; role/instructions text cannot be changed via update.
- **Box agents cannot receive messages without a box**: `CreateGrokBotAgent` (`harness = 1`) accepts `purpose`, but box agents refuse `SendGrokBotUserMessage` (`"This Bot is unavailable"`) unless backed by a running desktop sandbox.
- **Title suffix in list responses**: Once an agent has a `title`, `ListGrokBotAgents` formats its `name` as `"<name> · <title>"`. Both `ResolveAgent` and `ResolveAgentExact` match plain `<name>` against `"<name> · <anything>"` while keeping exact full-name matches highest priority.
- **Empty sessions list**: On live `0.51.0`, `ListGrokBotAgentSessions` frequently returns empty even when an agent has an active session (`send`/`thread`/`watch` fall back to `""`).

### `usage` and `me` Commands

The `usage` subcommands and `me` call a **second Connect service**, `aiserver.v1.DashboardService`. The Connect client addresses it by service name exactly the way `GrokBotService` is addressed (see `internal/dashboard`), so the same transport, account selection (`--account`), and error handling apply.

- `gbot-go usage sand [--json]`
  - Calls `GetSandUsageStatus` (empty request) and prints the percent used, period start, next reset time, `grok_plan_label` / `cursor_plan_name`, availability flags, and `available_banked_reset_count`. Also decodes `upgrade_recommendation` (field 9), repeated `upgrade_recommendations` (field 12), and `on_demand_settings` (field 13) via the Wave 4 schemas.
- `gbot-go usage plan [--team-id N] [--include-pooled] [--json]`
  - Calls `GetCurrentPeriodUsage` and prints the billing cycle window, plan usage (total/included/bonus spend, remaining, limit, total/auto/api percent used), and `display_message` when set.
- `gbot-go usage cycle [--team-id N] [--json]`
  - Calls `GetMonthlyBillingCycle` and prints the cycle start/end times and days remaining.
- `gbot-go usage events [--from RFC3339] [--to RFC3339] [--team-id N] [--user-id N] [--json]`
  - Calls `GetAggregatedUsageEvents` and prints token totals (input, output, cache write, cache read), total cost, optional `total_request_cost`, and a per-model-intent table sorted by cost.
- `gbot-go usage daily [--from RFC3339] [--to RFC3339] [--group-by model|usage-type] [--spend-type on-demand|included|all] [--team-id N] [--user-id N] [--json]`
  - Calls `GetDailySpendByCategory` (defaults to the last 30 days when `--from`/`--to` are omitted) and prints per-day totals (local date, spend, tokens) plus `effective_limit` when the response carries it.
- `gbot-go usage limit [--team-id N] [--json]`
  - Calls `GetHardLimit` and prints the team hard limit, per-user limit, monthly per-user limit, and the usage/on-demand-spend policy flags. (`GetHardLimit` values are already dollars per the proto field naming, unlike the cents fields below.)
- `gbot-go me [--team-id N] [--mobile] [--json]`
  - Calls `GetMe` and prints the signed-in identity: auth/user/public IDs, email, name, team id/name, `created_at`, and enterprise/team-admin flags (`--mobile` additionally requests `has_active_mobile_session`).

Output conventions:

- Amounts returned by `plan`, `events`, and `daily` are in **cents**; human output converts them to dollars (e.g. `$12.34`) while `--json` keeps the raw cents fields.
- Times are rendered in the machine's **local timezone** in human output; `--json` emits **UTC RFC3339** (the `*_time` and `*time.Time` fields are UTC) alongside raw epoch-millisecond values.
- RPC failures print `error: <RPC name> -> HTTP <status>...` on stderr and exit `1` (e.g. `error: aiserver.v1.DashboardService/GetMe -> HTTP 401: ...`); flag and usage errors exit `2`.

### Wave 2 write-path commands

These commands wrap **GrokBotService** mutating RPCs (widgets, secrets, memory, automations, skills, transcript write, chat extras, user computers, and store extras), complementing the read-only commands above.

- **Secret material never comes from argv**: secret values, credentials, and profiles are read only from stdin (`--value-stdin` / `--profile-stdin` / `--credential-stdin`) or a file (`--value-file` / `--profile-file` / `--credential-file`), and are never echoed to stdout/stderr. Secret *metadata* (names, descriptions, versions) may be printed; values are not.
- **Redaction by default**: `computers credential` prints the credential as `<redacted, N chars>` and `store presign-read` prints `<redacted>` instead of the presigned URL unless `--show` / `--show-urls` is passed (JSON omits them unless requested).
- **Refusals fail the command**: for accepted/refused mutation RPCs (`widget`, `chat react`/`draft-*`, etc.), a `HarnessRefusal` or `accepted = false` exits `1` and prints the refusal on stderr.
- **Deliberate authorization omission**: `computers open` never sets `authorized_by_standing` / `authorized_by_approval`; there is intentionally no flag to do so.
- **Chunked attachments**: `chat attach-upload` / `chat attach-read` use the chunked `UploadGrokBotAgentAttachmentChunk` / `ReadGrokBotAgentAttachmentChunk` RPCs, with the whole-file SHA-256 sent on the final upload chunk.
- **Unverified against the live backend**: everything in this section was verified against local `net/http/httptest` fixtures only; no live Cursor credentials were used.

### Wave 3 commands

These commands cover the remaining user-callable **GrokBotService** and **DashboardService** RPCs: templates, user MCP/runtime settings, agent plugins/variables and visibility, teams, sand machines, Slack, 1Password, the form vault, virtual cards/Stripe, sandbox recreation, the public marketplace, feedback, and presence.

```
gbot-go team list [--active-only] [--json]
gbot-go team members <team-id> [--json]
gbot-go team admin-settings [--team-id N] [--json]

gbot-go machine list [--json]
gbot-go machine access [--json]
gbot-go machine trial [--json]
gbot-go machine label <machine-id> --label <text> [--json]
gbot-go machine messages get <machine-id> [--json]
gbot-go machine messages set <machine-id> --enabled=true|false [--json]

gbot-go template create --file <json> [--json]
gbot-go template delete <template-id> --yes [--json]
gbot-go template visibility <template-id> --value <enum> [--json]
gbot-go template activate-version --file <json> [--json]
gbot-go template version --file <json> [--json]
gbot-go template for-agent <bot> [--json]
gbot-go template export-policy [--json]
gbot-go template public --file <json> [--json]
gbot-go template import-details --file <json> [--json]
gbot-go template create-agent --file <json> [--json]

gbot-go settings mcp get [--json]
gbot-go settings mcp set --file <json> [--json]
gbot-go settings runtime update --file <json> [--json]

gbot-go admin plugins set <bot> (--file <json> | --stdin) [--json]
gbot-go admin plugins set-variables <bot> (--file <json> | --stdin) [--json]
gbot-go agent visibility <bot> --value <enum> [--json]

gbot-go slack state <bot> [--show-secrets] [--json]
gbot-go slack connect <bot> [--show-url] [--json]
gbot-go slack install <bot> [--file <json>] [--show-secrets] [--json]
gbot-go slack reinstall <bot> [--show-secrets] [--json]
gbot-go slack uninstall <bot> --yes [--json]

gbot-go onepassword state [--json]
gbot-go onepassword begin (--file <json> | --stdin) [--show-secrets] [--json]
gbot-go onepassword complete (--file <json> | --stdin) [--show-secrets] [--json]
gbot-go onepassword sync [--json]
gbot-go onepassword delete <connection-id> --yes [--json]

gbot-go vault keys [--json]
gbot-go vault list [--show-values] [--json]
gbot-go vault upsert (--file <json> | --stdin) [--json]
gbot-go vault delete <entry-id> --yes [--json]
gbot-go vault form submit <bot> <entry-id> (--file <json> | --stdin) [--session <id>] [--platform <enum>] [--json]
gbot-go vault form dismiss <bot> <entry-id> [--session <id>] [--mode <enum>] [--platform <enum>] [--json]

gbot-go card raise (--file <json>) [--show-secrets] [--json]
gbot-go card payment-methods [--show-secrets] [--json]

gbot-go sandbox recreate [--file <json>] --yes [--json]
gbot-go sandbox force-recreate --yes [--json]

gbot-go marketplace list [--category <name>] [--page-size <n>] [--page-token <token>] [--json]
gbot-go marketplace get <slug> [--slug <slug>] [--json]

gbot-go feedback vote (--file <json> | --agent-id <id> --entry-id <id> --action <enum> [--categories <name>]... [--comment <text>] [--session-id <id>]) [--json]

gbot-go presence report --agent-id <id> [--viewing] [--surface <name>] [--json]
```

Safety rules implemented by these commands:

- **Secrets and credentials never come from argv**: complex or sensitive request bodies are read from `--file <path.json>` or `--stdin` (JSON objects keyed by proto field name), never inline on the command line. Sensitive fields (tokens, secrets, codes, keys, passwords, URLs, card numbers, vault values) are redacted by default and only revealed by an explicit `--show*` flag (`--show-secrets`, `--show-url`, `--show-values`).
- **Destructive commands require `--yes`**: `template delete`, `slack uninstall`, `onepassword delete`, `vault delete`, `sandbox recreate`, and `sandbox force-recreate` exit `2` with a usage error unless `--yes` is passed.
- **`--account` applies as everywhere**: all commands resolve credentials through the same global `--account <name>` selection.
- **`--json` prints the decoded message**: with `--json` the decoded map is written as JSON; without it, a readable summary is printed.
- **Schema-driven decoding**: Wave 3 messages are decoded by the schema-driven codec in `internal/wire/schema.go` and surfaced as `map[string]any` keyed by proto field names (printed as sorted `key: value` lines, with nested maps/lists flattened as `key.sub` / `key[i]`).

### Wave 4 commands

These commands add account settings (spending limit, display name, privacy), sandbox listing, agent-to-agent messaging, room member turns, MCP server/config/OAuth/tool management, user plugin and marketplace management, and canvases.

```
gbot-go usage set-limit (--file <json> | --stdin) --yes [--json]

gbot-go user set-name --first <name> --last <name> [--json]
gbot-go user privacy [--inferred <0..4|name>] [--team-id N] [--json]

gbot-go sandbox list [--json]

gbot-go agent message <from-bot> --to <agent-id> (--text <text> | --stdin) [--message-id <id>] [--json]

gbot-go room turn request (--file <json> | --stdin) [--json]
gbot-go room turn cancel --nonce <n> --member <agent-id> [--reason <text>] [--json]
gbot-go room turn deliver (--file <json> | --stdin) [--json]

gbot-go mcp servers [--agent <agent-id>] [--json]
gbot-go mcp config get [--team-id N] [--show-secrets] [--json]
gbot-go mcp config set (--file <json> | --stdin) --yes [--team-id N] [--json]
gbot-go mcp plugin-config <plugin-id> [--show-secrets] [--json]
gbot-go mcp check (--file <json> | --server-id N...) [--show-url] [--json]
gbot-go mcp oauth complete (--file <json> | --stdin) [--show-url] [--json]
gbot-go mcp oauth delete-account --server-id N --account-key <k> --yes [--json]
gbot-go mcp oauth delete-token (--file <json> | --server-url <url> [--account-key <k>]) --yes [--json]
gbot-go mcp oauth rename --server-id N --account-key <k> --new-account-key <k> [--json]
gbot-go mcp oauth validate (--file <json> | --server-url <url>...) [--json]
gbot-go mcp tools list [--server <identifier>...] [--file <json>] [--json]
gbot-go mcp tools exec (--file <json> | --stdin) [--json]

gbot-go plugin install (--file <json> | --stdin) [--show-secrets] [--json]
gbot-go plugin uninstall (--file <json> | --plugin-id N) --yes [--json]
gbot-go plugin update (--file <json> | --stdin) [--show-secrets] [--json]
gbot-go plugin effective [--file <json>] [--show-secrets] [--json]
gbot-go plugin marketplace-plugins [--file <json>] [--search <text>] [--tag <tag>...] [--page-size N] [--page-token T] [--marketplace-id N] [--publisher-id N] [--skip-team-admin-filter] [--exclude-cloud-agent-plugins] [--show-secrets] [--json]
gbot-go plugin marketplaces [--file <json>] [--json]
gbot-go plugin managed-skills [--file <json>] [--json]
gbot-go plugin popularity [--file <json> | --team-id N] [--use-replica] [--json]

gbot-go canvas list [--page-size N] [--page-token T] [--shared-only] [--json]
gbot-go canvas get <store-id> <canvas-id> [--out <path>] [--data-out <path>] [--force] [--json]
```

Safety rules implemented by these commands:

- **Secrets only from files/stdin, redacted by default**: OAuth authorization codes/state (`mcp oauth complete`), MCP config JSON with env/headers (`mcp config set`), MCP tool arguments (`mcp tools exec`), and plugin variables (`plugin install` / `plugin update`) are read only from `--file <path.json>` or `--stdin` (JSON objects keyed by proto field name), never inline on argv. MCP config JSON, OAuth post-auth URLs, MCP auth URLs, and plugin/config variables are printed as redacted placeholders unless the command's `--show-*` flag is passed (`--show-secrets`, `--show-url`).
- **Destructive commands require `--yes`**: `usage set-limit`, `mcp config set`, `mcp oauth delete-account`, `mcp oauth delete-token`, and `plugin uninstall` exit `2` with a usage error unless `--yes` is passed.
- **`agent message` and `room turn` only send/relay**: `agent message` calls `SendGrokBotAgentMessage`; `room turn request|cancel|deliver` call `RequestGrokBotRoomMemberTurn` / `CancelGrokBotRoomMemberTurn` / `DeliverGrokBotRoomMemberTurnResult`. None of them approve, resolve, or authorize any pending request.
- **`canvas get` file writing**: `--out` writes the gzipped render bundle and `--data-out` writes the data JSON; files are created mode `0600`, and an existing file is refused (exit `1`) unless `--force` is passed. With `--json`, byte fields that were written to files are replaced by their byte lengths.
- **`--account` applies as everywhere**: all commands resolve credentials through the same global `--account <name>` selection.
- **`--json` prints the decoded message**: with `--json` the decoded map is written as JSON; without it, a readable summary is printed.
- **Schema-driven decoding**: Wave 4 messages use the same schema-driven codec in `internal/wire/schema.go` and are surfaced as `map[string]any` keyed by proto field names.

## Ported RPCs & Transport

Transport: Connect-RPC over HTTP/POST (`Content-Type: application/proto` for unary, `Content-Type: application/connect+proto` with 5-byte `EncodeFrame`/`FrameDecoder` envelopes for server streaming, `Connect-Protocol-Version: 1`, `User-Agent: connect-es/1.6.1`, `x-cursor-client-type: sand-desktop`, `x-cursor-client-source: sand-desktop`, `x-cursor-client-version: 0.51.0`, `x-ghost-mode: true`, `x-request-id: <uuid>`), with one automatic retry on HTTP `401` / `unauthenticated`.

Ported RPCs on `aiserver.v1.GrokBotService`:

- `aiserver.v1.GrokBotService/ListGrokBotAgents` — lists account (and optionally team) bots and rooms (`kind = GROK_BOT_AGENT_KIND_ROOM`) and resolves names to `agent_id`.
- `aiserver.v1.GrokBotService/CreateGrokBotTemporalAgent` — creates a temporal-harness agent (without `purpose`) for `gbot-go agent create`.
- `aiserver.v1.GrokBotService/CreateGrokBotAgent` — box-harness agent creation probed by `gbot-go agent probe-create`.
- `aiserver.v1.GrokBotService/UpdateGrokBotAgent` — updates agent `name`, `description`, `title`, and avatar fields for `gbot-go agent update`.
- `aiserver.v1.GrokBotService/DeleteGrokBotAgent` — deletes an agent by internal `id` for `gbot-go agent delete`.
- `aiserver.v1.GrokBotService/ListGrokBotAgentSessions` — lists sessions (`gbot-go agent sessions`) and resolves `MAIN` (for bots) or `GROUP` (for rooms), falling back to `viewer_session_id` or `""`.
- `aiserver.v1.GrokBotService/CreateGrokBotRoom` — creates a shared room (`GrokBotAgent` with `kind = ROOM`) with optional `member_agent_ids`.
- `aiserver.v1.GrokBotService/SetGrokBotRoomMembers` — sets room membership (`member_agent_ids`) if needed separately.
- `aiserver.v1.GrokBotService/SendGrokBotUserMessage` — sends a user message (`source = GROK_BOT_CLIENT_SURFACE_DESKTOP`) to a bot or room session and checks `GrokBotHarnessRefusal` / `REFUSED` delivery.
- `aiserver.v1.GrokBotService/ListGrokBotTranscriptEntries` — fetches recent transcript entries for a bot or room session.
- `aiserver.v1.GrokBotService/WatchGrokBotTranscripts` — server-streaming transcript watch (`GrokBotTranscriptWatchFrame`) for `gbot-go watch --stream`.
- `aiserver.v1.GrokBotService/PresignSandBoxStoreReads` — resolves pre-signed URLs when a transcript entry has `body_omitted=true` and `blob_hash` set, then downloads the omitted body over HTTP GET; previously used internally for transcript hydration, now also backs `gbot-go store get` and `gbot-go store presign-read`.
- `aiserver.v1.GrokBotService/GetGrokBotSendStatus` — queries send delivery status (`GrokBotSendStatus`, `echo_entry_id`, `rejection_code`, `accepted_at_ms`) for `gbot-go status`.
- `aiserver.v1.GrokBotService/ListGrokBotUserComputers` — lists `GrokBotUserComputerPresence` entries (`machine_id`, `hello`, `last_seen_at_ms`) for `gbot-go computers`.
- `aiserver.v1.GrokBotService/GetSandBoxRunState` — read-only query returning `SandBoxRunState` and `image_update_available` for `gbot-go sandbox`.
- `aiserver.v1.GrokBotService/EnsureSandBox` — queried without `wake=true` (matching `grokbot/desktop.py`) when `run_state` is `RUNNING`/`STARTING`, when `GetSandBoxRunState` is unavailable, or when `--ensure` is passed; credential fields (`network_token`, `exec_daemon_auth_token`, `gateway_token`) are never stored or printed.
- `aiserver.v1.GrokBotService/AdminGetGrokBotAgentDefinition` — fetches agent identity and definition metadata (`GrokBotAgentDefinitionIdentity` + `GrokBotAgentDefinition`) for `gbot-go admin definition`.
- `aiserver.v1.GrokBotService/ListGrokBotAgentTodos` — lists `agent.v1.TodoItem` entries for `gbot-go admin todos`.
- `aiserver.v1.GrokBotService/ListGrokBotAgentAutomations` / `ListGrokBotAccountAutomations` — lists agent or account automations for `gbot-go admin automations`.
- `aiserver.v1.GrokBotService/ListGrokBotAgentSkills` / `AddGrokBotAgentSkill` / `RemoveGrokBotAgentSkill` — lists, adds, or removes agent skills for `gbot-go admin skills`.
- `aiserver.v1.GrokBotService/ListGrokBotSecrets` — lists secret metadata (`name`, `description`, timestamps; never values) for `gbot-go admin secrets`.
- `aiserver.v1.GrokBotService/ListGrokBotMemoryShards` — lists memory shard metadata (`agent_id`, `harness`, `version`, `profile_bytes`, `log_keys`) for `gbot-go admin memory`.
- `aiserver.v1.GrokBotService/GetGrokBotAgentPlugins` — lists plugins/connectors (with `include_mcp_config=false` and `variables_json`/`mcp_config_json` excluded) for `gbot-go admin plugins`.
- `aiserver.v1.GrokBotService/GetGrokBotRuntimeCapabilities` / `GetGrokBotUserRuntimeSettings` — fetches feature flags and user runtime settings for `gbot-go admin capabilities`.
- `aiserver.v1.GrokBotService/ListGrokBotTemplates` — lists template names/IDs/descriptions for `gbot-go admin templates`.
- `aiserver.v1.GrokBotService/ListSandBoxStoreObjects` — lists sandbox store object paths and sizes for `gbot-go store list`.
- `aiserver.v1.GrokBotService/PresignSandBoxStoreWrites` — presigns object store uploads followed by HTTP PUT in `gbot-go store put`.
- `aiserver.v1.GrokBotService/RespondGrokBotWidget` — answers a bot widget entry with a value (`AckResult` + optional `HarnessRefusal`) for `gbot-go widget respond`.
- `aiserver.v1.GrokBotService/DismissGrokBotWidget` — dismisses a bot widget entry (`AckResult` + optional `HarnessRefusal`) for `gbot-go widget dismiss`.
- `aiserver.v1.GrokBotService/SubmitGrokBotSecret` — submits a secret value for a widget entry, read from stdin/file and never echoed, for `gbot-go widget submit-secret`.
- `aiserver.v1.GrokBotService/PutGrokBotSecret` — creates/updates a secret (name, description, value) and returns metadata (never the value) for `gbot-go admin secrets put`.
- `aiserver.v1.GrokBotService/DeleteGrokBotSecret` — deletes a named secret for `gbot-go admin secrets delete`.
- `aiserver.v1.GrokBotService/PutGrokBotMemoryShard` — writes an agent memory shard (profile body plus `key=file` log entries) and returns the new version for `gbot-go admin memory put`.
- `aiserver.v1.GrokBotService/DeleteGrokBotAgentAutomation` — deletes an agent automation and returns the remaining automations for `gbot-go admin automations delete`.
- `aiserver.v1.GrokBotService/SetGrokBotAgentAutomationEnabled` — enables or disables an agent automation and returns the remaining automations for `gbot-go admin automations enable|disable`.
- `aiserver.v1.GrokBotService/UpdateGrokBotAgentSkill` — updates an agent skill's name/description/content and returns the plugins result for `gbot-go admin skills update`.
- `aiserver.v1.GrokBotService/PublishGrokBotUserSkillsSnapshot` — publishes a user skills snapshot by fingerprint for `gbot-go admin skills publish-snapshot`.
- `aiserver.v1.GrokBotService/InvalidateGrokBotUserSkillsCache` — invalidates the user skills cache for `gbot-go admin skills invalidate-cache`.
- `aiserver.v1.GrokBotService/CommitGrokBotTranscriptEntries` — commits transcript entries/deletes in a generation/session and returns counts plus rejections for `gbot-go admin transcript commit`.
- `aiserver.v1.GrokBotService/ReactToGrokBotMessage` — adds an emoji reaction to a message entry (`AckResult` + optional `HarnessRefusal`) for `gbot-go chat react`.
- `aiserver.v1.GrokBotService/InterruptGrokBotAgentRun` — interrupts an agent run and reports whether one was active for `gbot-go chat interrupt`.
- `aiserver.v1.GrokBotService/SendGrokBotDraft` — sends an email or Slack draft from a JSON file for `gbot-go chat draft-send`.
- `aiserver.v1.GrokBotService/DiscardGrokBotDraft` — discards a draft entry for `gbot-go chat draft-discard`.
- `aiserver.v1.GrokBotService/ReadGrokBotAgentAttachmentChunk` — reads a byte range of an attachment for `gbot-go chat attach-read` (chunked download).
- `aiserver.v1.GrokBotService/UploadGrokBotAgentAttachmentChunk` — uploads an attachment chunk, with the whole-file SHA-256 on the final chunk, for `gbot-go chat attach-upload`.
- `aiserver.v1.GrokBotService/OpenGrokBotUserComputerRequest` — server-streaming request/response frames for `gbot-go computers open` (exec/download/cancel; never sets `authorized_by_standing` / `authorized_by_approval`).
- `aiserver.v1.GrokBotService/PollGrokBotUserComputerRequests` — polls queued computer requests (credential from stdin/file) for `gbot-go computers poll`.
- `aiserver.v1.GrokBotService/SubmitGrokBotUserComputerResponses` — submits computer response frames and returns the accepted count for `gbot-go computers submit`.
- `aiserver.v1.GrokBotService/IssueGrokBotUserComputerCredential` — issues a computer credential (redacted unless `--show`) for `gbot-go computers credential`.
- `aiserver.v1.GrokBotService/CancelGrokBotUserComputerRequest` — cancels a queued computer request for `gbot-go computers cancel`.
- `aiserver.v1.GrokBotService/StatSandBoxStoreObject` — stats an account-scoped store object (`exists`, `etag`, size, last-modified) for `gbot-go store stat`.
- `aiserver.v1.GrokBotService/CreateGrokBotTemplate` — creates a template from a JSON request and returns the template/version for `gbot-go template create`.
- `aiserver.v1.GrokBotService/DeleteGrokBotTemplate` — deletes a template by share ID for `gbot-go template delete`.
- `aiserver.v1.GrokBotService/SetGrokBotTemplateVisibility` — sets template visibility (unspecified/public/team) for `gbot-go template visibility`.
- `aiserver.v1.GrokBotService/ActivateGrokBotTemplateVersion` — activates a template version for `gbot-go template activate-version`.
- `aiserver.v1.GrokBotService/GetGrokBotTemplateVersion` — fetches a template version (active flag, blob key/URL, visibility) for `gbot-go template version`.
- `aiserver.v1.GrokBotService/GetGrokBotTemplateForSourceAgent` — resolves the template derived from a source agent for `gbot-go template for-agent`.
- `aiserver.v1.GrokBotService/GetGrokBotTemplateExportPolicy` — returns the template export policy and team flag for `gbot-go template export-policy`.
- `aiserver.v1.GrokBotService/GetPublicGrokBotTemplate` — fetches a public template plus owner display name for `gbot-go template public`.
- `aiserver.v1.GrokBotService/GetGrokBotTemplateImportDetails` — returns import details (template, blob URL, expected active version, creator) for `gbot-go template import-details`.
- `aiserver.v1.GrokBotService/CreateGrokBotAgentFromTemplate` — creates an agent from a template for `gbot-go template create-agent`.
- `aiserver.v1.GrokBotService/GetGrokBotUserMcpSettings` — fetches user MCP server settings and auto-review instructions for `gbot-go settings mcp get`.
- `aiserver.v1.GrokBotService/SetGrokBotUserMcpSettings` — replaces user MCP settings from a JSON request for `gbot-go settings mcp set`.
- `aiserver.v1.GrokBotService/UpdateGrokBotUserRuntimeSettings` — updates pinned agents, sidebar sections and onboarding flag for `gbot-go settings runtime update`.
- `aiserver.v1.GrokBotService/SetGrokBotAgentPlugins` — replaces an agent's plugins from a JSON request for `gbot-go admin plugins set`.
- `aiserver.v1.GrokBotService/SetGrokBotAgentPluginVariables` — sets an agent plugin's variables (redacted) for `gbot-go admin plugins set-variables`.
- `aiserver.v1.GrokBotService/SetGrokBotAgentVisibility` — sets an agent's owner/team visibility for `gbot-go agent visibility`.
- `aiserver.v1.GrokBotService/GetGrokBotSlackInstallState` — shows Slack install status, workspaces, manifest status and OAuth URL (redacted) for `gbot-go slack state`.
- `aiserver.v1.GrokBotService/StartGrokBotSlackConnect` — starts the Slack connect flow and returns the connect URL (redacted unless `--show-url`) for `gbot-go slack connect`.
- `aiserver.v1.GrokBotService/InstallGrokBotSlackApp` — installs the Slack app for a bot from an optional JSON request for `gbot-go slack install`.
- `aiserver.v1.GrokBotService/ReinstallGrokBotSlackApp` — reinstalls or updates the Slack app for `gbot-go slack reinstall`.
- `aiserver.v1.GrokBotService/UninstallGrokBotSlackApp` — uninstalls the Slack app (requires `--yes`) for `gbot-go slack uninstall`.
- `aiserver.v1.GrokBotService/GetOnePasswordState` — shows 1Password connections and credential items (sensitive fields redacted) for `gbot-go onepassword state`.
- `aiserver.v1.GrokBotService/BeginOnePasswordConnection` — begins a 1Password connection and returns a mint ticket (redacted) for `gbot-go onepassword begin`.
- `aiserver.v1.GrokBotService/CompleteOnePasswordConnection` — completes a 1Password connection from a JSON/stdin request with the service account token (never echoed) for `gbot-go onepassword complete`.
- `aiserver.v1.GrokBotService/SyncOnePasswordConnections` — syncs 1Password connections for `gbot-go onepassword sync`.
- `aiserver.v1.GrokBotService/DeleteOnePasswordConnection` — deletes a 1Password connection by ID (requires `--yes`) for `gbot-go onepassword delete`.
- `aiserver.v1.GrokBotService/ListGrokBotUserFormVaultEntries` — lists form vault entries (values redacted unless `--show-values`) for `gbot-go vault list`.
- `aiserver.v1.GrokBotService/ListGrokBotUserFormVaultKeys` — lists form vault key names for `gbot-go vault keys`.
- `aiserver.v1.GrokBotService/UpsertGrokBotUserFormVaultEntry` — creates or updates a form vault entry from JSON/stdin for `gbot-go vault upsert`.
- `aiserver.v1.GrokBotService/DeleteGrokBotUserFormVaultEntry` — deletes a form vault entry by ID (requires `--yes`) for `gbot-go vault delete`.
- `aiserver.v1.GrokBotService/SubmitGrokBotUserForm` — submits form values (from JSON/stdin) and reports accepted/refusal for `gbot-go vault form submit`.
- `aiserver.v1.GrokBotService/DismissGrokBotUserForm` — dismisses or escalates a user form and reports accepted/refusal for `gbot-go vault form dismiss`.
- `aiserver.v1.GrokBotService/RaiseGrokBotVirtualCard` — raises a virtual card request (approval stays in the app) for `gbot-go card raise`.
- `aiserver.v1.GrokBotService/ListGrokBotStripeLinkPaymentMethods` — lists Stripe Link payment methods (sensitive fields redacted) for `gbot-go card payment-methods`.
- `aiserver.v1.GrokBotService/RecreateSandBox` — recreates the sandbox with optional preserve/force flags (requires `--yes`) for `gbot-go sandbox recreate`.
- `aiserver.v1.GrokBotService/ForceRecreateSandBox` — forcibly recreates the sandbox (requires `--yes`) for `gbot-go sandbox force-recreate`.
- `aiserver.v1.GrokBotService/ListPublicGrokBotMarketplaceListings` — lists public marketplace listings with category/paging filters for `gbot-go marketplace list`.
- `aiserver.v1.GrokBotService/GetPublicGrokBotMarketplaceListing` — fetches one public marketplace listing by slug for `gbot-go marketplace get`.
- `aiserver.v1.GrokBotService/VoteGrokBotFeedback` — votes on a bot message and reports refusals for `gbot-go feedback vote`.
- `aiserver.v1.GrokBotService/ReportGrokBotClientPresence` — reports this CLI as a viewing client for `gbot-go presence report`.
- `aiserver.v1.GrokBotService/ListSandBoxes` — lists sandboxes (`boxes`, each with `running`) for `gbot-go sandbox list`.
- `aiserver.v1.GrokBotService/SendGrokBotAgentMessage` — sends an agent-to-agent message (`from_agent_id`, `to_agent_id`, `message_id`, `text`, `sent_at_ms`) and returns delivery status, target id/name and workflow id for `gbot-go agent message`.
- `aiserver.v1.GrokBotService/RequestGrokBotRoomMemberTurn` — requests a room member turn from a JSON request (room, member, peers, messages, deadline) and returns the dispatch status, member id and workflow id for `gbot-go room turn request`.
- `aiserver.v1.GrokBotService/CancelGrokBotRoomMemberTurn` — cancels a room member turn by `nonce` and `member_agent_id` with an optional reason and reports whether it was delivered for `gbot-go room turn cancel`.
- `aiserver.v1.GrokBotService/DeliverGrokBotRoomMemberTurnResult` — delivers a room member turn result (room, nonce, member, outcome, messages, error) and returns the intake status for `gbot-go room turn deliver`.

Ported RPCs on `aiserver.v1.DashboardService`:

- `aiserver.v1.DashboardService/GetSandUsageStatus` — sand usage status (percent used, period/reset timestamps, plan labels, availability, upgrade recommendations, on-demand settings) for `gbot-go usage sand`.
- `aiserver.v1.DashboardService/GetCurrentPeriodUsage` — current billing-period usage (spend, limits, percent used) for `gbot-go usage plan`.
- `aiserver.v1.DashboardService/GetMonthlyBillingCycle` — monthly billing cycle start/end epoch millis for `gbot-go usage cycle`.
- `aiserver.v1.DashboardService/GetAggregatedUsageEvents` — token/cost totals plus per-model-intent aggregations for `gbot-go usage events`.
- `aiserver.v1.DashboardService/GetDailySpendByCategory` — per-day spend by category with effective limit for `gbot-go usage daily`.
- `aiserver.v1.DashboardService/GetHardLimit` — team/per-user hard-limit settings for `gbot-go usage limit`.
- `aiserver.v1.DashboardService/GetMe` — signed-in identity (auth/user/public IDs, email, team membership) for `gbot-go me`.
- `aiserver.v1.DashboardService/GetTeams` — lists teams (optionally active only) with role, seats and membership type for `gbot-go team list`.
- `aiserver.v1.DashboardService/GetTeamMembers` — lists a team's members (name, email, role, removed flag) for `gbot-go team members`.
- `aiserver.v1.DashboardService/GetTeamAdminSettingsOrEmptyIfNotInTeam` — returns team admin settings, or an empty response when the user is not in a team, for `gbot-go team admin-settings`.
- `aiserver.v1.DashboardService/ListSandMachines` — lists sand machines (machine ID, label, message setting) for `gbot-go machine list`.
- `aiserver.v1.DashboardService/GetSandAccessStatus` — returns sand access status (state, purchase channel, block reason, purchasable tiers) for `gbot-go machine access`.
- `aiserver.v1.DashboardService/GetSandTrialClaimStatus` — returns the sand trial claim status for `gbot-go machine trial`.
- `aiserver.v1.DashboardService/UpdateSandMachineLabel` — updates a machine's label for `gbot-go machine label`.
- `aiserver.v1.DashboardService/GetSandMachineMessagesEnabled` — reports whether messages are enabled for a machine for `gbot-go machine messages get`.
- `aiserver.v1.DashboardService/UpdateSandMachineMessagesEnabled` — enables or disables machine messages for `gbot-go machine messages set`.
- `aiserver.v1.DashboardService/SetHardLimit` — updates team/spending hard-limit settings from a JSON request (requires `--yes`) for `gbot-go usage set-limit`.
- `aiserver.v1.DashboardService/UpdateUserName` — updates the account first/last name for `gbot-go user set-name`.
- `aiserver.v1.DashboardService/GetUserPrivacyMode` — returns the privacy mode, grace-period hours, team-enforcement, migration and partner-data-share flags for `gbot-go user privacy`.
- `aiserver.v1.DashboardService/ListUserCanvases` — lists canvases (`store_id`, `canvas_id`, title, timestamps, visibility) with paging and shared-only filters for `gbot-go canvas list`.
- `aiserver.v1.DashboardService/GetCanvasPayload` — fetches canvas metadata plus the gzipped render bundle and data JSON bytes for `gbot-go canvas get`.
- `aiserver.v1.DashboardService/GetAvailableMcpServers` — lists available MCP servers with scope, plugin, team, account and access metadata for `gbot-go mcp servers`.
- `aiserver.v1.DashboardService/GetMcpConfig` — returns the user/team MCP config JSON (redacted unless `--show-secrets`) and server metadata by name for `gbot-go mcp config get`.
- `aiserver.v1.DashboardService/SetMcpConfig` — replaces the user/team MCP config from a JSON request (requires `--yes`) for `gbot-go mcp config set`.
- `aiserver.v1.DashboardService/GetPluginMcpConfig` — returns a plugin's MCP config JSON (redacted unless `--show-secrets`) and commit SHA for `gbot-go mcp plugin-config`.
- `aiserver.v1.DashboardService/CheckHttpMcpStatus` — checks HTTP MCP server status/auth and returns auth URLs (redacted unless `--show-url`) for `gbot-go mcp check`.
- `aiserver.v1.DashboardService/CompleteMcpOAuth` — completes an MCP OAuth flow from `state_id`/`authorization_code` (read from file/stdin) and returns the account key and post-auth return URL (redacted unless `--show-url`) for `gbot-go mcp oauth complete`.
- `aiserver.v1.DashboardService/DeleteMcpOAuthAccount` — deletes an MCP OAuth account by server ID and account key (requires `--yes`) for `gbot-go mcp oauth delete-account`.
- `aiserver.v1.DashboardService/DeleteMcpOAuthToken` — deletes an MCP OAuth token by server URL/account key or JSON request (requires `--yes`) for `gbot-go mcp oauth delete-token`.
- `aiserver.v1.DashboardService/RenameMcpOAuthAccount` — renames an MCP OAuth account key for `gbot-go mcp oauth rename`.
- `aiserver.v1.DashboardService/ValidateMcpOAuthTokens` — validates MCP OAuth tokens for server URLs/targets and returns per-server validity for `gbot-go mcp oauth validate`.
- `aiserver.v1.DashboardService/ListSandMcpTools` — lists sand MCP servers and tools; tool definitions are carried as raw bytes because `agent.v1.McpToolDefinition` is not in `spec/proto` for `gbot-go mcp tools list`.
- `aiserver.v1.DashboardService/ExecuteSandMcpTool` — executes a sand MCP tool from a JSON request and returns the raw `agent.v1.McpResult` bytes because the type is not in `spec/proto` for `gbot-go mcp tools exec`.
- `aiserver.v1.DashboardService/InstallUserPlugin` — installs a user plugin from a JSON request and returns the install plus plugin (variables redacted unless `--show-secrets`) for `gbot-go plugin install`.
- `aiserver.v1.DashboardService/UninstallUserPlugin` — uninstalls a user plugin by ID or JSON request (requires `--yes`) for `gbot-go plugin uninstall`.
- `aiserver.v1.DashboardService/UpdateUserPluginInstall` — updates a user plugin install (enable state, pinned ref, variables) and returns the install (variables redacted unless `--show-secrets`) for `gbot-go plugin update`.
- `aiserver.v1.DashboardService/GetEffectiveUserPlugins` — lists effective user plugins and marketplaces (configured variables redacted unless `--show-secrets`) for `gbot-go plugin effective`.
- `aiserver.v1.DashboardService/ListMarketplacePlugins` — lists marketplace plugins with search/tag/paging filters (plugin variables redacted unless `--show-secrets`) for `gbot-go plugin marketplace-plugins`.
- `aiserver.v1.DashboardService/ListMarketplaces` — lists plugin marketplaces for `gbot-go plugin marketplaces`.
- `aiserver.v1.DashboardService/GetManagedSkills` — lists managed skills (descriptions, environments, resources; `agent.v1.CustomModeDescriptor` carried as raw bytes) for `gbot-go plugin managed-skills`.
- `aiserver.v1.DashboardService/GetTeamPluginPopularity` — returns per-plugin team member install counts for `gbot-go plugin popularity`.

Auth HTTP endpoints:

- `GET /auth/poll` (PKCE device login polling against `https://cursor.com/loginDeepControl`).
- `POST /auth/exchange_user_api_key` (implemented in `internal/auth` as `APIKeyStrategy`).

## Stubbed, Out of Scope, or Uncertain

- **Stubbed**: `RefreshTokenStrategy` (`POST /oauth/token`) is stubbed because `/oauth/token` is unconfirmed in the Cursor CLI bundle upstream (matching `grokbot/auth.py` notes).
- **Room listing (`room list`)**: There is **no** dedicated `ListGrokBotRooms` RPC in `GrokBotService.proto`. Instead, `CreateGrokBotRoomResponse` and `SetGrokBotRoomMembersResponse` return `GrokBotAgent`, and `GrokBotAgent.kind` includes `GROK_BOT_AGENT_KIND_ROOM = 2` alongside `member_agent_ids` and `people`. `gbot-go room list` therefore calls `ListGrokBotAgents` and filters `kind == ROOM`. If the live backend omits rooms from `ListGrokBotAgents`, `~/.config/grokbot-go/rooms.json` still resolves locally created rooms by name for `room send` and `room thread`.
- **Room send path (`room send`)**: Implemented using `SendGrokBotUserMessage` (`agent_id = <room-id>`, `session_id = <GROUP | MAIN | viewer_session_id | "">`, `source = GROK_BOT_CLIENT_SURFACE_DESKTOP`) rather than `SendGrokBotAgentMessage`. `SendGrokBotAgentMessageRequest` requires `from_agent_id` (agent-to-agent messaging) and has no `session_id`, whereas rooms are `GrokBotAgent` entities (`kind = ROOM`, `viewer_session_id`) and `GrokBotAgentSessionKind` defines `GROK_BOT_AGENT_SESSION_KIND_GROUP = 5`. **Uncertainty**: unverified against the live backend whether `SendGrokBotUserMessage` expects the `GROUP` session ID, `viewer_session_id`, or `""`; pass `--session <id>` to override if needed.
- **Room member turn cancellation (`room cancel` skipped)**: `CancelGrokBotRoomMemberTurnRequest` (`types.proto`) has fields `nonce = 1`, `member_agent_id = 2`, `reason = 3` and no `room_id` field. `nonce` is an internal turn-dispatch correlation token generated for `RequestGrokBotRoomMemberTurn` and is not exposed by `ListGrokBotAgents`, `ListGrokBotAgentSessions`, `ListGrokBotTranscriptEntries`, or `WatchGrokBotTranscripts` (`GrokBotAgentLiveState` only exposes `active_group_member_id`). Because a caller passing `<room-id-or-name> <bot-name>` cannot obtain the active `nonce`, `gbot-go room cancel` is skipped.
- **`status` schema notes (`GetGrokBotSendStatus`)**: `GetGrokBotSendStatusResponse` reports delivery durability (`UNSPECIFIED`, `NOT_FOUND`, `ACCEPTED`, `REJECTED`, `PENDING`, `UNKNOWN_DURABILITY`), `echo_entry_id`, `rejection_code`, and `accepted_at_ms`. It does **not** carry a live turn running/finished flag (`is_running` is only present in `WatchGrokBotTranscripts` streaming events). `GetGrokBotSendStatusRequest` includes `agent_id` and `session_id` alongside `message_id`; pass `--bot <name>` (and optionally `--session <id>`) if the backend requires agent/session scoping, otherwise `agent_id` and `session_id` are sent empty.
- **`computers` schema notes (`ListGrokBotUserComputers`)**: Recovered from `grokbot/_proto/aiserver/v1/GrokBotService_pb2.py`, `types_pb2.py`, and `proto/aiserver/v1/types.proto` (`ListGrokBotUserComputersResponse.computers` -> `GrokBotUserComputerPresence` -> `GrokBotUserComputerHello` + `GrokBotUserComputerCapabilities`). The 0.51.0 descriptor has no separate OS/platform field or online/offline enum field; platform/variant and freshness are represented by `hello.variant`, `hello.standing`, `hello.supervised`, and `last_seen_at_ms`.
- **`sandbox` behavior & schema notes (`GetSandBoxRunState` / `EnsureSandBox`)**: In the 0.51.0 schema, both `GetSandBoxRunStateRequest` and `EnsureSandBoxRequest` are account-level (no `agent_id`/`session_id` fields; `temporal` harness bots run as cloud workflows and have no desktop sandbox). `gbot-go sandbox <bot-name>` resolves the bot and its `MAIN` session, calls `GetSandBoxRunState` first (pure read-only), and only calls `EnsureSandBox` (with `wake` omitted, never `wake=true`) when `run_state` is `RUNNING`/`STARTING` (to obtain `vnc_url` if already present), when `GetSandBoxRunState` returns not-found/unimplemented, or when `--ensure` is passed. **Important**: if `EnsureSandBox` is called directly (via `--ensure` or fallback), `EnsureSandBox` itself may provision/create a sandbox on the backend if none exists. Credential/token fields (`network_token`, `exec_daemon_auth_token`, `gateway_token`) are never stored or printed; `vnc_url` is printed only if already present in the response.
- **`admin definition` schema notes (`AdminGetGrokBotAgentDefinition`)**: `GrokBotService.proto` (0.51.0) exposes `AdminGetGrokBotAgentDefinition` rather than a non-admin `GetGrokBotAgentDefinition` RPC; non-admin tokens may receive `permission_denied` or a `refusal` string. Neither `GrokBotAgentDefinitionIdentity`, `GrokBotAgentDefinition`, nor `GrokBotAgent` contains a `model` field in schema 0.51.0.
- **`admin skills add/remove` notes**: `AddGrokBotAgentSkillRequest` requires a non-empty `content` string alongside optional `name`/`description`, so `gbot-go admin skills add <bot> <name>` requires `--content`, `--file`, or positional `<content>`.
- **`admin secrets` notes (`ListGrokBotSecrets`)**: `ListGrokBotSecretsRequest` carries `string id = 1` (`agent_id`, required on Team Bot accounts per `grokbot/secrets.py` and often returning `permission_denied` on personal accounts). `<bot>` / `--bot` is optional on the CLI (sending `id=""` if omitted). `GrokBotSecret` carries no secret value field, and unknown fields are ignored during decoding.
- **`admin memory` notes (`ListGrokBotMemoryShards`)**: `ListGrokBotMemoryShardsRequest` is empty (account-wide) and no separate read RPC exists in `GrokBotService.proto` (`PutGrokBotMemoryShard` is write-only). `gbot-go admin memory <bot>` filters by `agent_id` and prints metadata only (`profile_bytes`, `log_count`, sorted `log_keys`) without dumping shard contents.
- **`admin plugins` notes (`GetGrokBotAgentPlugins`)**: Read-only (`SetGrokBotAgentPlugins` / `SetGrokBotAgentPluginVariables` are omitted). Calls with `include_mcp_config=false` and excludes `variables_json` and `mcp_config_json` from the decoded output struct to prevent secret leakage.
- **`store list` / `store put` schema notes (`ListSandBoxStoreObjects` / `PresignSandBoxStoreWrites`)**: Both requests are account-scoped in schema 0.51.0 (no `agent_id` or `session_id` field, matching `GetSandBoxRunState` / `EnsureSandBox` / `PresignSandBoxStoreReads`). `gbot-go store` resolves `<bot>` and its `MAIN` session (rejecting `temporal` harness bots), and `store put` supports single-PUT presigned URLs only (returning an error if the server responds with a `multipart`-only instruction instead of a PUT `url`, since `CompleteSandBoxStoreMultipartWrites` is not implemented).
- **Wave 4 proto gaps**: `agent.v1.McpResult`, `agent.v1.McpToolDefinition`, and `agent.v1.CustomModeDescriptor` are not present in `spec/proto`, so those fields are carried as raw bytes (base64-encoded in `--json`); `SandBoxDescriptor` has only field 2 (`running`) in `spec/proto`.
- **No live network verification**: Commands were verified against local `net/http/httptest` mocks constructed from `proto/aiserver/v1/GrokBotService.proto`, `proto/aiserver/v1/types.proto`, `grokbot/_proto/aiserver/v1/*_pb2.py`, and `tests/fixtures/transcript_sample.json`; no live Cursor credentials were used.
- **Out of scope**: MCP server mode, `room cancel`, `SetGrokBotAgentPlugins`, multipart store uploads, and interactive VNC/RFB streaming.
- **Wave 3 intentionally not implemented**: approval-resolution RPCs (e.g. `ResolveGrokBotVirtualCardApproval` and other auto-review/credential-request/local-tool-permission resolution methods), host/internal plumbing (sandbox host reporting, turn-finished notifications, migration internals, marketplace internal admin methods), and `Admin*` team operations are intentionally excluded. See `PARITY-REPORT.md` for the per-RPC status and reasons.
