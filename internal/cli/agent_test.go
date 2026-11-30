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
	"time"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func TestCLIAgentCreate(t *testing.T) {
	instrPath := filepath.Join(t.TempDir(), "instructions.txt")
	const instrText = "You are a Career Designer test agent.\nFocus on clarity."
	if err := os.WriteFile(instrPath, []byte(instrText), 0o600); err != nil {
		t.Fatalf("write instructions file: %v", err)
	}

	t.Run("creates temporal agent without purpose and prints note in text and json modes", func(t *testing.T) {
		var sawPath, sawLegacyAgentID, sawName, sawDesc, sawAgentID string
		var sawPurpose bool
		var sawHarness uint64

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sawPath = r.URL.Path
			if r.URL.Path != "/"+grokbot.ServiceGrokBot+"/CreateGrokBotTemporalAgent" {
				t.Fatalf("unexpected RPC path: %s", r.URL.Path)
			}
			sawLegacyAgentID, sawName, sawDesc, sawAgentID = "", "", "", ""
			sawPurpose = false
			sawHarness = 0
			body, _ := io.ReadAll(r.Body)
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					sawLegacyAgentID = string(f.Bytes)
				case 2:
					sawName = string(f.Bytes)
				case 3:
					sawDesc = string(f.Bytes)
				case 8:
					sawAgentID = string(f.Bytes)
				case 9:
					sawHarness = f.Varint
				case 12:
					sawPurpose = true
				}
				return nil
			})

			agent := wire.AppendStringField(nil, 1, "row-agent-1")
			agent = wire.AppendStringField(agent, 3, sawName)
			agent = wire.AppendStringField(agent, 12, "agent-uuid-created")
			agent = wire.AppendStringField(agent, 13, "temporal")
			agent = wire.AppendUint64Field(agent, 19, grokbot.AgentKindAgent)

			resp := wire.AppendBytesField(nil, 1, agent)
			resp = wire.AppendUint64Field(resp, 2, grokbot.HarnessKindTemporal)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
		ctx := context.Background()

		if code := Run(ctx, []string{"agent", "create", "--name", "Career Designer", "--instructions-file", instrPath}, opts); code != 0 {
			t.Fatalf("agent create exited %d: %s", code, errBuf.String())
		}
		if sawPath != "/"+grokbot.ServiceGrokBot+"/CreateGrokBotTemporalAgent" {
			t.Fatalf("unexpected path: %s", sawPath)
		}
		if sawPurpose {
			t.Fatal("expected purpose field 12 to be omitted on CreateGrokBotTemporalAgent wire request")
		}
		if sawName != "Career Designer" || sawDesc != "" || sawHarness != grokbot.HarnessKindTemporal || sawAgentID == "" || sawLegacyAgentID != sawAgentID {
			t.Fatalf("unexpected request fields: name=%q desc=%q harness=%d agent_id=%q legacy_agent_id=%q", sawName, sawDesc, sawHarness, sawAgentID, sawLegacyAgentID)
		}
		txt := out.String()
		if !strings.Contains(txt, "agent-uuid-created") || !strings.Contains(txt, "Career Designer") || !strings.Contains(txt, "NOT attached") {
			t.Fatalf("expected id, name, and not-attached note in stdout, got:\n%s", txt)
		}

		// Verify --description passes through when provided.
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, []string{"agent", "create", "--name", "Career Designer", "--description", "Custom desc", "--instructions-file", instrPath}, opts); code != 0 {
			t.Fatalf("agent create --description exited %d: %s", code, errBuf.String())
		}
		if sawDesc != "Custom desc" || sawPurpose || sawLegacyAgentID != sawAgentID || sawAgentID == "" {
			t.Fatalf("unexpected request fields with --description: desc=%q sawPurpose=%v agent_id=%q legacy_agent_id=%q", sawDesc, sawPurpose, sawAgentID, sawLegacyAgentID)
		}

		// Verify --json emits id, name, and note cleanly.
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, []string{"agent", "create", "--name", "Career Designer", "--instructions-file", instrPath, "--json"}, opts); code != 0 {
			t.Fatalf("agent create --json exited %d: %s", code, errBuf.String())
		}
		var created grokbot.Agent
		if err := json.Unmarshal(out.Bytes(), &created); err != nil {
			t.Fatalf("unmarshal json as Agent: %v\nout=%s", err, out.String())
		}
		if created.AgentID != "agent-uuid-created" || created.Name != "Career Designer" || created.Harness != "temporal" {
			t.Fatalf("unexpected json agent: %+v", created)
		}
		var rep CreateAgentReport
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("unmarshal json as CreateAgentReport: %v\nout=%s", err, out.String())
		}
		if rep.InstructionsAttached || !strings.Contains(rep.Note, "NOT attached") || rep.InstructionsMessageID != "" {
			t.Fatalf("unexpected create report: %+v", rep)
		}
	})

	t.Run("--send-instructions sends instructions as first message via normal send path and prints message id", func(t *testing.T) {
		var sawPaths []string
		var sawPurpose bool
		var sawSessionsAgent, sawSendAgent, sawSendSession, sawSendText, sawSendMsgID string

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sawPaths = append(sawPaths, r.URL.Path)
			body, _ := io.ReadAll(r.Body)
			switch r.URL.Path {
			case "/" + grokbot.ServiceGrokBot + "/CreateGrokBotTemporalAgent":
				var name string
				_ = wire.Decode(body, func(f wire.Field) error {
					switch f.Num {
					case 2:
						name = string(f.Bytes)
					case 12:
						sawPurpose = true
					}
					return nil
				})
				agent := wire.AppendStringField(nil, 1, "row-send-1")
				agent = wire.AppendStringField(agent, 3, name)
				agent = wire.AppendStringField(agent, 12, "agent-uuid-send")
				agent = wire.AppendStringField(agent, 13, "temporal")
				resp := wire.AppendBytesField(nil, 1, agent)
				resp = wire.AppendUint64Field(resp, 2, grokbot.HarnessKindTemporal)
				_, _ = w.Write(resp)
			case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
				_ = wire.Decode(body, func(f wire.Field) error {
					if f.Num == 1 {
						sawSessionsAgent = string(f.Bytes)
					}
					return nil
				})
				s := wire.AppendStringField(nil, 1, sawSessionsAgent)
				s = wire.AppendStringField(s, 2, "sess-main-new")
				s = wire.AppendUint64Field(s, 3, grokbot.SessionKindMain)
				_, _ = w.Write(wire.AppendBytesField(nil, 1, s))
			case "/" + grokbot.ServiceGrokBot + "/SendGrokBotUserMessage":
				_ = wire.Decode(body, func(f wire.Field) error {
					switch f.Num {
					case 1:
						sawSendAgent = string(f.Bytes)
					case 2:
						sawSendMsgID = string(f.Bytes)
					case 3:
						sawSendText = string(f.Bytes)
					case 15:
						sawSendSession = string(f.Bytes)
					}
					return nil
				})
				resp := wire.AppendBoolField(nil, 1, true)
				resp = wire.AppendUint64Field(resp, 4, grokbot.DeliveryAcceptedTemporal)
				_, _ = w.Write(resp)
			default:
				t.Fatalf("unexpected RPC path: %s", r.URL.Path)
			}
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
		code := Run(context.Background(), []string{
			"agent", "create", "--name", "Career Designer", "--instructions-file", instrPath, "--send-instructions",
		}, opts)
		if code != 0 {
			t.Fatalf("agent create --send-instructions exited %d: %s", code, errBuf.String())
		}
		if sawPurpose {
			t.Fatal("expected purpose omitted even with --send-instructions")
		}
		if len(sawPaths) != 3 ||
			sawPaths[0] != "/"+grokbot.ServiceGrokBot+"/CreateGrokBotTemporalAgent" ||
			sawPaths[1] != "/"+grokbot.ServiceGrokBot+"/ListGrokBotAgentSessions" ||
			sawPaths[2] != "/"+grokbot.ServiceGrokBot+"/SendGrokBotUserMessage" {
			t.Fatalf("unexpected RPC call sequence: %v", sawPaths)
		}
		if sawSessionsAgent != "agent-uuid-send" || sawSendAgent != "agent-uuid-send" || sawSendSession != "sess-main-new" || sawSendText != instrText || sawSendMsgID == "" {
			t.Fatalf("unexpected send params: sessionsAgent=%q sendAgent=%q sess=%q text=%q msgID=%q",
				sawSessionsAgent, sawSendAgent, sawSendSession, sawSendText, sawSendMsgID)
		}
		txt := out.String()
		if !strings.Contains(txt, "NOT attached") || !strings.Contains(txt, sawSendMsgID) {
			t.Fatalf("expected note and sent message_id %q in stdout, got:\n%s", sawSendMsgID, txt)
		}

		// Also verify --json with --send-instructions includes instructions_message_id.
		out.Reset()
		errBuf.Reset()
		sawPaths = nil
		code = Run(context.Background(), []string{
			"agent", "create", "--name", "Career Designer", "--instructions-file", instrPath, "--send-instructions", "--json",
		}, opts)
		if code != 0 {
			t.Fatalf("agent create --send-instructions --json exited %d: %s", code, errBuf.String())
		}
		var rep CreateAgentReport
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("unmarshal json: %v\nout=%s", err, out.String())
		}
		if rep.InstructionsMessageID == "" || rep.InstructionsMessageID != sawSendMsgID || rep.InstructionsAttached {
			t.Fatalf("unexpected CreateAgentReport: %+v (want msgID=%q)", rep, sawSendMsgID)
		}
	})

	t.Run("--send-instructions failure reports created agent id and exits 1", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/" + grokbot.ServiceGrokBot + "/CreateGrokBotTemporalAgent":
				agent := wire.AppendStringField(nil, 1, "row-1")
				agent = wire.AppendStringField(agent, 3, "Career Designer")
				agent = wire.AppendStringField(agent, 12, "agent-created-ok")
				agent = wire.AppendStringField(agent, 13, "temporal")
				_, _ = w.Write(wire.AppendBytesField(nil, 1, agent))
			case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
				_, _ = w.Write(nil)
			case "/" + grokbot.ServiceGrokBot + "/SendGrokBotUserMessage":
				ref := wire.AppendStringField(nil, 1, "UNAVAILABLE")
				ref = wire.AppendStringField(ref, 2, "This Bot is unavailable")
				resp := wire.AppendUint64Field(nil, 4, grokbot.DeliveryRefused)
				resp = wire.AppendBytesField(resp, 5, ref)
				_, _ = w.Write(resp)
			}
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
		code := Run(context.Background(), []string{
			"agent", "create", "--name", "Career Designer", "--instructions-file", instrPath, "--send-instructions",
		}, opts)
		if code != 1 {
			t.Fatalf("expected exit 1 on send failure, got %d", code)
		}
		if !strings.Contains(errBuf.String(), "agent-created-ok") || !strings.Contains(errBuf.String(), "This Bot is unavailable") {
			t.Fatalf("expected created agent id and refusal error on stderr, got: %s", errBuf.String())
		}
	})

	t.Run("server error surfaces cleanly", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":"permission_denied","message":"temporal agent creation disabled"}`))
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
		code := Run(context.Background(), []string{"agent", "create", "--name", "Career Designer", "--instructions-file", instrPath}, opts)
		if code != 1 {
			t.Fatalf("expected exit 1 on server error, got %d", code)
		}
		if !strings.Contains(errBuf.String(), "temporal agent creation disabled") {
			t.Fatalf("expected server error on stderr, got: %s", errBuf.String())
		}
		if out.Len() != 0 {
			t.Fatalf("expected empty stdout on error, got: %s", out.String())
		}
	})

	t.Run("validation and help text", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		opts := Options{Stdout: &out, Stderr: &errBuf}

		if code := Run(context.Background(), []string{"agent", "--help"}, opts); code != 0 {
			t.Fatalf("agent --help exited %d", code)
		}
		if !strings.Contains(out.String(), "CreateGrokBotTemporalAgent") {
			t.Fatalf("help text must document RPC choice, got:\n%s", out.String())
		}

		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), []string{"agent", "create", "--instructions-file", instrPath}, opts); code != 2 {
			t.Fatalf("missing --name exited %d, want 2", code)
		}

		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), []string{"agent", "create", "--name", "Career Designer"}, opts); code != 2 {
			t.Fatalf("missing --instructions-file exited %d, want 2", code)
		}

		emptyFile := filepath.Join(t.TempDir(), "empty.txt")
		_ = os.WriteFile(emptyFile, []byte("   \n"), 0o600)
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), []string{"agent", "create", "--name", "Career Designer", "--instructions-file", emptyFile}, opts); code != 2 {
			t.Fatalf("empty instructions file exited %d, want 2", code)
		}
	})

	t.Run("global --account flag selects named account", func(t *testing.T) {
		dir := t.TempDir()
		accPath := filepath.Join(dir, "accounts.json")
		tokMain := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "main-user"})
		tokGrok2 := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "grok2-user"})
		if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth.json"), auth.Tokens{AccessToken: tokMain}); err != nil {
			t.Fatal(err)
		}
		if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth-grok2.json"), auth.Tokens{AccessToken: tokGrok2}); err != nil {
			t.Fatal(err)
		}

		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			agent := wire.AppendStringField(nil, 1, "id-grok2")
			agent = wire.AppendStringField(agent, 3, "Career Designer")
			agent = wire.AppendStringField(agent, 12, "agent-grok2")
			agent = wire.AppendStringField(agent, 13, "temporal")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, agent))
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		opts := Options{
			Backend:      srv.URL,
			HTTPClient:   srv.Client(),
			AccountsPath: accPath,
			Stdout:       &out,
			Stderr:       &errBuf,
		}
		code := Run(context.Background(), []string{"agent", "create", "--name", "Career Designer", "--instructions-file", instrPath, "--account", "grok2"}, opts)
		if code != 0 {
			t.Fatalf("agent create --account grok2 exited %d: %s", code, errBuf.String())
		}
		if gotAuth != "Bearer "+tokGrok2 {
			t.Fatalf("Authorization header = %q, want Bearer %q", gotAuth, tokGrok2)
		}
	})
}

