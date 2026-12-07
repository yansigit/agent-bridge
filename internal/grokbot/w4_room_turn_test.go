package grokbot

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"agent-bridge/internal/wire"
)

func fullW4RoomTurnRoomValues() map[string]any {
	return map[string]any{
		"id":          "room-1",
		"name":        "Room",
		"description": "A room",
	}
}

func fullW4RoomTurnPeerValues() map[string]any {
	return map[string]any{
		"id":          "peer-1",
		"name":        "Peer",
		"description": "A peer",
	}
}

func fullW4RoomTurnReplyTargetValues() map[string]any {
	return map[string]any{
		"speaker_kind": int32(1),
		"speaker_name": "Alice",
		"is_self":      true,
		"quote":        "quoted",
	}
}

func fullW4RoomTurnMessageValues() map[string]any {
	return map[string]any{
		"speaker_kind": int32(2),
		"speaker_name": "Bob",
		"is_self":      true,
		"text":         "hello",
		"reply_to":     fullW4RoomTurnReplyTargetValues(),
	}
}

func fullW4RoomTurnRequestValues() map[string]any {
	return map[string]any{
		"nonce":                  "nonce-1",
		"room":                   fullW4RoomTurnRoomValues(),
		"member_agent_id":        "agent-1",
		"peers":                  []any{fullW4RoomTurnPeerValues()},
		"new_messages":           []any{fullW4RoomTurnMessageValues()},
		"is_winding_down":        true,
		"deadline_ms":            int64(1234),
		"parent_request_id":      "parent-1",
		"root_parent_request_id": "root-1",
	}
}

func fullW4RoomTurnResponseValues() map[string]any {
	return map[string]any{
		"dispatch":        int32(1),
		"member_agent_id": "agent-1",
		"workflow_id":     "wf-1",
	}
}

func fullW4CancelRequestValues() map[string]any {
	return map[string]any{
		"nonce":           "nonce-1",
		"member_agent_id": "agent-1",
		"reason":          "stop",
	}
}

func fullW4CancelResponseValues() map[string]any {
	return map[string]any{"delivered": true}
}

func fullW4DeliverRequestValues() map[string]any {
	return map[string]any{
		"room_id":         "room-1",
		"nonce":           "nonce-1",
		"member_agent_id": "agent-1",
		"outcome":         int32(1),
		"messages":        []any{"m1", "m2"},
		"error":           "boom",
	}
}

func fullW4DeliverResponseValues() map[string]any {
	return map[string]any{"intake": int32(1)}
}

