package dashboard

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"agent-bridge/internal/wire"
)

func teamAdminInt32(v int32) *int32 { return &v }

func teamAdminAutoRunControls() map[string]any {
	return map[string]any{
		"enabled":                true,
		"allowed":                []any{"npm test", "go test"},
		"blocked":                []any{"rm -rf /"},
		"disable_mcp_auto_run":   true,
		"delete_file_protection": true,
		"enable_run_everything":  true,
		"mcp_tool_allowlist":     []any{"mcp.tool.a"},
		"sandboxing_controls": map[string]any{
			"sandboxing":                   int32(1),
			"sandbox_networking":           int32(2),
			"sandbox_git":                  int32(1),
			"sandbox_read_boundary":        int32(2),
			"sandbox_read_allowlist_paths": []any{"/tmp", "/workspace"},
		},
		"browser_protection":    true,
		"enable_smart_auto":     true,
		"enable_allowlist_mode": false,
		"admin_command_denylist": map[string]any{
			"rules": []any{"sudo", "shutdown"},
		},
	}
}

func teamAdminMCPServer(name string) map[string]any {
	return map[string]any{
		"command":             "npx",
		"server_url":          "https://mcp.example.com/" + name,
		"name":                name,
		"network_allowlist":   []any{"mcp.example.com"},
		"tool_allowlist":      []any{"read", "write"},
		"network_mode":        "proxy",
		"tool_allowlist_mode": "allow",
	}
}

func teamAdminModelAllowlist() map[string]any {
	return map[string]any{
		"new_provider_default": int32(1),
		"new_model_default":    int32(2),
		"providers": map[string]any{
			"openai": map[string]any{
				"enabled": true,
				"models": map[string]any{
					"gpt-x": map[string]any{
						"enabled": true,
						"parameter_restrictions": map[string]any{
							"temperature": map[string]any{"allowed_values": []any{"low", "high"}},
						},
						"parameter_grants": map[string]any{
							"seed": map[string]any{"granted_values": []any{"1"}},
						},
						"default_parameter_values": []any{
							map[string]any{"id": "temperature", "value": "low"},
						},
					},
				},
			},
		},
		"byok": map[string]any{
			"openai": map[string]any{"enabled": true, "models": []any{"gpt-x"}},
		},
		"new_model_default_enabled_at":             int64(1760000000000),
		"new_first_party_model_default":            int32(2),
		"can_set_first_party_default_manually":     true,
		"new_first_party_model_default_enabled_at": int64(1760000001000),
		"first_party_pending_models": []any{
			map[string]any{"mcid": "mcid-1", "enables_at": int64(1760000002000)},
		},
	}
}

func teamAdminLlmGateway() map[string]any {
	return map[string]any{
		"enabled":   true,
		"endpoints": map[string]any{"us": "https://gateway.example.com/us"},
		"audience":  "team-audience",
		"routing": map[string]any{
			"providers": map[string]any{
				"openai": map[string]any{
					"enabled": true,
					"models": map[string]any{
						"gpt-x": map[string]any{"enabled": true},
					},
				},
			},
		},
		"can_enable":                 true,
		"auth_mode":                  int32(1),
		"team_credential_status":     map[string]any{"configured": true},
		"credential_source_strategy": int32(2),
		"outbound_model_prefixes":    map[string]any{"team/": "gw/"},
		"outbound_model_rewrites":    map[string]any{"old": "new"},
	}
}

