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

func marketplacePluginsRequestValues() map[string]any {
	return map[string]any{
		"search":                      "foo",
		"tags":                        []any{"a", "b"},
		"page_size":                   int32(25),
		"page_token":                  "tok",
		"marketplace_id":              int64(14),
		"publisher_id":                int64(12),
		"skip_team_admin_filter":      true,
		"exclude_cloud_agent_plugins": true,
	}
}

func marketplacePluginsResponseValues() map[string]any {
	return map[string]any{
		"plugins":         []any{pluginValues()},
		"next_page_token": "next",
		"has_more":        true,
	}
}

func marketplacesResponseValues() map[string]any {
	return map[string]any{
		"marketplaces": []any{pluginMarketplaceValues()},
	}
}

func managedSkillValues() map[string]any {
	return map[string]any{
		"id":                       "skill-1",
		"description":              "skill description",
		"content":                  "skill content",
		"disable_model_invocation": true,
		"environments":             []any{"prod"},
		"disabled_environments":    []any{"dev"},
		"enabled":                  true,
		"custom_mode":              []byte("custom-mode"),
		"resources":                map[string]any{"K": "V"},
	}
}

func managedSkillsResponseValues() map[string]any {
	return map[string]any{
		"skills": []any{managedSkillValues()},
	}
}

func teamPluginPopularityRequestValues() map[string]any {
	return map[string]any{
		"team_id":     int32(7),
		"use_replica": true,
	}
}

func teamPluginPopularityResponseValues() map[string]any {
	return map[string]any{
		"counts": []any{
			map[string]any{
				"plugin_id":            int64(11),
				"member_install_count": int32(3),
			},
		},
	}
}

func TestPluginMarketplaceSchemasRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"ListMarketplacePluginsRequest", schemaListMarketplacePluginsRequest, marketplacePluginsRequestValues()},
		{"ListMarketplacePluginsResponse", schemaListMarketplacePluginsResponse, marketplacePluginsResponseValues()},
		{"ListMarketplacesRequest", schemaListMarketplacesRequest, map[string]any{}},
		{"ListMarketplacesResponse", schemaListMarketplacesResponse, marketplacesResponseValues()},
		{"GetManagedSkillsRequest", schemaGetManagedSkillsRequest, map[string]any{}},
		{"GetManagedSkillsResponse", schemaGetManagedSkillsResponse, managedSkillsResponseValues()},
		{"ManagedSkill", schemaManagedSkill, managedSkillValues()},
		{"GetTeamPluginPopularityRequest", schemaGetTeamPluginPopularityRequest, teamPluginPopularityRequestValues()},
		{"GetTeamPluginPopularityResponse", schemaGetTeamPluginPopularityResponse, teamPluginPopularityResponseValues()},
		{"TeamPluginPopularityCount", schemaTeamPluginPopularityCount, map[string]any{
			"plugin_id":            int64(11),
			"member_install_count": int32(3),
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

func TestListMarketplacePlugins(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaListMarketplacePluginsResponse.Encode(marketplacePluginsResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.ListMarketplacePlugins(context.Background(), marketplacePluginsRequestValues())
	if err != nil {
		t.Fatalf("ListMarketplacePlugins: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/ListMarketplacePlugins"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a03666f6f12016112016218192203746f6b280e300c38014001"
	if hex := hexString(gotBody); hex != wantHex {
		t.Fatalf("request body = %s, want %s", hex, wantHex)
	}
	if want := marketplacePluginsResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestListMarketplaces(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaListMarketplacesResponse.Encode(marketplacesResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.ListMarketplaces(context.Background(), map[string]any{})
	if err != nil {
		t.Fatalf("ListMarketplaces: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/ListMarketplaces"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("request body = %x, want empty", gotBody)
	}
	if want := marketplacesResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetManagedSkills(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaGetManagedSkillsResponse.Encode(managedSkillsResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetManagedSkills(context.Background(), map[string]any{})
	if err != nil {
		t.Fatalf("GetManagedSkills: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetManagedSkills"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("request body = %x, want empty", gotBody)
	}
	if want := managedSkillsResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetTeamPluginPopularity(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaGetTeamPluginPopularityResponse.Encode(teamPluginPopularityResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetTeamPluginPopularity(context.Background(), teamPluginPopularityRequestValues())
	if err != nil {
		t.Fatalf("GetTeamPluginPopularity: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetTeamPluginPopularity"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "08071001"
	if hex := hexString(gotBody); hex != wantHex {
		t.Fatalf("request body = %s, want %s", hex, wantHex)
	}
	if want := teamPluginPopularityResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestPluginMarketplaceRPCsTruncated(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"ListMarketplacePlugins", func(c *Client) error {
			_, err := c.ListMarketplacePlugins(context.Background(), map[string]any{})
			return err
		}},
		{"ListMarketplaces", func(c *Client) error {
			_, err := c.ListMarketplaces(context.Background(), map[string]any{})
			return err
		}},
		{"GetManagedSkills", func(c *Client) error {
			_, err := c.GetManagedSkills(context.Background(), map[string]any{})
			return err
		}},
		{"GetTeamPluginPopularity", func(c *Client) error {
			_, err := c.GetTeamPluginPopularity(context.Background(), map[string]any{})
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte{0x0a, 0x05, 0x01})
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

func TestPluginMarketplaceRPCsHTTPError(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"ListMarketplacePlugins", func(c *Client) error {
			_, err := c.ListMarketplacePlugins(context.Background(), map[string]any{})
			return err
		}},
		{"ListMarketplaces", func(c *Client) error {
			_, err := c.ListMarketplaces(context.Background(), map[string]any{})
			return err
		}},
		{"GetManagedSkills", func(c *Client) error {
			_, err := c.GetManagedSkills(context.Background(), map[string]any{})
			return err
		}},
		{"GetTeamPluginPopularity", func(c *Client) error {
			_, err := c.GetTeamPluginPopularity(context.Background(), map[string]any{})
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
