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
	"time"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

const (
	usageSandPeriodStartSec = 1760000000
	usageSandNextResetSec   = 1762598400
	usageSandTrialExpirySec = 1760179200
)

func buildUsageSandRecommendation(disabled bool, supportingText, kind string) []byte {
	var b []byte
	b = wire.AppendOptionalBoolField(b, 2, disabled)
	b = wire.AppendStringField(b, 3, supportingText)
	b = wire.AppendStringField(b, 4, kind)
	return b
}

func buildUsageSandOnDemandSettings() []byte {
	var b []byte
	b = wire.AppendBoolField(b, 1, true)
	b = wire.AppendBoolField(b, 2, true)
	b = wire.AppendBoolField(b, 3, true)
	b = wire.AppendStringField(b, 4, "https://example.com/on-demand")
	return b
}

func buildUsageSandFixture() []byte {
	var b []byte
	b = wire.AppendTimestampField(b, 1, wire.Timestamp{Seconds: usageSandPeriodStartSec})
	b = wire.AppendTimestampField(b, 2, wire.Timestamp{Seconds: usageSandNextResetSec})
	b = wire.AppendDoubleField(b, 3, 42.5)
	b = wire.AppendBoolField(b, 4, true)
	b = wire.AppendInt64Field(b, 5, 3)
	b = wire.AppendBoolField(b, 6, true)
	b = wire.AppendBoolField(b, 7, true)
	b = wire.AppendBoolField(b, 8, true)
	b = wire.AppendBytesField(b, 9, buildUsageSandRecommendation(true, "Upgrade now", "upgrade"))
	b = wire.AppendTimestampField(b, 10, wire.Timestamp{Seconds: usageSandTrialExpirySec})
	b = wire.AppendBoolField(b, 11, true)
	b = wire.AppendBytesField(b, 12, buildUsageSandRecommendation(true, "Upgrade now", "upgrade"))
	b = wire.AppendBytesField(b, 12, buildUsageSandRecommendation(false, "Switch model", "switch_model"))
	b = wire.AppendBytesField(b, 13, buildUsageSandOnDemandSettings())
	b = wire.AppendStringField(b, 14, "super_grok")
	b = wire.AppendStringField(b, 15, "Super Grok")
	b = wire.AppendBoolField(b, 16, true)
	b = wire.AppendStringField(b, 17, "pro")
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func newUsageTestOptions(t *testing.T, srv *httptest.Server, out, errBuf *bytes.Buffer) Options {
	t.Helper()
	st, err := auth.NewStatic("tok")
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

func TestCLIUsageSand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/GetSandUsageStatus" {
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("request body = %x, want empty", body)
		}
		_, _ = w.Write(buildUsageSandFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "sand"}, opts); code != 0 {
		t.Fatalf("usage sand exited %d: %s", code, errBuf.String())
	}
	txt := out.String()
	resetLocal := time.Unix(usageSandNextResetSec, 0).UTC().Local().Format(time.RFC3339)
	for _, want := range []string{
		"usage_percent: 42.5%",
		"Super Grok",
		"cursor_plan_name: pro",
		"has_available_usage: true",
		"has_non_zero_included_limit: true",
		"available_banked_reset_count: 3",
		"upgrade_recommendations: 2",
		"on_demand_settings: visible=true eligible=true enabled=true",
		"next_reset: " + resetLocal,
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("usage sand output missing %q:\n%s", want, txt)
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "sand", "--json"}, opts); code != 0 {
		t.Fatalf("usage sand --json exited %d: %s", code, errBuf.String())
	}
	var back dashboard.SandUsageStatus
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal usage sand json: %v\n%s", err, out.String())
	}
	if back.UsagePercent == nil || *back.UsagePercent != 42.5 {
		t.Fatalf("UsagePercent = %v, want 42.5", back.UsagePercent)
	}
	if back.CurrentPeriodStart == nil || !back.CurrentPeriodStart.Equal(time.Unix(usageSandPeriodStartSec, 0).UTC()) {
		t.Fatalf("CurrentPeriodStart = %v, want %v", back.CurrentPeriodStart, time.Unix(usageSandPeriodStartSec, 0).UTC())
	}
	if back.NextResetTimestampUTC == nil || !back.NextResetTimestampUTC.Equal(time.Unix(usageSandNextResetSec, 0).UTC()) {
		t.Fatalf("NextResetTimestampUTC = %v, want %v", back.NextResetTimestampUTC, time.Unix(usageSandNextResetSec, 0).UTC())
	}
	if back.SandTrialExpiresAt == nil || !back.SandTrialExpiresAt.Equal(time.Unix(usageSandTrialExpirySec, 0).UTC()) {
		t.Fatalf("SandTrialExpiresAt = %v, want %v", back.SandTrialExpiresAt, time.Unix(usageSandTrialExpirySec, 0).UTC())
	}
	if !back.IncludedLimitZero || back.AvailableBankedResetCount != 3 || !back.UsesPooledEnterpriseAllowance {
		t.Fatalf("unexpected counters: %+v", back)
	}
	if !back.HasAvailableUsage || !back.HasNonZeroIncludedLimit || !back.SandTrialCancelable || !back.IsTeamSeat {
		t.Fatalf("unexpected flags: %+v", back)
	}
	if back.IncludedUsageSuperGrokPlan != "super_grok" || back.GrokPlanLabel != "Super Grok" || back.CursorPlanName != "pro" {
		t.Fatalf("unexpected plan fields: %+v", back)
	}
	if back.UpgradeRecommendation == nil || back.UpgradeRecommendation["kind"] != "upgrade" {
		t.Fatalf("UpgradeRecommendation = %#v", back.UpgradeRecommendation)
	}
	if len(back.UpgradeRecommendations) != 2 {
		t.Fatalf("UpgradeRecommendations = %d, want 2", len(back.UpgradeRecommendations))
	}
	if back.UpgradeRecommendations[0]["disabled"] != true ||
		back.UpgradeRecommendations[0]["supporting_text"] != "Upgrade now" ||
		back.UpgradeRecommendations[0]["kind"] != "upgrade" {
		t.Fatalf("UpgradeRecommendations[0] = %#v", back.UpgradeRecommendations[0])
	}
	if back.UpgradeRecommendations[1]["disabled"] != false ||
		back.UpgradeRecommendations[1]["supporting_text"] != "Switch model" ||
		back.UpgradeRecommendations[1]["kind"] != "switch_model" {
		t.Fatalf("UpgradeRecommendations[1] = %#v", back.UpgradeRecommendations[1])
	}
	if back.OnDemandSettings == nil || back.OnDemandSettings["visible"] != true ||
		back.OnDemandSettings["eligible"] != true || back.OnDemandSettings["enabled"] != true ||
		back.OnDemandSettings["dashboard_url"] != "https://example.com/on-demand" {
		t.Fatalf("OnDemandSettings = %#v", back.OnDemandSettings)
	}
}

func TestCLIUsageSandRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "sand"}, opts)
	if code != 1 {
		t.Fatalf("usage sand on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetSandUsageStatus") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

func TestCLIUsageSubcommandDispatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildUsageSandFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if !isKnownCommand("usage") {
		t.Fatal("isKnownCommand(\"usage\") = false, want true")
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage"}, opts); code != 2 {
		t.Fatalf("usage without subcommand exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "Usage: gbot-go usage <subcommand>") {
		t.Fatalf("stderr missing usage text: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "bogus"}, opts); code != 2 {
		t.Fatalf("usage bogus exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "unknown usage subcommand") {
		t.Fatalf("stderr missing unknown-subcommand note: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "help"}, opts); code != 0 {
		t.Fatalf("usage help exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Subcommands:") || !strings.Contains(out.String(), "sand") {
		t.Fatalf("usage help output unexpected: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"--help"}, opts); code != 0 {
		t.Fatalf("--help exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "usage <subcommand>") {
		t.Fatalf("top-level usage missing usage command line: %s", out.String())
	}
}

func TestCLIUsageSandWithAccountFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildUsageSandFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)
	opts.AccountsPath = filepath.Join(t.TempDir(), "accounts.json")

	if code := Run(context.Background(), []string{"--account", "main", "usage", "sand"}, opts); code != 0 {
		t.Fatalf("usage sand --account main exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "usage_percent: 42.5%") {
		t.Fatalf("unexpected usage sand output: %s", out.String())
	}
}

const (
	usagePlanCycleStartMs = int64(1762300400000)
	usagePlanCycleEndMs   = int64(1764892400000)
)

func buildUsagePlanPlanUsageFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 1234)
	b = wire.AppendInt64Field(b, 2, 900)
	b = wire.AppendInt64Field(b, 3, 50)
	b = wire.AppendInt64Field(b, 4, 216)
	b = wire.AppendInt64Field(b, 5, 1500)
	b = wire.AppendOptionalBoolField(b, 6, true)
	b = wire.AppendStringField(b, 7, "bonus credits applied")
	b = wire.AppendOptionalInt64Field(b, 8, 300)
	b = wire.AppendOptionalInt64Field(b, 9, 434)
	b = wire.AppendOptionalInt64Field(b, 10, 800)
	b = wire.AppendOptionalInt64Field(b, 11, 700)
	b = wire.AppendDoubleField(b, 12, 37.5)
	b = wire.AppendDoubleField(b, 13, 61.9)
	b = wire.AppendDoubleField(b, 14, 82.27)
	return b
}

func buildUsagePlanFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, usagePlanCycleStartMs)
	b = wire.AppendInt64Field(b, 2, usagePlanCycleEndMs)
	b = wire.AppendBytesField(b, 3, buildUsagePlanPlanUsageFixture())
	b = wire.AppendOptionalInt64Field(b, 5, 80)
	b = wire.AppendBoolField(b, 6, true)
	b = wire.AppendStringField(b, 7, "You are approaching your limit")
	b = wire.AppendStringField(b, 13, "grok-4")
	return b
}

func TestCLIUsagePlan(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/GetCurrentPeriodUsage" {
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("request body = %x, want empty", body)
		}
		_, _ = w.Write(buildUsagePlanFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "plan"}, opts); code != 0 {
		t.Fatalf("usage plan exited %d: %s", code, errBuf.String())
	}
	txt := out.String()
	cycleStartLocal := time.UnixMilli(usagePlanCycleStartMs).Local().Format(time.RFC3339)
	cycleEndLocal := time.UnixMilli(usagePlanCycleEndMs).Local().Format(time.RFC3339)
	for _, want := range []string{
		"billing_cycle_start: " + cycleStartLocal,
		"billing_cycle_end: " + cycleEndLocal,
		"total_spend: $12.34",
		"included_spend: $9.00",
		"bonus_spend: $0.50",
		"remaining: $2.16",
		"limit: $15.00",
		"total_percent_used: 82.27%",
		"auto_percent_used: 37.5%",
		"api_percent_used: 61.9%",
		"display_message: You are approaching your limit",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("usage plan output missing %q:\n%s", want, txt)
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "plan", "--json"}, opts); code != 0 {
		t.Fatalf("usage plan --json exited %d: %s", code, errBuf.String())
	}
	var back dashboard.CurrentPeriodUsage
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal usage plan json: %v\n%s", err, out.String())
	}
	if back.BillingCycleStart != usagePlanCycleStartMs || back.BillingCycleEnd != usagePlanCycleEndMs {
		t.Fatalf("unexpected billing cycle: %d/%d", back.BillingCycleStart, back.BillingCycleEnd)
	}
	wantStartTime := time.UnixMilli(usagePlanCycleStartMs).UTC().Format(time.RFC3339)
	if back.BillingCycleStartTime != wantStartTime {
		t.Fatalf("BillingCycleStartTime = %q, want %q", back.BillingCycleStartTime, wantStartTime)
	}
	if back.PlanUsage == nil {
		t.Fatal("PlanUsage = nil after json round-trip")
	}
	if back.PlanUsage.TotalSpend != 1234 || back.PlanUsage.Limit != 1500 || back.PlanUsage.Remaining != 216 {
		t.Fatalf("unexpected plan usage cents: %+v", back.PlanUsage)
	}
	if back.PlanUsage.TotalPercentUsed == nil || *back.PlanUsage.TotalPercentUsed != 82.27 {
		t.Fatalf("TotalPercentUsed = %v, want 82.27", back.PlanUsage.TotalPercentUsed)
	}
	if !back.Enabled || back.DisplayMessage != "You are approaching your limit" {
		t.Fatalf("unexpected flags: %+v", back)
	}
	if len(back.AutoBucketModels) != 1 || back.AutoBucketModels[0] != "grok-4" {
		t.Fatalf("AutoBucketModels = %v, want [grok-4]", back.AutoBucketModels)
	}
}

