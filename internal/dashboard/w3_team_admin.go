package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for GetTeamAdminSettingsOrEmptyIfNotInTeam. Field numbers come from
// spec/proto/aiserver/v1/types.proto. Declarations are ordered dependencies
// first so message references are initialized before use.

var schemaDataRetentionPolicy_Indefinite = &wire.Schema{Name: "DataRetentionPolicy.Indefinite", Fields: []wire.FieldSpec{}}

var schemaDataRetentionPolicy_Limited = &wire.Schema{Name: "DataRetentionPolicy.Limited", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hours", Kind: wire.KUint32},
}}

var schemaDataRetentionPolicy = &wire.Schema{Name: "DataRetentionPolicy", Fields: []wire.FieldSpec{
	{Num: 1, Name: "indefinite", Kind: wire.KMessage, Msg: schemaDataRetentionPolicy_Indefinite},
	{Num: 2, Name: "limited", Kind: wire.KMessage, Msg: schemaDataRetentionPolicy_Limited},
}}

var schemaAutoRunSandboxingControls = &wire.Schema{Name: "AutoRunSandboxingControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "sandboxing", Kind: wire.KEnum},
	{Num: 2, Name: "sandbox_networking", Kind: wire.KEnum},
	{Num: 3, Name: "sandbox_git", Kind: wire.KEnum},
	{Num: 4, Name: "sandbox_read_boundary", Kind: wire.KEnum},
	{Num: 5, Name: "sandbox_read_allowlist_paths", Kind: wire.KString, Repeated: true},
}}

var schemaAdminCommandDenylist = &wire.Schema{Name: "AdminCommandDenylist", Fields: []wire.FieldSpec{
	{Num: 1, Name: "rules", Kind: wire.KString, Repeated: true},
}}

var schemaAutoRunControls = &wire.Schema{Name: "AutoRunControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "allowed", Kind: wire.KString, Repeated: true},
	{Num: 3, Name: "blocked", Kind: wire.KString, Repeated: true},
	{Num: 4, Name: "disable_mcp_auto_run", Kind: wire.KBool},
	{Num: 5, Name: "delete_file_protection", Kind: wire.KBool},
	{Num: 6, Name: "enable_run_everything", Kind: wire.KBool},
	{Num: 7, Name: "mcp_tool_allowlist", Kind: wire.KString, Repeated: true},
	{Num: 8, Name: "sandboxing_controls", Kind: wire.KMessage, Msg: schemaAutoRunSandboxingControls},
	{Num: 9, Name: "browser_protection", Kind: wire.KBool},
	{Num: 10, Name: "enable_smart_auto", Kind: wire.KBool, Optional: true},
	{Num: 11, Name: "enable_allowlist_mode", Kind: wire.KBool, Optional: true},
	{Num: 12, Name: "admin_command_denylist", Kind: wire.KMessage, Msg: schemaAdminCommandDenylist},
}}

var schemaCursorIgnoreControls = &wire.Schema{Name: "CursorIgnoreControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hierarchical_enabled", Kind: wire.KBool},
	{Num: 2, Name: "ignore_symlinks", Kind: wire.KBool},
}}

var schemaAllowedMCPServer = &wire.Schema{Name: "AllowedMCPServer", Fields: []wire.FieldSpec{
	{Num: 1, Name: "command", Kind: wire.KString, Optional: true},
	{Num: 2, Name: "server_url", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "name", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "network_allowlist", Kind: wire.KString, Repeated: true},
	{Num: 5, Name: "tool_allowlist", Kind: wire.KString, Repeated: true},
	{Num: 6, Name: "network_mode", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "tool_allowlist_mode", Kind: wire.KString, Optional: true},
}}

