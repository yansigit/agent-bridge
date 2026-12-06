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

const (
	machineFixtureIDOne    = "machine-1"
	machineFixtureLabelOne = "Workstation"
	machineFixtureLocalOne = "/home/ada"
	machineFixtureIDTwo    = "machine-2"
	machineFixtureLabelTwo = "Laptop"
)

func buildSandMachineMessage(machineID, label, localTool string, enabled bool) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, machineID)
	b = wire.AppendStringField(b, 2, label)
	b = wire.AppendStringField(b, 3, localTool)
	b = wire.AppendBoolField(b, 4, enabled)
	return b
}

func fullSandMachineValues(machineID, label, localTool string, enabled bool) map[string]any {
	v := map[string]any{
		"machine_id": machineID,
		"label":      label,
	}
	if localTool != "" {
		v["local_tool_permission"] = localTool
	}
	if enabled {
		v["messages_enabled"] = true
	}
	return v
}

func buildListSandMachinesResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildSandMachineMessage(machineFixtureIDOne, machineFixtureLabelOne, machineFixtureLocalOne, true))
	b = wire.AppendBytesField(b, 1, buildSandMachineMessage(machineFixtureIDTwo, machineFixtureLabelTwo, "", false))
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func buildGetSandAccessStatusResponse() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 1)
	b = wire.AppendInt64Field(b, 2, 2)
	b = wire.AppendInt64Field(b, 3, 6)
	b = wire.AppendStringField(b, 4, "pro")
	b = wire.AppendStringField(b, 4, "super")
	b = wire.AppendOptionalBoolField(b, 6, true)
	b = wire.AppendBoolField(b, 7, true)
	b = wire.AppendBoolField(b, 9, true)
	b = wire.AppendBoolField(b, 10, true)
	b = wire.AppendBoolField(b, 11, true)
	b = wire.AppendUint64Field(b, 99, 7) // unknown field: safely ignored
	return b
}

func buildGetSandTrialClaimStatusResponse() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 3)
	return b
}

func TestMachineSchemasRoundTrip(t *testing.T) {
	machine := fullSandMachineValues(machineFixtureIDOne, machineFixtureLabelOne, machineFixtureLocalOne, true)
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"SandMachine", schemaSandMachine, machine},
		{"ListSandMachinesRequest", schemaListSandMachinesRequest, map[string]any{}},
		{"ListSandMachinesResponse", schemaListSandMachinesResponse, map[string]any{
			"machines": []any{
				fullSandMachineValues(machineFixtureIDOne, machineFixtureLabelOne, machineFixtureLocalOne, true),
				fullSandMachineValues(machineFixtureIDTwo, machineFixtureLabelTwo, "", false),
			},
		}},
		{"GetSandAccessStatusRequest", schemaGetSandAccessStatusRequest, map[string]any{}},
		{"GetSandAccessStatusResponse", schemaGetSandAccessStatusResponse, map[string]any{
			"state":                                 int32(1),
			"purchase_channel":                      int32(2),
			"block_reason":                          int32(6),
			"purchasable_tiers":                     []any{"pro", "super"},
			"is_paid_trial_plan":                    true,
			"unpaid_admin_needs_paid_seat":          true,
			"privacy_disclaimer_required":           true,
			"can_skip_onboarding":                   true,
			"pro_and_super_grok_plans_grant_access": true,
		}},
		{"GetSandTrialClaimStatusRequest", schemaGetSandTrialClaimStatusRequest, map[string]any{}},
		{"GetSandTrialClaimStatusResponse", schemaGetSandTrialClaimStatusResponse, map[string]any{"status": int32(3)}},
		{"UpdateSandMachineLabelRequest", schemaUpdateSandMachineLabelRequest, map[string]any{
			"machine_id": machineFixtureIDOne,
			"label":      machineFixtureLabelOne,
		}},
		{"UpdateSandMachineLabelResponse", schemaUpdateSandMachineLabelResponse, map[string]any{"machine": machine}},
		{"UpdateSandMachineMessagesEnabledRequest", schemaUpdateSandMachineMessagesEnabledRequest, map[string]any{
			"machine_id":       machineFixtureIDOne,
			"messages_enabled": true,
		}},
		{"UpdateSandMachineMessagesEnabledResponse", schemaUpdateSandMachineMessagesEnabledResponse, map[string]any{"machine": machine}},
		{"GetSandMachineMessagesEnabledRequest", schemaGetSandMachineMessagesEnabledRequest, map[string]any{
			"machine_id": machineFixtureIDOne,
		}},
		{"GetSandMachineMessagesEnabledResponse", schemaGetSandMachineMessagesEnabledResponse, map[string]any{
			"messages_enabled": true,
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

func TestUpdateSandMachineLabelRequestEncoding(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	if _, err := client.UpdateSandMachineLabel(context.Background(), "m1", "hello"); err != nil {
		t.Fatalf("UpdateSandMachineLabel: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/UpdateSandMachineLabel"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	want := []byte{0x0a, 0x02, 'm', '1', 0x12, 0x05, 'h', 'e', 'l', 'l', 'o'}
	if string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
}

func TestUpdateSandMachineMessagesEnabledRequestEncoding(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		want    []byte
	}{
		{"true", true, []byte{0x0a, 0x02, 'm', '1', 0x10, 0x01}},
		{"false", false, []byte{0x0a, 0x02, 'm', '1'}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath string
			var gotBody []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				var err error
				gotBody, err = io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("read request body: %v", err)
				}
				_, _ = w.Write(nil)
			}))
			defer srv.Close()

			client := newTestClient(srv)
			if _, err := client.UpdateSandMachineMessagesEnabled(context.Background(), "m1", tc.enabled); err != nil {
				t.Fatalf("UpdateSandMachineMessagesEnabled: %v", err)
			}
			if wantPath := "/" + ServiceDashboard + "/UpdateSandMachineMessagesEnabled"; gotPath != wantPath {
				t.Fatalf("request path = %q, want %q", gotPath, wantPath)
			}
			if string(gotBody) != string(tc.want) {
				t.Fatalf("request body = %x, want %x", gotBody, tc.want)
			}
		})
	}
}

