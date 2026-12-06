package grokbot

import (
	"context"

	"agent-bridge/internal/wire"
)

var schemaRecreateSandBoxRequest = &wire.Schema{Name: "RecreateSandBoxRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "preserve_data", Kind: wire.KBool},
	{Num: 2, Name: "force", Kind: wire.KBool},
	{Num: 3, Name: "acknowledge_terminal_upgrade_schedule", Kind: wire.KBool},
}}

var schemaRecreateSandBoxResponse = &wire.Schema{Name: "RecreateSandBoxResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "started", Kind: wire.KBool},
	{Num: 2, Name: "reason", Kind: wire.KString},
	{Num: 3, Name: "operation_id", Kind: wire.KString},
}}

var schemaForceRecreateSandBoxRequest = &wire.Schema{Name: "ForceRecreateSandBoxRequest", Fields: []wire.FieldSpec{}}

// RecreateSandBox calls GrokBotService/RecreateSandBox.
func (c *Client) RecreateSandBox(ctx context.Context, req Message) (Message, error) {
	rawReq, err := schemaRecreateSandBoxRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "RecreateSandBox", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaRecreateSandBoxResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("RecreateSandBox", err)
	}
	return resp, nil
}

// ForceRecreateSandBox calls GrokBotService/ForceRecreateSandBox.
func (c *Client) ForceRecreateSandBox(ctx context.Context) (Message, error) {
	rawReq, err := schemaForceRecreateSandBoxRequest.Encode(nil)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ForceRecreateSandBox", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaRecreateSandBoxResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("ForceRecreateSandBox", err)
	}
	return resp, nil
}
