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

func pluginDescriptorValues(name string) map[string]any {
	return map[string]any{
		"name":        name,
		"description": name + " description",
		"source_path": name + "/path",
		"source_url":  "https://example.test/" + name,
	}
}

func pluginPublisherValues() map[string]any {
	return map[string]any{
		"id":              int64(12),
		"name":            "publisher",
		"display_name":    "Publisher",
		"description":     "publisher description",
		"owner_user_id":   int32(5),
		"owner_team_id":   int32(6),
		"is_verified":     true,
		"verified_at":     int64(400),
		"verified_domain": "example.test",
		"logo_url":        "https://example.test/logo.png",
		"website_url":     "https://example.test",
		"support_url":     "https://example.test/support",
		"created_at":      int64(100),
		"updated_at":      int64(200),
		"is_user_owned":   true,
	}
}

func pluginMarketplaceValues() map[string]any {
	return map[string]any{
		"id":                      int64(14),
		"name":                    "marketplace",
		"display_name":            "Marketplace",
		"description":             "marketplace description",
		"git_url":                 "https://git.example.test/marketplace",
		"git_ref":                 "main",
		"user_id":                 int32(7),
		"team_id":                 int32(8),
		"logo_url":                "https://example.test/marketplace.png",
		"created_at":              int64(100),
		"updated_at":              int64(200),
		"last_indexed_at":         int64(500),
		"last_indexed_commit_sha": "abc123",
		"team_config":             pluginTeamMarketplaceConfigValues(),
		"required_plugin_installs": []any{
			map[string]any{
				"plugin_id":           int64(15),
				"directory_group_ids": []any{int64(1), int64(2)},
			},
		},
		"auto_reindex":         true,
		"distribution_git_url": "https://git.example.test/dist",
		"is_default":           true,
		"allow_user_publish":   true,
	}
}

func pluginTeamMarketplaceConfigValues() map[string]any {
	return map[string]any{
		"directory_group_ids": []any{int64(1), int64(2)},
		"configured_by":       int32(3),
		"created_at":          int64(100),
		"updated_at":          int64(200),
		"access_grants": []any{
			map[string]any{
				"principal_kind": int32(1),
				"principal_id":   "principal",
			},
		},
	}
}

func pluginSkillValues() map[string]any {
	return map[string]any{
		"name":                  "skill",
		"description":           "skill description",
		"source_path":           "skills/skill",
		"source_url":            "https://example.test/skill",
		"environments":          []any{"prod"},
		"disabled_environments": []any{"dev"},
		"custom_mode":           []byte("custom-mode-bytes"),
		"display_name":          "Skill",
		"icon":                  "icon",
		"color":                 "#abcdef",
		"content":               "skill content",
	}
}

func pluginValues() map[string]any {
	return map[string]any{
		"id":                                    int64(11),
		"name":                                  "plugin-one",
		"display_name":                          "Plugin One",
		"description":                           "plugin description",
		"status":                                int32(3),
		"repository_url":                        "https://repo.example.test",
		"tags":                                  []any{"a", "b"},
		"logo_url":                              "https://example.test/plugin.png",
		"primary_color":                         "#123456",
		"is_published":                          true,
		"created_at":                            int64(100),
		"updated_at":                            int64(200),
		"publisher_id":                          int64(12),
		"publisher":                             pluginPublisherValues(),
		"is_deprecated":                         true,
		"deprecation_message":                   "deprecated",
		"deprecated_at":                         int64(300),
		"replaced_by_plugin_id":                 int64(13),
		"marketplace_id":                        int64(14),
		"marketplace":                           pluginMarketplaceValues(),
		"git_url":                               "https://git.example.test/plugin",
		"git_ref":                               "main",
		"git_path":                              "plugins/one",
		"full_ref":                              "refs/heads/main",
		"skills":                                []any{pluginSkillValues()},
		"subagents":                             []any{pluginDescriptorValues("subagent")},
		"hooks":                                 []any{pluginDescriptorValues("hook")},
		"rules":                                 []any{pluginDescriptorValues("rule")},
		"mcp_servers":                           []any{pluginDescriptorValues("mcp")},
		"commands":                              []any{pluginDescriptorValues("command")},
		"release_repo":                          "release-repo",
		"release_asset":                         "release-asset",
		"release_tag":                           "v1.0.0",
		"curated_category_keys":                 []any{"cat"},
		"variables":                             map[string]any{"K": "V"},
		"team_marketplace_install_mode":         int32(2),
		"team_marketplace_configured_variables": map[string]any{"TK": "TV"},
		"lifecycle_state":                       int32(7),
		"min_client_versions":                   map[string]any{"cursor": "1.0", "sand": "2.0"},
		"published_by_user":                     true,
	}
}

