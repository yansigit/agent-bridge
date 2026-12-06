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

const (
	teamAFixtureBillingStart   = int64(1762300400000)
	teamAFixtureBalanceCents   = int64(12345)
	teamAFixtureDeletedAtMs    = int64(1764892400000)
	teamBFixtureBillingStart   = int64(1762386800000)
	teamBFixtureBalanceCents   = int64(678)
	teamBFixtureDeletedAtMs    = int64(1764978800000)
	teamMembersFixtureUserID   = int32(123)
	teamMembersFixtureSCIMSync = true
)

func boolPtr(v bool) *bool { return &v }

func vString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func vStrings(m map[string]any, key string) []string {
	raw, _ := m[key].([]any)
	out := make([]string, 0, len(raw))
	for _, e := range raw {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func vInt32(m map[string]any, key string) int32 {
	v, _ := m[key].(int32)
	return v
}

func vInt64(m map[string]any, key string) int64 {
	v, _ := m[key].(int64)
	return v
}

func vBool(m map[string]any, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func fullTeamValues() map[string]any {
	return map[string]any{
		"name":                               "Acme",
		"id":                                 int32(11),
		"role":                               int32(1),
		"seats":                              int32(10),
		"has_billing":                        true,
		"request_quota_per_seat":             int32(42),
		"privacy_mode_forced":                true,
		"allow_sso":                          true,
		"admin_only_usage_pricing":           true,
		"subscription_status":                "active",
		"bedrock_iam_role":                   "arn:aws:iam::1:role/acme",
		"verified":                           true,
		"is_enterprise":                      true,
		"privacy_mode_migration_opted_out":   true,
		"bedrock_external_id":                "ext-acme",
		"membership_type":                    "owner",
		"purchased_seats":                    int32(12),
		"billing_cycle_start":                teamAFixtureBillingStart,
		"billing_cycle_end":                  teamAFixtureBillingStart + 1000,
		"pricing_strategy":                   "tiered",
		"total_committed_dollars":            int32(500),
		"data_sharing_discount_eligible":     true,
		"dashboard_analytics_requires_admin": true,
		"individual_spend_limits_blocked":    true,
		"allow_domain_join":                  true,
		"domain_join_domains":                []any{"acme.com", "example.com"},
		"sso_enabled":                        true,
		"customer_balance_cents":             teamAFixtureBalanceCents,
		"scim_require_user_directory":        true,
		"self_serve_tiered_pricing_enabled":  true,
		"new_member_usage_promo_eligible":    true,
		"deleted_at_ms":                      teamAFixtureDeletedAtMs,
		"granted_permissions":                []any{"admin", "billing"},
		"is_direct_member":                   true,
		"team_slug":                          "acme",
		"private_inference_enablement":       int32(1),
	}
}

func betaTeamValues() map[string]any {
	v := fullTeamValues()
	v["name"] = "Beta"
	v["id"] = int32(22)
	v["role"] = int32(2)
	v["seats"] = int32(5)
	v["membership_type"] = "member"
	v["purchased_seats"] = int32(6)
	v["billing_cycle_start"] = teamBFixtureBillingStart
	v["billing_cycle_end"] = teamBFixtureBillingStart + 2000
	v["customer_balance_cents"] = teamBFixtureBalanceCents
	v["deleted_at_ms"] = teamBFixtureDeletedAtMs
	v["domain_join_domains"] = []any{"beta.dev"}
	v["granted_permissions"] = []any{"chat"}
	v["team_slug"] = "beta"
	return v
}

func fullMemberValues(name string, id int32, role int32, email string, billing int32, pending int32) map[string]any {
	return map[string]any{
		"name":                 name,
		"id":                   id,
		"role":                 role,
		"email":                email,
		"is_removed":           true,
		"billing_tier":         billing,
		"pending_billing_tier": pending,
		"role_is_managed":      true,
	}
}

func memberValues() []map[string]any {
	return []map[string]any{
		fullMemberValues("Ada", int32(1), int32(1), "ada@example.com", int32(1), int32(2)),
		fullMemberValues("Bob", int32(2), int32(2), "bob@example.com", int32(2), int32(1)),
		fullMemberValues("Cleo", int32(3), int32(3), "cleo@example.com", int32(1), int32(2)),
	}
}

// buildTeamMessage encodes a Team using explicit field numbers (independent of
// the schema table) so the fixture validates the schema.
func buildTeamMessage(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, vString(v, "name"))
	b = wire.AppendInt64Field(b, 2, int64(vInt32(v, "id")))
	b = wire.AppendInt64Field(b, 3, int64(vInt32(v, "role")))
	b = wire.AppendInt64Field(b, 4, int64(vInt32(v, "seats")))
	b = wire.AppendBoolField(b, 5, vBool(v, "has_billing"))
	b = wire.AppendInt64Field(b, 6, int64(vInt32(v, "request_quota_per_seat")))
	b = wire.AppendBoolField(b, 7, vBool(v, "privacy_mode_forced"))
	b = wire.AppendBoolField(b, 8, vBool(v, "allow_sso"))
	b = wire.AppendBoolField(b, 9, vBool(v, "admin_only_usage_pricing"))
	b = wire.AppendStringField(b, 10, vString(v, "subscription_status"))
	b = wire.AppendStringField(b, 11, vString(v, "bedrock_iam_role"))
	b = wire.AppendBoolField(b, 12, vBool(v, "verified"))
	b = wire.AppendBoolField(b, 13, vBool(v, "is_enterprise"))
	b = wire.AppendBoolField(b, 14, vBool(v, "privacy_mode_migration_opted_out"))
	b = wire.AppendStringField(b, 15, vString(v, "bedrock_external_id"))
	b = wire.AppendStringField(b, 16, vString(v, "membership_type"))
	b = wire.AppendOptionalInt64Field(b, 17, int64(vInt32(v, "purchased_seats")))
	b = wire.AppendOptionalInt64Field(b, 18, vInt64(v, "billing_cycle_start"))
	b = wire.AppendOptionalInt64Field(b, 19, vInt64(v, "billing_cycle_end"))
	b = wire.AppendOptionalStringField(b, 20, vString(v, "pricing_strategy"))
	b = wire.AppendOptionalInt64Field(b, 21, int64(vInt32(v, "total_committed_dollars")))
	b = wire.AppendBoolField(b, 22, vBool(v, "data_sharing_discount_eligible"))
	b = wire.AppendBoolField(b, 23, vBool(v, "dashboard_analytics_requires_admin"))
	b = wire.AppendBoolField(b, 24, vBool(v, "individual_spend_limits_blocked"))
	b = wire.AppendBoolField(b, 25, vBool(v, "allow_domain_join"))
	for _, d := range vStrings(v, "domain_join_domains") {
		b = wire.AppendStringField(b, 26, d)
	}
	b = wire.AppendBoolField(b, 27, vBool(v, "sso_enabled"))
	b = wire.AppendOptionalInt64Field(b, 28, vInt64(v, "customer_balance_cents"))
	b = wire.AppendBoolField(b, 29, vBool(v, "scim_require_user_directory"))
	b = wire.AppendBoolField(b, 30, vBool(v, "self_serve_tiered_pricing_enabled"))
	b = wire.AppendBoolField(b, 31, vBool(v, "new_member_usage_promo_eligible"))
	b = wire.AppendOptionalInt64Field(b, 34, vInt64(v, "deleted_at_ms"))
	for _, p := range vStrings(v, "granted_permissions") {
		b = wire.AppendStringField(b, 35, p)
	}
	b = wire.AppendBoolField(b, 36, vBool(v, "is_direct_member"))
	b = wire.AppendStringField(b, 37, vString(v, "team_slug"))
	b = wire.AppendInt64Field(b, 38, int64(vInt32(v, "private_inference_enablement")))
	return b
}

func buildMemberMessage(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, vString(v, "name"))
	b = wire.AppendInt64Field(b, 2, int64(vInt32(v, "id")))
	b = wire.AppendInt64Field(b, 3, int64(vInt32(v, "role")))
	b = wire.AppendStringField(b, 4, vString(v, "email"))
	b = wire.AppendBoolField(b, 5, vBool(v, "is_removed"))
	b = wire.AppendInt64Field(b, 6, int64(vInt32(v, "billing_tier")))
	b = wire.AppendInt64Field(b, 7, int64(vInt32(v, "pending_billing_tier")))
	b = wire.AppendBoolField(b, 8, vBool(v, "role_is_managed"))
	return b
}

func buildGetTeamsResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildTeamMessage(fullTeamValues()))
	b = wire.AppendBytesField(b, 1, buildTeamMessage(betaTeamValues()))
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func buildGetTeamMembersResponse() []byte {
	var b []byte
	for _, m := range memberValues() {
		b = wire.AppendBytesField(b, 1, buildMemberMessage(m))
	}
	b = wire.AppendInt64Field(b, 2, int64(teamMembersFixtureUserID))
	b = wire.AppendBoolField(b, 3, teamMembersFixtureSCIMSync)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestSchemaRoundTrips(t *testing.T) {
	team := fullTeamValues()
	member := fullMemberValues("Ada", int32(1), int32(1), "ada@example.com", int32(1), int32(2))
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"GetTeamsRequest", schemaGetTeamsRequest, map[string]any{"active_only": true}},
		{"GetTeamsResponse", schemaGetTeamsResponse, map[string]any{"teams": []any{fullTeamValues(), betaTeamValues()}}},
		{"Team", schemaTeam, team},
		{"GetTeamMembersRequest", schemaGetTeamMembersRequest, map[string]any{"team_id": int32(7)}},
		{"GetTeamMembersResponse", schemaGetTeamMembersResponse, map[string]any{
			"team_members":   []any{fullMemberValues("Ada", int32(1), int32(1), "ada@example.com", int32(1), int32(2))},
			"user_id":        int32(9),
			"is_scim_synced": true,
		}},
		{"TeamMember", schemaTeamMember, member},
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

func TestGetTeamsRequestEncoding(t *testing.T) {
	cases := []struct {
		name string
		arg  *bool
		want []byte
	}{
		{"nil", nil, nil},
		{"true", boolPtr(true), []byte{0x08, 0x01}},
		{"false", boolPtr(false), []byte{0x08, 0x00}},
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
			if _, err := client.GetTeams(context.Background(), tc.arg); err != nil {
				t.Fatalf("GetTeams: %v", err)
			}
			if wantPath := "/" + ServiceDashboard + "/GetTeams"; gotPath != wantPath {
				t.Fatalf("request path = %q, want %q", gotPath, wantPath)
			}
			if string(gotBody) != string(tc.want) {
				t.Fatalf("request body = %x, want %x", gotBody, tc.want)
			}
		})
	}
}