func teamAdminBackgroundAgentSettings() map[string]any {
	return map[string]any{
		"allowlist":                                  []any{"repo-a"},
		"allowlist_config":                           int32(1),
		"team_followup_enabled":                      true,
		"auto_create_pr":                             int32(1),
		"pr_review_open_destination":                 int32(2),
		"require_private_workers":                    true,
		"github_artifact_posting":                    int32(1),
		"team_followup_enabled_v2":                   int32(3),
		"enable_long_running_agent_mode":             true,
		"egress_protection_mode":                     int32(2),
		"lock_egress_protection_mode":                true,
		"enable_cloud_agent_testing":                 true,
		"restrict_team_secrets_to_admins":            true,
		"enable_automations":                         true,
		"allow_vm_sharing":                           true,
		"allow_private_workers":                      true,
		"public_artifact_sharing":                    int32(1),
		"ci_failure_followup_enabled":                true,
		"data_retention":                             map[string]any{"limited": map[string]any{"hours": uint32(24)}},
		"restrict_team_environment_writes_to_admins": true,
		"allow_remote_control":                       true,
		"allow_private_worker_github_token_mint":     true,
		"allow_private_worker_secret_sync":           true,
		"disable_cloud_agents_in_sand":               true,
		"automation_default_visibility":              int32(2),
	}
}

