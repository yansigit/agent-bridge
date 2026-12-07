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

func availableMcpServersRequestValues() map[string]any {
	return map[string]any{
		"grok_bot_plugin_scope": map[string]any{
			"agent_id":     "a",
			"session_kind": "s",
		},
		"grok_bot_agent_id": "b",
	}
}

func availableMcpServersResponseValues() map[string]any {
	return map[string]any{
		"servers": []any{
			map[string]any{
				"id":                            int32(7),
				"name":                          "srv",
				"is_team_server":                true,
				"enabled":                       true,
				"type":                          "http",
				"command":                       "cmd",
				"args":                          []any{"x", "y"},
				"url":                           "https://example.test",
				"plugin_id":                     int64(9),
				"is_unseen":                     true,
				"user_has_access_token":         true,
				"is_required":                   true,
				"managed_by_team_plugin_policy": true,
				"disabled_by_team_admin_policy": true,
				"server_identifier":             "sid",
				"owning_team_id":                int32(3),
				"accounts":                      []any{map[string]any{"account_key": "k", "server_identifier": "si", "user_has_access_token": true}},
				"has_static_credential_headers": true,
				"served_by":                     int32(2),
			},
		},
	}
}

func mcpConfigResponseValues() map[string]any {
	return map[string]any{
		"config_json": `{"mcpServers":{}}`,
		"server_metadata_by_name": map[string]any{
			"srv": map[string]any{"plugin_id": int64(5), "server_id": int64(9)},
		},
	}
}

func pluginMcpConfigResponseValues() map[string]any {
	return map[string]any{"config_json": `{"a":1}`, "commit_sha": "abc123"}
}

func checkHttpMcpStatusRequestValues() map[string]any {
	return map[string]any{
		"server_ids":           []any{int32(1), int32(2)},
		"oauth_redirect_uri":   "u",
		"team_id":              int32(3),
		"service_account_id":   "sa",
		"force_reauth":         true,
		"service_account_type": "t",
		"post_auth_return_url": "r",
		"account_key":          "k",
		"server_identifiers":   []any{"x", "y"},
	}
}

func checkHttpMcpStatusResponseValues() map[string]any {
	return map[string]any{
		"statuses": []any{
			map[string]any{
				"id":                int32(3),
				"is_available":      true,
				"requires_auth":     true,
				"auth_url":          "https://auth.example.test",
				"error":             "none",
				"has_valid_token":   true,
				"server_identifier": "sid",
				"served_by":         int32(2),
			},
		},
	}
}

func setMcpConfigRequestValues() map[string]any {
	return map[string]any{
		"team_scope":         true,
		"team_id":            int32(2),
		"config_json":        "{}",
		"server_renames":     map[string]any{"a": "b"},
		"server_ids_by_name": map[string]any{"a": int64(5)},
	}
}

func TestMcpSchemasRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"GrokBotPluginScope", schemaGrokBotPluginScope, map[string]any{
			"agent_id":     "agent-1",
			"session_kind": "main",
		}},
		{"GetAvailableMcpServersRequest", schemaGetAvailableMcpServersRequest, availableMcpServersRequestValues()},
		{"GetAvailableMcpServersResponse", schemaGetAvailableMcpServersResponse, availableMcpServersResponseValues()},
		{"GetAvailableMcpServersResponse.McpServerInfo", schemaGetAvailableMcpServersResponse_McpServerInfo, availableMcpServersResponseValues()["servers"].([]any)[0].(map[string]any)},
		{"GetAvailableMcpServersResponse.McpAccountInfo", schemaGetAvailableMcpServersResponse_McpAccountInfo, map[string]any{
			"account_key":           "k",
			"server_identifier":     "si",
			"user_has_access_token": true,
		}},
		{"GetMcpConfigRequest", schemaGetMcpConfigRequest, map[string]any{
			"team_scope":     true,
			"team_id":        int32(7),
			"redact_secrets": true,
		}},
		{"GetMcpConfigResponse", schemaGetMcpConfigResponse, mcpConfigResponseValues()},
		{"McpServerMetadata", schemaMcpServerMetadata, map[string]any{
			"plugin_id": int64(5),
			"server_id": int64(9),
		}},
		{"SetMcpConfigRequest", schemaSetMcpConfigRequest, setMcpConfigRequestValues()},
		{"SetMcpConfigResponse", schemaSetMcpConfigResponse, map[string]any{}},
		{"GetPluginMcpConfigRequest", schemaGetPluginMcpConfigRequest, map[string]any{"plugin_id": int64(42)}},
		{"GetPluginMcpConfigResponse", schemaGetPluginMcpConfigResponse, pluginMcpConfigResponseValues()},
		{"CheckHttpMcpStatusRequest", schemaCheckHttpMcpStatusRequest, checkHttpMcpStatusRequestValues()},
		{"CheckHttpMcpStatusResponse", schemaCheckHttpMcpStatusResponse, checkHttpMcpStatusResponseValues()},
		{"CheckHttpMcpStatusResponse.ServerStatus", schemaCheckHttpMcpStatusResponse_ServerStatus, checkHttpMcpStatusResponseValues()["statuses"].([]any)[0].(map[string]any)},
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

