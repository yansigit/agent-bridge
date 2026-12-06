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
	planFixtureCycleStartMs = int64(1762300400000) // 2026-11-05T05:53:20Z
	planFixtureCycleEndMs   = int64(1764892400000) // 2026-12-05T05:53:20Z
)

// buildPlanUsageFixture encodes a GetCurrentPeriodUsageResponse.PlanUsage with
// every field set, plus an unknown field (99).
func buildPlanUsageFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 1234)        // total_spend
	b = wire.AppendInt64Field(b, 2, 900)         // included_spend
	b = wire.AppendInt64Field(b, 3, 50)          // bonus_spend
	b = wire.AppendInt64Field(b, 4, 216)         // remaining
	b = wire.AppendInt64Field(b, 5, 1500)        // limit
	b = wire.AppendOptionalBoolField(b, 6, true) // remaining_bonus
	b = wire.AppendStringField(b, 7, "bonus credits applied")
	b = wire.AppendOptionalInt64Field(b, 8, 300)  // auto_spend
	b = wire.AppendOptionalInt64Field(b, 9, 434)  // api_spend
	b = wire.AppendOptionalInt64Field(b, 10, 800) // auto_limit
	b = wire.AppendOptionalInt64Field(b, 11, 700) // api_limit
	b = wire.AppendDoubleField(b, 12, 37.5)       // auto_percent_used
	b = wire.AppendDoubleField(b, 13, 61.9)       // api_percent_used
	b = wire.AppendDoubleField(b, 14, 82.27)      // total_percent_used
	b = wire.AppendUint64Field(b, 99, 1)          // unknown field: safely ignored
	return b
}

// buildSpendLimitFixture encodes a
// GetCurrentPeriodUsageResponse.SpendLimitUsage with every field set.
func buildSpendLimitFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 1234) // total_spend
	b = wire.AppendOptionalInt64Field(b, 2, 500)
	b = wire.AppendOptionalInt64Field(b, 3, 200)
	b = wire.AppendOptionalInt64Field(b, 4, 300)
	b = wire.AppendOptionalInt64Field(b, 5, 1000)
	b = wire.AppendInt64Field(b, 6, 234) // individual_used
	b = wire.AppendInt64Field(b, 7, 766) // individual_remaining
	b = wire.AppendStringField(b, 8, "individual")
	b = wire.AppendOptionalInt64Field(b, 9, 1500)
	b = wire.AppendOptionalInt64Field(b, 10, 1234)
	b = wire.AppendOptionalInt64Field(b, 11, 266)
	return b
}

func buildFreeBestOfNFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 2) // trials_used
	b = wire.AppendInt64Field(b, 2, 3) // trials_remaining
	return b
}

// buildPlanUsageResponseFixture encodes a GetCurrentPeriodUsageResponse with
// every decoded field set, plus an unknown field (99) and a skipped field 9.
func buildPlanUsageResponseFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, planFixtureCycleStartMs)
	b = wire.AppendInt64Field(b, 2, planFixtureCycleEndMs)
	b = wire.AppendBytesField(b, 3, buildPlanUsageFixture())
	b = wire.AppendBytesField(b, 4, buildSpendLimitFixture())
	b = wire.AppendOptionalInt64Field(b, 5, 80) // display_threshold
	b = wire.AppendBoolField(b, 6, true)        // enabled
	b = wire.AppendStringField(b, 7, "You are approaching your limit")
	b = wire.AppendBytesField(b, 8, buildFreeBestOfNFixture())
	b = wire.AppendBytesField(b, 9, []byte{0x08, 0x01}) // skipped field 9
	b = wire.AppendStringField(b, 11, "Auto model selected")
	b = wire.AppendStringField(b, 12, "Named model selected")
	b = wire.AppendStringField(b, 13, "grok-4")
	b = wire.AppendStringField(b, 13, "grok-4-fast")
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestCurrentPeriodUsageRequestMarshal(t *testing.T) {
	if got := (CurrentPeriodUsageRequest{}).MarshalProto(); len(got) != 0 {
		t.Fatalf("nil/nil request = %x, want empty", got)
	}

	teamID := int32(7)
	pooled := false
	got := CurrentPeriodUsageRequest{TeamID: &teamID, IncludePooledUsage: &pooled}.MarshalProto()
	if want := []byte{0x08, 0x07, 0x10, 0x00}; string(got) != string(want) {
		t.Fatalf("team 7 + pooled false = %x, want %x", got, want)
	}

	zeroTeam := int32(0)
	got = CurrentPeriodUsageRequest{TeamID: &zeroTeam}.MarshalProto()
	if want := []byte{0x08, 0x00}; string(got) != string(want) {
		t.Fatalf("team 0 = %x, want %x (optional field emitted even when zero)", got, want)
	}

	pooledTrue := true
	got = CurrentPeriodUsageRequest{IncludePooledUsage: &pooledTrue}.MarshalProto()
	if want := []byte{0x10, 0x01}; string(got) != string(want) {
		t.Fatalf("pooled true only = %x, want %x", got, want)
	}
}