func TestCLIUsagePlanFlags(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildUsagePlanFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "plan", "--team-id", "7", "--include-pooled"}, opts); code != 0 {
		t.Fatalf("usage plan --team-id 7 --include-pooled exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x07, 0x10, 0x01}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
}

func TestCLIUsagePlanRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "plan"}, opts)
	if code != 1 {
		t.Fatalf("usage plan on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetCurrentPeriodUsage") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

const (
	usageCycleStartMs = int64(1762300400000) // 2026-11-05T05:53:20Z
	usageCycleEndMs   = int64(1764892400000) // 2026-12-05T05:53:20Z
)

func buildUsageCycleFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, usageCycleStartMs)
	b = wire.AppendInt64Field(b, 2, usageCycleEndMs)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestCLIUsageCycle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/GetMonthlyBillingCycle" {
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("request body = %x, want empty", body)
		}
		_, _ = w.Write(buildUsageCycleFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)
	opts.Now = func() time.Time { return time.UnixMilli(usageCycleEndMs).Add(-72 * time.Hour) }

	if code := Run(context.Background(), []string{"usage", "cycle"}, opts); code != 0 {
		t.Fatalf("usage cycle exited %d: %s", code, errBuf.String())
	}
	txt := out.String()
	startLocal := time.UnixMilli(usageCycleStartMs).Local().Format(time.RFC3339)
	endLocal := time.UnixMilli(usageCycleEndMs).Local().Format(time.RFC3339)
	for _, want := range []string{
		"start_time: " + startLocal,
		"end_time: " + endLocal,
		"days_remaining: 3",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("usage cycle output missing %q:\n%s", want, txt)
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "cycle", "--json"}, opts); code != 0 {
		t.Fatalf("usage cycle --json exited %d: %s", code, errBuf.String())
	}
	var back dashboard.MonthlyBillingCycle
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal usage cycle json: %v\n%s", err, out.String())
	}
	if back.StartDateEpochMillis != usageCycleStartMs || back.EndDateEpochMillis != usageCycleEndMs {
		t.Fatalf("unexpected cycle millis: %+v", back)
	}
	if back.StartTime == nil || !back.StartTime.Equal(time.UnixMilli(usageCycleStartMs).UTC()) {
		t.Fatalf("StartTime = %v, want %v", back.StartTime, time.UnixMilli(usageCycleStartMs).UTC())
	}
	if back.EndTime == nil || !back.EndTime.Equal(time.UnixMilli(usageCycleEndMs).UTC()) {
		t.Fatalf("EndTime = %v, want %v", back.EndTime, time.UnixMilli(usageCycleEndMs).UTC())
	}
}

