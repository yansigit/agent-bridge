package grokbot

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"agent-bridge/internal/wire"
)

func fullListSandBoxesValues() map[string]any {
	return map[string]any{
		"boxes": []any{
			map[string]any{"running": true},
		},
	}
}

func fullSendGrokBotAgentMessageRequestValues() map[string]any {
	return map[string]any{
		"from_agent_id": "agent-from",
		"to_agent_id":   "agent-to",
		"message_id":    "msg-1",
		"text":          "hello",
		"sent_at_ms":    int64(1700000000000),
	}
}

func fullSendGrokBotAgentMessageResponseValues() map[string]any {
	return map[string]any{
		"delivery":        int32(2),
		"target_agent_id": "agent-to",
		"target_name":     "Target",
		"workflow_id":     "wf-1",
	}
}

func testW4AgentMessageRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
	t.Helper()

	t.Run(method+"/request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(fixture)
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s decoded response mismatch\n got: %#v\nwant: %#v", method, got, want)
		}
	})

	t.Run(method+"/truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run(method+"/http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestW4AgentMessageSchemaRoundTrips(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"ListSandBoxesRequest", schemaListSandBoxesRequest, map[string]any{}},
		{"ListSandBoxesResponse", schemaListSandBoxesResponse, fullListSandBoxesValues()},
		{"SandBoxDescriptor", schemaSandBoxDescriptor, map[string]any{"running": true}},
		{"SendGrokBotAgentMessageRequest", schemaSendGrokBotAgentMessageRequest, fullSendGrokBotAgentMessageRequestValues()},
		{"SendGrokBotAgentMessageResponse", schemaSendGrokBotAgentMessageResponse, fullSendGrokBotAgentMessageResponseValues()},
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

func TestW4AgentMessageRPCs(t *testing.T) {
	descriptor := wire.AppendBoolField(nil, 1, true)
	descriptor = wire.AppendBoolField(descriptor, 2, true)
	listFixture := wire.AppendBytesField(nil, 1, descriptor)
	listWant := fullListSandBoxesValues()

	var sendReq []byte
	sendReq = wire.AppendStringField(sendReq, 1, "agent-from")
	sendReq = wire.AppendStringField(sendReq, 2, "agent-to")
	sendReq = wire.AppendStringField(sendReq, 3, "msg-1")
	sendReq = wire.AppendStringField(sendReq, 4, "hello")
	sendReq = wire.AppendInt64Field(sendReq, 5, 1700000000000)

	var sendFixture []byte
	sendFixture = wire.AppendInt64Field(sendFixture, 1, 2)
	sendFixture = wire.AppendStringField(sendFixture, 2, "agent-to")
	sendFixture = wire.AppendStringField(sendFixture, 3, "Target")
	sendFixture = wire.AppendOptionalStringField(sendFixture, 4, "wf-1")
	sendWant := fullSendGrokBotAgentMessageResponseValues()

	testW4AgentMessageRPC(t, "ListSandBoxes", nil, listFixture, listWant,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ListSandBoxes(ctx)
		})

	testW4AgentMessageRPC(t, "SendGrokBotAgentMessage", sendReq, sendFixture, sendWant,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SendAgentMessage(ctx, "agent-from", "agent-to", "msg-1", "hello", 1700000000000)
		})
}
