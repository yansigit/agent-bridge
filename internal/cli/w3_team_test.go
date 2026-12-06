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

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func buildCLITeam(name string, id int32, role int32, seats int32, membershipType string, billingStart, balanceCents int64, domains, permissions []string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, name)
	b = wire.AppendInt64Field(b, 2, int64(id))
	b = wire.AppendInt64Field(b, 3, int64(role))
	b = wire.AppendInt64Field(b, 4, int64(seats))
	b = wire.AppendBoolField(b, 5, true)
	b = wire.AppendInt64Field(b, 6, 25)
	b = wire.AppendStringField(b, 10, "active")
	b = wire.AppendStringField(b, 11, "arn:aws:iam::1:role/example")
	b = wire.AppendStringField(b, 15, "external-id-value")
	b = wire.AppendStringField(b, 16, membershipType)
	b = wire.AppendOptionalInt64Field(b, 17, int64(seats+1))
	b = wire.AppendOptionalInt64Field(b, 18, billingStart)
	b = wire.AppendOptionalInt64Field(b, 19, billingStart+1000)
	b = wire.AppendOptionalInt64Field(b, 28, balanceCents)
	for _, d := range domains {
		b = wire.AppendStringField(b, 26, d)
	}
	b = wire.AppendBoolField(b, 27, true)
	b = wire.AppendOptionalInt64Field(b, 34, billingStart+2000)
	for _, p := range permissions {
		b = wire.AppendStringField(b, 35, p)
	}
	b = wire.AppendBoolField(b, 36, true)
	b = wire.AppendStringField(b, 37, strings.ToLower(name))
	b = wire.AppendInt64Field(b, 38, 1)
	return b
}

func buildCLITeamsFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLITeam("Acme", 11, 1, 10, "owner", 1762300400000, 12345, []string{"acme.com", "example.com"}, []string{"admin", "billing"}))
	b = wire.AppendBytesField(b, 1, buildCLITeam("Beta", 22, 2, 5, "member", 1762386800000, 678, []string{"beta.dev"}, []string{"chat"}))
	return b
}

func buildCLIMember(name string, id int32, role int32, email string, removed bool, billing int32, pending int32, managed bool) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, name)
	b = wire.AppendInt64Field(b, 2, int64(id))
	b = wire.AppendInt64Field(b, 3, int64(role))
	b = wire.AppendStringField(b, 4, email)
	b = wire.AppendBoolField(b, 5, removed)
	b = wire.AppendInt64Field(b, 6, int64(billing))
	b = wire.AppendInt64Field(b, 7, int64(pending))
	b = wire.AppendBoolField(b, 8, managed)
	return b
}

func buildCLITeamMembersFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLIMember("Ada", 1, 1, "ada@example.com", false, 1, 2, true))
	b = wire.AppendBytesField(b, 1, buildCLIMember("Bob", 2, 2, "bob@example.com", true, 2, 1, false))
	b = wire.AppendBytesField(b, 1, buildCLIMember("Cleo", 3, 3, "cleo@example.com", false, 1, 2, true))
	b = wire.AppendInt64Field(b, 2, 123)
	b = wire.AppendBoolField(b, 3, true)
	return b
}

func newTeamTestOptions(t *testing.T, srv *httptest.Server, token string, out, errBuf *bytes.Buffer) Options {
	t.Helper()
	st, err := auth.NewStatic(token)
	if err != nil {
		t.Fatalf("auth.NewStatic: %v", err)
	}
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	return Options{
		Client: grokbot.NewClient(rpc),
		Stdout: out,
		Stderr: errBuf,
	}
}