func TestCLIUsageCycleTeamID(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildUsageCycleFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "cycle", "--team-id", "5"}, opts); code != 0 {
		t.Fatalf("usage cycle --team-id 5 exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x05}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
}

func TestCLIUsageCycleRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "cycle"}, opts)
	if code != 1 {
		t.Fatalf("usage cycle on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetMonthlyBillingCycle") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

const (
	usageEventsFromMs = int64(1793858000000) // 2026-11-05T05:53:20Z
	usageEventsToMs   = int64(1796450000000) // 2026-12-05T05:53:20Z
)

// buildUsageEventsAggGrok4 encodes a ModelUsageAggregation with tier and
// request_cost set.
func buildUsageEventsAggGrok4() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "grok-4")
	b = wire.AppendInt64Field(b, 2, 1200)
	b = wire.AppendInt64Field(b, 3, 3400)
	b = wire.AppendInt64Field(b, 4, 500)
	b = wire.AppendInt64Field(b, 5, 800)
	b = wire.AppendDoubleField(b, 6, 1234)
	b = wire.AppendDoubleField(b, 7, 12.34)
	b = wire.AppendOptionalInt64Field(b, 8, 2) // tier
	return b
}

// buildUsageEventsAggAuto encodes a ModelUsageAggregation without the
// optional request_cost and tier fields.
func buildUsageEventsAggAuto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "auto")
	b = wire.AppendInt64Field(b, 2, 300)
	b = wire.AppendInt64Field(b, 3, 600)
	b = wire.AppendDoubleField(b, 6, 50)
	return b
}

// buildUsageEventsFixture encodes a GetAggregatedUsageEventsResponse with two
// aggregations (cheaper one first in wire order) and every total set, plus an
// unknown field (99).
func buildUsageEventsFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildUsageEventsAggAuto())
	b = wire.AppendBytesField(b, 1, buildUsageEventsAggGrok4())
	b = wire.AppendInt64Field(b, 2, 1500)  // total_input_tokens
	b = wire.AppendInt64Field(b, 3, 4000)  // total_output_tokens
	b = wire.AppendInt64Field(b, 4, 500)   // total_cache_write_tokens
	b = wire.AppendInt64Field(b, 5, 800)   // total_cache_read_tokens
	b = wire.AppendDoubleField(b, 6, 1284) // total_cost_cents
	b = wire.AppendDoubleField(b, 7, 42.5) // percent_of_burst_used
	b = wire.AppendDoubleField(b, 8, 12.34)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestCLIUsageEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/GetAggregatedUsageEvents" {
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("request body = %x, want empty", body)
		}
		_, _ = w.Write(buildUsageEventsFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "events"}, opts); code != 0 {
		t.Fatalf("usage events exited %d: %s", code, errBuf.String())
	}
	txt := out.String()
	for _, want := range []string{
		"total_input_tokens: 1500",
		"total_output_tokens: 4000",
		"total_cache_write_tokens: 500",
		"total_cache_read_tokens: 800",
		"total_cost: $12.84",
		"total_request_cost: $12.34",
		"MODEL_INTENT",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("usage events output missing %q:\n%s", want, txt)
		}
	}
	var grokLine, autoLine string
	for _, ln := range strings.Split(txt, "\n") {
		if strings.HasPrefix(ln, "grok-4") {
			grokLine = ln
		}
		if strings.HasPrefix(ln, "auto") {
			autoLine = ln
		}
	}
	if grokLine == "" || autoLine == "" {
		t.Fatalf("missing per-model rows in output:\n%s", txt)
	}
	if strings.Index(txt, "grok-4") > strings.Index(txt, "auto") {
		t.Fatalf("per-model rows not sorted by cost descending:\n%s", txt)
	}
	for _, want := range []string{"1200", "3400", "$12.34"} {
		if !strings.Contains(grokLine, want) {
			t.Fatalf("grok-4 row missing %q: %q", want, grokLine)
		}
	}
	for _, want := range []string{"300", "600", "$0.50"} {
		if !strings.Contains(autoLine, want) {
			t.Fatalf("auto row missing %q: %q", want, autoLine)
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "events", "--json"}, opts); code != 0 {
		t.Fatalf("usage events --json exited %d: %s", code, errBuf.String())
	}
	var back dashboard.AggregatedUsageEvents
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal usage events json: %v\n%s", err, out.String())
	}
	if back.TotalInputTokens != 1500 || back.TotalOutputTokens != 4000 {
		t.Fatalf("unexpected token totals: %+v", back)
	}
	if back.TotalCacheWriteTokens != 500 || back.TotalCacheReadTokens != 800 {
		t.Fatalf("unexpected cache totals: %+v", back)
	}
	if back.TotalCostCents != 1284 || back.PercentOfBurstUsed != 42.5 {
		t.Fatalf("unexpected cost fields: %+v", back)
	}
	if back.TotalRequestCost == nil || *back.TotalRequestCost != 12.34 {
		t.Fatalf("TotalRequestCost = %v, want 12.34", back.TotalRequestCost)
	}
	if len(back.Aggregations) != 2 {
		t.Fatalf("Aggregations = %d entries, want 2", len(back.Aggregations))
	}
	first := back.Aggregations[0]
	if first.ModelIntent != "auto" || first.InputTokens != 300 || first.OutputTokens != 600 {
		t.Fatalf("unexpected first aggregation: %+v", first)
	}
	if first.RequestCost != nil || first.Tier != nil {
		t.Fatalf("unexpected first optional fields: %+v", first)
	}
	second := back.Aggregations[1]
	if second.ModelIntent != "grok-4" || second.InputTokens != 1200 || second.OutputTokens != 3400 {
		t.Fatalf("unexpected second aggregation: %+v", second)
	}
	if second.TotalCents != 1234 {
		t.Fatalf("second TotalCents = %v, want 1234", second.TotalCents)
	}
	if second.RequestCost == nil || *second.RequestCost != 12.34 {
		t.Fatalf("second RequestCost = %v, want 12.34", second.RequestCost)
	}
	if second.Tier == nil || *second.Tier != 2 {
		t.Fatalf("second Tier = %v, want 2", second.Tier)
	}
}

