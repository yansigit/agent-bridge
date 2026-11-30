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

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func newTestCLIClient(srv *httptest.Server) *grokbot.Client {
	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	return grokbot.NewClient(rpc)
}

func TestCLIStatusCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "helper")))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-1", "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotSendStatus":
			var agentID, msgID, sessID string
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					agentID = string(f.Bytes)
				case 2:
					msgID = string(f.Bytes)
				case 3:
					sessID = string(f.Bytes)
				}
				return nil
			})
			switch msgID {
			case "msg-ok":
				if agentID != "" || sessID != "" {
					t.Fatalf("unexpected agent/session without --bot: %q / %q", agentID, sessID)
				}
				resp := wire.AppendUint64Field(nil, 1, grokbot.SendStatusAccepted)
				resp = wire.AppendStringField(resp, 2, "entry-77")
				resp = wire.AppendInt64Field(resp, 4, 1700000000000)
				_, _ = w.Write(resp)
			case "msg-refused":
				if agentID != "agent-1" || sessID != "sess-main" {
					t.Fatalf("unexpected agent/session with --bot: %q / %q", agentID, sessID)
				}
				resp := wire.AppendUint64Field(nil, 1, grokbot.SendStatusRejected)
				resp = wire.AppendStringField(resp, 3, "POLICY_REFUSED")
				_, _ = w.Write(resp)
			default:
				resp := wire.AppendUint64Field(nil, 1, grokbot.SendStatusPending)
				_, _ = w.Write(resp)
			}
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), ConfigPath: filepath.Join(t.TempDir(), "config.json"), Stdout: &out, Stderr: &errBuf}

	if code := Run(context.Background(), []string{"status"}, opts); code != 2 {
		t.Fatalf("status missing arg exited %d, want 2", code)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"status", "msg-ok"}, opts); code != 0 {
		t.Fatalf("status msg-ok exited %d: %s", code, errBuf.String())
	}
	got := out.String()
	if !strings.Contains(got, "message_id: msg-ok") || !strings.Contains(got, "state: ACCEPTED") || !strings.Contains(got, "echo_entry_id: entry-77") {
		t.Fatalf("unexpected status output:\n%s", got)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"status", "--bot", "helper", "--json", "msg-refused"}, opts); code != 0 {
		t.Fatalf("status --json exited %d: %s", code, errBuf.String())
	}
	var st grokbot.SendStatus
	if err := json.Unmarshal(out.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal status json: %v", err)
	}
	if st.AgentID != "agent-1" || st.SessionID != "sess-main" || st.State != "REJECTED" || st.RejectionCode != "POLICY_REFUSED" {
		t.Fatalf("unexpected status json: %+v", st)
	}
}

func TestCLIComputersCommand(t *testing.T) {
	var empty bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+grokbot.ServiceGrokBot+"/ListGrokBotUserComputers" {
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
		if empty {
			_, _ = w.Write(nil)
			return
		}
		caps := wire.AppendOptionalBoolField(nil, 1, true)
		caps = wire.AppendUint32Field(caps, 2, 2)
		hello := wire.AppendStringField(nil, 1, "workstation")
		hello = wire.AppendStringField(hello, 2, "/home/ada")
		hello = wire.AppendStringField(hello, 4, "standing")
		hello = wire.AppendBoolField(hello, 5, true)
		hello = wire.AppendStringField(hello, 6, "linux-x64")
		hello = wire.AppendBytesField(hello, 8, caps)

		comp := wire.AppendStringField(nil, 1, "machine-abc")
		comp = wire.AppendBytesField(comp, 2, hello)
		comp = wire.AppendInt64Field(comp, 3, 1700000005000)
		_, _ = w.Write(wire.AppendBytesField(nil, 1, comp))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), ConfigPath: filepath.Join(t.TempDir(), "config.json"), Stdout: &out, Stderr: &errBuf}

	if code := Run(context.Background(), []string{"computers", "extra"}, opts); code != 2 {
		t.Fatalf("computers extra arg exited %d, want 2", code)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"computers"}, opts); code != 0 {
		t.Fatalf("computers exited %d: %s", code, errBuf.String())
	}
	for _, want := range []string{"workstation", "machine-abc", "linux-x64", "standing", "true", "/home/ada"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("computers output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	if code := Run(context.Background(), []string{"computers", "--json"}, opts); code != 0 {
		t.Fatalf("computers --json exited %d: %s", code, errBuf.String())
	}
	var list []grokbot.UserComputerPresence
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal computers json: %v", err)
	}
	if len(list) != 1 || list[0].MachineID != "machine-abc" || list[0].Hello == nil || list[0].Hello.Variant != "linux-x64" {
		t.Fatalf("unexpected computers json: %+v", list)
	}

	empty = true
	out.Reset()
	if code := Run(context.Background(), []string{"computers", "--json"}, opts); code != 0 {
		t.Fatalf("computers empty --json exited %d", code)
	}
	if strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("expected empty JSON array [], got %q", out.String())
	}
}

