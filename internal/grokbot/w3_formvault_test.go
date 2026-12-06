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

func fullFormVaultEntryValues() map[string]any {
	return map[string]any{
		"entry_id":        "entry-1",
		"kind":            "card",
		"label":           "Visa",
		"extra_key":       "vault.card",
		"value":           "4111-SENTINEL",
		"created_at_ms":   int64(1700000000000),
		"last_used_at_ms": int64(1700000001000),
		"origin_host":     "example.com",
	}
}

func fullFormVaultKeyValues() map[string]any {
	return map[string]any{
		"extra_key":   "vault.card",
		"origin_host": "example.com",
	}
}

func fullHarnessRefusalValues() map[string]any {
	return map[string]any{
		"failure_code": "RATE_LIMITED",
		"message":      "slow down",
	}
}

func buildW3FormVaultEntry(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["entry_id"].(string))
	b = wire.AppendStringField(b, 2, v["kind"].(string))
	b = wire.AppendStringField(b, 3, v["label"].(string))
	b = wire.AppendOptionalStringField(b, 4, v["extra_key"].(string))
	b = wire.AppendStringField(b, 5, v["value"].(string))
	b = wire.AppendInt64Field(b, 6, v["created_at_ms"].(int64))
	b = wire.AppendInt64Field(b, 7, v["last_used_at_ms"].(int64))
	b = wire.AppendOptionalStringField(b, 8, v["origin_host"].(string))
	return b
}

func buildW3FormVaultKey(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["extra_key"].(string))
	b = wire.AppendOptionalStringField(b, 2, v["origin_host"].(string))
	return b
}

func buildW3HarnessRefusal(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["failure_code"].(string))
	b = wire.AppendStringField(b, 2, v["message"].(string))
	return b
}

func buildW3SubmitUserFormRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["agent_id"].(string))
	b = wire.AppendStringField(b, 2, v["entry_id"].(string))
	values := v["values"].(map[string]any)
	entry := wire.AppendOptionalStringField(nil, 1, "card")
	entry = wire.AppendOptionalStringField(entry, 2, values["card"].(string))
	b = wire.AppendOptionalBytesField(b, 3, entry)
	entry = wire.AppendOptionalStringField(nil, 1, "pin")
	entry = wire.AppendOptionalStringField(entry, 2, values["pin"].(string))
	b = wire.AppendOptionalBytesField(b, 3, entry)
	b = wire.AppendStringField(b, 4, v["session_id"].(string))
	b = wire.AppendInt64Field(b, 5, int64(v["platform"].(int32)))
	return b
}

func buildW3DismissUserFormRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["agent_id"].(string))
	b = wire.AppendStringField(b, 2, v["entry_id"].(string))
	b = wire.AppendInt64Field(b, 3, int64(v["mode"].(int32)))
	b = wire.AppendStringField(b, 4, v["session_id"].(string))
	b = wire.AppendInt64Field(b, 5, int64(v["platform"].(int32)))
	return b
}

func testFormVaultRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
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

