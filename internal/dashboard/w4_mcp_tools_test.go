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

func listSandMcpToolsRequestValues() map[string]any {
	return map[string]any{
		"server_identifiers": []any{"a", "b"},
		"mcp_config_json":    "cfg",
		"grok_bot_plugin_scope": map[string]any{
			"agent_id":     "ag",
			"session_kind": "main",
		},
	}
}

func listSandMcpToolsResponseValues() map[string]any {
	return map[string]any{
		"servers": []any{
			map[string]any{
				"server_identifier":     "sid",
				"status":                "ok",
				"tools":                 []any{[]byte{0x0a, 0x01, 0x41}, []byte{0x0a, 0x01, 0x42}},
				"account_label":         "acct",
				"row_server_identifier": "row",
				"served_by":             int32(2),
			},
		},
	}
}

func executeSandMcpToolRequestValues() map[string]any {
	return map[string]any{
		"server_identifier": "srv",
		"tool_name":         "tool",
		"args": map[string]any{
			"n":     float64(3),
			"token": "SECRET",
		},
		"tool_call_id":    "call",
		"agent_id":        "ag",
		"turn_id":         "turn",
		"mcp_config_json": "cfg2",
		"grok_bot_plugin_scope": map[string]any{
			"agent_id":     "ag",
			"session_kind": "main",
		},
	}
}

func executeSandMcpToolResponseValues() map[string]any {
	return map[string]any{
		"result": []byte{0x0a, 0x01, 0x58},
	}
}

func TestMcpToolsSchemasRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"ListSandMcpToolsRequest", schemaListSandMcpToolsRequest, listSandMcpToolsRequestValues()},
		{"ListSandMcpToolsResponse", schemaListSandMcpToolsResponse, listSandMcpToolsResponseValues()},
		{"ListSandMcpToolsResponse.Server", schemaListSandMcpToolsResponse_Server, listSandMcpToolsResponseValues()["servers"].([]any)[0].(map[string]any)},
		{"ExecuteSandMcpToolRequest", schemaExecuteSandMcpToolRequest, executeSandMcpToolRequestValues()},
		{"ExecuteSandMcpToolResponse", schemaExecuteSandMcpToolResponse, executeSandMcpToolResponseValues()},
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

func TestListSandMcpTools(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaListSandMcpToolsResponse.Encode(listSandMcpToolsResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.ListSandMcpTools(context.Background(), listSandMcpToolsRequestValues())
	if err != nil {
		t.Fatalf("ListSandMcpTools: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/ListSandMcpTools"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a01610a016212036366671a0a0a02616712046d61696e"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := listSandMcpToolsResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestExecuteSandMcpTool(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaExecuteSandMcpToolResponse.Encode(executeSandMcpToolResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.ExecuteSandMcpTool(context.Background(), executeSandMcpToolRequestValues())
	if err != nil {
		t.Fatalf("ExecuteSandMcpTool: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/ExecuteSandMcpTool"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a037372761204746f6f6c1a230a0e0a016e12091100000000000008400a110a05746f6b656e12081a06534543524554220463616c6c2a02616732047475726e3a0463666732420a0a02616712046d61696e"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	decoded, err := schemaExecuteSandMcpToolRequest.Decode(gotBody)
	if err != nil {
		t.Fatalf("decode request: %v", err)
	}
	wantArgs := executeSandMcpToolRequestValues()["args"].(map[string]any)
	if !reflect.DeepEqual(decoded["args"], wantArgs) {
		t.Fatalf("args round trip mismatch\n got: %#v\nwant: %#v", decoded["args"], wantArgs)
	}
	if want := executeSandMcpToolResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestMcpToolsRPCsTruncated(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"ListSandMcpTools", func(c *Client) error {
			_, err := c.ListSandMcpTools(context.Background(), map[string]any{})
			return err
		}},
		{"ExecuteSandMcpTool", func(c *Client) error {
			_, err := c.ExecuteSandMcpTool(context.Background(), map[string]any{})
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

func TestMcpToolsRPCsHTTPError(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"ListSandMcpTools", func(c *Client) error {
			_, err := c.ListSandMcpTools(context.Background(), map[string]any{})
			return err
		}},
		{"ExecuteSandMcpTool", func(c *Client) error {
			_, err := c.ExecuteSandMcpTool(context.Background(), map[string]any{})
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