func TestCLIAgentUpdateDeleteSessions(t *testing.T) {
	var deletedID string
	var lastUpdateID, lastUpdateName, lastUpdateDesc, lastUpdateTitle, lastUpdateShape, lastUpdateColor string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			a1 := wire.AppendStringField(nil, 1, "row-id-1")
			a1 = wire.AppendStringField(a1, 2, "uuid-1")
			a1 = wire.AppendStringField(a1, 3, "Designer")
			a1 = wire.AppendStringField(a1, 4, "Old description")
			a1 = wire.AppendStringField(a1, 5, "Old title")
			a1 = wire.AppendStringField(a1, 6, "circle")
			a1 = wire.AppendStringField(a1, 7, "emerald")
			a1 = wire.AppendStringField(a1, 12, "uuid-1")
			a1 = wire.AppendStringField(a1, 13, "temporal")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a1))

		case "/" + grokbot.ServiceGrokBot + "/UpdateGrokBotAgent":
			lastUpdateID, lastUpdateName, lastUpdateDesc, lastUpdateTitle, lastUpdateShape, lastUpdateColor = "", "", "", "", "", ""
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					lastUpdateID = string(f.Bytes)
				case 2:
					lastUpdateName = string(f.Bytes)
				case 3:
					lastUpdateDesc = string(f.Bytes)
				case 4:
					lastUpdateTitle = string(f.Bytes)
				case 5:
					lastUpdateShape = string(f.Bytes)
				case 6:
					lastUpdateColor = string(f.Bytes)
				}
				return nil
			})
			a := wire.AppendStringField(nil, 1, lastUpdateID)
			a = wire.AppendStringField(a, 3, lastUpdateName)
			a = wire.AppendStringField(a, 4, lastUpdateDesc)
			a = wire.AppendStringField(a, 5, lastUpdateTitle)
			a = wire.AppendStringField(a, 6, lastUpdateShape)
			a = wire.AppendStringField(a, 7, lastUpdateColor)
			a = wire.AppendStringField(a, 12, "uuid-1")
			a = wire.AppendStringField(a, 13, "temporal")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))

		case "/" + grokbot.ServiceGrokBot + "/DeleteGrokBotAgent":
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					deletedID = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(nil)

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			s1 := wire.AppendStringField(nil, 1, "uuid-1")
			s1 = wire.AppendStringField(s1, 2, "sess-main")
			s1 = wire.AppendUint64Field(s1, 3, grokbot.SessionKindMain)
			s1 = wire.AppendInt64Field(s1, 5, 1700000010000)

			s2 := wire.AppendStringField(nil, 1, "uuid-1")
			s2 = wire.AppendStringField(s2, 2, "sess-dm")
			s2 = wire.AppendUint64Field(s2, 3, grokbot.SessionKindDM)
			s2 = wire.AppendInt64Field(s2, 5, 1700000020000)

			resp := wire.AppendBytesField(nil, 1, s1)
			resp = wire.AppendBytesField(resp, 1, s2)
			_, _ = w.Write(resp)

		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{
		Client:     newTestCLIClient(srv),
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Stdout:     &out,
		Stderr:     &errBuf,
	}
	ctx := context.Background()

	// 1. agent update preserves unchanged fields including avatar.
	if code := Run(ctx, []string{"agent", "update", "Designer", "--title", "Principal Designer"}, opts); code != 0 {
		t.Fatalf("agent update exited %d: %s", code, errBuf.String())
	}
	if lastUpdateID != "row-id-1" || lastUpdateName != "Designer" || lastUpdateDesc != "Old description" || lastUpdateTitle != "Principal Designer" || lastUpdateShape != "circle" || lastUpdateColor != "emerald" {
		t.Fatalf("unexpected UpdateGrokBotAgent fields: id=%q name=%q desc=%q title=%q shape=%q color=%q",
			lastUpdateID, lastUpdateName, lastUpdateDesc, lastUpdateTitle, lastUpdateShape, lastUpdateColor)
	}
	if !strings.Contains(out.String(), "Principal Designer") {
		t.Fatalf("expected updated title in output, got:\n%s", out.String())
	}

	// 2. agent update --purpose-file fails cleanly with schema explanation.
	purposeFile := filepath.Join(t.TempDir(), "purpose.txt")
	_ = os.WriteFile(purposeFile, []byte("new purpose"), 0o600)
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"agent", "update", "Designer", "--purpose-file", purposeFile}, opts); code != 2 {
		t.Fatalf("agent update --purpose-file exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "UpdateGrokBotAgentRequest") {
		t.Fatalf("expected schema explanation for --purpose-file, got: %s", errBuf.String())
	}

	// 3. agent sessions prints readable table and --json.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"agent", "sessions", "Designer"}, opts); code != 0 {
		t.Fatalf("agent sessions exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "sess-main") || !strings.Contains(out.String(), "MAIN") || !strings.Contains(out.String(), "2023-11-14T22:13:30Z") {
		t.Fatalf("unexpected agent sessions output:\n%s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"agent", "sessions", "--json", "uuid-1"}, opts); code != 0 {
		t.Fatalf("agent sessions --json exited %d: %s", code, errBuf.String())
	}
	var sessions []grokbot.Session
	if err := json.Unmarshal(out.Bytes(), &sessions); err != nil || len(sessions) != 2 || sessions[1].Kind != "DM" {
		t.Fatalf("unexpected sessions json: err=%v out=%s", err, out.String())
	}

	// 4. agent delete requires exact-name match and sends internal id.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"agent", "delete", "designer"}, opts); code != 1 {
		t.Fatalf("agent delete case-mismatch exited %d, want 1", code)
	}
	if deletedID != "" {
		t.Fatalf("case-mismatched delete should not call DeleteGrokBotAgent, got id=%q", deletedID)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"agent", "delete", "Designer"}, opts); code != 0 {
		t.Fatalf("agent delete exited %d: %s", code, errBuf.String())
	}
	if deletedID != "row-id-1" {
		t.Fatalf("deletedID = %q, want row-id-1 (internal id)", deletedID)
	}
	if !strings.Contains(out.String(), "Designer") || !strings.Contains(out.String(), "row-id-1") {
		t.Fatalf("expected deleted agent details in output, got: %s", out.String())
	}
}

