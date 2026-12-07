package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/wire"
)

var (
	cliCanvasRenderBytes = []byte("RENDERBYTES")
	cliCanvasDataBytes   = []byte(`{"a":1}`)
)

func buildCLICanvasMetadata(storeID, canvasID, title string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, storeID)
	b = wire.AppendStringField(b, 2, canvasID)
	if title != "" {
		b = wire.AppendOptionalStringField(b, 3, title)
	}
	b = wire.AppendStringField(b, 4, "2026-01-01T00:00:00Z")
	b = wire.AppendStringField(b, 5, "2026-01-02T00:00:00Z")
	b = wire.AppendOptionalInt64Field(b, 6, 2)
	b = wire.AppendOptionalBoolField(b, 7, true)
	return b
}

func buildCLICanvasListResponse() []byte {
	var b []byte
	b = wire.AppendOptionalStringField(b, 1, "store-1")
	b = wire.AppendBytesField(b, 2, buildCLICanvasMetadata("store-1", "canvas-1", "My Canvas"))
	b = wire.AppendOptionalStringField(b, 3, "next")
	return b
}

func buildCLICanvasPayloadResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLICanvasMetadata("store-1", "canvas-1", "My Canvas"))
	b = wire.AppendBytesField(b, 2, cliCanvasRenderBytes)
	b = wire.AppendOptionalBytesField(b, 3, cliCanvasDataBytes)
	return b
}

func assertNoCanvasTokenLeak(t *testing.T, token string, out, errBuf *bytes.Buffer) {
	t.Helper()
	if strings.Contains(out.String(), token) || strings.Contains(errBuf.String(), token) {
		t.Fatalf("canvas output leaked token: out=%q err=%q", out.String(), errBuf.String())
	}
}

