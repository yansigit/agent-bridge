package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

var schemaGrokBotTemplate = &wire.Schema{Name: "GrokBotTemplate", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "avatar_shape", Kind: wire.KString},
	{Num: 4, Name: "avatar_color", Kind: wire.KString},
	{Num: 6, Name: "source_agent_id", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "created_at_ms", Kind: wire.KInt64},
	{Num: 8, Name: "updated_at_ms", Kind: wire.KInt64},
	{Num: 9, Name: "blob_object_key", Kind: wire.KString, Optional: true},
	{Num: 10, Name: "published", Kind: wire.KBool},
	{Num: 11, Name: "active_version", Kind: wire.KUint32, Optional: true},
	{Num: 12, Name: "description", Kind: wire.KString},
	{Num: 13, Name: "visibility", Kind: wire.KEnum},
	{Num: 14, Name: "owner_type", Kind: wire.KEnum},
	{Num: 15, Name: "image_url", Kind: wire.KString, Optional: true},
}}

var schemaGrokBotRoomPerson = &wire.Schema{Name: "GrokBotRoomPerson", Fields: []wire.FieldSpec{
	{Num: 1, Name: "display_name", Kind: wire.KString},
	{Num: 2, Name: "avatar_url", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "is_viewer", Kind: wire.KBool},
}}

var schemaGrokBotAgent = &wire.Schema{Name: "GrokBotAgent", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "legacy_agent_id", Kind: wire.KString},
	{Num: 3, Name: "name", Kind: wire.KString},
	{Num: 4, Name: "description", Kind: wire.KString},
	{Num: 5, Name: "title", Kind: wire.KString},
	{Num: 6, Name: "avatar_shape", Kind: wire.KString},
	{Num: 7, Name: "avatar_color", Kind: wire.KString},
	{Num: 8, Name: "avatar_version", Kind: wire.KString, Optional: true},
	{Num: 9, Name: "avatar_url", Kind: wire.KString, Optional: true},
	{Num: 10, Name: "created_at_ms", Kind: wire.KInt64},
	{Num: 11, Name: "updated_at_ms", Kind: wire.KInt64},
	{Num: 12, Name: "agent_id", Kind: wire.KString},
	{Num: 13, Name: "harness", Kind: wire.KString},
	{Num: 14, Name: "role", Kind: wire.KString},
	{Num: 15, Name: "visibility", Kind: wire.KEnum, Optional: true},
	{Num: 16, Name: "team_id", Kind: wire.KInt32, Optional: true},
	{Num: 17, Name: "viewer_is_owner", Kind: wire.KBool, Optional: true},
	{Num: 18, Name: "viewer_session_id", Kind: wire.KString},
	{Num: 19, Name: "kind", Kind: wire.KEnum},
	{Num: 20, Name: "member_agent_ids", Kind: wire.KString, Repeated: true},
	{Num: 21, Name: "owner_display_name", Kind: wire.KString, Optional: true},
	{Num: 22, Name: "people", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotRoomPerson},
}}

var schemaCreateGrokBotTemplateRequest = &wire.Schema{Name: "CreateGrokBotTemplateRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "avatar_shape", Kind: wire.KString},
	{Num: 3, Name: "avatar_color", Kind: wire.KString},
	{Num: 5, Name: "source_agent_id", Kind: wire.KString},
	{Num: 6, Name: "blob_content_type", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "blob_byte_size", Kind: wire.KInt64, Optional: true},
	{Num: 8, Name: "description", Kind: wire.KString},
	{Num: 10, Name: "requested_visibility", Kind: wire.KEnum, Optional: true},
}}

var schemaCreateGrokBotTemplateResponse = &wire.Schema{Name: "CreateGrokBotTemplateResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "template", Kind: wire.KMessage, Msg: schemaGrokBotTemplate},
	{Num: 2, Name: "blob_put_url", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "version", Kind: wire.KUint32},
}}

var schemaDeleteGrokBotTemplateRequest = &wire.Schema{Name: "DeleteGrokBotTemplateRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
}}

var schemaDeleteGrokBotTemplateResponse = &wire.Schema{Name: "DeleteGrokBotTemplateResponse", Fields: []wire.FieldSpec{}}

var schemaSetGrokBotTemplateVisibilityRequest = &wire.Schema{Name: "SetGrokBotTemplateVisibilityRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
	{Num: 2, Name: "visibility", Kind: wire.KEnum},
}}

