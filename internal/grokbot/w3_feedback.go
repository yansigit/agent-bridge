package grokbot

import (
	"context"

	"agent-bridge/internal/wire"
)

var schemaVoteGrokBotFeedbackRequest = &wire.Schema{Name: "VoteGrokBotFeedbackRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "entry_id", Kind: wire.KString},
	{Num: 3, Name: "action", Kind: wire.KEnum},
	{Num: 4, Name: "categories", Kind: wire.KString, Repeated: true},
	{Num: 5, Name: "comment", Kind: wire.KString, Optional: true},
	{Num: 6, Name: "session_id", Kind: wire.KString},
}}

var schemaVoteGrokBotFeedbackResponse = &wire.Schema{Name: "VoteGrokBotFeedbackResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "refusal", Kind: wire.KMessage, Optional: true, Msg: schemaGrokBotHarnessRefusal},
}}

var schemaReportGrokBotClientPresenceRequest = &wire.Schema{Name: "ReportGrokBotClientPresenceRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "agent_id", Kind: wire.KString},
	{Num: 2, Name: "viewing", Kind: wire.KBool},
	{Num: 3, Name: "surface", Kind: wire.KString},
}}

var schemaReportGrokBotClientPresenceResponse = &wire.Schema{Name: "ReportGrokBotClientPresenceResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "presence_ttl_ms", Kind: wire.KInt64},
}}

func (c *Client) feedbackRPC(ctx context.Context, method string, reqSchema *wire.Schema, values Message, respSchema *wire.Schema) (Message, error) {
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

// VoteFeedback calls GrokBotService/VoteGrokBotFeedback.
func (c *Client) VoteFeedback(ctx context.Context, req Message) (Message, error) {
	return c.feedbackRPC(ctx, "VoteGrokBotFeedback",
		schemaVoteGrokBotFeedbackRequest, req,
		schemaVoteGrokBotFeedbackResponse)
}

// ReportClientPresence calls GrokBotService/ReportGrokBotClientPresence.
func (c *Client) ReportClientPresence(ctx context.Context, req Message) (Message, error) {
	return c.feedbackRPC(ctx, "ReportGrokBotClientPresence",
		schemaReportGrokBotClientPresenceRequest, req,
		schemaReportGrokBotClientPresenceResponse)
}
