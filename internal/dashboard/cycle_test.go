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
	cycleFixtureStartMs = int64(1762300400000) // 2026-11-05T05:53:20Z
	cycleFixtureEndMs   = int64(1764892400000) // 2026-12-05T05:53:20Z
)

// buildMonthlyBillingCycleFixture encodes a GetMonthlyBillingCycleResponse
// with both fields set, plus an unknown field (99).
func buildMonthlyBillingCycleFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, cycleFixtureStartMs)
	b = wire.AppendInt64Field(b, 2, cycleFixtureEndMs)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestMonthlyBillingCycleRequestMarshal(t *testing.T) {
	if got := (MonthlyBillingCycleRequest{}).MarshalProto(); len(got) != 0 {
		t.Fatalf("nil request = %x, want empty", got)
	}

	teamID := int32(5)
	got := MonthlyBillingCycleRequest{TeamID: &teamID}.MarshalProto()
	if want := []byte{0x08, 0x05}; string(got) != string(want) {
		t.Fatalf("team 5 = %x, want %x", got, want)
	}

	zeroTeam := int32(0)
	got = MonthlyBillingCycleRequest{TeamID: &zeroTeam}.MarshalProto()
	if want := []byte{0x08, 0x00}; string(got) != string(want) {
		t.Fatalf("team 0 = %x, want %x (optional field emitted even when zero)", got, want)
	}
}

func TestUnmarshalMonthlyBillingCycle(t *testing.T) {
	got, err := unmarshalMonthlyBillingCycle(buildMonthlyBillingCycleFixture())
	if err != nil {
		t.Fatalf("unmarshalMonthlyBillingCycle: %v", err)
	}
	if got.StartDateEpochMillis != cycleFixtureStartMs {
		t.Fatalf("StartDateEpochMillis = %d, want %d", got.StartDateEpochMillis, cycleFixtureStartMs)
	}
	if got.EndDateEpochMillis != cycleFixtureEndMs {
		t.Fatalf("EndDateEpochMillis = %d, want %d", got.EndDateEpochMillis, cycleFixtureEndMs)
	}
	wantStart := time.UnixMilli(cycleFixtureStartMs).UTC()
	if got.StartTime == nil || !got.StartTime.Equal(wantStart) {
		t.Fatalf("StartTime = %v, want %v", got.StartTime, wantStart)
	}
	wantEnd := time.UnixMilli(cycleFixtureEndMs).UTC()
	if got.EndTime == nil || !got.EndTime.Equal(wantEnd) {
		t.Fatalf("EndTime = %v, want %v", got.EndTime, wantEnd)
	}
}

func TestUnmarshalMonthlyBillingCycleEmpty(t *testing.T) {
	got, err := unmarshalMonthlyBillingCycle(wire.AppendBoolField(nil, 6, true))
	if err != nil {
		t.Fatalf("unmarshalMonthlyBillingCycle: %v", err)
	}
	if got.StartDateEpochMillis != 0 || got.EndDateEpochMillis != 0 {
		t.Fatalf("unexpected millis for absent fields: %+v", got)
	}
	if got.StartTime != nil || got.EndTime != nil {
		t.Fatalf("convenience times = %v/%v, want nil for zero ms", got.StartTime, got.EndTime)
	}
}

func TestGetMonthlyBillingCycle(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildMonthlyBillingCycleFixture())
	}))
	defer srv.Close()

	teamID := int32(5)
	client := newTestClient(srv)
	cycle, err := client.GetMonthlyBillingCycle(context.Background(), MonthlyBillingCycleRequest{TeamID: &teamID})
	if err != nil {
		t.Fatalf("GetMonthlyBillingCycle: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetMonthlyBillingCycle"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if want := []byte{0x08, 0x05}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
	if cycle.StartDateEpochMillis != cycleFixtureStartMs || cycle.EndDateEpochMillis != cycleFixtureEndMs {
		t.Fatalf("unexpected cycle: %+v", cycle)
	}
}

func TestGetMonthlyBillingCycleRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetMonthlyBillingCycle(context.Background(), MonthlyBillingCycleRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetMonthlyBillingCycle" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetMonthlyBillingCycle")
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestGetMonthlyBillingCycleTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 2 (end_date_epoch_millis varint) with only the tag byte
		// present: the varint value itself is truncated.
		_, _ = w.Write([]byte{0x10})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetMonthlyBillingCycle(context.Background(), MonthlyBillingCycleRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetMonthlyBillingCycle" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetMonthlyBillingCycle")
	}
	if !strings.Contains(rpcErr.Message, "truncated") {
		t.Fatalf("Message = %q, want truncated-payload detail", rpcErr.Message)
	}
}
