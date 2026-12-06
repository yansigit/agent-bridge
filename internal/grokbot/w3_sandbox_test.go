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

func fullRecreateSandBoxValues() map[string]any {
	return map[string]any{
		"started":      true,
		"reason":       "maintenance",
		"operation_id": "op-1",
	}
}

func fullRecreateSandBoxRequestValues() map[string]any {
	return map[string]any{
		"preserve_data":                         true,
		"force":                                 true,
		"acknowledge_terminal_upgrade_schedule": true,
	}
}

func testSandboxRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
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

func TestW3SandboxSchemaRoundTrips(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"RecreateSandBoxRequest", schemaRecreateSandBoxRequest, fullRecreateSandBoxRequestValues()},
		{"RecreateSandBoxResponse", schemaRecreateSandBoxResponse, fullRecreateSandBoxValues()},
		{"ForceRecreateSandBoxRequest", schemaForceRecreateSandBoxRequest, map[string]any{}},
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

func TestW3SandboxRPCs(t *testing.T) {
	response := fullRecreateSandBoxValues()
	responseBytes, err := schemaRecreateSandBoxResponse.Encode(response)
	if err != nil {
		t.Fatalf("encode recreate response: %v", err)
	}

	var wantRecreateReq []byte
	wantRecreateReq = wire.AppendBoolField(wantRecreateReq, 1, true)
	wantRecreateReq = wire.AppendBoolField(wantRecreateReq, 2, true)
	wantRecreateReq = wire.AppendBoolField(wantRecreateReq, 3, true)
	testSandboxRPC(t, "RecreateSandBox", wantRecreateReq, responseBytes, response,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.RecreateSandBox(ctx, fullRecreateSandBoxRequestValues())
		})

	testSandboxRPC(t, "ForceRecreateSandBox", nil, responseBytes, response,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ForceRecreateSandBox(ctx)
		})
}
