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
	cliMarketplacePluginSecret = "MARKETPLACE_PLUGIN_SECRET_SENTINEL"
	cliMarketplacePluginsTeam  = "MARKETPLACE_PLUGIN_TEAM_SECRET_SENTINEL"
	cliManagedSkillSecret      = "MANAGED_SKILL_SECRET_SENTINEL"
	cliMarketplacePluginsJSON  = `{"search":"foo","tags":["a","b"],"page_size":25,"page_token":"tok","marketplace_id":14,"publisher_id":12,"skip_team_admin_filter":true,"exclude_cloud_agent_plugins":true}`
	cliPopularityFileJSON      = `{"team_id":8,"use_replica":true}`
)

func buildCLIMarketplacePluginsResponse(secret, teamSecret string) []byte {
	plugin := buildCLIPluginMessage(secret, teamSecret)
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, plugin)
	resp = wire.AppendOptionalStringField(resp, 2, "next")
	resp = wire.AppendBoolField(resp, 3, true)
	return resp
}

func buildCLIMarketplacesResponse() []byte {
	var marketplace []byte
	marketplace = wire.AppendInt64Field(marketplace, 1, 14)
	marketplace = wire.AppendStringField(marketplace, 2, "marketplace")
	marketplace = wire.AppendOptionalStringField(marketplace, 3, "Marketplace")
	marketplace = wire.AppendStringField(marketplace, 5, "https://git.example.test/marketplace")
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, marketplace)
	return resp
}

func buildCLIManagedSkillsResponse(secret string) []byte {
	var skill []byte
	skill = wire.AppendStringField(skill, 1, "skill-1")
	skill = wire.AppendStringField(skill, 2, "skill description")
	skill = wire.AppendStringField(skill, 3, "skill content")
	skill = wire.AppendBoolField(skill, 4, true)
	skill = wire.AppendStringField(skill, 5, "prod")
	skill = wire.AppendStringField(skill, 6, "dev")
	skill = wire.AppendBoolField(skill, 7, true)
	skill = wire.AppendOptionalBytesField(skill, 8, []byte("custom-mode"))
	var resource []byte
	resource = wire.AppendStringField(resource, 1, "TOKEN")
	resource = wire.AppendStringField(resource, 2, secret)
	skill = wire.AppendBytesField(skill, 9, resource)
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, skill)
	return resp
}

func buildCLIPopularityResponse() []byte {
	var count []byte
	count = wire.AppendInt64Field(count, 1, 11)
	count = wire.AppendInt64Field(count, 2, 3)
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, count)
	return resp
}

