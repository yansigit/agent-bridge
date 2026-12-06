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

	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

const (
	onePasswordAccountURLSentinel   = "ACCOUNT_URL_SENTINEL"
	onePasswordMintTicketSentinel   = "MINT_TICKET_SENTINEL"
	onePasswordErrorCodeSentinel    = "SYNC_ERROR_CODE_SENTINEL"
	onePasswordServiceTokenSentinel = "SERVICE_ACCOUNT_TOKEN_SENTINEL"
)

func buildCLIOnePasswordTargetRule() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 2)
	b = wire.AppendStringField(b, 2, "https")
	b = wire.AppendStringField(b, 3, "example.com")
	b = wire.AppendInt64Field(b, 4, 443)
	b = wire.AppendStringField(b, 5, "example.com")
	return b
}

func buildCLIOnePasswordItem() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "cred-1")
	b = wire.AppendStringField(b, 2, "Example Login")
	b = wire.AppendStringField(b, 3, "login")
	b = wire.AppendStringField(b, 4, "https://example.com")
	b = wire.AppendStringField(b, 4, "https://login.example.com")
	b = wire.AppendBytesField(b, 5, buildCLIOnePasswordTargetRule())
	b = wire.AppendStringField(b, 6, "Personal")
	b = wire.AppendStringField(b, 7, "conn-1")
	b = wire.AppendStringField(b, 8, "rev-1")
	return b
}

func buildCLIOnePasswordConnection() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "conn-1")
	b = wire.AppendStringField(b, 2, "ACCT-UUID")
	b = wire.AppendStringField(b, 3, "user@example.com")
	b = wire.AppendStringField(b, 4, "https://one-password.example/"+onePasswordAccountURLSentinel)
	b = wire.AppendStringField(b, 5, "vault-1")
	b = wire.AppendStringField(b, 6, "Personal")
	b = wire.AppendInt64Field(b, 7, 7)
	b = wire.AppendStringField(b, 8, "rev-1")
	b = wire.AppendInt64Field(b, 9, 1700000000000)
	b = wire.AppendStringField(b, 10, onePasswordErrorCodeSentinel)
	b = wire.AppendInt64Field(b, 11, 3)
	b = wire.AppendInt64Field(b, 12, 1700000001000)
	b = wire.AppendInt64Field(b, 13, 1700000002000)
	b = wire.AppendInt64Field(b, 14, 1700000003000)
	b = wire.AppendInt64Field(b, 15, 1700000004000)
	b = wire.AppendInt64Field(b, 16, 1)
	b = wire.AppendInt64Field(b, 17, 2)
	b = wire.AppendBoolField(b, 18, true)
	b = wire.AppendBoolField(b, 19, true)
	return b
}

func buildCLIOnePasswordStateFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLIOnePasswordConnection())
	b = wire.AppendBytesField(b, 2, buildCLIOnePasswordItem())
	return b
}

func buildCLIOnePasswordBeginResponseFixture() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, onePasswordMintTicketSentinel)
	b = wire.AppendStringField(b, 2, "conn-1")
	b = wire.AppendInt64Field(b, 3, 4)
	b = wire.AppendInt64Field(b, 4, 3)
	b = wire.AppendInt64Field(b, 5, 3600)
	b = wire.AppendInt64Field(b, 6, 1700000005000)
	b = wire.AppendInt64Field(b, 7, 1700000006000)
	b = wire.AppendInt64Field(b, 8, 2)
	return b
}

func writeCLIOnePasswordRequestFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}
	return path
}

