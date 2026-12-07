package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/wire"
)

const (
	cliMcpConfigSecret = "MCP_CONFIG_SECRET_SENTINEL"
	cliMcpSetSecret    = "MCP_SET_SECRET_SENTINEL"
	cliMcpPluginSecret = "MCP_PLUGIN_SECRET_SENTINEL"
	cliMcpAuthSecret   = "MCP_AUTH_SECRET_SENTINEL"
)

const cliMcpSetJSON = `{"config_json":"{\"env\":{\"TOKEN\":\"MCP_SET_SECRET_SENTINEL\"}}","server_renames":{"old":"new"},"server_ids_by_name":{"old":5}}`

func buildCLIMcpServersResponse() []byte {
	var info []byte
	info = wire.AppendInt64Field(info, 1, 7)
	info = wire.AppendStringField(info, 2, "srv")
	info = wire.AppendBoolField(info, 4, true)
	info = wire.AppendStringField(info, 5, "http")
	info = wire.AppendStringField(info, 8, "https://srv.example.test")
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, info)
	return resp
}

func buildCLIMcpConfigResponse() []byte {
	configJSON := `{"env":{"TOKEN":"` + cliMcpConfigSecret + `"}}`
	var meta []byte
	meta = wire.AppendInt64Field(meta, 1, 5)
	meta = wire.AppendInt64Field(meta, 2, 9)
	var entry []byte
	entry = wire.AppendStringField(entry, 1, "srv")
	entry = wire.AppendBytesField(entry, 2, meta)
	var resp []byte
	resp = wire.AppendStringField(resp, 1, configJSON)
	resp = wire.AppendBytesField(resp, 2, entry)
	return resp
}

func buildCLIPluginMcpConfigResponse() []byte {
	configJSON := `{"env":{"TOKEN":"` + cliMcpPluginSecret + `"}}`
	var resp []byte
	resp = wire.AppendStringField(resp, 1, configJSON)
	resp = wire.AppendStringField(resp, 2, "abc123")
	return resp
}

func buildCLICheckHttpMcpStatusResponse() []byte {
	authURL := "https://auth.example.test/?token=" + cliMcpAuthSecret
	var status []byte
	status = wire.AppendInt64Field(status, 1, 3)
	status = wire.AppendBoolField(status, 2, true)
	status = wire.AppendOptionalStringField(status, 4, authURL)
	status = wire.AppendBoolField(status, 6, true)
	status = wire.AppendInt64Field(status, 8, 2)
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, status)
	return resp
}

func writeCLIMcpFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}
	return path
}