func TestGetTeams(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(buildGetTeamsResponse())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetTeams(context.Background(), boolPtr(true))
	if err != nil {
		t.Fatalf("GetTeams: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetTeams"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	want := map[string]any{"teams": []any{fullTeamValues(), betaTeamValues()}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetTeamsTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 1 (teams, length-delimited) tag with no length byte.
		_, _ = w.Write([]byte{0x0a})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetTeams(context.Background(), nil)
	assertRPCError(t, err, "GetTeams")
	if !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("error = %q, want truncated-payload detail", err.Error())
	}
}

func TestGetTeamsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetTeams(context.Background(), nil)
	assertRPCError(t, err, "GetTeams")
}

func TestGetTeamMembersRequestEncoding(t *testing.T) {
	cases := []struct {
		teamID int32
		want   []byte
	}{
		{7, []byte{0x08, 0x07}},
		{300, []byte{0x08, 0xac, 0x02}},
	}
	for _, tc := range cases {
		var gotBody []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var err error
			gotBody, err = io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read request body: %v", err)
			}
			_, _ = w.Write(nil)
		}))
		client := newTestClient(srv)
		if _, err := client.GetTeamMembers(context.Background(), tc.teamID); err != nil {
			t.Fatalf("GetTeamMembers(%d): %v", tc.teamID, err)
		}
		if string(gotBody) != string(tc.want) {
			t.Fatalf("team %d request body = %x, want %x", tc.teamID, gotBody, tc.want)
		}
		srv.Close()
	}
}

