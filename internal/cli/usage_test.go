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
	b = wire.AppendTimestampField(b, 10, wire.Timestamp{Seconds: usageSandTrialExpirySec})
	b = wire.AppendBoolField(b, 11, true)
	b = wire.AppendBytesField(b, 12, []byte{0x12, 0x01, 'a'})
	b = wire.AppendBytesField(b, 12, []byte{0x12, 0x01, 'b'})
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
	if back.UpgradeRecommendationCount != 2 {
		t.Fatalf("UpgradeRecommendationCount = %d, want 2", back.UpgradeRecommendationCount)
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
