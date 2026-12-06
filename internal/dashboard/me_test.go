package dashboard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

const (
	meFixtureTeamID   = int32(9)
	meFixtureOrgID    = int64(4242)
	meFixtureAuthID   = "auth_0123456789"
	meFixtureEmail    = "dev@example.com"
	meFixtureTeamName = "Example Team"
)

// buildMeFixture encodes a GetMeResponse with every field number 1-19 set,
// plus an unknown field (99).
func buildMeFixture() []byte {
	var b []byte
	b = wire.AppendOptionalStringField(b, 1, meFixtureAuthID)
	b = wire.AppendOptionalInt64Field(b, 2, 77)
	b = wire.AppendOptionalStringField(b, 3, meFixtureEmail)
	b = wire.AppendOptionalStringField(b, 4, "Ada")
	b = wire.AppendOptionalStringField(b, 5, "Lovelace")
	b = wire.AppendOptionalStringField(b, 6, "workos_123")
	b = wire.AppendOptionalInt64Field(b, 7, int64(meFixtureTeamID))
	b = wire.AppendOptionalStringField(b, 8, "2026-01-02T03:04:05Z")
	b = wire.AppendOptionalBoolField(b, 9, true)
	b = wire.AppendOptionalStringField(b, 10, meFixtureTeamName)
	b = wire.AppendOptionalStringField(b, 11, "CUSTOM")
	b = wire.AppendOptionalStringField(b, 12, "US")
	b = wire.AppendOptionalStringField(b, 13, "https://example.com/pic.png")
	b = wire.AppendOptionalBoolField(b, 14, true)
	b = wire.AppendOptionalInt64Field(b, 15, meFixtureOrgID)
	b = wire.AppendOptionalStringField(b, 16, "org_pub_1")
	b = wire.AppendOptionalBoolField(b, 17, true)
	b = wire.AppendOptionalBoolField(b, 18, true)
	b = wire.AppendOptionalStringField(b, 19, "user_pub_42")
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestMeRequestMarshal(t *testing.T) {
	if got := (MeRequest{}).MarshalProto(); len(got) != 0 {
		t.Fatalf("nil request = %x, want empty", got)
	}

	teamID := int32(9)
	mobile := true
	got := MeRequest{TeamID: &teamID, IncludeMobileAppStatus: &mobile}.MarshalProto()
	if want := []byte{0x08, 0x09, 0x18, 0x01}; string(got) != string(want) {
		t.Fatalf("team 9 + mobile = %x, want %x", got, want)
	}

	hostname := "grok.example.com"
	got = MeRequest{SourceSiteHostname: &hostname}.MarshalProto()
	want := wire.AppendOptionalStringField(nil, 2, hostname)
	if string(got) != string(want) {
		t.Fatalf("hostname request = %x, want %x", got, want)
	}

	// An optional bool present with value false is still emitted.
	mobileOff := false
	got = MeRequest{IncludeMobileAppStatus: &mobileOff}.MarshalProto()
	if want := []byte{0x18, 0x00}; string(got) != string(want) {
		t.Fatalf("mobile false = %x, want %x", got, want)
	}
}

func TestUnmarshalMe(t *testing.T) {
	got, err := unmarshalMe(buildMeFixture())
	if err != nil {
		t.Fatalf("unmarshalMe: %v", err)
	}
	if got.AuthID != meFixtureAuthID {
		t.Fatalf("AuthID = %q, want %q", got.AuthID, meFixtureAuthID)
	}
	if got.UserID != 77 {
		t.Fatalf("UserID = %d, want 77", got.UserID)
	}
	if got.Email == nil || *got.Email != meFixtureEmail {
		t.Fatalf("Email = %v, want %q", got.Email, meFixtureEmail)
	}
	if got.FirstName == nil || *got.FirstName != "Ada" {
		t.Fatalf("FirstName = %v, want %q", got.FirstName, "Ada")
	}
	if got.LastName == nil || *got.LastName != "Lovelace" {
		t.Fatalf("LastName = %v, want %q", got.LastName, "Lovelace")
	}
	if got.WorkosID == nil || *got.WorkosID != "workos_123" {
		t.Fatalf("WorkosID = %v, want %q", got.WorkosID, "workos_123")
	}
	if got.TeamID == nil || *got.TeamID != meFixtureTeamID {
		t.Fatalf("TeamID = %v, want %d", got.TeamID, meFixtureTeamID)
	}
	if got.CreatedAt == nil || *got.CreatedAt != "2026-01-02T03:04:05Z" {
		t.Fatalf("CreatedAt = %v, want 2026-01-02T03:04:05Z", got.CreatedAt)
	}
	if got.IsEnterpriseUser == nil || !*got.IsEnterpriseUser {
		t.Fatalf("IsEnterpriseUser = %v, want true", got.IsEnterpriseUser)
	}
	if got.TeamName == nil || *got.TeamName != meFixtureTeamName {
		t.Fatalf("TeamName = %v, want %q", got.TeamName, meFixtureTeamName)
	}
	if got.EmailDomainType == nil || *got.EmailDomainType != "CUSTOM" {
		t.Fatalf("EmailDomainType = %v, want CUSTOM", got.EmailDomainType)
	}
	if got.Country == nil || *got.Country != "US" {
		t.Fatalf("Country = %v, want US", got.Country)
	}
	if got.ProfilePictureURL == nil || *got.ProfilePictureURL != "https://example.com/pic.png" {
		t.Fatalf("ProfilePictureURL = %v, want https://example.com/pic.png", got.ProfilePictureURL)
	}
	if got.CursorReviewOnboardingUseCursorGithubApp == nil || !*got.CursorReviewOnboardingUseCursorGithubApp {
		t.Fatalf("CursorReviewOnboardingUseCursorGithubApp = %v, want true", got.CursorReviewOnboardingUseCursorGithubApp)
	}
	if got.OrganizationID == nil || *got.OrganizationID != meFixtureOrgID {
		t.Fatalf("OrganizationID = %v, want %d", got.OrganizationID, meFixtureOrgID)
	}
	if got.OrganizationPublicID == nil || *got.OrganizationPublicID != "org_pub_1" {
		t.Fatalf("OrganizationPublicID = %v, want org_pub_1", got.OrganizationPublicID)
	}
	if got.IsTeamAdmin == nil || !*got.IsTeamAdmin {
		t.Fatalf("IsTeamAdmin = %v, want true", got.IsTeamAdmin)
	}
	if got.HasActiveMobileSession == nil || !*got.HasActiveMobileSession {
		t.Fatalf("HasActiveMobileSession = %v, want true", got.HasActiveMobileSession)
	}
	if got.PublicUserID == nil || *got.PublicUserID != "user_pub_42" {
		t.Fatalf("PublicUserID = %v, want user_pub_42", got.PublicUserID)
	}
}

func TestUnmarshalMeAbsentOptionals(t *testing.T) {
	// Only the non-optional fields present.
	var b []byte
	b = wire.AppendOptionalStringField(b, 1, "auth_only")
	b = wire.AppendOptionalInt64Field(b, 2, 5)
	got, err := unmarshalMe(b)
	if err != nil {
		t.Fatalf("unmarshalMe: %v", err)
	}
	if got.AuthID != "auth_only" || got.UserID != 5 {
		t.Fatalf("unexpected scalars: %+v", got)
	}
	if got.Email != nil {
		t.Fatalf("Email = %v, want nil", *got.Email)
	}
	if got.FirstName != nil {
		t.Fatalf("FirstName = %v, want nil", *got.FirstName)
	}
	if got.LastName != nil {
		t.Fatalf("LastName = %v, want nil", *got.LastName)
	}
	if got.WorkosID != nil {
		t.Fatalf("WorkosID = %v, want nil", *got.WorkosID)
	}
	if got.TeamID != nil {
		t.Fatalf("TeamID = %v, want nil", *got.TeamID)
	}
	if got.CreatedAt != nil {
		t.Fatalf("CreatedAt = %v, want nil", *got.CreatedAt)
	}
	if got.IsEnterpriseUser != nil {
		t.Fatalf("IsEnterpriseUser = %v, want nil", *got.IsEnterpriseUser)
	}
	if got.TeamName != nil {
		t.Fatalf("TeamName = %v, want nil", *got.TeamName)
	}
	if got.EmailDomainType != nil {
		t.Fatalf("EmailDomainType = %v, want nil", *got.EmailDomainType)
	}
	if got.Country != nil {
		t.Fatalf("Country = %v, want nil", *got.Country)
	}
	if got.ProfilePictureURL != nil {
		t.Fatalf("ProfilePictureURL = %v, want nil", *got.ProfilePictureURL)
	}
	if got.CursorReviewOnboardingUseCursorGithubApp != nil {
		t.Fatalf("CursorReviewOnboardingUseCursorGithubApp = %v, want nil", *got.CursorReviewOnboardingUseCursorGithubApp)
	}
	if got.OrganizationID != nil {
		t.Fatalf("OrganizationID = %v, want nil", *got.OrganizationID)
	}
	if got.OrganizationPublicID != nil {
		t.Fatalf("OrganizationPublicID = %v, want nil", *got.OrganizationPublicID)
	}
	if got.IsTeamAdmin != nil {
		t.Fatalf("IsTeamAdmin = %v, want nil", *got.IsTeamAdmin)
	}
	if got.HasActiveMobileSession != nil {
		t.Fatalf("HasActiveMobileSession = %v, want nil", *got.HasActiveMobileSession)
	}
	if got.PublicUserID != nil {
		t.Fatalf("PublicUserID = %v, want nil", *got.PublicUserID)
	}

	// An optional bool present with value false is still distinct from absent.
	got, err = unmarshalMe(wire.AppendOptionalBoolField(nil, 17, false))
	if err != nil {
		t.Fatalf("unmarshalMe(optional false): %v", err)
	}
	if got.IsTeamAdmin == nil || *got.IsTeamAdmin {
		t.Fatalf("IsTeamAdmin = %v, want non-nil false", got.IsTeamAdmin)
	}
}

func TestGetMe(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildMeFixture())
	}))
	defer srv.Close()

	teamID := int32(9)
	client := newTestClient(srv)
	me, err := client.GetMe(context.Background(), MeRequest{TeamID: &teamID})
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetMe"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if want := []byte{0x08, 0x09}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
	if me.AuthID != meFixtureAuthID || me.TeamID == nil || *me.TeamID != meFixtureTeamID {
		t.Fatalf("unexpected me: %+v", me)
	}
}

func TestGetMeRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetMe(context.Background(), MeRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetMe" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetMe")
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestGetMeTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 7 (team_id varint) with only the tag byte present:
		// the varint value itself is truncated.
		_, _ = w.Write([]byte{0x38})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetMe(context.Background(), MeRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetMe" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetMe")
	}
	if !strings.Contains(rpcErr.Message, "truncated") {
		t.Fatalf("Message = %q, want truncated-payload detail", rpcErr.Message)
	}
}
