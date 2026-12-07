package cli

import (
	"bytes"
	"context"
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
	cliMcpOAuthCode         = "MCP_OAUTH_CODE_SENTINEL"
	cliMcpOAuthReturnSecret = "MCP_OAUTH_RETURN_SENTINEL"
)

func cliMcpOAuthCompleteJSON() string {
	return `{"state_id":"st","authorization_code":"` + cliMcpOAuthCode + `"}`
}

func buildCLICompleteMcpOAuthResponse() []byte {
	returnURL := "https://return.example.test/?" + cliMcpOAuthReturnSecret
	var b []byte
	b = wire.AppendStringField(b, 1, returnURL)
	b = wire.AppendStringField(b, 2, "acct-1")
	return b
}

func buildCLIValidateMcpOAuthTokensResponse() []byte {
	var first []byte
	first = wire.AppendStringField(first, 1, "https://a.example.test")
	first = wire.AppendBoolField(first, 2, true)
	first = wire.AppendStringField(first, 3, "k1")
	first = wire.AppendOptionalStringField(first, 4, "sid1")
	first = wire.AppendInt64Field(first, 5, 2)

	var second []byte
	second = wire.AppendStringField(second, 1, "https://b.example.test")
	second = wire.AppendOptionalBoolField(second, 2, false)
	second = wire.AppendStringField(second, 3, "k2")

	var b []byte
	b = wire.AppendBytesField(b, 1, first)
	b = wire.AppendBytesField(b, 1, second)
	return b
}

