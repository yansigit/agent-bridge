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
	"sync"
	"testing"
	"time"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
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

type mockEntry struct {
	seq     uint64
	kind    string
	body    string
	entryID string
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func encodeTestAgent(id, agentID, name string) []byte {
	b := wire.AppendStringField(nil, 1, id)
	b = wire.AppendStringField(b, 3, name)
	b = wire.AppendStringField(b, 12, agentID)
	b = wire.AppendStringField(b, 13, "box")
	return b
}

func encodeTestSession(agentID, sessionID string, kind uint64) []byte {
	b := wire.AppendStringField(nil, 1, agentID)
	b = wire.AppendStringField(b, 2, sessionID)
	b = wire.AppendUint64Field(b, 3, kind)
	return b
}

func encodeTestEntry(e mockEntry) []byte {
	b := wire.AppendUint64Field(nil, 1, e.seq)
	b = wire.AppendStringField(b, 2, e.kind)
	b = wire.AppendBytesField(b, 3, []byte(e.body))
	if e.entryID != "" {
		b = wire.AppendStringField(b, 6, e.entryID)
	}
	return b
}

func TestCLIWatchCursorAndModes(t *testing.T) {
	var mu sync.Mutex
	gen := uint32(1)
	transcripts := map[string][]mockEntry{
		"agent-1::sess-1-main": {
			{seq: 1, kind: "message", entryID: "e1", body: `{"role":"user","content":"old prompt","timestampMs":1700000001000}`},
			{seq: 2, kind: "send-message", entryID: "e2", body: `{"message":{"type":"text","content":"old reply"},"timestampMs":1700000002000}`},
		},
		"agent-2::sess-2-main": {
			{seq: 1, kind: "send-message", entryID: "b1", body: `{"message":{"type":"text","content":"alpha initial"},"timestampMs":1700000003000}`},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			resp := wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha"))
			resp = wire.AppendBytesField(resp, 1, encodeTestAgent("id-2", "agent-2", "beta"))
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			var agentID string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					agentID = string(f.Bytes)
				}
				return nil
			})
			var resp []byte
			if agentID == "agent-1" {
				// Put DM before MAIN to ensure MAIN is selected.
				resp = wire.AppendBytesField(resp, 1, encodeTestSession(agentID, "sess-1-dm", grokbot.SessionKindDM))
				resp = wire.AppendBytesField(resp, 1, encodeTestSession(agentID, "sess-1-main", grokbot.SessionKindMain))
			} else {
				resp = wire.AppendBytesField(resp, 1, encodeTestSession(agentID, "sess-2-main", grokbot.SessionKindMain))
			}
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			var agentID, sessionID string
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					agentID = string(f.Bytes)
				case 5:
					sessionID = string(f.Bytes)
				}
				return nil
			})
			mu.Lock()
			entries := append([]mockEntry(nil), transcripts[agentID+"::"+sessionID]...)
			curGen := gen
			mu.Unlock()

			var resp []byte
			for _, e := range entries {
				resp = wire.AppendBytesField(resp, 1, encodeTestEntry(e))
			}
			resp = wire.AppendUint32Field(resp, 2, curGen)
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

	statePath := filepath.Join(t.TempDir(), "watch-state.json")
	var out, errBuf bytes.Buffer
	opts := Options{
		Client:         client,
		ConfigPath:     filepath.Join(t.TempDir(), "config.json"),
		WatchStatePath: statePath,
		Stdout:         &out,
		Stderr:         &errBuf,
		Now:            func() time.Time { return time.Unix(1700000100, 0) },
	}

	// 1. First run without --from-start initializes cursors with zero output.
	if code := Run(context.Background(), []string{"watch", "--once"}, opts); code != 0 {
		t.Fatalf("initial watch failed %d: %s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected no output on initial watch, got %q", out.String())
	}
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("watch-state.json missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("watch-state.json mode = %o, want 0600", info.Mode().Perm())
	}

	// 2. Append new messages (including empty-text spend-initiation and multiline long text).
	longText := "line one\nline two " + strings.Repeat("x", 220)
	mu.Lock()
	transcripts["agent-1::sess-1-main"] = append(transcripts["agent-1::sess-1-main"],
		mockEntry{seq: 3, kind: "spend-initiation", body: `{}`},
		mockEntry{seq: 4, kind: "send-message", entryID: "e4", body: `{"message":{"type":"text","content":` + mustJSONString(longText) + `},"timestampMs":1700000004000}`},
	)
	transcripts["agent-2::sess-2-main"] = append(transcripts["agent-2::sess-2-main"],
		mockEntry{seq: 2, kind: "send-message", entryID: "b2", body: `{"message":{"type":"text","content":"beta update"},"timestampMs":1700000005000}`},
	)
	mu.Unlock()

	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"watch", "--once"}, opts); code != 0 {
		t.Fatalf("second watch failed %d: %s", code, errBuf.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d:\n%s", len(lines), out.String())
	}
	if !strings.HasPrefix(lines[0], "[alpha] [assistant] line one line two ") || !strings.HasSuffix(lines[0], "...") {
		t.Fatalf("unexpected human line 0: %q", lines[0])
	}
	if lines[1] != "[beta] [assistant] beta update" {
		t.Fatalf("unexpected human line 1: %q", lines[1])
	}

	// 3. Poll again with no changes -> exit 0, no output.
	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--once"}, opts); code != 0 {
		t.Fatalf("idle watch failed %d: %s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected no output when idle, got %q", out.String())
	}

	// 4. New entry on alpha with --bot alpha --json emits full untruncated JSON line.
	mu.Lock()
	transcripts["agent-1::sess-1-main"] = append(transcripts["agent-1::sess-1-main"],
		mockEntry{seq: 5, kind: "send-message", entryID: "e5", body: `{"message":{"type":"text","content":` + mustJSONString(longText) + `},"timestampMs":1700000006000}`},
	)
	mu.Unlock()

	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--bot", "alpha", "--once", "--json"}, opts); code != 0 {
		t.Fatalf("json watch failed %d: %s", code, errBuf.String())
	}
	jsonLines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(jsonLines) != 1 {
		t.Fatalf("expected 1 json line, got %d: %s", len(jsonLines), out.String())
	}
	var ev WatchEvent
	if err := json.Unmarshal([]byte(jsonLines[0]), &ev); err != nil {
		t.Fatalf("unmarshal WatchEvent: %v", err)
	}
	if ev.Bot != "alpha" || ev.Sender != "assistant" || ev.Text != longText || ev.Seq != 5 || ev.EntryID != "e5" || ev.TsMs != 1700000006000 || ev.SessionID != "sess-1-main" {
		t.Fatalf("unexpected WatchEvent: %+v", ev)
	}

	// 5. --from-start on a fresh state file emits existing history.
	freshState := filepath.Join(t.TempDir(), "fresh-watch.json")
	out.Reset()
	freshOpts := opts
	freshOpts.WatchStatePath = freshState
	if code := Run(context.Background(), []string{"watch", "--bot", "beta", "--from-start", "--once"}, freshOpts); code != 0 {
		t.Fatalf("from-start watch failed %d: %s", code, errBuf.String())
	}
	wantFromStart := "[beta] [assistant] alpha initial\n[beta] [assistant] beta update\n"
	if out.String() != wantFromStart {
		t.Fatalf("from-start output:\ngot:\n%s\nwant:\n%s", out.String(), wantFromStart)
	}

	// 6. Generation reset emits entries from the new generation even if seq restarts at 1.
	mu.Lock()
	gen = 2
	transcripts["agent-2::sess-2-main"] = []mockEntry{
		{seq: 1, kind: "send-message", entryID: "b-gen2-1", body: `{"message":{"type":"text","content":"new generation msg"},"timestampMs":1700000010000}`},
	}
	mu.Unlock()
	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--bot", "beta", "--once"}, freshOpts); code != 0 {
		t.Fatalf("gen-reset watch failed %d: %s", code, errBuf.String())
	}
	if out.String() != "[beta] [assistant] new generation msg\n" {
		t.Fatalf("gen-reset output = %q", out.String())
	}
}

