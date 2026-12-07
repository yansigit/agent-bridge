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
	cliPluginInstallSecret   = "PLUGIN_INSTALL_SECRET_SENTINEL"
	cliPluginUpdateSecret    = "PLUGIN_UPDATE_SECRET_SENTINEL"
	cliPluginResponseSecret  = "PLUGIN_RESPONSE_SECRET_SENTINEL"
	cliPluginEffectiveSecret = "PLUGIN_EFFECTIVE_SECRET_SENTINEL"
	cliPluginTeamSecret      = "PLUGIN_TEAM_SECRET_SENTINEL"
)

const cliPluginInstallJSON = `{"plugin_id":42,"pinned_git_ref":"refs/heads/x","variables":{"TOKEN":"` + cliPluginInstallSecret + `"}}`
const cliPluginUpdateJSON = `{"plugin_id":42,"is_enabled":true,"variables":{"TOKEN":"` + cliPluginUpdateSecret + `"}}`
const cliPluginEffectiveJSON = `{"use_replica":true,"team_id":7}`

func buildCLIStructValue(key, value string) []byte {
	var val []byte
	val = wire.AppendStringField(val, 3, value)
	var entry []byte
	entry = wire.AppendStringField(entry, 1, key)
	entry = wire.AppendBytesField(entry, 2, val)
	var out []byte
	out = wire.AppendBytesField(out, 1, entry)
	return out
}

func buildCLIPluginMessage(secret, teamSecret string) []byte {
	var plugin []byte
	plugin = wire.AppendInt64Field(plugin, 1, 11)
	plugin = wire.AppendStringField(plugin, 2, "plugin-one")
	plugin = wire.AppendStringField(plugin, 3, "Plugin One")
	plugin = wire.AppendStringField(plugin, 4, "plugin description")
	plugin = wire.AppendInt64Field(plugin, 6, 3)
	plugin = wire.AppendStringField(plugin, 9, "tag-a")
	plugin = wire.AppendStringField(plugin, 9, "tag-b")
	plugin = wire.AppendBoolField(plugin, 12, true)
	plugin = wire.AppendStringField(plugin, 24, "https://git.example.test/plugin")
	plugin = wire.AppendStringField(plugin, 27, "refs/heads/main")
	plugin = wire.AppendBytesField(plugin, 38, buildCLIStructValue("TOKEN", secret))
	plugin = wire.AppendBytesField(plugin, 40, buildCLIStructValue("TEAM_TOKEN", teamSecret))
	return plugin
}

func buildCLIPluginInstallResponse(secret, teamSecret string) []byte {
	var install []byte
	install = wire.AppendInt64Field(install, 1, 9)
	install = wire.AppendInt64Field(install, 2, 11)
	install = wire.AppendBoolField(install, 4, true)
	install = wire.AppendInt64Field(install, 6, 100)
	install = wire.AppendInt64Field(install, 7, 200)
	install = wire.AppendBytesField(install, 8, buildCLIPluginMessage(secret, teamSecret))
	install = wire.AppendOptionalStringField(install, 10, "refs/heads/x")
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, install)
	return resp
}

func buildCLIPluginUninstallResponse() []byte {
	return wire.AppendBoolField(nil, 1, true)
}

func buildCLIPluginEffectiveResponse(secret, teamSecret string) []byte {
	var effective []byte
	effective = wire.AppendBytesField(effective, 1, buildCLIPluginMessage(secret, teamSecret))
	effective = wire.AppendBoolField(effective, 3, true)
	effective = wire.AppendBoolField(effective, 4, true)
	effective = wire.AppendOptionalStringField(effective, 6, "main")
	effective = wire.AppendBytesField(effective, 7, buildCLIStructValue("TOKEN", secret))
	effective = wire.AppendBoolField(effective, 8, true)
	effective = wire.AppendOptionalStringField(effective, 9, `{"a":1}`)
	effective = wire.AppendInt64Field(effective, 10, 1)
	effective = wire.AppendStringField(effective, 11, "TOKEN")

	var marketplace []byte
	marketplace = wire.AppendInt64Field(marketplace, 1, 14)
	marketplace = wire.AppendStringField(marketplace, 2, "marketplace")
	marketplace = wire.AppendStringField(marketplace, 5, "https://git.example.test/marketplace")

	var resp []byte
	resp = wire.AppendBytesField(resp, 1, effective)
	resp = wire.AppendBytesField(resp, 2, marketplace)
	return resp
}

func writeCLIPluginFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}
	return path
}

