package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gbot-go/internal/auth"
	"gbot-go/internal/connect"
	"gbot-go/internal/grokbot"
	"gbot-go/internal/wire"
)

func TestCLILoginCommand(t *testing.T) {
	dir := t.TempDir()
	authPath := filepath.Join(dir, "cursor-auth.json")
	var out, errBuf bytes.Buffer

	code := Run(context.Background(), []string{"login", "--no-open"}, Options{
		AuthPath:    authPath,
		PollTimeout: time.Second,
		PollEvery:   5 * time.Millisecond,
		Stdout:      &out,
		Stderr:      &errBuf,
		PollFunc: func(ctx context.Context, id, ver string) (*auth.Tokens, error) {
			return &auth.Tokens{AccessToken: "jwt-test"}, nil
		},
	})
	if code != 0 {
		t.Fatalf("login exited %d: stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "https://cursor.com/loginDeepControl") {
		t.Fatalf("stdout missing login URL: %s", out.String())
	}
	if strings.Contains(out.String(), "jwt-test") {
		t.Fatalf("token leaked to stdout without --print-token")
	}
	info, err := os.Stat(authPath)
	if err != nil {
		t.Fatalf("saved auth file missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 0600", info.Mode().Perm())
	}
}

func TestCLIBotsSendAndThread(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			a := wire.AppendStringField(nil, 1, "id-1")
			a = wire.AppendStringField(a, 3, "helper")
			a = wire.AppendStringField(a, 12, "agent-uuid-1")
			a = wire.AppendStringField(a, 13, "box")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			_, _ = w.Write(nil) // empty sessions -> ""
		case "/" + grokbot.ServiceGrokBot + "/SendGrokBotUserMessage":
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendUint64Field(resp, 4, grokbot.DeliveryAcceptedBox)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			e1 := wire.AppendUint64Field(nil, 1, 1)
			e1 = wire.AppendStringField(e1, 2, "message")
			e1 = wire.AppendBytesField(e1, 3, []byte(`{"role":"user","content":"hi bot"}`))
			e2 := wire.AppendUint64Field(nil, 1, 2)
			e2 = wire.AppendStringField(e2, 2, "send-message")
			e2 = wire.AppendBytesField(e2, 3, []byte(`{"message":{"type":"text","content":"hello human"}}`))
			resp := wire.AppendBytesField(nil, 1, e1)
			resp = wire.AppendBytesField(resp, 1, e2)
			_, _ = w.Write(resp)
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	client := grokbot.NewClient(rpc)

	var out, errBuf bytes.Buffer
	opts := Options{Client: client, Stdout: &out, Stderr: &errBuf}

	if code := Run(context.Background(), []string{"bots"}, opts); code != 0 {
		t.Fatalf("bots exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "helper") || !strings.Contains(out.String(), "agent-uuid-1") {
		t.Fatalf("bots output unexpected: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"send", "--message-id", "mid-42", "helper", "hi bot"}, opts); code != 0 {
		t.Fatalf("send exited %d: %s", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "mid-42" {
		t.Fatalf("send output = %q, want mid-42", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"thread", "helper"}, opts); code != 0 {
		t.Fatalf("thread exited %d: %s", code, errBuf.String())
	}
	want := "[user] hi bot\n[assistant] hello human\n"
	if out.String() != want {
		t.Fatalf("thread output:\ngot:\n%s\nwant:\n%s", out.String(), want)
	}
}
