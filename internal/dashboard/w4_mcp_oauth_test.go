package dashboard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func completeMcpOAuthRequestValues() map[string]any {
	return map[string]any{"state_id": "st", "authorization_code": "ac"}
}

func completeMcpOAuthResponseValues() map[string]any {
	return map[string]any{
		"post_auth_return_url": "https://return.example.test",
		"account_key":          "acct-1",
	}
}

func deleteMcpOAuthAccountRequestValues() map[string]any {
	return map[string]any{"server_id": int32(3), "account_key": "ak"}
}

func deleteMcpOAuthTokenRequestValues() map[string]any {
	return map[string]any{
		"server_url":         "su",
		"service_account_id": "sa",
		"source":             "src",
		"account_key":        "ak",
	}
}

func renameMcpOAuthAccountRequestValues() map[string]any {
	return map[string]any{"server_id": int32(3), "account_key": "ak", "new_account_key": "nk"}
}

func validateMcpOAuthTokensRequestValues() map[string]any {
	return map[string]any{
		"server_urls":        []any{"u1", "u2"},
		"service_account_id": "sa",
		"targets":            []any{map[string]any{"server_url": "tu", "account_key": "ta"}},
		"server_identifiers": []any{"si"},
	}
}

func validateMcpOAuthTokensResponseValues() map[string]any {
	return map[string]any{
		"results": []any{
			map[string]any{
				"server_url":        "https://a.example.test",
				"has_valid_token":   true,
				"account_key":       "k",
				"server_identifier": "sid",
				"served_by":         int32(2),
			},
			map[string]any{
				"server_url":  "https://b.example.test",
				"account_key": "k2",
			},
		},
	}
}

func TestMcpOAuthSchemasRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"CompleteMcpOAuthRequest", schemaCompleteMcpOAuthRequest, completeMcpOAuthRequestValues()},
		{"CompleteMcpOAuthResponse", schemaCompleteMcpOAuthResponse, completeMcpOAuthResponseValues()},
		{"DeleteMcpOAuthAccountRequest", schemaDeleteMcpOAuthAccountRequest, deleteMcpOAuthAccountRequestValues()},
		{"DeleteMcpOAuthAccountResponse", schemaDeleteMcpOAuthAccountResponse, map[string]any{}},
		{"DeleteMcpOAuthTokenRequest", schemaDeleteMcpOAuthTokenRequest, deleteMcpOAuthTokenRequestValues()},
		{"DeleteMcpOAuthTokenResponse", schemaDeleteMcpOAuthTokenResponse, map[string]any{}},
		{"RenameMcpOAuthAccountRequest", schemaRenameMcpOAuthAccountRequest, renameMcpOAuthAccountRequestValues()},
		{"RenameMcpOAuthAccountResponse", schemaRenameMcpOAuthAccountResponse, map[string]any{}},
		{"ValidateMcpOAuthTokensRequest", schemaValidateMcpOAuthTokensRequest, validateMcpOAuthTokensRequestValues()},
		{"ValidateMcpOAuthTokensRequest.Target", schemaValidateMcpOAuthTokensRequest_Target, map[string]any{"server_url": "tu", "account_key": "ta"}},
		{"ValidateMcpOAuthTokensResponse", schemaValidateMcpOAuthTokensResponse, validateMcpOAuthTokensResponseValues()},
		{"ValidateMcpOAuthTokensResponse.Result", schemaValidateMcpOAuthTokensResponse_Result, validateMcpOAuthTokensResponseValues()["results"].([]any)[0].(map[string]any)},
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

