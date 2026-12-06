package grokbot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func TestW2PutGrokBotSecret(t *testing.T) {
	wantReq := wire.AppendStringField(nil, 1, "agent-1")
	wantReq = wire.AppendStringField(wantReq, 2, "API_KEY")
	wantReq = wire.AppendStringField(wantReq, 3, "service key")
	wantReq = wire.AppendStringField(wantReq, 4, "s3cr3t-value")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/PutGrokBotSecret" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			sec := wire.AppendStringField(nil, 1, "API_KEY")
			sec = wire.AppendStringField(sec, 2, "service key")
			sec = wire.AppendInt64Field(sec, 3, 1700000000000)
			sec = wire.AppendInt64Field(sec, 4, 1800000000000)
			// Hypothetical unknown field carrying a value must never be decoded.
			sec = wire.AppendStringField(sec, 5, "SHOULD_NEVER_BE_DECODED")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, sec))
		}))
		defer srv.Close()

		meta, err := newTestClient(srv).PutSecret(context.Background(), "agent-1", "API_KEY", "service key", "s3cr3t-value")
		if err != nil {
			t.Fatalf("PutSecret: %v", err)
		}
		if meta.Name != "API_KEY" || meta.Description != "service key" || meta.CreatedAtMs != 1700000000000 || meta.UpdatedAtMs != 1800000000000 {
			t.Fatalf("unexpected metadata: %+v", meta)
		}
		raw, _ := json.Marshal(meta)
		if strings.Contains(string(raw), "SHOULD_NEVER_BE_DECODED") || strings.Contains(string(raw), "s3cr3t-value") {
			t.Fatalf("secret value leaked into metadata: %s", raw)
		}
	})

	t.Run("absent_optional_fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/PutGrokBotSecret" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			sec := wire.AppendStringField(nil, 1, "API_KEY")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, sec))
		}))
		defer srv.Close()

		meta, err := newTestClient(srv).PutSecret(context.Background(), "agent-1", "API_KEY", "", "v")
		if err != nil {
			t.Fatalf("PutSecret: %v", err)
		}
		if meta.Name != "API_KEY" || meta.Description != "" || meta.CreatedAtMs != 0 || meta.UpdatedAtMs != 0 {
			t.Fatalf("unexpected metadata: %+v", meta)
		}
	})

	t.Run("optional_id_omitted", func(t *testing.T) {
		want := wire.AppendStringField(nil, 2, "API_KEY")
		want = wire.AppendStringField(want, 4, "v")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/PutGrokBotSecret" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, want) {
				t.Errorf("unexpected request bytes: got %x want %x", body, want)
			}
			_, _ = w.Write(wire.AppendBytesField(nil, 1, wire.AppendStringField(nil, 1, "API_KEY")))
		}))
		defer srv.Close()

		if _, err := newTestClient(srv).PutSecret(context.Background(), "", "API_KEY", "", "v"); err != nil {
			t.Fatalf("PutSecret: %v", err)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).PutSecret(context.Background(), "agent-1", "API_KEY", "", "v")
		assertRPCError(t, err, "PutGrokBotSecret")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).PutSecret(context.Background(), "agent-1", "API_KEY", "", "v")
		assertRPCError(t, err, "PutGrokBotSecret")
	})
}

func TestW2DeleteGrokBotSecret(t *testing.T) {
	wantReq := wire.AppendStringField(nil, 1, "agent-1")
	wantReq = wire.AppendStringField(wantReq, 2, "API_KEY")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/DeleteGrokBotSecret" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			// Empty response; an unknown field must still decode cleanly.
			_, _ = w.Write(wire.AppendStringField(nil, 9, "ignored"))
		}))
		defer srv.Close()

		if err := newTestClient(srv).DeleteSecret(context.Background(), "agent-1", "API_KEY"); err != nil {
			t.Fatalf("DeleteSecret: %v", err)
		}
	})

	t.Run("absent_optional_id", func(t *testing.T) {
		want := wire.AppendStringField(nil, 2, "API_KEY")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/DeleteGrokBotSecret" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, want) {
				t.Errorf("unexpected request bytes: got %x want %x", body, want)
			}
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		if err := newTestClient(srv).DeleteSecret(context.Background(), "", "API_KEY"); err != nil {
			t.Fatalf("DeleteSecret: %v", err)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		err := newTestClient(srv).DeleteSecret(context.Background(), "agent-1", "API_KEY")
		assertRPCError(t, err, "DeleteGrokBotSecret")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		err := newTestClient(srv).DeleteSecret(context.Background(), "agent-1", "API_KEY")
		assertRPCError(t, err, "DeleteGrokBotSecret")
	})
}

func TestW2SecretValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()

	cases := []struct {
		name string
		call func() error
	}{
		{"put missing name", func() error {
			_, err := c.PutSecret(ctx, "agent", "", "", "v")
			return err
		}},
		{"put missing value", func() error {
			_, err := c.PutSecret(ctx, "agent", "name", "", "")
			return err
		}},
		{"delete missing name", func() error {
			return c.DeleteSecret(ctx, "agent", "")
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
