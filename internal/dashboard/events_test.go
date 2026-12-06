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

// buildEventsAggGrok4 encodes a ModelUsageAggregation with every field set
// (tokens, total_cents, request_cost, tier).
func buildEventsAggGrok4() []byte {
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

// buildEventsAggAuto encodes a ModelUsageAggregation without the optional
// request_cost and tier fields, plus an unknown field (99).
func buildEventsAggAuto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "auto")
	b = wire.AppendInt64Field(b, 2, 300)
	b = wire.AppendInt64Field(b, 3, 600)
	b = wire.AppendDoubleField(b, 6, 50)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

// buildAggregatedUsageEventsFixture encodes a GetAggregatedUsageEventsResponse
// with two aggregations (cheaper one first in wire order) and every total set,
// plus an unknown field (99).
func buildAggregatedUsageEventsFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildEventsAggAuto())
	b = wire.AppendBytesField(b, 1, buildEventsAggGrok4())
	b = wire.AppendInt64Field(b, 2, 1500)   // total_input_tokens
	b = wire.AppendInt64Field(b, 3, 4000)   // total_output_tokens
	b = wire.AppendInt64Field(b, 4, 500)    // total_cache_write_tokens
	b = wire.AppendInt64Field(b, 5, 800)    // total_cache_read_tokens
	b = wire.AppendDoubleField(b, 6, 1284)  // total_cost_cents
	b = wire.AppendDoubleField(b, 7, 42.5)  // percent_of_burst_used
	b = wire.AppendDoubleField(b, 8, 12.34) // total_request_cost
	b = wire.AppendUint64Field(b, 99, 7)    // unknown field: safely ignored
	return b
}

func TestAggregatedUsageEventsRequestMarshal(t *testing.T) {
	if got := (AggregatedUsageEventsRequest{}).MarshalProto(); len(got) != 0 {
		t.Fatalf("zero request = %x, want empty (team_id omitted when 0)", got)
	}

	start := int64(1000)
	end := int64(2000)
	got := AggregatedUsageEventsRequest{TeamID: 3, StartDateMs: &start, EndDateMs: &end}.MarshalProto()
	if want := []byte{0x08, 0x03, 0x10, 0xe8, 0x07, 0x18, 0xd0, 0x0f}; string(got) != string(want) {
		t.Fatalf("team 3 + dates = %x, want %x", got, want)
	}

	user := int32(9)
	got = AggregatedUsageEventsRequest{TeamID: 3, UserID: &user}.MarshalProto()
	if want := []byte{0x08, 0x03, 0x20, 0x09}; string(got) != string(want) {
		t.Fatalf("team 3 + user 9 = %x, want %x", got, want)
	}

	zeroStart := int64(0)
	zeroUser := int32(0)
	got = AggregatedUsageEventsRequest{StartDateMs: &zeroStart, UserID: &zeroUser}.MarshalProto()
	if want := []byte{0x10, 0x00, 0x20, 0x00}; string(got) != string(want) {
		t.Fatalf("zero optionals = %x, want %x (optional fields emitted even when zero)", got, want)
	}
}

func TestUnmarshalAggregatedUsageEvents(t *testing.T) {
	got, err := unmarshalAggregatedUsageEvents(buildAggregatedUsageEventsFixture())
	if err != nil {
		t.Fatalf("unmarshalAggregatedUsageEvents: %v", err)
	}

	if got.TotalInputTokens != 1500 || got.TotalOutputTokens != 4000 {
		t.Fatalf("unexpected token totals: %+v", got)
	}
	if got.TotalCacheWriteTokens != 500 || got.TotalCacheReadTokens != 800 {
		t.Fatalf("unexpected cache totals: %+v", got)
	}
	if got.TotalCostCents != 1284 || got.PercentOfBurstUsed != 42.5 {
		t.Fatalf("unexpected cost/percent fields: %+v", got)
	}
	if got.TotalRequestCost == nil || *got.TotalRequestCost != 12.34 {
		t.Fatalf("TotalRequestCost = %v, want 12.34", got.TotalRequestCost)
	}

	if len(got.Aggregations) != 2 {
		t.Fatalf("Aggregations = %d entries, want 2", len(got.Aggregations))
	}
	first := got.Aggregations[0]
	if first.ModelIntent != "auto" || first.InputTokens != 300 || first.OutputTokens != 600 {
		t.Fatalf("unexpected first aggregation: %+v", first)
	}
	if first.TotalCents != 50 {
		t.Fatalf("first TotalCents = %v, want 50", first.TotalCents)
	}
	if first.RequestCost != nil || first.Tier != nil {
		t.Fatalf("first optional fields = %v/%v, want nil/nil", first.RequestCost, first.Tier)
	}
	second := got.Aggregations[1]
	if second.ModelIntent != "grok-4" || second.InputTokens != 1200 || second.OutputTokens != 3400 {
		t.Fatalf("unexpected second aggregation: %+v", second)
	}
	if second.CacheWriteTokens != 500 || second.CacheReadTokens != 800 {
		t.Fatalf("unexpected second cache tokens: %+v", second)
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

func TestUnmarshalAggregatedUsageEventsAbsentOptionals(t *testing.T) {
	got, err := unmarshalAggregatedUsageEvents(wire.AppendInt64Field(nil, 2, 10))
	if err != nil {
		t.Fatalf("unmarshalAggregatedUsageEvents: %v", err)
	}
	if got.TotalInputTokens != 10 {
		t.Fatalf("TotalInputTokens = %d, want 10", got.TotalInputTokens)
	}
	if got.TotalRequestCost != nil {
		t.Fatalf("TotalRequestCost = %v, want nil", got.TotalRequestCost)
	}
	if len(got.Aggregations) != 0 {
		t.Fatalf("Aggregations = %d entries, want empty", len(got.Aggregations))
	}
}

func TestGetAggregatedUsageEvents(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildAggregatedUsageEventsFixture())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	events, err := client.GetAggregatedUsageEvents(context.Background(), AggregatedUsageEventsRequest{TeamID: 3})
	if err != nil {
		t.Fatalf("GetAggregatedUsageEvents: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetAggregatedUsageEvents"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if want := []byte{0x08, 0x03}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
	if len(events.Aggregations) != 2 || events.TotalInputTokens != 1500 {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestGetAggregatedUsageEventsRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetAggregatedUsageEvents(context.Background(), AggregatedUsageEventsRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	wantRPC := ServiceDashboard + "/GetAggregatedUsageEvents"
	if rpcErr.RPC != wantRPC {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, wantRPC)
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestGetAggregatedUsageEventsTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 1 (aggregations bytes) with declared length 1 but the nested
		// message itself is truncated: a lone tag byte with no varint value.
		_, _ = w.Write([]byte{0x0a, 0x01, 0x08})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetAggregatedUsageEvents(context.Background(), AggregatedUsageEventsRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	wantRPC := "aiserver.v1.DashboardService/GetAggregatedUsageEvents"
	if rpcErr.RPC != wantRPC {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, wantRPC)
	}
	if !strings.Contains(rpcErr.Message, "truncated") {
		t.Fatalf("Message = %q, want truncated-payload detail", rpcErr.Message)
	}
}
