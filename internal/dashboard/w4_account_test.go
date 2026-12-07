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

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func hardLimitRequestValues() map[string]any {
	return map[string]any{
		"team_id":                                               int32(7),
		"hard_limit":                                            int32(100),
		"no_usage_based_allowed":                                true,
		"hard_limit_per_user":                                   int32(25),
		"preserve_hard_limit_per_user":                          true,
		"per_user_monthly_limit_dollars":                        int32(50),
		"clear_per_user_monthly_limit_dollars":                  true,
		"is_dynamic_team_limit":                                 true,
		"clear_conflicting_policy":                              true,
		"auto_alerts_enabled":                                   false,
		"per_user_first_party_models_additional_budget_dollars": int32(5),
		"clear_per_user_first_party_models_additional_budget_dollars":   true,
		"per_user_first_party_models_additional_budget_unlimited":       true,
		"clear_per_user_first_party_models_additional_budget_unlimited": true,
	}
}

func buildSetHardLimitResponse() []byte {
	return nil
}

func buildGetUserPrivacyModeResponse() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 3)
	b = wire.AppendInt64Field(b, 2, 48)
	b = wire.AppendBoolField(b, 3, true)
	b = wire.AppendOptionalBoolField(b, 4, false)
	b = wire.AppendBoolField(b, 5, true)
	b = wire.AppendBoolField(b, 6, true)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func TestAccountSchemasRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"SetHardLimitRequest", schemaSetHardLimitRequest, hardLimitRequestValues()},
		{"SetHardLimitResponse", schemaSetHardLimitResponse, map[string]any{}},
		{"UpdateUserNameRequest", schemaUpdateUserNameRequest, map[string]any{
			"first_name": "Ada",
			"last_name":  "Lovelace",
		}},
		{"UpdateUserNameResponse", schemaUpdateUserNameResponse, map[string]any{}},
		{"GetUserPrivacyModeRequest", schemaGetUserPrivacyModeRequest, map[string]any{
			"inferred_privacy_mode": int32(3),
			"team_id":               int32(7),
		}},
		{"GetUserPrivacyModeResponse", schemaGetUserPrivacyModeResponse, map[string]any{
			"privacy_mode":                              int32(3),
			"hours_remaining_in_grace_period":           int32(48),
			"is_enforced_by_team":                       true,
			"is_not_migrated_to_server_source_of_truth": true,
			"partner_data_share":                        true,
			"has_acknowledged_grace_period_disclaimer":  true,
		}},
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

func TestSetHardLimitRequestEncoding(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildSetHardLimitResponse())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.SetHardLimit(context.Background(), hardLimitRequestValues())
	if err != nil {
		t.Fatalf("SetHardLimit: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/SetHardLimit"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "08071064180120192801303238014001480150005805600168017001"
	if got := hexString(gotBody); got != wantHex {
		t.Fatalf("request body = %s, want %s", got, wantHex)
	}
	if got, want := got, map[string]any{}; !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestUpdateUserNameRequestEncoding(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	if err := client.UpdateUserName(context.Background(), "Ada", "Lovelace"); err != nil {
		t.Fatalf("UpdateUserName: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/UpdateUserName"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	want := []byte{0x0a, 0x03, 'A', 'd', 'a', 0x12, 0x08, 'L', 'o', 'v', 'e', 'l', 'a', 'c', 'e'}
	if string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
}

func TestGetUserPrivacyMode(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildGetUserPrivacyModeResponse())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	teamID := int32(7)
	got, err := client.GetUserPrivacyMode(context.Background(), 3, &teamID)
	if err != nil {
		t.Fatalf("GetUserPrivacyMode: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetUserPrivacyMode"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	wantBody := []byte{0x08, 0x03, 0x10, 0x07}
	if string(gotBody) != string(wantBody) {
		t.Fatalf("request body = %x, want %x", gotBody, wantBody)
	}
	want := map[string]any{
		"privacy_mode":                              int32(3),
		"hours_remaining_in_grace_period":           int32(48),
		"is_enforced_by_team":                       true,
		"is_not_migrated_to_server_source_of_truth": false,
		"partner_data_share":                        true,
		"has_acknowledged_grace_period_disclaimer":  true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestAccountRPCsTruncated(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"SetHardLimit", func(c *Client) error {
			_, err := c.SetHardLimit(context.Background(), map[string]any{})
			return err
		}},
		{"UpdateUserName", func(c *Client) error {
			return c.UpdateUserName(context.Background(), "Ada", "Lovelace")
		}},
		{"GetUserPrivacyMode", func(c *Client) error {
			_, err := c.GetUserPrivacyMode(context.Background(), 1, nil)
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A lone tag byte leaves the varint value truncated.
		_, _ = w.Write([]byte{0x08})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	for _, tc := range cases {
		err := tc.call(client)
		var rpcErr *connect.RPCError
		if !errors.As(err, &rpcErr) {
			t.Fatalf("%s: expected *connect.RPCError, got %T: %v", tc.method, err, err)
		}
		if want := ServiceDashboard + "/" + tc.method; rpcErr.RPC != want {
			t.Fatalf("%s: RPC = %q, want %q", tc.method, rpcErr.RPC, want)
		}
	}
}

func TestAccountRPCsHTTPError(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"SetHardLimit", func(c *Client) error {
			_, err := c.SetHardLimit(context.Background(), map[string]any{})
			return err
		}},
		{"UpdateUserName", func(c *Client) error {
			return c.UpdateUserName(context.Background(), "Ada", "Lovelace")
		}},
		{"GetUserPrivacyMode", func(c *Client) error {
			_, err := c.GetUserPrivacyMode(context.Background(), 1, nil)
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	for _, tc := range cases {
		err := tc.call(client)
		var rpcErr *connect.RPCError
		if !errors.As(err, &rpcErr) {
			t.Fatalf("%s: expected *connect.RPCError, got %T: %v", tc.method, err, err)
		}
		if want := ServiceDashboard + "/" + tc.method; rpcErr.RPC != want {
			t.Fatalf("%s: RPC = %q, want %q", tc.method, rpcErr.RPC, want)
		}
		if rpcErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("%s: StatusCode = %d, want %d", tc.method, rpcErr.StatusCode, http.StatusInternalServerError)
		}
		if !strings.Contains(rpcErr.Message, "boom") {
			t.Fatalf("%s: message = %q, want boom detail", tc.method, rpcErr.Message)
		}
	}
}

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	var sb strings.Builder
	for _, c := range b {
		sb.WriteByte(digits[c>>4])
		sb.WriteByte(digits[c&0x0f])
	}
	return sb.String()
}
