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
	slackStateToken    = "STATE_TOKEN_SENTINEL"
	slackConnectToken  = "CONNECT_TOKEN_SENTINEL"
	slackInstallCode   = "INSTALL_CODE_SENTINEL"
	slackReinstallCode = "REINSTALL_CODE_SENTINEL"
)

func buildCLISlackWorkspace(teamID, name string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, teamID)
	b = wire.AppendOptionalStringField(b, 2, name)
	b = wire.AppendInt64Field(b, 3, int64(1700000000000))
	return b
}

func buildCLISlackStateFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 3)
	b = wire.AppendOptionalStringField(b, 2, "T123")
	b = wire.AppendOptionalStringField(b, 3, "Acme Workspace")
	b = wire.AppendBytesField(b, 4, buildCLISlackWorkspace("T123", "Acme Workspace"))
	b = wire.AppendBoolField(b, 5, true)
	b = wire.AppendBoolField(b, 6, true)
	b = wire.AppendOptionalStringField(b, 7, "https://slack.com/oauth/authorize?code="+slackStateToken)
	b = wire.AppendOptionalBoolField(b, 8, true)
	return b
}

func buildCLISlackConnectFixture() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "https://slack.com/connect?token="+slackConnectToken)
	b = wire.AppendInt64Field(b, 2, 1)
	return b
}

func buildCLISlackInstallFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 4)
	b = wire.AppendOptionalStringField(b, 2, "T123")
	b = wire.AppendOptionalStringField(b, 3, "Acme Workspace")
	b = wire.AppendOptionalStringField(b, 4, "https://slack.com/oauth/authorize?code="+slackInstallCode)
	b = wire.AppendBytesField(b, 5, buildCLISlackWorkspace("T123", "Acme Workspace"))
	b = wire.AppendOptionalStringField(b, 6, "workspace is required")
	b = wire.AppendOptionalUint32Field(b, 7, 30)
	b = wire.AppendOptionalBoolField(b, 8, true)
	b = wire.AppendOptionalBoolField(b, 9, true)
	return b
}

func buildCLISlackReinstallFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 3)
	b = wire.AppendOptionalStringField(b, 2, "T123")
	b = wire.AppendOptionalStringField(b, 3, "Acme Workspace")
	b = wire.AppendOptionalStringField(b, 4, "recreate required")
	b = wire.AppendOptionalUint32Field(b, 5, 45)
	b = wire.AppendOptionalStringField(b, 6, "https://slack.com/oauth/authorize?code="+slackReinstallCode)
	b = wire.AppendOptionalBoolField(b, 7, true)
	return b
}

func buildCLISlackUninstallFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 1)
	b = wire.AppendOptionalStringField(b, 2, "T123")
	b = wire.AppendOptionalStringField(b, 3, "none")
	b = wire.AppendOptionalUint32Field(b, 4, 10)
	return b
}

