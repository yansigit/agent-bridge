# BRIEF 15 — Bridge parity: port the Python client's missing surface into agent-bridge

## Why

The Go bridge (this repo) implements ~28 of the GrokBotService RPCs and none of
DashboardService. The original Python client (~/workspace/gbot-go-spec/grokbot-client)
carries the full proto definitions for both services (~180 GrokBotService methods,
~45 DashboardService methods). The user directed on 2026-12-06: add every missing
feature to the Go bridge. Development is done with OpenCode (GLM 5.3 for design-heavy
waves, DeepSeek V4.1 Flash for mechanical waves). Parent (Muse) verifies: build,
tests, and live smoke calls against both accounts.

## Architecture rules (match the existing code)

- Hand-rolled protobuf wire encoding via internal/wire, one typed Client method per
  RPC, following the patterns in internal/grokbot/client.go and agent_manage.go.
  NO generated protobuf code, NO new third-party dependencies.
- DashboardService is a second Connect service: `aiserver.v1.DashboardService`.
  The connect client must address it by service name the same way ServiceGrokBot
  does for GrokBotService (see internal/grokbot/proto.go).
- Field numbers come from the .proto sources in
  ~/workspace/gbot-go-spec/grokbot-client/proto/aiserver/v1/ (DashboardService.proto,
  GrokBotService.proto, types.proto). Never guess a field number; if a message is
  not in the .proto sources, extract it from the Python descriptors and note where.
- CLI conventions: subcommand groups like the existing `admin`/`agent`/`store`;
  `--json` output where the existing commands offer it; errors as RPCError with the
  RPC name; account selection via the existing --account flag.
- Every new RPC gets unit tests with fixture payloads in the existing test style.
  `go build ./...` and `go test ./...` must pass. No secrets in code or tests.
- Read-only first: waves are ordered so query/report RPCs land before mutations.

## Wave 1 — Dashboard: usage, billing, identity (GLM 5.3)

New CLI group `usage` + a `me` command, all on DashboardService:

- `usage sand` → GetSandUsageStatus (empty request). Response fields:
  1 current_period_start (Timestamp), 2 next_reset_timestamp_utc (Timestamp),
  3 usage_percent (double), 5 available_banked_reset_count, 7 has_available_usage,
  8 has_non_zero_included_limit, 15 grok_plan_label (string), 17 cursor_plan_name.
  Human output: percent used, period start, reset time (converted to the local
  timezone of the machine), plan labels, availability. --json passes the decoded
  fields through.
- `usage plan` → GetCurrentPeriodUsage (request: 1 team_id int64 optional,
  2 include_pooled_usage bool). Response: 1 billing_cycle_start (int64 ms),
  2 billing_cycle_end, 3 plan_usage (message; read its fields from types.proto:
  total_spend, included_spend, bonus_spend, limit, remaining, total_percent_used,
  auto_percent_used, api_percent_used), 7 display_message. Amounts are cents;
  display as dollars.
- `usage cycle` → GetMonthlyBillingCycle (1 team_id) → start/end epoch millis.
- `usage events [--from RFC3339] [--to RFC3339]` → GetAggregatedUsageEvents
  (1 team_id, 2 start_date int64 ms, 3 end_date int64 ms, 4 user_id) → totals:
  2 total_input_tokens, 3 total_output_tokens, 4 total_cache_write_tokens,
  5 total_cache_read_tokens, 6 total_cost_cents (double), 8 total_request_cost;
  aggregations (field 1, repeated message) decoded at least to model name + cost
  if the nested type is in types.proto, else counted.
- `usage daily` → GetDailySpendByCategory (fields per DashboardService.proto) →
  per-day totals + effective_limit_cents (field 3).
- `usage limit` → GetHardLimit (1 team_id) → 1 hard_limit, 3 hard_limit_per_user,
  4 per_user_monthly_limit_dollars, 2 no_usage_based_allowed.
- `me` → GetMe (1 team_id, 3 include_mobile_app_status) → auth_id, user_id,
  email, first/last name, team_id, team_name, created_at, is_enterprise_user,
  is_team_admin, public_user_id.

Timestamp fields are google.protobuf.Timestamp messages (1 seconds int64,
2 nanos int32). Reuse or add a small decoder in internal/wire if none exists.

## Wave 2 — Python-client parity (DeepSeek V4.1 Flash)

Everything the Python client's public modules wrap that the CLI lacks:
widgets (RespondGrokBotWidget, DismissGrokBotWidget), secrets write path
(PutGrokBotSecret, SubmitGrokBotSecret, DeleteGrokBotSecret), memory write
(PutGrokBotMemoryShard), automations (DeleteGrokBotAgentAutomation,
SetGrokBotAgentAutomationEnabled), skills (UpdateGrokBotAgentSkill,
PublishGrokBotUserSkillsSnapshot, InvalidateGrokBotUserSkillsCache), transcripts
write (CommitGrokBotTranscriptEntries), chat extras (ReactToGrokBotMessage,
InterruptGrokBotAgentRun, SendGrokBotDraft, DiscardGrokBotDraft, attachment
upload/download chunks), user computers (OpenGrokBotUserComputerRequest,
PollGrokBotUserComputerRequests, SubmitGrokBotUserComputerResponses,
IssueGrokBotUserComputerCredential, CancelGrokBotUserComputerRequest), store
(PresignSandBoxStoreReads, PresignSandBoxStoreWrites, StatSandBoxStoreObject).

## Wave 3 — remaining user-callable RPCs (DeepSeek V4.1 Flash)

Templates CRUD + visibility + versions, user MCP settings
(Get/SetGrokBotUserMcpSettings), runtime settings update, teams
(GetTeams, GetTeamMembers, GetTeamAdminSettingsOrEmptyIfNotInTeam), sand machines
(ListSandMachines, GetSandAccessStatus, GetSandTrialClaimStatus, machine label /
messages-enabled updates), Slack app (install state, install/uninstall/reinstall,
start connect), 1Password connections (state, begin/complete, approve/deny,
always-allow, sync, delete), form vault (list entries/keys, upsert, delete,
submit/dismiss form), virtual card + Stripe (RaiseGrokBotVirtualCard,
ResolveGrokBotVirtualCardApproval, ListGrokBotStripeLinkPaymentMethods),
sandbox lifecycle user-side (EnsureSandBox, RecreateSandBox, ForceRecreateSandBox,
hibernate/restore where user-callable), marketplace public reads, feedback
(VoteGrokBotFeedback), presence, auto-review + credential-request +
local-tool-permission resolution, plugin variables (SetGrokBotAgentPluginVariables,
SetGrokBotAgentPlugins), agent visibility.

## Excluded (documented, not silently dropped)

Host/internal plumbing that a user token cannot meaningfully call: sandbox host
reporting (ReportSandBoxHostState, AdminGetSandBoxHostStatus, AdminUpdateSandBoxHost),
turn-finished notifications (NotifySandAgentTurnFinished), marketplace Internal
admin methods, migration internals (ClearGrokBotHarnessMigrationHoldInternal,
GetGrokBotHarnessMigrationStatusInternal), bulk team sandbox operations and other
Admin* team operations that require team-admin host identity. If the server accepts
the user token for any of these, note it in the wave report; do not build UI for
them speculatively.

## Done means

All waves: `go build ./...`, `go test ./...` green; README command list updated;
a short PARITY-REPORT.md at repo root listing every RPC in both services and its
status (implemented / excluded + reason), generated from the proto method lists
so completeness is checkable.