var schemaAllowedMCPConfiguration = &wire.Schema{Name: "AllowedMCPConfiguration", Fields: []wire.FieldSpec{
	{Num: 1, Name: "disable_all", Kind: wire.KBool, Optional: true},
	{Num: 2, Name: "allowed_mcp_servers", Kind: wire.KMessage, Repeated: true, Msg: schemaAllowedMCPServer},
	{Num: 3, Name: "require_mcp_servers_in_team_network_allowlist", Kind: wire.KBool, Optional: true},
	{Num: 4, Name: "allow_user_override_mcp_servers", Kind: wire.KBool, Optional: true},
	{Num: 10, Name: "denied_mcp_servers", Kind: wire.KMessage, Repeated: true, Msg: schemaAllowedMCPServer},
	{Num: 11, Name: "enable_cursor_cloud_mcp", Kind: wire.KBool, Optional: true},
}}

var schemaTeamAdminModelRef_ModelParameterValue = &wire.Schema{Name: "TeamAdminModelRef.ModelParameterValue", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "value", Kind: wire.KString},
}}

var schemaTeamAdminModelRef = &wire.Schema{Name: "TeamAdminModelRef", Fields: []wire.FieldSpec{
	{Num: 1, Name: "model_id", Kind: wire.KString},
	{Num: 2, Name: "parameters", Kind: wire.KMessage, Repeated: true, Msg: schemaTeamAdminModelRef_ModelParameterValue},
}}

var schemaTeamAdminNewChatModelResetRule = &wire.Schema{Name: "TeamAdminNewChatModelResetRule", Fields: []wire.FieldSpec{
	{Num: 1, Name: "source_model", Kind: wire.KMessage, Msg: schemaTeamAdminModelRef},
	{Num: 2, Name: "target_model", Kind: wire.KMessage, Msg: schemaTeamAdminModelRef},
}}

var schemaTeamAdminNewChatModelResetSettings = &wire.Schema{Name: "TeamAdminNewChatModelResetSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "rules", Kind: wire.KMessage, Repeated: true, Msg: schemaTeamAdminNewChatModelResetRule},
}}

var schemaModelAllowlistParameterRestriction = &wire.Schema{Name: "ModelAllowlistParameterRestriction", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowed_values", Kind: wire.KString, Repeated: true},
}}

var schemaModelAllowlistParameterGrant = &wire.Schema{Name: "ModelAllowlistParameterGrant", Fields: []wire.FieldSpec{
	{Num: 1, Name: "granted_values", Kind: wire.KString, Repeated: true},
}}

var schemaModelAllowlistModelEntry = &wire.Schema{Name: "ModelAllowlistModelEntry", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "parameter_restrictions", Kind: wire.KMapStringMessage, Msg: schemaModelAllowlistParameterRestriction},
	{Num: 3, Name: "parameter_grants", Kind: wire.KMapStringMessage, Msg: schemaModelAllowlistParameterGrant},
	{Num: 4, Name: "default_parameter_values", Kind: wire.KMessage, Repeated: true, Msg: schemaTeamAdminModelRef_ModelParameterValue},
}}

var schemaModelAllowlistProviderEntry = &wire.Schema{Name: "ModelAllowlistProviderEntry", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "models", Kind: wire.KMapStringMessage, Msg: schemaModelAllowlistModelEntry},
}}

var schemaModelAllowlistByokEntry = &wire.Schema{Name: "ModelAllowlistByokEntry", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "models", Kind: wire.KString, Repeated: true},
}}

var schemaModelAllowlistByok = &wire.Schema{Name: "ModelAllowlistByok", Fields: []wire.FieldSpec{
	{Num: 1, Name: "openai", Kind: wire.KMessage, Optional: true, Msg: schemaModelAllowlistByokEntry},
	{Num: 2, Name: "anthropic", Kind: wire.KMessage, Optional: true, Msg: schemaModelAllowlistByokEntry},
	{Num: 3, Name: "google", Kind: wire.KMessage, Optional: true, Msg: schemaModelAllowlistByokEntry},
	{Num: 4, Name: "azure", Kind: wire.KMessage, Optional: true, Msg: schemaModelAllowlistByokEntry},
	{Num: 5, Name: "bedrock", Kind: wire.KMessage, Optional: true, Msg: schemaModelAllowlistByokEntry},
}}

