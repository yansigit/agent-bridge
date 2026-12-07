package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for the DashboardService MCP OAuth messages. Field numbers come from
// spec/proto/aiserver/v1/types.proto.

var schemaCompleteMcpOAuthRequest = &wire.Schema{Name: "CompleteMcpOAuthRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "state_id", Kind: wire.KString},
	{Num: 2, Name: "authorization_code", Kind: wire.KString},
}}

var schemaCompleteMcpOAuthResponse = &wire.Schema{Name: "CompleteMcpOAuthResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "post_auth_return_url", Kind: wire.KString},
	{Num: 2, Name: "account_key", Kind: wire.KString},
}}

var schemaDeleteMcpOAuthAccountRequest = &wire.Schema{Name: "DeleteMcpOAuthAccountRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_id", Kind: wire.KInt32},
	{Num: 2, Name: "account_key", Kind: wire.KString},
}}

var schemaDeleteMcpOAuthAccountResponse = &wire.Schema{Name: "DeleteMcpOAuthAccountResponse", Fields: []wire.FieldSpec{}}

var schemaDeleteMcpOAuthTokenRequest = &wire.Schema{Name: "DeleteMcpOAuthTokenRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_url", Kind: wire.KString},
	{Num: 2, Name: "service_account_id", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "source", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "account_key", Kind: wire.KString},
}}

var schemaDeleteMcpOAuthTokenResponse = &wire.Schema{Name: "DeleteMcpOAuthTokenResponse", Fields: []wire.FieldSpec{}}

var schemaRenameMcpOAuthAccountRequest = &wire.Schema{Name: "RenameMcpOAuthAccountRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_id", Kind: wire.KInt32},
	{Num: 2, Name: "account_key", Kind: wire.KString},
	{Num: 3, Name: "new_account_key", Kind: wire.KString},
}}

var schemaRenameMcpOAuthAccountResponse = &wire.Schema{Name: "RenameMcpOAuthAccountResponse", Fields: []wire.FieldSpec{}}

var schemaValidateMcpOAuthTokensRequest = &wire.Schema{Name: "ValidateMcpOAuthTokensRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_urls", Kind: wire.KString, Repeated: true},
	{Num: 2, Name: "service_account_id", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "targets", Kind: wire.KMessage, Repeated: true, Msg: schemaValidateMcpOAuthTokensRequest_Target},
	{Num: 4, Name: "server_identifiers", Kind: wire.KString, Repeated: true},
}}

var schemaValidateMcpOAuthTokensRequest_Target = &wire.Schema{Name: "ValidateMcpOAuthTokensRequest.Target", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_url", Kind: wire.KString},
	{Num: 2, Name: "account_key", Kind: wire.KString},
}}

var schemaValidateMcpOAuthTokensResponse = &wire.Schema{Name: "ValidateMcpOAuthTokensResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "results", Kind: wire.KMessage, Repeated: true, Msg: schemaValidateMcpOAuthTokensResponse_Result},
}}

var schemaValidateMcpOAuthTokensResponse_Result = &wire.Schema{Name: "ValidateMcpOAuthTokensResponse.Result", Fields: []wire.FieldSpec{
	{Num: 1, Name: "server_url", Kind: wire.KString},
	{Num: 2, Name: "has_valid_token", Kind: wire.KBool},
	{Num: 3, Name: "account_key", Kind: wire.KString},
	{Num: 4, Name: "server_identifier", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "served_by", Kind: wire.KEnum},
}}

// CompleteMcpOAuth calls DashboardService/CompleteMcpOAuth.
func (c *Client) CompleteMcpOAuth(ctx context.Context, stateID, authorizationCode string) (Message, error) {
	encoded, err := schemaCompleteMcpOAuthRequest.Encode(map[string]any{
		"state_id":           stateID,
		"authorization_code": authorizationCode,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "CompleteMcpOAuth", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaCompleteMcpOAuthResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("CompleteMcpOAuth", err)
	}
	return resp, nil
}

// DeleteMcpOAuthAccount calls DashboardService/DeleteMcpOAuthAccount.
func (c *Client) DeleteMcpOAuthAccount(ctx context.Context, serverID int32, accountKey string) (Message, error) {
	encoded, err := schemaDeleteMcpOAuthAccountRequest.Encode(map[string]any{
		"server_id":   serverID,
		"account_key": accountKey,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "DeleteMcpOAuthAccount", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaDeleteMcpOAuthAccountResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("DeleteMcpOAuthAccount", err)
	}
	return resp, nil
}

// DeleteMcpOAuthToken calls DashboardService/DeleteMcpOAuthToken.
func (c *Client) DeleteMcpOAuthToken(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaDeleteMcpOAuthTokenRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "DeleteMcpOAuthToken", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaDeleteMcpOAuthTokenResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("DeleteMcpOAuthToken", err)
	}
	return resp, nil
}

// RenameMcpOAuthAccount calls DashboardService/RenameMcpOAuthAccount.
func (c *Client) RenameMcpOAuthAccount(ctx context.Context, serverID int32, accountKey, newAccountKey string) (Message, error) {
	encoded, err := schemaRenameMcpOAuthAccountRequest.Encode(map[string]any{
		"server_id":       serverID,
		"account_key":     accountKey,
		"new_account_key": newAccountKey,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "RenameMcpOAuthAccount", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaRenameMcpOAuthAccountResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("RenameMcpOAuthAccount", err)
	}
	return resp, nil
}

// ValidateMcpOAuthTokens calls DashboardService/ValidateMcpOAuthTokens.
func (c *Client) ValidateMcpOAuthTokens(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaValidateMcpOAuthTokensRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "ValidateMcpOAuthTokens", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaValidateMcpOAuthTokensResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("ValidateMcpOAuthTokens", err)
	}
	return resp, nil
}
