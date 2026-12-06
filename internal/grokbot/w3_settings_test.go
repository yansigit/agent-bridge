package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func fullMcpServerSettingsValues() map[string]any {
	return map[string]any{
		"server_id":           "srv-1",
		"custom_instructions": "server instructions",
		"disabled_tools":      []any{"tool-a", "tool-b"},
	}
}

func fullAutoReviewInstructionsValues() map[string]any {
	return map[string]any{
		"is_enabled":         true,
		"allow_instructions": []any{"allow-a", "allow-b"},
		"block_instructions": []any{"block-a"},
	}
}

func fullUserMcpSettingsValues() map[string]any {
	return map[string]any{
		"servers": []any{fullMcpServerSettingsValues()},
		"custom_instructions_by_name": map[string]any{
			"srv-1": "custom instructions",
		},
		"user_time_zone":           "UTC",
		"user_time_zone_override":  "America/Chicago",
		"updated_at_ms":            int64(1700000000000),
		"auto_review_instructions": fullAutoReviewInstructionsValues(),
	}
}

func fullPinnedAgentsValues() map[string]any {
	return map[string]any{"agent_ids": []any{"agent-1", "agent-2"}}
}

func fullSidebarSectionValues() map[string]any {
	return map[string]any{
		"id":        "sec-1",
		"name":      "Core",
		"agent_ids": []any{"agent-1", "agent-2"},
	}
}

func secondSidebarSectionValues() map[string]any {
	return map[string]any{
		"id":        "sec-2",
		"name":      "Other",
		"agent_ids": []any{"agent-3"},
	}
}

func fullSidebarSectionsValues() map[string]any {
	return map[string]any{"sections": []any{fullSidebarSectionValues(), secondSidebarSectionValues()}}
}

func fullUserRuntimeSettingsValues() map[string]any {
	return map[string]any{
		"updated_at_ms":       int64(1700000001000),
		"pinned_agents":       fullPinnedAgentsValues(),
		"sidebar_sections":    fullSidebarSectionsValues(),
		"has_seen_onboarding": true,
	}
}

func fullMarketplaceValues() map[string]any {
	return map[string]any{
		"marketplace_id": int64(7),
		"display_name":   "Marketplace",
		"description":    "marketplace description",
	}
}

func fullPluginSkillValues() map[string]any {
	return map[string]any{
		"name":         "skill-1",
		"description":  "skill description",
		"source_path":  "skills/skill-1/SKILL.md",
		"source_url":   "https://example.com/skill",
		"content":      "skill content",
		"environments": []any{"prod", "dev"},
	}
}

func fullAgentPluginValues() map[string]any {
	return map[string]any{
		"plugin_id":                int64(42),
		"name":                     "slack",
		"display_name":             "Slack",
		"description":              "slack plugin",
		"logo_url":                 "https://example.com/logo.png",
		"owned_by_marketplace":     true,
		"install_mode":             "DEFAULT",
		"variable_names":           []any{"SLACK_BOT_TOKEN", "SLACK_SIGNING_SECRET"},
		"is_deprecated":            true,
		"mcp_config_json":          `{"command":"slack-mcp"}`,
		"skills":                   []any{fullPluginSkillValues()},
		"mcp_server_names":         []any{"slack-mcp"},
		"is_bot_skills":            true,
		"connector_type":           int32(2),
		"variables_json":           `{"SLACK_BOT_TOKEN":"xoxb-secret"}`,
		"has_configured_variables": true,
	}
}

func fullInlinePluginValues() map[string]any {
	return map[string]any{
		"name":            "inline",
		"display_name":    "Inline Plugin",
		"description":     "inline plugin description",
		"mcp_config_json": `{"command":"inline-mcp"}`,
	}
}

func fullPluginConfigUpdateValues() map[string]any {
	return map[string]any{
		"plugin_id":       int64(43),
		"mcp_config_json": `{"command":"updated-mcp"}`,
	}
}

func fullPluginEntryValues() map[string]any {
	return map[string]any{
		"plugin_id":     int64(42),
		"inline":        fullInlinePluginValues(),
		"config_update": fullPluginConfigUpdateValues(),
	}
}

