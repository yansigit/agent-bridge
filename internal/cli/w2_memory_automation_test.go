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

func TestCLIW2MemoryAndAutomationCommands(t *testing.T) {
	var failMethod string
	var gotMemory struct {
		agentID string
		profile string
		logs    map[string]string
	}
	var gotDelete struct {
		agentID      string
		automationID string
		timeZone     string
	}
	var gotSet struct {
		agentID      string
		automationID string
		enabled      bool
		enabledSet   bool
		timeZone     string
	}

	decodeFolder := func(data []byte) (string, map[string]string) {
		profile := ""
		logs := make(map[string]string)
		_ = wire.Decode(data, func(f wire.Field) error {
			switch f.Num {
			case 1:
				profile = string(f.Bytes)
			case 2:
				var k, v string
				_ = wire.Decode(f.Bytes, func(inner wire.Field) error {
					switch inner.Num {
					case 1:
						k = string(inner.Bytes)
					case 2:
						v = string(inner.Bytes)
					}
					return nil
				})
				logs[k] = v
			}
			return nil
		})
		return profile, logs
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

		case "/" + grokbot.ServiceGrokBot + "/PutGrokBotMemoryShard":
			gotMemory = struct {
				agentID string
				profile string
				logs    map[string]string
			}{}
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotMemory.agentID = string(f.Bytes)
				case 2:
					gotMemory.profile, gotMemory.logs = decodeFolder(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(wire.AppendUint32Field(nil, 1, 12))

		case "/" + grokbot.ServiceGrokBot + "/DeleteGrokBotAgentAutomation":
			gotDelete = struct {
				agentID      string
				automationID string
				timeZone     string
			}{}
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotDelete.agentID = string(f.Bytes)
				case 2:
					gotDelete.automationID = string(f.Bytes)
				case 3:
					gotDelete.timeZone = string(f.Bytes)
				}
				return nil
			})
			a := wire.AppendStringField(nil, 1, "auto-2")
			a = wire.AppendStringField(a, 2, `{"name":"weekly-digest"}`)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))

		case "/" + grokbot.ServiceGrokBot + "/SetGrokBotAgentAutomationEnabled":
			gotSet = struct {
				agentID      string
				automationID string
				enabled      bool
				enabledSet   bool
				timeZone     string
			}{}
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotSet.agentID = string(f.Bytes)
				case 2:
					gotSet.automationID = string(f.Bytes)
				case 3:
					gotSet.enabled = f.Varint != 0
					gotSet.enabledSet = true
				case 4:
					gotSet.timeZone = string(f.Bytes)
				}
				return nil
			})
			a := wire.AppendStringField(nil, 1, "auto-2")
			a = wire.AppendStringField(a, 2, `{"name":"weekly-digest","enabled":true}`)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentAutomations":
			a := wire.AppendStringField(nil, 1, "auto-list")
			a = wire.AppendStringField(a, 2, `{"name":"list-item"}`)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))

		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	dir := t.TempDir()
	profilePath := filepath.Join(dir, "profile.txt")
	logAPath := filepath.Join(dir, "log-a.txt")
	logBPath := filepath.Join(dir, "log-b.txt")
	if err := os.WriteFile(profilePath, []byte("PROFILE_SECRET_BODY"), 0o600); err != nil {
		t.Fatalf("write profile: %v", err)
	}
	if err := os.WriteFile(logAPath, []byte("LOG_SECRET_A"), 0o600); err != nil {
		t.Fatalf("write log a: %v", err)
	}
	if err := os.WriteFile(logBPath, []byte("LOG_SECRET_B"), 0o600); err != nil {
		t.Fatalf("write log b: %v", err)
	}

	// 1. memory put with profile file + two log files, --json.
	out.Reset()
	errBuf.Reset()
	args := []string{"admin", "memory", "put", "alpha", "--profile-file", profilePath, "--log", "a=" + logAPath, "--log", "b=" + logBPath, "--json"}
	if code := Run(ctx, args, opts); code != 0 {
		t.Fatalf("admin memory put --json exited %d: %s", code, errBuf.String())
	}
	if gotMemory.agentID != "agent-1" || gotMemory.profile != "PROFILE_SECRET_BODY" {
		t.Fatalf("unexpected memory request: %+v", gotMemory)
	}
	if gotMemory.logs["a"] != "LOG_SECRET_A" || gotMemory.logs["b"] != "LOG_SECRET_B" {
		t.Fatalf("unexpected log payload: %+v", gotMemory.logs)
	}
	var report MemoryPutReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Version != 12 {
		t.Fatalf("unexpected memory put json: err=%v out=%s", err, out.String())
	}
	for _, secret := range []string{"PROFILE_SECRET_BODY", "LOG_SECRET_A", "LOG_SECRET_B"} {
		if strings.Contains(out.String(), secret) || strings.Contains(errBuf.String(), secret) {
			t.Fatalf("memory content leaked: out=%q err=%q", out.String(), errBuf.String())
		}
	}

	// 2. memory put from stdin with --bot, human output.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader("STDIN_PROFILE_BODY")
	if code := Run(ctx, []string{"admin", "memory", "put", "--bot", "alpha", "--profile-stdin"}, opts); code != 0 {
		t.Fatalf("admin memory put --profile-stdin exited %d: %s", code, errBuf.String())
	}
	if gotMemory.agentID != "agent-1" || gotMemory.profile != "STDIN_PROFILE_BODY" {
		t.Fatalf("unexpected memory request: %+v", gotMemory)
	}
	if !strings.Contains(out.String(), "version 12") {
		t.Fatalf("unexpected memory put output:\n%s", out.String())
	}
	if strings.Contains(out.String(), "STDIN_PROFILE_BODY") || strings.Contains(errBuf.String(), "STDIN_PROFILE_BODY") {
		t.Fatalf("memory content leaked: out=%q err=%q", out.String(), errBuf.String())
	}
	opts.Stdin = nil

	// 3. memory put usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "memory", "put", "--profile-file", profilePath}, opts); code != 2 {
		t.Fatalf("missing bot exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "memory", "put", "alpha"}, opts); code != 2 {
		t.Fatalf("missing content exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "memory", "put", "alpha", "--profile-file", profilePath, "--profile-stdin"}, opts); code != 2 {
		t.Fatalf("both profile sources exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "memory", "put", "alpha", "--log", "broken"}, opts); code != 2 {
		t.Fatalf("bad log spec exited %d, want 2", code)
	}

	// 4. memory put RPC error exits 1 with the RPC name and no content leak.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader("RPC_PROFILE_SECRET")
	failMethod = "PutGrokBotMemoryShard"
	if code := Run(ctx, []string{"admin", "memory", "put", "alpha", "--profile-stdin"}, opts); code != 1 {
		t.Fatalf("memory put rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/PutGrokBotMemoryShard") {
		t.Fatalf("rpc name missing from stderr:\n%s", errBuf.String())
	}
	if strings.Contains(out.String(), "RPC_PROFILE_SECRET") || strings.Contains(errBuf.String(), "RPC_PROFILE_SECRET") {
		t.Fatalf("memory content leaked on rpc failure: out=%q err=%q", out.String(), errBuf.String())
	}
	failMethod = ""
	opts.Stdin = nil

	// 5. automations delete (human; remaining automations summarized).
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "automations", "delete", "alpha", "auto-1", "--time-zone", "America/Chicago"}, opts); code != 0 {
		t.Fatalf("admin automations delete exited %d: %s", code, errBuf.String())
	}
	if gotDelete.agentID != "agent-1" || gotDelete.automationID != "auto-1" || gotDelete.timeZone != "America/Chicago" {
		t.Fatalf("unexpected delete request: %+v", gotDelete)
	}
	if !strings.Contains(out.String(), "auto-2") || !strings.Contains(out.String(), "weekly-digest") {
		t.Fatalf("unexpected delete output:\n%s", out.String())
	}

	// 6. automations enable --json.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "automations", "enable", "--bot", "alpha", "auto-1", "--json"}, opts); code != 0 {
		t.Fatalf("admin automations enable exited %d: %s", code, errBuf.String())
	}
	if gotSet.agentID != "agent-1" || gotSet.automationID != "auto-1" || !gotSet.enabledSet || !gotSet.enabled {
		t.Fatalf("unexpected enable request: %+v", gotSet)
	}
	if gotSet.timeZone != "" {
		t.Fatalf("unexpected time zone on enable: %q", gotSet.timeZone)
	}
	var autos []grokbot.AgentAutomation
	if err := json.Unmarshal(out.Bytes(), &autos); err != nil || len(autos) != 1 || autos[0].AutomationID != "auto-2" {
		t.Fatalf("unexpected enable json: err=%v out=%s", err, out.String())
	}

	// 7. automations disable (human, false still emitted on the wire).
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "automations", "disable", "alpha", "auto-1", "--time-zone", "UTC"}, opts); code != 0 {
		t.Fatalf("admin automations disable exited %d: %s", code, errBuf.String())
	}
	if gotSet.agentID != "agent-1" || gotSet.automationID != "auto-1" || !gotSet.enabledSet || gotSet.enabled {
		t.Fatalf("unexpected disable request: %+v", gotSet)
	}
	if gotSet.timeZone != "UTC" {
		t.Fatalf("unexpected disable time zone: %q", gotSet.timeZone)
	}
	if !strings.Contains(out.String(), "weekly-digest") {
		t.Fatalf("unexpected disable output:\n%s", out.String())
	}

	// 8. existing automations listing remains unchanged.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "automations", "alpha", "--json"}, opts); code != 0 {
		t.Fatalf("admin automations listing exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "auto-list") || !strings.Contains(out.String(), "list-item") {
		t.Fatalf("unexpected listing output:\n%s", out.String())
	}

	// 9. automation usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "automations", "delete", "alpha"}, opts); code != 2 {
		t.Fatalf("delete missing automation id exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "automations", "enable", "--bot", "alpha"}, opts); code != 2 {
		t.Fatalf("enable missing automation id exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "automations", "disable", "alpha", "auto-1", "extra"}, opts); code != 2 {
		t.Fatalf("disable extra args exited %d, want 2", code)
	}

	// 10. automation RPC errors exit 1 with the RPC name.
	out.Reset()
	errBuf.Reset()
	failMethod = "DeleteGrokBotAgentAutomation"
	if code := Run(ctx, []string{"admin", "automations", "delete", "alpha", "auto-1"}, opts); code != 1 {
		t.Fatalf("delete rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/DeleteGrokBotAgentAutomation") {
		t.Fatalf("delete rpc name missing from stderr:\n%s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	failMethod = "SetGrokBotAgentAutomationEnabled"
	if code := Run(ctx, []string{"admin", "automations", "enable", "alpha", "auto-1"}, opts); code != 1 {
		t.Fatalf("enable rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/SetGrokBotAgentAutomationEnabled") {
		t.Fatalf("enable rpc name missing from stderr:\n%s", errBuf.String())
	}
	failMethod = ""
}