var schemaFirstPartyPendingModel = &wire.Schema{Name: "FirstPartyPendingModel", Fields: []wire.FieldSpec{
	{Num: 1, Name: "mcid", Kind: wire.KString},
	{Num: 2, Name: "enables_at", Kind: wire.KInt64, Optional: true},
}}

var schemaModelAllowlist = &wire.Schema{Name: "ModelAllowlist", Fields: []wire.FieldSpec{
	{Num: 1, Name: "new_provider_default", Kind: wire.KEnum},
	{Num: 2, Name: "new_model_default", Kind: wire.KEnum},
	{Num: 3, Name: "providers", Kind: wire.KMapStringMessage, Msg: schemaModelAllowlistProviderEntry},
	{Num: 4, Name: "byok", Kind: wire.KMessage, Optional: true, Msg: schemaModelAllowlistByok},
	{Num: 5, Name: "new_model_default_enabled_at", Kind: wire.KInt64, Optional: true},
	{Num: 6, Name: "new_first_party_model_default", Kind: wire.KEnum, Optional: true},
	{Num: 7, Name: "can_set_first_party_default_manually", Kind: wire.KBool, Optional: true},
	{Num: 8, Name: "new_first_party_model_default_enabled_at", Kind: wire.KInt64, Optional: true},
	{Num: 9, Name: "first_party_pending_models", Kind: wire.KMessage, Repeated: true, Msg: schemaFirstPartyPendingModel},
}}

var schemaBackgroundAgentSettings = &wire.Schema{Name: "BackgroundAgentSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowlist", Kind: wire.KString, Repeated: true},
	{Num: 2, Name: "allowlist_config", Kind: wire.KEnum},
	{Num: 3, Name: "team_followup_enabled", Kind: wire.KBool},
	{Num: 4, Name: "auto_create_pr", Kind: wire.KEnum},
	{Num: 5, Name: "pr_review_open_destination", Kind: wire.KEnum},
	{Num: 6, Name: "require_private_workers", Kind: wire.KBool, Optional: true},
	{Num: 7, Name: "github_artifact_posting", Kind: wire.KEnum},
	{Num: 8, Name: "team_followup_enabled_v2", Kind: wire.KEnum, Optional: true},
	{Num: 9, Name: "enable_long_running_agent_mode", Kind: wire.KBool, Optional: true},
	{Num: 10, Name: "egress_protection_mode", Kind: wire.KEnum},
	{Num: 11, Name: "lock_egress_protection_mode", Kind: wire.KBool, Optional: true},
	{Num: 12, Name: "enable_cloud_agent_testing", Kind: wire.KBool, Optional: true},
	{Num: 13, Name: "restrict_team_secrets_to_admins", Kind: wire.KBool, Optional: true},
	{Num: 14, Name: "enable_automations", Kind: wire.KBool, Optional: true},
	{Num: 15, Name: "allow_vm_sharing", Kind: wire.KBool, Optional: true},
	{Num: 16, Name: "allow_private_workers", Kind: wire.KBool, Optional: true},
	{Num: 17, Name: "public_artifact_sharing", Kind: wire.KEnum, Optional: true},
	{Num: 18, Name: "ci_failure_followup_enabled", Kind: wire.KBool, Optional: true},
	{Num: 19, Name: "data_retention", Kind: wire.KMessage, Msg: schemaDataRetentionPolicy},
	{Num: 20, Name: "restrict_team_environment_writes_to_admins", Kind: wire.KBool, Optional: true},
	{Num: 21, Name: "allow_remote_control", Kind: wire.KBool, Optional: true},
	{Num: 22, Name: "allow_private_worker_github_token_mint", Kind: wire.KBool, Optional: true},
	{Num: 23, Name: "allow_private_worker_secret_sync", Kind: wire.KBool, Optional: true},
	{Num: 24, Name: "disable_cloud_agents_in_sand", Kind: wire.KBool, Optional: true},
	{Num: 25, Name: "automation_default_visibility", Kind: wire.KEnum, Optional: true},
}}

