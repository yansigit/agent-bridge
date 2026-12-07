package dashboard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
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

// buildSandUpgradeRecommendation encodes a SandUpgradeRecommendation with the
// given scalar fields.
func buildSandUpgradeRecommendation(disabled bool, supportingText, kind string) []byte {
	var b []byte
	b = wire.AppendOptionalBoolField(b, 2, disabled)
	if supportingText != "" {
		b = wire.AppendStringField(b, 3, supportingText)
	}
	if kind != "" {
		b = wire.AppendStringField(b, 4, kind)
	}
	return b
}

// buildSandOnDemandSettings encodes a SandOnDemandSettings message.
func buildSandOnDemandSettings(visible, eligible, enabled bool, dashboardURL string) []byte {
	var b []byte
	b = wire.AppendOptionalBoolField(b, 1, visible)
	b = wire.AppendOptionalBoolField(b, 2, eligible)
	b = wire.AppendOptionalBoolField(b, 3, enabled)
	b = wire.AppendStringField(b, 4, dashboardURL)
	return b
}

// buildSandUsageFixture encodes a GetSandUsageStatusResponse containing every
// decoded field, plus an unknown field (99), a nested field 9, two repeated
// field-12 entries and nested field 13.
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
	b = wire.AppendBytesField(b, 9, buildSandUpgradeRecommendation(true, "Upgrade now", "upgrade"))
	b = wire.AppendTimestampField(b, 10, wire.Timestamp{Seconds: sandFixtureTrialExpirySec})
	b = wire.AppendBoolField(b, 11, true)
	b = wire.AppendBytesField(b, 12, buildSandUpgradeRecommendation(true, "Upgrade now", "upgrade"))
	b = wire.AppendBytesField(b, 12, buildSandUpgradeRecommendation(false, "Switch model", "switch_model"))
	b = wire.AppendBytesField(b, 13, buildSandOnDemandSettings(true, true, true, "https://example.com/on-demand"))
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
	if got.UpgradeRecommendation == nil {
		t.Fatalf("UpgradeRecommendation = nil, want decoded message")
	}
	if got.UpgradeRecommendation["disabled"] != true ||
		got.UpgradeRecommendation["supporting_text"] != "Upgrade now" ||
		got.UpgradeRecommendation["kind"] != "upgrade" {
		t.Fatalf("UpgradeRecommendation = %#v", got.UpgradeRecommendation)
	}
	if len(got.UpgradeRecommendations) != 2 {
		t.Fatalf("UpgradeRecommendations = %d entries, want 2", len(got.UpgradeRecommendations))
	}
	firstRec := got.UpgradeRecommendations[0]
	if firstRec["disabled"] != true || firstRec["supporting_text"] != "Upgrade now" || firstRec["kind"] != "upgrade" {
		t.Fatalf("UpgradeRecommendations[0] = %#v", firstRec)
	}
	secondRec := got.UpgradeRecommendations[1]
	if secondRec["disabled"] != false || secondRec["supporting_text"] != "Switch model" || secondRec["kind"] != "switch_model" {
		t.Fatalf("UpgradeRecommendations[1] = %#v", secondRec)
	}
	if got.OnDemandSettings == nil {
		t.Fatalf("OnDemandSettings = nil, want decoded message")
	}
	if got.OnDemandSettings["visible"] != true || got.OnDemandSettings["eligible"] != true ||
		got.OnDemandSettings["enabled"] != true ||
		got.OnDemandSettings["dashboard_url"] != "https://example.com/on-demand" {
		t.Fatalf("OnDemandSettings = %#v", got.OnDemandSettings)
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
	if got.UpgradeRecommendation != nil {
		t.Fatalf("UpgradeRecommendation = %#v, want nil", got.UpgradeRecommendation)
	}
	if len(got.UpgradeRecommendations) != 0 {
		t.Fatalf("UpgradeRecommendations = %#v, want none", got.UpgradeRecommendations)
	}
	if got.OnDemandSettings != nil {
		t.Fatalf("OnDemandSettings = %#v, want nil", got.OnDemandSettings)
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
	if len(status.UpgradeRecommendations) != 2 {
		t.Fatalf("UpgradeRecommendations = %d entries, want 2", len(status.UpgradeRecommendations))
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

func buildSandMapEntryString(key, value string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, key)
	b = wire.AppendStringField(b, 2, value)
	return b
}

func buildSandDashboardActionFull() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "open_upgrade")
	b = wire.AppendBytesField(b, 2, buildSandMapEntryString("plan", "super"))
	b = wire.AppendStringField(b, 3, "done")
	return b
}

func buildSandUpgradeActionFull() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "super")
	b = wire.AppendOptionalBoolField(b, 2, true)
	b = wire.AppendOptionalBoolField(b, 3, false)
	b = wire.AppendBytesField(b, 4, buildSandDashboardActionFull())
	return b
}

