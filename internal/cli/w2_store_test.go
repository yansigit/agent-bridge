package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func TestCLIW2StoreExtras(t *testing.T) {
	payload := []byte("downloaded object bytes")

	var failMethod string
	var blobStatus int
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/StatSandBoxStoreObject":
			var path string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					path = string(f.Bytes)
				}
				return nil
			})
			if path != "dir/file.txt" {
				t.Errorf("unexpected stat path: %q", path)
			}
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendStringField(resp, 2, "etag-abc")
			resp = wire.AppendInt64Field(resp, 3, 42)
			resp = wire.AppendInt64Field(resp, 4, 1700000000000)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/PresignSandBoxStoreReads":
			var paths []string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					paths = append(paths, string(f.Bytes))
				}
				return nil
			})
			var resp []byte
			for i, p := range paths {
				in := wire.AppendStringField(nil, 1, p)
				if i == 0 {
					in = wire.AppendStringField(in, 2, srv.URL+"/blob/object?token=SUPER_SECRET_TOKEN")
				}
				in = wire.AppendInt64Field(in, 3, 1700000000000)
				resp = wire.AppendBytesField(resp, 1, in)
			}
			_, _ = w.Write(resp)
		case "/blob/object":
			if blobStatus != 0 {
				w.WriteHeader(blobStatus)
				_, _ = w.Write([]byte("denied: " + r.URL.String()))
				return
			}
			_, _ = w.Write(payload)
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// stat human output
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "stat", "dir/file.txt"}, opts); code != 0 {
		t.Fatalf("store stat exited %d: %s", code, errBuf.String())
	}
	for _, want := range []string{"dir/file.txt", "etag-abc", "42", "1700000000000"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("stat output missing %q:\n%s", want, out.String())
		}
	}

	// stat --json
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "stat", "--json", "dir/file.txt"}, opts); code != 0 {
		t.Fatalf("store stat --json exited %d: %s", code, errBuf.String())
	}
	var st grokbot.StoreObjectStat
	if err := json.Unmarshal(out.Bytes(), &st); err != nil || !st.Exists || st.ETag != "etag-abc" || st.SizeBytes != 42 || st.LastModifiedMs != 1700000000000 {
		t.Fatalf("unexpected stat json: err=%v out=%s", err, out.String())
	}

	// get to file (human)
	out.Reset()
	errBuf.Reset()
	target := filepath.Join(t.TempDir(), "object.bin")
	if code := Run(ctx, []string{"store", "get", "-o", target, "dir/object.bin"}, opts); code != 0 {
		t.Fatalf("store get exited %d: %s", code, errBuf.String())
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("unexpected file contents: err=%v got=%q", err, got)
	}
	if !strings.Contains(out.String(), "dir/object.bin") || !strings.Contains(out.String(), "23 bytes") {
		t.Fatalf("unexpected get output: %s", out.String())
	}

	// get to stdout (raw bytes only)
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "get", "dir/object.bin"}, opts); code != 0 {
		t.Fatalf("store get stdout exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(out.Bytes(), payload) {
		t.Fatalf("unexpected stdout bytes: %q", out.String())
	}

	// get --json -o file
	out.Reset()
	errBuf.Reset()
	target2 := filepath.Join(t.TempDir(), "object2.bin")
	if code := Run(ctx, []string{"store", "get", "--json", "-o", target2, "dir/object.bin"}, opts); code != 0 {
		t.Fatalf("store get --json exited %d: %s", code, errBuf.String())
	}
	var gr StoreGetReport
	if err := json.Unmarshal(out.Bytes(), &gr); err != nil || gr.Path != "dir/object.bin" || gr.Bytes != int64(len(payload)) {
		t.Fatalf("unexpected get json: err=%v out=%s", err, out.String())
	}

	// presign-read human output redacts URL by default
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "presign-read", "dir/a.txt", "dir/b.txt"}, opts); code != 0 {
		t.Fatalf("store presign-read exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "dir/a.txt") || !strings.Contains(out.String(), "1700000000000") {
		t.Fatalf("unexpected presign output: %s", out.String())
	}
	if !strings.Contains(out.String(), "<redacted>") {
		t.Fatalf("expected redacted URL marker: %s", out.String())
	}
	if strings.Contains(out.String(), "SUPER_SECRET_TOKEN") || strings.Contains(errBuf.String(), "SUPER_SECRET_TOKEN") {
		t.Fatalf("presigned URL leaked: out=%q err=%q", out.String(), errBuf.String())
	}

	// presign-read --show-urls human output
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "presign-read", "--show-urls", "dir/a.txt"}, opts); code != 0 {
		t.Fatalf("store presign-read --show-urls exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "/blob/object?token=SUPER_SECRET_TOKEN") {
		t.Fatalf("expected URL with --show-urls: %s", out.String())
	}

	// presign-read --json omits URL by default
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "presign-read", "--json", "dir/a.txt"}, opts); code != 0 {
		t.Fatalf("store presign-read --json exited %d: %s", code, errBuf.String())
	}
	var rows []grokbot.StoreReadInstruction
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("unmarshal presign json: %v (%s)", err, out.String())
	}
	if len(rows) != 1 || rows[0].RelPath != "dir/a.txt" || rows[0].URL != "" || rows[0].ExpiresAtMs != 1700000000000 {
		t.Fatalf("unexpected presign json rows: %+v", rows)
	}
	if strings.Contains(out.String(), "SUPER_SECRET_TOKEN") {
		t.Fatalf("presigned URL leaked in json: %s", out.String())
	}

	// presign-read --json --show-urls includes URL
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "presign-read", "--json", "--show-urls", "dir/a.txt"}, opts); code != 0 {
		t.Fatalf("store presign-read --json --show-urls exited %d: %s", code, errBuf.String())
	}
	rows = nil
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("unmarshal presign json: %v (%s)", err, out.String())
	}
	if len(rows) != 1 || !strings.Contains(rows[0].URL, "SUPER_SECRET_TOKEN") {
		t.Fatalf("expected URL in json: %+v", rows)
	}

	// usage errors exit 2
	out.Reset()
	errBuf.Reset()
	for _, args := range [][]string{
		{"store", "stat"},
		{"store", "get"},
		{"store", "get", "--json", "dir/object.bin"},
		{"store", "presign-read"},
		{"store", "presign-read", "  "},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr=%s)", args, code, errBuf.String())
		}
	}

	// RPC errors exit 1 with RPC name on stderr
	out.Reset()
	errBuf.Reset()
	failMethod = "StatSandBoxStoreObject"
	if code := Run(ctx, []string{"store", "stat", "dir/file.txt"}, opts); code != 1 {
		t.Fatalf("stat rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/StatSandBoxStoreObject") {
		t.Fatalf("stat rpc name missing from stderr:\n%s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	failMethod = "PresignSandBoxStoreReads"
	if code := Run(ctx, []string{"store", "presign-read", "dir/a.txt"}, opts); code != 1 {
		t.Fatalf("presign rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/PresignSandBoxStoreReads") {
		t.Fatalf("presign rpc name missing from stderr:\n%s", errBuf.String())
	}

	// Download failure via CLI never leaks the presigned URL.
	failMethod = ""
	out.Reset()
	errBuf.Reset()
	blobStatus = http.StatusForbidden
	if code := Run(ctx, []string{"store", "get", "dir/object.bin"}, opts); code != 1 {
		t.Fatalf("get download failure exited %d, want 1", code)
	}
	if strings.Contains(errBuf.String(), "SUPER_SECRET_TOKEN") || strings.Contains(out.String(), "SUPER_SECRET_TOKEN") {
		t.Fatalf("presigned URL leaked on download failure: out=%q err=%q", out.String(), errBuf.String())
	}
	blobStatus = 0
}
