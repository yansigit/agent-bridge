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

func fullStripeLinkPaymentMethodValues() map[string]any {
	return map[string]any{
		"id":         "pm_123",
		"name":       "Visa ending 4242",
		"is_default": true,
		"kind":       int32(1),
		"brand":      "visa",
		"last4":      "4242",
		"exp_month":  uint32(12),
		"exp_year":   uint32(2030),
	}
}

func fullRaiseVirtualCardValues() map[string]any {
	return map[string]any{
		"outcome":               int32(1),
		"request_id":            "req-1",
		"merchant_name":         "Acme",
		"superseded_request_id": "req-0",
	}
}

func fullStripeLinkPaymentMethodsValues() map[string]any {
	return map[string]any{
		"outcome":           int32(1),
		"payment_methods":   []any{fullStripeLinkPaymentMethodValues()},
		"unavailable_count": uint32(2),
	}
}

func fullRaiseVirtualCardRequestValues() map[string]any {
	return map[string]any{
		"agent_id":      "agent-1",
		"amount_cents":  int64(12345),
		"currency":      "usd",
		"merchant_name": "Acme",
		"merchant_url":  "https://acme.example/pay",
		"context":       "buy a widget",
	}
}

func testCardRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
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

func TestW3CardSchemaRoundTrips(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"RaiseGrokBotVirtualCardRequest", schemaRaiseGrokBotVirtualCardRequest, fullRaiseVirtualCardRequestValues()},
		{"RaiseGrokBotVirtualCardResponse", schemaRaiseGrokBotVirtualCardResponse, fullRaiseVirtualCardValues()},
		{"ListGrokBotStripeLinkPaymentMethodsRequest", schemaListGrokBotStripeLinkPaymentMethodsRequest, map[string]any{}},
		{"ListGrokBotStripeLinkPaymentMethodsResponse", schemaListGrokBotStripeLinkPaymentMethodsResponse, fullStripeLinkPaymentMethodsValues()},
		{"GrokBotStripeLinkPaymentMethod", schemaGrokBotStripeLinkPaymentMethod, fullStripeLinkPaymentMethodValues()},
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

func TestW3CardRPCs(t *testing.T) {
	var wantRaiseReq []byte
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 1, "agent-1")
	wantRaiseReq = wire.AppendInt64Field(wantRaiseReq, 2, 12345)
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 3, "usd")
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 4, "Acme")
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 5, "https://acme.example/pay")
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 6, "buy a widget")

	raiseResp := fullRaiseVirtualCardValues()
	raiseRespBytes, err := schemaRaiseGrokBotVirtualCardResponse.Encode(raiseResp)
	if err != nil {
		t.Fatalf("encode raise response: %v", err)
	}
	testCardRPC(t, "RaiseGrokBotVirtualCard", wantRaiseReq, raiseRespBytes, raiseResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.RaiseVirtualCard(ctx, fullRaiseVirtualCardRequestValues())
		})

	listResp := fullStripeLinkPaymentMethodsValues()
	listRespBytes, err := schemaListGrokBotStripeLinkPaymentMethodsResponse.Encode(listResp)
	if err != nil {
		t.Fatalf("encode list response: %v", err)
	}
	testCardRPC(t, "ListGrokBotStripeLinkPaymentMethods", nil, listRespBytes, listResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ListStripeLinkPaymentMethods(ctx)
		})
}
