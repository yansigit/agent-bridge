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