var schemaCliSettings = &wire.Schema{Name: "CliSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowlist", Kind: wire.KString, Repeated: true},
	{Num: 2, Name: "allowlist_config", Kind: wire.KEnum},
	{Num: 3, Name: "disable_headless", Kind: wire.KBool},
}}

var schemaMCPControls = &wire.Schema{Name: "MCPControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "allowed_tools", Kind: wire.KString, Repeated: true},
}}

var schemaPromptDeeplinkControls = &wire.Schema{Name: "PromptDeeplinkControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
}}

var schemaCommandDeeplinkControls = &wire.Schema{Name: "CommandDeeplinkControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
}}

var schemaDeeplinkControls = &wire.Schema{Name: "DeeplinkControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "allow_public_deeplinks", Kind: wire.KBool},
}}

var schemaGithubIntegrationSettings = &wire.Schema{Name: "GithubIntegrationSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hidden", Kind: wire.KBool},
}}

var schemaSlackIntegrationSettings = &wire.Schema{Name: "SlackIntegrationSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hidden", Kind: wire.KBool},
}}

var schemaLinearIntegrationSettings = &wire.Schema{Name: "LinearIntegrationSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hidden", Kind: wire.KBool},
}}

var schemaWorkspaceTrustControls = &wire.Schema{Name: "WorkspaceTrustControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
}}

var schemaGitlabIntegrationSettings = &wire.Schema{Name: "GitlabIntegrationSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hidden", Kind: wire.KBool},
}}

var schemaSharedConversationSettings = &wire.Schema{Name: "SharedConversationSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "allowed_visibilities", Kind: wire.KEnum, Repeated: true},
	{Num: 3, Name: "allow_public_indexing", Kind: wire.KBool, Optional: true},
}}

var schemaCursorBlameSettings = &wire.Schema{Name: "CursorBlameSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
}}

var schemaExtensionSigningSettings = &wire.Schema{Name: "ExtensionSigningSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "verification_enabled", Kind: wire.KBool},
}}

var schemaFirstPartyPluginConfiguration = &wire.Schema{Name: "FirstPartyPluginConfiguration", Fields: []wire.FieldSpec{
	{Num: 1, Name: "mode", Kind: wire.KEnum},
	{Num: 2, Name: "allowed_plugin_ids", Kind: wire.KString, Repeated: true},
}}

var schemaAttributionControls = &wire.Schema{Name: "AttributionControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "disable_attribution", Kind: wire.KBool},
}}

var schemaGlassSettings = &wire.Schema{Name: "GlassSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowed_user_ids", Kind: wire.KInt32, Repeated: true},
	{Num: 2, Name: "allow_all_team_members", Kind: wire.KBool, Optional: true},
}}

var schemaJiraIntegrationSettings = &wire.Schema{Name: "JiraIntegrationSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hidden", Kind: wire.KBool},
}}

var schemaPullRequestPreferences = &wire.Schema{Name: "PullRequestPreferences", Fields: []wire.FieldSpec{
	{Num: 1, Name: "pr_review_open_destination", Kind: wire.KEnum},
}}

var schemaBrowserAccessControl = &wire.Schema{Name: "BrowserAccessControl", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowlist", Kind: wire.KString, Repeated: true},
	{Num: 2, Name: "allowlist_config", Kind: wire.KEnum},
}}

var schemaBrowserSettings = &wire.Schema{Name: "BrowserSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "access_control", Kind: wire.KMessage, Msg: schemaBrowserAccessControl},
}}

var schemaSharedCanvasSettings = &wire.Schema{Name: "SharedCanvasSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
}}

