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

func TestCLIWidgetCommands(t *testing.T) {
	var sessionsCalls int
	var failMethod string
	var respondRefusal bool
	var respondNotAccepted bool
	var dismissRefusal bool
	var submitRefusal bool

	var gotRespond struct{ agent, entry, value, session string }
	var gotDismiss struct{ agent, entry, session string }
	var gotSubmit struct{ agent, entry, value, session string }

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
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			sessionsCalls++
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-1", "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/RespondGrokBotWidget":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotRespond.agent = string(f.Bytes)
				case 2:
					gotRespond.entry = string(f.Bytes)
				case 3:
					gotRespond.value = string(f.Bytes)
				case 4:
					gotRespond.session = string(f.Bytes)
				}
				return nil
			})
			switch {
			case respondRefusal:
				refusal := wire.AppendStringField(nil, 1, "RATE_LIMITED")
				refusal = wire.AppendStringField(refusal, 2, "slow down")
				resp := wire.AppendBoolField(nil, 1, false)
				resp = wire.AppendBytesField(resp, 2, refusal)
				_, _ = w.Write(resp)
			case respondNotAccepted:
				_, _ = w.Write(wire.AppendBoolField(nil, 1, false))
			default:
				_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
			}
		case "/" + grokbot.ServiceGrokBot + "/DismissGrokBotWidget":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotDismiss.agent = string(f.Bytes)
				case 2:
					gotDismiss.entry = string(f.Bytes)
				case 3:
					gotDismiss.session = string(f.Bytes)
				}
				return nil
			})
			if dismissRefusal {
				refusal := wire.AppendStringField(nil, 1, "DISABLED")
				refusal = wire.AppendStringField(refusal, 2, "widgets disabled")
				resp := wire.AppendBoolField(nil, 1, false)
				resp = wire.AppendBytesField(resp, 2, refusal)
				_, _ = w.Write(resp)
				return
			}
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		case "/" + grokbot.ServiceGrokBot + "/SubmitGrokBotSecret":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotSubmit.agent = string(f.Bytes)
				case 2:
					gotSubmit.entry = string(f.Bytes)
				case 3:
					gotSubmit.value = string(f.Bytes)
				case 4:
					gotSubmit.session = string(f.Bytes)
				}
				return nil
			})
			if submitRefusal {
				refusal := wire.AppendStringField(nil, 1, "EXPIRED")
				refusal = wire.AppendStringField(refusal, 2, "entry expired")
				resp := wire.AppendBoolField(nil, 1, false)
				resp = wire.AppendBytesField(resp, 2, refusal)
				_, _ = w.Write(resp)
				return
			}
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// 1. respond: human output, session auto-resolution.
	if code := Run(ctx, []string{"widget", "respond", "alpha", "entry-1", "--value", "yes"}, opts); code != 0 {
		t.Fatalf("widget respond exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "widget response accepted") {
		t.Fatalf("unexpected respond output:\n%s", out.String())
	}
	if sessionsCalls != 1 {
		t.Fatalf("expected session auto-resolution to call ListGrokBotAgentSessions once, got %d", sessionsCalls)
	}
	if gotRespond.agent != "agent-1" || gotRespond.entry != "entry-1" || gotRespond.value != "yes" || gotRespond.session != "sess-main" {
		t.Fatalf("unexpected respond request: %+v", gotRespond)
	}

	// 2. respond with explicit session skips session lookup.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"widget", "respond", "alpha", "entry-2", "--value", "no", "--session", "sess-explicit"}, opts); code != 0 {
		t.Fatalf("widget respond --session exited %d: %s", code, errBuf.String())
	}
	if sessionsCalls != 1 {
		t.Fatalf("explicit --session should not call ListGrokBotAgentSessions again, got %d", sessionsCalls)
	}
	if gotRespond.session != "sess-explicit" || gotRespond.value != "no" {
		t.Fatalf("unexpected respond request: %+v", gotRespond)
	}

	// 3. dismiss: --json output.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"widget", "dismiss", "alpha", "entry-3", "--session", "sess-explicit", "--json"}, opts); code != 0 {
		t.Fatalf("widget dismiss exited %d: %s", code, errBuf.String())
	}
	var ack grokbot.AckResult
	if err := json.Unmarshal(out.Bytes(), &ack); err != nil || !ack.Accepted || ack.Refusal != nil {
		t.Fatalf("unexpected dismiss json: err=%v out=%s", err, out.String())
	}
	if gotDismiss.agent != "agent-1" || gotDismiss.entry != "entry-3" || gotDismiss.session != "sess-explicit" {
		t.Fatalf("unexpected dismiss request: %+v", gotDismiss)
	}

	// 4. submit-secret via stdin, value never echoed.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader("hunter2\n")
	if code := Run(ctx, []string{"widget", "submit-secret", "alpha", "entry-4", "--value-stdin", "--session", "sess-explicit"}, opts); code != 0 {
		t.Fatalf("widget submit-secret exited %d: %s", code, errBuf.String())
	}
	if gotSubmit.value != "hunter2" {
		t.Fatalf("expected one trailing newline trimmed, got %q", gotSubmit.value)
	}
	if gotSubmit.agent != "agent-1" || gotSubmit.entry != "entry-4" || gotSubmit.session != "sess-explicit" {
		t.Fatalf("unexpected submit request: %+v", gotSubmit)
	}
	if strings.Contains(out.String(), "hunter2") || strings.Contains(errBuf.String(), "hunter2") {
		t.Fatalf("secret leaked to output: out=%q err=%q", out.String(), errBuf.String())
	}

	// 5. submit-secret via file, value never echoed, --json.
	out.Reset()
	errBuf.Reset()
	secretFile := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secretFile, []byte("file-secret\n"), 0o600); err != nil {
		t.Fatalf("write secret file: %v", err)
	}
	opts.Stdin = nil
	if code := Run(ctx, []string{"widget", "submit-secret", "alpha", "entry-5", "--value-file", secretFile, "--session", "sess-explicit", "--json"}, opts); code != 0 {
		t.Fatalf("widget submit-secret --value-file exited %d: %s", code, errBuf.String())
	}
	if gotSubmit.value != "file-secret" {
		t.Fatalf("unexpected file secret value: %q", gotSubmit.value)
	}
	if err := json.Unmarshal(out.Bytes(), &ack); err != nil || !ack.Accepted {
		t.Fatalf("unexpected submit json: err=%v out=%s", err, out.String())
	}
	if strings.Contains(out.String(), "file-secret") || strings.Contains(errBuf.String(), "file-secret") {
		t.Fatalf("secret leaked to output: out=%q err=%q", out.String(), errBuf.String())
	}

	// 6. refusal response exits 1 and reports refused on stderr.
	out.Reset()
	errBuf.Reset()
	respondRefusal = true
	if code := Run(ctx, []string{"widget", "respond", "alpha", "entry-6", "--value", "yes", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("refused respond exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "refused [RATE_LIMITED]: slow down") {
		t.Fatalf("unexpected refusal stderr:\n%s", errBuf.String())
	}
	respondRefusal = false

	// 7. accepted=false without refusal exits 1 and reports not accepted.
	out.Reset()
	errBuf.Reset()
	respondNotAccepted = true
	if code := Run(ctx, []string{"widget", "respond", "alpha", "entry-7", "--value", "yes", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("not-accepted respond exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "not accepted") {
		t.Fatalf("unexpected not-accepted stderr:\n%s", errBuf.String())
	}
	respondNotAccepted = false

	// 8. usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"widget", "respond"}, opts); code != 2 {
		t.Fatalf("missing args exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"widget", "submit-secret", "alpha", "entry-8"}, opts); code != 2 {
		t.Fatalf("missing secret source exited %d, want 2", code)
	}
	opts.Stdin = strings.NewReader("\n")
	if code := Run(ctx, []string{"widget", "submit-secret", "alpha", "entry-8", "--value-stdin", "--session", "sess-explicit"}, opts); code != 2 {
		t.Fatalf("empty secret exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"widget"}, opts); code != 2 {
		t.Fatalf("missing subcommand exited %d, want 2", code)
	}
	opts.Stdin = nil

	// 9. RPC error exits 1 with the fully-qualified RPC name on stderr.
	out.Reset()
	errBuf.Reset()
	failMethod = "RespondGrokBotWidget"
	if code := Run(ctx, []string{"widget", "respond", "alpha", "entry-9", "--value", "yes", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/RespondGrokBotWidget") {
		t.Fatalf("rpc name missing from stderr:\n%s", errBuf.String())
	}
	failMethod = ""

	// 10. submit/dismiss refusals also exit 1.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader("submit-secret-value\n")
	submitRefusal = true
	if code := Run(ctx, []string{"widget", "submit-secret", "alpha", "entry-10", "--value-stdin", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("refused submit exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "refused [EXPIRED]: entry expired") {
		t.Fatalf("unexpected submit refusal stderr:\n%s", errBuf.String())
	}
	submitRefusal = false
	opts.Stdin = nil

	out.Reset()
	errBuf.Reset()
	dismissRefusal = true
	if code := Run(ctx, []string{"widget", "dismiss", "alpha", "entry-11", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("refused dismiss exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "refused [DISABLED]: widgets disabled") {
		t.Fatalf("unexpected dismiss refusal stderr:\n%s", errBuf.String())
	}
	dismissRefusal = false
}