var schemaSetGrokBotTemplateVisibilityResponse = &wire.Schema{Name: "SetGrokBotTemplateVisibilityResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "template", Kind: wire.KMessage, Msg: schemaGrokBotTemplate},
}}

var schemaActivateGrokBotTemplateVersionRequest = &wire.Schema{Name: "ActivateGrokBotTemplateVersionRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
	{Num: 2, Name: "version", Kind: wire.KUint32},
}}

var schemaActivateGrokBotTemplateVersionResponse = &wire.Schema{Name: "ActivateGrokBotTemplateVersionResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "template", Kind: wire.KMessage, Msg: schemaGrokBotTemplate},
}}

var schemaGetGrokBotTemplateVersionRequest = &wire.Schema{Name: "GetGrokBotTemplateVersionRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
	{Num: 2, Name: "version", Kind: wire.KUint32},
}}

var schemaGetGrokBotTemplateVersionResponse = &wire.Schema{Name: "GetGrokBotTemplateVersionResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "version", Kind: wire.KUint32},
	{Num: 2, Name: "active", Kind: wire.KBool},
	{Num: 3, Name: "created_at_ms", Kind: wire.KInt64},
	{Num: 4, Name: "blob_object_key", Kind: wire.KString},
	{Num: 5, Name: "blob_get_url", Kind: wire.KString},
	{Num: 6, Name: "visibility", Kind: wire.KEnum},
}}

var schemaGetGrokBotTemplateForSourceAgentRequest = &wire.Schema{Name: "GetGrokBotTemplateForSourceAgentRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "source_agent_id", Kind: wire.KString},
}}

var schemaGetGrokBotTemplateForSourceAgentResponse = &wire.Schema{Name: "GetGrokBotTemplateForSourceAgentResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "template", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotTemplate},
	{Num: 2, Name: "export_policy", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "has_team", Kind: wire.KBool, Optional: true},
}}

var schemaGetGrokBotTemplateExportPolicyRequest = &wire.Schema{Name: "GetGrokBotTemplateExportPolicyRequest", Fields: []wire.FieldSpec{}}

var schemaGetGrokBotTemplateExportPolicyResponse = &wire.Schema{Name: "GetGrokBotTemplateExportPolicyResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "export_policy", Kind: wire.KString, Optional: true},
	{Num: 2, Name: "has_team", Kind: wire.KBool, Optional: true},
}}

var schemaGetPublicGrokBotTemplateRequest = &wire.Schema{Name: "GetPublicGrokBotTemplateRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
}}

var schemaGetPublicGrokBotTemplateResponse = &wire.Schema{Name: "GetPublicGrokBotTemplateResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "template", Kind: wire.KMessage, Msg: schemaGrokBotTemplate},
	{Num: 2, Name: "owner_display_name", Kind: wire.KString},
}}

var schemaGetGrokBotTemplateImportDetailsRequest = &wire.Schema{Name: "GetGrokBotTemplateImportDetailsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
}}

var schemaGetGrokBotTemplateImportDetailsResponse = &wire.Schema{Name: "GetGrokBotTemplateImportDetailsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "template", Kind: wire.KMessage, Msg: schemaGrokBotTemplate},
	{Num: 2, Name: "blob_get_url", Kind: wire.KString},
	{Num: 3, Name: "expected_active_version", Kind: wire.KUint32},
	{Num: 4, Name: "creator_display_name", Kind: wire.KString},
}}

var schemaCreateGrokBotAgentFromTemplateRequest = &wire.Schema{Name: "CreateGrokBotAgentFromTemplateRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "share_id", Kind: wire.KString},
	{Num: 2, Name: "agent_id", Kind: wire.KString},
	{Num: 3, Name: "expected_active_version", Kind: wire.KUint32, Optional: true},
	{Num: 4, Name: "first_party_template", Kind: wire.KEnum, Optional: true},
	{Num: 5, Name: "creator_context", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "setup_delegation_supported", Kind: wire.KBool, Optional: true},
}}

var schemaCreateGrokBotAgentFromTemplateResponse = &wire.Schema{Name: "CreateGrokBotAgentFromTemplateResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent", Kind: wire.KMessage, Msg: schemaGrokBotAgent},
	{Num: 2, Name: "blob_get_url", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "setup_handled_by_server", Kind: wire.KBool},
	{Num: 4, Name: "conversational_setup_enabled", Kind: wire.KBool},
	{Num: 5, Name: "getting_started_trusted", Kind: wire.KBool},
}}

