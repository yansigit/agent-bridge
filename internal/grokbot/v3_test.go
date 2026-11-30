package grokbot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func newTestClient(srv *httptest.Server) *Client {
	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	return NewClient(rpc)
}

func TestGetSendStatusCodec(t *testing.T) {
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/GetGrokBotSendStatus" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		var gotAgent, gotMsg, gotSess string
		if err := wire.Decode(body, func(f wire.Field) error {
			switch f.Num {
			case 1:
				gotAgent = string(f.Bytes)
			case 2:
				gotMsg = string(f.Bytes)
			case 3:
				gotSess = string(f.Bytes)
			}
			return nil
		}); err != nil {
			t.Fatalf("decode req: %v", err)
		}
		if gotAgent != "agent-1" || gotMsg != "msg-9" || gotSess != "sess-main" {
			t.Fatalf("unexpected req: agent=%q msg=%q sess=%q", gotAgent, gotMsg, gotSess)
		}

		var resp []byte
		switch mode {
		case "accepted":
			resp = wire.AppendUint64Field(resp, 1, SendStatusAccepted)
			resp = wire.AppendStringField(resp, 2, "entry-42")
			resp = wire.AppendInt64Field(resp, 4, 1700000001234)
			resp = wire.AppendStringField(resp, 99, "unknown-future-field")
		case "rejected":
			resp = wire.AppendUint64Field(resp, 1, SendStatusRejected)
			resp = wire.AppendStringField(resp, 3, "RATE_LIMITED")
		case "unknown-enum":
			resp = wire.AppendUint64Field(resp, 1, 77)
		}
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	client := newTestClient(srv)

	mode = "accepted"
	st, err := client.GetSendStatus(context.Background(), "agent-1", "sess-main", "msg-9")
	if err != nil {
		t.Fatalf("GetSendStatus accepted: %v", err)
	}
	if st.State != "ACCEPTED" || st.StatusCode != SendStatusAccepted || st.EchoEntryID != "entry-42" || st.AcceptedAtMs != 1700000001234 {
		t.Fatalf("unexpected accepted status: %+v", st)
	}

	mode = "rejected"
	st, err = client.GetSendStatus(context.Background(), "agent-1", "sess-main", "msg-9")
	if err != nil {
		t.Fatalf("GetSendStatus rejected: %v", err)
	}
	if st.State != "REJECTED" || st.RejectionCode != "RATE_LIMITED" {
		t.Fatalf("unexpected rejected status: %+v", st)
	}

	mode = "unknown-enum"
	st, err = client.GetSendStatus(context.Background(), "agent-1", "sess-main", "msg-9")
	if err != nil {
		t.Fatalf("GetSendStatus unknown-enum: %v", err)
	}
	if st.State != "77" || st.StatusCode != 77 {
		t.Fatalf("unexpected unknown-enum status: %+v", st)
	}
}

func TestListUserComputersCodec(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/ListGrokBotUserComputers" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if len(body) != 0 {
			t.Fatalf("expected empty request body, got %d bytes", len(body))
		}

		caps := wire.AppendOptionalBoolField(nil, 1, true)
		caps = wire.AppendUint32Field(caps, 2, 4)
		caps = wire.AppendOptionalBoolField(caps, 3, false)

		hello := wire.AppendStringField(nil, 1, "MacBook Pro")
		hello = wire.AppendStringField(hello, 2, "/Users/ada")
		hello = wire.AppendStringField(hello, 3, "/Users/ada/.terminals")
		hello = wire.AppendStringField(hello, 4, "standing")
		hello = wire.AppendBoolField(hello, 5, true)
		hello = wire.AppendStringField(hello, 6, "darwin-arm64")
		hello = wire.AppendBoolField(hello, 7, true)
		hello = wire.AppendBytesField(hello, 8, caps)
		hello = wire.AppendStringField(hello, 77, "unknown-hello-field")

		c1 := wire.AppendStringField(nil, 1, "mach-1")
		c1 = wire.AppendBytesField(c1, 2, hello)
		c1 = wire.AppendInt64Field(c1, 3, 1700000555000)

		c2 := wire.AppendStringField(nil, 1, "mach-2")
		c2 = wire.AppendInt64Field(c2, 3, 1700000111000)

		resp := wire.AppendBytesField(nil, 1, c1)
		resp = wire.AppendBytesField(resp, 1, c2)
		resp = wire.AppendUint64Field(resp, 99, 123)
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	computers, err := client.ListUserComputers(context.Background())
	if err != nil {
		t.Fatalf("ListUserComputers: %v", err)
	}
	if len(computers) != 2 {
		t.Fatalf("len = %d, want 2", len(computers))
	}
	c := computers[0]
	if c.MachineID != "mach-1" || c.LastSeenAtMs != 1700000555000 || c.Hello == nil {
		t.Fatalf("unexpected c[0]: %+v", c)
	}
	if c.Hello.Label != "MacBook Pro" || c.Hello.LocalRoot != "/Users/ada" ||
		c.Hello.TerminalsFolder != "/Users/ada/.terminals" || c.Hello.Standing != "standing" ||
		!c.Hello.Supervised || c.Hello.Variant != "darwin-arm64" || !c.Hello.ServerAuthoritative {
		t.Fatalf("unexpected c[0].Hello: %+v", c.Hello)
	}
	if c.Hello.Capabilities == nil || c.Hello.Capabilities.MessagesOp == nil || !*c.Hello.Capabilities.MessagesOp ||
		c.Hello.Capabilities.MessagesOpGeneration == nil || *c.Hello.Capabilities.MessagesOpGeneration != 4 ||
		c.Hello.Capabilities.LocalStandingGrants == nil || *c.Hello.Capabilities.LocalStandingGrants {
		t.Fatalf("unexpected capabilities: %+v", c.Hello.Capabilities)
	}
	if computers[1].MachineID != "mach-2" || computers[1].Hello != nil {
		t.Fatalf("unexpected c[1]: %+v", computers[1])
	}
}

