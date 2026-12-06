package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

var schemaGetGrokBotUserMcpSettingsRequest = &wire.Schema{Name: "GetGrokBotUserMcpSettingsRequest", Fields: []wire.FieldSpec{}}

var schemaGetGrokBotUserMcpSettingsResponse = &wire.Schema{Name: "GetGrokBotUserMcpSettingsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "settings", Kind: wire.KMessage, Msg: schemaGrokBotUserMcpSettings},
}}

var schemaGrokBotUserMcpSettings = &wire.Schema{Name: "GrokBotUserMcpSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "servers", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotUserMcpServerSettings},
	{Num: 2, Name: "custom_instructions_by_name", Kind: wire.KMapStringString},
	{Num: 3, Name: "user_time_zone", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "user_time_zone_override", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "updated_at_ms", Kind: wire.KInt64},
	{Num: 6, Name: "auto_review_instructions", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotUserAutoReviewInstructions},
}}

var schemaGrokBotUserMcpServerSettings = &wire.Schema{Name: "GrokBotUserMcpServerSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_id", Kind: wire.KString},
	{Num: 2, Name: "custom_instructions", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "disabled_tools", Kind: wire.KString, Repeated: true},
}}

var schemaGrokBotUserAutoReviewInstructions = &wire.Schema{Name: "GrokBotUserAutoReviewInstructions", Fields: []wire.FieldSpec{
	{Num: 1, Name: "is_enabled", Kind: wire.KBool},
	{Num: 2, Name: "allow_instructions", Kind: wire.KString, Repeated: true},
	{Num: 3, Name: "block_instructions", Kind: wire.KString, Repeated: true},
}}

var schemaSetGrokBotUserMcpSettingsRequest = &wire.Schema{Name: "SetGrokBotUserMcpSettingsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "settings", Kind: wire.KMessage, Msg: schemaGrokBotUserMcpSettings},
}}

var schemaSetGrokBotUserMcpSettingsResponse = &wire.Schema{Name: "SetGrokBotUserMcpSettingsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "settings", Kind: wire.KMessage, Msg: schemaGrokBotUserMcpSettings},
}}

var schemaUpdateGrokBotUserRuntimeSettingsRequest = &wire.Schema{Name: "UpdateGrokBotUserRuntimeSettingsRequest", Fields: []wire.FieldSpec{
	{Num: 5, Name: "pinned_agents", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotPinnedAgents},
	{Num: 6, Name: "sidebar_sections", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotSidebarSections},
	{Num: 7, Name: "has_seen_onboarding", Kind: wire.KBool, Optional: true},
}}

var schemaGrokBotPinnedAgents = &wire.Schema{Name: "GrokBotPinnedAgents", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_ids", Kind: wire.KString, Repeated: true},
}}

var schemaGrokBotSidebarSections = &wire.Schema{Name: "GrokBotSidebarSections", Fields: []wire.FieldSpec{
	{Num: 1, Name: "sections", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotSidebarSection},
}}

var schemaGrokBotSidebarSection = &wire.Schema{Name: "GrokBotSidebarSection", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "agent_ids", Kind: wire.KString, Repeated: true},
}}

var schemaUpdateGrokBotUserRuntimeSettingsResponse = &wire.Schema{Name: "UpdateGrokBotUserRuntimeSettingsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "settings", Kind: wire.KMessage, Msg: schemaGrokBotUserRuntimeSettings},
}}

var schemaGrokBotUserRuntimeSettings = &wire.Schema{Name: "GrokBotUserRuntimeSettings", Fields: []wire.FieldSpec{
	{Num: 5, Name: "updated_at_ms", Kind: wire.KInt64},
	{Num: 6, Name: "pinned_agents", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotPinnedAgents},
	{Num: 7, Name: "sidebar_sections", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotSidebarSections},
	{Num: 8, Name: "has_seen_onboarding", Kind: wire.KBool, Optional: true},
}}

var schemaSetGrokBotAgentPluginVariablesRequest = &wire.Schema{Name: "SetGrokBotAgentPluginVariablesRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 3, Name: "variables", Kind: wire.KStruct},
}}

var schemaSetGrokBotAgentPluginVariablesResponse = &wire.Schema{Name: "SetGrokBotAgentPluginVariablesResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "marketplace", Kind: wire.KMessage, Msg: schemaGrokBotAgentMarketplace},
	{Num: 2, Name: "plugins", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotAgentPlugin},
}}

var schemaGrokBotAgentMarketplace = &wire.Schema{Name: "GrokBotAgentMarketplace", Fields: []wire.FieldSpec{
	{Num: 1, Name: "marketplace_id", Kind: wire.KInt64},
	{Num: 2, Name: "display_name", Kind: wire.KString},
	{Num: 3, Name: "description", Kind: wire.KString},
}}

var schemaGrokBotAgentPlugin = &wire.Schema{Name: "GrokBotAgentPlugin", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "display_name", Kind: wire.KString},
	{Num: 4, Name: "description", Kind: wire.KString},
	{Num: 5, Name: "logo_url", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "owned_by_marketplace", Kind: wire.KBool},
	{Num: 7, Name: "install_mode", Kind: wire.KString},
	{Num: 8, Name: "variable_names", Kind: wire.KString, Repeated: true},
	{Num: 9, Name: "is_deprecated", Kind: wire.KBool},
	{Num: 10, Name: "mcp_config_json", Kind: wire.KString, Optional: true},
	{Num: 11, Name: "skills", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotAgentPluginSkill},
	{Num: 12, Name: "mcp_server_names", Kind: wire.KString, Repeated: true},
	{Num: 13, Name: "is_bot_skills", Kind: wire.KBool},
	{Num: 14, Name: "connector_type", Kind: wire.KEnum},
	{Num: 15, Name: "variables_json", Kind: wire.KString, Optional: true},
	{Num: 16, Name: "has_configured_variables", Kind: wire.KBool},
}}