func TestCLIAgentDeleteTitledName(t *testing.T) {
	var deletedID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			a := wire.AppendStringField(nil, 1, "row-titled-1")
			a = wire.AppendStringField(a, 2, "uuid-titled-1")
			a = wire.AppendStringField(a, 3, "Designer · Principal Designer")
			a = wire.AppendStringField(a, 5, "Principal Designer")
			a = wire.AppendStringField(a, 12, "uuid-titled-1")
			a = wire.AppendStringField(a, 13, "temporal")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))
		case "/" + grokbot.ServiceGrokBot + "/DeleteGrokBotAgent":
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					deletedID = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(nil)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), []string{"agent", "delete", "Designer"}, opts); code != 0 {
		t.Fatalf("agent delete titled agent by plain name exited %d: %s", code, errBuf.String())
	}
	if deletedID != "row-titled-1" {
		t.Fatalf("deletedID = %q, want row-titled-1", deletedID)
	}
}

func TestCLIAgentMainAndDefaultResolution(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")
	cfgPath := filepath.Join(dir, "config.json")
	watchStatePath := filepath.Join(dir, "watch-state.json")

	tokMain := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "main-user"})
	tokGrok2 := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "grok2-user"})
	if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth.json"), auth.Tokens{AccessToken: tokMain}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth-grok2.json"), auth.Tokens{AccessToken: tokGrok2}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GROKBOT_AUTH_FILE", filepath.Join(dir, "cursor-auth.json"))

	var lastSendAgent, lastThreadAgent, lastStatusAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			a1 := encodeTestAgent("id-1", "agent-alpha", "alpha")
			a2 := encodeTestAgent("id-2", "agent-beta", "beta")
			resp := wire.AppendBytesField(nil, 1, a1)
			resp = wire.AppendBytesField(resp, 1, a2)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			var agentID string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					agentID = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession(agentID, "sess-"+agentID, grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/SendGrokBotUserMessage":
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					lastSendAgent = string(f.Bytes)
				}
				return nil
			})
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendUint64Field(resp, 4, grokbot.DeliveryAcceptedBox)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			var agentID string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					agentID = string(f.Bytes)
				}
				return nil
			})
			lastThreadAgent = agentID
			e := encodeTestEntry(mockEntry{seq: 1, kind: "send-message", entryID: "e1", body: `{"message":{"type":"text","content":"msg from ` + agentID + `"}}`})
			resp := wire.AppendBytesField(nil, 1, e)
			resp = wire.AppendUint32Field(resp, 2, 1)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotSendStatus":
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					lastStatusAgent = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(wire.AppendUint64Field(nil, 1, grokbot.SendStatusAccepted))
		case "/" + grokbot.ServiceGrokBot + "/GetSandBoxRunState":
			_, _ = w.Write(wire.AppendUint64Field(nil, 1, grokbot.SandBoxRunStateHibernated))
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{
		Backend:        srv.URL,
		HTTPClient:     srv.Client(),
		AccountsPath:   accPath,
		ConfigPath:     cfgPath,
		WatchStatePath: watchStatePath,
		Stdout:         &out,
		Stderr:         &errBuf,
	}
	ctx := context.Background()

	// 1. Before designation: send/thread/sandbox without bot name keep error behavior; status keeps empty agentID.
	for _, argv := range [][]string{
		{"send", "hello"},
		{"thread"},
		{"sandbox"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, argv, opts); code != 2 {
			t.Fatalf("Run(%v) without main exited %d, want 2", argv, code)
		}
	}
	if code := Run(ctx, []string{"status", "msg-0"}, opts); code != 0 {
		t.Fatalf("status without main exited %d: %s", code, errBuf.String())
	}
	if lastStatusAgent != "" {
		t.Fatalf("expected empty status agent without main, got %q", lastStatusAgent)
	}

	// 2. Designate main agent per account (0600 config.json) and print designations.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"agent", "main", "alpha"}, opts); code != 0 {
		t.Fatalf("agent main alpha exited %d: %s", code, errBuf.String())
	}
	if code := Run(ctx, []string{"agent", "main", "--account", "grok2", "beta"}, opts); code != 0 {
		t.Fatalf("agent main --account grok2 beta exited %d: %s", code, errBuf.String())
	}
	info, err := os.Stat(cfgPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("config.json stat err=%v mode=%v, want 0600", err, info)
	}

	out.Reset()
	if code := Run(ctx, []string{"agent", "main"}, opts); code != 0 {
		t.Fatalf("agent main list exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "main") || !strings.Contains(out.String(), "alpha") || !strings.Contains(out.String(), "grok2") || !strings.Contains(out.String(), "beta") {
		t.Fatalf("unexpected agent main output:\n%s", out.String())
	}

	// 3. send/thread/status/sandbox/watch fall back to account's designated main agent.
	out.Reset()
	if code := Run(ctx, []string{"send", "--message-id", "m1", "hello main"}, opts); code != 0 {
		t.Fatalf("send with main fallback exited %d: %s", code, errBuf.String())
	}
	if lastSendAgent != "agent-alpha" {
		t.Fatalf("send fallback agent = %q, want agent-alpha", lastSendAgent)
	}

	// grok2 account uses beta as main.
	out.Reset()
	if code := Run(ctx, []string{"--account", "grok2", "send", "--message-id", "m2", "hello grok2"}, opts); code != 0 {
		t.Fatalf("send grok2 with main fallback exited %d: %s", code, errBuf.String())
	}
	if lastSendAgent != "agent-beta" {
		t.Fatalf("grok2 send fallback agent = %q, want agent-beta", lastSendAgent)
	}

	// Explicit name / --bot always wins over designated main.
	out.Reset()
	if code := Run(ctx, []string{"send", "--message-id", "m3", "beta", "explicit pos"}, opts); code != 0 {
		t.Fatalf("send explicit pos exited %d: %s", code, errBuf.String())
	}
	if lastSendAgent != "agent-beta" {
		t.Fatalf("send explicit pos agent = %q, want agent-beta", lastSendAgent)
	}
	out.Reset()
	if code := Run(ctx, []string{"send", "--bot", "beta", "--message-id", "m4", "explicit flag"}, opts); code != 0 {
		t.Fatalf("send explicit --bot exited %d: %s", code, errBuf.String())
	}
	if lastSendAgent != "agent-beta" {
		t.Fatalf("send explicit --bot agent = %q, want agent-beta", lastSendAgent)
	}

	// thread fallback + override
	out.Reset()
	if code := Run(ctx, []string{"thread"}, opts); code != 0 {
		t.Fatalf("thread fallback exited %d: %s", code, errBuf.String())
	}
	if lastThreadAgent != "agent-alpha" {
		t.Fatalf("thread fallback agent = %q, want agent-alpha", lastThreadAgent)
	}
	out.Reset()
	if code := Run(ctx, []string{"thread", "--bot", "beta"}, opts); code != 0 {
		t.Fatalf("thread --bot exited %d: %s", code, errBuf.String())
	}
	if lastThreadAgent != "agent-beta" {
		t.Fatalf("thread --bot agent = %q, want agent-beta", lastThreadAgent)
	}

	// status fallback + override
	out.Reset()
	if code := Run(ctx, []string{"status", "msg-main"}, opts); code != 0 {
		t.Fatalf("status fallback exited %d: %s", code, errBuf.String())
	}
	if lastStatusAgent != "agent-alpha" {
		t.Fatalf("status fallback agent = %q, want agent-alpha", lastStatusAgent)
	}
	out.Reset()
	if code := Run(ctx, []string{"status", "--bot", "beta", "msg-override"}, opts); code != 0 {
		t.Fatalf("status --bot exited %d: %s", code, errBuf.String())
	}
	if lastStatusAgent != "agent-beta" {
		t.Fatalf("status --bot agent = %q, want agent-beta", lastStatusAgent)
	}

	// sandbox fallback + override
	out.Reset()
	if code := Run(ctx, []string{"sandbox", "--json"}, opts); code != 0 {
		t.Fatalf("sandbox fallback exited %d: %s", code, errBuf.String())
	}
	var sbRep SandboxReport
	if err := json.Unmarshal(out.Bytes(), &sbRep); err != nil || sbRep.AgentID != "agent-alpha" {
		t.Fatalf("sandbox fallback report err=%v rep=%+v", err, sbRep)
	}
	out.Reset()
	if code := Run(ctx, []string{"sandbox", "--bot", "beta", "--json"}, opts); code != 0 {
		t.Fatalf("sandbox --bot exited %d: %s", code, errBuf.String())
	}
	if err := json.Unmarshal(out.Bytes(), &sbRep); err != nil || sbRep.AgentID != "agent-beta" {
		t.Fatalf("sandbox --bot report err=%v rep=%+v", err, sbRep)
	}

	// watch fallback watches only main (alpha), and --bot beta overrides.
	out.Reset()
	if code := Run(ctx, []string{"watch", "--from-start", "--once"}, opts); code != 0 {
		t.Fatalf("watch fallback exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "[alpha]") || strings.Contains(out.String(), "[beta]") {
		t.Fatalf("watch fallback should only emit alpha, got:\n%s", out.String())
	}
	out.Reset()
	if code := Run(ctx, []string{"watch", "--bot", "beta", "--from-start", "--once"}, opts); code != 0 {
		t.Fatalf("watch --bot beta exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "[beta]") || strings.Contains(out.String(), "[alpha]") {
		t.Fatalf("watch --bot beta should only emit beta, got:\n%s", out.String())
	}
}

func TestCLIAgentProbeCreate(t *testing.T) {
	t.Run("prints one line per variant with status, connect code, and created agent_id", func(t *testing.T) {
		var sawPaths []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sawPaths = append(sawPaths, r.URL.Path)
			body, _ := io.ReadAll(r.Body)
			var name string
			var hasOriginWeb bool
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 2:
					name = string(f.Bytes)
				case 13:
					if string(f.Bytes) == "web" {
						hasOriginWeb = true
					}
				}
				return nil
			})

			if hasOriginWeb {
				agent := wire.AppendStringField(nil, 1, "row-web")
				agent = wire.AppendStringField(agent, 3, name)
				agent = wire.AppendStringField(agent, 12, "agent-web-999")
				agent = wire.AppendStringField(agent, 13, "temporal")
				_, _ = w.Write(wire.AppendBytesField(nil, 1, agent))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"bad create"}`))
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
		code := Run(context.Background(), []string{"agent", "probe-create"}, opts)
		if code != 0 {
			t.Fatalf("agent probe-create exited %d: %s", code, errBuf.String())
		}
		if len(sawPaths) != 10 {
			t.Fatalf("expected 10 RPC calls, got %d", len(sawPaths))
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 10 {
			t.Fatalf("expected 10 output lines, got %d:\n%s", len(lines), out.String())
		}
		if !strings.Contains(lines[0], "baseline") || !strings.Contains(lines[0], "400") || !strings.Contains(lines[0], "invalid_argument") {
			t.Fatalf("unexpected baseline line: %q", lines[0])
		}
		if !strings.Contains(lines[9], "full-web") || !strings.Contains(lines[9], "200") || !strings.Contains(lines[9], "agent-web-999") {
			t.Fatalf("unexpected full-web line: %q", lines[9])
		}
	})

	t.Run("supports --account flag and --json output", func(t *testing.T) {
		dir := t.TempDir()
		accPath := filepath.Join(dir, "accounts.json")
		tokMain := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "main-user"})
		tokGrok2 := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "grok2-user"})
		if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth.json"), auth.Tokens{AccessToken: tokMain}); err != nil {
			t.Fatal(err)
		}
		if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth-grok2.json"), auth.Tokens{AccessToken: tokGrok2}); err != nil {
			t.Fatal(err)
		}

		var gotAuth []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = append(gotAuth, r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"still 400"}`))
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		opts := Options{
			Backend:      srv.URL,
			HTTPClient:   srv.Client(),
			AccountsPath: accPath,
			Stdout:       &out,
			Stderr:       &errBuf,
		}
		code := Run(context.Background(), []string{"agent", "probe-create", "--account", "grok2", "--json"}, opts)
		if code != 0 {
			t.Fatalf("agent probe-create --account grok2 --json exited %d: %s", code, errBuf.String())
		}
		if len(gotAuth) != 10 {
			t.Fatalf("expected 10 calls, got %d", len(gotAuth))
		}
		for i, authHdr := range gotAuth {
			if authHdr != "Bearer "+tokGrok2 {
				t.Fatalf("call %d Authorization = %q, want Bearer %q", i, authHdr, tokGrok2)
			}
		}
		var results []grokbot.CreateProbeResult
		if err := json.Unmarshal(out.Bytes(), &results); err != nil {
			t.Fatalf("unmarshal json: %v\nout=%s", err, out.String())
		}
		if len(results) != 10 || results[0].Variant != "baseline" || results[0].ConnectCode != "invalid_argument" {
			t.Fatalf("unexpected json results: %+v", results)
		}
	})

	t.Run("help and unexpected positional args", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		opts := Options{Stdout: &out, Stderr: &errBuf}
		if code := Run(context.Background(), []string{"agent", "probe-create", "--help"}, opts); code != 0 {
			t.Fatalf("probe-create --help exited %d", code)
		}
		if !strings.Contains(errBuf.String(), "probe-create") {
			t.Fatalf("unexpected help text: stdout=%q stderr=%q", out.String(), errBuf.String())
		}

		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), []string{"agent", "probe-create", "extra-arg"}, opts); code != 2 {
			t.Fatalf("probe-create extra-arg exited %d, want 2", code)
		}
	})
}
