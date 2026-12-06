package dashboard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

const (
	sandFixturePeriodStartSec = 1760000000
	sandFixtureNextResetSec   = 1762598400
	sandFixtureTrialExpirySec = 1760179200
)

// buildSandUsageFixture encodes a GetSandUsageStatusResponse containing every
// decoded field, plus an unknown field (99), a skipped nested field 9, a
// skipped nested field 13, and two repeated field-12 entries.
func buildSandUsageFixture() []byte {
	var b []byte
	b = wire.AppendTimestampField(b, 1, wire.Timestamp{Seconds: sandFixturePeriodStartSec})
	b = wire.AppendTimestampField(b, 2, wire.Timestamp{Seconds: sandFixtureNextResetSec})
	b = wire.AppendDoubleField(b, 3, 42.5)
	b = wire.AppendBoolField(b, 4, true)
	b = wire.AppendInt64Field(b, 5, 3)
	b = wire.AppendBoolField(b, 6, true)
	b = wire.AppendBoolField(b, 7, true)
	b = wire.AppendBoolField(b, 8, true)
	b = wire.AppendBytesField(b, 9, []byte{0x08, 0x01}) // upgrade_recommendation: skipped
	b = wire.AppendTimestampField(b, 10, wire.Timestamp{Seconds: sandFixtureTrialExpirySec})
	b = wire.AppendBoolField(b, 11, true)
	b = wire.AppendBytesField(b, 12, []byte{0x12, 0x01, 'a'}) // upgrade_recommendations[0]
	b = wire.AppendBytesField(b, 12, []byte{0x12, 0x01, 'b'}) // upgrade_recommendations[1]
	b = wire.AppendBytesField(b, 13, []byte{0x08, 0x01})      // on_demand_settings: skipped
	b = wire.AppendStringField(b, 14, "super_grok")
	b = wire.AppendStringField(b, 15, "Super Grok")
	b = wire.AppendBoolField(b, 16, true)
	b = wire.AppendStringField(b, 17, "pro")
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestUnmarshalSandUsageStatus(t *testing.T) {
	got, err := unmarshalSandUsageStatus(buildSandUsageFixture())
	if err != nil {
		t.Fatalf("unmarshalSandUsageStatus: %v", err)
	}

	wantStart := time.Unix(sandFixturePeriodStartSec, 0).UTC()
	if got.CurrentPeriodStart == nil || !got.CurrentPeriodStart.Equal(wantStart) {
		t.Fatalf("CurrentPeriodStart = %v, want %v", got.CurrentPeriodStart, wantStart)
	}
	wantReset := time.Unix(sandFixtureNextResetSec, 0).UTC()
	if got.NextResetTimestampUTC == nil || !got.NextResetTimestampUTC.Equal(wantReset) {
		t.Fatalf("NextResetTimestampUTC = %v, want %v", got.NextResetTimestampUTC, wantReset)
	}
	if got.UsagePercent == nil || *got.UsagePercent != 42.5 {
		t.Fatalf("UsagePercent = %v, want 42.5", got.UsagePercent)
	}
	if !got.IncludedLimitZero {
		t.Fatalf("IncludedLimitZero = false, want true")
	}
	if got.AvailableBankedResetCount != 3 {
		t.Fatalf("AvailableBankedResetCount = %d, want 3", got.AvailableBankedResetCount)
	}
	if !got.UsesPooledEnterpriseAllowance {
		t.Fatalf("UsesPooledEnterpriseAllowance = false, want true")
	}
	if !got.HasAvailableUsage {
		t.Fatalf("HasAvailableUsage = false, want true")
	}
	if !got.HasNonZeroIncludedLimit {
		t.Fatalf("HasNonZeroIncludedLimit = false, want true")
	}
	wantExpiry := time.Unix(sandFixtureTrialExpirySec, 0).UTC()
	if got.SandTrialExpiresAt == nil || !got.SandTrialExpiresAt.Equal(wantExpiry) {
		t.Fatalf("SandTrialExpiresAt = %v, want %v", got.SandTrialExpiresAt, wantExpiry)
	}
	if !got.SandTrialCancelable {
		t.Fatalf("SandTrialCancelable = false, want true")
	}
	if got.IncludedUsageSuperGrokPlan != "super_grok" {
		t.Fatalf("IncludedUsageSuperGrokPlan = %q, want %q", got.IncludedUsageSuperGrokPlan, "super_grok")
	}
	if got.GrokPlanLabel != "Super Grok" {
		t.Fatalf("GrokPlanLabel = %q, want %q", got.GrokPlanLabel, "Super Grok")
	}
	if !got.IsTeamSeat {
		t.Fatalf("IsTeamSeat = false, want true")
	}
	if got.CursorPlanName != "pro" {
		t.Fatalf("CursorPlanName = %q, want %q", got.CursorPlanName, "pro")
	}
	if got.UpgradeRecommendationCount != 2 {
		t.Fatalf("UpgradeRecommendationCount = %d, want 2", got.UpgradeRecommendationCount)
	}
}

func TestUnmarshalSandUsageStatusAbsentOptionals(t *testing.T) {
	got, err := unmarshalSandUsageStatus(wire.AppendBoolField(nil, 7, true))
	if err != nil {
		t.Fatalf("unmarshalSandUsageStatus: %v", err)
	}
	if got.CurrentPeriodStart != nil {
		t.Fatalf("CurrentPeriodStart = %v, want nil", got.CurrentPeriodStart)
	}
	if got.NextResetTimestampUTC != nil {
		t.Fatalf("NextResetTimestampUTC = %v, want nil", got.NextResetTimestampUTC)
	}
	if got.UsagePercent != nil {
		t.Fatalf("UsagePercent = %v, want nil", got.UsagePercent)
	}
	if got.SandTrialExpiresAt != nil {
		t.Fatalf("SandTrialExpiresAt = %v, want nil", got.SandTrialExpiresAt)
	}
	if got.UpgradeRecommendationCount != 0 {
		t.Fatalf("UpgradeRecommendationCount = %d, want 0", got.UpgradeRecommendationCount)
	}
	if !got.HasAvailableUsage {
		t.Fatalf("HasAvailableUsage = false, want true")
	}
}

func TestGetSandUsageStatus(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildSandUsageFixture())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	status, err := client.GetSandUsageStatus(context.Background())
	if err != nil {
		t.Fatalf("GetSandUsageStatus: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetSandUsageStatus"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("request body = %x, want empty", gotBody)
	}
	if status.GrokPlanLabel != "Super Grok" || status.CursorPlanName != "pro" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.UpgradeRecommendationCount != 2 {
		t.Fatalf("UpgradeRecommendationCount = %d, want 2", status.UpgradeRecommendationCount)
	}
}

func TestGetSandUsageStatusRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetSandUsageStatus(context.Background())
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	wantRPC := ServiceDashboard + "/GetSandUsageStatus"
	if rpcErr.RPC != wantRPC {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, wantRPC)
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestGetSandUsageStatusTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 1 (bytes) with declared length 16 but only 1 byte present.
		_, _ = w.Write([]byte{0x0a, 0x10, 0x08})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetSandUsageStatus(context.Background())
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	wantRPC := ServiceDashboard + "/GetSandUsageStatus"
	if rpcErr.RPC != wantRPC {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, wantRPC)
	}
	if !strings.Contains(rpcErr.Message, "truncated") {
		t.Fatalf("Message = %q, want truncated-payload detail", rpcErr.Message)
	}
}