func TestCLIPluginInstall(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIPluginInstallResponse(cliPluginResponseSecret, cliPluginTeamSecret))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	path := writeCLIPluginFile(t, "install.json", cliPluginInstallJSON)

	if code := Run(ctx, []string{"plugin", "install", "--file", path}, opts); code != 0 {
		t.Fatalf("plugin install exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/InstallUserPlugin"; gotPath != wantPath {
		t.Fatalf("plugin install path = %q, want %q", gotPath, wantPath)
	}
	if !strings.Contains(string(gotBody), cliPluginInstallSecret) {
		t.Fatalf("plugin install request did not carry file variables: %x", gotBody)
	}
	for _, want := range []string{"installed plugin", "plugin-one", "plugin_id: 11", "is_enabled: true", "pinned_git_ref: refs/heads/x"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin install output missing %q:\n%s", want, out.String())
		}
	}
	for _, secret := range []string{cliPluginInstallSecret, cliPluginResponseSecret, cliPluginTeamSecret} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("plugin install leaked secret %q: %q", secret, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "install", "--file", path, "--json"}, opts); code != 0 {
		t.Fatalf("plugin install --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode plugin install json: %v\n%s", err, out.String())
	}
	install, _ := res["install"].(map[string]any)
	plugin, _ := install["plugin"].(map[string]any)
	if plugin["name"] != "plugin-one" {
		t.Fatalf("unexpected plugin install json: %#v", res)
	}
	if plugin["variables"] != "[redacted]" || plugin["team_marketplace_configured_variables"] != "[redacted]" {
		t.Fatalf("plugin variables not redacted: %#v", plugin)
	}
	for _, secret := range []string{cliPluginResponseSecret, cliPluginTeamSecret} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("plugin install --json leaked secret %q: %q", secret, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "install", "--file", path, "--json", "--show-secrets"}, opts); code != 0 {
		t.Fatalf("plugin install --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliPluginResponseSecret) || !strings.Contains(out.String(), cliPluginTeamSecret) {
		t.Fatalf("plugin install --show-secrets did not reveal variables: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader("")
	if code := Run(ctx, []string{"plugin", "install", "--stdin"}, opts); code != 2 {
		t.Fatalf("plugin install --stdin with no stdin exited %d, want 2", code)
	}

	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(cliPluginInstallJSON)
	if code := Run(ctx, []string{"plugin", "install", "--stdin"}, opts); code != 0 {
		t.Fatalf("plugin install --stdin exited %d: %s", code, errBuf.String())
	}
	if calls != 4 {
		t.Fatalf("plugin install calls = %d, want 4", calls)
	}
}

func TestCLIPluginUninstall(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIPluginUninstallResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"plugin", "uninstall", "--plugin-id", "42"}, opts); code != 2 {
		t.Fatalf("plugin uninstall without --yes exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
	if calls != 0 {
		t.Fatalf("plugin uninstall without --yes made %d RPC calls, want 0", calls)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("plugin uninstall without --yes stderr missing --yes: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "uninstall", "--yes"}, opts); code != 2 {
		t.Fatalf("plugin uninstall without request exited %d, want 2", code)
	}
	if calls != 0 {
		t.Fatalf("plugin uninstall without request made %d RPC calls, want 0", calls)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "uninstall", "--plugin-id", "42", "--yes"}, opts); code != 0 {
		t.Fatalf("plugin uninstall exited %d: %s", code, errBuf.String())
	}
	if calls != 1 {
		t.Fatalf("plugin uninstall calls = %d, want 1", calls)
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/UninstallUserPlugin"; gotPath != wantPath {
		t.Fatalf("plugin uninstall path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "082a" {
		t.Fatalf("plugin uninstall body = %s, want 082a", got)
	}
	for _, want := range []string{"plugin_id: 42", "success: true"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin uninstall output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "uninstall", "--plugin-id", "42", "--yes", "--json"}, opts); code != 0 {
		t.Fatalf("plugin uninstall --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode plugin uninstall json: %v\n%s", err, out.String())
	}
	if res["success"] != true {
		t.Fatalf("unexpected plugin uninstall json: %#v", res)
	}
}

func TestCLIPluginUpdate(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIPluginInstallResponse(cliPluginResponseSecret, cliPluginTeamSecret))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	path := writeCLIPluginFile(t, "update.json", cliPluginUpdateJSON)

	if code := Run(ctx, []string{"plugin", "update", "--file", path}, opts); code != 0 {
		t.Fatalf("plugin update exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/UpdateUserPluginInstall"; gotPath != wantPath {
		t.Fatalf("plugin update path = %q, want %q", gotPath, wantPath)
	}
	if !strings.Contains(string(gotBody), cliPluginUpdateSecret) {
		t.Fatalf("plugin update request did not carry file variables: %x", gotBody)
	}
	for _, want := range []string{"updated plugin install", "plugin-one", "plugin_id: 11", "is_enabled: true"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin update output missing %q:\n%s", want, out.String())
		}
	}
	for _, secret := range []string{cliPluginUpdateSecret, cliPluginResponseSecret, cliPluginTeamSecret} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("plugin update leaked secret %q: %q", secret, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "update", "--file", path, "--json"}, opts); code != 0 {
		t.Fatalf("plugin update --json exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), cliPluginResponseSecret) || strings.Contains(out.String(), cliPluginTeamSecret) {
		t.Fatalf("plugin update --json leaked secret: %q", out.String())
	}
	if !strings.Contains(out.String(), `"[redacted]"`) {
		t.Fatalf("plugin update --json did not redact variables: %q", out.String())
	}
}

func TestCLIPluginEffective(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIPluginEffectiveResponse(cliPluginEffectiveSecret, cliPluginTeamSecret))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"plugin", "effective"}, opts); code != 0 {
		t.Fatalf("plugin effective exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/GetEffectiveUserPlugins"; gotPath != wantPath {
		t.Fatalf("plugin effective path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("plugin effective without --file sent body %x, want empty", gotBody)
	}
	for _, want := range []string{"plugin 11 plugin-one enabled=true team_required=true install_mode=1", "marketplace 14 marketplace"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin effective output missing %q:\n%s", want, out.String())
		}
	}
	for _, secret := range []string{cliPluginEffectiveSecret, cliPluginTeamSecret} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("plugin effective leaked secret %q: %q", secret, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "effective", "--json"}, opts); code != 0 {
		t.Fatalf("plugin effective --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode plugin effective json: %v\n%s", err, out.String())
	}
	plugins, _ := res["plugins"].([]any)
	if len(plugins) != 1 {
		t.Fatalf("plugins length = %d, want 1: %s", len(plugins), out.String())
	}
	effective, _ := plugins[0].(map[string]any)
	plugin, _ := effective["plugin"].(map[string]any)
	if plugin["variables"] != "[redacted]" || plugin["team_marketplace_configured_variables"] != "[redacted]" || effective["configured_variables"] != "[redacted]" {
		t.Fatalf("plugin effective variables not redacted: %#v", res)
	}
	if strings.Contains(out.String(), cliPluginEffectiveSecret) || strings.Contains(out.String(), cliPluginTeamSecret) {
		t.Fatalf("plugin effective --json leaked secret: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "effective", "--json", "--show-secrets"}, opts); code != 0 {
		t.Fatalf("plugin effective --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliPluginEffectiveSecret) || !strings.Contains(out.String(), cliPluginTeamSecret) {
		t.Fatalf("plugin effective --show-secrets did not reveal variables: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	path := writeCLIPluginFile(t, "effective.json", cliPluginEffectiveJSON)
	if code := Run(ctx, []string{"plugin", "effective", "--file", path}, opts); code != 0 {
		t.Fatalf("plugin effective --file exited %d: %s", code, errBuf.String())
	}
	if got := hexBytes(gotBody); got != "08011007" {
		t.Fatalf("plugin effective --file body = %s, want 08011007", got)
	}
}

func TestCLIPluginUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected RPC call: %s", r.URL.Path)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	cases := [][]string{
		{"plugin", "install"},
		{"plugin", "install", "--file", "a.json", "--stdin"},
		{"plugin", "update"},
		{"plugin", "update", "--stdin", "--file", "a.json"},
		{"plugin", "uninstall"},
		{"plugin", "uninstall", "--plugin-id", "42", "--yes", "--file", "a.json"},
		{"plugin", "effective", "extra"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
}

func TestCLIPluginRPCErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	installPath := writeCLIPluginFile(t, "install.json", cliPluginInstallJSON)
	updatePath := writeCLIPluginFile(t, "update.json", cliPluginUpdateJSON)

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"plugin", "install", "--file", installPath}, "InstallUserPlugin"},
		{[]string{"plugin", "uninstall", "--plugin-id", "42", "--yes"}, "UninstallUserPlugin"},
		{[]string{"plugin", "update", "--file", updatePath}, "UpdateUserPluginInstall"},
		{[]string{"plugin", "effective"}, "GetEffectiveUserPlugins"},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		want := dashboard.ServiceDashboard + "/" + tc.method
		if !strings.Contains(errBuf.String(), want) {
			t.Fatalf("%v stderr missing RPC %q: %s", tc.args, want, errBuf.String())
		}
	}
}
