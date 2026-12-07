package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for the DashboardService MCP configuration messages. Field numbers
// come from spec/proto/aiserver/v1/types.proto.

var schemaGrokBotPluginScope = &wire.Schema{Name: "GrokBotPluginScope", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "session_kind", Kind: wire.KString},
}}

var schemaGetAvailableMcpServersRequest = &wire.Schema{Name: "GetAvailableMcpServersRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "grok_bot_plugin_scope", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotPluginScope},
	{Num: 2, Name: "grok_bot_agent_id", Kind: wire.KString, Optional: true},
}}

var schemaGetAvailableMcpServersResponse = &wire.Schema{Name: "GetAvailableMcpServersResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "servers", Kind: wire.KMessage, Repeated: true, Msg: schemaGetAvailableMcpServersResponse_McpServerInfo},
}}

var schemaGetAvailableMcpServersResponse_McpServerInfo = &wire.Schema{Name: "GetAvailableMcpServersResponse.McpServerInfo", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KInt32},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "is_team_server", Kind: wire.KBool},
	{Num: 4, Name: "enabled", Kind: wire.KBool},
	{Num: 5, Name: "type", Kind: wire.KString},
	{Num: 6, Name: "command", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "args", Kind: wire.KString, Repeated: true},
	{Num: 8, Name: "url", Kind: wire.KString, Optional: true},
	{Num: 9, Name: "plugin_id", Kind: wire.KInt64, Optional: true},
	{Num: 10, Name: "is_unseen", Kind: wire.KBool},
	{Num: 11, Name: "user_has_access_token", Kind: wire.KBool, Optional: true},
	{Num: 12, Name: "is_required", Kind: wire.KBool},
	{Num: 13, Name: "managed_by_team_plugin_policy", Kind: wire.KBool},
	{Num: 14, Name: "disabled_by_team_admin_policy", Kind: wire.KBool},
	{Num: 15, Name: "server_identifier", Kind: wire.KString, Optional: true},
	{Num: 16, Name: "owning_team_id", Kind: wire.KInt32, Optional: true},
	{Num: 17, Name: "accounts", Kind: wire.KMessage, Repeated: true, Msg: schemaGetAvailableMcpServersResponse_McpAccountInfo},
	{Num: 18, Name: "has_static_credential_headers", Kind: wire.KBool},
	{Num: 19, Name: "served_by", Kind: wire.KEnum},
}}

var schemaGetAvailableMcpServersResponse_McpAccountInfo = &wire.Schema{Name: "GetAvailableMcpServersResponse.McpAccountInfo", Fields: []wire.FieldSpec{
	{Num: 1, Name: "account_key", Kind: wire.KString},
	{Num: 2, Name: "server_identifier", Kind: wire.KString},
	{Num: 3, Name: "user_has_access_token", Kind: wire.KBool},
}}

var schemaGetMcpConfigRequest = &wire.Schema{Name: "GetMcpConfigRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "team_scope", Kind: wire.KBool},
	{Num: 2, Name: "team_id", Kind: wire.KInt32},
	{Num: 3, Name: "redact_secrets", Kind: wire.KBool},
}}

var schemaGetMcpConfigResponse = &wire.Schema{Name: "GetMcpConfigResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "config_json", Kind: wire.KString},
	{Num: 2, Name: "server_metadata_by_name", Kind: wire.KMapStringMessage, Msg: schemaMcpServerMetadata},
}}

var schemaMcpServerMetadata = &wire.Schema{Name: "McpServerMetadata", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64, Optional: true},
	{Num: 2, Name: "server_id", Kind: wire.KInt64},
}}

var schemaSetMcpConfigRequest = &wire.Schema{Name: "SetMcpConfigRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "team_scope", Kind: wire.KBool},
	{Num: 2, Name: "team_id", Kind: wire.KInt32},
	{Num: 3, Name: "config_json", Kind: wire.KString},
	{Num: 4, Name: "server_renames", Kind: wire.KMapStringString},
	{Num: 5, Name: "server_ids_by_name", Kind: wire.KMapStringInt64},
}}