var schemaGrokBotAgentPluginSkill = &wire.Schema{Name: "GrokBotAgentPluginSkill", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString},
	{Num: 3, Name: "source_path", Kind: wire.KString},
	{Num: 4, Name: "source_url", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "content", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "environments", Kind: wire.KString, Repeated: true},
}}

var schemaSetGrokBotAgentPluginsRequest = &wire.Schema{Name: "SetGrokBotAgentPluginsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "plugins", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotAgentPluginEntry},
}}

var schemaGrokBotAgentPluginEntry = &wire.Schema{Name: "GrokBotAgentPluginEntry", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 2, Name: "inline", Kind: wire.KMessage, Msg: schemaGrokBotAgentInlinePlugin},
	{Num: 3, Name: "config_update", Kind: wire.KMessage, Msg: schemaGrokBotAgentPluginConfigUpdate},
}}

var schemaGrokBotAgentInlinePlugin = &wire.Schema{Name: "GrokBotAgentInlinePlugin", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "display_name", Kind: wire.KString},
	{Num: 3, Name: "description", Kind: wire.KString},
	{Num: 4, Name: "mcp_config_json", Kind: wire.KString},
}}

var schemaGrokBotAgentPluginConfigUpdate = &wire.Schema{Name: "GrokBotAgentPluginConfigUpdate", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 2, Name: "mcp_config_json", Kind: wire.KString},
}}

var schemaSetGrokBotAgentPluginsResponse = &wire.Schema{Name: "SetGrokBotAgentPluginsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "marketplace", Kind: wire.KMessage, Msg: schemaGrokBotAgentMarketplace},
	{Num: 2, Name: "plugins", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotAgentPlugin},
}}

var schemaSetGrokBotAgentVisibilityRequest = &wire.Schema{Name: "SetGrokBotAgentVisibilityRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "visibility", Kind: wire.KEnum},
}}

var schemaSetGrokBotAgentVisibilityResponse = &wire.Schema{Name: "SetGrokBotAgentVisibilityResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent", Kind: wire.KMessage, Msg: schemaGrokBotAgent},
	{Num: 2, Name: "outcome", Kind: wire.KEnum},
}}

func (c *Client) settingsRPC(ctx context.Context, method string, reqSchema *wire.Schema, values Message, respSchema *wire.Schema) (Message, error) {
	req, err := reqSchema.Encode(values)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, method, req)
	if err != nil {
		return nil, err
	}
	resp, err := respSchema.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr(method, err)
	}
	return resp, nil
}

// GetUserMcpSettings calls GrokBotService/GetGrokBotUserMcpSettings.
func (c *Client) GetUserMcpSettings(ctx context.Context) (Message, error) {
	return c.settingsRPC(ctx, "GetGrokBotUserMcpSettings", schemaGetGrokBotUserMcpSettingsRequest, nil, schemaGetGrokBotUserMcpSettingsResponse)
}

// SetUserMcpSettings calls GrokBotService/SetGrokBotUserMcpSettings.
func (c *Client) SetUserMcpSettings(ctx context.Context, req Message) (Message, error) {
	return c.settingsRPC(ctx, "SetGrokBotUserMcpSettings", schemaSetGrokBotUserMcpSettingsRequest, req, schemaSetGrokBotUserMcpSettingsResponse)
}

// UpdateUserRuntimeSettings calls GrokBotService/UpdateGrokBotUserRuntimeSettings.
func (c *Client) UpdateUserRuntimeSettings(ctx context.Context, req Message) (Message, error) {
	return c.settingsRPC(ctx, "UpdateGrokBotUserRuntimeSettings", schemaUpdateGrokBotUserRuntimeSettingsRequest, req, schemaUpdateGrokBotUserRuntimeSettingsResponse)
}

// SetAgentPluginVariables calls GrokBotService/SetGrokBotAgentPluginVariables.
// The variables field may contain secrets and is never logged here.
func (c *Client) SetAgentPluginVariables(ctx context.Context, req Message) (Message, error) {
	return c.settingsRPC(ctx, "SetGrokBotAgentPluginVariables", schemaSetGrokBotAgentPluginVariablesRequest, req, schemaSetGrokBotAgentPluginVariablesResponse)
}

// SetAgentPlugins calls GrokBotService/SetGrokBotAgentPlugins.
func (c *Client) SetAgentPlugins(ctx context.Context, req Message) (Message, error) {
	return c.settingsRPC(ctx, "SetGrokBotAgentPlugins", schemaSetGrokBotAgentPluginsRequest, req, schemaSetGrokBotAgentPluginsResponse)
}

// SetAgentVisibility calls GrokBotService/SetGrokBotAgentVisibility.
func (c *Client) SetAgentVisibility(ctx context.Context, agentID string, visibility int32) (Message, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent id is required")
	}
	return c.settingsRPC(ctx, "SetGrokBotAgentVisibility", schemaSetGrokBotAgentVisibilityRequest,
		Message{"agent_id": agentID, "visibility": visibility}, schemaSetGrokBotAgentVisibilityResponse)
}