func TestCLISlackCommands(t *testing.T) {
	var stateBody, connectBody, installBody, reinstallBody, uninstallBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotSlackInstallState":
			stateBody = body
			_, _ = w.Write(buildCLISlackStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/StartGrokBotSlackConnect":
			connectBody = body
			_, _ = w.Write(buildCLISlackConnectFixture())
		case "/" + grokbot.ServiceGrokBot + "/InstallGrokBotSlackApp":
			installBody = body
			_, _ = w.Write(buildCLISlackInstallFixture())
		case "/" + grokbot.ServiceGrokBot + "/ReinstallGrokBotSlackApp":
			reinstallBody = body
			_, _ = w.Write(buildCLISlackReinstallFixture())
		case "/" + grokbot.ServiceGrokBot + "/UninstallGrokBotSlackApp":
			uninstallBody = body
			_, _ = w.Write(buildCLISlackUninstallFixture())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()
	agentReq := wire.AppendStringField(nil, 1, "agent-1")

	// state human
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "state", "alpha"}, opts); code != 0 {
		t.Fatalf("slack state exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(stateBody, agentReq) {
		t.Fatalf("slack state request = %x, want %x", stateBody, agentReq)
	}
	for _, want := range []string{"status: 3", "slack_team_id: T123", "workspaces[0].slack_team_id: T123", "needs_manifest_update: true"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("slack state output missing %q:\n%s", want, out.String())
		}
	}
	if !strings.Contains(out.String(), "<redacted; pass --show-secrets>") || strings.Contains(out.String(), slackStateToken) {
		t.Fatalf("slack state did not redact OAuth URL: %q", out.String())
	}

	// state --json redacts by default
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "state", "alpha", "--json"}, opts); code != 0 {
		t.Fatalf("slack state --json exited %d: %s", code, errBuf.String())
	}
	var state map[string]any
	if err := json.Unmarshal(out.Bytes(), &state); err != nil {
		t.Fatalf("decode state json: %v\n%s", err, out.String())
	}
	if state["oauth_authorize_url"] != "<redacted; pass --show-secrets>" {
		t.Fatalf("oauth url not redacted: %#v", state["oauth_authorize_url"])
	}
	if strings.Contains(out.String(), slackStateToken) {
		t.Fatalf("state json leaked token: %s", out.String())
	}

	// state --show-secrets reveals it
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "state", "alpha", "--show-secrets"}, opts); code != 0 {
		t.Fatalf("slack state --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), slackStateToken) {
		t.Fatalf("--show-secrets did not reveal oauth url: %s", out.String())
	}

	// connect human hides URL by default
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "connect", "alpha"}, opts); code != 0 {
		t.Fatalf("slack connect exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(connectBody, agentReq) {
		t.Fatalf("slack connect request = %x, want %x", connectBody, agentReq)
	}
	if !strings.Contains(out.String(), "started Slack connect for agent-1") {
		t.Fatalf("slack connect output missing confirmation: %s", out.String())
	}
	if !strings.Contains(out.String(), "<redacted; pass --show-url>") || strings.Contains(out.String(), slackConnectToken) {
		t.Fatalf("slack connect did not redact URL: %q", out.String())
	}

	// connect --show-url reveals it, --json honors redaction
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "connect", "alpha", "--show-url"}, opts); code != 0 {
		t.Fatalf("slack connect --show-url exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), slackConnectToken) {
		t.Fatalf("--show-url did not reveal URL: %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "connect", "alpha", "--json"}, opts); code != 0 {
		t.Fatalf("slack connect --json exited %d: %s", code, errBuf.String())
	}
	var connect map[string]any
	if err := json.Unmarshal(out.Bytes(), &connect); err != nil {
		t.Fatalf("decode connect json: %v\n%s", err, out.String())
	}
	if connect["url"] != "<redacted; pass --show-url>" || strings.Contains(out.String(), slackConnectToken) {
		t.Fatalf("connect json did not redact URL: %#v", connect)
	}

	// install with --file, human redaction
	requestFile := filepath.Join(t.TempDir(), "install.json")
	if err := os.WriteFile(requestFile, []byte(`{"slack_team_id":"T123"}`), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}
	wantInstallReq := wire.AppendStringField(nil, 1, "agent-1")
	wantInstallReq = wire.AppendOptionalStringField(wantInstallReq, 2, "T123")
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "install", "alpha", "--file", requestFile}, opts); code != 0 {
		t.Fatalf("slack install exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(installBody, wantInstallReq) {
		t.Fatalf("slack install request = %x, want %x", installBody, wantInstallReq)
	}
	if !strings.Contains(out.String(), "install requested for agent-1") || !strings.Contains(out.String(), "<redacted; pass --show-secrets>") {
		t.Fatalf("unexpected install output: %s", out.String())
	}
	if strings.Contains(out.String(), slackInstallCode) {
		t.Fatalf("install leaked OAuth code: %s", out.String())
	}

	// install --json hides secret by default, --show-secrets reveals it
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "install", "alpha", "--file", requestFile, "--json"}, opts); code != 0 {
		t.Fatalf("slack install --json exited %d: %s", code, errBuf.String())
	}
	var install map[string]any
	if err := json.Unmarshal(out.Bytes(), &install); err != nil {
		t.Fatalf("decode install json: %v\n%s", err, out.String())
	}
	if install["oauth_authorize_url"] != "<redacted; pass --show-secrets>" || strings.Contains(out.String(), slackInstallCode) {
		t.Fatalf("install json did not redact: %#v", install)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "install", "alpha", "--file", requestFile, "--show-secrets"}, opts); code != 0 {
		t.Fatalf("slack install --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), slackInstallCode) {
		t.Fatalf("install --show-secrets did not reveal code: %s", out.String())
	}

	// reinstall human and --json redact
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "reinstall", "alpha"}, opts); code != 0 {
		t.Fatalf("slack reinstall exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(reinstallBody, agentReq) {
		t.Fatalf("slack reinstall request = %x, want %x", reinstallBody, agentReq)
	}
	if !strings.Contains(out.String(), "reinstall requested for agent-1") || strings.Contains(out.String(), slackReinstallCode) {
		t.Fatalf("reinstall output not redacted: %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "reinstall", "alpha", "--json"}, opts); code != 0 {
		t.Fatalf("slack reinstall --json exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), slackReinstallCode) {
		t.Fatalf("reinstall json leaked code: %s", out.String())
	}

	// uninstall requires --yes, then succeeds
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "uninstall", "alpha"}, opts); code != 2 {
		t.Fatalf("slack uninstall without --yes exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("uninstall usage error should mention --yes: %s", errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"slack", "uninstall", "alpha", "--yes"}, opts); code != 0 {
		t.Fatalf("slack uninstall exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(uninstallBody, agentReq) {
		t.Fatalf("slack uninstall request = %x, want %x", uninstallBody, agentReq)
	}
	if !strings.Contains(out.String(), "uninstalled Slack app for agent-1") {
		t.Fatalf("uninstall output missing confirmation: %s", out.String())
	}
}

func TestCLISlackUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := [][]string{
		{"slack"},
		{"slack", "bogus"},
		{"slack", "state"},
		{"slack", "state", "alpha", "extra"},
		{"slack", "connect"},
		{"slack", "install"},
		{"slack", "reinstall"},
		{"slack", "uninstall"},
		{"slack", "uninstall", "alpha"},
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

func TestCLISlackRPCError(t *testing.T) {
	failMethod := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+grokbot.ServiceGrokBot+"/ListGrokBotAgents" {
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
			return
		}
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
			return
		}
		t.Errorf("unexpected RPC path: %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"slack", "state", "alpha"}, "GetGrokBotSlackInstallState"},
		{[]string{"slack", "connect", "alpha"}, "StartGrokBotSlackConnect"},
		{[]string{"slack", "install", "alpha"}, "InstallGrokBotSlackApp"},
		{[]string{"slack", "reinstall", "alpha"}, "ReinstallGrokBotSlackApp"},
		{[]string{"slack", "uninstall", "alpha", "--yes"}, "UninstallGrokBotSlackApp"},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		failMethod = tc.method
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
		if !strings.Contains(errStr, grokbot.ServiceGrokBot+"/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
	}
	failMethod = ""
}

func TestCLISlackNeverPrintsSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotSlackInstallState":
			_, _ = w.Write(buildCLISlackStateFixture())
		case "/" + grokbot.ServiceGrokBot + "/StartGrokBotSlackConnect":
			_, _ = w.Write(buildCLISlackConnectFixture())
		case "/" + grokbot.ServiceGrokBot + "/InstallGrokBotSlackApp":
			_, _ = w.Write(buildCLISlackInstallFixture())
		case "/" + grokbot.ServiceGrokBot + "/ReinstallGrokBotSlackApp":
			_, _ = w.Write(buildCLISlackReinstallFixture())
		case "/" + grokbot.ServiceGrokBot + "/UninstallGrokBotSlackApp":
			_, _ = w.Write(buildCLISlackUninstallFixture())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	commands := [][]string{
		{"slack", "state", "alpha", "--json"},
		{"slack", "connect", "alpha", "--json"},
		{"slack", "install", "alpha", "--json"},
		{"slack", "reinstall", "alpha", "--json"},
		{"slack", "uninstall", "alpha", "--yes", "--json"},
	}
	sentinels := []string{slackStateToken, slackConnectToken, slackInstallCode, slackReinstallCode}
	for _, args := range commands {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, errBuf.String())
		}
		for _, sentinel := range sentinels {
			if strings.Contains(out.String(), sentinel) || strings.Contains(errBuf.String(), sentinel) {
				t.Fatalf("%v leaked sentinel %q:\nstdout: %s\nstderr: %s", args, sentinel, out.String(), errBuf.String())
			}
		}
	}
}