func pluginUserInstallValues() map[string]any {
	return map[string]any{
		"user_id":        int32(9),
		"plugin_id":      int64(11),
		"is_enabled":     true,
		"created_at":     int64(100),
		"updated_at":     int64(200),
		"plugin":         pluginValues(),
		"pinned_git_ref": "refs/heads/x",
	}
}

func pluginInstallResponseValues() map[string]any {
	return map[string]any{"install": pluginUserInstallValues()}
}

func pluginEffectivePluginValues() map[string]any {
	return map[string]any{
		"plugin":                        pluginValues(),
		"is_team_required":              true,
		"is_enabled":                    true,
		"pinned_git_ref":                "main",
		"configured_variables":          map[string]any{"CK": "CV"},
		"has_team_configured_variables": true,
		"inline_content_json":           `{"a":1}`,
		"install_mode":                  int32(1),
		"configured_variable_keys":      []any{"CK"},
	}
}

func pluginEffectiveResponseValues() map[string]any {
	return map[string]any{
		"plugins":      []any{pluginEffectivePluginValues()},
		"marketplaces": []any{pluginMarketplaceValues()},
	}
}

func pluginInstallRequestValues() map[string]any {
	return map[string]any{
		"plugin_id":      int64(42),
		"pinned_git_ref": "refs/heads/x",
		"variables":      map[string]any{"K": "V"},
	}
}

func pluginUninstallRequestValues() map[string]any {
	return map[string]any{"plugin_id": int64(42)}
}

func pluginUpdateRequestValues() map[string]any {
	return map[string]any{
		"plugin_id":      int64(42),
		"is_enabled":     true,
		"pinned_git_ref": "refs/heads/x",
		"variables":      map[string]any{"K": "V"},
	}
}

func pluginEffectiveRequestValues() map[string]any {
	return map[string]any{
		"use_replica":                  true,
		"team_id":                      int32(7),
		"exclude_configured_variables": true,
	}
}

func TestPluginSchemasRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"InstallUserPluginRequest", schemaInstallUserPluginRequest, pluginInstallRequestValues()},
		{"InstallUserPluginResponse", schemaInstallUserPluginResponse, pluginInstallResponseValues()},
		{"UserPluginInstall", schemaUserPluginInstall, pluginUserInstallValues()},
		{"Plugin", schemaPlugin, pluginValues()},
		{"Publisher", schemaPublisher, pluginPublisherValues()},
		{"Marketplace", schemaMarketplace, pluginMarketplaceValues()},
		{"TeamMarketplaceConfig", schemaTeamMarketplaceConfig, pluginTeamMarketplaceConfigValues()},
		{"MarketplaceAccessGrant", schemaMarketplaceAccessGrant, map[string]any{
			"principal_kind": int32(2),
			"principal_id":   "grantee",
		}},
		{"MarketplaceRequiredPluginInstall", schemaMarketplaceRequiredPluginInstall, map[string]any{
			"plugin_id":           int64(15),
			"directory_group_ids": []any{int64(1), int64(2)},
		}},
		{"SkillDescriptor", schemaSkillDescriptor, pluginSkillValues()},
		{"SubagentDescriptor", schemaSubagentDescriptor, pluginDescriptorValues("subagent")},
		{"HookDescriptor", schemaHookDescriptor, pluginDescriptorValues("hook")},
		{"RuleDescriptor", schemaRuleDescriptor, pluginDescriptorValues("rule")},
		{"McpDescriptor", schemaMcpDescriptor, pluginDescriptorValues("mcp")},
		{"CommandDescriptor", schemaCommandDescriptor, pluginDescriptorValues("command")},
		{"PluginMinClientVersions", schemaPluginMinClientVersions, map[string]any{
			"cursor": "1.0",
			"sand":   "2.0",
		}},
		{"UninstallUserPluginRequest", schemaUninstallUserPluginRequest, pluginUninstallRequestValues()},
		{"UninstallUserPluginResponse", schemaUninstallUserPluginResponse, map[string]any{"success": true}},
		{"UpdateUserPluginInstallRequest", schemaUpdateUserPluginInstallRequest, pluginUpdateRequestValues()},
		{"UpdateUserPluginInstallResponse", schemaUpdateUserPluginInstallResponse, pluginInstallResponseValues()},
		{"GetEffectiveUserPluginsRequest", schemaGetEffectiveUserPluginsRequest, pluginEffectiveRequestValues()},
		{"GetEffectiveUserPluginsResponse", schemaGetEffectiveUserPluginsResponse, pluginEffectiveResponseValues()},
		{"EffectivePlugin", schemaEffectivePlugin, pluginEffectivePluginValues()},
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

