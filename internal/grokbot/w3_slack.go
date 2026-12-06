package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

var schemaGrokBotSlackWorkspace = &wire.Schema{Name: "GrokBotSlackWorkspace", Fields: []wire.FieldSpec{
	{Num: 1, Name: "slack_team_id", Kind: wire.KString},
	{Num: 2, Name: "slack_team_name", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "manager_auth_updated_at_ms", Kind: wire.KInt64},
}}

var schemaGetGrokBotSlackInstallStateRequest = &wire.Schema{Name: "GetGrokBotSlackInstallStateRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
}}

var schemaGetGrokBotSlackInstallStateResponse = &wire.Schema{Name: "GetGrokBotSlackInstallStateResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "status", Kind: wire.KEnum},
	{Num: 2, Name: "slack_team_id", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "workspace_name", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "workspaces", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotSlackWorkspace},
	{Num: 5, Name: "needs_manifest_update", Kind: wire.KBool},
	{Num: 6, Name: "pending_reinstall_approval", Kind: wire.KBool},
	{Num: 7, Name: "oauth_authorize_url", Kind: wire.KString, Optional: true},
	{Num: 8, Name: "approval_request_filed", Kind: wire.KBool, Optional: true},
}}

var schemaStartGrokBotSlackConnectRequest = &wire.Schema{Name: "StartGrokBotSlackConnectRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
}}

var schemaStartGrokBotSlackConnectResponse = &wire.Schema{Name: "StartGrokBotSlackConnectResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "url", Kind: wire.KString},
	{Num: 2, Name: "outcome", Kind: wire.KEnum},
}}

var schemaInstallGrokBotSlackAppRequest = &wire.Schema{Name: "InstallGrokBotSlackAppRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "slack_team_id", Kind: wire.KString, Optional: true},
}}

var schemaInstallGrokBotSlackAppResponse = &wire.Schema{Name: "InstallGrokBotSlackAppResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "outcome", Kind: wire.KEnum},
	{Num: 2, Name: "slack_team_id", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "workspace_name", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "oauth_authorize_url", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "workspaces", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotSlackWorkspace},
	{Num: 6, Name: "slack_error", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "retry_after_seconds", Kind: wire.KUint32, Optional: true},
	{Num: 8, Name: "approval_request_filed", Kind: wire.KBool, Optional: true},
	{Num: 9, Name: "app_removed", Kind: wire.KBool, Optional: true},
}}

var schemaReinstallGrokBotSlackAppRequest = &wire.Schema{Name: "ReinstallGrokBotSlackAppRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
}}

var schemaReinstallGrokBotSlackAppResponse = &wire.Schema{Name: "ReinstallGrokBotSlackAppResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "outcome", Kind: wire.KEnum},
	{Num: 2, Name: "slack_team_id", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "workspace_name", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "slack_error", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "retry_after_seconds", Kind: wire.KUint32, Optional: true},
	{Num: 6, Name: "oauth_authorize_url", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "approval_request_filed", Kind: wire.KBool, Optional: true},
}}

var schemaUninstallGrokBotSlackAppRequest = &wire.Schema{Name: "UninstallGrokBotSlackAppRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
}}

var schemaUninstallGrokBotSlackAppResponse = &wire.Schema{Name: "UninstallGrokBotSlackAppResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "outcome", Kind: wire.KEnum},
	{Num: 2, Name: "slack_team_id", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "slack_error", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "retry_after_seconds", Kind: wire.KUint32, Optional: true},
}}

func (c *Client) slackRPC(ctx context.Context, method string, reqSchema *wire.Schema, values Message, respSchema *wire.Schema) (Message, error) {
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

// GetSlackInstallState calls GrokBotService/GetGrokBotSlackInstallState.
func (c *Client) GetSlackInstallState(ctx context.Context, agentID string) (Message, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent id is required")
	}
	return c.slackRPC(ctx, "GetGrokBotSlackInstallState", schemaGetGrokBotSlackInstallStateRequest,
		Message{"agent_id": agentID}, schemaGetGrokBotSlackInstallStateResponse)
}

// StartSlackConnect calls GrokBotService/StartGrokBotSlackConnect.
func (c *Client) StartSlackConnect(ctx context.Context, agentID string) (Message, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent id is required")
	}
	return c.slackRPC(ctx, "StartGrokBotSlackConnect", schemaStartGrokBotSlackConnectRequest,
		Message{"agent_id": agentID}, schemaStartGrokBotSlackConnectResponse)
}

// InstallSlackApp calls GrokBotService/InstallGrokBotSlackApp.
func (c *Client) InstallSlackApp(ctx context.Context, req Message) (Message, error) {
	if id, _ := req["agent_id"].(string); strings.TrimSpace(id) == "" {
		return nil, errors.New("agent id is required")
	}
	return c.slackRPC(ctx, "InstallGrokBotSlackApp", schemaInstallGrokBotSlackAppRequest, req, schemaInstallGrokBotSlackAppResponse)
}

// ReinstallSlackApp calls GrokBotService/ReinstallGrokBotSlackApp.
func (c *Client) ReinstallSlackApp(ctx context.Context, agentID string) (Message, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent id is required")
	}
	return c.slackRPC(ctx, "ReinstallGrokBotSlackApp", schemaReinstallGrokBotSlackAppRequest,
		Message{"agent_id": agentID}, schemaReinstallGrokBotSlackAppResponse)
}

// UninstallSlackApp calls GrokBotService/UninstallGrokBotSlackApp.
func (c *Client) UninstallSlackApp(ctx context.Context, agentID string) (Message, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent id is required")
	}
	return c.slackRPC(ctx, "UninstallGrokBotSlackApp", schemaUninstallGrokBotSlackAppRequest,
		Message{"agent_id": agentID}, schemaUninstallGrokBotSlackAppResponse)
}