func fullTeamAdminValues() map[string]any {
	return map[string]any{
		"allowed_models":         []any{"claude-sonnet", "gpt-x"},
		"blocked_models":         []any{"o1-preview"},
		"auto_run_controls":      teamAdminAutoRunControls(),
		"cursor_ignore_controls": map[string]any{"hierarchical_enabled": true, "ignore_symlinks": true},
		"dot_cursor_protection":  true,
		"allowed_mcp_configuration": map[string]any{
			"disable_all": false,
			"allowed_mcp_servers": []any{
				teamAdminMCPServer("allowed"),
			},
			"require_mcp_servers_in_team_network_allowlist": true,
			"allow_user_override_mcp_servers":               false,
			"denied_mcp_servers": []any{
				teamAdminMCPServer("denied"),
			},
			"enable_cursor_cloud_mcp": true,
		},
		"background_agent_settings": teamAdminBackgroundAgentSettings(),
		"cli_settings": map[string]any{
			"allowlist":        []any{"bash"},
			"allowlist_config": int32(1),
			"disable_headless": true,
		},
		"mcp_controls":                       map[string]any{"enabled": true, "allowed_tools": []any{"read"}},
		"prompt_deeplink_controls":           map[string]any{"enabled": true},
		"command_deeplink_controls":          map[string]any{"enabled": true},
		"deeplink_controls":                  map[string]any{"enabled": true, "allow_public_deeplinks": true},
		"github_integration_settings":        map[string]any{"hidden": true},
		"slack_integration_settings":         map[string]any{"hidden": true},
		"linear_integration_settings":        map[string]any{"hidden": true},
		"workspace_trust_controls":           map[string]any{"enabled": true},
		"gitlab_integration_settings":        map[string]any{"hidden": true},
		"browser_features":                   true,
		"byok_disabled":                      true,
		"dashboard_analytics_requires_admin": true,
		"shared_conversation_settings": map[string]any{
			"enabled":               true,
			"allowed_visibilities":  []any{int32(1), int32(2), int32(3)},
			"allow_public_indexing": true,
		},
		"allowed_extensions":              "ext-a",
		"browser_origin_allowlist":        []any{"https://app.example.com"},
		"disable_conversation_insights":   true,
		"cursor_blame_settings":           map[string]any{"enabled": true},
		"network_denylist":                []any{"deny.example.com"},
		"network_allowlist":               []any{"allow.example.com"},
		"extension_signing_settings":      map[string]any{"verification_enabled": true},
		"enforce_invite_domain_on_accept": true,
		"first_party_plugin_configuration": map[string]any{
			"mode":               int32(2),
			"allowed_plugin_ids": []any{"plugin-a"},
		},
		"attribution_controls":             map[string]any{"disable_attribution": true},
		"allow_third_party_plugin_imports": true,
		"glass_settings": map[string]any{
			"allowed_user_ids":       []any{int32(1), int32(2)},
			"allow_all_team_members": true,
		},
		"new_chat_model_reset_settings": map[string]any{
			"enabled": true,
			"rules": []any{
				map[string]any{
					"source_model": map[string]any{
						"model_id":   "old-model",
						"parameters": []any{map[string]any{"id": "temperature", "value": "low"}},
					},
					"target_model": map[string]any{"model_id": "new-model"},
				},
			},
		},
		"model_allowlist":           teamAdminModelAllowlist(),
		"jira_integration_settings": map[string]any{"hidden": true},
		"pull_request_preferences":  map[string]any{"pr_review_open_destination": int32(1)},
		"browser_settings": map[string]any{
			"access_control": map[string]any{
				"allowlist":        []any{"https://docs.example.com"},
				"allowlist_config": int32(2),
			},
		},
		"cloud_agent_egress_allowlist":        []any{"egress.example.com"},
		"mirror_sandbox_allowlist_for_egress": true,
		"remote_permissions_file_path":        "/remote/permissions.json",
		"shared_canvas_settings":              map[string]any{"enabled": true},
		"invite_link_max_ttl_seconds":         int32(3600),
		"allow_user_local_plugin_imports":     true,
		"local_permissions_file_path":         []any{"/local/permissions.json"},
		"remote_permissions_file_paths":       []any{"/r/one.json", "/r/two.json"},
		"permissions_file_overrides_auto_run": true,
		"extension_install_cooldown_settings": map[string]any{"cooldown_hours": int32(12)},
		"auto_review": map[string]any{
			"allow_instructions": []any{"allow this"},
			"block_instructions": []any{"block that"},
		},
		"public_profile_settings":                       map[string]any{"public_visibility_allowed": true, "policy": "team-policy"},
		"bitbucket_integration_settings":                map[string]any{"hidden": true},
		"marketplace_leaderboard_disabled":              true,
		"new_chat_nudge_all_to_smart_auto":              true,
		"models_auto_only":                              true,
		"new_chat_nudge_all_to_smart_auto_optimize_for": "smart",
		"restrict_invites_to_admins":                    true,
		"viewer_can_invite_members":                     true,
		"enforce_hooks_readiness":                       true,
		"llm_gateway":                                   teamAdminLlmGateway(),
		"local_tool_controls":                           map[string]any{"permission_ceiling": int32(2)},
		"sand_action_audit_settings":                    map[string]any{"enabled": true},
		"sand_onboarding": map[string]any{
			"completed":                     true,
			"seen":                          true,
			"checked_setup_checklist_items": []any{"step-a"},
			"skipped_setup_checklist_items": []any{"step-b"},
			"has_ever_completed":            true,
		},
		"origin_disabled": true,
		"sand_network_controls": map[string]any{
			"egress_mode": int32(1),
			"allowlist":   []any{"net.example.com"},
			"locked":      true,
		},
		"user_agent_store_skills_sync_settings": map[string]any{"allowed": true},
		"auto_review_run_mode_reset":            map[string]any{"issued_at_ms": int64(1760000003000)},
		"enterprise_grok_bot_trial_available":   true,
		"sand_group_access_mode":                int32(2),
		"sand_auto_review_controls": map[string]any{
			"enforce_enabled":     true,
			"allow_instructions":  []any{"allow"},
			"block_instructions":  []any{"block"},
			"update_instructions": true,
		},
		"private_inference": map[string]any{"enabled": true, "can_enable": true},
		"remote_control_v2_policy": map[string]any{
			"enabled":                                 true,
			"automatic_registration_enabled":          true,
			"available":                               true,
			"automatic_registration_released":         true,
			"remote_control_denying_org_name":         "org-a",
			"automatic_registration_denying_org_name": "org-b",
		},
		"sand_local_egress_controls": map[string]any{"allowed": true},
	}
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func TestGetTeamAdminSettingsRequestEncoding(t *testing.T) {
	cases := []struct {
		name   string
		teamID *int32
		want   []byte
	}{
		{"nil", nil, nil},
		{"twelve", teamAdminInt32(12), []byte{0x08, 0x0c}},
		{"zero", teamAdminInt32(0), []byte{0x08, 0x00}},
		{"threeHundred", teamAdminInt32(300), []byte{0x08, 0xac, 0x02}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath string
			var gotBody []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				var err error
				gotBody, err = io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("read request body: %v", err)
				}
				_, _ = w.Write(nil)
			}))
			defer srv.Close()

			client := newTestClient(srv)
			if _, err := client.GetTeamAdminSettings(context.Background(), tc.teamID); err != nil {
				t.Fatalf("GetTeamAdminSettings: %v", err)
			}
			wantPath := "/" + ServiceDashboard + "/GetTeamAdminSettingsOrEmptyIfNotInTeam"
			if gotPath != wantPath {
				t.Fatalf("request path = %q, want %q", gotPath, wantPath)
			}
			if string(gotBody) != string(tc.want) {
				t.Fatalf("request body = %x, want %x", gotBody, tc.want)
			}
		})
	}
}