func TestCLIOnePasswordCommands(t *testing.T) {
	var stateBody, beginBody, completeBody, syncBody, deleteBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/GetOnePasswordState":
			stateBody = body
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/BeginOnePasswordConnection":
			beginBody = body
			_, _ = w.Write(buildCLIOnePasswordBeginResponseFixture())
		case "/" + grokbot.ServiceGrokBot + "/CompleteOnePasswordConnection":
			completeBody = body
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/SyncOnePasswordConnections":
			syncBody = body
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/DeleteOnePasswordConnection":
			deleteBody = body
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// state human redacts URLs and codes.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "state"}, opts); code != 0 {
		t.Fatalf("onepassword state exited %d: %s", code, errBuf.String())
	}
	if len(stateBody) != 0 {
		t.Fatalf("onepassword state request = %x, want empty", stateBody)
	}
	for _, want := range []string{"connections[0].connection_id: conn-1", "items[0].title: Example Login", "connections[0].lifecycle_state: 1"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("state output missing %q:\n%s", want, out.String())
		}
	}
	if !strings.Contains(out.String(), "<redacted>") {
		t.Fatalf("state output did not redact: %s", out.String())
	}
	for _, sentinel := range []string{onePasswordAccountURLSentinel, onePasswordErrorCodeSentinel} {
		if strings.Contains(out.String(), sentinel) {
			t.Fatalf("state leaked sentinel %q: %s", sentinel, out.String())
		}
	}

	// state --json redacts.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "state", "--json"}, opts); code != 0 {
		t.Fatalf("onepassword state --json exited %d: %s", code, errBuf.String())
	}
	var state map[string]any
	if err := json.Unmarshal(out.Bytes(), &state); err != nil {
		t.Fatalf("decode state json: %v\n%s", err, out.String())
	}
	conn := state["connections"].([]any)[0].(map[string]any)
	if conn["account_url"] != "<redacted>" || conn["last_sync_error_code"] != "<redacted>" {
		t.Fatalf("state json did not redact: %#v", conn)
	}

	// begin reads a JSON file, redacts by default.
	beginReqFile := writeCLIOnePasswordRequestFile(t, `{"connection_id":"conn-1","vault_id":"vault-1"}`)
	wantBeginReq := wire.AppendStringField(nil, 1, "conn-1")
	wantBeginReq = wire.AppendStringField(wantBeginReq, 2, "vault-1")
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "begin", "--file", beginReqFile}, opts); code != 0 {
		t.Fatalf("onepassword begin exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(beginBody, wantBeginReq) {
		t.Fatalf("begin request = %x, want %x", beginBody, wantBeginReq)
	}
	if !strings.Contains(out.String(), "began 1Password connection") || !strings.Contains(out.String(), "<redacted>") {
		t.Fatalf("unexpected begin output: %s", out.String())
	}
	if strings.Contains(out.String(), onePasswordMintTicketSentinel) {
		t.Fatalf("begin leaked mint ticket: %s", out.String())
	}

	// begin --json redacts; --show-secrets reveals.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "begin", "--file", beginReqFile, "--json"}, opts); code != 0 {
		t.Fatalf("onepassword begin --json exited %d: %s", code, errBuf.String())
	}
	var begin map[string]any
	if err := json.Unmarshal(out.Bytes(), &begin); err != nil {
		t.Fatalf("decode begin json: %v\n%s", err, out.String())
	}
	if begin["mint_ticket"] != "<redacted>" || strings.Contains(out.String(), onePasswordMintTicketSentinel) {
		t.Fatalf("begin json did not redact: %#v", begin)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "begin", "--file", beginReqFile, "--show-secrets"}, opts); code != 0 {
		t.Fatalf("onepassword begin --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), onePasswordMintTicketSentinel) {
		t.Fatalf("begin --show-secrets did not reveal ticket: %s", out.String())
	}

	// begin reads JSON from stdin.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(`{"connection_id":"conn-1","vault_id":"vault-1"}`)
	if code := Run(ctx, []string{"onepassword", "begin", "--stdin"}, opts); code != 0 {
		t.Fatalf("onepassword begin --stdin exited %d: %s", code, errBuf.String())
	}
	opts.Stdin = nil
	if !bytes.Equal(beginBody, wantBeginReq) {
		t.Fatalf("begin --stdin request = %x, want %x", beginBody, wantBeginReq)
	}

	// complete redacts secrets in the response, accepts secrets only via stdin.
	completeJSON := `{"mint_ticket":"` + onePasswordMintTicketSentinel + `","service_account_token":"` + onePasswordServiceTokenSentinel + `","account_uuid":"ACCT-UUID","account_email":"user@example.com","account_url":"https://one-password.example/` + onePasswordAccountURLSentinel + `"}`
	wantCompleteReq := wire.AppendStringField(nil, 1, onePasswordMintTicketSentinel)
	wantCompleteReq = wire.AppendStringField(wantCompleteReq, 2, onePasswordServiceTokenSentinel)
	wantCompleteReq = wire.AppendStringField(wantCompleteReq, 3, "ACCT-UUID")
	wantCompleteReq = wire.AppendStringField(wantCompleteReq, 4, "user@example.com")
	wantCompleteReq = wire.AppendStringField(wantCompleteReq, 5, "https://one-password.example/"+onePasswordAccountURLSentinel)
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(completeJSON)
	if code := Run(ctx, []string{"onepassword", "complete", "--stdin"}, opts); code != 0 {
		t.Fatalf("onepassword complete exited %d: %s", code, errBuf.String())
	}
	opts.Stdin = nil
	if !bytes.Equal(completeBody, wantCompleteReq) {
		t.Fatalf("complete request = %x, want %x", completeBody, wantCompleteReq)
	}
	if !strings.Contains(out.String(), "completed 1Password connection") || !strings.Contains(out.String(), "<redacted>") {
		t.Fatalf("unexpected complete output: %s", out.String())
	}
	for _, sentinel := range []string{onePasswordAccountURLSentinel, onePasswordErrorCodeSentinel} {
		if strings.Contains(out.String(), sentinel) {
			t.Fatalf("complete leaked sentinel %q: %s", sentinel, out.String())
		}
	}

	// complete --show-secrets reveals the response URL.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(completeJSON)
	if code := Run(ctx, []string{"onepassword", "complete", "--stdin", "--show-secrets"}, opts); code != 0 {
		t.Fatalf("onepassword complete --show-secrets exited %d: %s", code, errBuf.String())
	}
	opts.Stdin = nil
	if !strings.Contains(out.String(), onePasswordAccountURLSentinel) {
		t.Fatalf("complete --show-secrets did not reveal URL: %s", out.String())
	}

	// sync human and json.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "sync"}, opts); code != 0 {
		t.Fatalf("onepassword sync exited %d: %s", code, errBuf.String())
	}
	if len(syncBody) != 0 {
		t.Fatalf("sync request = %x, want empty", syncBody)
	}
	if !strings.Contains(out.String(), "synced 1Password connections") {
		t.Fatalf("sync output missing confirmation: %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "sync", "--json"}, opts); code != 0 {
		t.Fatalf("onepassword sync --json exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), onePasswordAccountURLSentinel) {
		t.Fatalf("sync json leaked sentinel: %s", out.String())
	}

	// delete requires --yes, then succeeds.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "delete", "conn-1"}, opts); code != 2 {
		t.Fatalf("onepassword delete without --yes exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("delete usage error should mention --yes: %s", errBuf.String())
	}
	wantDeleteReq := wire.AppendStringField(nil, 1, "conn-1")
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"onepassword", "delete", "conn-1", "--yes"}, opts); code != 0 {
		t.Fatalf("onepassword delete exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(deleteBody, wantDeleteReq) {
		t.Fatalf("delete request = %x, want %x", deleteBody, wantDeleteReq)
	}
	if !strings.Contains(out.String(), "deleted 1Password connection conn-1") {
		t.Fatalf("delete output missing confirmation: %s", out.String())
	}
}

func TestCLIOnePasswordUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := [][]string{
		{"onepassword"},
		{"onepassword", "bogus"},
		{"onepassword", "state", "extra"},
		{"onepassword", "begin"},
		{"onepassword", "begin", "--file", "a.json", "--stdin"},
		{"onepassword", "complete"},
		{"onepassword", "sync", "extra"},
		{"onepassword", "delete"},
		{"onepassword", "delete", "conn-1"},
		{"onepassword", "delete", "conn-1", "extra", "--yes"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		opts.Stdin = nil
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
		if errBuf.Len() == 0 {
			t.Fatalf("%v produced no stderr", args)
		}
	}
}

func TestCLIOnePasswordRPCError(t *testing.T) {
	failMethod := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
			return
		}
		t.Errorf("unexpected RPC path: %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	beginReqFile := writeCLIOnePasswordRequestFile(t, `{"connection_id":"conn-1","vault_id":"vault-1"}`)
	completeJSON := `{"mint_ticket":"` + onePasswordMintTicketSentinel + `","service_account_token":"` + onePasswordServiceTokenSentinel + `"}`

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := []struct {
		args   []string
		method string
		stdin  string
	}{
		{[]string{"onepassword", "state"}, "GetOnePasswordState", ""},
		{[]string{"onepassword", "begin", "--file", beginReqFile}, "BeginOnePasswordConnection", ""},
		{[]string{"onepassword", "complete", "--stdin"}, "CompleteOnePasswordConnection", completeJSON},
		{[]string{"onepassword", "sync"}, "SyncOnePasswordConnections", ""},
		{[]string{"onepassword", "delete", "conn-1", "--yes"}, "DeleteOnePasswordConnection", ""},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		failMethod = tc.method
		if tc.stdin != "" {
			opts.Stdin = strings.NewReader(tc.stdin)
		} else {
			opts.Stdin = nil
		}
		if code := Run(context.Background(), tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		opts.Stdin = nil
		if out.Len() != 0 {
			t.Fatalf("%v wrote stdout on RPC error: %q", tc.args, out.String())
		}
		errStr := errBuf.String()
		if !strings.HasPrefix(errStr, "error: ") {
			t.Fatalf("%v stderr should start with \"error: \": %q", tc.args, errStr)
		}
		if !strings.Contains(errStr, grokbot.ServiceGrokBot+"/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
		for _, sentinel := range []string{onePasswordMintTicketSentinel, onePasswordServiceTokenSentinel} {
			if strings.Contains(errStr, sentinel) {
				t.Fatalf("%v stderr leaked sentinel %q: %q", tc.args, sentinel, errStr)
			}
		}
	}
	failMethod = ""
}

func TestCLIOnePasswordNeverPrintsSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/GetOnePasswordState":
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/BeginOnePasswordConnection":
			_, _ = w.Write(buildCLIOnePasswordBeginResponseFixture())
		case "/" + grokbot.ServiceGrokBot + "/CompleteOnePasswordConnection":
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/SyncOnePasswordConnections":
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/DeleteOnePasswordConnection":
			_, _ = w.Write(buildCLIOnePasswordStateFixture())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	beginReqFile := writeCLIOnePasswordRequestFile(t, `{"connection_id":"conn-1","vault_id":"vault-1"}`)
	completeJSON := `{"mint_ticket":"` + onePasswordMintTicketSentinel + `","service_account_token":"` + onePasswordServiceTokenSentinel + `","account_url":"https://one-password.example/` + onePasswordAccountURLSentinel + `"}`

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	commands := []struct {
		args  []string
		stdin string
	}{
		{[]string{"onepassword", "state"}, ""},
		{[]string{"onepassword", "state", "--json"}, ""},
		{[]string{"onepassword", "begin", "--file", beginReqFile}, ""},
		{[]string{"onepassword", "begin", "--file", beginReqFile, "--json"}, ""},
		{[]string{"onepassword", "complete", "--stdin"}, completeJSON},
		{[]string{"onepassword", "complete", "--stdin", "--json"}, completeJSON},
		{[]string{"onepassword", "sync"}, ""},
		{[]string{"onepassword", "sync", "--json"}, ""},
		{[]string{"onepassword", "delete", "conn-1", "--yes"}, ""},
		{[]string{"onepassword", "delete", "conn-1", "--yes", "--json"}, ""},
	}
	sentinels := []string{onePasswordAccountURLSentinel, onePasswordMintTicketSentinel, onePasswordErrorCodeSentinel, onePasswordServiceTokenSentinel}
	for _, cmd := range commands {
		out.Reset()
		errBuf.Reset()
		if cmd.stdin != "" {
			opts.Stdin = strings.NewReader(cmd.stdin)
		} else {
			opts.Stdin = nil
		}
		if code := Run(context.Background(), cmd.args, opts); code != 0 {
			opts.Stdin = nil
			t.Fatalf("%v exited %d: %s", cmd.args, code, errBuf.String())
		}
		opts.Stdin = nil
		for _, sentinel := range sentinels {
			if strings.Contains(out.String(), sentinel) || strings.Contains(errBuf.String(), sentinel) {
				t.Fatalf("%v leaked sentinel %q:\nstdout: %s\nstderr: %s", cmd.args, sentinel, out.String(), errBuf.String())
			}
		}
	}
}
