package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func TestW2PutGrokBotMemoryShard(t *testing.T) {
	logs := map[string]string{
		"zeta":  "log-z",
		"alpha": "log-a",
	}
	var folder []byte
	folder = wire.AppendStringField(folder, 1, "PROFILE_BODY")
	folder = wire.AppendBytesField(folder, 2, encodeStringMapEntry("alpha", "log-a"))
	folder = wire.AppendBytesField(folder, 2, encodeStringMapEntry("zeta", "log-z"))
	wantReq := wire.AppendStringField(nil, 1, "agent-1")
	wantReq = wire.AppendBytesField(wantReq, 2, folder)

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/PutGrokBotMemoryShard" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(wire.AppendUint32Field(nil, 1, 9))
		}))
		defer srv.Close()

		version, err := newTestClient(srv).PutMemoryShard(context.Background(), "agent-1", "PROFILE_BODY", logs)
		if err != nil {
			t.Fatalf("PutMemoryShard: %v", err)
		}
		if version != 9 {
			t.Fatalf("unexpected version: got %d want 9", version)
		}
	})

	t.Run("logs_only_no_profile", func(t *testing.T) {
		onlyLogs := map[string]string{"day1": "entry"}
		var folder []byte
		folder = wire.AppendBytesField(folder, 2, encodeStringMapEntry("day1", "entry"))
		want := wire.AppendStringField(nil, 1, "agent-1")
		want = wire.AppendBytesField(want, 2, folder)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, want) {
				t.Errorf("unexpected request bytes: got %x want %x", body, want)
			}
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		version, err := newTestClient(srv).PutMemoryShard(context.Background(), "agent-1", "", onlyLogs)
		if err != nil {
			t.Fatalf("PutMemoryShard: %v", err)
		}
		if version != 0 {
			t.Fatalf("expected zero version for empty response, got %d", version)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).PutMemoryShard(context.Background(), "agent-1", "", logs)
		assertRPCError(t, err, "PutGrokBotMemoryShard")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).PutMemoryShard(context.Background(), "agent-1", "", logs)
		assertRPCError(t, err, "PutGrokBotMemoryShard")
	})
}

func TestW2DeleteGrokBotAgentAutomation(t *testing.T) {
	wantReq := wire.AppendStringField(nil, 1, "agent-1")
	wantReq = wire.AppendStringField(wantReq, 2, "auto-1")
	wantReq = wire.AppendOptionalStringField(wantReq, 3, "America/Chicago")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/DeleteGrokBotAgentAutomation" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			a1 := wire.AppendStringField(nil, 1, "auto-2")
			a1 = wire.AppendStringField(a1, 2, `{"name":"weekly-digest","enabled":true}`)
			a2 := wire.AppendStringField(nil, 1, "auto-3")
			resp := wire.AppendBytesField(nil, 1, a1)
			resp = wire.AppendBytesField(resp, 1, a2)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		autos, err := newTestClient(srv).DeleteAgentAutomation(context.Background(), "agent-1", "auto-1", "America/Chicago")
		if err != nil {
			t.Fatalf("DeleteAgentAutomation: %v", err)
		}
		if len(autos) != 2 || autos[0].AutomationID != "auto-2" || autos[1].AutomationID != "auto-3" {
			t.Fatalf("unexpected automations: %+v", autos)
		}
		if autos[0].Record["name"] != "weekly-digest" {
			t.Fatalf("unexpected record: %+v", autos[0].Record)
		}
	})

	t.Run("absent_optional_time_zone", func(t *testing.T) {
		want := wire.AppendStringField(nil, 1, "agent-1")
		want = wire.AppendStringField(want, 2, "auto-1")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, want) {
				t.Errorf("unexpected request bytes: got %x want %x", body, want)
			}
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		autos, err := newTestClient(srv).DeleteAgentAutomation(context.Background(), "agent-1", "auto-1", "")
		if err != nil {
			t.Fatalf("DeleteAgentAutomation: %v", err)
		}
		if len(autos) != 0 {
			t.Fatalf("expected no automations, got %+v", autos)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).DeleteAgentAutomation(context.Background(), "agent-1", "auto-1", "")
		assertRPCError(t, err, "DeleteGrokBotAgentAutomation")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).DeleteAgentAutomation(context.Background(), "agent-1", "auto-1", "")
		assertRPCError(t, err, "DeleteGrokBotAgentAutomation")
	})
}

func TestW2SetGrokBotAgentAutomationEnabled(t *testing.T) {
	t.Run("disable_emits_false_and_full_response", func(t *testing.T) {
		wantReq := wire.AppendStringField(nil, 1, "agent-1")
		wantReq = wire.AppendStringField(wantReq, 2, "auto-1")
		wantReq = wire.AppendOptionalBoolField(wantReq, 3, false)
		wantReq = wire.AppendOptionalStringField(wantReq, 4, "UTC")

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/SetGrokBotAgentAutomationEnabled" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			a := wire.AppendStringField(nil, 1, "auto-1")
			a = wire.AppendStringField(a, 2, `{"name":"daily-sync","enabled":false}`)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))
		}))
		defer srv.Close()

		autos, err := newTestClient(srv).SetAgentAutomationEnabled(context.Background(), "agent-1", "auto-1", false, "UTC")
		if err != nil {
			t.Fatalf("SetAgentAutomationEnabled: %v", err)
		}
		if len(autos) != 1 || autos[0].AutomationID != "auto-1" {
			t.Fatalf("unexpected automations: %+v", autos)
		}
		if enabled, _ := autos[0].Record["enabled"].(bool); enabled {
			t.Fatalf("expected disabled automation, got %+v", autos[0].Record)
		}
	})

	t.Run("enable_without_time_zone", func(t *testing.T) {
		wantReq := wire.AppendStringField(nil, 1, "agent-1")
		wantReq = wire.AppendStringField(wantReq, 2, "auto-1")
		wantReq = wire.AppendOptionalBoolField(wantReq, 3, true)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		autos, err := newTestClient(srv).SetAgentAutomationEnabled(context.Background(), "agent-1", "auto-1", true, "")
		if err != nil {
			t.Fatalf("SetAgentAutomationEnabled: %v", err)
		}
		if len(autos) != 0 {
			t.Fatalf("expected no automations, got %+v", autos)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).SetAgentAutomationEnabled(context.Background(), "agent-1", "auto-1", true, "")
		assertRPCError(t, err, "SetGrokBotAgentAutomationEnabled")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).SetAgentAutomationEnabled(context.Background(), "agent-1", "auto-1", true, "")
		assertRPCError(t, err, "SetGrokBotAgentAutomationEnabled")
	})
}

func TestW2MemoryAutomationValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()

	cases := []struct {
		name string
		call func() error
	}{
		{"put missing agent", func() error {
			_, err := c.PutMemoryShard(ctx, "", "profile", nil)
			return err
		}},
		{"delete missing agent", func() error {
			_, err := c.DeleteAgentAutomation(ctx, "", "auto-1", "")
			return err
		}},
		{"delete missing automation", func() error {
			_, err := c.DeleteAgentAutomation(ctx, "agent-1", "", "")
			return err
		}},
		{"set missing agent", func() error {
			_, err := c.SetAgentAutomationEnabled(ctx, "", "auto-1", true, "")
			return err
		}},
		{"set missing automation", func() error {
			_, err := c.SetAgentAutomationEnabled(ctx, "agent-1", "", true, "")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatalf("expected validation error")
			}
			var re *connect.RPCError
			if errors.As(err, &re) {
				t.Fatalf("validation error must not be an RPCError: %v", err)
			}
		})
	}
}