func TestCLITeam(t *testing.T) {
	var lastTeamsBody []byte
	var lastMembersBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + dashboard.ServiceDashboard + "/GetTeams":
			lastTeamsBody = body
			_, _ = w.Write(buildCLITeamsFixture())
		case "/" + dashboard.ServiceDashboard + "/GetTeamMembers":
			lastMembersBody = body
			_, _ = w.Write(buildCLITeamMembersFixture())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	ctx := context.Background()

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "list"}, opts); code != 0 {
		t.Fatalf("team list exited %d: %s", code, errBuf.String())
	}
	if len(lastTeamsBody) != 0 {
		t.Fatalf("team list without --active-only sent body %x, want empty", lastTeamsBody)
	}
	for _, want := range []string{"ID", "NAME", "ROLE", "SEATS", "MEMBERSHIP_TYPE", "11", "Acme", "10", "owner", "22", "Beta", "5", "member"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("team list output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "list", "--active-only"}, opts); code != 0 {
		t.Fatalf("team list --active-only exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x01}; string(lastTeamsBody) != string(want) {
		t.Fatalf("team list --active-only body = %x, want %x", lastTeamsBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "list", "--json"}, opts); code != 0 {
		t.Fatalf("team list --json exited %d: %s", code, errBuf.String())
	}
	var listed map[string]any
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatalf("decode team list json: %v\n%s", err, out.String())
	}
	teams, _ := listed["teams"].([]any)
	if len(teams) != 2 {
		t.Fatalf("teams length = %d, want 2: %s", len(teams), out.String())
	}
	first, _ := teams[0].(map[string]any)
	if first["name"] != "Acme" || first["membership_type"] != "owner" {
		t.Fatalf("unexpected first team: %#v", first)
	}
	if first["id"].(float64) != 11 || first["role"].(float64) != 1 || first["seats"].(float64) != 10 {
		t.Fatalf("unexpected first team numeric fields: %#v", first)
	}
	if first["billing_cycle_start"].(float64) != 1762300400000 {
		t.Fatalf("billing_cycle_start = %v, want 1762300400000", first["billing_cycle_start"])
	}
	if first["customer_balance_cents"].(float64) != 12345 || first["deleted_at_ms"].(float64) != 1762300402000 {
		t.Fatalf("unexpected optional int64 fields: %#v", first)
	}
	domains, _ := first["domain_join_domains"].([]any)
	if len(domains) != 2 || domains[0] != "acme.com" || domains[1] != "example.com" {
		t.Fatalf("domain_join_domains = %#v, want [acme.com example.com]", domains)
	}
	perms, _ := first["granted_permissions"].([]any)
	if len(perms) != 2 || perms[0] != "admin" || perms[1] != "billing" {
		t.Fatalf("granted_permissions = %#v, want [admin billing]", perms)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "members", "7"}, opts); code != 0 {
		t.Fatalf("team members exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x07}; string(lastMembersBody) != string(want) {
		t.Fatalf("team members body = %x, want %x", lastMembersBody, want)
	}
	for _, want := range []string{"ID", "NAME", "EMAIL", "ROLE", "IS_REMOVED", "1", "Ada", "ada@example.com", "2", "Bob", "bob@example.com", "3", "Cleo", "cleo@example.com"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("team members output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"team", "members", "7", "--json"}, opts); code != 0 {
		t.Fatalf("team members --json exited %d: %s", code, errBuf.String())
	}
	var memberRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &memberRes); err != nil {
		t.Fatalf("decode team members json: %v\n%s", err, out.String())
	}
	members, _ := memberRes["team_members"].([]any)
	if len(members) != 3 {
		t.Fatalf("team_members length = %d, want 3: %s", len(members), out.String())
	}
	if memberRes["user_id"].(float64) != 123 || memberRes["is_scim_synced"] != true {
		t.Fatalf("unexpected members response fields: %#v", memberRes)
	}
	second, _ := members[1].(map[string]any)
	if second["name"] != "Bob" || second["email"] != "bob@example.com" || second["is_removed"] != true {
		t.Fatalf("unexpected second member: %#v", second)
	}
	if second["role"].(float64) != 2 || second["billing_tier"].(float64) != 2 || second["pending_billing_tier"].(float64) != 1 {
		t.Fatalf("unexpected second member enum fields: %#v", second)
	}
}

func TestCLITeamUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"team"},
		{"team", "bogus"},
		{"team", "list", "extra"},
		{"team", "members"},
		{"team", "members", "0"},
		{"team", "members", "-3"},
		{"team", "members", "abc"},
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

func TestCLITeamRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	code := Run(context.Background(), []string{"team", "list"}, opts)
	if code != 1 {
		t.Fatalf("team list on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetTeams") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

func TestCLITeamNeverPrintsToken(t *testing.T) {
	const token = "SECRET_TOKEN_SENTINEL"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildCLITeamsFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, token, &out, &errBuf)
	if code := Run(context.Background(), []string{"team", "list", "--json"}, opts); code != 0 {
		t.Fatalf("team list --json exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), token) || strings.Contains(errBuf.String(), token) {
		t.Fatalf("output leaked auth token:\nstdout: %s\nstderr: %s", out.String(), errBuf.String())
	}
}
