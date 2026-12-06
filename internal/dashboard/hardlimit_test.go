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
	hardLimitFixtureLimit         = int32(500)
	hardLimitFixturePerUser       = int32(100)
	hardLimitFixtureMonthly       = int32(50)
	hardLimitFixturePromoCents    = int32(2500)
	hardLimitFixturePromoDays     = int32(30)
	hardLimitFixtureBudgetDollars = int32(75)
)

// buildHardLimitFixture encodes a GetHardLimitResponse with every field
// number 1-12 set, plus an unknown field (99).
func buildHardLimitFixture() []byte {
	var b []byte
	b = wire.AppendOptionalInt64Field(b, 1, int64(hardLimitFixtureLimit))
	b = wire.AppendBoolField(b, 2, true)
	b = wire.AppendOptionalInt64Field(b, 3, int64(hardLimitFixturePerUser))
	b = wire.AppendOptionalInt64Field(b, 4, int64(hardLimitFixtureMonthly))
	b = wire.AppendBoolField(b, 5, true)
	b = wire.AppendBoolField(b, 6, true)
	b = wire.AppendBoolField(b, 7, true)
	b = wire.AppendOptionalInt64Field(b, 8, int64(hardLimitFixturePromoCents))
	b = wire.AppendOptionalInt64Field(b, 9, int64(hardLimitFixturePromoDays))
	b = wire.AppendBoolField(b, 10, true)
	b = wire.AppendOptionalInt64Field(b, 11, int64(hardLimitFixtureBudgetDollars))
	b = wire.AppendOptionalBoolField(b, 12, true)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestHardLimitRequestMarshal(t *testing.T) {
	if got := (HardLimitRequest{}).MarshalProto(); len(got) != 0 {
		t.Fatalf("nil request = %x, want empty", got)
	}

	teamID := int32(5)
	got := HardLimitRequest{TeamID: &teamID}.MarshalProto()
	if want := []byte{0x08, 0x05}; string(got) != string(want) {
		t.Fatalf("team 5 = %x, want %x", got, want)
	}

	zeroTeam := int32(0)
	got = HardLimitRequest{TeamID: &zeroTeam}.MarshalProto()
	if want := []byte{0x08, 0x00}; string(got) != string(want) {
		t.Fatalf("team 0 = %x, want %x (optional field emitted even when zero)", got, want)
	}
}

func TestUnmarshalHardLimit(t *testing.T) {
	got, err := unmarshalHardLimit(buildHardLimitFixture())
	if err != nil {
		t.Fatalf("unmarshalHardLimit: %v", err)
	}
	if got.HardLimit != hardLimitFixtureLimit {
		t.Fatalf("HardLimit = %d, want %d", got.HardLimit, hardLimitFixtureLimit)
	}
	if !got.NoUsageBasedAllowed {
		t.Fatalf("NoUsageBasedAllowed = false, want true")
	}
	if got.HardLimitPerUser == nil || *got.HardLimitPerUser != hardLimitFixturePerUser {
		t.Fatalf("HardLimitPerUser = %v, want %d", got.HardLimitPerUser, hardLimitFixturePerUser)
	}
	if got.PerUserMonthlyLimitDollars != hardLimitFixtureMonthly {
		t.Fatalf("PerUserMonthlyLimitDollars = %d, want %d", got.PerUserMonthlyLimitDollars, hardLimitFixtureMonthly)
	}
	if !got.IsDynamicTeamLimit || !got.HasPendingSetupOnboardingCreditClaim || !got.IsSetupPromoActive {
		t.Fatalf("unexpected flags: %+v", got)
	}
	if !got.OnDemandSpendDisabledByOrganization {
		t.Fatalf("OnDemandSpendDisabledByOrganization = false, want true")
	}
	if got.SetupPromoAmountCents == nil || *got.SetupPromoAmountCents != hardLimitFixturePromoCents {
		t.Fatalf("SetupPromoAmountCents = %v, want %d", got.SetupPromoAmountCents, hardLimitFixturePromoCents)
	}
	if got.SetupPromoCreditValidityDays == nil || *got.SetupPromoCreditValidityDays != hardLimitFixturePromoDays {
		t.Fatalf("SetupPromoCreditValidityDays = %v, want %d", got.SetupPromoCreditValidityDays, hardLimitFixturePromoDays)
	}
	if got.PerUserFirstPartyModelsAdditionalBudgetDollars == nil || *got.PerUserFirstPartyModelsAdditionalBudgetDollars != hardLimitFixtureBudgetDollars {
		t.Fatalf("PerUserFirstPartyModelsAdditionalBudgetDollars = %v, want %d", got.PerUserFirstPartyModelsAdditionalBudgetDollars, hardLimitFixtureBudgetDollars)
	}
	if got.PerUserFirstPartyModelsAdditionalBudgetUnlimited == nil || !*got.PerUserFirstPartyModelsAdditionalBudgetUnlimited {
		t.Fatalf("PerUserFirstPartyModelsAdditionalBudgetUnlimited = %v, want true", got.PerUserFirstPartyModelsAdditionalBudgetUnlimited)
	}
}

func TestUnmarshalHardLimitAbsentOptionals(t *testing.T) {
	// Only non-optional scalar fields present.
	var b []byte
	b = wire.AppendOptionalInt64Field(b, 1, 300)
	b = wire.AppendBoolField(b, 2, true)
	b = wire.AppendOptionalInt64Field(b, 4, 20)
	b = wire.AppendBoolField(b, 10, true)
	got, err := unmarshalHardLimit(b)
	if err != nil {
		t.Fatalf("unmarshalHardLimit: %v", err)
	}
	if got.HardLimit != 300 || got.PerUserMonthlyLimitDollars != 20 {
		t.Fatalf("unexpected scalars: %+v", got)
	}
	if !got.NoUsageBasedAllowed || !got.OnDemandSpendDisabledByOrganization {
		t.Fatalf("unexpected flags: %+v", got)
	}
	if got.HardLimitPerUser != nil {
		t.Fatalf("HardLimitPerUser = %v, want nil", *got.HardLimitPerUser)
	}
	if got.SetupPromoAmountCents != nil {
		t.Fatalf("SetupPromoAmountCents = %v, want nil", *got.SetupPromoAmountCents)
	}
	if got.SetupPromoCreditValidityDays != nil {
		t.Fatalf("SetupPromoCreditValidityDays = %v, want nil", *got.SetupPromoCreditValidityDays)
	}
	if got.PerUserFirstPartyModelsAdditionalBudgetDollars != nil {
		t.Fatalf("PerUserFirstPartyModelsAdditionalBudgetDollars = %v, want nil", *got.PerUserFirstPartyModelsAdditionalBudgetDollars)
	}
	if got.PerUserFirstPartyModelsAdditionalBudgetUnlimited != nil {
		t.Fatalf("PerUserFirstPartyModelsAdditionalBudgetUnlimited = %v, want nil", *got.PerUserFirstPartyModelsAdditionalBudgetUnlimited)
	}

	// An optional bool present with value false is still distinct from absent.
	got, err = unmarshalHardLimit(wire.AppendOptionalBoolField(nil, 12, false))
	if err != nil {
		t.Fatalf("unmarshalHardLimit(optional false): %v", err)
	}
	if got.PerUserFirstPartyModelsAdditionalBudgetUnlimited == nil || *got.PerUserFirstPartyModelsAdditionalBudgetUnlimited {
		t.Fatalf("PerUserFirstPartyModelsAdditionalBudgetUnlimited = %v, want non-nil false", got.PerUserFirstPartyModelsAdditionalBudgetUnlimited)
	}
}

func TestGetHardLimit(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildHardLimitFixture())
	}))
	defer srv.Close()

	teamID := int32(5)
	client := newTestClient(srv)
	limit, err := client.GetHardLimit(context.Background(), HardLimitRequest{TeamID: &teamID})
	if err != nil {
		t.Fatalf("GetHardLimit: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetHardLimit"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if want := []byte{0x08, 0x05}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
	if limit.HardLimit != hardLimitFixtureLimit || limit.HardLimitPerUser == nil || *limit.HardLimitPerUser != hardLimitFixturePerUser {
		t.Fatalf("unexpected limit: %+v", limit)
	}
}

func TestGetHardLimitRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetHardLimit(context.Background(), HardLimitRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetHardLimit" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetHardLimit")
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestGetHardLimitTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 2 (no_usage_based_allowed varint) with only the tag byte
		// present: the varint value itself is truncated.
		_, _ = w.Write([]byte{0x10})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetHardLimit(context.Background(), HardLimitRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetHardLimit" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetHardLimit")
	}
	if !strings.Contains(rpcErr.Message, "truncated") {
		t.Fatalf("Message = %q, want truncated-payload detail", rpcErr.Message)
	}
}