func buildSandSwitchModelActionFull() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "grok-4")
	var param []byte
	param = wire.AppendStringField(param, 1, "temperature")
	param = wire.AppendStringField(param, 2, "0.5")
	b = wire.AppendBytesField(b, 2, param)
	b = wire.AppendOptionalBoolField(b, 3, true)
	return b
}

func buildSandErrorButtonFull() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "Upgrade")
	b = wire.AppendBytesField(b, 2, buildSandUpgradeActionFull())
	b = wire.AppendBytesField(b, 3, buildSandSwitchModelActionFull())
	b = wire.AppendBytesField(b, 4, wire.AppendStringField(nil, 1, "Confirm"))
	b = wire.AppendBytesField(b, 5, wire.AppendStringField(nil, 1, "https://example.com/upgrade"))
	b = wire.AppendOptionalBytesField(b, 6, nil)
	b = wire.AppendBytesField(b, 7, buildSandDashboardActionFull())
	b = wire.AppendOptionalBytesField(b, 8, nil)
	var clientAction []byte
	clientAction = wire.AppendStringField(clientAction, 1, "cmd-1")
	clientAction = wire.AppendBytesField(clientAction, 2, buildSandMapEntryString("k", "v"))
	b = wire.AppendBytesField(b, 9, clientAction)
	return b
}

func buildSandRecommendationFull() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildSandErrorButtonFull())
	b = wire.AppendBoolField(b, 2, true)
	b = wire.AppendStringField(b, 3, "Supporting")
	b = wire.AppendStringField(b, 4, "upgrade")
	return b
}

func TestUnmarshalSandUsageStatusNestedAllKinds(t *testing.T) {
	var payload []byte
	payload = wire.AppendBytesField(payload, 9, buildSandRecommendationFull())
	payload = wire.AppendBytesField(payload, 13, buildSandOnDemandSettings(true, true, false, "https://example.com/on-demand"))

	got, err := unmarshalSandUsageStatus(payload)
	if err != nil {
		t.Fatalf("unmarshalSandUsageStatus: %v", err)
	}

	rec := got.UpgradeRecommendation
	if rec == nil {
		t.Fatal("UpgradeRecommendation = nil")
	}
	if rec["disabled"] != true || rec["supporting_text"] != "Supporting" || rec["kind"] != "upgrade" {
		t.Fatalf("UpgradeRecommendation scalars = %#v", rec)
	}
	cta, ok := rec["cta"].(map[string]any)
	if !ok {
		t.Fatalf("cta = %#v, want map", rec["cta"])
	}
	if cta["label"] != "Upgrade" {
		t.Fatalf("cta.label = %#v", cta["label"])
	}
	upgrade, ok := cta["upgrade"].(map[string]any)
	if !ok {
		t.Fatalf("cta.upgrade = %#v, want map", cta["upgrade"])
	}
	if upgrade["membership_to_upgrade_to"] != "super" || upgrade["try_immediate_upgrade"] != true || upgrade["allow_trial"] != false {
		t.Fatalf("cta.upgrade = %#v", upgrade)
	}
	dash, ok := upgrade["dashboard_action"].(map[string]any)
	if !ok {
		t.Fatalf("upgrade.dashboard_action = %#v, want map", upgrade["dashboard_action"])
	}
	if dash["action"] != "open_upgrade" || dash["success_message"] != "done" {
		t.Fatalf("upgrade.dashboard_action = %#v", dash)
	}
	args, ok := dash["args"].(map[string]any)
	if !ok || args["plan"] != "super" {
		t.Fatalf("upgrade.dashboard_action.args = %#v", dash["args"])
	}
	switchModel, ok := cta["switch_model"].(map[string]any)
	if !ok {
		t.Fatalf("cta.switch_model = %#v, want map", cta["switch_model"])
	}
	if switchModel["suggested_model"] != "grok-4" || switchModel["max_mode"] != true {
		t.Fatalf("cta.switch_model = %#v", switchModel)
	}
	params, ok := switchModel["parameters"].([]any)
	if !ok || len(params) != 1 {
		t.Fatalf("cta.switch_model.parameters = %#v", switchModel["parameters"])
	}
	param, ok := params[0].(map[string]any)
	if !ok || param["id"] != "temperature" || param["value"] != "0.5" {
		t.Fatalf("cta.switch_model.parameters[0] = %#v", params[0])
	}
	if spend, ok := cta["configure_spend_limit"].(map[string]any); !ok || spend["confirm_label"] != "Confirm" {
		t.Fatalf("cta.configure_spend_limit = %#v", cta["configure_spend_limit"])
	}
	if url, ok := cta["url"].(map[string]any); !ok || url["url"] != "https://example.com/upgrade" {
		t.Fatalf("cta.url = %#v", cta["url"])
	}
	if choice, ok := cta["upgrade_choice"].(map[string]any); !ok || len(choice) != 0 {
		t.Fatalf("cta.upgrade_choice = %#v", cta["upgrade_choice"])
	}
	if reload, ok := cta["reload_window"].(map[string]any); !ok || len(reload) != 0 {
		t.Fatalf("cta.reload_window = %#v", cta["reload_window"])
	}
	clientAction, ok := cta["client_action"].(map[string]any)
	if !ok || clientAction["command_id"] != "cmd-1" {
		t.Fatalf("cta.client_action = %#v", cta["client_action"])
	}
	clientArgs, ok := clientAction["args"].(map[string]any)
	if !ok || clientArgs["k"] != "v" {
		t.Fatalf("cta.client_action.args = %#v", clientAction["args"])
	}

	ods := got.OnDemandSettings
	if ods == nil {
		t.Fatal("OnDemandSettings = nil")
	}
	if ods["visible"] != true || ods["eligible"] != true || ods["enabled"] != false ||
		ods["dashboard_url"] != "https://example.com/on-demand" {
		t.Fatalf("OnDemandSettings = %#v", ods)
	}
}

