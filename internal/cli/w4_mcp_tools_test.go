package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/wire"
)

const (
	cliMcpToolsConfigSecret = "MCP_TOOLS_CONFIG_SECRET_SENTINEL"
	cliMcpToolsArgsSecret   = "MCP_TOOLS_ARGS_SECRET_SENTINEL"
)

var cliMcpToolsResult = []byte{0x0a, 0x01, 0x58}

const cliMcpToolsListJSON = `{"server_identifiers":["f"],"mcp_config_json":"MCP_TOOLS_CONFIG_SECRET_SENTINEL","grok_bot_plugin_scope":{"agent_id":"ag","session_kind":"main"}}`

const cliMcpToolsExecJSON = `{"server_identifier":"srv","tool_name":"tool","args":{"token":"MCP_TOOLS_ARGS_SECRET_SENTINEL"},"mcp_config_json":"MCP_TOOLS_CONFIG_SECRET_SENTINEL"}`

func buildCLIListSandMcpToolsResponse() []byte {
	var server []byte
	server = wire.AppendStringField(server, 1, "sid")
	server = wire.AppendStringField(server, 2, "ok")
	server = wire.AppendBytesField(server, 3, []byte{0x0a, 0x01, 0x41})
	server = wire.AppendBytesField(server, 3, []byte{0x0a, 0x01, 0x42})
	server = wire.AppendStringField(server, 4, "acct")
	server = wire.AppendStringField(server, 5, "row")
	server = wire.AppendInt64Field(server, 6, 2)
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, server)
	return resp
}

func buildCLIExecuteSandMcpToolResponse() []byte {
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, cliMcpToolsResult)
	return resp
}