func TestGetTeamMembers(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(buildGetTeamMembersResponse())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetTeamMembers(context.Background(), 7)
	if err != nil {
		t.Fatalf("GetTeamMembers: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetTeamMembers"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	want := map[string]any{
		"team_members": []any{
			fullMemberValues("Ada", int32(1), int32(1), "ada@example.com", int32(1), int32(2)),
			fullMemberValues("Bob", int32(2), int32(2), "bob@example.com", int32(2), int32(1)),
			fullMemberValues("Cleo", int32(3), int32(3), "cleo@example.com", int32(1), int32(2)),
		},
		"user_id":        teamMembersFixtureUserID,
		"is_scim_synced": teamMembersFixtureSCIMSync,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetTeamMembersInvalidID(t *testing.T) {
	client := &Client{}
	for _, id := range []int32{0, -1} {
		_, err := client.GetTeamMembers(context.Background(), id)
		if err == nil {
			t.Fatalf("GetTeamMembers(%d) = nil error, want plain error", id)
		}
		var rpcErr *connect.RPCError
		if errors.As(err, &rpcErr) {
			t.Fatalf("GetTeamMembers(%d) error = %T, want plain error", id, err)
		}
	}
}

func TestGetTeamMembersTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte{0x0a})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetTeamMembers(context.Background(), 7)
	assertRPCError(t, err, "GetTeamMembers")
	if !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("error = %q, want truncated-payload detail", err.Error())
	}
}

func TestGetTeamMembersHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetTeamMembers(context.Background(), 7)
	assertRPCError(t, err, "GetTeamMembers")
}

func assertRPCError(t *testing.T, err error, method string) {
	t.Helper()
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	want := "aiserver.v1.DashboardService/" + method
	if rpcErr.RPC != want {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, want)
	}
}
