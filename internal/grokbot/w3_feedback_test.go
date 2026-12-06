package grokbot

import (
	"context"
	"reflect"
	"testing"

	"agent-bridge/internal/wire"
)

func fullVoteFeedbackRequestValues() map[string]any {
	return map[string]any{
		"agent_id":   "agent-1",
		"entry_id":   "entry-1",
		"action":     int32(1),
		"categories": []any{"ui", "speed"},
		"comment":    "nice",
		"session_id": "sess-1",
	}
}

func fullReportPresenceRequestValues() map[string]any {
	return map[string]any{
		"agent_id": "agent-1",
		"viewing":  true,
		"surface":  "cli",
	}
}

func buildW3VoteFeedbackRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["agent_id"].(string))
	b = wire.AppendStringField(b, 2, v["entry_id"].(string))
	b = wire.AppendInt64Field(b, 3, int64(v["action"].(int32)))
	for _, c := range v["categories"].([]any) {
		b = wire.AppendStringField(b, 4, c.(string))
	}
	b = wire.AppendOptionalStringField(b, 5, v["comment"].(string))
	b = wire.AppendStringField(b, 6, v["session_id"].(string))
	return b
}

func buildW3ReportPresenceRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["agent_id"].(string))
	b = wire.AppendBoolField(b, 2, v["viewing"].(bool))
	b = wire.AppendStringField(b, 3, v["surface"].(string))
	return b
}

func TestW3FeedbackSchemaRoundTrips(t *testing.T) {
	voteReq := fullVoteFeedbackRequestValues()
	refusal := fullHarnessRefusalValues()
	voteResp := map[string]any{"refusal": refusal}
	presenceReq := fullReportPresenceRequestValues()
	presenceResp := map[string]any{"presence_ttl_ms": int64(30000)}
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"VoteGrokBotFeedbackRequest", schemaVoteGrokBotFeedbackRequest, voteReq},
		{"VoteGrokBotFeedbackResponse", schemaVoteGrokBotFeedbackResponse, voteResp},
		{"ReportGrokBotClientPresenceRequest", schemaReportGrokBotClientPresenceRequest, presenceReq},
		{"ReportGrokBotClientPresenceResponse", schemaReportGrokBotClientPresenceResponse, presenceResp},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := tc.schema.Encode(tc.values)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			decoded, err := tc.schema.Decode(encoded)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if !reflect.DeepEqual(decoded, tc.values) {
				t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", decoded, tc.values)
			}
		})
	}
}

func TestW3FeedbackRPCs(t *testing.T) {
	refusal := fullHarnessRefusalValues()
	voteReq := fullVoteFeedbackRequestValues()
	voteResp := map[string]any{"refusal": refusal}
	testFormVaultRPC(t, "VoteGrokBotFeedback",
		buildW3VoteFeedbackRequest(voteReq), wire.AppendBytesField(nil, 1, buildW3HarnessRefusal(refusal)), voteResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.VoteFeedback(ctx, voteReq)
		})

	presenceReq := fullReportPresenceRequestValues()
	presenceResp := map[string]any{"presence_ttl_ms": int64(30000)}
	testFormVaultRPC(t, "ReportGrokBotClientPresence",
		buildW3ReportPresenceRequest(presenceReq), wire.AppendInt64Field(nil, 1, 30000), presenceResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ReportClientPresence(ctx, presenceReq)
		})
}
