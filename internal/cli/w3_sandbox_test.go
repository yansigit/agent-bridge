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
	"sync/atomic"
	"testing"

	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func buildCLIRecreateSandBoxFixture() []byte {
	var b []byte
	b = wire.AppendBoolField(b, 1, true)
	b = wire.AppendStringField(b, 2, "maintenance")
	b = wire.AppendStringField(b, 3, "op-1")
	return b
}

func TestCLISandboxRecreateCommands(t *testing.T) {
	var recreateBody, forceBody []byte
	recreateCalls := 0
	forceCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/RecreateSandBox":
			recreateCalls++
			recreateBody = body
			_, _ = w.Write(buildCLIRecreateSandBoxFixture())
		case "/" + grokbot.ServiceGrokBot + "/ForceRecreateSandBox":
			forceCalls++
			forceBody = body
			_, _ = w.Write(buildCLIRecreateSandBoxFixture())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	requestFile := filepath.Join(t.TempDir(), "recreate.json")
	if err := os.WriteFile(requestFile, []byte(`{"preserve_data":true,"force":true,"acknowledge_terminal_upgrade_schedule":true}`), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}
	var wantReq []byte
	wantReq = wire.AppendBoolField(wantReq, 1, true)
	wantReq = wire.AppendBoolField(wantReq, 2, true)
	wantReq = wire.AppendBoolField(wantReq, 3, true)

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// recreate without a file sends an empty request
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"sandbox", "recreate", "--yes"}, opts); code != 0 {
		t.Fatalf("sandbox recreate exited %d: %s", code, errBuf.String())
	}
	if recreateCalls != 1 {
		t.Fatalf("recreate calls = %d, want 1", recreateCalls)
	}
	if !bytes.Equal(recreateBody, nil) {
		t.Fatalf("sandbox recreate request = %x, want empty", recreateBody)
	}
	if !strings.Contains(out.String(), "sandbox recreation requested") || !strings.Contains(out.String(), "started: true") || !strings.Contains(out.String(), "operation_id: op-1") {
		t.Fatalf("unexpected recreate output: %s", out.String())
	}

	// recreate with a populated --file
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"sandbox", "recreate", "--file", requestFile, "--yes"}, opts); code != 0 {
		t.Fatalf("sandbox recreate --file exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(recreateBody, wantReq) {
		t.Fatalf("sandbox recreate request = %x, want %x", recreateBody, wantReq)
	}

	// recreate --json
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"sandbox", "recreate", "--yes", "--json"}, opts); code != 0 {
		t.Fatalf("sandbox recreate --json exited %d: %s", code, errBuf.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("decode recreate json: %v\n%s", err, out.String())
	}
	if decoded["started"] != true || decoded["reason"] != "maintenance" || decoded["operation_id"] != "op-1" {
		t.Fatalf("unexpected recreate json: %#v", decoded)
	}

	// force-recreate sends an empty request
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"sandbox", "force-recreate", "--yes"}, opts); code != 0 {
		t.Fatalf("sandbox force-recreate exited %d: %s", code, errBuf.String())
	}
	if forceCalls != 1 {
		t.Fatalf("force calls = %d, want 1", forceCalls)
	}
	if !bytes.Equal(forceBody, nil) {
		t.Fatalf("sandbox force-recreate request = %x, want empty", forceBody)
	}
	if !strings.Contains(out.String(), "sandbox forcible recreation requested") || !strings.Contains(out.String(), "started: true") {
		t.Fatalf("unexpected force-recreate output: %s", out.String())
	}

	// force-recreate --json
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"sandbox", "force-recreate", "--yes", "--json"}, opts); code != 0 {
		t.Fatalf("sandbox force-recreate --json exited %d: %s", code, errBuf.String())
	}
	decoded = nil
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("decode force-recreate json: %v\n%s", err, out.String())
	}
	if decoded["started"] != true || decoded["operation_id"] != "op-1" {
		t.Fatalf("unexpected force-recreate json: %#v", decoded)
	}
}

func TestCLISandboxRecreateRequiresYes(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		t.Errorf("unexpected RPC call without --yes: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := [][]string{
		{"sandbox", "recreate"},
		{"sandbox", "recreate", "--json"},
		{"sandbox", "force-recreate"},
		{"sandbox", "force-recreate", "--json"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), "--yes") {
			t.Fatalf("%v usage error should mention --yes: %s", args, errBuf.String())
		}
	}
	if got := atomic.LoadInt32(&calls); got != 0 {
		t.Fatalf("made %d RPC calls without --yes, want 0", got)
	}
}

func TestCLISandboxRecreateUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := [][]string{
		{"sandbox", "recreate", "--yes", "extra"},
		{"sandbox", "force-recreate", "--yes", "extra"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
}

func TestCLISandboxRecreateRPCError(t *testing.T) {
	var failMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
			return
		}
		t.Errorf("unexpected RPC path: %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"sandbox", "recreate", "--yes"}, "RecreateSandBox"},
		{[]string{"sandbox", "force-recreate", "--yes"}, "ForceRecreateSandBox"},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		failMethod = tc.method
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
		if !strings.Contains(errStr, grokbot.ServiceGrokBot+"/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
	}
	failMethod = ""
}