func TestCLIUsageEventsFlags(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildUsageEventsFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "events", "--from", "2026-11-05T05:53:20Z", "--to", "2026-12-05T05:53:20Z"}, opts); code != 0 {
		t.Fatalf("usage events --from/--to exited %d: %s", code, errBuf.String())
	}
	var want []byte
	want = wire.AppendOptionalInt64Field(want, 2, usageEventsFromMs)
	want = wire.AppendOptionalInt64Field(want, 3, usageEventsToMs)
	if string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "events", "--from", "2026-11-05T05:53:20Z"}, opts); code != 0 {
		t.Fatalf("usage events --from only exited %d: %s", code, errBuf.String())
	}
	want = wire.AppendOptionalInt64Field(nil, 2, usageEventsFromMs)
	if string(gotBody) != string(want) {
		t.Fatalf("--from only request body = %x, want %x", gotBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "events", "--to", "2026-12-05T05:53:20Z"}, opts); code != 0 {
		t.Fatalf("usage events --to only exited %d: %s", code, errBuf.String())
	}
	want = wire.AppendOptionalInt64Field(nil, 3, usageEventsToMs)
	if string(gotBody) != string(want) {
		t.Fatalf("--to only request body = %x, want %x", gotBody, want)
	}
}

func TestCLIUsageEventsInvalidFrom(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected RPC call: %s", r.URL.Path)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "events", "--from", "not-a-date"}, opts)
	if code != 2 {
		t.Fatalf("usage events with invalid --from exited %d, want 2", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout for invalid --from, got %q", out.String())
	}
	if !strings.Contains(errBuf.String(), "error: invalid --from") {
		t.Fatalf("stderr missing invalid --from message: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"usage", "events", "--to", "not-a-date"}, opts)
	if code != 2 {
		t.Fatalf("usage events with invalid --to exited %d, want 2", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout for invalid --to, got %q", out.String())
	}
	if !strings.Contains(errBuf.String(), "error: invalid --to") {
		t.Fatalf("stderr missing invalid --to message: %q", errBuf.String())
	}
}

func TestCLIUsageEventsRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "events"}, opts)
	if code != 1 {
		t.Fatalf("usage events on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetAggregatedUsageEvents") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

const (
	usageDailyDay1Ms = int64(1762300400000) // 2026-11-05T05:53:20Z
	usageDailyDay2Ms = usageDailyDay1Ms + 24*60*60*1000
	usageDailyNowMs  = int64(1764986000000) // 2026-12-06T01:53:20Z
)

// buildUsageDailyEntry encodes a DailySpendByCategory message.
func buildUsageDailyEntry(day int64, category string, spendCents int64, tokens int64) []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, day)
	b = wire.AppendStringField(b, 2, category)
	b = wire.AppendInt64Field(b, 3, spendCents)
	b = wire.AppendInt64Field(b, 4, tokens)
	return b
}

// buildUsageDailyFixture encodes a GetDailySpendByCategoryResponse with two
// entries for day 1 and one for day 2, plus categories, an effective limit
// and an unknown field (99).
func buildUsageDailyFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildUsageDailyEntry(usageDailyDay1Ms, "grok-4", 1234, 4500))
	b = wire.AppendBytesField(b, 1, buildUsageDailyEntry(usageDailyDay1Ms, "auto", 50, 900))
	b = wire.AppendBytesField(b, 1, buildUsageDailyEntry(usageDailyDay2Ms, "grok-4", 100, 200))
	b = wire.AppendStringField(b, 2, "grok-4")
	b = wire.AppendStringField(b, 2, "auto")
	b = wire.AppendOptionalInt64Field(b, 3, 1500)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestCLIUsageDaily(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(buildUsageDailyFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)
	opts.Now = func() time.Time { return time.UnixMilli(usageDailyNowMs) }

	if code := Run(context.Background(), []string{"usage", "daily"}, opts); code != 0 {
		t.Fatalf("usage daily exited %d: %s", code, errBuf.String())
	}
	if gotPath != "/"+dashboard.ServiceDashboard+"/GetDailySpendByCategory" {
		t.Fatalf("unexpected RPC path: %s", gotPath)
	}
	txt := out.String()
	date1 := time.UnixMilli(usageDailyDay1Ms).Local().Format("2006-01-02")
	date2 := time.UnixMilli(usageDailyDay2Ms).Local().Format("2006-01-02")
	for _, want := range []string{
		date1 + "  spend: $12.84  tokens: 5400",
		date2 + "  spend: $1.00  tokens: 200",
		"effective_limit: $15.00",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("usage daily output missing %q:\n%s", want, txt)
		}
	}
	if strings.Index(txt, date1) > strings.Index(txt, date2) {
		t.Fatalf("daily rows not sorted ascending by day:\n%s", txt)
	}
}

func TestCLIUsageDailyJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildUsageDailyFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)
	opts.Now = func() time.Time { return time.UnixMilli(usageDailyNowMs) }

	if code := Run(context.Background(), []string{"usage", "daily", "--json"}, opts); code != 0 {
		t.Fatalf("usage daily --json exited %d: %s", code, errBuf.String())
	}
	var back struct {
		DailySpend          []dashboard.DailySpendByCategory `json:"daily_spend"`
		Categories          []string                         `json:"categories"`
		EffectiveLimitCents *int32                           `json:"effective_limit_cents"`
		DayTotals           []dashboard.DayTotal             `json:"day_totals"`
	}
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal usage daily json: %v\n%s", err, out.String())
	}
	if len(back.DailySpend) != 3 {
		t.Fatalf("daily_spend = %d entries, want 3", len(back.DailySpend))
	}
	if back.DailySpend[0].Category != "grok-4" || back.DailySpend[0].SpendCents != 1234 || back.DailySpend[0].TotalTokens != 4500 {
		t.Fatalf("unexpected first entry: %+v", back.DailySpend[0])
	}
	if back.DailySpend[1].Category != "auto" || back.DailySpend[1].SpendCents != 50 {
		t.Fatalf("unexpected second entry: %+v", back.DailySpend[1])
	}
	if len(back.Categories) != 2 || back.Categories[0] != "grok-4" || back.Categories[1] != "auto" {
		t.Fatalf("unexpected categories: %v", back.Categories)
	}
	if back.EffectiveLimitCents == nil || *back.EffectiveLimitCents != 1500 {
		t.Fatalf("EffectiveLimitCents = %v, want 1500", back.EffectiveLimitCents)
	}
	if len(back.DayTotals) != 2 {
		t.Fatalf("day_totals = %d entries, want 2", len(back.DayTotals))
	}
	if back.DayTotals[0].Day != usageDailyDay1Ms || back.DayTotals[0].SpendCents != 1284 || back.DayTotals[0].TotalTokens != 5400 {
		t.Fatalf("unexpected day-1 total: %+v", back.DayTotals[0])
	}
	if back.DayTotals[1].Day != usageDailyDay2Ms || back.DayTotals[1].SpendCents != 100 || back.DayTotals[1].TotalTokens != 200 {
		t.Fatalf("unexpected day-2 total: %+v", back.DayTotals[1])
	}
}

