package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func fullCredentialTargetRuleValues() map[string]any {
	return map[string]any{
		"kind":               int32(2),
		"scheme":             "https",
		"host":               "example.com",
		"port":               int32(443),
		"registrable_domain": "example.com",
	}
}

func fullOnePasswordCredentialItemValues() map[string]any {
	return map[string]any{
		"credential_id":    "cred-1",
		"title":            "Example Login",
		"category":         "login",
		"sites":            []any{"https://example.com", "https://login.example.com"},
		"target_rules":     []any{fullCredentialTargetRuleValues()},
		"vault_name":       "Personal",
		"connection_id":    "conn-1",
		"catalog_revision": "rev-1",
	}
}

func fullOnePasswordConnectionValues() map[string]any {
	return map[string]any{
		"connection_id":              "conn-1",
		"account_uuid":               "ACCT-UUID",
		"account_email":              "user@example.com",
		"account_url":                "https://my.1password.com",
		"vault_id":                   "vault-1",
		"vault_name":                 "Personal",
		"item_count":                 int32(7),
		"catalog_revision":           "rev-1",
		"last_successful_sync_at_ms": int64(1700000000000),
		"last_sync_error_code":       "NONE",
		"credential_generation":      int32(3),
		"issued_at_ms":               int64(1700000001000),
		"expires_at_ms":              int64(1700000002000),
		"renew_by_at_ms":             int64(1700000003000),
		"reminder_at_ms":             int64(1700000004000),
		"lifecycle_state":            int32(1),
		"expiration_mode":            int32(2),
		"provider_expiry_requested":  true,
		"always_allow":               true,
	}
}

func fullOnePasswordStateValues() map[string]any {
	return map[string]any{
		"connections": []any{fullOnePasswordConnectionValues()},
		"items":       []any{fullOnePasswordCredentialItemValues()},
	}
}

func fullBeginOnePasswordConnectionRequestValues() map[string]any {
	return map[string]any{
		"connection_id": "conn-1",
		"vault_id":      "vault-1",
	}
}

func fullBeginOnePasswordConnectionResponseValues() map[string]any {
	return map[string]any{
		"mint_ticket":                 "MINT_TICKET_SENTINEL",
		"connection_id":               "conn-1",
		"expected_generation":         int32(4),
		"expiration_mode":             int32(3),
		"provider_expires_in_seconds": int64(3600),
		"credential_expires_at_ms":    int64(1700000005000),
		"ticket_expires_at_ms":        int64(1700000006000),
		"policy_version":              int32(2),
	}
}

func fullCompleteOnePasswordConnectionRequestValues() map[string]any {
	return map[string]any{
		"mint_ticket":           "MINT_TICKET_SENTINEL",
		"service_account_token": "SERVICE_ACCOUNT_TOKEN_SENTINEL",
		"account_uuid":          "ACCT-UUID",
		"account_email":         "user@example.com",
		"account_url":           "https://my.1password.com",
	}
}

func testOnePasswordRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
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

func TestW3OnePasswordSchemaRoundTrips(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"GetOnePasswordStateRequest", schemaGetOnePasswordStateRequest, map[string]any{}},
		{"OnePasswordState", schemaOnePasswordState, fullOnePasswordStateValues()},
		{"OnePasswordConnection", schemaOnePasswordConnection, fullOnePasswordConnectionValues()},
		{"OnePasswordCredentialItem", schemaOnePasswordCredentialItem, fullOnePasswordCredentialItemValues()},
		{"CredentialTargetRule", schemaCredentialTargetRule, fullCredentialTargetRuleValues()},
		{"BeginOnePasswordConnectionRequest", schemaBeginOnePasswordConnectionRequest, fullBeginOnePasswordConnectionRequestValues()},
		{"BeginOnePasswordConnectionResponse", schemaBeginOnePasswordConnectionResponse, fullBeginOnePasswordConnectionResponseValues()},
		{"CompleteOnePasswordConnectionRequest", schemaCompleteOnePasswordConnectionRequest, fullCompleteOnePasswordConnectionRequestValues()},
		{"SyncOnePasswordConnectionsRequest", schemaSyncOnePasswordConnectionsRequest, map[string]any{}},
		{"DeleteOnePasswordConnectionRequest", schemaDeleteOnePasswordConnectionRequest, map[string]any{"connection_id": "conn-1"}},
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

func TestW3OnePasswordRPCs(t *testing.T) {
	stateResp := fullOnePasswordStateValues()
	stateRespBytes, err := schemaOnePasswordState.Encode(stateResp)
	if err != nil {
		t.Fatalf("encode state response: %v", err)
	}

	testOnePasswordRPC(t, "GetOnePasswordState", nil, stateRespBytes, stateResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.GetOnePasswordState(ctx)
		})

	beginReq := wire.AppendStringField(nil, 1, "conn-1")
	beginReq = wire.AppendStringField(beginReq, 2, "vault-1")
	beginResp := fullBeginOnePasswordConnectionResponseValues()
	beginRespBytes, err := schemaBeginOnePasswordConnectionResponse.Encode(beginResp)
	if err != nil {
		t.Fatalf("encode begin response: %v", err)
	}
	testOnePasswordRPC(t, "BeginOnePasswordConnection", beginReq, beginRespBytes, beginResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.BeginOnePasswordConnection(ctx, fullBeginOnePasswordConnectionRequestValues())
		})

	completeReq := wire.AppendStringField(nil, 1, "MINT_TICKET_SENTINEL")
	completeReq = wire.AppendStringField(completeReq, 2, "SERVICE_ACCOUNT_TOKEN_SENTINEL")
	completeReq = wire.AppendStringField(completeReq, 3, "ACCT-UUID")
	completeReq = wire.AppendStringField(completeReq, 4, "user@example.com")
	completeReq = wire.AppendStringField(completeReq, 5, "https://my.1password.com")
	testOnePasswordRPC(t, "CompleteOnePasswordConnection", completeReq, stateRespBytes, stateResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.CompleteOnePasswordConnection(ctx, fullCompleteOnePasswordConnectionRequestValues())
		})

	testOnePasswordRPC(t, "SyncOnePasswordConnections", nil, stateRespBytes, stateResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SyncOnePasswordConnections(ctx)
		})

	deleteReq := wire.AppendStringField(nil, 1, "conn-1")
	testOnePasswordRPC(t, "DeleteOnePasswordConnection", deleteReq, stateRespBytes, stateResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.DeleteOnePasswordConnection(ctx, "conn-1")
		})
}

func TestW3OnePasswordRequiredIDs(t *testing.T) {
	client := &Client{}
	_, err := client.DeleteOnePasswordConnection(context.Background(), "  ")
	if err == nil {
		t.Fatal("DeleteOnePasswordConnection blank id = nil error, want plain error")
	}
	var rpcErr *connect.RPCError
	if errors.As(err, &rpcErr) {
		t.Fatalf("DeleteOnePasswordConnection blank id error = %T, want plain error", err)
	}
}
