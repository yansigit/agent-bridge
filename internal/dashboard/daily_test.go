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
	dailyFixtureDay1Ms = int64(1762300400000) // 2026-11-05T05:53:20Z
	dailyFixtureDay2Ms = int64(1762386800000) // 2026-11-06T05:53:20Z
)

// buildDailySpendEntry encodes a DailySpendByCategory message.
func buildDailySpendEntry(day int64, category string, spendCents int32, tokens int64) []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, day)
	b = wire.AppendStringField(b, 2, category)
	b = wire.AppendInt64Field(b, 3, int64(spendCents))
	b = wire.AppendInt64Field(b, 4, tokens)
	return b
}

// buildDailySpendFixture encodes a GetDailySpendByCategoryResponse with two
// entries for day 1 and one for day 2, plus categories, an effective limit
// and an unknown field (99).
func buildDailySpendFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildDailySpendEntry(dailyFixtureDay1Ms, "grok-4", 1234, 4500))
	b = wire.AppendBytesField(b, 1, buildDailySpendEntry(dailyFixtureDay1Ms, "auto", 50, 900))
	b = wire.AppendBytesField(b, 1, buildDailySpendEntry(dailyFixtureDay2Ms, "grok-4", 100, 200))
	b = wire.AppendStringField(b, 2, "grok-4")
	b = wire.AppendStringField(b, 2, "auto")
	b = wire.AppendOptionalInt64Field(b, 3, 1500)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestDailySpendRequestMarshal(t *testing.T) {
	if got := (DailySpendRequest{}).MarshalProto(); len(got) != 0 {
		t.Fatalf("nil request = %x, want empty", got)
	}

	// Optional fields are emitted whenever non-nil, even when zero/empty;
	// non-optional int64/enum fields are omitted when zero.
	teamID := int32(0)
	userID := int32(0)
	spendType := SpendTypeUnspecified
	sa := ""
	got := DailySpendRequest{
		TeamID:           &teamID,
		UserID:           &userID,
		SpendType:        &spendType,
		ServiceAccountID: &sa,
	}.MarshalProto()
	if want := []byte{0x08, 0x00, 0x10, 0x00, 0x30, 0x00, 0x3a, 0x00}; string(got) != string(want) {
		t.Fatalf("zero optionals = %x, want %x", got, want)
	}

	// Every field number, in order: team 1, user 2, start 3, end 4,
	// group_by 5, spend_type 6, products 12 (repeated).
	teamID = 7
	userID = 9
	spendType = SpendTypeAll
	got = DailySpendRequest{
		TeamID:        &teamID,
		UserID:        &userID,
		PeriodStartMs: 1000,
		PeriodEndMs:   2000,
		GroupBy:       SpendGroupByCategoryModel,
		SpendType:     &spendType,
		Products:      []string{"a", "b"},
	}.MarshalProto()
	want := []byte{
		0x08, 0x07, // field 1: team_id = 7
		0x10, 0x09, // field 2: user_id = 9
		0x18, 0xe8, 0x07, // field 3: period_start_ms = 1000
		0x20, 0xd0, 0x0f, // field 4: period_end_ms = 2000
		0x28, 0x01, // field 5: group_by = MODEL
		0x30, 0x03, // field 6: spend_type = ALL
		0x62, 0x01, 'a', // field 12: products = "a"
		0x62, 0x01, 'b', // field 12: products = "b"
	}
	if string(got) != string(want) {
		t.Fatalf("populated request = %x, want %x", got, want)
	}

	// Optional string fields 7-11 plus repeated field 12.
	got = DailySpendRequest{
		ServiceAccountID:      strPtr("sa"),
		CloudAgentID:          strPtr("ca"),
		AutomationID:          strPtr("au"),
		AutomationManagedType: strPtr("am"),
		ClientType:            strPtr("ct"),
		Products:              []string{"a"},
	}.MarshalProto()
	want = []byte{
		0x3a, 0x02, 's', 'a', // field 7: service_account_id
		0x42, 0x02, 'c', 'a', // field 8: cloud_agent_id
		0x4a, 0x02, 'a', 'u', // field 9: automation_id
		0x52, 0x02, 'a', 'm', // field 10: automation_managed_type
		0x5a, 0x02, 'c', 't', // field 11: client_type
		0x62, 0x01, 'a', // field 12: products
	}
	if string(got) != string(want) {
		t.Fatalf("string optionals = %x, want %x", got, want)
	}
}

func strPtr(s string) *string { return &s }