func TestUnmarshalCurrentPeriodUsage(t *testing.T) {
	got, err := unmarshalCurrentPeriodUsage(buildPlanUsageResponseFixture())
	if err != nil {
		t.Fatalf("unmarshalCurrentPeriodUsage: %v", err)
	}

	if got.BillingCycleStart != planFixtureCycleStartMs {
		t.Fatalf("BillingCycleStart = %d, want %d", got.BillingCycleStart, planFixtureCycleStartMs)
	}
	if got.BillingCycleEnd != planFixtureCycleEndMs {
		t.Fatalf("BillingCycleEnd = %d, want %d", got.BillingCycleEnd, planFixtureCycleEndMs)
	}
	wantStartTime := time.UnixMilli(planFixtureCycleStartMs).UTC().Format(time.RFC3339)
	if got.BillingCycleStartTime != wantStartTime {
		t.Fatalf("BillingCycleStartTime = %q, want %q", got.BillingCycleStartTime, wantStartTime)
	}
	wantEndTime := time.UnixMilli(planFixtureCycleEndMs).UTC().Format(time.RFC3339)
	if got.BillingCycleEndTime != wantEndTime {
		t.Fatalf("BillingCycleEndTime = %q, want %q", got.BillingCycleEndTime, wantEndTime)
	}

	pu := got.PlanUsage
	if pu == nil {
		t.Fatal("PlanUsage = nil, want decoded nested message")
	}
	if pu.TotalSpend != 1234 || pu.IncludedSpend != 900 || pu.BonusSpend != 50 || pu.Remaining != 216 || pu.Limit != 1500 {
		t.Fatalf("unexpected PlanUsage amounts: %+v", pu)
	}
	if pu.RemainingBonus == nil || !*pu.RemainingBonus {
		t.Fatalf("RemainingBonus = %v, want true", pu.RemainingBonus)
	}
	if pu.BonusTooltip == nil || *pu.BonusTooltip != "bonus credits applied" {
		t.Fatalf("BonusTooltip = %v, want %q", pu.BonusTooltip, "bonus credits applied")
	}
	if pu.AutoSpend == nil || *pu.AutoSpend != 300 {
		t.Fatalf("AutoSpend = %v, want 300", pu.AutoSpend)
	}
	if pu.APISpend == nil || *pu.APISpend != 434 {
		t.Fatalf("APISpend = %v, want 434", pu.APISpend)
	}
	if pu.AutoLimit == nil || *pu.AutoLimit != 800 {
		t.Fatalf("AutoLimit = %v, want 800", pu.AutoLimit)
	}
	if pu.APILimit == nil || *pu.APILimit != 700 {
		t.Fatalf("APILimit = %v, want 700", pu.APILimit)
	}
	if pu.AutoPercentUsed == nil || *pu.AutoPercentUsed != 37.5 {
		t.Fatalf("AutoPercentUsed = %v, want 37.5", pu.AutoPercentUsed)
	}
	if pu.APIPercentUsed == nil || *pu.APIPercentUsed != 61.9 {
		t.Fatalf("APIPercentUsed = %v, want 61.9", pu.APIPercentUsed)
	}
	if pu.TotalPercentUsed == nil || *pu.TotalPercentUsed != 82.27 {
		t.Fatalf("TotalPercentUsed = %v, want 82.27", pu.TotalPercentUsed)
	}

	su := got.SpendLimitUsage
	if su == nil {
		t.Fatal("SpendLimitUsage = nil, want decoded nested message")
	}
	if su.TotalSpend != 1234 || su.IndividualUsed != 234 || su.IndividualRemaining != 766 {
		t.Fatalf("unexpected SpendLimitUsage amounts: %+v", su)
	}
	if su.LimitType != "individual" {
		t.Fatalf("LimitType = %q, want %q", su.LimitType, "individual")
	}
	for _, tc := range []struct {
		name string
		got  *int32
		want int32
	}{
		{"PooledLimit", su.PooledLimit, 500},
		{"PooledUsed", su.PooledUsed, 200},
		{"PooledRemaining", su.PooledRemaining, 300},
		{"IndividualLimit", su.IndividualLimit, 1000},
		{"OverallLimit", su.OverallLimit, 1500},
		{"OverallUsed", su.OverallUsed, 1234},
		{"OverallRemaining", su.OverallRemaining, 266},
	} {
		if tc.got == nil || *tc.got != tc.want {
			t.Fatalf("%s = %v, want %d", tc.name, tc.got, tc.want)
		}
	}

	if got.DisplayThreshold == nil || *got.DisplayThreshold != 80 {
		t.Fatalf("DisplayThreshold = %v, want 80", got.DisplayThreshold)
	}
	if !got.Enabled {
		t.Fatal("Enabled = false, want true")
	}
	if got.DisplayMessage != "You are approaching your limit" {
		t.Fatalf("DisplayMessage = %q, want %q", got.DisplayMessage, "You are approaching your limit")
	}

	pr := got.FreeBestOfNPromotion
	if pr == nil {
		t.Fatal("FreeBestOfNPromotion = nil, want decoded nested message")
	}
	if pr.TrialsUsed != 2 || pr.TrialsRemaining != 3 {
		t.Fatalf("unexpected FreeBestOfNPromotion: %+v", pr)
	}

	if got.AutoModelSelectedDisplayMessage == nil || *got.AutoModelSelectedDisplayMessage != "Auto model selected" {
		t.Fatalf("AutoModelSelectedDisplayMessage = %v, want %q", got.AutoModelSelectedDisplayMessage, "Auto model selected")
	}
	if got.NamedModelSelectedDisplayMessage == nil || *got.NamedModelSelectedDisplayMessage != "Named model selected" {
		t.Fatalf("NamedModelSelectedDisplayMessage = %v, want %q", got.NamedModelSelectedDisplayMessage, "Named model selected")
	}
	if len(got.AutoBucketModels) != 2 || got.AutoBucketModels[0] != "grok-4" || got.AutoBucketModels[1] != "grok-4-fast" {
		t.Fatalf("AutoBucketModels = %v, want [grok-4 grok-4-fast]", got.AutoBucketModels)
	}
}

