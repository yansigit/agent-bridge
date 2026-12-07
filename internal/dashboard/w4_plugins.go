package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for the DashboardService user plugin messages. Field numbers come
// from spec/proto/aiserver/v1/types.proto.

var schemaInstallUserPluginRequest = &wire.Schema{Name: "InstallUserPluginRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 4, Name: "pinned_git_ref", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "variables", Kind: wire.KStruct},
}}

var schemaInstallUserPluginResponse = &wire.Schema{Name: "InstallUserPluginResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "install", Kind: wire.KMessage, Msg: schemaUserPluginInstall},
}}

var schemaUserPluginInstall = &wire.Schema{Name: "UserPluginInstall", Fields: []wire.FieldSpec{
	{Num: 1, Name: "user_id", Kind: wire.KInt32},
	{Num: 2, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 4, Name: "is_enabled", Kind: wire.KBool},
	{Num: 6, Name: "created_at", Kind: wire.KInt64},
	{Num: 7, Name: "updated_at", Kind: wire.KInt64},
	{Num: 8, Name: "plugin", Kind: wire.KMessage, Msg: schemaPlugin},
	{Num: 10, Name: "pinned_git_ref", Kind: wire.KString, Optional: true},
}}

var schemaPlugin = &wire.Schema{Name: "Plugin", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KInt64},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "display_name", Kind: wire.KString},
	{Num: 4, Name: "description", Kind: wire.KString},
	{Num: 6, Name: "status", Kind: wire.KEnum},
	{Num: 8, Name: "repository_url", Kind: wire.KString, Optional: true},
	{Num: 9, Name: "tags", Kind: wire.KString, Repeated: true},
	{Num: 10, Name: "logo_url", Kind: wire.KString, Optional: true},
	{Num: 11, Name: "primary_color", Kind: wire.KString, Optional: true},
	{Num: 12, Name: "is_published", Kind: wire.KBool},
	{Num: 13, Name: "created_at", Kind: wire.KInt64},
	{Num: 14, Name: "updated_at", Kind: wire.KInt64},
	{Num: 16, Name: "publisher_id", Kind: wire.KInt64, Optional: true},
	{Num: 17, Name: "publisher", Kind: wire.KMessage, Optional: true, Msg: schemaPublisher},
	{Num: 18, Name: "is_deprecated", Kind: wire.KBool},
	{Num: 19, Name: "deprecation_message", Kind: wire.KString, Optional: true},
	{Num: 20, Name: "deprecated_at", Kind: wire.KInt64, Optional: true},
	{Num: 21, Name: "replaced_by_plugin_id", Kind: wire.KInt64, Optional: true},
	{Num: 22, Name: "marketplace_id", Kind: wire.KInt64, Optional: true},
	{Num: 23, Name: "marketplace", Kind: wire.KMessage, Optional: true, Msg: schemaMarketplace},
	{Num: 24, Name: "git_url", Kind: wire.KString},
	{Num: 25, Name: "git_ref", Kind: wire.KString, Optional: true},
	{Num: 26, Name: "git_path", Kind: wire.KString, Optional: true},
	{Num: 27, Name: "full_ref", Kind: wire.KString},
	{Num: 28, Name: "skills", Kind: wire.KMessage, Repeated: true, Msg: schemaSkillDescriptor},
	{Num: 29, Name: "subagents", Kind: wire.KMessage, Repeated: true, Msg: schemaSubagentDescriptor},
	{Num: 30, Name: "hooks", Kind: wire.KMessage, Repeated: true, Msg: schemaHookDescriptor},
	{Num: 31, Name: "rules", Kind: wire.KMessage, Repeated: true, Msg: schemaRuleDescriptor},
	{Num: 32, Name: "mcp_servers", Kind: wire.KMessage, Repeated: true, Msg: schemaMcpDescriptor},
	{Num: 33, Name: "commands", Kind: wire.KMessage, Repeated: true, Msg: schemaCommandDescriptor},
	{Num: 34, Name: "release_repo", Kind: wire.KString, Optional: true},
	{Num: 35, Name: "release_asset", Kind: wire.KString, Optional: true},
	{Num: 36, Name: "release_tag", Kind: wire.KString, Optional: true},
	{Num: 37, Name: "curated_category_keys", Kind: wire.KString, Repeated: true},
	{Num: 38, Name: "variables", Kind: wire.KStruct},
	{Num: 39, Name: "team_marketplace_install_mode", Kind: wire.KEnum, Optional: true},
	{Num: 40, Name: "team_marketplace_configured_variables", Kind: wire.KStruct},
	{Num: 41, Name: "lifecycle_state", Kind: wire.KEnum},
	{Num: 42, Name: "min_client_versions", Kind: wire.KMessage, Optional: true, Msg: schemaPluginMinClientVersions},
	{Num: 43, Name: "published_by_user", Kind: wire.KBool},
}}

