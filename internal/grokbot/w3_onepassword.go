package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

var schemaGetOnePasswordStateRequest = &wire.Schema{Name: "GetOnePasswordStateRequest", Fields: []wire.FieldSpec{}}

var schemaOnePasswordState = &wire.Schema{Name: "OnePasswordState", Fields: []wire.FieldSpec{
	{Num: 1, Name: "connections", Kind: wire.KMessage, Repeated: true, Msg: schemaOnePasswordConnection},
	{Num: 2, Name: "items", Kind: wire.KMessage, Repeated: true, Msg: schemaOnePasswordCredentialItem},
}}

var schemaOnePasswordConnection = &wire.Schema{Name: "OnePasswordConnection", Fields: []wire.FieldSpec{
	{Num: 1, Name: "connection_id", Kind: wire.KString},
	{Num: 2, Name: "account_uuid", Kind: wire.KString},
	{Num: 3, Name: "account_email", Kind: wire.KString},
	{Num: 4, Name: "account_url", Kind: wire.KString},
	{Num: 5, Name: "vault_id", Kind: wire.KString},
	{Num: 6, Name: "vault_name", Kind: wire.KString},
	{Num: 7, Name: "item_count", Kind: wire.KInt32},
	{Num: 8, Name: "catalog_revision", Kind: wire.KString},
	{Num: 9, Name: "last_successful_sync_at_ms", Kind: wire.KInt64},
	{Num: 10, Name: "last_sync_error_code", Kind: wire.KString},
	{Num: 11, Name: "credential_generation", Kind: wire.KInt32},
	{Num: 12, Name: "issued_at_ms", Kind: wire.KInt64},
	{Num: 13, Name: "expires_at_ms", Kind: wire.KInt64},
	{Num: 14, Name: "renew_by_at_ms", Kind: wire.KInt64},
	{Num: 15, Name: "reminder_at_ms", Kind: wire.KInt64},
	{Num: 16, Name: "lifecycle_state", Kind: wire.KEnum},
	{Num: 17, Name: "expiration_mode", Kind: wire.KEnum},
	{Num: 18, Name: "provider_expiry_requested", Kind: wire.KBool},
	{Num: 19, Name: "always_allow", Kind: wire.KBool},
}}

var schemaOnePasswordCredentialItem = &wire.Schema{Name: "OnePasswordCredentialItem", Fields: []wire.FieldSpec{
	{Num: 1, Name: "credential_id", Kind: wire.KString},
	{Num: 2, Name: "title", Kind: wire.KString},
	{Num: 3, Name: "category", Kind: wire.KString},
	{Num: 4, Name: "sites", Kind: wire.KString, Repeated: true},
	{Num: 5, Name: "target_rules", Kind: wire.KMessage, Repeated: true, Msg: schemaCredentialTargetRule},
	{Num: 6, Name: "vault_name", Kind: wire.KString},
	{Num: 7, Name: "connection_id", Kind: wire.KString},
	{Num: 8, Name: "catalog_revision", Kind: wire.KString},
}}

var schemaCredentialTargetRule = &wire.Schema{Name: "CredentialTargetRule", Fields: []wire.FieldSpec{
	{Num: 1, Name: "kind", Kind: wire.KEnum},
	{Num: 2, Name: "scheme", Kind: wire.KString},
	{Num: 3, Name: "host", Kind: wire.KString},
	{Num: 4, Name: "port", Kind: wire.KInt32},
	{Num: 5, Name: "registrable_domain", Kind: wire.KString},
}}

var schemaBeginOnePasswordConnectionRequest = &wire.Schema{Name: "BeginOnePasswordConnectionRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "connection_id", Kind: wire.KString},
	{Num: 2, Name: "vault_id", Kind: wire.KString},
}}

var schemaBeginOnePasswordConnectionResponse = &wire.Schema{Name: "BeginOnePasswordConnectionResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "mint_ticket", Kind: wire.KString},
	{Num: 2, Name: "connection_id", Kind: wire.KString},
	{Num: 3, Name: "expected_generation", Kind: wire.KInt32},
	{Num: 4, Name: "expiration_mode", Kind: wire.KEnum},
	{Num: 5, Name: "provider_expires_in_seconds", Kind: wire.KInt64},
	{Num: 6, Name: "credential_expires_at_ms", Kind: wire.KInt64},
	{Num: 7, Name: "ticket_expires_at_ms", Kind: wire.KInt64},
	{Num: 8, Name: "policy_version", Kind: wire.KInt32},
}}

var schemaCompleteOnePasswordConnectionRequest = &wire.Schema{Name: "CompleteOnePasswordConnectionRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "mint_ticket", Kind: wire.KString},
	{Num: 2, Name: "service_account_token", Kind: wire.KString},
	{Num: 3, Name: "account_uuid", Kind: wire.KString},
	{Num: 4, Name: "account_email", Kind: wire.KString},
	{Num: 5, Name: "account_url", Kind: wire.KString},
}}

var schemaSyncOnePasswordConnectionsRequest = &wire.Schema{Name: "SyncOnePasswordConnectionsRequest", Fields: []wire.FieldSpec{}}

var schemaDeleteOnePasswordConnectionRequest = &wire.Schema{Name: "DeleteOnePasswordConnectionRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "connection_id", Kind: wire.KString},
}}

func (c *Client) onePasswordRPC(ctx context.Context, method string, reqSchema *wire.Schema, values Message, respSchema *wire.Schema) (Message, error) {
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

// GetOnePasswordState calls GrokBotService/GetOnePasswordState.
func (c *Client) GetOnePasswordState(ctx context.Context) (Message, error) {
	return c.onePasswordRPC(ctx, "GetOnePasswordState", schemaGetOnePasswordStateRequest,
		Message{}, schemaOnePasswordState)
}

// BeginOnePasswordConnection calls GrokBotService/BeginOnePasswordConnection.
func (c *Client) BeginOnePasswordConnection(ctx context.Context, req Message) (Message, error) {
	return c.onePasswordRPC(ctx, "BeginOnePasswordConnection", schemaBeginOnePasswordConnectionRequest,
		req, schemaBeginOnePasswordConnectionResponse)
}

// CompleteOnePasswordConnection calls GrokBotService/CompleteOnePasswordConnection.
func (c *Client) CompleteOnePasswordConnection(ctx context.Context, req Message) (Message, error) {
	return c.onePasswordRPC(ctx, "CompleteOnePasswordConnection", schemaCompleteOnePasswordConnectionRequest,
		req, schemaOnePasswordState)
}

// SyncOnePasswordConnections calls GrokBotService/SyncOnePasswordConnections.
func (c *Client) SyncOnePasswordConnections(ctx context.Context) (Message, error) {
	return c.onePasswordRPC(ctx, "SyncOnePasswordConnections", schemaSyncOnePasswordConnectionsRequest,
		Message{}, schemaOnePasswordState)
}

// DeleteOnePasswordConnection calls GrokBotService/DeleteOnePasswordConnection.
func (c *Client) DeleteOnePasswordConnection(ctx context.Context, connectionID string) (Message, error) {
	if strings.TrimSpace(connectionID) == "" {
		return nil, errors.New("connection id is required")
	}
	return c.onePasswordRPC(ctx, "DeleteOnePasswordConnection", schemaDeleteOnePasswordConnectionRequest,
		Message{"connection_id": connectionID}, schemaOnePasswordState)
}