func TestSandBoxCodecAndNoSecretLeak(t *testing.T) {
	var seenEnsureBodies [][]byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + ServiceGrokBot + "/GetSandBoxRunState":
			if len(body) != 0 {
				t.Fatalf("expected empty GetSandBoxRunState body, got %x", body)
			}
			resp := wire.AppendUint64Field(nil, 1, SandBoxRunStateHibernated)
			resp = wire.AppendOptionalBoolField(resp, 2, true)
			resp = wire.AppendStringField(resp, 99, "ignored-unknown")
			_, _ = w.Write(resp)
		case "/" + ServiceGrokBot + "/EnsureSandBox":
			seenEnsureBodies = append(seenEnsureBodies, body)
			resp := wire.AppendStringField(nil, 1, "us-east")
			resp = wire.AppendStringField(resp, 2, "tenant-1")
			resp = wire.AppendStringField(resp, 3, "pod-9")
			resp = wire.AppendStringField(resp, 4, "SECRET_NET_TOKEN")
			resp = wire.AppendStringField(resp, 5, "SECRET_EXEC_TOKEN")
			resp = wire.AppendStringField(resp, 6, "https://exec.example.com")
			resp = wire.AppendStringField(resp, 7, "https://vnc.example.com/view")
			resp = wire.AppendStringField(resp, 8, "/home/user/.terminals")
			resp = wire.AppendOptionalBoolField(resp, 9, false)
			resp = wire.AppendStringField(resp, 10, "https://gw.example.com")
			resp = wire.AppendStringField(resp, 11, "SECRET_GW_TOKEN")
			resp = wire.AppendStringField(resp, 12, "https://fork.example.com")
			resp = wire.AppendUint64Field(resp, 13, SandBoxRunStateRunning)
			_, _ = w.Write(resp)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := newTestClient(srv)

	rs, err := client.GetSandBoxRunState(context.Background())
	if err != nil {
		t.Fatalf("GetSandBoxRunState: %v", err)
	}
	if rs.RunState != "HIBERNATED" || rs.RunStateCode != SandBoxRunStateHibernated ||
		rs.ImageUpdateAvailable == nil || !*rs.ImageUpdateAvailable {
		t.Fatalf("unexpected GetSandBoxRunState result: %+v", rs)
	}

	info, err := client.EnsureSandBox(context.Background(), false)
	if err != nil {
		t.Fatalf("EnsureSandBox(false): %v", err)
	}
	if len(seenEnsureBodies[0]) != 0 {
		t.Fatalf("expected empty EnsureSandBox(false) request, got %x", seenEnsureBodies[0])
	}
	if info.RunState != "RUNNING" || info.Cluster != "us-east" || info.TenantID != "tenant-1" ||
		info.PodID != "pod-9" || info.VNCURL != "https://vnc.example.com/view" ||
		info.ImageUpdateAvailable == nil || *info.ImageUpdateAvailable {
		t.Fatalf("unexpected EnsureSandBox info: %+v", info)
	}
	rawJSON, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	for _, secret := range []string{"SECRET_NET_TOKEN", "SECRET_EXEC_TOKEN", "SECRET_GW_TOKEN"} {
		if strings.Contains(string(rawJSON), secret) {
			t.Fatalf("SandBoxInfo JSON leaked secret %s: %s", secret, rawJSON)
		}
	}

	_, err = client.EnsureSandBox(context.Background(), true)
	if err != nil {
		t.Fatalf("EnsureSandBox(true): %v", err)
	}
	var gotWake bool
	_ = wire.Decode(seenEnsureBodies[1], func(f wire.Field) error {
		if f.Num == 2 {
			gotWake = f.Varint != 0
		}
		return nil
	})
	if !gotWake {
		t.Fatalf("expected EnsureSandBox(true) to set field 2 wake=true, got %x", seenEnsureBodies[1])
	}
}
