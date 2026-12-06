package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/wire"
)

func buildCLISandMachine(machineID, label, localTool string, enabled bool) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, machineID)
	b = wire.AppendStringField(b, 2, label)
	b = wire.AppendStringField(b, 3, localTool)
	b = wire.AppendBoolField(b, 4, enabled)
	return b
}

func buildCLIListSandMachinesFixture() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLISandMachine("machine-1", "Workstation", "/home/ada", true))
	b = wire.AppendBytesField(b, 1, buildCLISandMachine("machine-2", "Laptop", "", false))
	return b
}

func buildCLISandAccessFixture() []byte {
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
	return b
}

func buildCLISandTrialFixture() []byte {
	return wire.AppendInt64Field(nil, 1, 3)
}

func buildCLIUpdateMachineFixture(machineID, label string, enabled bool) []byte {
	return wire.AppendBytesField(nil, 1, buildCLISandMachine(machineID, label, "", enabled))
}

func TestCLIMachine(t *testing.T) {
	var lastListBody, lastAccessBody, lastTrialBody, lastLabelBody, lastSetBody, lastGetBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + dashboard.ServiceDashboard + "/ListSandMachines":
			lastListBody = body
			_, _ = w.Write(buildCLIListSandMachinesFixture())
		case "/" + dashboard.ServiceDashboard + "/GetSandAccessStatus":
			lastAccessBody = body
			_, _ = w.Write(buildCLISandAccessFixture())
		case "/" + dashboard.ServiceDashboard + "/GetSandTrialClaimStatus":
			lastTrialBody = body
			_, _ = w.Write(buildCLISandTrialFixture())
		case "/" + dashboard.ServiceDashboard + "/UpdateSandMachineLabel":
			lastLabelBody = body
			_, _ = w.Write(buildCLIUpdateMachineFixture("machine-1", "Renamed", true))
		case "/" + dashboard.ServiceDashboard + "/UpdateSandMachineMessagesEnabled":
			lastSetBody = body
			_, _ = w.Write(buildCLIUpdateMachineFixture("machine-1", "Workstation", true))
		case "/" + dashboard.ServiceDashboard + "/GetSandMachineMessagesEnabled":
			lastGetBody = body
			_, _ = w.Write([]byte{0x08, 0x01})
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	ctx := context.Background()

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "list"}, opts); code != 0 {
		t.Fatalf("machine list exited %d: %s", code, errBuf.String())
	}
	if len(lastListBody) != 0 {
		t.Fatalf("machine list sent body %x, want empty", lastListBody)
	}
	for _, want := range []string{"machines[0].machine_id: machine-1", "Workstation", "/home/ada", "messages_enabled: true", "machines[1].machine_id: machine-2"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("machine list output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "access"}, opts); code != 0 {
		t.Fatalf("machine access exited %d: %s", code, errBuf.String())
	}
	if len(lastAccessBody) != 0 {
		t.Fatalf("machine access sent body %x, want empty", lastAccessBody)
	}
	for _, want := range []string{"state: 1", "purchase_channel: 2", "block_reason: 6", "purchasable_tiers[0]: pro"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("machine access output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "trial", "--json"}, opts); code != 0 {
		t.Fatalf("machine trial exited %d: %s", code, errBuf.String())
	}
	if len(lastTrialBody) != 0 {
		t.Fatalf("machine trial sent body %x, want empty", lastTrialBody)
	}
	var trial map[string]any
	if err := json.Unmarshal(out.Bytes(), &trial); err != nil {
		t.Fatalf("decode machine trial json: %v\n%s", err, out.String())
	}
	if trial["status"].(float64) != 3 {
		t.Fatalf("status = %v, want 3", trial["status"])
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "label", "m1", "--label", "hello"}, opts); code != 0 {
		t.Fatalf("machine label exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x0a, 0x02, 'm', '1', 0x12, 0x05, 'h', 'e', 'l', 'l', 'o'}; string(lastLabelBody) != string(want) {
		t.Fatalf("machine label body = %x, want %x", lastLabelBody, want)
	}
	if !strings.Contains(out.String(), "updated machine m1 label") || !strings.Contains(out.String(), "Renamed") {
		t.Fatalf("machine label output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "label", "m1", "--label", "hello", "--json"}, opts); code != 0 {
		t.Fatalf("machine label --json exited %d: %s", code, errBuf.String())
	}
	var labelRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &labelRes); err != nil {
		t.Fatalf("decode machine label json: %v\n%s", err, out.String())
	}
	machine, _ := labelRes["machine"].(map[string]any)
	if machine["label"] != "Renamed" {
		t.Fatalf("unexpected machine label response: %#v", labelRes)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "messages", "set", "m1", "--enabled=true"}, opts); code != 0 {
		t.Fatalf("machine messages set true exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x0a, 0x02, 'm', '1', 0x10, 0x01}; string(lastSetBody) != string(want) {
		t.Fatalf("machine messages set true body = %x, want %x", lastSetBody, want)
	}
	if !strings.Contains(out.String(), "updated machine m1 messages_enabled=true") {
		t.Fatalf("machine messages set output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "messages", "set", "m1", "--enabled=false"}, opts); code != 0 {
		t.Fatalf("machine messages set false exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x0a, 0x02, 'm', '1'}; string(lastSetBody) != string(want) {
		t.Fatalf("machine messages set false body = %x, want %x", lastSetBody, want)
	}
	if !strings.Contains(out.String(), "updated machine m1 messages_enabled=false") {
		t.Fatalf("machine messages set false output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "messages", "get", "m1"}, opts); code != 0 {
		t.Fatalf("machine messages get exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x0a, 0x02, 'm', '1'}; string(lastGetBody) != string(want) {
		t.Fatalf("machine messages get body = %x, want %x", lastGetBody, want)
	}
	if !strings.Contains(out.String(), "messages_enabled: true") {
		t.Fatalf("machine messages get output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"machine", "messages", "get", "m1", "--json"}, opts); code != 0 {
		t.Fatalf("machine messages get --json exited %d: %s", code, errBuf.String())
	}
	var getRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &getRes); err != nil {
		t.Fatalf("decode machine messages get json: %v\n%s", err, out.String())
	}
	if getRes["messages_enabled"] != true {
		t.Fatalf("unexpected messages get response: %#v", getRes)
	}
}

func TestCLIMachineUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"machine"},
		{"machine", "bogus"},
		{"machine", "list", "extra"},
		{"machine", "access", "extra"},
		{"machine", "trial", "extra"},
		{"machine", "label"},
		{"machine", "label", "m1"},
		{"machine", "label", "", "--label", "x"},
		{"machine", "messages"},
		{"machine", "messages", "bogus", "m1"},
		{"machine", "messages", "get"},
		{"machine", "messages", "get", ""},
		{"machine", "messages", "set", "m1"},
		{"machine", "messages", "set", "m1", "--enabled=maybe"},
		{"machine", "messages", "set", "", "--enabled=true"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
		if errBuf.Len() == 0 {
			t.Fatalf("%v produced no stderr", args)
		}
	}
}

func TestCLIMachineRPCError(t *testing.T) {
	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"machine", "list"}, "ListSandMachines"},
		{[]string{"machine", "access"}, "GetSandAccessStatus"},
		{[]string{"machine", "trial"}, "GetSandTrialClaimStatus"},
		{[]string{"machine", "label", "m1", "--label", "x"}, "UpdateSandMachineLabel"},
		{[]string{"machine", "messages", "set", "m1", "--enabled=true"}, "UpdateSandMachineMessagesEnabled"},
		{[]string{"machine", "messages", "get", "m1"}, "GetSandMachineMessagesEnabled"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		if out.Len() != 0 {
			t.Fatalf("%v wrote stdout on RPC error: %q", tc.args, out.String())
		}
		errStr := errBuf.String()
		if !strings.HasPrefix(errStr, "error: ") {
			t.Fatalf("%v stderr should start with \"error: \": %q", tc.args, errStr)
		}
		if !strings.Contains(errStr, "aiserver.v1.DashboardService/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
	}
}

func TestCLIMachineNeverPrintsToken(t *testing.T) {
	const token = "SECRET_TOKEN_SENTINEL"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + dashboard.ServiceDashboard + "/ListSandMachines":
			_, _ = w.Write(buildCLIListSandMachinesFixture())
		case "/" + dashboard.ServiceDashboard + "/GetSandAccessStatus":
			_, _ = w.Write(buildCLISandAccessFixture())
		case "/" + dashboard.ServiceDashboard + "/GetSandTrialClaimStatus":
			_, _ = w.Write(buildCLISandTrialFixture())
		case "/" + dashboard.ServiceDashboard + "/GetSandMachineMessagesEnabled":
			_, _ = w.Write([]byte{0x08, 0x01})
		default:
			_, _ = w.Write(buildCLIUpdateMachineFixture("machine-1", "x", true))
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, token, &out, &errBuf)
	commands := [][]string{
		{"machine", "list", "--json"},
		{"machine", "access", "--json"},
		{"machine", "trial", "--json"},
		{"machine", "label", "m1", "--label", "x", "--json"},
		{"machine", "messages", "set", "m1", "--enabled=true", "--json"},
		{"machine", "messages", "get", "m1", "--json"},
	}
	for _, args := range commands {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, errBuf.String())
		}
		if strings.Contains(out.String(), token) || strings.Contains(errBuf.String(), token) {
			t.Fatalf("%v leaked auth token:\nstdout: %s\nstderr: %s", args, out.String(), errBuf.String())
		}
	}
}