func TestCompleteMcpOAuth(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaCompleteMcpOAuthResponse.Encode(completeMcpOAuthResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.CompleteMcpOAuth(context.Background(), "st", "ac")
	if err != nil {
		t.Fatalf("CompleteMcpOAuth: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/CompleteMcpOAuth"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a02737412026163"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := completeMcpOAuthResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestDeleteMcpOAuthAccount(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.DeleteMcpOAuthAccount(context.Background(), 3, "ak")
	if err != nil {
		t.Fatalf("DeleteMcpOAuthAccount: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/DeleteMcpOAuthAccount"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "08031202616b"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := map[string]any{}; !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestDeleteMcpOAuthToken(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.DeleteMcpOAuthToken(context.Background(), deleteMcpOAuthTokenRequestValues())
	if err != nil {
		t.Fatalf("DeleteMcpOAuthToken: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/DeleteMcpOAuthToken"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a027375120273611a037372632202616b"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := map[string]any{}; !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestRenameMcpOAuthAccount(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.RenameMcpOAuthAccount(context.Background(), 3, "ak", "nk")
	if err != nil {
		t.Fatalf("RenameMcpOAuthAccount: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/RenameMcpOAuthAccount"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "08031202616b1a026e6b"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := map[string]any{}; !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestValidateMcpOAuthTokens(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaValidateMcpOAuthTokensResponse.Encode(validateMcpOAuthTokensResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.ValidateMcpOAuthTokens(context.Background(), validateMcpOAuthTokensRequestValues())
	if err != nil {
		t.Fatalf("ValidateMcpOAuthTokens: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/ValidateMcpOAuthTokens"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a0275310a027532120273611a080a0274751202746122027369"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := validateMcpOAuthTokensResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestMcpOAuthRPCsTruncated(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"CompleteMcpOAuth", func(c *Client) error {
			_, err := c.CompleteMcpOAuth(context.Background(), "st", "ac")
			return err
		}},
		{"DeleteMcpOAuthAccount", func(c *Client) error {
			_, err := c.DeleteMcpOAuthAccount(context.Background(), 1, "k")
			return err
		}},
		{"DeleteMcpOAuthToken", func(c *Client) error {
			_, err := c.DeleteMcpOAuthToken(context.Background(), map[string]any{})
			return err
		}},
		{"RenameMcpOAuthAccount", func(c *Client) error {
			_, err := c.RenameMcpOAuthAccount(context.Background(), 1, "k", "k2")
			return err
		}},
		{"ValidateMcpOAuthTokens", func(c *Client) error {
			_, err := c.ValidateMcpOAuthTokens(context.Background(), map[string]any{})
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A lone tag byte leaves the varint value truncated.
		_, _ = w.Write([]byte{0x08})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	for _, tc := range cases {
		err := tc.call(client)
		var rpcErr *connect.RPCError
		if !errors.As(err, &rpcErr) {
			t.Fatalf("%s: expected *connect.RPCError, got %T: %v", tc.method, err, err)
		}
		if want := ServiceDashboard + "/" + tc.method; rpcErr.RPC != want {
			t.Fatalf("%s: RPC = %q, want %q", tc.method, rpcErr.RPC, want)
		}
	}
}

func TestMcpOAuthRPCsHTTPError(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"CompleteMcpOAuth", func(c *Client) error {
			_, err := c.CompleteMcpOAuth(context.Background(), "st", "ac")
			return err
		}},
		{"DeleteMcpOAuthAccount", func(c *Client) error {
			_, err := c.DeleteMcpOAuthAccount(context.Background(), 1, "k")
			return err
		}},
		{"DeleteMcpOAuthToken", func(c *Client) error {
			_, err := c.DeleteMcpOAuthToken(context.Background(), map[string]any{})
			return err
		}},
		{"RenameMcpOAuthAccount", func(c *Client) error {
			_, err := c.RenameMcpOAuthAccount(context.Background(), 1, "k", "k2")
			return err
		}},
		{"ValidateMcpOAuthTokens", func(c *Client) error {
			_, err := c.ValidateMcpOAuthTokens(context.Background(), map[string]any{})
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	for _, tc := range cases {
		err := tc.call(client)
		var rpcErr *connect.RPCError
		if !errors.As(err, &rpcErr) {
			t.Fatalf("%s: expected *connect.RPCError, got %T: %v", tc.method, err, err)
		}
		if want := ServiceDashboard + "/" + tc.method; rpcErr.RPC != want {
			t.Fatalf("%s: RPC = %q, want %q", tc.method, rpcErr.RPC, want)
		}
		if rpcErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("%s: StatusCode = %d, want %d", tc.method, rpcErr.StatusCode, http.StatusInternalServerError)
		}
		if !strings.Contains(rpcErr.Message, "boom") {
			t.Fatalf("%s: message = %q, want boom detail", tc.method, rpcErr.Message)
		}
	}
}