func TestCLISandboxCommand(t *testing.T) {
	var runState uint64 = grokbot.SandBoxRunStateHibernated
	var runStateNotFound bool
	var vncURL string
	var ensureCalls int
	var ensureBodies [][]byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			a1 := encodeTestAgent("id-1", "agent-box", "boxbot")
			a2 := wire.AppendStringField(nil, 1, "id-2")
			a2 = wire.AppendStringField(a2, 3, "tempbot")
			a2 = wire.AppendStringField(a2, 12, "agent-temp")
			a2 = wire.AppendStringField(a2, 13, "temporal")
			resp := wire.AppendBytesField(nil, 1, a1)
			resp = wire.AppendBytesField(resp, 1, a2)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-box", "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/GetSandBoxRunState":
			if runStateNotFound {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"unimplemented","message":"not implemented"}`))
				return
			}
			resp := wire.AppendUint64Field(nil, 1, runState)
			resp = wire.AppendOptionalBoolField(resp, 2, true)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/EnsureSandBox":
			ensureCalls++
			ensureBodies = append(ensureBodies, body)
			resp := wire.AppendStringField(nil, 1, "us-west")
			resp = wire.AppendStringField(resp, 2, "t-1")
			resp = wire.AppendStringField(resp, 3, "pod-1")
			resp = wire.AppendStringField(resp, 4, "TOP_SECRET_NET_TOKEN")
			resp = wire.AppendStringField(resp, 5, "TOP_SECRET_EXEC_TOKEN")
			if vncURL != "" {
				resp = wire.AppendStringField(resp, 7, vncURL)
			}
			resp = wire.AppendStringField(resp, 11, "TOP_SECRET_GW_TOKEN")
			resp = wire.AppendUint64Field(resp, 13, grokbot.SandBoxRunStateRunning)
			_, _ = w.Write(resp)
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), ConfigPath: filepath.Join(t.TempDir(), "config.json"), Stdout: &out, Stderr: &errBuf}

	if code := Run(context.Background(), []string{"sandbox"}, opts); code != 2 {
		t.Fatalf("sandbox missing arg exited %d, want 2", code)
	}

	// 1. HIBERNATED does not invoke EnsureSandBox.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"sandbox", "boxbot"}, opts); code != 0 {
		t.Fatalf("sandbox hibernated exited %d: %s", code, errBuf.String())
	}
	if ensureCalls != 0 {
		t.Fatalf("expected 0 EnsureSandBox calls when HIBERNATED, got %d", ensureCalls)
	}
	if !strings.Contains(out.String(), "run_state: HIBERNATED") || strings.Contains(out.String(), "vnc_url:") {
		t.Fatalf("unexpected hibernated output:\n%s", out.String())
	}

	// 2. RUNNING calls EnsureSandBox(wake=false), prints vnc_url when present, and never leaks tokens.
	runState = grokbot.SandBoxRunStateRunning
	vncURL = "https://vnc.example.com/desktop"
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"sandbox", "--json", "boxbot"}, opts); code != 0 {
		t.Fatalf("sandbox running --json exited %d: %s", code, errBuf.String())
	}
	if ensureCalls != 1 || len(ensureBodies[0]) != 0 {
		t.Fatalf("expected 1 empty EnsureSandBox call, got calls=%d body=%x", ensureCalls, ensureBodies)
	}
	for _, secret := range []string{"TOP_SECRET_NET_TOKEN", "TOP_SECRET_EXEC_TOKEN", "TOP_SECRET_GW_TOKEN"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("sandbox output leaked %s:\n%s", secret, out.String())
		}
	}
	var report SandboxReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal sandbox json: %v", err)
	}
	if report.RunState != "RUNNING" || report.VNCURL != vncURL || report.PodID != "pod-1" || report.Source != "GetSandBoxRunState+EnsureSandBox" {
		t.Fatalf("unexpected sandbox report: %+v", report)
	}

	// 3. Fallback when GetSandBoxRunState is unimplemented.
	runStateNotFound = true
	vncURL = ""
	out.Reset()
	if code := Run(context.Background(), []string{"sandbox", "boxbot"}, opts); code != 0 {
		t.Fatalf("sandbox fallback exited %d: %s", code, errBuf.String())
	}
	if ensureCalls != 2 || !strings.Contains(out.String(), "run_state: RUNNING") || strings.Contains(out.String(), "vnc_url:") {
		t.Fatalf("unexpected fallback output (calls=%d):\n%s", ensureCalls, out.String())
	}

	// 4. Temporal bot skips EnsureSandBox even when GetSandBoxRunState says RUNNING.
	runStateNotFound = false
	out.Reset()
	if code := Run(context.Background(), []string{"sandbox", "tempbot"}, opts); code != 0 {
		t.Fatalf("sandbox tempbot exited %d: %s", code, errBuf.String())
	}
	if ensureCalls != 2 || !strings.Contains(out.String(), "temporal harness") {
		t.Fatalf("unexpected tempbot output (calls=%d):\n%s", ensureCalls, out.String())
	}
}
