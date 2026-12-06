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

func TestCLIW2SecretsCommands(t *testing.T) {
	var failMethod string
	var gotPut struct{ id, name, desc, value string }
	var gotDelete struct{ id, name string }

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotSecrets":
			sec := wire.AppendStringField(nil, 1, "GITHUB_PAT")
			sec = wire.AppendStringField(sec, 2, "GitHub token")
			sec = wire.AppendInt64Field(sec, 3, 1700000000000)
			sec = wire.AppendStringField(sec, 5, "ghp_DO_NOT_LEAK_SECRET")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, sec))
		case "/" + grokbot.ServiceGrokBot + "/PutGrokBotSecret":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotPut.id = string(f.Bytes)
				case 2:
					gotPut.name = string(f.Bytes)
				case 3:
					gotPut.desc = string(f.Bytes)
				case 4:
					gotPut.value = string(f.Bytes)
				}
				return nil
			})
			sec := wire.AppendStringField(nil, 1, gotPut.name)
			sec = wire.AppendStringField(sec, 2, gotPut.desc)
			sec = wire.AppendInt64Field(sec, 3, 1700000000000)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, sec))
		case "/" + grokbot.ServiceGrokBot + "/DeleteGrokBotSecret":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotDelete.id = string(f.Bytes)
				case 2:
					gotDelete.name = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(nil)
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// 1. Existing listing still works and never prints the value.
	if code := Run(ctx, []string{"admin", "secrets", "--json"}, opts); code != 0 {
		t.Fatalf("admin secrets listing exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "GITHUB_PAT") || strings.Contains(out.String(), "ghp_DO_NOT_LEAK_SECRET") {
		t.Fatalf("unexpected secrets listing:\n%s", out.String())
	}

	// 2. put via stdin with --bot, human output.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader("hunter2\n")
	if code := Run(ctx, []string{"admin", "secrets", "put", "--bot", "alpha", "--name", "API_KEY", "--description", "service key", "--value-stdin"}, opts); code != 0 {
		t.Fatalf("admin secrets put exited %d: %s", code, errBuf.String())
	}
	if gotPut.id != "agent-1" || gotPut.name != "API_KEY" || gotPut.desc != "service key" || gotPut.value != "hunter2" {
		t.Fatalf("unexpected put request: %+v", gotPut)
	}
	if !strings.Contains(out.String(), "API_KEY") || strings.Contains(out.String(), "hunter2") || strings.Contains(errBuf.String(), "hunter2") {
		t.Fatalf("unexpected put output: out=%q err=%q", out.String(), errBuf.String())
	}

	// 3. put via file without --bot, --json; id remains empty and value never leaks.
	out.Reset()
	errBuf.Reset()
	secretFile := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secretFile, []byte("file-secret\n"), 0o600); err != nil {
		t.Fatalf("write secret file: %v", err)
	}
	opts.Stdin = nil
	gotPut = struct{ id, name, desc, value string }{}
	if code := Run(ctx, []string{"admin", "secrets", "put", "--name", "FILE_TOKEN", "--description", "from file", "--value-file", secretFile, "--json"}, opts); code != 0 {
		t.Fatalf("admin secrets put --json exited %d: %s", code, errBuf.String())
	}
	if gotPut.id != "" || gotPut.value != "file-secret" {
		t.Fatalf("unexpected put request: %+v", gotPut)
	}
	var meta grokbot.SecretMetadata
	if err := json.Unmarshal(out.Bytes(), &meta); err != nil || meta.Name != "FILE_TOKEN" || meta.Description != "from file" {
		t.Fatalf("unexpected put json: err=%v out=%s", err, out.String())
	}
	if strings.Contains(out.String(), "file-secret") || strings.Contains(errBuf.String(), "file-secret") {
		t.Fatalf("secret leaked to output: out=%q err=%q", out.String(), errBuf.String())
	}

	// 4. delete with --bot, human output.
	out.Reset()
	errBuf.Reset()
	gotDelete = struct{ id, name string }{}
	if code := Run(ctx, []string{"admin", "secrets", "delete", "alpha", "--name", "API_KEY"}, opts); code != 0 {
		t.Fatalf("admin secrets delete exited %d: %s", code, errBuf.String())
	}
	if gotDelete.id != "agent-1" || gotDelete.name != "API_KEY" {
		t.Fatalf("unexpected delete request: %+v", gotDelete)
	}
	if !strings.Contains(out.String(), "API_KEY") {
		t.Fatalf("unexpected delete output:\n%s", out.String())
	}

	// 5. delete without --bot, --json; id remains empty.
	out.Reset()
	errBuf.Reset()
	gotDelete = struct{ id, name string }{}
	if code := Run(ctx, []string{"admin", "secrets", "delete", "--name", "FILE_TOKEN", "--json"}, opts); code != 0 {
		t.Fatalf("admin secrets delete --json exited %d: %s", code, errBuf.String())
	}
	if gotDelete.id != "" || gotDelete.name != "FILE_TOKEN" {
		t.Fatalf("unexpected delete request: %+v", gotDelete)
	}
	var del DeleteSecretReport
	if err := json.Unmarshal(out.Bytes(), &del); err != nil || del.Name != "FILE_TOKEN" || !del.Deleted {
		t.Fatalf("unexpected delete json: err=%v out=%s", err, out.String())
	}

	// 6. usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = nil
	if code := Run(ctx, []string{"admin", "secrets", "put", "--bot", "alpha", "--value-stdin"}, opts); code != 2 {
		t.Fatalf("put missing name exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "secrets", "put", "--bot", "alpha", "--name", "X"}, opts); code != 2 {
		t.Fatalf("put missing value source exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "secrets", "put", "--bot", "alpha", "--name", "X", "--value-stdin", "--value-file", secretFile}, opts); code != 2 {
		t.Fatalf("put both value sources exited %d, want 2", code)
	}
	opts.Stdin = strings.NewReader("\n")
	if code := Run(ctx, []string{"admin", "secrets", "put", "--bot", "alpha", "--name", "X", "--value-stdin"}, opts); code != 2 {
		t.Fatalf("put empty value exited %d, want 2", code)
	}
	opts.Stdin = nil
	if code := Run(ctx, []string{"admin", "secrets", "delete", "--bot", "alpha"}, opts); code != 2 {
		t.Fatalf("delete missing name exited %d, want 2", code)
	}

	// 7. RPC errors exit 1 with the fully-qualified RPC name on stderr.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader("rpc-secret\n")
	failMethod = "PutGrokBotSecret"
	if code := Run(ctx, []string{"admin", "secrets", "put", "--bot", "alpha", "--name", "X", "--value-stdin"}, opts); code != 1 {
		t.Fatalf("put rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/PutGrokBotSecret") {
		t.Fatalf("put rpc name missing from stderr:\n%s", errBuf.String())
	}
	if strings.Contains(out.String(), "rpc-secret") || strings.Contains(errBuf.String(), "rpc-secret") {
		t.Fatalf("secret leaked on rpc failure: out=%q err=%q", out.String(), errBuf.String())
	}
	failMethod = ""
	opts.Stdin = nil

	out.Reset()
	errBuf.Reset()
	failMethod = "DeleteGrokBotSecret"
	if code := Run(ctx, []string{"admin", "secrets", "delete", "--bot", "alpha", "--name", "X"}, opts); code != 1 {
		t.Fatalf("delete rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/DeleteGrokBotSecret") {
		t.Fatalf("delete rpc name missing from stderr:\n%s", errBuf.String())
	}
	failMethod = ""
}
