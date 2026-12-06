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

func buildCLITeamAdminSettingsFixture() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "claude-sonnet")
	b = wire.AppendStringField(b, 1, "gpt-x")
	b = wire.AppendStringField(b, 2, "o1-preview")
	var controls []byte
	controls = wire.AppendBoolField(controls, 1, true)
	controls = wire.AppendStringField(controls, 2, "npm test")
	controls = wire.AppendStringField(controls, 2, "go test")
	controls = wire.AppendBoolField(controls, 9, true)
	b = wire.AppendBytesField(b, 3, controls)
	b = wire.AppendBoolField(b, 5, true)
	return b
}

func TestCLITeamAdminSettings(t *testing.T) {
	var lastPath string
	var lastBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		lastBody = body
		_, _ = w.Write(buildCLITeamAdminSettingsFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	ctx := context.Background()

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "admin-settings"}, opts); code != 0 {
		t.Fatalf("team admin-settings exited %d: %s", code, errBuf.String())
	}
	if lastPath != "/"+dashboard.ServiceDashboard+"/GetTeamAdminSettingsOrEmptyIfNotInTeam" {
		t.Fatalf("request path = %q", lastPath)
	}
	if len(lastBody) != 0 {
		t.Fatalf("team admin-settings without --team-id sent body %x, want empty", lastBody)
	}
	for _, want := range []string{
		"allowed_models[0]: claude-sonnet",
		"blocked_models[0]: o1-preview",
		"auto_run_controls.",
		"auto_run_controls.enabled: true",
		"auto_run_controls.allowed[0]: npm test",
		"dot_cursor_protection: true",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("human output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "admin-settings", "--team-id", "12"}, opts); code != 0 {
		t.Fatalf("team admin-settings --team-id 12 exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x0c}; string(lastBody) != string(want) {
		t.Fatalf("team admin-settings --team-id 12 body = %x, want %x", lastBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "admin-settings", "--json"}, opts); code != 0 {
		t.Fatalf("team admin-settings --json exited %d: %s", code, errBuf.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	models, _ := decoded["allowed_models"].([]any)
	if len(models) != 2 || models[0] != "claude-sonnet" || models[1] != "gpt-x" {
		t.Fatalf("allowed_models = %#v", decoded["allowed_models"])
	}
	controls, _ := decoded["auto_run_controls"].(map[string]any)
	if controls["enabled"] != true || decoded["dot_cursor_protection"] != true {
		t.Fatalf("unexpected decoded response: %#v", decoded)
	}
}

func TestCLITeamAdminSettingsUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"team", "admin-settings", "extra"},
		{"team", "admin-settings", "--team-id", "not-a-number"},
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

func TestCLITeamAdminSettingsRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	code := Run(context.Background(), []string{"team", "admin-settings"}, opts)
	if code != 1 {
		t.Fatalf("team admin-settings on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetTeamAdminSettingsOrEmptyIfNotInTeam") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

func TestCLITeamAdminSettingsNeverPrintsToken(t *testing.T) {
	const token = "SECRET_TOKEN_SENTINEL_ADMIN_SETTINGS"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildCLITeamAdminSettingsFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, token, &out, &errBuf)
	if code := Run(context.Background(), []string{"team", "admin-settings", "--json"}, opts); code != 0 {
		t.Fatalf("team admin-settings --json exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), token) || strings.Contains(errBuf.String(), token) {
		t.Fatalf("output leaked auth token:\nstdout: %s\nstderr: %s", out.String(), errBuf.String())
	}
}