func TestCLICanvasList(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLICanvasListResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"canvas", "list", "--page-size", "25", "--page-token", "tok", "--shared-only"}, opts); code != 0 {
		t.Fatalf("canvas list exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/ListUserCanvases"; gotPath != wantPath {
		t.Fatalf("canvas list path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "08191203746f6b1801" {
		t.Fatalf("canvas list body = %s, want 08191203746f6b1801", got)
	}
	for _, want := range []string{"store-1", "canvas-1", "My Canvas", "2026-01-02T00:00:00Z", "next_page_token: next"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("canvas list output missing %q:\n%s", want, out.String())
		}
	}
	assertNoCanvasTokenLeak(t, "SECRET_TOKEN_SENTINEL", &out, &errBuf)

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"canvas", "list", "--json"}, opts); code != 0 {
		t.Fatalf("canvas list --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode canvas list json: %v\n%s", err, out.String())
	}
	canvases, _ := res["canvases"].([]any)
	if len(canvases) != 1 {
		t.Fatalf("canvases length = %d, want 1: %s", len(canvases), out.String())
	}
	canvas, _ := canvases[0].(map[string]any)
	if canvas["canvas_id"] != "canvas-1" || canvas["title"] != "My Canvas" {
		t.Fatalf("unexpected canvas list json: %#v", res)
	}
	if res["next_page_token"] != "next" {
		t.Fatalf("unexpected next_page_token: %#v", res["next_page_token"])
	}
	assertNoCanvasTokenLeak(t, "SECRET_TOKEN_SENTINEL", &out, &errBuf)

	before := calls
	for _, args := range [][]string{
		{"canvas"},
		{"canvas", "bogus"},
		{"canvas", "list", "extra"},
		{"canvas", "list", "--page-size", "-1"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
	if calls != before {
		t.Fatalf("canvas list usage errors made %d extra RPC calls", calls-before)
	}
}

func TestCLICanvasGet(t *testing.T) {
	var gotPath string
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLICanvasPayloadResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"canvas", "get", "store-1", "canvas-1"}, opts); code != 0 {
		t.Fatalf("canvas get exited %d: %s", code, errBuf.String())
	}
	if wantPath := "/" + dashboard.ServiceDashboard + "/GetCanvasPayload"; gotPath != wantPath {
		t.Fatalf("canvas get path = %q, want %q", gotPath, wantPath)
	}
	if got := hexBytes(gotBody); got != "0a0773746f72652d31120863616e7661732d31" {
		t.Fatalf("canvas get body = %s, want 0a0773746f72652d31120863616e7661732d31", got)
	}
	for _, want := range []string{
		"store_id: store-1",
		"canvas_id: canvas-1",
		"title: My Canvas",
		"updated_at: 2026-01-02T00:00:00Z",
		"render_bundle_gzip_bytes: 11",
		"data_json_bytes: 7",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("canvas get output missing %q:\n%s", want, out.String())
		}
	}
	assertNoCanvasTokenLeak(t, "SECRET_TOKEN_SENTINEL", &out, &errBuf)

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"canvas", "get", "store-1", "canvas-1", "--json"}, opts); code != 0 {
		t.Fatalf("canvas get --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode canvas get json: %v\n%s", err, out.String())
	}
	if res["render_bundle_gzip"] != base64.StdEncoding.EncodeToString(cliCanvasRenderBytes) {
		t.Fatalf("render bundle not base64: %#v", res["render_bundle_gzip"])
	}
	if res["data_json"] != base64.StdEncoding.EncodeToString(cliCanvasDataBytes) {
		t.Fatalf("data json not base64: %#v", res["data_json"])
	}
	assertNoCanvasTokenLeak(t, "SECRET_TOKEN_SENTINEL", &out, &errBuf)

	dir := t.TempDir()
	outPath := filepath.Join(dir, "canvas.bundle")
	dataPath := filepath.Join(dir, "canvas.json")
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"canvas", "get", "store-1", "canvas-1", "--out", outPath, "--data-out", dataPath, "--json"}, opts); code != 0 {
		t.Fatalf("canvas get with files exited %d: %s", code, errBuf.String())
	}
	gotRender, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read --out: %v", err)
	}
	if !bytes.Equal(gotRender, cliCanvasRenderBytes) {
		t.Fatalf("--out contents = %q, want %q", gotRender, cliCanvasRenderBytes)
	}
	gotData, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatalf("read --data-out: %v", err)
	}
	if !bytes.Equal(gotData, cliCanvasDataBytes) {
		t.Fatalf("--data-out contents = %q, want %q", gotData, cliCanvasDataBytes)
	}
	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("stat --out: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("--out mode = %o, want 600", info.Mode().Perm())
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode canvas get files json: %v\n%s", err, out.String())
	}
	if res["render_bundle_gzip"] != float64(len(cliCanvasRenderBytes)) {
		t.Fatalf("render bundle size = %#v, want %d", res["render_bundle_gzip"], len(cliCanvasRenderBytes))
	}
	if res["data_json"] != float64(len(cliCanvasDataBytes)) {
		t.Fatalf("data json size = %#v, want %d", res["data_json"], len(cliCanvasDataBytes))
	}
	assertNoCanvasTokenLeak(t, "SECRET_TOKEN_SENTINEL", &out, &errBuf)

	// Refuse to overwrite without --force, then allow it with --force.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"canvas", "get", "store-1", "canvas-1", "--out", outPath}, opts); code != 1 {
		t.Fatalf("canvas get overwrite exited %d, want 1 (stderr: %s)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "refusing to overwrite") {
		t.Fatalf("canvas get overwrite stderr missing refusal: %q", errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"canvas", "get", "store-1", "canvas-1", "--out", outPath, "--force"}, opts); code != 0 {
		t.Fatalf("canvas get --force exited %d: %s", code, errBuf.String())
	}
	gotRender, err = os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read --out after force: %v", err)
	}
	if !bytes.Equal(gotRender, cliCanvasRenderBytes) {
		t.Fatalf("--out contents after force = %q, want %q", gotRender, cliCanvasRenderBytes)
	}
	assertNoCanvasTokenLeak(t, "SECRET_TOKEN_SENTINEL", &out, &errBuf)

	before := calls
	for _, args := range [][]string{
		{"canvas", "get"},
		{"canvas", "get", "store-1"},
		{"canvas", "get", "store-1", "canvas-1", "extra"},
		{"canvas", "get", "", "canvas-1"},
		{"canvas", "get", "store-1", ""},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
	if calls != before {
		t.Fatalf("canvas get usage errors made %d extra RPC calls", calls-before)
	}
}

func TestCLICanvasRPCErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"canvas", "list"}, "ListUserCanvases"},
		{[]string{"canvas", "get", "store-1", "canvas-1"}, "GetCanvasPayload"},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		want := dashboard.ServiceDashboard + "/" + tc.method
		if !strings.Contains(errBuf.String(), want) {
			t.Fatalf("%v stderr missing RPC %q: %s", tc.args, want, errBuf.String())
		}
		assertNoCanvasTokenLeak(t, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	}
}