func TestCLIPluginMarketplacePlugins(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIMarketplacePluginsResponse(cliMarketplacePluginSecret, cliMarketplacePluginsTeam))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	path := writeCLIPluginFile(t, "marketplace-plugins.json", cliMarketplacePluginsJSON)

	if code := Run(ctx, []string{"plugin", "marketplace-plugins", "--file", path}, opts); code != 0 {
		t.Fatalf("plugin marketplace-plugins exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/ListMarketplacePlugins"; gotPath != wantPath {
		t.Fatalf("plugin marketplace-plugins path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a03666f6f12016112016218192203746f6b280e300c38014001"
	if got := hexBytes(gotBody); got != wantHex {
		t.Fatalf("plugin marketplace-plugins body = %s, want %s", got, wantHex)
	}
	for _, want := range []string{"plugins: 1", "plugin 11 plugin-one", "has_more: true", "next_page_token: next"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin marketplace-plugins output missing %q:\n%s", want, out.String())
		}
	}
	for _, secret := range []string{cliMarketplacePluginSecret, cliMarketplacePluginsTeam} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("plugin marketplace-plugins leaked secret %q: %q", secret, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "marketplace-plugins", "--file", path, "--json"}, opts); code != 0 {
		t.Fatalf("plugin marketplace-plugins --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode plugin marketplace-plugins json: %v\n%s", err, out.String())
	}
	plugins, _ := res["plugins"].([]any)
	if len(plugins) != 1 {
		t.Fatalf("plugins length = %d, want 1: %s", len(plugins), out.String())
	}
	plugin, _ := plugins[0].(map[string]any)
	if plugin["name"] != "plugin-one" {
		t.Fatalf("unexpected plugin marketplace-plugins json: %#v", res)
	}
	if plugin["variables"] != "[redacted]" || plugin["team_marketplace_configured_variables"] != "[redacted]" {
		t.Fatalf("plugin marketplace variables not redacted: %#v", plugin)
	}
	for _, secret := range []string{cliMarketplacePluginSecret, cliMarketplacePluginsTeam} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("plugin marketplace-plugins --json leaked secret %q: %q", secret, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "marketplace-plugins", "--file", path, "--json", "--show-secrets"}, opts); code != 0 {
		t.Fatalf("plugin marketplace-plugins --show-secrets exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cliMarketplacePluginSecret) || !strings.Contains(out.String(), cliMarketplacePluginsTeam) {
		t.Fatalf("plugin marketplace-plugins --show-secrets did not reveal variables: %q", out.String())
	}
}

func TestCLIPluginMarketplaces(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIMarketplacesResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"plugin", "marketplaces"}, opts); code != 0 {
		t.Fatalf("plugin marketplaces exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/ListMarketplaces"; gotPath != wantPath {
		t.Fatalf("plugin marketplaces path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("plugin marketplaces body = %x, want empty", gotBody)
	}
	for _, want := range []string{"marketplaces: 1", "marketplace 14 marketplace https://git.example.test/marketplace"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin marketplaces output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "marketplaces", "--json"}, opts); code != 0 {
		t.Fatalf("plugin marketplaces --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode plugin marketplaces json: %v\n%s", err, out.String())
	}
	marketplaces, _ := res["marketplaces"].([]any)
	if len(marketplaces) != 1 {
		t.Fatalf("marketplaces length = %d, want 1: %s", len(marketplaces), out.String())
	}

	out.Reset()
	errBuf.Reset()
	path := writeCLIPluginFile(t, "marketplaces.json", "{}")
	if code := Run(ctx, []string{"plugin", "marketplaces", "--file", path}, opts); code != 0 {
		t.Fatalf("plugin marketplaces --file exited %d: %s", code, errBuf.String())
	}
	if len(gotBody) != 0 {
		t.Fatalf("plugin marketplaces --file body = %x, want empty", gotBody)
	}
	if calls != 3 {
		t.Fatalf("plugin marketplaces calls = %d, want 3", calls)
	}
}

func TestCLIPluginManagedSkills(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIManagedSkillsResponse(cliManagedSkillSecret))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"plugin", "managed-skills"}, opts); code != 0 {
		t.Fatalf("plugin managed-skills exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/GetManagedSkills"; gotPath != wantPath {
		t.Fatalf("plugin managed-skills path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("plugin managed-skills body = %x, want empty", gotBody)
	}
	for _, want := range []string{"skills: 1", "skill skill-1 skill description enabled=true disable_model_invocation=true"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin managed-skills output missing %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), cliManagedSkillSecret) {
		t.Fatalf("plugin managed-skills leaked secret: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "managed-skills", "--json"}, opts); code != 0 {
		t.Fatalf("plugin managed-skills --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode plugin managed-skills json: %v\n%s", err, out.String())
	}
	skills, _ := res["skills"].([]any)
	if len(skills) != 1 {
		t.Fatalf("skills length = %d, want 1: %s", len(skills), out.String())
	}
	skill, _ := skills[0].(map[string]any)
	resources, _ := skill["resources"].(map[string]any)
	if resources["TOKEN"] != "[redacted]" {
		t.Fatalf("managed skill resources not redacted: %#v", skill)
	}
	if strings.Contains(out.String(), cliManagedSkillSecret) {
		t.Fatalf("plugin managed-skills --json leaked secret: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	path := writeCLIPluginFile(t, "managed-skills.json", "{}")
	if code := Run(ctx, []string{"plugin", "managed-skills", "--file", path}, opts); code != 0 {
		t.Fatalf("plugin managed-skills --file exited %d: %s", code, errBuf.String())
	}
	if len(gotBody) != 0 {
		t.Fatalf("plugin managed-skills --file body = %x, want empty", gotBody)
	}
	if calls != 3 {
		t.Fatalf("plugin managed-skills calls = %d, want 3", calls)
	}
}

func TestCLIPluginPopularity(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIPopularityResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"plugin", "popularity", "--team-id", "7"}, opts); code != 0 {
		t.Fatalf("plugin popularity exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/GetTeamPluginPopularity"; gotPath != wantPath {
		t.Fatalf("plugin popularity path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "0807" {
		t.Fatalf("plugin popularity body = %s, want 0807", got)
	}
	for _, want := range []string{"counts: 1", "plugin_id: 11  member_install_count: 3"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("plugin popularity output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "popularity", "--team-id", "7", "--json"}, opts); code != 0 {
		t.Fatalf("plugin popularity --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode plugin popularity json: %v\n%s", err, out.String())
	}
	counts, _ := res["counts"].([]any)
	if len(counts) != 1 {
		t.Fatalf("counts length = %d, want 1: %s", len(counts), out.String())
	}

	out.Reset()
	errBuf.Reset()
	path := writeCLIPluginFile(t, "popularity.json", cliPopularityFileJSON)
	if code := Run(ctx, []string{"plugin", "popularity", "--file", path}, opts); code != 0 {
		t.Fatalf("plugin popularity --file exited %d: %s", code, errBuf.String())
	}
	if got := hexBytes(gotBody); got != "08081001" {
		t.Fatalf("plugin popularity --file body = %s, want 08081001", got)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"plugin", "popularity", "--file", path, "--team-id", "7"}, opts); code != 2 {
		t.Fatalf("plugin popularity --file --team-id exited %d, want 2", code)
	}
	if calls != 3 {
		t.Fatalf("plugin popularity calls = %d, want 3", calls)
	}
}

func TestCLIPluginMarketplaceUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected RPC call: %s", r.URL.Path)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	cases := [][]string{
		{"plugin", "marketplace-plugins", "extra"},
		{"plugin", "marketplace-plugins", "--page-size", "-1"},
		{"plugin", "marketplaces", "extra"},
		{"plugin", "managed-skills", "extra"},
		{"plugin", "popularity", "extra"},
		{"plugin", "popularity", "--file", "a.json", "--team-id", "7"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
}

func TestCLIPluginMarketplaceRPCErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"plugin", "marketplace-plugins"}, "ListMarketplacePlugins"},
		{[]string{"plugin", "marketplaces"}, "ListMarketplaces"},
		{[]string{"plugin", "managed-skills"}, "GetManagedSkills"},
		{[]string{"plugin", "popularity", "--team-id", "7"}, "GetTeamPluginPopularity"},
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
