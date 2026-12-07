package grokbot

import (
	"context"

	"agent-bridge/internal/wire"
)

var schemaGrokBotRoomMemberTurnRoom = &wire.Schema{Name: "GrokBotRoomMemberTurnRoom", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "description", Kind: wire.KString},
}}

var schemaGrokBotRoomMemberTurnPeer = &wire.Schema{Name: "GrokBotRoomMemberTurnPeer", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "description", Kind: wire.KString},
}}

var schemaGrokBotRoomMemberTurnMessage_ReplyTarget = &wire.Schema{Name: "GrokBotRoomMemberTurnMessage.ReplyTarget", Fields: []wire.FieldSpec{
	{Num: 1, Name: "speaker_kind", Kind: wire.KEnum},
	{Num: 2, Name: "speaker_name", Kind: wire.KString},
	{Num: 3, Name: "is_self", Kind: wire.KBool},
	{Num: 4, Name: "quote", Kind: wire.KString},
}}

var schemaGrokBotRoomMemberTurnMessage = &wire.Schema{Name: "GrokBotRoomMemberTurnMessage", Fields: []wire.FieldSpec{
	{Num: 1, Name: "speaker_kind", Kind: wire.KEnum},
	{Num: 2, Name: "speaker_name", Kind: wire.KString},
	{Num: 3, Name: "is_self", Kind: wire.KBool},
	{Num: 4, Name: "text", Kind: wire.KString},
	{Num: 5, Name: "reply_to", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotRoomMemberTurnMessage_ReplyTarget},
}}

var schemaRequestGrokBotRoomMemberTurnRequest = &wire.Schema{Name: "RequestGrokBotRoomMemberTurnRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "nonce", Kind: wire.KString},
	{Num: 2, Name: "room", Kind: wire.KMessage, Msg: schemaGrokBotRoomMemberTurnRoom},
	{Num: 3, Name: "member_agent_id", Kind: wire.KString},
	{Num: 4, Name: "peers", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotRoomMemberTurnPeer},
	{Num: 5, Name: "new_messages", Kind: wire.KMessage, Repeated: true, Msg: schemaGrokBotRoomMemberTurnMessage},
	{Num: 6, Name: "is_winding_down", Kind: wire.KBool},
	{Num: 7, Name: "deadline_ms", Kind: wire.KInt64},
	{Num: 8, Name: "parent_request_id", Kind: wire.KString, Optional: true},
	{Num: 9, Name: "root_parent_request_id", Kind: wire.KString, Optional: true},
}}

var schemaRequestGrokBotRoomMemberTurnResponse = &wire.Schema{Name: "RequestGrokBotRoomMemberTurnResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "dispatch", Kind: wire.KEnum},
	{Num: 2, Name: "member_agent_id", Kind: wire.KString},
	{Num: 3, Name: "workflow_id", Kind: wire.KString, Optional: true},
}}

var schemaCancelGrokBotRoomMemberTurnRequest = &wire.Schema{Name: "CancelGrokBotRoomMemberTurnRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "nonce", Kind: wire.KString},
	{Num: 2, Name: "member_agent_id", Kind: wire.KString},
	{Num: 3, Name: "reason", Kind: wire.KString},
}}

var schemaCancelGrokBotRoomMemberTurnResponse = &wire.Schema{Name: "CancelGrokBotRoomMemberTurnResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "delivered", Kind: wire.KBool},
}}

var schemaDeliverGrokBotRoomMemberTurnResultRequest = &wire.Schema{Name: "DeliverGrokBotRoomMemberTurnResultRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "room_id", Kind: wire.KString},
	{Num: 2, Name: "nonce", Kind: wire.KString},
	{Num: 3, Name: "member_agent_id", Kind: wire.KString},
	{Num: 4, Name: "outcome", Kind: wire.KEnum},
	{Num: 5, Name: "messages", Kind: wire.KString, Repeated: true},
	{Num: 6, Name: "error", Kind: wire.KString},
}}

var schemaDeliverGrokBotRoomMemberTurnResultResponse = &wire.Schema{Name: "DeliverGrokBotRoomMemberTurnResultResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "intake", Kind: wire.KEnum},
}}

// RoomMemberTurnDispatchName returns the proto enum name for a
// GrokBotRoomMemberTurnDispatch value.
func RoomMemberTurnDispatchName(v int32) string {
	switch v {
	case 0:
		return "GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_UNSPECIFIED"
	case 1:
		return "GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_ACCEPTED"
	case 2:
		return "GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_DUPLICATE"
	case 3:
		return "GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_NOT_TEMPORAL"
	case 4:
		return "GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_TARGET_NOT_FOUND"
	case 5:
		return "GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_TEMPORAL_UNAVAILABLE"
	default:
		return "GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_UNKNOWN"
	}
}

// RoomMemberTurnResultIntakeName returns the proto enum name for a
// GrokBotRoomMemberTurnResultIntake value.
func RoomMemberTurnResultIntakeName(v int32) string {
	switch v {
	case 0:
		return "GROK_BOT_ROOM_MEMBER_TURN_RESULT_INTAKE_UNSPECIFIED"
	case 1:
		return "GROK_BOT_ROOM_MEMBER_TURN_RESULT_INTAKE_ACCEPTED"
	case 2:
		return "GROK_BOT_ROOM_MEMBER_TURN_RESULT_INTAKE_UNKNOWN_NONCE"
	case 3:
		return "GROK_BOT_ROOM_MEMBER_TURN_RESULT_INTAKE_HOST_UNAVAILABLE"
	default:
		return "GROK_BOT_ROOM_MEMBER_TURN_RESULT_INTAKE_UNKNOWN"
	}
}

// RequestRoomMemberTurn calls GrokBotService/RequestGrokBotRoomMemberTurn.
func (c *Client) RequestRoomMemberTurn(ctx context.Context, req Message) (Message, error) {
	rawReq, err := schemaRequestGrokBotRoomMemberTurnRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "RequestGrokBotRoomMemberTurn", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaRequestGrokBotRoomMemberTurnResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("RequestGrokBotRoomMemberTurn", err)
	}
	return resp, nil
}

// CancelRoomMemberTurn calls GrokBotService/CancelGrokBotRoomMemberTurn.
func (c *Client) CancelRoomMemberTurn(ctx context.Context, nonce, memberAgentID, reason string) (Message, error) {
	rawReq, err := schemaCancelGrokBotRoomMemberTurnRequest.Encode(Message{
		"nonce":           nonce,
		"member_agent_id": memberAgentID,
		"reason":          reason,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "CancelGrokBotRoomMemberTurn", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaCancelGrokBotRoomMemberTurnResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("CancelGrokBotRoomMemberTurn", err)
	}
	return resp, nil
}

// DeliverRoomMemberTurnResult calls GrokBotService/DeliverGrokBotRoomMemberTurnResult.
func (c *Client) DeliverRoomMemberTurnResult(ctx context.Context, req Message) (Message, error) {
	rawReq, err := schemaDeliverGrokBotRoomMemberTurnResultRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "DeliverGrokBotRoomMemberTurnResult", rawReq)
	if err != nil {
		return nil, err
	}
	resp, err := schemaDeliverGrokBotRoomMemberTurnResultResponse.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr("DeliverGrokBotRoomMemberTurnResult", err)
	}
	return resp, nil
}