func TestW3FormVaultSchemaRoundTrips(t *testing.T) {
	entry := fullFormVaultEntryValues()
	key := fullFormVaultKeyValues()
	refusal := fullHarnessRefusalValues()
	submitReq := map[string]any{
		"agent_id":   "agent-1",
		"entry_id":   "entry-1",
		"values":     map[string]any{"card": "4111-SENTINEL", "pin": "1234"},
		"session_id": "sess-1",
		"platform":   int32(2),
	}
	dismissReq := map[string]any{
		"agent_id":   "agent-1",
		"entry_id":   "entry-1",
		"mode":       int32(2),
		"session_id": "sess-1",
		"platform":   int32(3),
	}
	ackResp := map[string]any{"accepted": true, "refusal": refusal}
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"ListGrokBotUserFormVaultEntriesRequest", schemaListGrokBotUserFormVaultEntriesRequest, map[string]any{}},
		{"ListGrokBotUserFormVaultEntriesResponse", schemaListGrokBotUserFormVaultEntriesResponse, map[string]any{"entries": []any{entry}}},
		{"GrokBotUserFormVaultEntry", schemaGrokBotUserFormVaultEntry, entry},
		{"UpsertGrokBotUserFormVaultEntryRequest", schemaUpsertGrokBotUserFormVaultEntryRequest, map[string]any{"entry": entry}},
		{"UpsertGrokBotUserFormVaultEntryResponse", schemaUpsertGrokBotUserFormVaultEntryResponse, map[string]any{}},
		{"DeleteGrokBotUserFormVaultEntryRequest", schemaDeleteGrokBotUserFormVaultEntryRequest, map[string]any{"entry_id": "entry-1"}},
		{"DeleteGrokBotUserFormVaultEntryResponse", schemaDeleteGrokBotUserFormVaultEntryResponse, map[string]any{}},
		{"ListGrokBotUserFormVaultKeysRequest", schemaListGrokBotUserFormVaultKeysRequest, map[string]any{}},
		{"ListGrokBotUserFormVaultKeysResponse", schemaListGrokBotUserFormVaultKeysResponse, map[string]any{"keys": []any{key}}},
		{"GrokBotUserFormVaultKey", schemaGrokBotUserFormVaultKey, key},
		{"SubmitGrokBotUserFormRequest", schemaSubmitGrokBotUserFormRequest, submitReq},
		{"SubmitGrokBotUserFormResponse", schemaSubmitGrokBotUserFormResponse, ackResp},
		{"GrokBotHarnessRefusal", schemaGrokBotHarnessRefusal, refusal},
		{"DismissGrokBotUserFormRequest", schemaDismissGrokBotUserFormRequest, dismissReq},
		{"DismissGrokBotUserFormResponse", schemaDismissGrokBotUserFormResponse, ackResp},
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

func TestW3FormVaultRPCs(t *testing.T) {
	entry := fullFormVaultEntryValues()
	key := fullFormVaultKeyValues()
	refusal := fullHarnessRefusalValues()

	var entriesResp []byte
	entriesResp = wire.AppendBytesField(entriesResp, 1, buildW3FormVaultEntry(entry))
	testFormVaultRPC(t, "ListGrokBotUserFormVaultEntries", nil, entriesResp,
		map[string]any{"entries": []any{entry}},
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ListFormVaultEntries(ctx)
		})

	upsertReq := wire.AppendBytesField(nil, 1, buildW3FormVaultEntry(entry))
	testFormVaultRPC(t, "UpsertGrokBotUserFormVaultEntry", upsertReq, nil, Message{},
		func(ctx context.Context, c *Client) (Message, error) {
			return c.UpsertFormVaultEntry(ctx, Message{"entry": entry})
		})

	deleteReq := wire.AppendStringField(nil, 1, "entry-1")
	testFormVaultRPC(t, "DeleteGrokBotUserFormVaultEntry", deleteReq, nil, Message{},
		func(ctx context.Context, c *Client) (Message, error) {
			return c.DeleteFormVaultEntry(ctx, Message{"entry_id": "entry-1"})
		})

	var keysResp []byte
	keysResp = wire.AppendBytesField(keysResp, 1, buildW3FormVaultKey(key))
	testFormVaultRPC(t, "ListGrokBotUserFormVaultKeys", nil, keysResp,
		map[string]any{"keys": []any{key}},
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ListFormVaultKeys(ctx)
		})

	submitValues := map[string]any{
		"agent_id":   "agent-1",
		"entry_id":   "entry-1",
		"values":     map[string]any{"card": "4111-SENTINEL", "pin": "1234"},
		"session_id": "sess-1",
		"platform":   int32(2),
	}
	submitReq := buildW3SubmitUserFormRequest(submitValues)
	var ackResp []byte
	ackResp = wire.AppendBoolField(ackResp, 1, true)
	ackResp = wire.AppendBytesField(ackResp, 2, buildW3HarnessRefusal(refusal))
	wantAck := map[string]any{"accepted": true, "refusal": refusal}
	testFormVaultRPC(t, "SubmitGrokBotUserForm", submitReq, ackResp, wantAck,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SubmitUserForm(ctx, submitValues)
		})

	dismissValues := map[string]any{
		"agent_id":   "agent-1",
		"entry_id":   "entry-1",
		"mode":       int32(2),
		"session_id": "sess-1",
		"platform":   int32(3),
	}
	dismissReq := buildW3DismissUserFormRequest(dismissValues)
	testFormVaultRPC(t, "DismissGrokBotUserForm", dismissReq, ackResp, wantAck,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.DismissUserForm(ctx, dismissValues)
		})
}
