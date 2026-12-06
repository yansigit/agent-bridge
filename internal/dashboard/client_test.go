package dashboard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
)

func newTestClient(srv *httptest.Server) *Client {
	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	return NewClient(rpc)
}

func TestCallRequestPath(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceDashboard+"/GetSandUsageStatus" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		gotBody = body
		_, _ = w.Write([]byte{0x08, 0x01}) // trivial payload: field 1 varint 1
	}))
	defer srv.Close()

	client := newTestClient(srv)
	resp, err := client.call(context.Background(), "GetSandUsageStatus", []byte{0x08, 0x2a})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if string(gotBody) != "\x08\x2a" {
		t.Fatalf("request body = %x, want 082a", gotBody)
	}
	if string(resp) != "\x08\x01" {
		t.Fatalf("response body = %x, want 0801", resp)
	}
}

func TestCallRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	_, err := client.call(context.Background(), "GetHardLimit", nil)
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetHardLimit" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetHardLimit")
	}
	if rpcErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("StatusCode = %d, want %d", rpcErr.StatusCode, http.StatusInternalServerError)
	}
	if rpcErr.Code != "internal" || rpcErr.Message != "boom" {
		t.Fatalf("unexpected error fields: %+v", rpcErr)
	}
}

func TestDecodeErr(t *testing.T) {
	if got := decodeErr("GetMe", nil); got != nil {
		t.Fatalf("decodeErr(nil) = %v, want nil", got)
	}

	err := decodeErr("GetMe", errors.New("bad payload"))
	var rpcErr *connect.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *connect.RPCError, got %T: %v", err, err)
	}
	if rpcErr.RPC != "aiserver.v1.DashboardService/GetMe" {
		t.Fatalf("RPC = %q, want %q", rpcErr.RPC, "aiserver.v1.DashboardService/GetMe")
	}
	if rpcErr.Message != "decode response: bad payload" {
		t.Fatalf("Message = %q, want %q", rpcErr.Message, "decode response: bad payload")
	}
}