func (c *Client) templateRPC(ctx context.Context, method string, reqSchema *wire.Schema, values Message, respSchema *wire.Schema) (Message, error) {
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

// CreateTemplate calls GrokBotService/CreateGrokBotTemplate.
func (c *Client) CreateTemplate(ctx context.Context, req Message) (Message, error) {
	return c.templateRPC(ctx, "CreateGrokBotTemplate", schemaCreateGrokBotTemplateRequest, req, schemaCreateGrokBotTemplateResponse)
}

// DeleteTemplate calls GrokBotService/DeleteGrokBotTemplate.
func (c *Client) DeleteTemplate(ctx context.Context, templateID string) error {
	if strings.TrimSpace(templateID) == "" {
		return errors.New("template id is required")
	}
	_, err := c.templateRPC(ctx, "DeleteGrokBotTemplate", schemaDeleteGrokBotTemplateRequest,
		Message{"share_id": templateID}, schemaDeleteGrokBotTemplateResponse)
	return err
}

// SetTemplateVisibility calls GrokBotService/SetGrokBotTemplateVisibility.
func (c *Client) SetTemplateVisibility(ctx context.Context, templateID string, visibility int32) (Message, error) {
	if strings.TrimSpace(templateID) == "" {
		return nil, errors.New("template id is required")
	}
	return c.templateRPC(ctx, "SetGrokBotTemplateVisibility", schemaSetGrokBotTemplateVisibilityRequest,
		Message{"share_id": templateID, "visibility": visibility}, schemaSetGrokBotTemplateVisibilityResponse)
}

// ActivateTemplateVersion calls GrokBotService/ActivateGrokBotTemplateVersion.
func (c *Client) ActivateTemplateVersion(ctx context.Context, req Message) (Message, error) {
	return c.templateRPC(ctx, "ActivateGrokBotTemplateVersion", schemaActivateGrokBotTemplateVersionRequest, req, schemaActivateGrokBotTemplateVersionResponse)
}

// GetTemplateVersion calls GrokBotService/GetGrokBotTemplateVersion.
func (c *Client) GetTemplateVersion(ctx context.Context, req Message) (Message, error) {
	return c.templateRPC(ctx, "GetGrokBotTemplateVersion", schemaGetGrokBotTemplateVersionRequest, req, schemaGetGrokBotTemplateVersionResponse)
}

// GetTemplateForSourceAgent calls GrokBotService/GetGrokBotTemplateForSourceAgent.
func (c *Client) GetTemplateForSourceAgent(ctx context.Context, agentID string) (Message, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent id is required")
	}
	return c.templateRPC(ctx, "GetGrokBotTemplateForSourceAgent", schemaGetGrokBotTemplateForSourceAgentRequest,
		Message{"source_agent_id": agentID}, schemaGetGrokBotTemplateForSourceAgentResponse)
}

// GetTemplateExportPolicy calls GrokBotService/GetGrokBotTemplateExportPolicy.
func (c *Client) GetTemplateExportPolicy(ctx context.Context) (Message, error) {
	return c.templateRPC(ctx, "GetGrokBotTemplateExportPolicy", schemaGetGrokBotTemplateExportPolicyRequest, nil, schemaGetGrokBotTemplateExportPolicyResponse)
}

// GetPublicTemplate calls GrokBotService/GetPublicGrokBotTemplate.
func (c *Client) GetPublicTemplate(ctx context.Context, req Message) (Message, error) {
	return c.templateRPC(ctx, "GetPublicGrokBotTemplate", schemaGetPublicGrokBotTemplateRequest, req, schemaGetPublicGrokBotTemplateResponse)
}

// GetTemplateImportDetails calls GrokBotService/GetGrokBotTemplateImportDetails.
func (c *Client) GetTemplateImportDetails(ctx context.Context, req Message) (Message, error) {
	return c.templateRPC(ctx, "GetGrokBotTemplateImportDetails", schemaGetGrokBotTemplateImportDetailsRequest, req, schemaGetGrokBotTemplateImportDetailsResponse)
}

// CreateAgentFromTemplate calls GrokBotService/CreateGrokBotAgentFromTemplate.
func (c *Client) CreateAgentFromTemplate(ctx context.Context, req Message) (Message, error) {
	return c.templateRPC(ctx, "CreateGrokBotAgentFromTemplate", schemaCreateGrokBotAgentFromTemplateRequest, req, schemaCreateGrokBotAgentFromTemplateResponse)
}