var schemaExtensionInstallCooldownSettings = &wire.Schema{Name: "ExtensionInstallCooldownSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "cooldown_hours", Kind: wire.KInt32},
}}

var schemaAutoReviewInstructions = &wire.Schema{Name: "AutoReviewInstructions", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allow_instructions", Kind: wire.KString, Repeated: true},
	{Num: 2, Name: "block_instructions", Kind: wire.KString, Repeated: true},
}}

var schemaPublicProfileSettings = &wire.Schema{Name: "PublicProfileSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "public_visibility_allowed", Kind: wire.KBool},
	{Num: 2, Name: "policy", Kind: wire.KString},
}}

var schemaBitbucketIntegrationSettings = &wire.Schema{Name: "BitbucketIntegrationSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "hidden", Kind: wire.KBool},
}}

var schemaLlmGatewayRoutedModelEntry = &wire.Schema{Name: "LlmGatewayRoutedModelEntry", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
}}

var schemaLlmGatewayRoutingProviderEntry = &wire.Schema{Name: "LlmGatewayRoutingProviderEntry", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "models", Kind: wire.KMapStringMessage, Msg: schemaLlmGatewayRoutedModelEntry},
}}

var schemaLlmGatewayRouting = &wire.Schema{Name: "LlmGatewayRouting", Fields: []wire.FieldSpec{
	{Num: 1, Name: "providers", Kind: wire.KMapStringMessage, Msg: schemaLlmGatewayRoutingProviderEntry},
}}

var schemaLlmGatewayTeamCredentialStatus = &wire.Schema{Name: "LlmGatewayTeamCredentialStatus", Fields: []wire.FieldSpec{
	{Num: 1, Name: "configured", Kind: wire.KBool},
}}

var schemaLlmGatewaySettings = &wire.Schema{Name: "LlmGatewaySettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 2, Name: "endpoints", Kind: wire.KMapStringString},
	{Num: 3, Name: "audience", Kind: wire.KString},
	{Num: 4, Name: "routing", Kind: wire.KMessage, Msg: schemaLlmGatewayRouting},
	{Num: 5, Name: "can_enable", Kind: wire.KBool},
	{Num: 6, Name: "auth_mode", Kind: wire.KEnum},
	{Num: 7, Name: "team_credential_status", Kind: wire.KMessage, Msg: schemaLlmGatewayTeamCredentialStatus},
	{Num: 8, Name: "credential_source_strategy", Kind: wire.KEnum},
	{Num: 9, Name: "outbound_model_prefixes", Kind: wire.KMapStringString},
	{Num: 10, Name: "outbound_model_rewrites", Kind: wire.KMapStringString},
}}

var schemaLocalToolControls = &wire.Schema{Name: "LocalToolControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "permission_ceiling", Kind: wire.KEnum},
}}

var schemaSandActionAuditSettings = &wire.Schema{Name: "SandActionAuditSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool, Optional: true},
}}

var schemaSandOnboardingState = &wire.Schema{Name: "SandOnboardingState", Fields: []wire.FieldSpec{
	{Num: 1, Name: "completed", Kind: wire.KBool},
	{Num: 2, Name: "seen", Kind: wire.KBool},
	{Num: 3, Name: "checked_setup_checklist_items", Kind: wire.KString, Repeated: true},
	{Num: 4, Name: "skipped_setup_checklist_items", Kind: wire.KString, Repeated: true},
	{Num: 5, Name: "has_ever_completed", Kind: wire.KBool},
}}

var schemaSandNetworkControls = &wire.Schema{Name: "SandNetworkControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "egress_mode", Kind: wire.KEnum},
	{Num: 2, Name: "allowlist", Kind: wire.KString, Repeated: true},
	{Num: 3, Name: "locked", Kind: wire.KBool},
}}

var schemaUserAgentStoreSkillsSyncSettings = &wire.Schema{Name: "UserAgentStoreSkillsSyncSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowed", Kind: wire.KBool},
}}