func TestCLIUsageDailyFlags(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildUsageDailyFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)
	opts.Now = func() time.Time { return time.UnixMilli(usageDailyNowMs) }

	if code := Run(context.Background(), []string{
		"usage", "daily",
		"--from", "2026-11-05T05:53:20Z",
		"--to", "2026-12-05T05:53:20Z",
		"--group-by", "usage-type",
		"--spend-type", "included",
		"--team-id", "7",
		"--user-id", "9",
	}, opts); code != 0 {
		t.Fatalf("usage daily flags exited %d: %s", code, errBuf.String())
	}
	var want []byte
	want = wire.AppendOptionalInt64Field(want, 1, 7) // team_id
	want = wire.AppendOptionalInt64Field(want, 2, 9) // user_id
	want = wire.AppendOptionalInt64Field(want, 3, usageEventsFromMs)
	want = wire.AppendOptionalInt64Field(want, 4, usageEventsToMs)
	want = wire.AppendOptionalInt64Field(want, 5, 2) // group_by = USAGE_TYPE
	want = wire.AppendOptionalInt64Field(want, 6, 2) // spend_type = INCLUDED
	if string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "daily", "--group-by", "model", "--spend-type", "on-demand"}, opts); code != 0 {
		t.Fatalf("usage daily model/on-demand exited %d: %s", code, errBuf.String())
	}
	want = wire.AppendOptionalInt64Field(nil, 3, usageDailyNowMs-30*24*60*60*1000)
	want = wire.AppendOptionalInt64Field(want, 4, usageDailyNowMs)
	want = wire.AppendOptionalInt64Field(want, 5, 1) // group_by = MODEL
	want = wire.AppendOptionalInt64Field(want, 6, 1) // spend_type = ON_DEMAND
	if string(gotBody) != string(want) {
		t.Fatalf("model/on-demand request body = %x, want %x", gotBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "daily", "--spend-type", "all"}, opts); code != 0 {
		t.Fatalf("usage daily --spend-type all exited %d: %s", code, errBuf.String())
	}
	want = wire.AppendOptionalInt64Field(nil, 3, usageDailyNowMs-30*24*60*60*1000)
	want = wire.AppendOptionalInt64Field(want, 4, usageDailyNowMs)
	want = wire.AppendOptionalInt64Field(want, 6, 3) // spend_type = ALL
	if string(gotBody) != string(want) {
		t.Fatalf("--spend-type all request body = %x, want %x", gotBody, want)
	}
}

func TestCLIUsageDailyDefaultWindow(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildUsageDailyFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)
	opts.Now = func() time.Time { return time.UnixMilli(usageDailyNowMs) }

	if code := Run(context.Background(), []string{"usage", "daily"}, opts); code != 0 {
		t.Fatalf("usage daily exited %d: %s", code, errBuf.String())
	}
	want := wire.AppendOptionalInt64Field(nil, 3, usageDailyNowMs-30*24*60*60*1000)
	want = wire.AppendOptionalInt64Field(want, 4, usageDailyNowMs)
	if string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
}