func testW4RoomTurnRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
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
			if got, want := hex.EncodeToString(body), hex.EncodeToString(wantReq); got != want {
				t.Errorf("unexpected request hex: got %s want %s", got, want)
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

func TestW4RoomTurnSchemaRoundTrips(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"GrokBotRoomMemberTurnRoom", schemaGrokBotRoomMemberTurnRoom, fullW4RoomTurnRoomValues()},
		{"GrokBotRoomMemberTurnPeer", schemaGrokBotRoomMemberTurnPeer, fullW4RoomTurnPeerValues()},
		{"GrokBotRoomMemberTurnMessage.ReplyTarget", schemaGrokBotRoomMemberTurnMessage_ReplyTarget, fullW4RoomTurnReplyTargetValues()},
		{"GrokBotRoomMemberTurnMessage", schemaGrokBotRoomMemberTurnMessage, fullW4RoomTurnMessageValues()},
		{"RequestGrokBotRoomMemberTurnRequest", schemaRequestGrokBotRoomMemberTurnRequest, fullW4RoomTurnRequestValues()},
		{"RequestGrokBotRoomMemberTurnResponse", schemaRequestGrokBotRoomMemberTurnResponse, fullW4RoomTurnResponseValues()},
		{"CancelGrokBotRoomMemberTurnRequest", schemaCancelGrokBotRoomMemberTurnRequest, fullW4CancelRequestValues()},
		{"CancelGrokBotRoomMemberTurnResponse", schemaCancelGrokBotRoomMemberTurnResponse, fullW4CancelResponseValues()},
		{"DeliverGrokBotRoomMemberTurnResultRequest", schemaDeliverGrokBotRoomMemberTurnResultRequest, fullW4DeliverRequestValues()},
		{"DeliverGrokBotRoomMemberTurnResultResponse", schemaDeliverGrokBotRoomMemberTurnResultResponse, fullW4DeliverResponseValues()},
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

func TestW4RoomTurnRPCs(t *testing.T) {
	room := wire.AppendStringField(nil, 1, "room-1")
	room = wire.AppendStringField(room, 2, "Room")
	room = wire.AppendStringField(room, 3, "A room")

	peer := wire.AppendStringField(nil, 1, "peer-1")
	peer = wire.AppendStringField(peer, 2, "Peer")
	peer = wire.AppendStringField(peer, 3, "A peer")

	reply := wire.AppendInt64Field(nil, 1, 1)
	reply = wire.AppendStringField(reply, 2, "Alice")
	reply = wire.AppendBoolField(reply, 3, true)
	reply = wire.AppendStringField(reply, 4, "quoted")

	msg := wire.AppendInt64Field(nil, 1, 2)
	msg = wire.AppendStringField(msg, 2, "Bob")
	msg = wire.AppendBoolField(msg, 3, true)
	msg = wire.AppendStringField(msg, 4, "hello")
	msg = wire.AppendBytesField(msg, 5, reply)

	var requestReq []byte
	requestReq = wire.AppendStringField(requestReq, 1, "nonce-1")
	requestReq = wire.AppendBytesField(requestReq, 2, room)
	requestReq = wire.AppendStringField(requestReq, 3, "agent-1")
	requestReq = wire.AppendBytesField(requestReq, 4, peer)
	requestReq = wire.AppendBytesField(requestReq, 5, msg)
	requestReq = wire.AppendBoolField(requestReq, 6, true)
	requestReq = wire.AppendInt64Field(requestReq, 7, 1234)
	requestReq = wire.AppendOptionalStringField(requestReq, 8, "parent-1")
	requestReq = wire.AppendOptionalStringField(requestReq, 9, "root-1")

	var requestFixture []byte
	requestFixture = wire.AppendInt64Field(requestFixture, 1, 1)
	requestFixture = wire.AppendStringField(requestFixture, 2, "agent-1")
	requestFixture = wire.AppendOptionalStringField(requestFixture, 3, "wf-1")

	var cancelReq []byte
	cancelReq = wire.AppendStringField(cancelReq, 1, "nonce-1")
	cancelReq = wire.AppendStringField(cancelReq, 2, "agent-1")
	cancelReq = wire.AppendStringField(cancelReq, 3, "stop")
	cancelFixture := wire.AppendBoolField(nil, 1, true)

	var deliverReq []byte
	deliverReq = wire.AppendStringField(deliverReq, 1, "room-1")
	deliverReq = wire.AppendStringField(deliverReq, 2, "nonce-1")
	deliverReq = wire.AppendStringField(deliverReq, 3, "agent-1")
	deliverReq = wire.AppendInt64Field(deliverReq, 4, 1)
	deliverReq = wire.AppendStringField(deliverReq, 5, "m1")
	deliverReq = wire.AppendStringField(deliverReq, 5, "m2")
	deliverReq = wire.AppendStringField(deliverReq, 6, "boom")
	deliverFixture := wire.AppendInt64Field(nil, 1, 1)

	testW4RoomTurnRPC(t, "RequestGrokBotRoomMemberTurn", requestReq, requestFixture, fullW4RoomTurnResponseValues(),
		func(ctx context.Context, c *Client) (Message, error) {
			return c.RequestRoomMemberTurn(ctx, fullW4RoomTurnRequestValues())
		})

	testW4RoomTurnRPC(t, "CancelGrokBotRoomMemberTurn", cancelReq, cancelFixture, fullW4CancelResponseValues(),
		func(ctx context.Context, c *Client) (Message, error) {
			return c.CancelRoomMemberTurn(ctx, "nonce-1", "agent-1", "stop")
		})

	testW4RoomTurnRPC(t, "DeliverGrokBotRoomMemberTurnResult", deliverReq, deliverFixture, fullW4DeliverResponseValues(),
		func(ctx context.Context, c *Client) (Message, error) {
			return c.DeliverRoomMemberTurnResult(ctx, fullW4DeliverRequestValues())
		})
}