var schemaAutoReviewRunModeReset = &wire.Schema{Name: "AutoReviewRunModeReset", Fields: []wire.FieldSpec{
	{Num: 1, Name: "issued_at_ms", Kind: wire.KInt64},
}}

var schemaSandAutoReviewControls = &wire.Schema{Name: "SandAutoReviewControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enforce_enabled", Kind: wire.KBool, Optional: true},
	{Num: 2, Name: "allow_instructions", Kind: wire.KString, Repeated: true},
	{Num: 3, Name: "block_instructions", Kind: wire.KString, Repeated: true},
	{Num: 4, Name: "update_instructions", Kind: wire.KBool, Optional: true},
}}

var schemaPrivateInferenceSettings = &wire.Schema{Name: "PrivateInferenceSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool},
	{Num: 4, Name: "can_enable", Kind: wire.KBool},
}}

var schemaRemoteControlV2Policy = &wire.Schema{Name: "RemoteControlV2Policy", Fields: []wire.FieldSpec{
	{Num: 1, Name: "enabled", Kind: wire.KBool, Optional: true},
	{Num: 2, Name: "automatic_registration_enabled", Kind: wire.KBool, Optional: true},
	{Num: 3, Name: "available", Kind: wire.KBool, Optional: true},
	{Num: 4, Name: "automatic_registration_released", Kind: wire.KBool, Optional: true},
	{Num: 5, Name: "remote_control_denying_org_name", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "automatic_registration_denying_org_name", Kind: wire.KString, Optional: true},
}}

var schemaSandLocalEgressControls = &wire.Schema{Name: "SandLocalEgressControls", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowed", Kind: wire.KBool, Optional: true},
}}

var schemaGetTeamAdminSettingsRequest = &wire.Schema{Name: "GetTeamAdminSettingsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "team_id", Kind: wire.KInt32, Optional: true},
}}