func TestCLIMcpToolsList(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIListSandMcpToolsResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"mcp", "tools", "list", "--server", "x", "--server", "y"}, opts); code != 0 {
		t.Fatalf("mcp tools list exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/ListSandMcpTools"; gotPath != wantPath {
		t.Fatalf("mcp tools list path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "0a01780a0179" {
		t.Fatalf("mcp tools list body = %s, want 0a01780a0179", got)
	}
	for _, want := range []string{"server_identifier: sid", "status: ok", "account_label: acct", "row_server_identifier: row", "served_by: 2", "tools: 2", "bytes: 3"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("mcp tools list output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	path := writeCLIMcpFile(t, "tools-list.json", cliMcpToolsListJSON)
	if code := Run(ctx, []string{"mcp", "tools", "list", "--file", path}, opts); code != 0 {
		t.Fatalf("mcp tools list --file exited %d: %s", code, errBuf.String())
	}
	if gotPath != "/"+dashboard.ServiceDashboard+"/ListSandMcpTools" {
		t.Fatalf("mcp tools list --file path = %q", gotPath)
	}
	if !strings.Contains(hexBytes(gotBody), "4d43505f544f4f4c535f434f4e4649475f5345435245545f53454e54494e454c") {
		t.Fatalf("mcp tools list --file body missing config json: %s", hexBytes(gotBody))
	}
	if strings.Contains(out.String(), cliMcpToolsConfigSecret) || strings.Contains(errBuf.String(), cliMcpToolsConfigSecret) {
		t.Fatalf("mcp tools list leaked config secret: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "tools", "list", "--file", path, "--json"}, opts); code != 0 {
		t.Fatalf("mcp tools list --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp tools list json: %v\n%s", err, out.String())
	}
	servers, _ := res["servers"].([]any)
	if len(servers) != 1 {
		t.Fatalf("servers length = %d, want 1: %s", len(servers), out.String())
	}
	server, _ := servers[0].(map[string]any)
	tools, _ := server["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools length = %d, want 2: %s", len(tools), out.String())
	}
	if tools[0] != base64.StdEncoding.EncodeToString([]byte{0x0a, 0x01, 0x41}) {
		t.Fatalf("tools[0] = %#v, want base64 of raw tool bytes", tools[0])
	}
	if strings.Contains(out.String(), cliMcpToolsConfigSecret) || strings.Contains(errBuf.String(), cliMcpToolsConfigSecret) {
		t.Fatalf("mcp tools list --json leaked config secret: out=%q err=%q", out.String(), errBuf.String())
	}

	for _, args := range [][]string{
		{"mcp", "tools", "list", "extra"},
		{"mcp", "tools", "list", "--server", ""},
		{"mcp", "tools", "list", "--file", "/does/not/exist.json"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
		if errBuf.Len() == 0 {
			t.Fatalf("%v produced no stderr", args)
		}
	}
}

func TestCLIMcpToolsExec(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIExecuteSandMcpToolResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	path := writeCLIMcpFile(t, "tools-exec.json", cliMcpToolsExecJSON)

	if code := Run(ctx, []string{"mcp", "tools", "exec", "--file", path}, opts); code != 0 {
		t.Fatalf("mcp tools exec exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/ExecuteSandMcpTool"; gotPath != wantPath {
		t.Fatalf("mcp tools exec path = %q, want %q", gotPath, wantPath)
	}
	if !strings.Contains(out.String(), "result: 3 bytes") {
		t.Fatalf("mcp tools exec output = %q, want result byte length", out.String())
	}
	if strings.Contains(out.String(), cliMcpToolsConfigSecret) || strings.Contains(errBuf.String(), cliMcpToolsConfigSecret) ||
		strings.Contains(out.String(), cliMcpToolsArgsSecret) || strings.Contains(errBuf.String(), cliMcpToolsArgsSecret) {
		t.Fatalf("mcp tools exec leaked secret: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "tools", "exec", "--file", path, "--json"}, opts); code != 0 {
		t.Fatalf("mcp tools exec --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp tools exec json: %v\n%s", err, out.String())
	}
	if res["result"] != base64.StdEncoding.EncodeToString(cliMcpToolsResult) {
		t.Fatalf("result = %#v, want base64 of raw result bytes", res["result"])
	}
	if strings.Contains(out.String(), cliMcpToolsConfigSecret) || strings.Contains(errBuf.String(), cliMcpToolsConfigSecret) ||
		strings.Contains(out.String(), cliMcpToolsArgsSecret) || strings.Contains(errBuf.String(), cliMcpToolsArgsSecret) {
		t.Fatalf("mcp tools exec --json leaked secret: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(cliMcpToolsExecJSON)
	if code := Run(ctx, []string{"mcp", "tools", "exec", "--stdin"}, opts); code != 0 {
		t.Fatalf("mcp tools exec --stdin exited %d: %s", code, errBuf.String())
	}
	if calls != 3 {
		t.Fatalf("mcp tools exec calls = %d, want 3", calls)
	}
	if got := hexBytes(gotBody); got == "" {
		t.Fatalf("mcp tools exec --stdin sent empty body")
	}
	if strings.Contains(out.String(), cliMcpToolsConfigSecret) || strings.Contains(out.String(), cliMcpToolsArgsSecret) {
		t.Fatalf("mcp tools exec --stdin leaked secret: %q", out.String())
	}

	before := calls
	for _, args := range [][]string{
		{"mcp", "tools", "exec"},
		{"mcp", "tools", "exec", "--file", path, "--stdin"},
		{"mcp", "tools", "exec", "--file", path, "extra"},
		{"mcp", "tools", "exec", "--file", "/does/not/exist.json"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
	if calls != before {
		t.Fatalf("usage errors made %d extra RPC calls", calls-before)
	}
}

func TestCLIMcpToolsGroupUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"mcp", "tools"},
		{"mcp", "tools", "bogus"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
		if errBuf.Len() == 0 {
			t.Fatalf("%v produced no stderr", args)
		}
	}
}

func TestCLIMcpToolsRPCErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	path := writeCLIMcpFile(t, "tools-exec.json", cliMcpToolsExecJSON)

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"mcp", "tools", "list", "--server", "s"}, "ListSandMcpTools"},
		{[]string{"mcp", "tools", "exec", "--file", path}, "ExecuteSandMcpTool"},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		if out.Len() != 0 {
			t.Fatalf("%v wrote stdout on RPC error: %q", tc.args, out.String())
		}
		errStr := errBuf.String()
		if !strings.HasPrefix(errStr, "error: ") {
			t.Fatalf("%v stderr should start with \"error: \": %q", tc.args, errStr)
		}
		if !strings.Contains(errStr, "aiserver.v1.DashboardService/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
		if strings.Contains(errStr, cliMcpToolsConfigSecret) || strings.Contains(errStr, cliMcpToolsArgsSecret) {
			t.Fatalf("%v stderr leaked secret: %q", tc.args, errStr)
		}
	}
}
