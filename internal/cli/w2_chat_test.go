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

func TestCLIChatCommands(t *testing.T) {
	var sessionsCalls int
	var failMethod string
	var reactRefusal bool
	var sendNotAccepted bool

	var gotReact struct {
		agent, entry, emoji, session string
	}
	var gotInterrupt struct {
		agent, reason, session string
		sessionPresent         bool
	}
	var gotSend struct {
		agent, entry, session string
		emailPresent          bool
		slackPresent          bool
		emailFrom             string
		emailTo               []string
		emailSubject          string
		emailBody             string
		slackWorkspace        string
		slackTarget           string
		slackThread           string
		slackBody             string
	}
	var gotDiscard struct {
		agent, entry, session string
	}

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
		case "/" + grokbot.ServiceGrokBot + "/ReactToGrokBotMessage":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotReact.agent = string(f.Bytes)
				case 2:
					gotReact.entry = string(f.Bytes)
				case 3:
					gotReact.emoji = string(f.Bytes)
				case 4:
					gotReact.session = string(f.Bytes)
				}
				return nil
			})
			if reactRefusal {
				refusal := wire.AppendStringField(nil, 1, "RATE_LIMITED")
				refusal = wire.AppendStringField(refusal, 2, "slow down")
				_, _ = w.Write(wire.AppendBytesField(nil, 1, refusal))
				return
			}
			_, _ = w.Write(nil)
		case "/" + grokbot.ServiceGrokBot + "/InterruptGrokBotAgentRun":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotInterrupt.agent = string(f.Bytes)
				case 2:
					gotInterrupt.reason = string(f.Bytes)
				case 3:
					gotInterrupt.session = string(f.Bytes)
					gotInterrupt.sessionPresent = true
				}
				return nil
			})
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		case "/" + grokbot.ServiceGrokBot + "/SendGrokBotDraft":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotSend.agent = string(f.Bytes)
				case 2:
					gotSend.entry = string(f.Bytes)
				case 3:
					gotSend.session = string(f.Bytes)
				case 4:
					gotSend.emailPresent = true
					_ = wire.Decode(f.Bytes, func(df wire.Field) error {
						switch df.Num {
						case 1:
							gotSend.emailFrom = string(df.Bytes)
						case 2:
							gotSend.emailTo = append(gotSend.emailTo, string(df.Bytes))
						case 4:
							gotSend.emailSubject = string(df.Bytes)
						case 5:
							gotSend.emailBody = string(df.Bytes)
						}
						return nil
					})
				case 5:
					gotSend.slackPresent = true
					_ = wire.Decode(f.Bytes, func(df wire.Field) error {
						switch df.Num {
						case 1:
							gotSend.slackWorkspace = string(df.Bytes)
						case 2:
							gotSend.slackTarget = string(df.Bytes)
						case 3:
							gotSend.slackThread = string(df.Bytes)
						case 4:
							gotSend.slackBody = string(df.Bytes)
						}
						return nil
					})
				}
				return nil
			})
			if sendNotAccepted {
				_, _ = w.Write(wire.AppendBoolField(nil, 1, false))
				return
			}
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		case "/" + grokbot.ServiceGrokBot + "/DiscardGrokBotDraft":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotDiscard.agent = string(f.Bytes)
				case 2:
					gotDiscard.entry = string(f.Bytes)
				case 3:
					gotDiscard.session = string(f.Bytes)
				}
				return nil
			})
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

	// 1. react: human output, session auto-resolution.
	if code := Run(ctx, []string{"chat", "react", "alpha", "entry-1", "sparkle"}, opts); code != 0 {
		t.Fatalf("chat react exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "reaction sent") {
		t.Fatalf("unexpected react output:\n%s", out.String())
	}
	if sessionsCalls != 1 {
		t.Fatalf("expected session auto-resolution once, got %d", sessionsCalls)
	}
	if gotReact.agent != "agent-1" || gotReact.entry != "entry-1" || gotReact.emoji != "sparkle" || gotReact.session != "sess-main" {
		t.Fatalf("unexpected react request: %+v", gotReact)
	}

	// 2. react: --json output with explicit session skips lookup.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"chat", "react", "alpha", "entry-2", "sparkle", "--session", "sess-explicit", "--json"}, opts); code != 0 {
		t.Fatalf("chat react --json exited %d: %s", code, errBuf.String())
	}
	var ack grokbot.AckResult
	if err := json.Unmarshal(out.Bytes(), &ack); err != nil || !ack.Accepted || ack.Refusal != nil {
		t.Fatalf("unexpected react json: err=%v out=%s", err, out.String())
	}
	if sessionsCalls != 1 {
		t.Fatalf("explicit --session should not auto-resolve, got %d", sessionsCalls)
	}
	if gotReact.session != "sess-explicit" {
		t.Fatalf("unexpected react session: %+v", gotReact)
	}

	// 3. interrupt: no session auto-resolution and field 3 stays absent.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"chat", "interrupt", "alpha", "--reason", "stop now"}, opts); code != 0 {
		t.Fatalf("chat interrupt exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "had active run: true") {
		t.Fatalf("unexpected interrupt output:\n%s", out.String())
	}
	if sessionsCalls != 1 {
		t.Fatalf("interrupt must not auto-resolve a session, got %d", sessionsCalls)
	}
	if gotInterrupt.agent != "agent-1" || gotInterrupt.reason != "stop now" || gotInterrupt.sessionPresent {
		t.Fatalf("unexpected interrupt request: %+v", gotInterrupt)
	}

	// 4. interrupt: --json with explicit session emits field 3.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"chat", "interrupt", "alpha", "--session", "sess-explicit", "--json"}, opts); code != 0 {
		t.Fatalf("chat interrupt --json exited %d: %s", code, errBuf.String())
	}
	var ir grokbot.InterruptResult
	if err := json.Unmarshal(out.Bytes(), &ir); err != nil || !ir.HadActiveRun {
		t.Fatalf("unexpected interrupt json: err=%v out=%s", err, out.String())
	}
	if !gotInterrupt.sessionPresent || gotInterrupt.session != "sess-explicit" {
		t.Fatalf("expected session field present: %+v", gotInterrupt)
	}

	// 5. draft-send email: field 4 oneof, body never echoed.
	out.Reset()
	errBuf.Reset()
	secretBody := "super-secret-body"
	emailFile := filepath.Join(t.TempDir(), "email.json")
	emailJSON := `{"from":"from@x","to":["a@x","b@x"],"cc":["c@x"],"subject":"Subj","body":"` + secretBody + `"}`
	if err := os.WriteFile(emailFile, []byte(emailJSON), 0o600); err != nil {
		t.Fatalf("write email file: %v", err)
	}
	if code := Run(ctx, []string{"chat", "draft-send", "alpha", "entry-5", "--email-file", emailFile, "--session", "sess-explicit"}, opts); code != 0 {
		t.Fatalf("chat draft-send email exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "draft sent") {
		t.Fatalf("unexpected draft-send output:\n%s", out.String())
	}
	if !gotSend.emailPresent || gotSend.slackPresent {
		t.Fatalf("expected email oneof only: %+v", gotSend)
	}
	if gotSend.emailFrom != "from@x" || len(gotSend.emailTo) != 2 || gotSend.emailSubject != "Subj" || gotSend.emailBody != secretBody {
		t.Fatalf("unexpected email draft: %+v", gotSend)
	}
	if gotSend.agent != "agent-1" || gotSend.entry != "entry-5" || gotSend.session != "sess-explicit" {
		t.Fatalf("unexpected send envelope: %+v", gotSend)
	}
	if strings.Contains(out.String(), secretBody) || strings.Contains(errBuf.String(), secretBody) {
		t.Fatalf("draft body leaked: out=%q err=%q", out.String(), errBuf.String())
	}

	// 6. draft-send slack: field 5 oneof, --json, body never echoed.
	out.Reset()
	errBuf.Reset()
	slackBody := "slack-secret-body"
	slackFile := filepath.Join(t.TempDir(), "slack.json")
	slackJSON := `{"workspace":"ws-1","target":"#chan","thread":"ts-1","body":"` + slackBody + `"}`
	if err := os.WriteFile(slackFile, []byte(slackJSON), 0o600); err != nil {
		t.Fatalf("write slack file: %v", err)
	}
	gotSend = struct {
		agent, entry, session string
		emailPresent          bool
		slackPresent          bool
		emailFrom             string
		emailTo               []string
		emailSubject          string
		emailBody             string
		slackWorkspace        string
		slackTarget           string
		slackThread           string
		slackBody             string
	}{}
	if code := Run(ctx, []string{"chat", "draft-send", "alpha", "entry-6", "--slack-file", slackFile, "--session", "sess-explicit", "--json"}, opts); code != 0 {
		t.Fatalf("chat draft-send slack exited %d: %s", code, errBuf.String())
	}
	if err := json.Unmarshal(out.Bytes(), &ack); err != nil || !ack.Accepted {
		t.Fatalf("unexpected draft-send json: err=%v out=%s", err, out.String())
	}
	if gotSend.emailPresent || !gotSend.slackPresent {
		t.Fatalf("expected slack oneof only: %+v", gotSend)
	}
	if gotSend.slackWorkspace != "ws-1" || gotSend.slackTarget != "#chan" || gotSend.slackThread != "ts-1" || gotSend.slackBody != slackBody {
		t.Fatalf("unexpected slack draft: %+v", gotSend)
	}
	if strings.Contains(out.String(), slackBody) || strings.Contains(errBuf.String(), slackBody) {
		t.Fatalf("draft body leaked: out=%q err=%q", out.String(), errBuf.String())
	}

	// 7. draft-discard: human output.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"chat", "draft-discard", "alpha", "entry-7", "--session", "sess-explicit"}, opts); code != 0 {
		t.Fatalf("chat draft-discard exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "draft discarded") {
		t.Fatalf("unexpected draft-discard output:\n%s", out.String())
	}
	if gotDiscard.agent != "agent-1" || gotDiscard.entry != "entry-7" || gotDiscard.session != "sess-explicit" {
		t.Fatalf("unexpected discard request: %+v", gotDiscard)
	}

	// 8. usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	usageCases := [][]string{
		{"chat"},
		{"chat", "react"},
		{"chat", "react", "alpha", "entry-8"},
		{"chat", "draft-send", "alpha", "entry-8"},
		{"chat", "draft-send", "alpha", "entry-8", "--email-file", emailFile, "--slack-file", slackFile},
		{"chat", "draft-discard", "alpha"},
		{"chat", "interrupt"},
	}
	for _, args := range usageCases {
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2", args, code)
		}
	}

	// 9. RPC error exits 1 with the fully-qualified RPC name on stderr.
	out.Reset()
	errBuf.Reset()
	failMethod = "ReactToGrokBotMessage"
	if code := Run(ctx, []string{"chat", "react", "alpha", "entry-9", "sparkle", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/ReactToGrokBotMessage") {
		t.Fatalf("rpc name missing from stderr:\n%s", errBuf.String())
	}
	failMethod = ""

	// 10. react refusal exits 1 and reports refused on stderr.
	out.Reset()
	errBuf.Reset()
	reactRefusal = true
	if code := Run(ctx, []string{"chat", "react", "alpha", "entry-10", "sparkle", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("refused react exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "refused [RATE_LIMITED]: slow down") {
		t.Fatalf("unexpected refusal stderr:\n%s", errBuf.String())
	}
	reactRefusal = false

	// 11. draft-send accepted=false exits 1.
	out.Reset()
	errBuf.Reset()
	sendNotAccepted = true
	if code := Run(ctx, []string{"chat", "draft-send", "alpha", "entry-11", "--email-file", emailFile, "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("not-accepted draft-send exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "not accepted") {
		t.Fatalf("unexpected not-accepted stderr:\n%s", errBuf.String())
	}
	sendNotAccepted = false
}