var schemaSetMcpConfigResponse = &wire.Schema{Name: "SetMcpConfigResponse", Fields: []wire.FieldSpec{}}

var schemaGetPluginMcpConfigRequest = &wire.Schema{Name: "GetPluginMcpConfigRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
}}

var schemaGetPluginMcpConfigResponse = &wire.Schema{Name: "GetPluginMcpConfigResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "config_json", Kind: wire.KString},
	{Num: 2, Name: "commit_sha", Kind: wire.KString},
}}

var schemaCheckHttpMcpStatusRequest = &wire.Schema{Name: "CheckHttpMcpStatusRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_ids", Kind: wire.KInt32, Repeated: true},
	{Num: 2, Name: "oauth_redirect_uri", Kind: wire.KString},
	{Num: 3, Name: "team_id", Kind: wire.KInt32, Optional: true},
	{Num: 4, Name: "service_account_id", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "force_reauth", Kind: wire.KBool},
	{Num: 6, Name: "service_account_type", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "post_auth_return_url", Kind: wire.KString, Optional: true},
	{Num: 8, Name: "account_key", Kind: wire.KString},
	{Num: 9, Name: "server_identifiers", Kind: wire.KString, Repeated: true},
}}

var schemaCheckHttpMcpStatusResponse = &wire.Schema{Name: "CheckHttpMcpStatusResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "statuses", Kind: wire.KMessage, Repeated: true, Msg: schemaCheckHttpMcpStatusResponse_ServerStatus},
}}

var schemaCheckHttpMcpStatusResponse_ServerStatus = &wire.Schema{Name: "CheckHttpMcpStatusResponse.ServerStatus", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KInt32},
	{Num: 2, Name: "is_available", Kind: wire.KBool},
	{Num: 3, Name: "requires_auth", Kind: wire.KBool},
	{Num: 4, Name: "auth_url", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "error", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "has_valid_token", Kind: wire.KBool},
	{Num: 7, Name: "server_identifier", Kind: wire.KString, Optional: true},
	{Num: 8, Name: "served_by", Kind: wire.KEnum},
}}

// GetAvailableMcpServers calls DashboardService/GetAvailableMcpServers.
func (c *Client) GetAvailableMcpServers(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaGetAvailableMcpServersRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetAvailableMcpServers", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetAvailableMcpServersResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetAvailableMcpServers", err)
	}
	return resp, nil
}

// GetMcpConfig calls DashboardService/GetMcpConfig.
func (c *Client) GetMcpConfig(ctx context.Context, teamScope bool, teamID int32, redactSecrets bool) (Message, error) {
	encoded, err := schemaGetMcpConfigRequest.Encode(map[string]any{
		"team_scope":     teamScope,
		"team_id":        teamID,
		"redact_secrets": redactSecrets,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetMcpConfig", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetMcpConfigResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetMcpConfig", err)
	}
	return resp, nil
}

// SetMcpConfig calls DashboardService/SetMcpConfig.
func (c *Client) SetMcpConfig(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaSetMcpConfigRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "SetMcpConfig", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaSetMcpConfigResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("SetMcpConfig", err)
	}
	return resp, nil
}

// GetPluginMcpConfig calls DashboardService/GetPluginMcpConfig.
func (c *Client) GetPluginMcpConfig(ctx context.Context, pluginID int64) (Message, error) {
	encoded, err := schemaGetPluginMcpConfigRequest.Encode(map[string]any{"plugin_id": pluginID})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetPluginMcpConfig", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetPluginMcpConfigResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetPluginMcpConfig", err)
	}
	return resp, nil
}

// CheckHttpMcpStatus calls DashboardService/CheckHttpMcpStatus.
func (c *Client) CheckHttpMcpStatus(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaCheckHttpMcpStatusRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "CheckHttpMcpStatus", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaCheckHttpMcpStatusResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("CheckHttpMcpStatus", err)
	}
	return resp, nil
}