func TestCLIMcpOAuthComplete(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLICompleteMcpOAuthResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	path := writeCLIMcpFile(t, "oauth-complete.json", cliMcpOAuthCompleteJSON())

	var want []byte
	want = wire.AppendStringField(want, 1, "st")
	want = wire.AppendStringField(want, 2, cliMcpOAuthCode)
	wantHex := hexBytes(want)

	if code := Run(ctx, []string{"mcp", "oauth", "complete", "--file", path}, opts); code != 0 {
		t.Fatalf("mcp oauth complete exited %d: %s", code, errBuf.String())
	}
	if calls != 1 {
		t.Fatalf("mcp oauth complete calls = %d, want 1", calls)
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/CompleteMcpOAuth"; gotPath != wantPath {
		t.Fatalf("mcp oauth complete path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != wantHex {
		t.Fatalf("mcp oauth complete body = %s, want %s", got, wantHex)
	}
	if !strings.Contains(out.String(), "completed MCP OAuth for account acct-1") {
		t.Fatalf("mcp oauth complete output = %q", out.String())
	}
	if !strings.Contains(out.String(), "post_auth_return_url: [redacted]") {
		t.Fatalf("mcp oauth complete did not redact url:\n%s", out.String())
	}
	if strings.Contains(out.String(), cliMcpOAuthCode) || strings.Contains(errBuf.String(), cliMcpOAuthCode) {
		t.Fatalf("mcp oauth complete leaked authorization code: out=%q err=%q", out.String(), errBuf.String())
	}
	if strings.Contains(out.String(), cliMcpOAuthReturnSecret) {
		t.Fatalf("mcp oauth complete leaked return url: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "complete", "--file", path, "--json"}, opts); code != 0 {
		t.Fatalf("mcp oauth complete --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp oauth complete json: %v\n%s", err, out.String())
	}
	if res["post_auth_return_url"] != "[redacted]" || res["account_key"] != "acct-1" {
		t.Fatalf("unexpected mcp oauth complete json: %#v", res)
	}
	if strings.Contains(out.String(), cliMcpOAuthCode) || strings.Contains(errBuf.String(), cliMcpOAuthCode) {
		t.Fatalf("mcp oauth complete --json leaked authorization code: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "complete", "--file", path, "--show-url"}, opts); code != 0 {
		t.Fatalf("mcp oauth complete --show-url exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliMcpOAuthReturnSecret) {
		t.Fatalf("mcp oauth complete --show-url did not reveal url: %q", out.String())
	}
	if strings.Contains(out.String(), cliMcpOAuthCode) || strings.Contains(errBuf.String(), cliMcpOAuthCode) {
		t.Fatalf("mcp oauth complete --show-url leaked authorization code: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(cliMcpOAuthCompleteJSON())
	if code := Run(ctx, []string{"mcp", "oauth", "complete", "--stdin", "--show-url", "--json"}, opts); code != 0 {
		t.Fatalf("mcp oauth complete --stdin exited %d: %s", code, errBuf.String())
	}
	if got := hexBytes(gotBody); got != wantHex {
		t.Fatalf("mcp oauth complete --stdin body = %s, want %s", got, wantHex)
	}
	if strings.Contains(out.String(), cliMcpOAuthCode) || strings.Contains(errBuf.String(), cliMcpOAuthCode) {
		t.Fatalf("mcp oauth complete --stdin leaked authorization code: out=%q err=%q", out.String(), errBuf.String())
	}

	before := calls
	for _, args := range [][]string{
		{"mcp", "oauth", "complete"},
		{"mcp", "oauth", "complete", "--file", path, "--stdin"},
		{"mcp", "oauth", "complete", "--file", path, "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
	missing := writeCLIMcpFile(t, "oauth-missing.json", `{"state_id":"st"}`)
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "complete", "--file", missing}, opts); code != 2 {
		t.Fatalf("mcp oauth complete missing authorization_code exited %d, want 2", code)
	}
	if calls != before {
		t.Fatalf("usage errors made %d extra RPC calls", calls-before)
	}
}

func TestCLIMcpOAuthDeleteAccount(t *testing.T) {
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

	if code := Run(ctx, []string{"mcp", "oauth", "delete-account", "--server-id", "3", "--account-key", "ak"}, opts); code != 2 {
		t.Fatalf("mcp oauth delete-account without --yes exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
	if calls != 0 {
		t.Fatalf("mcp oauth delete-account without --yes made %d RPC calls, want 0", calls)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("mcp oauth delete-account without --yes stderr missing --yes: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "delete-account", "--server-id", "3", "--account-key", "ak", "--yes"}, opts); code != 0 {
		t.Fatalf("mcp oauth delete-account exited %d: %s", code, errBuf.String())
	}
	if calls != 1 {
		t.Fatalf("mcp oauth delete-account calls = %d, want 1", calls)
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/DeleteMcpOAuthAccount"; gotPath != wantPath {
		t.Fatalf("mcp oauth delete-account path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "08031202616b" {
		t.Fatalf("mcp oauth delete-account body = %s, want 08031202616b", got)
	}
	if !strings.Contains(out.String(), "deleted MCP OAuth account") {
		t.Fatalf("mcp oauth delete-account output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "delete-account", "--server-id", "3", "--account-key", "ak", "--yes", "--json"}, opts); code != 0 {
		t.Fatalf("mcp oauth delete-account --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp oauth delete-account json: %v\n%s", err, out.String())
	}
	if len(res) != 0 {
		t.Fatalf("mcp oauth delete-account json = %#v, want empty object", res)
	}

	before := calls
	for _, args := range [][]string{
		{"mcp", "oauth", "delete-account", "--yes"},
		{"mcp", "oauth", "delete-account", "--server-id", "3", "--yes"},
		{"mcp", "oauth", "delete-account", "--server-id", "0", "--account-key", "ak", "--yes"},
		{"mcp", "oauth", "delete-account", "--server-id", "3", "--account-key", "ak", "--yes", "extra"},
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

func TestCLIMcpOAuthDeleteToken(t *testing.T) {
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
	path := writeCLIMcpFile(t, "oauth-delete-token.json", `{"server_url":"su","service_account_id":"sa","source":"src","account_key":"ak"}`)

	if code := Run(ctx, []string{"mcp", "oauth", "delete-token", "--file", path}, opts); code != 2 {
		t.Fatalf("mcp oauth delete-token without --yes exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
	if calls != 0 {
		t.Fatalf("mcp oauth delete-token without --yes made %d RPC calls, want 0", calls)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("mcp oauth delete-token without --yes stderr missing --yes: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "delete-token", "--file", path, "--yes"}, opts); code != 0 {
		t.Fatalf("mcp oauth delete-token exited %d: %s", code, errBuf.String())
	}
	if calls != 1 {
		t.Fatalf("mcp oauth delete-token calls = %d, want 1", calls)
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/DeleteMcpOAuthToken"; gotPath != wantPath {
		t.Fatalf("mcp oauth delete-token path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "0a027375120273611a037372632202616b" {
		t.Fatalf("mcp oauth delete-token body = %s, want 0a027375120273611a037372632202616b", got)
	}
	if !strings.Contains(out.String(), "deleted MCP OAuth token") {
		t.Fatalf("mcp oauth delete-token output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "delete-token", "--server-url", "su", "--account-key", "ak", "--yes", "--json"}, opts); code != 0 {
		t.Fatalf("mcp oauth delete-token --server-url exited %d: %s", code, errBuf.String())
	}
	if got := hexBytes(gotBody); got != "0a0273752202616b" {
		t.Fatalf("mcp oauth delete-token --server-url body = %s, want 0a0273752202616b", got)
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp oauth delete-token json: %v\n%s", err, out.String())
	}
	if len(res) != 0 {
		t.Fatalf("mcp oauth delete-token json = %#v, want empty object", res)
	}

	before := calls
	for _, args := range [][]string{
		{"mcp", "oauth", "delete-token", "--yes"},
		{"mcp", "oauth", "delete-token", "--file", path, "--server-url", "su", "--yes"},
		{"mcp", "oauth", "delete-token", "--server-url", "", "--yes"},
		{"mcp", "oauth", "delete-token", "--server-url", "su", "--yes", "extra"},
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

func TestCLIMcpOAuthRename(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"mcp", "oauth", "rename", "--server-id", "3", "--account-key", "ak", "--new-account-key", "nk"}, opts); code != 0 {
		t.Fatalf("mcp oauth rename exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/RenameMcpOAuthAccount"; gotPath != wantPath {
		t.Fatalf("mcp oauth rename path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "08031202616b1a026e6b" {
		t.Fatalf("mcp oauth rename body = %s, want 08031202616b1a026e6b", got)
	}
	if !strings.Contains(out.String(), "renamed MCP OAuth account") {
		t.Fatalf("mcp oauth rename output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "rename", "--server-id", "3", "--account-key", "ak", "--new-account-key", "nk", "--json"}, opts); code != 0 {
		t.Fatalf("mcp oauth rename --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp oauth rename json: %v\n%s", err, out.String())
	}
	if len(res) != 0 {
		t.Fatalf("mcp oauth rename json = %#v, want empty object", res)
	}

	for _, args := range [][]string{
		{"mcp", "oauth", "rename"},
		{"mcp", "oauth", "rename", "--server-id", "3"},
		{"mcp", "oauth", "rename", "--server-id", "3", "--account-key", "ak"},
		{"mcp", "oauth", "rename", "--server-id", "0", "--account-key", "ak", "--new-account-key", "nk"},
		{"mcp", "oauth", "rename", "--server-id", "3", "--account-key", "ak", "--new-account-key", "nk", "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
}

func TestCLIMcpOAuthValidate(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIValidateMcpOAuthTokensResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"mcp", "oauth", "validate", "--server-url", "u1", "--server-url", "u2"}, opts); code != 0 {
		t.Fatalf("mcp oauth validate exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/ValidateMcpOAuthTokens"; gotPath != wantPath {
		t.Fatalf("mcp oauth validate path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "0a0275310a027532" {
		t.Fatalf("mcp oauth validate body = %s, want 0a0275310a027532", got)
	}
	for _, want := range []string{
		"server_url: https://a.example.test has_valid_token: true",
		"server_url: https://b.example.test has_valid_token: false",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("mcp oauth validate output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"mcp", "oauth", "validate", "--server-url", "u1", "--json"}, opts); code != 0 {
		t.Fatalf("mcp oauth validate --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode mcp oauth validate json: %v\n%s", err, out.String())
	}
	results, _ := res["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("mcp oauth validate results length = %d, want 2: %s", len(results), out.String())
	}
	if first, _ := results[0].(map[string]any); first["server_url"] != "https://a.example.test" || first["has_valid_token"] != true {
		t.Fatalf("unexpected mcp oauth validate first result: %#v", results[0])
	}
	if second, _ := results[1].(map[string]any); second["has_valid_token"] != false {
		t.Fatalf("unexpected mcp oauth validate second result: %#v", results[1])
	}

	out.Reset()
	errBuf.Reset()
	path := writeCLIMcpFile(t, "oauth-validate.json", `{"server_urls":["u1","u2"],"service_account_id":"sa","targets":[{"server_url":"tu","account_key":"ta"}],"server_identifiers":["si"]}`)
	if code := Run(ctx, []string{"mcp", "oauth", "validate", "--file", path}, opts); code != 0 {
		t.Fatalf("mcp oauth validate --file exited %d: %s", code, errBuf.String())
	}
	if got := hexBytes(gotBody); got != "0a0275310a027532120273611a080a0274751202746122027369" {
		t.Fatalf("mcp oauth validate --file body = %s, want 0a0275310a027532120273611a080a0274751202746122027369", got)
	}

	for _, args := range [][]string{
		{"mcp", "oauth", "validate"},
		{"mcp", "oauth", "validate", "--file", path, "--server-url", "u1"},
		{"mcp", "oauth", "validate", "--server-url", ""},
		{"mcp", "oauth", "validate", "--server-url", "u1", "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
}

func TestCLIMcpOAuthGroupUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	for _, args := range [][]string{
		{"mcp", "oauth"},
		{"mcp", "oauth", "bogus"},
	} {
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

func TestCLIMcpOAuthRPCErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	completePath := writeCLIMcpFile(t, "oauth-complete.json", cliMcpOAuthCompleteJSON())
	tokenPath := writeCLIMcpFile(t, "oauth-delete-token.json", `{"server_url":"su","account_key":"ak"}`)

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"mcp", "oauth", "complete", "--file", completePath}, "CompleteMcpOAuth"},
		{[]string{"mcp", "oauth", "delete-account", "--server-id", "1", "--account-key", "ak", "--yes"}, "DeleteMcpOAuthAccount"},
		{[]string{"mcp", "oauth", "delete-token", "--file", tokenPath, "--yes"}, "DeleteMcpOAuthToken"},
		{[]string{"mcp", "oauth", "rename", "--server-id", "1", "--account-key", "ak", "--new-account-key", "nk"}, "RenameMcpOAuthAccount"},
		{[]string{"mcp", "oauth", "validate", "--server-url", "u1"}, "ValidateMcpOAuthTokens"},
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
		if strings.Contains(out.String(), cliMcpOAuthCode) || strings.Contains(errStr, cliMcpOAuthCode) {
			t.Fatalf("%v leaked authorization code: out=%q err=%q", tc.args, out.String(), errStr)
		}
	}
}
