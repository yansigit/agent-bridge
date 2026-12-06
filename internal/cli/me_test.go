package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/wire"
)

// buildMeCLIFixture encodes a GetMeResponse with every field set.
func buildMeCLIFixture() []byte {
	var b []byte
	b = wire.AppendOptionalStringField(b, 1, "auth_0123456789")
	b = wire.AppendOptionalInt64Field(b, 2, 77)
	b = wire.AppendOptionalStringField(b, 3, "dev@example.com")
	b = wire.AppendOptionalStringField(b, 4, "Ada")
	b = wire.AppendOptionalStringField(b, 5, "Lovelace")
	b = wire.AppendOptionalStringField(b, 6, "workos_123")
	b = wire.AppendOptionalInt64Field(b, 7, 9)
	b = wire.AppendOptionalStringField(b, 8, "2026-01-02T03:04:05Z")
	b = wire.AppendOptionalBoolField(b, 9, true)
	b = wire.AppendOptionalStringField(b, 10, "Example Team")
	b = wire.AppendOptionalStringField(b, 11, "CUSTOM")
	b = wire.AppendOptionalStringField(b, 12, "US")
	b = wire.AppendOptionalStringField(b, 13, "https://example.com/pic.png")
	b = wire.AppendOptionalBoolField(b, 14, true)
	b = wire.AppendOptionalInt64Field(b, 15, 4242)
	b = wire.AppendOptionalStringField(b, 16, "org_pub_1")
	b = wire.AppendOptionalBoolField(b, 17, true)
	b = wire.AppendOptionalBoolField(b, 18, true)
	b = wire.AppendOptionalStringField(b, 19, "user_pub_42")
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

// meHumanFields splits tabwriter output lines into label -> value pairs.
func meHumanFields(t *testing.T, txt string) map[string]string {
	t.Helper()
	fields := make(map[string]string)
	for _, ln := range strings.Split(txt, "\n") {
		parts := strings.Fields(ln)
		if len(parts) < 2 {
			continue
		}
		if _, dup := fields[parts[0]]; dup {
			t.Fatalf("duplicate label %q in output:\n%s", parts[0], txt)
		}
		fields[parts[0]] = strings.Join(parts[1:], " ")
	}
	return fields
}

func TestCLIMe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/GetMe" {
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("request body = %x, want empty", body)
		}
		_, _ = w.Write(buildMeCLIFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"me"}, opts); code != 0 {
		t.Fatalf("me exited %d: %s", code, errBuf.String())
	}
	got := meHumanFields(t, out.String())
	want := map[string]string{
		"auth_id":            "auth_0123456789",
		"user_id":            "77",
		"email":              "dev@example.com",
		"name":               "Ada Lovelace",
		"team_id":            "9",
		"team_name":          "Example Team",
		"created_at":         "2026-01-02T03:04:05Z",
		"is_enterprise_user": "true",
		"is_team_admin":      "true",
		"public_user_id":     "user_pub_42",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(got), len(want), out.String())
	}
	for label, v := range want {
		if got[label] != v {
			t.Fatalf("%s = %q, want %q\n%s", label, got[label], v, out.String())
		}
	}
}

func TestCLIMeAbsentOptionals(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		b = wire.AppendOptionalStringField(b, 1, "auth_only")
		b = wire.AppendOptionalInt64Field(b, 2, 5)
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"me"}, opts); code != 0 {
		t.Fatalf("me exited %d: %s", code, errBuf.String())
	}
	got := meHumanFields(t, out.String())
	want := map[string]string{
		"auth_id":            "auth_only",
		"user_id":            "5",
		"email":              "-",
		"name":               "-",
		"team_id":            "-",
		"team_name":          "-",
		"created_at":         "-",
		"is_enterprise_user": "-",
		"is_team_admin":      "-",
		"public_user_id":     "-",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(got), len(want), out.String())
	}
	for label, v := range want {
		if got[label] != v {
			t.Fatalf("%s = %q, want %q\n%s", label, got[label], v, out.String())
		}
	}
}

func TestCLIMeJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildMeCLIFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"me", "--json"}, opts); code != 0 {
		t.Fatalf("me --json exited %d: %s", code, errBuf.String())
	}
	var back dashboard.Me
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal me json: %v\n%s", err, out.String())
	}
	if back.AuthID != "auth_0123456789" || back.UserID != 77 {
		t.Fatalf("unexpected scalars: %+v", back)
	}
	if back.Email == nil || *back.Email != "dev@example.com" {
		t.Fatalf("Email = %v, want dev@example.com", back.Email)
	}
	if back.FirstName == nil || *back.FirstName != "Ada" || back.LastName == nil || *back.LastName != "Lovelace" {
		t.Fatalf("unexpected names: %v %v", back.FirstName, back.LastName)
	}
	if back.TeamID == nil || *back.TeamID != 9 {
		t.Fatalf("TeamID = %v, want 9", back.TeamID)
	}
	if back.CreatedAt == nil || *back.CreatedAt != "2026-01-02T03:04:05Z" {
		t.Fatalf("CreatedAt = %v, want 2026-01-02T03:04:05Z", back.CreatedAt)
	}
	if back.IsEnterpriseUser == nil || !*back.IsEnterpriseUser {
		t.Fatalf("IsEnterpriseUser = %v, want true", back.IsEnterpriseUser)
	}
	if back.TeamName == nil || *back.TeamName != "Example Team" {
		t.Fatalf("TeamName = %v, want Example Team", back.TeamName)
	}
	if back.OrganizationID == nil || *back.OrganizationID != 4242 {
		t.Fatalf("OrganizationID = %v, want 4242", back.OrganizationID)
	}
	if back.OrganizationPublicID == nil || *back.OrganizationPublicID != "org_pub_1" {
		t.Fatalf("OrganizationPublicID = %v, want org_pub_1", back.OrganizationPublicID)
	}
	if back.IsTeamAdmin == nil || !*back.IsTeamAdmin {
		t.Fatalf("IsTeamAdmin = %v, want true", back.IsTeamAdmin)
	}
	if back.HasActiveMobileSession == nil || !*back.HasActiveMobileSession {
		t.Fatalf("HasActiveMobileSession = %v, want true", back.HasActiveMobileSession)
	}
	if back.PublicUserID == nil || *back.PublicUserID != "user_pub_42" {
		t.Fatalf("PublicUserID = %v, want user_pub_42", back.PublicUserID)
	}
}

func TestCLIMeFlags(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildMeCLIFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"me", "--team-id", "9", "--mobile"}, opts); code != 0 {
		t.Fatalf("me --team-id 9 --mobile exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x09, 0x18, 0x01}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"me", "--team-id", "0"}, opts); code != 0 {
		t.Fatalf("me --team-id 0 exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x00}; string(gotBody) != string(want) {
		t.Fatalf("--team-id 0 request body = %x, want %x (optional field emitted even when zero)", gotBody, want)
	}
}

func TestCLIMeRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"me"}, opts)
	if code != 1 {
		t.Fatalf("me on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetMe") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

func TestCLIMeWithAccountFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildMeCLIFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)
	opts.AccountsPath = filepath.Join(t.TempDir(), "accounts.json")

	if !isKnownCommand("me") {
		t.Fatal("isKnownCommand(\"me\") = false, want true")
	}

	if code := Run(context.Background(), []string{"--account", "main", "me"}, opts); code != 0 {
		t.Fatalf("--account main me exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "auth_0123456789") {
		t.Fatalf("unexpected me output: %s", out.String())
	}
}