func TestCLIMcpServers(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIMcpServersResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"mcp", "servers"}, opts); code != 0 {
		t.Fatalf("mcp servers exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/GetAvailableMcpServers"; gotPath != wantPath {
		t.Fatalf("mcp servers path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("mcp servers without --agent sent body %x, want empty", gotBody)
	}
	for _, want := range []string{"ID", "NAME", "srv", "http", "https://srv.example.test"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("mcp servers output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "servers", "--agent", "agent-1"}, opts); code != 0 {
		t.Fatalf("mcp servers --agent exited %d: %s", code, errBuf.String())
	}
	const wantHex = "12076167656e742d31"
	if got := hexBytes(gotBody); got != wantHex {
		t.Fatalf("mcp servers --agent body = %s, want %s", got, wantHex)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "servers", "--json"}, opts); code != 0 {
		t.Fatalf("mcp servers --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp servers json: %v\n%s", err, out.String())
	}
	servers, _ := res["servers"].([]any)
	if len(servers) != 1 {
		t.Fatalf("servers length = %d, want 1: %s", len(servers), out.String())
	}
	if server, _ := servers[0].(map[string]any); server["name"] != "srv" || server["id"].(float64) != 7 {
		t.Fatalf("unexpected mcp servers json: %#v", res)
	}
}

func TestCLIMcpConfigGet(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIMcpConfigResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"mcp", "config", "get"}, opts); code != 0 {
		t.Fatalf("mcp config get exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/GetMcpConfig"; gotPath != wantPath {
		t.Fatalf("mcp config get path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "1801" {
		t.Fatalf("mcp config get body = %s, want 1801 (redact_secrets=true)", got)
	}
	if strings.Contains(out.String(), cliMcpConfigSecret) {
		t.Fatalf("mcp config get leaked secret: %q", out.String())
	}
	for _, want := range []string{"config_json: [redacted]", "bytes", "server_metadata_by_name.srv.server_id: 9"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("mcp config get output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "config", "get", "--json"}, opts); code != 0 {
		t.Fatalf("mcp config get --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp config get json: %v\n%s", err, out.String())
	}
	if res["config_json"] != "[redacted]" {
		t.Fatalf("config_json not redacted: %#v", res)
	}
	if strings.Contains(out.String(), cliMcpConfigSecret) {
		t.Fatalf("mcp config get --json leaked secret: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "config", "get", "--team-id", "7"}, opts); code != 0 {
		t.Fatalf("mcp config get --team-id exited %d: %s", code, errBuf.String())
	}
	if got := hexBytes(gotBody); got != "080110071801" {
		t.Fatalf("mcp config get --team-id body = %s, want 080110071801", got)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "config", "get", "--show-secrets"}, opts); code != 0 {
		t.Fatalf("mcp config get --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliMcpConfigSecret) {
		t.Fatalf("mcp config get --show-secrets did not reveal config: %q", out.String())
	}
	if got := hexBytes(gotBody); got != "" {
		t.Fatalf("mcp config get --show-secrets body = %s, want empty (redact_secrets=false)", got)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "config", "get", "--show-secrets", "--json"}, opts); code != 0 {
		t.Fatalf("mcp config get --show-secrets --json exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliMcpConfigSecret) {
		t.Fatalf("mcp config get --show-secrets --json did not reveal config: %q", out.String())
	}
	if calls != 5 {
		t.Fatalf("mcp config get calls = %d, want 5", calls)
	}
}

func TestCLIMcpConfigSet(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	path := writeCLIMcpFile(t, "set.json", cliMcpSetJSON)

	// Without --yes: usage error and no RPC call.
	if code := Run(ctx, []string{"mcp", "config", "set", "--file", path}, opts); code != 2 {
		t.Fatalf("mcp config set without --yes exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
	if calls != 0 {
		t.Fatalf("mcp config set without --yes made %d RPC calls, want 0", calls)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("mcp config set without --yes stderr missing --yes: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "config", "set", "--file", path, "--yes", "--team-id", "4"}, opts); code != 0 {
		t.Fatalf("mcp config set exited %d: %s", code, errBuf.String())
	}
	if calls != 1 {
		t.Fatalf("mcp config set calls = %d, want 1", calls)
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/SetMcpConfig"; gotPath != wantPath {
		t.Fatalf("mcp config set path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); !strings.HasPrefix(got, "08011004") {
		t.Fatalf("mcp config set body = %s, want team_scope/team_id prefix 08011004", got)
	}
	if !strings.Contains(out.String(), "updated MCP config") {
		t.Fatalf("mcp config set output = %q", out.String())
	}
	if strings.Contains(out.String(), cliMcpSetSecret) || strings.Contains(errBuf.String(), cliMcpSetSecret) {
		t.Fatalf("mcp config set leaked config: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(cliMcpSetJSON)
	if code := Run(ctx, []string{"mcp", "config", "set", "--stdin", "--yes", "--json"}, opts); code != 0 {
		t.Fatalf("mcp config set --stdin exited %d: %s", code, errBuf.String())
	}
	if calls != 2 {
		t.Fatalf("mcp config set --stdin calls = %d, want 2", calls)
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp config set json: %v\n%s", err, out.String())
	}
	if len(res) != 0 {
		t.Fatalf("mcp config set json = %#v, want empty object", res)
	}
	if strings.Contains(out.String(), cliMcpSetSecret) || strings.Contains(errBuf.String(), cliMcpSetSecret) {
		t.Fatalf("mcp config set --json leaked config: out=%q err=%q", out.String(), errBuf.String())
	}

	before := calls
	for _, args := range [][]string{
		{"mcp", "config", "set", "--yes"},
		{"mcp", "config", "set", "--file", path, "--stdin", "--yes"},
		{"mcp", "config", "set", "--file", path, "--yes", "extra"},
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

func TestCLIMcpPluginConfig(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIPluginMcpConfigResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"mcp", "plugin-config", "42"}, opts); code != 0 {
		t.Fatalf("mcp plugin-config exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/GetPluginMcpConfig"; gotPath != wantPath {
		t.Fatalf("mcp plugin-config path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "082a" {
		t.Fatalf("mcp plugin-config body = %s, want 082a", got)
	}
	if strings.Contains(out.String(), cliMcpPluginSecret) {
		t.Fatalf("mcp plugin-config leaked secret: %q", out.String())
	}
	for _, want := range []string{"config_json: [redacted]", "bytes", "commit_sha: abc123"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("mcp plugin-config output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "plugin-config", "42", "--json"}, opts); code != 0 {
		t.Fatalf("mcp plugin-config --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp plugin-config json: %v\n%s", err, out.String())
	}
	if res["config_json"] != "[redacted]" || res["commit_sha"] != "abc123" {
		t.Fatalf("unexpected mcp plugin-config json: %#v", res)
	}
	if strings.Contains(out.String(), cliMcpPluginSecret) {
		t.Fatalf("mcp plugin-config --json leaked secret: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "plugin-config", "42", "--show-secrets"}, opts); code != 0 {
		t.Fatalf("mcp plugin-config --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliMcpPluginSecret) {
		t.Fatalf("mcp plugin-config --show-secrets did not reveal config: %q", out.String())
	}
}

func TestCLIMcpCheck(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLICheckHttpMcpStatusResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"mcp", "check", "--server-id", "1", "--server-id", "2"}, opts); code != 0 {
		t.Fatalf("mcp check exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/CheckHttpMcpStatus"; gotPath != wantPath {
		t.Fatalf("mcp check path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "0a020102" {
		t.Fatalf("mcp check body = %s, want 0a020102", got)
	}
	if strings.Contains(out.String(), cliMcpAuthSecret) {
		t.Fatalf("mcp check leaked auth url: %q", out.String())
	}
	if !strings.Contains(out.String(), "auth_url: [redacted]") {
		t.Fatalf("mcp check did not redact auth_url:\n%s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "check", "--server-id", "1", "--json"}, opts); code != 0 {
		t.Fatalf("mcp check --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp check json: %v\n%s", err, out.String())
	}
	statuses, _ := res["statuses"].([]any)
	if len(statuses) != 1 {
		t.Fatalf("statuses length = %d, want 1: %s", len(statuses), out.String())
	}
	status, _ := statuses[0].(map[string]any)
	if status["auth_url"] != "[redacted]" || status["id"].(float64) != 3 {
		t.Fatalf("unexpected mcp check json: %#v", res)
	}
	if strings.Contains(out.String(), cliMcpAuthSecret) {
		t.Fatalf("mcp check --json leaked auth url: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "check", "--server-id", "1", "--show-url"}, opts); code != 0 {
		t.Fatalf("mcp check --show-url exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliMcpAuthSecret) {
		t.Fatalf("mcp check --show-url did not reveal auth url: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	path := writeCLIMcpFile(t, "check.json", `{"server_ids":[3],"account_key":"acct"}`)
	if code := Run(ctx, []string{"mcp", "check", "--file", path}, opts); code != 0 {
		t.Fatalf("mcp check --file exited %d: %s", code, errBuf.String())
	}
	if got := hexBytes(gotBody); got != "0a0103420461636374" {
		t.Fatalf("mcp check --file body = %s, want 0a0103420461636374", got)
	}
}

func TestCLIMcpGroupUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	path := writeCLIMcpFile(t, "usage.json", `{}`)
	cases := [][]string{
		{"mcp"},
		{"mcp", "bogus"},
		{"mcp", "config"},
		{"mcp", "config", "bogus"},
		{"mcp", "servers", "extra"},
		{"mcp", "config", "get", "extra"},
		{"mcp", "config", "set"},
		{"mcp", "config", "set", "--yes"},
		{"mcp", "plugin-config"},
		{"mcp", "plugin-config", "0"},
		{"mcp", "plugin-config", "abc"},
		{"mcp", "check"},
		{"mcp", "check", "--server-id", "0"},
		{"mcp", "check", "--file", path, "--server-id", "1"},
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

func TestCLIMcpAccountRPCErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	path := writeCLIMcpFile(t, "set.json", cliMcpSetJSON)

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"mcp", "servers"}, "GetAvailableMcpServers"},
		{[]string{"mcp", "config", "get"}, "GetMcpConfig"},
		{[]string{"mcp", "config", "set", "--file", path, "--yes"}, "SetMcpConfig"},
		{[]string{"mcp", "plugin-config", "1"}, "GetPluginMcpConfig"},
		{[]string{"mcp", "check", "--server-id", "1"}, "CheckHttpMcpStatus"},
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
	}
}