func TestInstallUserPlugin(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaInstallUserPluginResponse.Encode(pluginInstallResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.InstallUserPlugin(context.Background(), pluginInstallRequestValues())
	if err != nil {
		t.Fatalf("InstallUserPlugin: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/InstallUserPlugin"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "082a220c726566732f68656164732f782a0a0a080a014b12031a0156"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := pluginInstallResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestUninstallUserPlugin(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaUninstallUserPluginResponse.Encode(map[string]any{"success": true})
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.UninstallUserPlugin(context.Background(), pluginUninstallRequestValues())
	if err != nil {
		t.Fatalf("UninstallUserPlugin: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/UninstallUserPlugin"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "082a"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := map[string]any{"success": true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestUpdateUserPluginInstall(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaUpdateUserPluginInstallResponse.Encode(pluginInstallResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.UpdateUserPluginInstall(context.Background(), pluginUpdateRequestValues())
	if err != nil {
		t.Fatalf("UpdateUserPluginInstall: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/UpdateUserPluginInstall"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "082a18012a0c726566732f68656164732f78320a0a080a014b12031a0156"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := pluginInstallResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetEffectiveUserPlugins(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaGetEffectiveUserPluginsResponse.Encode(pluginEffectiveResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetEffectiveUserPlugins(context.Background(), pluginEffectiveRequestValues())
	if err != nil {
		t.Fatalf("GetEffectiveUserPlugins: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetEffectiveUserPlugins"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "080110072001"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if want := pluginEffectiveResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestPluginRPCsTruncated(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"InstallUserPlugin", func(c *Client) error {
			_, err := c.InstallUserPlugin(context.Background(), map[string]any{"plugin_id": int64(1)})
			return err
		}},
		{"UninstallUserPlugin", func(c *Client) error {
			_, err := c.UninstallUserPlugin(context.Background(), map[string]any{"plugin_id": int64(1)})
			return err
		}},
		{"UpdateUserPluginInstall", func(c *Client) error {
			_, err := c.UpdateUserPluginInstall(context.Background(), map[string]any{"plugin_id": int64(1)})
			return err
		}},
		{"GetEffectiveUserPlugins", func(c *Client) error {
			_, err := c.GetEffectiveUserPlugins(context.Background(), map[string]any{})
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

func TestPluginRPCsHTTPError(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"InstallUserPlugin", func(c *Client) error {
			_, err := c.InstallUserPlugin(context.Background(), map[string]any{"plugin_id": int64(1)})
			return err
		}},
		{"UninstallUserPlugin", func(c *Client) error {
			_, err := c.UninstallUserPlugin(context.Background(), map[string]any{"plugin_id": int64(1)})
			return err
		}},
		{"UpdateUserPluginInstall", func(c *Client) error {
			_, err := c.UpdateUserPluginInstall(context.Background(), map[string]any{"plugin_id": int64(1)})
			return err
		}},
		{"GetEffectiveUserPlugins", func(c *Client) error {
			_, err := c.GetEffectiveUserPlugins(context.Background(), map[string]any{})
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
