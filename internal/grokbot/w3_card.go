package grokbot

import (
	"context"

	"agent-bridge/internal/wire"
)

var schemaRaiseGrokBotVirtualCardRequest = &wire.Schema{Name: "RaiseGrokBotVirtualCardRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "amount_cents", Kind: wire.KInt64},
	{Num: 3, Name: "currency", Kind: wire.KString},
	{Num: 4, Name: "merchant_name", Kind: wire.KString},
	{Num: 5, Name: "merchant_url", Kind: wire.KString},
	{Num: 6, Name: "context", Kind: wire.KString},
}}

var schemaRaiseGrokBotVirtualCardResponse = &wire.Schema{Name: "RaiseGrokBotVirtualCardResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "outcome", Kind: wire.KEnum},
	{Num: 2, Name: "request_id", Kind: wire.KString},
	{Num: 3, Name: "merchant_name", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "superseded_request_id", Kind: wire.KString, Optional: true},
}}

var schemaListGrokBotStripeLinkPaymentMethodsRequest = &wire.Schema{Name: "ListGrokBotStripeLinkPaymentMethodsRequest", Fields: []wire.FieldSpec{}}

var schemaListGrokBotStripeLinkPaymentMethodsResponse = &wire.Schema{Name: "ListGrokBotStripeLinkPaymentMethodsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "outcome", Kind: wire.KEnum},
	{Num: 2, Name: "payment_methods", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotStripeLinkPaymentMethod},
	{Num: 3, Name: "unavailable_count", Kind: wire.KUint32},
}}

var schemaGrokBotStripeLinkPaymentMethod = &wire.Schema{Name: "GrokBotStripeLinkPaymentMethod", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "is_default", Kind: wire.KBool},
	{Num: 4, Name: "kind", Kind: wire.KEnum},
	{Num: 5, Name: "brand", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "last4", Kind: wire.KString, Optional: true},
	{Num: 7, Name: "exp_month", Kind: wire.KUint32, Optional: true},
	{Num: 8, Name: "exp_year", Kind: wire.KUint32, Optional: true},
}}

// RaiseVirtualCard calls GrokBotService/RaiseGrokBotVirtualCard. It only raises
// a request; approval happens in the app. The request may contain merchant
// context and is never logged here.
func (c *Client) RaiseVirtualCard(ctx context.Context, req Message) (Message, error) {
	rawReq, err := schemaRaiseGrokBotVirtualCardRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "RaiseGrokBotVirtualCard", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaRaiseGrokBotVirtualCardResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("RaiseGrokBotVirtualCard", err)
	}
	return resp, nil
}

// ListStripeLinkPaymentMethods calls
// GrokBotService/ListGrokBotStripeLinkPaymentMethods.
func (c *Client) ListStripeLinkPaymentMethods(ctx context.Context) (Message, error) {
	rawReq, err := schemaListGrokBotStripeLinkPaymentMethodsRequest.Encode(nil)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotStripeLinkPaymentMethods", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaListGrokBotStripeLinkPaymentMethodsResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("ListGrokBotStripeLinkPaymentMethods", err)
	}
	return resp, nil
}
