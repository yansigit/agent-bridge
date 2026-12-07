package grokbot

import (
	"context"

	"agent-bridge/internal/wire"
)

var schemaListSandBoxesRequest = &wire.Schema{Name: "ListSandBoxesRequest", Fields: []wire.FieldSpec{}}

var schemaListSandBoxesResponse = &wire.Schema{Name: "ListSandBoxesResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "boxes", Kind: wire.KMessage, Repeated: true, Msg: schemaSandBoxDescriptor},
}}

// Field 1 is not in spec/proto; only field 2 (running) is defined.
var schemaSandBoxDescriptor = &wire.Schema{Name: "SandBoxDescriptor", Fields: []wire.FieldSpec{
	{Num: 2, Name: "running", Kind: wire.KBool},
}}

var schemaSendGrokBotAgentMessageRequest = &wire.Schema{Name: "SendGrokBotAgentMessageRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "from_agent_id", Kind: wire.KString},
	{Num: 2, Name: "to_agent_id", Kind: wire.KString},
	{Num: 3, Name: "message_id", Kind: wire.KString},
	{Num: 4, Name: "text", Kind: wire.KString},
	{Num: 5, Name: "sent_at_ms", Kind: wire.KInt64},
}}

var schemaSendGrokBotAgentMessageResponse = &wire.Schema{Name: "SendGrokBotAgentMessageResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "delivery", Kind: wire.KEnum},
	{Num: 2, Name: "target_agent_id", Kind: wire.KString},
	{Num: 3, Name: "target_name", Kind: wire.KString},
	{Num: 4, Name: "workflow_id", Kind: wire.KString, Optional: true},
}}

// AgentMessageDeliveryName returns the proto enum name for a
// GrokBotAgentMessageDelivery value.
func AgentMessageDeliveryName(v int32) string {
	switch v {
	case 0:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_UNSPECIFIED"
	case 1:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_DELIVERED_TEMPORAL"
	case 2:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_DELIVERED_BOX"
	case 3:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_DUPLICATE"
	case 4:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_TARGET_NOT_FOUND"
	case 5:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_FORBIDDEN"
	case 6:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_BOX_UNREACHABLE"
	case 7:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_TEMPORAL_UNAVAILABLE"
	case 8:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_INVALID_TARGET"
	default:
		return "GROK_BOT_AGENT_MESSAGE_DELIVERY_UNKNOWN"
	}
}

// ListSandBoxes calls GrokBotService/ListSandBoxes.
func (c *Client) ListSandBoxes(ctx context.Context) (Message, error) {
	rawReq, err := schemaListSandBoxesRequest.Encode(nil)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListSandBoxes", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaListSandBoxesResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("ListSandBoxes", err)
	}
	return resp, nil
}

// SendAgentMessage calls GrokBotService/SendGrokBotAgentMessage.
func (c *Client) SendAgentMessage(ctx context.Context, fromAgentID, toAgentID, messageID, text string, sentAtMs int64) (Message, error) {
	rawReq, err := schemaSendGrokBotAgentMessageRequest.Encode(map[string]any{
		"from_agent_id": fromAgentID,
		"to_agent_id":   toAgentID,
		"message_id":    messageID,
		"text":          text,
		"sent_at_ms":    sentAtMs,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "SendGrokBotAgentMessage", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaSendGrokBotAgentMessageResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("SendGrokBotAgentMessage", err)
	}
	return resp, nil
}
