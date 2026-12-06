package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func TestW2PresignSandBoxStoreReads(t *testing.T) {
	wantReq := wire.AppendStringField(nil, 1, "a.txt")
	wantReq = wire.AppendStringField(wantReq, 1, "dir/b.txt")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/PresignSandBoxStoreReads" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			in1 := wire.AppendStringField(nil, 1, "a.txt")
			in1 = wire.AppendStringField(in1, 2, "https://example.test/a?token=SECRET")
			in1 = wire.AppendInt64Field(in1, 3, 1700000000000)
			in2 := wire.AppendStringField(nil, 1, "dir/b.txt")
			resp := wire.AppendBytesField(nil, 1, in1)
			resp = wire.AppendBytesField(resp, 1, in2)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		insts, err := newTestClient(srv).PresignStoreReads(context.Background(), []string{"a.txt", "dir/b.txt"})
		if err != nil {
			t.Fatalf("PresignStoreReads: %v", err)
		}
		if len(insts) != 2 {
			t.Fatalf("unexpected instruction count: %d", len(insts))
		}
		if insts[0].RelPath != "a.txt" || insts[0].URL != "https://example.test/a?token=SECRET" || insts[0].ExpiresAtMs != 1700000000000 {
			t.Fatalf("unexpected first instruction: %+v", insts[0])
		}
		if insts[1].RelPath != "dir/b.txt" || insts[1].URL != "" || insts[1].ExpiresAtMs != 0 {
			t.Fatalf("unexpected second instruction: %+v", insts[1])
		}
	})

	t.Run("absent_optional_fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		insts, err := newTestClient(srv).PresignStoreReads(context.Background(), []string{"a.txt"})
		if err != nil {
			t.Fatalf("PresignStoreReads: %v", err)
		}
		if len(insts) != 0 {
			t.Fatalf("unexpected instructions: %+v", insts)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).PresignStoreReads(context.Background(), []string{"a.txt"})
		assertRPCError(t, err, "PresignSandBoxStoreReads")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).PresignStoreReads(context.Background(), []string{"a.txt"})
		assertRPCError(t, err, "PresignSandBoxStoreReads")
	})

	t.Run("validation", func(t *testing.T) {
		c := &Client{}
		if _, err := c.PresignStoreReads(context.Background(), nil); err == nil {
			t.Fatal("expected error for no paths")
		} else {
			var re *connect.RPCError
			if errors.As(err, &re) {
				t.Fatalf("validation error must not be an RPCError: %v", err)
			}
		}
		if _, err := c.PresignStoreReads(context.Background(), []string{"a.txt", "  "}); err == nil {
			t.Fatal("expected error for empty path")
		}
	})
}

func TestW2StatSandBoxStoreObject(t *testing.T) {
	wantReq := wire.AppendStringField(nil, 1, "dir/file.txt")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/StatSandBoxStoreObject" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendStringField(resp, 2, "etag-123")
			resp = wire.AppendInt64Field(resp, 3, 42)
			resp = wire.AppendInt64Field(resp, 4, 1700000000000)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		st, err := newTestClient(srv).StatStoreObject(context.Background(), "dir/file.txt")
		if err != nil {
			t.Fatalf("StatStoreObject: %v", err)
		}
		if !st.Exists || st.ETag != "etag-123" || st.SizeBytes != 42 || st.LastModifiedMs != 1700000000000 {
			t.Fatalf("unexpected stat: %+v", st)
		}
	})

	t.Run("absent_optional_fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		st, err := newTestClient(srv).StatStoreObject(context.Background(), "missing.txt")
		if err != nil {
			t.Fatalf("StatStoreObject: %v", err)
		}
		if st.Exists || st.ETag != "" || st.SizeBytes != 0 || st.LastModifiedMs != 0 {
			t.Fatalf("unexpected stat: %+v", st)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).StatStoreObject(context.Background(), "dir/file.txt")
		assertRPCError(t, err, "StatSandBoxStoreObject")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).StatStoreObject(context.Background(), "dir/file.txt")
		assertRPCError(t, err, "StatSandBoxStoreObject")
	})

	t.Run("validation", func(t *testing.T) {
		_, err := (&Client{}).StatStoreObject(context.Background(), "   ")
		if err == nil {
			t.Fatal("expected error for empty rel_path")
		}
	})
}

func TestW2GetStoreObject(t *testing.T) {
	payload := []byte("hello object payload")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wire.AppendStringField(nil, 1, "dir/object.bin")) {
				t.Errorf("unexpected presign request: %x", body)
			}
			in := wire.AppendStringField(nil, 1, "dir/object.bin")
			in = wire.AppendStringField(in, 2, srv.URL+"/blob/object.bin?token=SUPER_SECRET_TOKEN")
			in = wire.AppendInt64Field(in, 3, 1700000000000)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, in))
		case "/blob/object.bin":
			_, _ = w.Write(payload)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var buf bytes.Buffer
	n, err := newTestClient(srv).GetStoreObject(context.Background(), "dir/object.bin", &buf)
	if err != nil {
		t.Fatalf("GetStoreObject: %v", err)
	}
	if n != int64(len(payload)) || !bytes.Equal(buf.Bytes(), payload) {
		t.Fatalf("unexpected object: n=%d body=%q", n, buf.String())
	}
}

func TestW2GetStoreObjectRedactsURL(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
			in := wire.AppendStringField(nil, 1, "dir/secret.bin")
			in = wire.AppendStringField(in, 2, srv.URL+"/blob/secret.bin?token=SUPER_SECRET_TOKEN")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, in))
		case "/blob/secret.bin":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("denied: " + srv.URL + "/blob/secret.bin?token=SUPER_SECRET_TOKEN"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var buf bytes.Buffer
	_, err := newTestClient(srv).GetStoreObject(context.Background(), "dir/secret.bin", &buf)
	if err == nil {
		t.Fatal("expected download error")
	}
	msg := err.Error()
	if strings.Contains(msg, "SUPER_SECRET_TOKEN") || strings.Contains(msg, srv.URL) {
		t.Fatalf("presigned URL leaked in error: %s", msg)
	}
	if !strings.Contains(msg, "<redacted>") {
		t.Fatalf("expected redacted marker in error: %s", msg)
	}
}

func TestW2GetStoreObjectRedactsTransportError(t *testing.T) {
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()

	rpcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/PresignSandBoxStoreReads" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		in := wire.AppendStringField(nil, 1, "dir/object.bin")
		in = wire.AppendStringField(in, 2, closedURL+"/blob?token=SUPER_SECRET_TOKEN")
		_, _ = w.Write(wire.AppendBytesField(nil, 1, in))
	}))
	defer rpcSrv.Close()

	var buf bytes.Buffer
	_, err := newTestClient(rpcSrv).GetStoreObject(context.Background(), "dir/object.bin", &buf)
	if err == nil {
		t.Fatal("expected transport error")
	}
	msg := err.Error()
	if strings.Contains(msg, "SUPER_SECRET_TOKEN") || strings.Contains(msg, closedURL) {
		t.Fatalf("presigned URL leaked in transport error: %s", msg)
	}
}

func TestW2GetStoreObjectRequiresWriter(t *testing.T) {
	_, err := (&Client{}).GetStoreObject(context.Background(), "a.txt", nil)
	if err == nil {
		t.Fatal("expected error for nil writer")
	}
	var re *connect.RPCError
	if errors.As(err, &re) {
		t.Fatalf("validation error must not be an RPCError: %v", err)
	}
}