func TestGetAvailableMcpServers(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaGetAvailableMcpServersResponse.Encode(availableMcpServersResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetAvailableMcpServers(context.Background(), availableMcpServersRequestValues())
	if err != nil {
		t.Fatalf("GetAvailableMcpServers: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetAvailableMcpServers"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a060a0161120173120162"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := availableMcpServersResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetMcpConfig(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaGetMcpConfigResponse.Encode(mcpConfigResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetMcpConfig(context.Background(), true, 7, true)
	if err != nil {
		t.Fatalf("GetMcpConfig: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetMcpConfig"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "080110071801"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := mcpConfigResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestSetMcpConfig(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.SetMcpConfig(context.Background(), setMcpConfigRequestValues())
	if err != nil {
		t.Fatalf("SetMcpConfig: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/SetMcpConfig"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "080110021a027b7d22060a01611201622a050a01611005"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := map[string]any{}; !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetPluginMcpConfig(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaGetPluginMcpConfigResponse.Encode(pluginMcpConfigResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetPluginMcpConfig(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetPluginMcpConfig: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetPluginMcpConfig"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "082a"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := pluginMcpConfigResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestCheckHttpMcpStatus(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaCheckHttpMcpStatusResponse.Encode(checkHttpMcpStatusResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.CheckHttpMcpStatus(context.Background(), checkHttpMcpStatusRequestValues())
	if err != nil {
		t.Fatalf("CheckHttpMcpStatus: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/CheckHttpMcpStatus"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a02010212017518032202736128013201743a017242016b4a01784a0179"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := checkHttpMcpStatusResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestMcpRPCsTruncated(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"GetAvailableMcpServers", func(c *Client) error {
			_, err := c.GetAvailableMcpServers(context.Background(), map[string]any{})
			return err
		}},
		{"GetMcpConfig", func(c *Client) error {
			_, err := c.GetMcpConfig(context.Background(), false, 0, true)
			return err
		}},
		{"SetMcpConfig", func(c *Client) error {
			_, err := c.SetMcpConfig(context.Background(), map[string]any{})
			return err
		}},
		{"GetPluginMcpConfig", func(c *Client) error {
			_, err := c.GetPluginMcpConfig(context.Background(), 1)
			return err
		}},
		{"CheckHttpMcpStatus", func(c *Client) error {
			_, err := c.CheckHttpMcpStatus(context.Background(), map[string]any{})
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

func TestMcpRPCsHTTPError(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"GetAvailableMcpServers", func(c *Client) error {
			_, err := c.GetAvailableMcpServers(context.Background(), map[string]any{})
			return err
		}},
		{"GetMcpConfig", func(c *Client) error {
			_, err := c.GetMcpConfig(context.Background(), false, 0, true)
			return err
		}},
		{"SetMcpConfig", func(c *Client) error {
			_, err := c.SetMcpConfig(context.Background(), map[string]any{})
			return err
		}},
		{"GetPluginMcpConfig", func(c *Client) error {
			_, err := c.GetPluginMcpConfig(context.Background(), 1)
			return err
		}},
		{"CheckHttpMcpStatus", func(c *Client) error {
			_, err := c.CheckHttpMcpStatus(context.Background(), map[string]any{})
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