func TestGetSandUsageStatusTruncatedNested(t *testing.T) {
	cases := []struct {
		name  string
		num   uint32
		inner []byte
	}{
		{"field9", 9, []byte{0x0a, 0x05, 'a'}},
		{"field12", 12, []byte{0x0a, 0x05, 'a'}},
		{"field13", 13, []byte{0x22, 0x05, 'a'}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := wire.AppendBytesField(nil, tc.num, tc.inner)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write(payload)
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
		})
	}
}

func TestSandUsageNestedSchemasRoundTrip(t *testing.T) {
	dashboardAction := map[string]any{
		"action":          "open_upgrade",
		"args":            map[string]any{"plan": "super"},
		"success_message": "done",
	}
	upgradeAction := map[string]any{
		"membership_to_upgrade_to": "super",
		"try_immediate_upgrade":    true,
		"allow_trial":              false,
		"dashboard_action":         dashboardAction,
	}
	param := map[string]any{"id": "temperature", "value": "0.5"}
	switchModel := map[string]any{
		"suggested_model": "grok-4",
		"parameters":      []any{param},
		"max_mode":        true,
	}
	errorButton := map[string]any{
		"label":                 "Upgrade",
		"upgrade":               upgradeAction,
		"switch_model":          switchModel,
		"configure_spend_limit": map[string]any{"confirm_label": "Confirm"},
		"url":                   map[string]any{"url": "https://example.com/upgrade"},
		"upgrade_choice":        map[string]any{},
		"dashboard_action":      dashboardAction,
		"reload_window":         map[string]any{},
		"client_action": map[string]any{
			"command_id": "cmd-1",
			"args":       map[string]any{"k": "v"},
		},
	}
	recommendation := map[string]any{
		"cta":             errorButton,
		"disabled":        true,
		"supporting_text": "Supporting",
		"kind":            "upgrade",
	}
	onDemand := map[string]any{
		"visible":       true,
		"eligible":      true,
		"enabled":       true,
		"dashboard_url": "https://example.com/on-demand",
	}

	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"SandUpgradeRecommendation", schemaSandUpgradeRecommendation, recommendation},
		{"ErrorButton", schemaErrorButton, errorButton},
		{"UpgradeAction", schemaUpgradeAction, upgradeAction},
		{"DashboardAction", schemaDashboardAction, dashboardAction},
		{"SwitchModelAction", schemaSwitchModelAction, switchModel},
		{"SwitchModelAction.ModelParameterValue", schemaSwitchModelAction_ModelParameterValue, param},
		{"ConfigureSpendLimitAction", schemaConfigureSpendLimitAction, map[string]any{"confirm_label": "Confirm"}},
		{"UrlAction", schemaUrlAction, map[string]any{"url": "https://example.com/upgrade"}},
		{"UpgradeChoice", schemaUpgradeChoice, map[string]any{}},
		{"ReloadWindowAction", schemaReloadWindowAction, map[string]any{}},
		{"ClientAction", schemaClientAction, map[string]any{"command_id": "cmd-1", "args": map[string]any{"k": "v"}}},
		{"SandOnDemandSettings", schemaSandOnDemandSettings, onDemand},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := tc.schema.Encode(tc.values)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			decoded, err := tc.schema.Decode(encoded)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if !reflect.DeepEqual(decoded, tc.values) {
				t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", decoded, tc.values)
			}
		})
	}
}