var schemaPublisher = &wire.Schema{Name: "Publisher", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KInt64},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "display_name", Kind: wire.KString},
	{Num: 4, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "owner_user_id", Kind: wire.KInt32, Optional: true},
	{Num: 6, Name: "owner_team_id", Kind: wire.KInt32, Optional: true},
	{Num: 7, Name: "is_verified", Kind: wire.KBool},
	{Num: 8, Name: "verified_at", Kind: wire.KInt64, Optional: true},
	{Num: 9, Name: "verified_domain", Kind: wire.KString, Optional: true},
	{Num: 10, Name: "logo_url", Kind: wire.KString, Optional: true},
	{Num: 11, Name: "website_url", Kind: wire.KString, Optional: true},
	{Num: 12, Name: "support_url", Kind: wire.KString, Optional: true},
	{Num: 13, Name: "created_at", Kind: wire.KInt64},
	{Num: 14, Name: "updated_at", Kind: wire.KInt64},
	{Num: 15, Name: "is_user_owned", Kind: wire.KBool},
}}

var schemaMarketplace = &wire.Schema{Name: "Marketplace", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KInt64},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "display_name", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "git_url", Kind: wire.KString},
	{Num: 6, Name: "git_ref", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "user_id", Kind: wire.KInt32, Optional: true},
	{Num: 8, Name: "team_id", Kind: wire.KInt32, Optional: true},
	{Num: 9, Name: "logo_url", Kind: wire.KString, Optional: true},
	{Num: 10, Name: "created_at", Kind: wire.KInt64},
	{Num: 11, Name: "updated_at", Kind: wire.KInt64},
	{Num: 12, Name: "last_indexed_at", Kind: wire.KInt64, Optional: true},
	{Num: 13, Name: "last_indexed_commit_sha", Kind: wire.KString, Optional: true},
	{Num: 14, Name: "team_config", Kind: wire.KMessage, Optional: true, Msg: schemaTeamMarketplaceConfig},
	{Num: 15, Name: "required_plugin_installs", Kind: wire.KMessage, Repeated: true, Msg: schemaMarketplaceRequiredPluginInstall},
	{Num: 16, Name: "auto_reindex", Kind: wire.KBool},
	{Num: 17, Name: "distribution_git_url", Kind: wire.KString, Optional: true},
	{Num: 18, Name: "is_default", Kind: wire.KBool},
	{Num: 19, Name: "allow_user_publish", Kind: wire.KBool},
}}

var schemaTeamMarketplaceConfig = &wire.Schema{Name: "TeamMarketplaceConfig", Fields: []wire.FieldSpec{
	{Num: 1, Name: "directory_group_ids", Kind: wire.KInt64, Repeated: true},
	{Num: 2, Name: "configured_by", Kind: wire.KInt32, Optional: true},
	{Num: 3, Name: "created_at", Kind: wire.KInt64},
	{Num: 4, Name: "updated_at", Kind: wire.KInt64},
	{Num: 5, Name: "access_grants", Kind: wire.KMessage, Repeated: true, Msg: schemaMarketplaceAccessGrant},
}}

var schemaMarketplaceAccessGrant = &wire.Schema{Name: "MarketplaceAccessGrant", Fields: []wire.FieldSpec{
	{Num: 1, Name: "principal_kind", Kind: wire.KEnum},
	{Num: 2, Name: "principal_id", Kind: wire.KString},
}}

var schemaMarketplaceRequiredPluginInstall = &wire.Schema{Name: "MarketplaceRequiredPluginInstall", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 2, Name: "directory_group_ids", Kind: wire.KInt64, Repeated: true},
}}

var schemaSkillDescriptor = &wire.Schema{Name: "SkillDescriptor", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "source_path", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "source_url", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "environments", Kind: wire.KString, Repeated: true},
	{Num: 6, Name: "disabled_environments", Kind: wire.KString, Repeated: true},
	// proto gap: agent.v1.CustomModeDescriptor not in spec/proto; carried as raw bytes
	{Num: 7, Name: "custom_mode", Kind: wire.KBytes, Optional: true},
	{Num: 8, Name: "display_name", Kind: wire.KString, Optional: true},
	{Num: 9, Name: "icon", Kind: wire.KString, Optional: true},
	{Num: 10, Name: "color", Kind: wire.KString, Optional: true},
	{Num: 11, Name: "content", Kind: wire.KString, Optional: true},
}}

