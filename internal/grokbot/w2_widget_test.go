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

func assertRPCError(t *testing.T, err error, method string) {
	t.Helper()
	var re *connect.RPCError
	if !errors.As(err, &re) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	want := ServiceGrokBot + "/" + method
	if re.RPC != want {
		t.Fatalf("unexpected RPC name: got %q want %q", re.RPC, want)
	}
}

func testWidgetRPC(t *testing.T, method string, wantReq []byte, call func(context.Context, *Client) (AckResult, error)) {
	t.Helper()

	t.Run(method+"/request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			refusal := wire.AppendStringField(nil, 1, "RATE_LIMITED")
			refusal = wire.AppendStringField(refusal, 2, "slow down")
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendBytesField(resp, 2, refusal)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		res, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if !res.Accepted {
			t.Fatalf("expected accepted")
		}
		if res.Refusal == nil || res.Refusal.FailureCode != "RATE_LIMITED" || res.Refusal.Message != "slow down" {
			t.Fatalf("unexpected refusal: %+v", res.Refusal)
		}
	})

	t.Run(method+"/absent_optional_refusal", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		}))
		defer srv.Close()

		res, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if !res.Accepted || res.Refusal != nil {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run(method+"/truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Field 1, wire type bytes, declares length 5 but supplies one byte.
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run(method+"/http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestW2WidgetRPCs(t *testing.T) {
	respondReq := wire.AppendStringField(nil, 1, "agent-1")
	respondReq = wire.AppendStringField(respondReq, 2, "entry-2")
	respondReq = wire.AppendStringField(respondReq, 3, "yes")
	respondReq = wire.AppendStringField(respondReq, 4, "sess-3")
	testWidgetRPC(t, "RespondGrokBotWidget", respondReq, func(ctx context.Context, c *Client) (AckResult, error) {
		return c.RespondWidget(ctx, "agent-1", "sess-3", "entry-2", "yes")
	})

	dismissReq := wire.AppendStringField(nil, 1, "agent-1")
	dismissReq = wire.AppendStringField(dismissReq, 2, "entry-2")
	dismissReq = wire.AppendStringField(dismissReq, 3, "sess-3")
	testWidgetRPC(t, "DismissGrokBotWidget", dismissReq, func(ctx context.Context, c *Client) (AckResult, error) {
		return c.DismissWidget(ctx, "agent-1", "sess-3", "entry-2")
	})

	submitReq := wire.AppendStringField(nil, 1, "agent-1")
	submitReq = wire.AppendStringField(submitReq, 2, "entry-2")
	submitReq = wire.AppendStringField(submitReq, 3, "s3cr3t")
	submitReq = wire.AppendStringField(submitReq, 4, "sess-3")
	testWidgetRPC(t, "SubmitGrokBotSecret", submitReq, func(ctx context.Context, c *Client) (AckResult, error) {
		return c.SubmitSecret(ctx, "agent-1", "sess-3", "entry-2", "s3cr3t")
	})
}

func TestW2WidgetValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()

	cases := []struct {
		name string
		call func() error
	}{
		{"respond missing agent", func() error {
			_, err := c.RespondWidget(ctx, "", "sess", "entry", "v")
			return err
		}},
		{"respond missing entry", func() error {
			_, err := c.RespondWidget(ctx, "agent", "sess", "", "v")
			return err
		}},
		{"dismiss missing agent", func() error {
			_, err := c.DismissWidget(ctx, "", "sess", "entry")
			return err
		}},
		{"dismiss missing entry", func() error {
			_, err := c.DismissWidget(ctx, "agent", "sess", "")
			return err
		}},
		{"submit missing agent", func() error {
			_, err := c.SubmitSecret(ctx, "", "sess", "entry", "v")
			return err
		}},
		{"submit missing entry", func() error {
			_, err := c.SubmitSecret(ctx, "agent", "sess", "", "v")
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