func TestCLIWatchLoopAndCancel(t *testing.T) {
	var mu sync.Mutex
	entries := []mockEntry{
		{seq: 1, kind: "send-message", entryID: "e1", body: `{"message":{"type":"text","content":"initial"}}`},
	}
	var pollCount int
	secondPollSeen := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "looper")))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-1", "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			mu.Lock()
			pollCount++
			if pollCount == 2 {
				entries = append(entries, mockEntry{seq: 2, kind: "send-message", entryID: "e2", body: `{"message":{"type":"text","content":"woke up"}}`})
			}
			snapshot := append([]mockEntry(nil), entries...)
			p := pollCount
			mu.Unlock()

			var resp []byte
			for _, e := range snapshot {
				resp = wire.AppendBytesField(resp, 1, encodeTestEntry(e))
			}
			resp = wire.AppendUint32Field(resp, 2, 1)
			_, _ = w.Write(resp)
			if p == 2 {
				select {
				case <-secondPollSeen:
				default:
					close(secondPollSeen)
				}
			}
		}
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	client := grokbot.NewClient(rpc)

	var out, errBuf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan int, 1)
	go func() {
		done <- Run(ctx, []string{"watch", "--bot", "looper"}, Options{
			Client:         client,
			WatchStatePath: filepath.Join(t.TempDir(), "watch-state.json"),
			WatchInterval:  15 * time.Millisecond,
			Stdout:         &out,
			Stderr:         &errBuf,
		})
	}()

	select {
	case <-secondPollSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for second watch poll")
	}
	// Give the loop a brief moment to print the second poll's line before canceling.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), "[looper] [assistant] woke up") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()

	code := <-done
	if code != 0 {
		t.Fatalf("watch loop exited %d: stderr=%s", code, errBuf.String())
	}
	if out.String() != "[looper] [assistant] woke up\n" {
		t.Fatalf("watch loop output = %q", out.String())
	}
}

func mustJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestCLIWatchUnsequencedAndFlagErrors(t *testing.T) {
	var mu sync.Mutex
	entries := []mockEntry{
		{seq: 0, kind: "send-message", entryID: "u1", body: `{"message":{"type":"text","content":"first unseq"}}`},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "unseq")))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-1", "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			mu.Lock()
			snapshot := append([]mockEntry(nil), entries...)
			mu.Unlock()
			var resp []byte
			for _, e := range snapshot {
				resp = wire.AppendBytesField(resp, 1, encodeTestEntry(e))
			}
			_, _ = w.Write(resp)
		}
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	client := grokbot.NewClient(rpc)

	var out, errBuf bytes.Buffer
	opts := Options{
		Client:         client,
		WatchStatePath: filepath.Join(t.TempDir(), "watch-state.json"),
		Stdout:         &out,
		Stderr:         &errBuf,
	}

	// Invalid --interval returns exit 2.
	if code := Run(context.Background(), []string{"watch", "--interval", "0", "--once"}, opts); code != 2 {
		t.Fatalf("watch --interval 0 exited %d, want 2", code)
	}

	// First run initializes without emitting.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"watch", "--bot", "unseq", "--once"}, opts); code != 0 {
		t.Fatalf("watch init failed %d: %s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty output on init, got %q", out.String())
	}

	// Second run with new unsequenced entry (no entry_id either) emits only the new one.
	mu.Lock()
	entries = append(entries, mockEntry{seq: 0, kind: "send-message", body: `{"message":{"type":"text","content":"second unseq"}}`})
	mu.Unlock()

	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--bot", "unseq", "--once"}, opts); code != 0 {
		t.Fatalf("watch second failed %d: %s", code, errBuf.String())
	}
	if out.String() != "[unseq] [assistant] second unseq\n" {
		t.Fatalf("unexpected unseq output: %q", out.String())
	}

	// Third run does not duplicate second unseq.
	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--bot", "unseq", "--once"}, opts); code != 0 {
		t.Fatalf("watch third failed %d: %s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected no duplicate output, got %q", out.String())
	}
}