func buildSettingsPinnedAgents(v map[string]any) []byte {
	var b []byte
	for _, id := range v["agent_ids"].([]any) {
		b = wire.AppendStringField(b, 1, id.(string))
	}
	return b
}

func buildSettingsSidebarSections(v map[string]any) []byte {
	var b []byte
	for _, raw := range v["sections"].([]any) {
		s := raw.(map[string]any)
		var sb []byte
		sb = wire.AppendStringField(sb, 1, s["id"].(string))
		sb = wire.AppendStringField(sb, 2, s["name"].(string))
		for _, id := range s["agent_ids"].([]any) {
			sb = wire.AppendStringField(sb, 3, id.(string))
		}
		b = wire.AppendBytesField(b, 1, sb)
	}
	return b
}

func buildSettingsStructValue(v any) []byte {
	switch x := v.(type) {
	case string:
		return wire.AppendOptionalStringField(nil, 3, x)
	case bool:
		return wire.AppendOptionalBoolField(nil, 4, x)
	default:
		panic("unsupported test struct value")
	}
}

func buildSettingsStruct(m map[string]any) []byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// The test only uses the already-sorted [API_KEY, name] inputs, but sort
	// defensively so the expected bytes match the encoder.
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	var out []byte
	for _, k := range keys {
		var entry []byte
		entry = wire.AppendOptionalStringField(entry, 1, k)
		entry = wire.AppendOptionalBytesField(entry, 2, buildSettingsStructValue(m[k]))
		out = wire.AppendOptionalBytesField(out, 1, entry)
	}
	return out
}

func buildSettingsUpdateRuntimeRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendBytesField(b, 5, buildSettingsPinnedAgents(v["pinned_agents"].(map[string]any)))
	b = wire.AppendBytesField(b, 6, buildSettingsSidebarSections(v["sidebar_sections"].(map[string]any)))
	b = wire.AppendOptionalBoolField(b, 7, v["has_seen_onboarding"].(bool))
	return b
}

func buildSettingsPluginEntry(v map[string]any) []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, v["plugin_id"].(int64))
	if inline, ok := v["inline"].(map[string]any); ok {
		var ib []byte
		ib = wire.AppendStringField(ib, 1, inline["name"].(string))
		ib = wire.AppendStringField(ib, 2, inline["display_name"].(string))
		ib = wire.AppendStringField(ib, 3, inline["description"].(string))
		ib = wire.AppendStringField(ib, 4, inline["mcp_config_json"].(string))
		b = wire.AppendBytesField(b, 2, ib)
	}
	if cu, ok := v["config_update"].(map[string]any); ok {
		var cb []byte
		cb = wire.AppendInt64Field(cb, 1, cu["plugin_id"].(int64))
		cb = wire.AppendStringField(cb, 2, cu["mcp_config_json"].(string))
		b = wire.AppendBytesField(b, 3, cb)
	}
	return b
}

func buildSettingsSetPluginsRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["agent_id"].(string))
	for _, raw := range v["plugins"].([]any) {
		b = wire.AppendBytesField(b, 2, buildSettingsPluginEntry(raw.(map[string]any)))
	}
	return b
}

func buildSettingsSetPluginVariablesRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["agent_id"].(string))
	b = wire.AppendInt64Field(b, 2, v["plugin_id"].(int64))
	b = wire.AppendBytesField(b, 3, buildSettingsStruct(v["variables"].(map[string]any)))
	return b
}

func testSettingsRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
	t.Helper()

	t.Run(method+"/request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(fixture)
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s decoded response mismatch\n got: %#v\nwant: %#v", method, got, want)
		}
	})

	t.Run(method+"/truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run(method+"/http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestW3SettingsSchemaRoundTrips(t *testing.T) {
	mcp := fullUserMcpSettingsValues()
	runtime := fullUserRuntimeSettingsValues()
	marketplace := fullMarketplaceValues()
	plugin := fullAgentPluginValues()
	agent := fullAgentValues()
	variables := map[string]any{
		"API_KEY": "value-1",
		"enabled": true,
		"nested":  map[string]any{"count": float64(3)},
		"list":    []any{"a", float64(2)},
	}
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"GetGrokBotUserMcpSettingsRequest", schemaGetGrokBotUserMcpSettingsRequest, map[string]any{}},
		{"GetGrokBotUserMcpSettingsResponse", schemaGetGrokBotUserMcpSettingsResponse, map[string]any{"settings": mcp}},
		{"GrokBotUserMcpSettings", schemaGrokBotUserMcpSettings, mcp},
		{"GrokBotUserMcpServerSettings", schemaGrokBotUserMcpServerSettings, fullMcpServerSettingsValues()},
		{"GrokBotUserAutoReviewInstructions", schemaGrokBotUserAutoReviewInstructions, fullAutoReviewInstructionsValues()},
		{"SetGrokBotUserMcpSettingsRequest", schemaSetGrokBotUserMcpSettingsRequest, map[string]any{"settings": mcp}},
		{"SetGrokBotUserMcpSettingsResponse", schemaSetGrokBotUserMcpSettingsResponse, map[string]any{"settings": mcp}},
		{"UpdateGrokBotUserRuntimeSettingsRequest", schemaUpdateGrokBotUserRuntimeSettingsRequest, map[string]any{
			"pinned_agents": fullPinnedAgentsValues(), "sidebar_sections": fullSidebarSectionsValues(),
			"has_seen_onboarding": true,
		}},
		{"GrokBotPinnedAgents", schemaGrokBotPinnedAgents, fullPinnedAgentsValues()},
		{"GrokBotSidebarSections", schemaGrokBotSidebarSections, fullSidebarSectionsValues()},
		{"GrokBotSidebarSection", schemaGrokBotSidebarSection, fullSidebarSectionValues()},
		{"UpdateGrokBotUserRuntimeSettingsResponse", schemaUpdateGrokBotUserRuntimeSettingsResponse, map[string]any{"settings": runtime}},
		{"GrokBotUserRuntimeSettings", schemaGrokBotUserRuntimeSettings, runtime},
		{"SetGrokBotAgentPluginVariablesRequest", schemaSetGrokBotAgentPluginVariablesRequest, map[string]any{
			"agent_id": "agent-1", "plugin_id": int64(42), "variables": variables,
		}},
		{"SetGrokBotAgentPluginVariablesResponse", schemaSetGrokBotAgentPluginVariablesResponse, map[string]any{
			"marketplace": marketplace, "plugins": []any{plugin},
		}},
		{"GrokBotAgentMarketplace", schemaGrokBotAgentMarketplace, marketplace},
		{"GrokBotAgentPlugin", schemaGrokBotAgentPlugin, plugin},
		{"GrokBotAgentPluginSkill", schemaGrokBotAgentPluginSkill, fullPluginSkillValues()},
		{"SetGrokBotAgentPluginsRequest", schemaSetGrokBotAgentPluginsRequest, map[string]any{
			"agent_id": "agent-1", "plugins": []any{fullPluginEntryValues()},
		}},
		{"GrokBotAgentPluginEntry", schemaGrokBotAgentPluginEntry, fullPluginEntryValues()},
		{"GrokBotAgentInlinePlugin", schemaGrokBotAgentInlinePlugin, fullInlinePluginValues()},
		{"GrokBotAgentPluginConfigUpdate", schemaGrokBotAgentPluginConfigUpdate, fullPluginConfigUpdateValues()},
		{"SetGrokBotAgentPluginsResponse", schemaSetGrokBotAgentPluginsResponse, map[string]any{
			"marketplace": marketplace, "plugins": []any{plugin},
		}},
		{"SetGrokBotAgentVisibilityRequest", schemaSetGrokBotAgentVisibilityRequest, map[string]any{
			"agent_id": "agent-1", "visibility": int32(2),
		}},
		{"SetGrokBotAgentVisibilityResponse", schemaSetGrokBotAgentVisibilityResponse, map[string]any{
			"agent": agent, "outcome": int32(1),
		}},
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

func TestW3SettingsRPCs(t *testing.T) {
	mcp := fullUserMcpSettingsValues()
	mcpResp := map[string]any{"settings": mcp}
	mcpRespBytes, err := schemaGetGrokBotUserMcpSettingsResponse.Encode(mcpResp)
	if err != nil {
		t.Fatalf("encode mcp response: %v", err)
	}
	testSettingsRPC(t, "GetGrokBotUserMcpSettings", nil, mcpRespBytes, mcpResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.GetUserMcpSettings(ctx)
		})

	setMcpReq := map[string]any{"settings": mcp}
	setMcpReqBytes, err := schemaSetGrokBotUserMcpSettingsRequest.Encode(setMcpReq)
	if err != nil {
		t.Fatalf("encode set mcp request: %v", err)
	}
	setMcpRespBytes, err := schemaSetGrokBotUserMcpSettingsResponse.Encode(mcpResp)
	if err != nil {
		t.Fatalf("encode set mcp response: %v", err)
	}
	testSettingsRPC(t, "SetGrokBotUserMcpSettings", setMcpReqBytes, setMcpRespBytes, mcpResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SetUserMcpSettings(ctx, setMcpReq)
		})

	updateReqValues := map[string]any{
		"pinned_agents":       fullPinnedAgentsValues(),
		"sidebar_sections":    fullSidebarSectionsValues(),
		"has_seen_onboarding": true,
	}
	updateReq := buildSettingsUpdateRuntimeRequest(updateReqValues)
	runtime := fullUserRuntimeSettingsValues()
	updateResp := map[string]any{"settings": runtime}
	updateRespBytes, err := schemaUpdateGrokBotUserRuntimeSettingsResponse.Encode(updateResp)
	if err != nil {
		t.Fatalf("encode runtime response: %v", err)
	}
	testSettingsRPC(t, "UpdateGrokBotUserRuntimeSettings", updateReq, updateRespBytes, updateResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.UpdateUserRuntimeSettings(ctx, updateReqValues)
		})

	variables := map[string]any{"API_KEY": "value-1", "name": "abc"}
	varsReqValues := map[string]any{"agent_id": "agent-1", "plugin_id": int64(42), "variables": variables}
	varsReq := buildSettingsSetPluginVariablesRequest(varsReqValues)
	pluginsResp := map[string]any{"marketplace": fullMarketplaceValues(), "plugins": []any{fullAgentPluginValues()}}
	varsRespBytes, err := schemaSetGrokBotAgentPluginVariablesResponse.Encode(pluginsResp)
	if err != nil {
		t.Fatalf("encode plugin variables response: %v", err)
	}
	testSettingsRPC(t, "SetGrokBotAgentPluginVariables", varsReq, varsRespBytes, pluginsResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SetAgentPluginVariables(ctx, varsReqValues)
		})

	setPluginsReqValues := map[string]any{"agent_id": "agent-1", "plugins": []any{fullPluginEntryValues()}}
	setPluginsReq := buildSettingsSetPluginsRequest(setPluginsReqValues)
	setPluginsRespBytes, err := schemaSetGrokBotAgentPluginsResponse.Encode(pluginsResp)
	if err != nil {
		t.Fatalf("encode set plugins response: %v", err)
	}
	testSettingsRPC(t, "SetGrokBotAgentPlugins", setPluginsReq, setPluginsRespBytes, pluginsResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SetAgentPlugins(ctx, setPluginsReqValues)
		})

	visibilityReq := wire.AppendStringField(nil, 1, "agent-1")
	visibilityReq = wire.AppendInt64Field(visibilityReq, 2, 2)
	visibilityResp := map[string]any{"agent": fullAgentValues(), "outcome": int32(1)}
	visibilityRespBytes, err := schemaSetGrokBotAgentVisibilityResponse.Encode(visibilityResp)
	if err != nil {
		t.Fatalf("encode visibility response: %v", err)
	}
	testSettingsRPC(t, "SetGrokBotAgentVisibility", visibilityReq, visibilityRespBytes, visibilityResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SetAgentVisibility(ctx, "agent-1", 2)
		})
}

func TestW3SettingsRequiredIDs(t *testing.T) {
	client := &Client{}
	_, err := client.SetAgentVisibility(context.Background(), "  ", 1)
	if err == nil {
		t.Fatal("SetAgentVisibility = nil error, want plain error")
	}
	var rpcErr *connect.RPCError
	if errors.As(err, &rpcErr) {
		t.Fatalf("SetAgentVisibility error = %T, want plain error", err)
	}
}
