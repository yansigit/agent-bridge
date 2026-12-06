package grokbot

import (
	"context"

	"agent-bridge/internal/wire"
)

var schemaListGrokBotUserFormVaultEntriesRequest = &wire.Schema{Name: "ListGrokBotUserFormVaultEntriesRequest", Fields: []wire.FieldSpec{}}

var schemaListGrokBotUserFormVaultEntriesResponse = &wire.Schema{Name: "ListGrokBotUserFormVaultEntriesResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "entries", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotUserFormVaultEntry},
}}

var schemaGrokBotUserFormVaultEntry = &wire.Schema{Name: "GrokBotUserFormVaultEntry", Fields: []wire.FieldSpec{
	{Num: 1, Name: "entry_id", Kind: wire.KString},
	{Num: 2, Name: "kind", Kind: wire.KString},
	{Num: 3, Name: "label", Kind: wire.KString},
	{Num: 4, Name: "extra_key", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "value", Kind: wire.KString},
	{Num: 6, Name: "created_at_ms", Kind: wire.KInt64},
	{Num: 7, Name: "last_used_at_ms", Kind: wire.KInt64},
	{Num: 8, Name: "origin_host", Kind: wire.KString, Optional: true},
}}

var schemaUpsertGrokBotUserFormVaultEntryRequest = &wire.Schema{Name: "UpsertGrokBotUserFormVaultEntryRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "entry", Kind: wire.KMessage, Msg: schemaGrokBotUserFormVaultEntry},
}}

var schemaUpsertGrokBotUserFormVaultEntryResponse = &wire.Schema{Name: "UpsertGrokBotUserFormVaultEntryResponse", Fields: []wire.FieldSpec{}}

var schemaDeleteGrokBotUserFormVaultEntryRequest = &wire.Schema{Name: "DeleteGrokBotUserFormVaultEntryRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "entry_id", Kind: wire.KString},
}}

var schemaDeleteGrokBotUserFormVaultEntryResponse = &wire.Schema{Name: "DeleteGrokBotUserFormVaultEntryResponse", Fields: []wire.FieldSpec{}}

var schemaListGrokBotUserFormVaultKeysRequest = &wire.Schema{Name: "ListGrokBotUserFormVaultKeysRequest", Fields: []wire.FieldSpec{}}

var schemaListGrokBotUserFormVaultKeysResponse = &wire.Schema{Name: "ListGrokBotUserFormVaultKeysResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "keys", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotUserFormVaultKey},
}}

var schemaGrokBotUserFormVaultKey = &wire.Schema{Name: "GrokBotUserFormVaultKey", Fields: []wire.FieldSpec{
	{Num: 1, Name: "extra_key", Kind: wire.KString},
	{Num: 2, Name: "origin_host", Kind: wire.KString, Optional: true},
}}

var schemaSubmitGrokBotUserFormRequest = &wire.Schema{Name: "SubmitGrokBotUserFormRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "entry_id", Kind: wire.KString},
	{Num: 3, Name: "values", Kind: wire.KMapStringString},
	{Num: 4, Name: "session_id", Kind: wire.KString},
	{Num: 5, Name: "platform", Kind: wire.KEnum},
}}

var schemaSubmitGrokBotUserFormResponse = &wire.Schema{Name: "SubmitGrokBotUserFormResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "accepted", Kind: wire.KBool},
	{Num: 2, Name: "refusal", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotHarnessRefusal},
}}

var schemaGrokBotHarnessRefusal = &wire.Schema{Name: "GrokBotHarnessRefusal", Fields: []wire.FieldSpec{
	{Num: 1, Name: "failure_code", Kind: wire.KString},
	{Num: 2, Name: "message", Kind: wire.KString},
}}

var schemaDismissGrokBotUserFormRequest = &wire.Schema{Name: "DismissGrokBotUserFormRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "entry_id", Kind: wire.KString},
	{Num: 3, Name: "mode", Kind: wire.KEnum},
	{Num: 4, Name: "session_id", Kind: wire.KString},
	{Num: 5, Name: "platform", Kind: wire.KEnum},
}}

var schemaDismissGrokBotUserFormResponse = &wire.Schema{Name: "DismissGrokBotUserFormResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "accepted", Kind: wire.KBool},
	{Num: 2, Name: "refusal", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotHarnessRefusal},
}}

func (c *Client) formVaultRPC(ctx context.Context, method string, reqSchema *wire.Schema, values Message, respSchema *wire.Schema) (Message, error) {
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

// ListFormVaultEntries calls GrokBotService/ListGrokBotUserFormVaultEntries.
func (c *Client) ListFormVaultEntries(ctx context.Context) (Message, error) {
	return c.formVaultRPC(ctx, "ListGrokBotUserFormVaultEntries", schemaListGrokBotUserFormVaultEntriesRequest,
		Message{}, schemaListGrokBotUserFormVaultEntriesResponse)
}

// UpsertFormVaultEntry calls GrokBotService/UpsertGrokBotUserFormVaultEntry.
// The entry may contain sensitive values and is never logged here.
func (c *Client) UpsertFormVaultEntry(ctx context.Context, req Message) (Message, error) {
	return c.formVaultRPC(ctx, "UpsertGrokBotUserFormVaultEntry", schemaUpsertGrokBotUserFormVaultEntryRequest,
		req, schemaUpsertGrokBotUserFormVaultEntryResponse)
}

// DeleteFormVaultEntry calls GrokBotService/DeleteGrokBotUserFormVaultEntry.
func (c *Client) DeleteFormVaultEntry(ctx context.Context, req Message) (Message, error) {
	return c.formVaultRPC(ctx, "DeleteGrokBotUserFormVaultEntry", schemaDeleteGrokBotUserFormVaultEntryRequest,
		req, schemaDeleteGrokBotUserFormVaultEntryResponse)
}

// ListFormVaultKeys calls GrokBotService/ListGrokBotUserFormVaultKeys.
func (c *Client) ListFormVaultKeys(ctx context.Context) (Message, error) {
	return c.formVaultRPC(ctx, "ListGrokBotUserFormVaultKeys", schemaListGrokBotUserFormVaultKeysRequest,
		Message{}, schemaListGrokBotUserFormVaultKeysResponse)
}

// SubmitUserForm calls GrokBotService/SubmitGrokBotUserForm. The values map may
// contain personal data and is never logged here.
func (c *Client) SubmitUserForm(ctx context.Context, req Message) (Message, error) {
	return c.formVaultRPC(ctx, "SubmitGrokBotUserForm", schemaSubmitGrokBotUserFormRequest,
		req, schemaSubmitGrokBotUserFormResponse)
}

// DismissUserForm calls GrokBotService/DismissGrokBotUserForm.
func (c *Client) DismissUserForm(ctx context.Context, req Message) (Message, error) {
	return c.formVaultRPC(ctx, "DismissGrokBotUserForm", schemaDismissGrokBotUserFormRequest,
		req, schemaDismissGrokBotUserFormResponse)
}