var schemaGetTeamAdminSettingsResponse = &wire.Schema{Name: "GetTeamAdminSettingsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "allowed_models", Kind: wire.KString, Repeated: true},
	{Num: 2, Name: "blocked_models", Kind: wire.KString, Repeated: true},
	{Num: 3, Name: "auto_run_controls", Kind: wire.KMessage, Msg: schemaAutoRunControls},
	{Num: 4, Name: "cursor_ignore_controls", Kind: wire.KMessage, Msg: schemaCursorIgnoreControls},
	{Num: 5, Name: "dot_cursor_protection", Kind: wire.KBool},
	{Num: 6, Name: "allowed_mcp_configuration", Kind: wire.KMessage, Optional: true, Msg: schemaAllowedMCPConfiguration},
	{Num: 7, Name: "background_agent_settings", Kind: wire.KMessage, Optional: true, Msg: schemaBackgroundAgentSettings},
	{Num: 8, Name: "cli_settings", Kind: wire.KMessage, Optional: true, Msg: schemaCliSettings},
	{Num: 9, Name: "mcp_controls", Kind: wire.KMessage, Optional: true, Msg: schemaMCPControls},
	{Num: 10, Name: "prompt_deeplink_controls", Kind: wire.KMessage, Optional: true, Msg: schemaPromptDeeplinkControls},
	{Num: 11, Name: "command_deeplink_controls", Kind: wire.KMessage, Optional: true, Msg: schemaCommandDeeplinkControls},
	{Num: 12, Name: "deeplink_controls", Kind: wire.KMessage, Optional: true, Msg: schemaDeeplinkControls},
	{Num: 13, Name: "github_integration_settings", Kind: wire.KMessage, Optional: true, Msg: schemaGithubIntegrationSettings},
	{Num: 14, Name: "slack_integration_settings", Kind: wire.KMessage, Optional: true, Msg: schemaSlackIntegrationSettings},
	{Num: 15, Name: "linear_integration_settings", Kind: wire.KMessage, Optional: true, Msg: schemaLinearIntegrationSettings},
	{Num: 16, Name: "workspace_trust_controls", Kind: wire.KMessage, Optional: true, Msg: schemaWorkspaceTrustControls},
	{Num: 17, Name: "gitlab_integration_settings", Kind: wire.KMessage, Optional: true, Msg: schemaGitlabIntegrationSettings},
	{Num: 18, Name: "browser_features", Kind: wire.KBool, Optional: true},
	{Num: 19, Name: "byok_disabled", Kind: wire.KBool, Optional: true},
	{Num: 20, Name: "dashboard_analytics_requires_admin", Kind: wire.KBool, Optional: true},
	{Num: 21, Name: "shared_conversation_settings", Kind: wire.KMessage, Optional: true, Msg: schemaSharedConversationSettings},
	{Num: 22, Name: "allowed_extensions", Kind: wire.KString, Optional: true},
	{Num: 23, Name: "browser_origin_allowlist", Kind: wire.KString, Repeated: true},
	{Num: 24, Name: "disable_conversation_insights", Kind: wire.KBool, Optional: true},
	{Num: 25, Name: "cursor_blame_settings", Kind: wire.KMessage, Optional: true, Msg: schemaCursorBlameSettings},
	{Num: 26, Name: "network_denylist", Kind: wire.KString, Repeated: true},
	{Num: 27, Name: "network_allowlist", Kind: wire.KString, Repeated: true},
	{Num: 28, Name: "extension_signing_settings", Kind: wire.KMessage, Optional: true, Msg: schemaExtensionSigningSettings},
	{Num: 29, Name: "enforce_invite_domain_on_accept", Kind: wire.KBool, Optional: true},
	{Num: 30, Name: "first_party_plugin_configuration", Kind: wire.KMessage, Optional: true, Msg: schemaFirstPartyPluginConfiguration},
	{Num: 31, Name: "attribution_controls", Kind: wire.KMessage, Optional: true, Msg: schemaAttributionControls},
	{Num: 32, Name: "allow_third_party_plugin_imports", Kind: wire.KBool, Optional: true},
	{Num: 33, Name: "glass_settings", Kind: wire.KMessage, Optional: true, Msg: schemaGlassSettings},
	{Num: 34, Name: "new_chat_model_reset_settings", Kind: wire.KMessage, Optional: true, Msg: schemaTeamAdminNewChatModelResetSettings},
	{Num: 35, Name: "model_allowlist", Kind: wire.KMessage, Optional: true, Msg: schemaModelAllowlist},
	{Num: 36, Name: "jira_integration_settings", Kind: wire.KMessage, Optional: true, Msg: schemaJiraIntegrationSettings},
	{Num: 37, Name: "pull_request_preferences", Kind: wire.KMessage, Optional: true, Msg: schemaPullRequestPreferences},
	{Num: 38, Name: "browser_settings", Kind: wire.KMessage, Optional: true, Msg: schemaBrowserSettings},
	{Num: 39, Name: "cloud_agent_egress_allowlist", Kind: wire.KString, Repeated: true},
	{Num: 40, Name: "mirror_sandbox_allowlist_for_egress", Kind: wire.KBool, Optional: true},
	{Num: 41, Name: "remote_permissions_file_path", Kind: wire.KString, Optional: true},
	{Num: 42, Name: "shared_canvas_settings", Kind: wire.KMessage, Optional: true, Msg: schemaSharedCanvasSettings},
	{Num: 43, Name: "invite_link_max_ttl_seconds", Kind: wire.KInt32, Optional: true},
	{Num: 44, Name: "allow_user_local_plugin_imports", Kind: wire.KBool, Optional: true},
	{Num: 45, Name: "local_permissions_file_path", Kind: wire.KString, Repeated: true},
	{Num: 46, Name: "remote_permissions_file_paths", Kind: wire.KString, Repeated: true},
	{Num: 47, Name: "permissions_file_overrides_auto_run", Kind: wire.KBool, Optional: true},
	{Num: 48, Name: "extension_install_cooldown_settings", Kind: wire.KMessage, Optional: true, Msg: schemaExtensionInstallCooldownSettings},
	{Num: 49, Name: "auto_review", Kind: wire.KMessage, Msg: schemaAutoReviewInstructions},
	{Num: 50, Name: "public_profile_settings", Kind: wire.KMessage, Optional: true, Msg: schemaPublicProfileSettings},
	{Num: 51, Name: "bitbucket_integration_settings", Kind: wire.KMessage, Optional: true, Msg: schemaBitbucketIntegrationSettings},
	{Num: 52, Name: "marketplace_leaderboard_disabled", Kind: wire.KBool, Optional: true},
	{Num: 53, Name: "new_chat_nudge_all_to_smart_auto", Kind: wire.KBool, Optional: true},
	{Num: 54, Name: "models_auto_only", Kind: wire.KBool, Optional: true},
	{Num: 55, Name: "new_chat_nudge_all_to_smart_auto_optimize_for", Kind: wire.KString, Optional: true},
	{Num: 56, Name: "restrict_invites_to_admins", Kind: wire.KBool, Optional: true},
	{Num: 57, Name: "viewer_can_invite_members", Kind: wire.KBool, Optional: true},
	{Num: 58, Name: "enforce_hooks_readiness", Kind: wire.KBool, Optional: true},
	{Num: 59, Name: "llm_gateway", Kind: wire.KMessage, Optional: true, Msg: schemaLlmGatewaySettings},
	{Num: 60, Name: "local_tool_controls", Kind: wire.KMessage, Optional: true, Msg: schemaLocalToolControls},
	{Num: 61, Name: "sand_action_audit_settings", Kind: wire.KMessage, Optional: true, Msg: schemaSandActionAuditSettings},
	{Num: 62, Name: "sand_onboarding", Kind: wire.KMessage, Optional: true, Msg: schemaSandOnboardingState},
	{Num: 63, Name: "origin_disabled", Kind: wire.KBool, Optional: true},
	{Num: 64, Name: "sand_network_controls", Kind: wire.KMessage, Optional: true, Msg: schemaSandNetworkControls},
	{Num: 65, Name: "user_agent_store_skills_sync_settings", Kind: wire.KMessage, Optional: true, Msg: schemaUserAgentStoreSkillsSyncSettings},
	{Num: 66, Name: "auto_review_run_mode_reset", Kind: wire.KMessage, Msg: schemaAutoReviewRunModeReset},
	{Num: 67, Name: "enterprise_grok_bot_trial_available", Kind: wire.KBool, Optional: true},
	{Num: 68, Name: "sand_group_access_mode", Kind: wire.KEnum},
	{Num: 69, Name: "sand_auto_review_controls", Kind: wire.KMessage, Optional: true, Msg: schemaSandAutoReviewControls},
	{Num: 70, Name: "private_inference", Kind: wire.KMessage, Optional: true, Msg: schemaPrivateInferenceSettings},
	{Num: 71, Name: "remote_control_v2_policy", Kind: wire.KMessage, Msg: schemaRemoteControlV2Policy},
	{Num: 72, Name: "sand_local_egress_controls", Kind: wire.KMessage, Optional: true, Msg: schemaSandLocalEgressControls},
}}

// GetTeamAdminSettings calls DashboardService/GetTeamAdminSettingsOrEmptyIfNotInTeam.
// teamID is emitted only when non-nil, even when it is zero.
func (c *Client) GetTeamAdminSettings(ctx context.Context, teamID *int32) (Message, error) {
	values := map[string]any{}
	if teamID != nil {
		values["team_id"] = *teamID
	}
	req, err := schemaGetTeamAdminSettingsRequest.Encode(values)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetTeamAdminSettingsOrEmptyIfNotInTeam", req)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetTeamAdminSettingsResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetTeamAdminSettingsOrEmptyIfNotInTeam", err)
	}
	return resp, nil
}