func TestUnmarshalCurrentPeriodUsageAbsentOptionals(t *testing.T) {
	got, err := unmarshalCurrentPeriodUsage(wire.AppendBoolField(nil, 6, true))
	if err != nil {
		t.Fatalf("unmarshalCurrentPeriodUsage: %v", err)
	}
	if got.BillingCycleStartTime != "" || got.BillingCycleEndTime != "" {
		t.Fatalf("convenience times = %q/%q, want empty for zero ms", got.BillingCycleStartTime, got.BillingCycleEndTime)
	}
	if got.PlanUsage != nil {
		t.Fatalf("PlanUsage = %v, want nil", got.PlanUsage)
	}
	if got.SpendLimitUsage != nil {
		t.Fatalf("SpendLimitUsage = %v, want nil", got.SpendLimitUsage)
	}
	if got.DisplayThreshold != nil {
		t.Fatalf("DisplayThreshold = %v, want nil", got.DisplayThreshold)
	}
	if got.FreeBestOfNPromotion != nil {
		t.Fatalf("FreeBestOfNPromotion = %v, want nil", got.FreeBestOfNPromotion)
	}
	if got.AutoModelSelectedDisplayMessage != nil {
		t.Fatalf("AutoModelSelectedDisplayMessage = %v, want nil", got.AutoModelSelectedDisplayMessage)
	}
	if got.NamedModelSelectedDisplayMessage != nil {
		t.Fatalf("NamedModelSelectedDisplayMessage = %v, want nil", got.NamedModelSelectedDisplayMessage)
	}
	if len(got.AutoBucketModels) != 0 {
		t.Fatalf("AutoBucketModels = %v, want empty", got.AutoBucketModels)
	}
	if !got.Enabled {
		t.Fatal("Enabled = false, want true")
	}
}

func TestGetCurrentPeriodUsage(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildPlanUsageResponseFixture())
	}))
	defer srv.Close()

	teamID := int32(7)
	client := newTestClient(srv)
	usage, err := client.GetCurrentPeriodUsage(context.Background(), CurrentPeriodUsageRequest{TeamID: &teamID})
	if err != nil {
		t.Fatalf("GetCurrentPeriodUsage: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetCurrentPeriodUsage"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if want := []byte{0x08, 0x07}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
	if usage.PlanUsage == nil || usage.PlanUsage.TotalSpend != 1234 {
		t.Fatalf("unexpected usage: %+v", usage)
	}
	if usage.BillingCycleStart != planFixtureCycleStartMs || usage.BillingCycleEnd != planFixtureCycleEndMs {
		t.Fatalf("unexpected billing cycle: %+v", usage)
	}
	if !usage.Enabled || usage.DisplayMessage == "" {
		t.Fatalf("unexpected flags: %+v", usage)
	}
}

func TestGetCurrentPeriodUsageRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetCurrentPeriodUsage(context.Background(), CurrentPeriodUsageRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != ServiceDashboard+"/GetCurrentPeriodUsage" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, ServiceDashboard+"/GetCurrentPeriodUsage")
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestGetCurrentPeriodUsageTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 3 (plan_usage bytes) with declared length 1 but the nested
		// message itself is truncated: a lone tag byte with no varint value.
		_, _ = w.Write([]byte{0x1a, 0x01, 0x08})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetCurrentPeriodUsage(context.Background(), CurrentPeriodUsageRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != ServiceDashboard+"/GetCurrentPeriodUsage" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, ServiceDashboard+"/GetCurrentPeriodUsage")
	}
	if !strings.Contains(rpcErr.Message, "truncated") {
		t.Fatalf("Message = %q, want truncated-payload detail", rpcErr.Message)
	}
}
