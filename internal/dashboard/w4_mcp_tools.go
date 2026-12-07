package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for the DashboardService sand MCP tool messages. Field numbers come
// from spec/proto/aiserver/v1/types.proto.

var schemaListSandMcpToolsRequest = &wire.Schema{Name: "ListSandMcpToolsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_identifiers", Kind: wire.KString, Repeated: true},
	{Num: 2, Name: "mcp_config_json", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "grok_bot_plugin_scope", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotPluginScope},
}}

var schemaListSandMcpToolsResponse = &wire.Schema{Name: "ListSandMcpToolsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "servers", Kind: wire.KMessage, Repeated: true, Msg: schemaListSandMcpToolsResponse_Server},
}}

var schemaListSandMcpToolsResponse_Server = &wire.Schema{Name: "ListSandMcpToolsResponse.Server", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_identifier", Kind: wire.KString},
	{Num: 2, Name: "status", Kind: wire.KString},
	// proto gap: agent.v1.McpToolDefinition not in spec/proto; carried as raw bytes
	{Num: 3, Name: "tools", Kind: wire.KBytes, Repeated: true},
	{Num: 4, Name: "account_label", Kind: wire.KString},
	{Num: 5, Name: "row_server_identifier", Kind: wire.KString},
	{Num: 6, Name: "served_by", Kind: wire.KEnum},
}}

var schemaExecuteSandMcpToolRequest = &wire.Schema{Name: "ExecuteSandMcpToolRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_identifier", Kind: wire.KString},
	{Num: 2, Name: "tool_name", Kind: wire.KString},
	{Num: 3, Name: "args", Kind: wire.KStruct},
	{Num: 4, Name: "tool_call_id", Kind: wire.KString},
	{Num: 5, Name: "agent_id", Kind: wire.KString},
	{Num: 6, Name: "turn_id", Kind: wire.KString},
	{Num: 7, Name: "mcp_config_json", Kind: wire.KString, Optional: true},
	{Num: 8, Name: "grok_bot_plugin_scope", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotPluginScope},
}}

var schemaExecuteSandMcpToolResponse = &wire.Schema{Name: "ExecuteSandMcpToolResponse", Fields: []wire.FieldSpec{
	// proto gap: agent.v1.McpResult not in spec/proto; carried as raw bytes
	{Num: 1, Name: "result", Kind: wire.KBytes},
}}

// ListSandMcpTools calls DashboardService/ListSandMcpTools.
func (c *Client) ListSandMcpTools(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaListSandMcpToolsRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "ListSandMcpTools", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaListSandMcpToolsResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("ListSandMcpTools", err)
	}
	return resp, nil
}

// ExecuteSandMcpTool calls DashboardService/ExecuteSandMcpTool.
func (c *Client) ExecuteSandMcpTool(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaExecuteSandMcpToolRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "ExecuteSandMcpTool", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaExecuteSandMcpToolResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("ExecuteSandMcpTool", err)
	}
	return resp, nil
}