func TestGetTeamAdminSettings(t *testing.T) {
	values := fullTeamAdminValues()
	fixture, err := schemaGetTeamAdminSettingsResponse.Encode(values)
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetTeamAdminSettings(context.Background(), teamAdminInt32(12))
	if err != nil {
		t.Fatalf("GetTeamAdminSettings: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetTeamAdminSettingsOrEmptyIfNotInTeam"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if !reflect.DeepEqual(got, values) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, values)
	}

	// Spot-check the field kinds requested by the wave design.
	if !reflect.DeepEqual(got["allowed_models"], []any{"claude-sonnet", "gpt-x"}) {
		t.Fatalf("allowed_models = %#v", got["allowed_models"])
	}
	mcp := asMap(got["allowed_mcp_configuration"])
	servers, _ := mcp["allowed_mcp_servers"].([]any)
	if len(servers) != 1 || asMap(servers[0])["name"] != "allowed" {
		t.Fatalf("allowed_mcp_servers = %#v", mcp["allowed_mcp_servers"])
	}
	allowlist := asMap(got["model_allowlist"])
	providers, _ := allowlist["providers"].(map[string]any)
	if _, ok := providers["openai"]; !ok {
		t.Fatalf("model_allowlist.providers = %#v", allowlist["providers"])
	}
	gateway := asMap(got["llm_gateway"])
	if asMap(gateway["endpoints"])["us"] != "https://gateway.example.com/us" {
		t.Fatalf("llm_gateway.endpoints = %#v", gateway["endpoints"])
	}
	routing := asMap(gateway["routing"])
	routingProviders, _ := routing["providers"].(map[string]any)
	if _, ok := routingProviders["openai"]; !ok {
		t.Fatalf("llm_gateway.routing.providers = %#v", routing["providers"])
	}
	if got["dot_cursor_protection"] != true {
		t.Fatalf("dot_cursor_protection = %#v", got["dot_cursor_protection"])
	}
	if allowlist["new_model_default_enabled_at"] != int64(1760000000000) {
		t.Fatalf("new_model_default_enabled_at = %#v", allowlist["new_model_default_enabled_at"])
	}
	if got["sand_group_access_mode"] != int32(2) {
		t.Fatalf("sand_group_access_mode = %#v", got["sand_group_access_mode"])
	}
}

func TestSchemaRoundTripGetTeamAdminSettings(t *testing.T) {
	values := fullTeamAdminValues()
	encoded, err := schemaGetTeamAdminSettingsResponse.Encode(values)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	decoded, err := schemaGetTeamAdminSettingsResponse.Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !reflect.DeepEqual(decoded, values) {
		t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", decoded, values)
	}
}

func TestGetTeamAdminSettingsTruncatedNested(t *testing.T) {
	// Outer field 6 (allowed_mcp_configuration) contains an inner field 2
	// (allowed_mcp_servers) whose declared length is 5 but only 1 byte follows.
	inner := []byte{0x12, 0x05, 0x08}
	payload := wire.AppendBytesField(nil, 6, inner)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetTeamAdminSettings(context.Background(), teamAdminInt32(12))
	assertRPCError(t, err, "GetTeamAdminSettingsOrEmptyIfNotInTeam")
	if !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("error = %q, want truncated-payload detail", err.Error())
	}
}

func TestGetTeamAdminSettingsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetTeamAdminSettings(context.Background(), teamAdminInt32(12))
	assertRPCError(t, err, "GetTeamAdminSettingsOrEmptyIfNotInTeam")
}
