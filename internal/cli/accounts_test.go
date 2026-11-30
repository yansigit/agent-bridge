package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/wire"
)

func makeTestJWT(exp int64, claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	merged := map[string]any{"exp": exp}
	for k, v := range claims {
		merged[k] = v
	}
	raw, _ := json.Marshal(merged)
	return header + "." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"
}

func TestCLIAccountsCommandAndNoTokenLeak(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")

	tokA := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "uid-main-001"})
	tokB := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"email": "grok2@example.com"})

	if err := os.WriteFile(filepath.Join(dir, "cursor-auth.json"), []byte(`{"accessToken":"`+tokA+`","refreshToken":"ref-a","userId":"uid-main-001"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth-grok2.json"), auth.Tokens{AccessToken: tokB, RefreshToken: "ref-b"}); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	opts := Options{
		AccountsPath: accPath,
		Stdout:       &out,
		Stderr:       &errBuf,
	}

	if code := Run(context.Background(), []string{"accounts"}, opts); code != 0 {
		t.Fatalf("accounts exited %d: %s", code, errBuf.String())
	}
	txt := out.String()
	for _, want := range []string{"main", "grok2", "true", "uid-main-001", "grok2@example.com"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("accounts output missing %q:\n%s", want, txt)
		}
	}
	for _, forbidden := range []string{tokA, tokB, "ref-a", "ref-b"} {
		if strings.Contains(txt, forbidden) || strings.Contains(errBuf.String(), forbidden) {
			t.Fatalf("accounts output leaked token %q", forbidden)
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"accounts", "--json"}, opts); code != 0 {
		t.Fatalf("accounts --json exited %d: %s", code, errBuf.String())
	}
	var entries []auth.AccountEntry
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		t.Fatalf("unmarshal accounts json: %v", err)
	}
	if len(entries) != 2 || entries[0].Name != "main" || entries[1].Name != "grok2" {
		t.Fatalf("unexpected accounts entries: %+v", entries)
	}
}

func TestCLILoginAccountSelection(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")
	envAuth := filepath.Join(dir, "env-auth.json")
	t.Setenv("GROKBOT_AUTH_FILE", envAuth)

	tokWork := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"email": "work@example.com"})
	var out, errBuf bytes.Buffer
	opts := Options{
		AccountsPath: accPath,
		PollTimeout:  time.Second,
		PollEvery:    5 * time.Millisecond,
		Stdout:       &out,
		Stderr:       &errBuf,
		PollFunc: func(ctx context.Context, id, ver string) (*auth.Tokens, error) {
			return &auth.Tokens{AccessToken: tokWork, RefreshToken: "ref-work"}, nil
		},
	}

	// 1. login --account work saves to cursor-auth-work.json and creates accounts.json entry (ignoring GROKBOT_AUTH_FILE).
	if code := Run(context.Background(), []string{"login", "--account", "work"}, opts); code != 0 {
		t.Fatalf("login --account work exited %d: %s", code, errBuf.String())
	}
	workAuthPath := filepath.Join(dir, "cursor-auth-work.json")
	if _, err := os.Stat(workAuthPath); err != nil {
		t.Fatalf("expected work auth file at %s: %v", workAuthPath, err)
	}
	if _, err := os.Stat(envAuth); !os.IsNotExist(err) {
		t.Fatalf("expected envAuth %s not to be written by login --account work", envAuth)
	}
	reg, err := auth.LoadAccountRegistry(accPath)
	if err != nil {
		t.Fatalf("LoadAccountRegistry: %v", err)
	}
	if reg["work"] != workAuthPath {
		t.Fatalf("registry[work] = %q, want %q", reg["work"], workAuthPath)
	}
	info, err := os.Stat(accPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("accounts.json stat err=%v mode=%v, want 0600", err, info)
	}

	// 2. Plain login preserves existing GROKBOT_AUTH_FILE behavior.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"login"}, opts); code != 0 {
		t.Fatalf("plain login exited %d: %s", code, errBuf.String())
	}
	if _, err := os.Stat(envAuth); err != nil {
		t.Fatalf("expected plain login to write GROKBOT_AUTH_FILE %s: %v", envAuth, err)
	}
}

func TestCLIGlobalAccountFlagAndEnvOrder(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")
	envAuth := filepath.Join(dir, "env-custom.json")

	tokMain := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "main-sub"})
	tokGrok2 := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "grok2-sub"})
	tokEnv := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "env-sub"})

	if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth.json"), auth.Tokens{AccessToken: tokMain}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth-grok2.json"), auth.Tokens{AccessToken: tokGrok2}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveTokens(envAuth, auth.Tokens{AccessToken: tokEnv}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var seenAuths []string
	var seenPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenAuths = append(seenAuths, r.Header.Get("Authorization"))
		seenPaths = append(seenPaths, r.URL.Path)
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/ListGrokBotAgents"):
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "helper")))
		case strings.HasSuffix(r.URL.Path, "/ListGrokBotAgentSessions"):
			_, _ = w.Write(nil)
		case strings.HasSuffix(r.URL.Path, "/SendGrokBotUserMessage"):
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendUint64Field(resp, 4, 1)
			_, _ = w.Write(resp)
		case strings.HasSuffix(r.URL.Path, "/ListGrokBotAccountAutomations"):
			_, _ = w.Write(nil)
		case strings.HasSuffix(r.URL.Path, "/ListGrokBotUserComputers"):
			_, _ = w.Write(nil)
		case strings.HasSuffix(r.URL.Path, "/GetGrokBotSendStatus"):
			_, _ = w.Write(wire.AppendUint64Field(nil, 1, 2))
		case strings.HasSuffix(r.URL.Path, "/GetSandBoxRunState"):
			_, _ = w.Write(wire.AppendUint64Field(nil, 1, 1))
		case strings.HasSuffix(r.URL.Path, "/ListSandBoxStoreObjects"):
			_, _ = w.Write(nil)
		case strings.HasSuffix(r.URL.Path, "/ListGrokBotTranscriptEntries"):
			_, _ = w.Write(nil)
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	// Point HOME to dir so default without GROKBOT_AUTH_FILE uses dir/.config/grokbot-go or test with GROKBOT_AUTH_FILE.
	t.Setenv("GROKBOT_AUTH_FILE", envAuth)
	var out, errBuf bytes.Buffer
	opts := Options{
		Backend:      srv.URL,
		HTTPClient:   srv.Client(),
		AccountsPath: accPath,
		ConfigPath:   filepath.Join(dir, "config.json"),
		Stdout:       &out,
		Stderr:       &errBuf,
	}

	// 1. Without --account, explicit GROKBOT_AUTH_FILE wins.
	if code := Run(context.Background(), []string{"bots"}, opts); code != 0 {
		t.Fatalf("bots without --account exited %d: %s", code, errBuf.String())
	}
	if len(seenAuths) == 0 || seenAuths[len(seenAuths)-1] != "Bearer "+tokEnv {
		t.Fatalf("expected env token, got %v", seenAuths)
	}

	// 2. --account before and after various commands selects that account's auth file.
	cases := [][]string{
		{"--account", "grok2", "bots"},
		{"bots", "--account", "main"},
		{"send", "--account", "grok2", "helper", "hello"},
		{"thread", "helper", "--account", "grok2"},
		{"status", "--account", "grok2", "msg-1"},
		{"computers", "--account", "grok2"},
		{"sandbox", "--account", "grok2", "helper"},
		{"room", "list", "--account", "grok2"},
		{"store", "list", "--account", "grok2", "helper"},
		{"--account", "grok2", "admin", "automations", "--account", "--json"},
		{"admin", "--account", "grok2", "automations", "--account", "--json"},
	}
	for _, argv := range cases {
		out.Reset()
		errBuf.Reset()
		seenAuths = nil
		seenPaths = nil
		if code := Run(context.Background(), argv, opts); code != 0 {
			t.Fatalf("Run(%v) exited %d: %s", argv, code, errBuf.String())
		}
		wantTok := tokGrok2
		if strings.Join(argv, " ") == "bots --account main" {
			wantTok = tokMain
		}
		if len(seenAuths) == 0 {
			t.Fatalf("Run(%v) made no HTTP calls", argv)
		}
		for _, authHdr := range seenAuths {
			if authHdr != "Bearer "+wantTok {
				t.Fatalf("Run(%v) used auth header %q, want Bearer %q", argv, authHdr, wantTok)
			}
		}
	}

	// Verify admin automations --account boolean flag still works when global --account is omitted.
	out.Reset()
	errBuf.Reset()
	seenPaths = nil
	if code := Run(context.Background(), []string{"admin", "automations", "--account", "--json"}, opts); code != 0 {
		t.Fatalf("admin automations --account exited %d: %s", code, errBuf.String())
	}
	if len(seenPaths) != 1 || !strings.HasSuffix(seenPaths[0], "/ListGrokBotAccountAutomations") {
		t.Fatalf("expected ListGrokBotAccountAutomations, got %v", seenPaths)
	}

	// 3. Unknown --account returns clear error listing known names.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"bots", "--account", "unknown-acct"}, opts); code == 0 {
		t.Fatal("expected non-zero exit for unknown account")
	}
	errStr := errBuf.String()
	if !strings.Contains(errStr, "unknown account") || !strings.Contains(errStr, "main") || !strings.Contains(errStr, "grok2") {
		t.Fatalf("expected error listing known accounts, got: %s", errStr)
	}
}

func TestCLIWatchPerAccountIsolationAndMigration(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")
	statePath := filepath.Join(dir, "watch-state.json")

	tokMain := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "main-user"})
	tokGrok2 := makeTestJWT(time.Now().Add(time.Hour).Unix(), map[string]any{"sub": "grok2-user"})
	if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth.json"), auth.Tokens{AccessToken: tokMain}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveTokens(filepath.Join(dir, "cursor-auth-grok2.json"), auth.Tokens{AccessToken: tokGrok2}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	transcriptsByAccount := map[string][]mockEntry{
		"main": {
			{seq: 1, kind: "send-message", entryID: "m1", body: `{"message":{"type":"text","content":"main historical 1"}}`},
			{seq: 2, kind: "send-message", entryID: "m2", body: `{"message":{"type":"text","content":"main historical 2"}}`},
		},
		"grok2": {
			{seq: 1, kind: "send-message", entryID: "g1", body: `{"message":{"type":"text","content":"grok2 historical 1"}}`},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acct := "main"
		if r.Header.Get("Authorization") == "Bearer "+tokGrok2 {
			acct = "grok2"
		}
		switch r.URL.Path {
		case "/aiserver.v1.GrokBotService/ListGrokBotAgents":
			// Intentionally use the SAME agentID ("agent-shared") across both accounts
			// to prove watch-state cursors do not collide across accounts!
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-shared", "sharedbot")))
		case "/aiserver.v1.GrokBotService/ListGrokBotAgentSessions":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-shared", "sess-shared", 1)))
		case "/aiserver.v1.GrokBotService/ListGrokBotTranscriptEntries":
			mu.Lock()
			entries := append([]mockEntry(nil), transcriptsByAccount[acct]...)
			mu.Unlock()
			var resp []byte
			for _, e := range entries {
				resp = wire.AppendBytesField(resp, 1, encodeTestEntry(e))
			}
			resp = wire.AppendUint32Field(resp, 2, 1)
			_, _ = w.Write(resp)
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	// Seed legacy v1 watch-state.json (no account dimension) with main's cursor at seq=2.
	legacyV1 := `{"version":1,"cursors":{"agent-shared::sess-shared":{"bot_name":"sharedbot","agent_id":"agent-shared","session_id":"sess-shared","generation":1,"last_seq":2,"last_entry_id":"m2"}}}`
	if err := os.WriteFile(statePath, []byte(legacyV1), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	opts := Options{
		Backend:        srv.URL,
		HTTPClient:     srv.Client(),
		AccountsPath:   accPath,
		ConfigPath:     filepath.Join(dir, "config.json"),
		WatchStatePath: statePath,
		Stdout:         &out,
		Stderr:         &errBuf,
		Now:            func() time.Time { return time.Unix(1700000100, 0) },
	}

	// 1. Watching main after v1->v2 migration must NOT re-emit main's history.
	if code := Run(context.Background(), []string{"watch", "--account", "main", "--once"}, opts); code != 0 {
		t.Fatalf("watch main exited %d: %s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("main re-emitted history after migration: %q", out.String())
	}

	// Verify watch-state.json migrated on disk to v2 with mode 0600.
	info, err := os.Stat(statePath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("watch-state.json stat err=%v mode=%v, want 0600", err, info)
	}
	raw, _ := os.ReadFile(statePath)
	var file WatchStateFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("unmarshal migrated watch-state.json: %v", err)
	}
	if file.Version != 2 || file.Cursors != nil || file.Accounts["main"].Cursors["agent-shared::sess-shared"].LastSeq != 2 {
		t.Fatalf("unexpected migrated watch-state.json: %+v", file)
	}

	// 2. Watching grok2 initializes grok2's cursor at tail (no output) without colliding with main's seq=2!
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"watch", "--account", "grok2", "--once"}, opts); code != 0 {
		t.Fatalf("watch grok2 init exited %d: %s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected no output on grok2 initial watch, got %q", out.String())
	}

	// 3. Append seq=2 on grok2 and seq=3 on main: each account sees ONLY its own new entry.
	mu.Lock()
	transcriptsByAccount["grok2"] = append(transcriptsByAccount["grok2"],
		mockEntry{seq: 2, kind: "send-message", entryID: "g2", body: `{"message":{"type":"text","content":"grok2 new msg"}}`},
	)
	transcriptsByAccount["main"] = append(transcriptsByAccount["main"],
		mockEntry{seq: 3, kind: "send-message", entryID: "m3", body: `{"message":{"type":"text","content":"main new msg"}}`},
	)
	mu.Unlock()

	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--account", "grok2", "--once"}, opts); code != 0 {
		t.Fatalf("watch grok2 second exited %d: %s", code, errBuf.String())
	}
	if out.String() != "[sharedbot] [assistant] grok2 new msg\n" {
		t.Fatalf("grok2 output = %q", out.String())
	}

	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--account", "main", "--once"}, opts); code != 0 {
		t.Fatalf("watch main second exited %d: %s", code, errBuf.String())
	}
	if out.String() != "[sharedbot] [assistant] main new msg\n" {
		t.Fatalf("main output = %q", out.String())
	}
}