func TestGetSandMachineMessagesEnabledRequestEncoding(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	if _, err := client.GetSandMachineMessagesEnabled(context.Background(), "m1"); err != nil {
		t.Fatalf("GetSandMachineMessagesEnabled: %v", err)
	}
	want := []byte{0x0a, 0x02, 'm', '1'}
	if string(gotBody) != string(want) {
		t.Fatalf("request body = %x, want %x", gotBody, want)
	}
}

func TestListSandMachines(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildListSandMachinesResponse())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.ListSandMachines(context.Background())
	if err != nil {
		t.Fatalf("ListSandMachines: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/ListSandMachines"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("request body = %x, want empty", gotBody)
	}
	want := map[string]any{"machines": []any{
		fullSandMachineValues(machineFixtureIDOne, machineFixtureLabelOne, machineFixtureLocalOne, true),
		fullSandMachineValues(machineFixtureIDTwo, machineFixtureLabelTwo, "", false),
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetSandAccessStatus(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildGetSandAccessStatusResponse())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetSandAccessStatus(context.Background())
	if err != nil {
		t.Fatalf("GetSandAccessStatus: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetSandAccessStatus"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("request body = %x, want empty", gotBody)
	}
	want := map[string]any{
		"state":                                 int32(1),
		"purchase_channel":                      int32(2),
		"block_reason":                          int32(6),
		"purchasable_tiers":                     []any{"pro", "super"},
		"is_paid_trial_plan":                    true,
		"unpaid_admin_needs_paid_seat":          true,
		"privacy_disclaimer_required":           true,
		"can_skip_onboarding":                   true,
		"pro_and_super_grok_plans_grant_access": true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetSandTrialClaimStatus(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildGetSandTrialClaimStatusResponse())
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetSandTrialClaimStatus(context.Background())
	if err != nil {
		t.Fatalf("GetSandTrialClaimStatus: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetSandTrialClaimStatus"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	if len(gotBody) != 0 {
		t.Fatalf("request body = %x, want empty", gotBody)
	}
	want := map[string]any{"status": int32(3)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestUpdateSandMachineLabel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		b = wire.AppendBytesField(b, 1, buildSandMachineMessage(machineFixtureIDOne, "renamed", "", true))
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.UpdateSandMachineLabel(context.Background(), machineFixtureIDOne, "renamed")
	if err != nil {
		t.Fatalf("UpdateSandMachineLabel: %v", err)
	}
	want := map[string]any{"machine": fullSandMachineValues(machineFixtureIDOne, "renamed", "", true)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestUpdateSandMachineMessagesEnabled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		b = wire.AppendBytesField(b, 1, buildSandMachineMessage(machineFixtureIDOne, machineFixtureLabelOne, "", true))
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.UpdateSandMachineMessagesEnabled(context.Background(), machineFixtureIDOne, true)
	if err != nil {
		t.Fatalf("UpdateSandMachineMessagesEnabled: %v", err)
	}
	want := map[string]any{"machine": fullSandMachineValues(machineFixtureIDOne, machineFixtureLabelOne, "", true)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetSandMachineMessagesEnabled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte{0x08, 0x01})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetSandMachineMessagesEnabled(context.Background(), machineFixtureIDOne)
	if err != nil {
		t.Fatalf("GetSandMachineMessagesEnabled: %v", err)
	}
	want := map[string]any{"messages_enabled": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestMachineEmptyIDRejected(t *testing.T) {
	client := &Client{}
	ctx := context.Background()
	checks := []func() error{
		func() error { _, err := client.UpdateSandMachineLabel(ctx, "", "x"); return err },
		func() error { _, err := client.UpdateSandMachineMessagesEnabled(ctx, "", true); return err },
		func() error { _, err := client.GetSandMachineMessagesEnabled(ctx, ""); return err },
	}
	for i, check := range checks {
		err := check()
		if err == nil {
			t.Fatalf("check %d: got nil error, want plain error", i)
		}
		var rpcErr *connect.RPCError
		if errors.As(err, &rpcErr) {
			t.Fatalf("check %d: error = %T, want plain error", i, err)
		}
	}
}

func TestMachineRPCTruncated(t *testing.T) {
	cases := []struct {
		name string
		call func(*Client) error
	}{
		{"ListSandMachines", func(c *Client) error { _, err := c.ListSandMachines(context.Background()); return err }},
		{"GetSandAccessStatus", func(c *Client) error { _, err := c.GetSandAccessStatus(context.Background()); return err }},
		{"GetSandTrialClaimStatus", func(c *Client) error { _, err := c.GetSandTrialClaimStatus(context.Background()); return err }},
		{"UpdateSandMachineLabel", func(c *Client) error {
			_, err := c.UpdateSandMachineLabel(context.Background(), "m", "x")
			return err
		}},
		{"UpdateSandMachineMessagesEnabled", func(c *Client) error {
			_, err := c.UpdateSandMachineMessagesEnabled(context.Background(), "m", true)
			return err
		}},
		{"GetSandMachineMessagesEnabled", func(c *Client) error {
			_, err := c.GetSandMachineMessagesEnabled(context.Background(), "m")
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte{0x08}) // truncated varint value
	}))
	defer srv.Close()
	client := newTestClient(srv)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call(client)
			assertRPCError(t, err, tc.name)
			if !strings.Contains(err.Error(), "truncated") {
				t.Fatalf("error = %q, want truncated-payload detail", err.Error())
			}
		})
	}
}

func TestMachineRPCHTTPError(t *testing.T) {
	cases := []struct {
		name string
		call func(*Client) error
	}{
		{"ListSandMachines", func(c *Client) error { _, err := c.ListSandMachines(context.Background()); return err }},
		{"GetSandAccessStatus", func(c *Client) error { _, err := c.GetSandAccessStatus(context.Background()); return err }},
		{"GetSandTrialClaimStatus", func(c *Client) error { _, err := c.GetSandTrialClaimStatus(context.Background()); return err }},
		{"UpdateSandMachineLabel", func(c *Client) error {
			_, err := c.UpdateSandMachineLabel(context.Background(), "m", "x")
			return err
		}},
		{"UpdateSandMachineMessagesEnabled", func(c *Client) error {
			_, err := c.UpdateSandMachineMessagesEnabled(context.Background(), "m", true)
			return err
		}},
		{"GetSandMachineMessagesEnabled", func(c *Client) error {
			_, err := c.GetSandMachineMessagesEnabled(context.Background(), "m")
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
		t.Run(tc.name, func(t *testing.T) {
			assertRPCError(t, tc.call(client), tc.name)
		})
	}
}