func TestUnmarshalDailySpend(t *testing.T) {
	got, err := unmarshalDailySpend(buildDailySpendFixture())
	if err != nil {
		t.Fatalf("unmarshalDailySpend: %v", err)
	}
	if len(got.DailySpend) != 3 {
		t.Fatalf("DailySpend = %d entries, want 3", len(got.DailySpend))
	}
	first := got.DailySpend[0]
	if first.Day != dailyFixtureDay1Ms || first.Category != "grok-4" || first.SpendCents != 1234 || first.TotalTokens != 4500 {
		t.Fatalf("unexpected first entry: %+v", first)
	}
	second := got.DailySpend[1]
	if second.Day != dailyFixtureDay1Ms || second.Category != "auto" || second.SpendCents != 50 || second.TotalTokens != 900 {
		t.Fatalf("unexpected second entry: %+v", second)
	}
	third := got.DailySpend[2]
	if third.Day != dailyFixtureDay2Ms || third.Category != "grok-4" || third.SpendCents != 100 || third.TotalTokens != 200 {
		t.Fatalf("unexpected third entry: %+v", third)
	}
	if len(got.Categories) != 2 || got.Categories[0] != "grok-4" || got.Categories[1] != "auto" {
		t.Fatalf("unexpected categories: %v", got.Categories)
	}
	if got.EffectiveLimitCents == nil || *got.EffectiveLimitCents != 1500 {
		t.Fatalf("EffectiveLimitCents = %v, want 1500", got.EffectiveLimitCents)
	}
}

func TestUnmarshalDailySpendEmpty(t *testing.T) {
	got, err := unmarshalDailySpend(wire.AppendBoolField(nil, 6, true))
	if err != nil {
		t.Fatalf("unmarshalDailySpend: %v", err)
	}
	if got.DailySpend != nil || got.Categories != nil {
		t.Fatalf("unexpected repeated fields: %+v", got)
	}
	if got.EffectiveLimitCents != nil {
		t.Fatalf("EffectiveLimitCents = %v, want nil when absent", *got.EffectiveLimitCents)
	}
}

func TestDailySpendDayTotals(t *testing.T) {
	// Days deliberately out of wire order with two entries for day 1.
	spend := DailySpend{DailySpend: []DailySpendByCategory{
		{Day: dailyFixtureDay2Ms, Category: "grok-4", SpendCents: 100, TotalTokens: 200},
		{Day: dailyFixtureDay1Ms, Category: "grok-4", SpendCents: 1234, TotalTokens: 4500},
		{Day: dailyFixtureDay1Ms, Category: "auto", SpendCents: 50, TotalTokens: 900},
	}}
	totals := spend.DayTotals()
	if len(totals) != 2 {
		t.Fatalf("DayTotals = %d entries, want 2", len(totals))
	}
	if totals[0].Day != dailyFixtureDay1Ms || totals[0].SpendCents != 1284 || totals[0].TotalTokens != 5400 {
		t.Fatalf("unexpected day-1 total: %+v", totals[0])
	}
	if totals[1].Day != dailyFixtureDay2Ms || totals[1].SpendCents != 100 || totals[1].TotalTokens != 200 {
		t.Fatalf("unexpected day-2 total: %+v", totals[1])
	}

	if got := (DailySpend{}).DayTotals(); len(got) != 0 {
		t.Fatalf("DayTotals on empty response = %+v, want none", got)
	}
}

func TestGetDailySpendByCategory(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(buildDailySpendFixture())
	}))
	defer srv.Close()

	teamID := int32(5)
	client := newTestClient(srv)
	spend, err := client.GetDailySpendByCategory(context.Background(), DailySpendRequest{TeamID: &teamID})
	if err != nil {
		t.Fatalf("GetDailySpendByCategory: %v", err)
	}
	wantPath := "/" + ServiceDashboard + "/GetDailySpendByCategory"
	if gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if want := []byte{0x08, 0x05}; string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
	if len(spend.DailySpend) != 3 || spend.EffectiveLimitCents == nil || *spend.EffectiveLimitCents != 1500 {
		t.Fatalf("unexpected response: %+v", spend)
	}
}

func TestGetDailySpendByCategoryRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetDailySpendByCategory(context.Background(), DailySpendRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetDailySpendByCategory" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetDailySpendByCategory")
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestGetDailySpendByCategoryTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Field 1 (daily_spend, length-delimited) with only the tag byte
		// present: the length varint itself is truncated.
		_, _ = w.Write([]byte{0x0a})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.GetDailySpendByCategory(context.Background(), DailySpendRequest{})
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetDailySpendByCategory" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetDailySpendByCategory")
	}
	if !strings.Contains(rpcErr.Message, "truncated") {
		t.Fatalf("Message = %q, want truncated-payload detail", rpcErr.Message)
	}
}