var schemaSubagentDescriptor = &wire.Schema{Name: "SubagentDescriptor", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "source_path", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "source_url", Kind: wire.KString, Optional: true},
}}

var schemaHookDescriptor = &wire.Schema{Name: "HookDescriptor", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "source_path", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "source_url", Kind: wire.KString, Optional: true},
}}

var schemaRuleDescriptor = &wire.Schema{Name: "RuleDescriptor", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "source_path", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "source_url", Kind: wire.KString, Optional: true},
}}

var schemaMcpDescriptor = &wire.Schema{Name: "McpDescriptor", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "source_path", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "source_url", Kind: wire.KString, Optional: true},
}}

var schemaCommandDescriptor = &wire.Schema{Name: "CommandDescriptor", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "source_path", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "source_url", Kind: wire.KString, Optional: true},
}}

var schemaPluginMinClientVersions = &wire.Schema{Name: "PluginMinClientVersions", Fields: []wire.FieldSpec{
	{Num: 1, Name: "cursor", Kind: wire.KString, Optional: true},
	{Num: 2, Name: "sand", Kind: wire.KString, Optional: true},
}}

var schemaUninstallUserPluginRequest = &wire.Schema{Name: "UninstallUserPluginRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
}}

var schemaUninstallUserPluginResponse = &wire.Schema{Name: "UninstallUserPluginResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "success", Kind: wire.KBool},
}}

var schemaUpdateUserPluginInstallRequest = &wire.Schema{Name: "UpdateUserPluginInstallRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 3, Name: "is_enabled", Kind: wire.KBool, Optional: true},
	{Num: 5, Name: "pinned_git_ref", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "variables", Kind: wire.KStruct},
}}

var schemaUpdateUserPluginInstallResponse = &wire.Schema{Name: "UpdateUserPluginInstallResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "install", Kind: wire.KMessage, Msg: schemaUserPluginInstall},
}}

var schemaGetEffectiveUserPluginsRequest = &wire.Schema{Name: "GetEffectiveUserPluginsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "use_replica", Kind: wire.KBool, Optional: true},
	{Num: 2, Name: "team_id", Kind: wire.KInt32, Optional: true},
	{Num: 4, Name: "exclude_configured_variables", Kind: wire.KBool},
}}

var schemaGetEffectiveUserPluginsResponse = &wire.Schema{Name: "GetEffectiveUserPluginsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugins", Kind: wire.KMessage, Repeated: true, Msg: schemaEffectivePlugin},
	{Num: 2, Name: "marketplaces", Kind: wire.KMessage, Repeated: true, Msg: schemaMarketplace},
}}

var schemaEffectivePlugin = &wire.Schema{Name: "EffectivePlugin", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin", Kind: wire.KMessage, Msg: schemaPlugin},
	{Num: 3, Name: "is_team_required", Kind: wire.KBool},
	{Num: 4, Name: "is_enabled", Kind: wire.KBool},
	{Num: 6, Name: "pinned_git_ref", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "configured_variables", Kind: wire.KStruct},
	{Num: 8, Name: "has_team_configured_variables", Kind: wire.KBool},
	{Num: 9, Name: "inline_content_json", Kind: wire.KString, Optional: true},
	{Num: 10, Name: "install_mode", Kind: wire.KEnum},
	{Num: 11, Name: "configured_variable_keys", Kind: wire.KString, Repeated: true},
}}

// InstallUserPlugin calls DashboardService/InstallUserPlugin.
func (c *Client) InstallUserPlugin(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaInstallUserPluginRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "InstallUserPlugin", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaInstallUserPluginResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("InstallUserPlugin", err)
	}
	return resp, nil
}

// UninstallUserPlugin calls DashboardService/UninstallUserPlugin.
func (c *Client) UninstallUserPlugin(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaUninstallUserPluginRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "UninstallUserPlugin", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaUninstallUserPluginResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("UninstallUserPlugin", err)
	}
	return resp, nil
}

// UpdateUserPluginInstall calls DashboardService/UpdateUserPluginInstall.
func (c *Client) UpdateUserPluginInstall(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaUpdateUserPluginInstallRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "UpdateUserPluginInstall", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaUpdateUserPluginInstallResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("UpdateUserPluginInstall", err)
	}
	return resp, nil
}

// GetEffectiveUserPlugins calls DashboardService/GetEffectiveUserPlugins.
func (c *Client) GetEffectiveUserPlugins(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaGetEffectiveUserPluginsRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetEffectiveUserPlugins", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetEffectiveUserPluginsResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetEffectiveUserPlugins", err)
	}
	return resp, nil
}