func TestCLIUsageDailyInvalidFlags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected RPC call: %s", r.URL.Path)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "daily", "--group-by", "bogus"}, opts)
	if code != 2 {
		t.Fatalf("usage daily with invalid --group-by exited %d, want 2", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout for invalid --group-by, got %q", out.String())
	}
	if !strings.Contains(errBuf.String(), "error: invalid --group-by") {
		t.Fatalf("stderr missing invalid --group-by message: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"usage", "daily", "--spend-type", "bogus"}, opts)
	if code != 2 {
		t.Fatalf("usage daily with invalid --spend-type exited %d, want 2", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout for invalid --spend-type, got %q", out.String())
	}
	if !strings.Contains(errBuf.String(), "error: invalid --spend-type") {
		t.Fatalf("stderr missing invalid --spend-type message: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"usage", "daily", "--from", "not-a-date"}, opts)
	if code != 2 {
		t.Fatalf("usage daily with invalid --from exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "error: invalid --from") {
		t.Fatalf("stderr missing invalid --from message: %q", errBuf.String())
	}
}

func TestCLIUsageDailyRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "daily"}, opts)
	if code != 1 {
		t.Fatalf("usage daily on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetDailySpendByCategory") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}

const (
	usageLimitLimit         = int32(500)
	usageLimitPerUser       = int32(100)
	usageLimitMonthly       = int32(50)
	usageLimitPromoCents    = int32(2500)
	usageLimitPromoDays     = int32(30)
	usageLimitBudgetDollars = int32(75)
)

// buildUsageLimitFixture encodes a GetHardLimitResponse with every field
// number 1-12 set, plus an unknown field (99).
func buildUsageLimitFixture() []byte {
	var b []byte
	b = wire.AppendOptionalInt64Field(b, 1, int64(usageLimitLimit))
	b = wire.AppendBoolField(b, 2, true)
	b = wire.AppendOptionalInt64Field(b, 3, int64(usageLimitPerUser))
	b = wire.AppendOptionalInt64Field(b, 4, int64(usageLimitMonthly))
	b = wire.AppendBoolField(b, 5, true)
	b = wire.AppendBoolField(b, 6, true)
	b = wire.AppendBoolField(b, 7, true)
	b = wire.AppendOptionalInt64Field(b, 8, int64(usageLimitPromoCents))
	b = wire.AppendOptionalInt64Field(b, 9, int64(usageLimitPromoDays))
	b = wire.AppendBoolField(b, 10, true)
	b = wire.AppendOptionalInt64Field(b, 11, int64(usageLimitBudgetDollars))
	b = wire.AppendOptionalBoolField(b, 12, true)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

// buildUsageLimitNoPerUserFixture encodes a GetHardLimitResponse without the
// optional per-user limit fields.
func buildUsageLimitNoPerUserFixture() []byte {
	var b []byte
	b = wire.AppendOptionalInt64Field(b, 1, int64(usageLimitLimit))
	b = wire.AppendOptionalInt64Field(b, 4, int64(usageLimitMonthly))
	return b
}

func TestCLIUsageLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/GetHardLimit" {
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if len(body) != 0 {
			t.Fatalf("request body = %x, want empty", body)
		}
		_, _ = w.Write(buildUsageLimitFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "limit"}, opts); code != 0 {
		t.Fatalf("usage limit exited %d: %s", code, errBuf.String())
	}
	txt := out.String()
	for _, want := range []string{
		"hard_limit: $500",
		"hard_limit_per_user: $100",
		"per_user_monthly_limit_dollars: 50",
		"no_usage_based_allowed: true",
		"is_dynamic_team_limit: true",
		"on_demand_spend_disabled_by_organization: true",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("usage limit output missing %q:\n%s", want, txt)
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"usage", "limit", "--json"}, opts); code != 0 {
		t.Fatalf("usage limit --json exited %d: %s", code, errBuf.String())
	}
	var back dashboard.HardLimit
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal usage limit json: %v\n%s", err, out.String())
	}
	if back.HardLimit != usageLimitLimit || back.PerUserMonthlyLimitDollars != usageLimitMonthly {
		t.Fatalf("unexpected scalars: %+v", back)
	}
	if !back.NoUsageBasedAllowed || !back.IsDynamicTeamLimit || !back.OnDemandSpendDisabledByOrganization {
		t.Fatalf("unexpected flags: %+v", back)
	}
	if !back.HasPendingSetupOnboardingCreditClaim || !back.IsSetupPromoActive {
		t.Fatalf("unexpected promo flags: %+v", back)
	}
	if back.HardLimitPerUser == nil || *back.HardLimitPerUser != usageLimitPerUser {
		t.Fatalf("HardLimitPerUser = %v, want %d", back.HardLimitPerUser, usageLimitPerUser)
	}
	if back.SetupPromoAmountCents == nil || *back.SetupPromoAmountCents != usageLimitPromoCents {
		t.Fatalf("SetupPromoAmountCents = %v, want %d", back.SetupPromoAmountCents, usageLimitPromoCents)
	}
	if back.SetupPromoCreditValidityDays == nil || *back.SetupPromoCreditValidityDays != usageLimitPromoDays {
		t.Fatalf("SetupPromoCreditValidityDays = %v, want %d", back.SetupPromoCreditValidityDays, usageLimitPromoDays)
	}
	if back.PerUserFirstPartyModelsAdditionalBudgetDollars == nil || *back.PerUserFirstPartyModelsAdditionalBudgetDollars != usageLimitBudgetDollars {
		t.Fatalf("PerUserFirstPartyModelsAdditionalBudgetDollars = %v, want %d", back.PerUserFirstPartyModelsAdditionalBudgetDollars, usageLimitBudgetDollars)
	}
	if back.PerUserFirstPartyModelsAdditionalBudgetUnlimited == nil || !*back.PerUserFirstPartyModelsAdditionalBudgetUnlimited {
		t.Fatalf("PerUserFirstPartyModelsAdditionalBudgetUnlimited = %v, want true", back.PerUserFirstPartyModelsAdditionalBudgetUnlimited)
	}
}

func TestCLIUsageLimitNoPerUser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildUsageLimitNoPerUserFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "limit"}, opts); code != 0 {
		t.Fatalf("usage limit exited %d: %s", code, errBuf.String())
	}
	txt := out.String()
	for _, want := range []string{
		"hard_limit: $500",
		"hard_limit_per_user: n/a",
		"per_user_monthly_limit_dollars: 50",
		"no_usage_based_allowed: false",
		"is_dynamic_team_limit: false",
		"on_demand_spend_disabled_by_organization: false",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("usage limit output missing %q:\n%s", want, txt)
		}
	}
}

func TestCLIUsageLimitTeamID(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildUsageLimitFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	if code := Run(context.Background(), []string{"usage", "limit", "--team-id", "5"}, opts); code != 0 {
		t.Fatalf("usage limit --team-id 5 exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x05}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
}

func TestCLIUsageLimitRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newUsageTestOptions(t, srv, &out, &errBuf)

	code := Run(context.Background(), []string{"usage", "limit"}, opts)
	if code != 1 {
		t.Fatalf("usage limit on RPC error exited %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no stdout on RPC error, got %q", out.String())
	}
	errStr := errBuf.String()
	if !strings.HasPrefix(errStr, "error: ") {
		t.Fatalf("stderr should start with \"error: \": %q", errStr)
	}
	if !strings.Contains(errStr, "aiserver.v1.DashboardService/GetHardLimit") {
		t.Fatalf("stderr missing RPC name: %q", errStr)
	}
}
