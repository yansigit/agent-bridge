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
)

func TestCLIPostPrintsID(t *testing.T) {
	var gotAuth, gotContentType string
	var gotBody inboxMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/inbox" {
			t.Errorf("path = %s, want /inbox", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"msg-42"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"post", "--url", srv.URL, "--token", "sekret", "hello", "inbox"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
		Now:    func() time.Time { return time.UnixMilli(1700000000123) },
	})
	if code != 0 {
		t.Fatalf("post exited %d: stderr=%s", code, errBuf.String())
	}
	if out.String() != "msg-42\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "msg-42\n")
	}
	if gotAuth != "Bearer sekret" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer sekret")
	}
	if gotContentType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", gotContentType)
	}
	if gotBody.Sender != "Orchestrator" {
		t.Fatalf("sender = %q, want default Orchestrator", gotBody.Sender)
	}
	if gotBody.Text != "hello inbox" {
		t.Fatalf("text = %q, want %q", gotBody.Text, "hello inbox")
	}
	if gotBody.TsMs != 1700000000123 {
		t.Fatalf("ts_ms = %d, want 1700000000123", gotBody.TsMs)
	}
}

func TestCLIPostReadsStdin(t *testing.T) {
	var gotBody inboxMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"id":"msg-7"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"post", "--url", srv.URL, "-"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
		Stdin:  strings.NewReader("piped message\n"),
	})
	if code != 0 {
		t.Fatalf("post exited %d: stderr=%s", code, errBuf.String())
	}
	if out.String() != "msg-7\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "msg-7\n")
	}
	if gotBody.Text != "piped message" {
		t.Fatalf("text = %q, want %q", gotBody.Text, "piped message")
	}
}

func TestCLIPostServerErrorExits1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"post", "--url", srv.URL, "hello"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("post exited %d, want 1 (stdout=%s)", code, out.String())
	}
	if !strings.Contains(errBuf.String(), "500") {
		t.Fatalf("stderr = %q, want it to mention the 500 status", errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty on error", out.String())
	}
}

func writeInboxStateFile(t *testing.T, path string, st inboxCursorState) {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write state: %v", err)
	}
}

func readInboxStateFile(t *testing.T, path string) inboxCursorState {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	var st inboxCursorState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("parse state: %v", err)
	}
	return st
}

func TestCLIInboxFetchSetsPendingNotCursor(t *testing.T) {
	var gotSince, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/inbox" {
			t.Errorf("path = %s, want /inbox", r.URL.Path)
		}
		gotSince = r.URL.Query().Get("since")
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"messages":[
			{"id":"m1","sender":"Orchestrator","text":"first","ts_ms":111},
			{"id":"m2","sender":"Orchestrator","text":"second","ts_ms":222}
		]}`))
	}))
	defer srv.Close()

	statePath := filepath.Join(t.TempDir(), "inbox-cursor.json")
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--url", srv.URL, "--token", "sekret", "--state", statePath}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("inbox exited %d: stderr=%s", code, errBuf.String())
	}
	if gotSince != "" {
		t.Fatalf("since = %q, want empty for a fresh cursor", gotSince)
	}
	if gotAuth != "Bearer sekret" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer sekret")
	}

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdout lines = %d, want 2: %q", len(lines), out.String())
	}
	var first inboxMessage
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("decode line 1: %v", err)
	}
	if first.ID != "m1" || first.Sender != "Orchestrator" || first.Text != "first" || first.TsMs != 111 {
		t.Fatalf("line 1 = %+v, want m1/Orchestrator/first/111", first)
	}

	st := readInboxStateFile(t, statePath)
	if st.Cursor != "" {
		t.Fatalf("cursor = %q, want empty (fetch must not advance the cursor)", st.Cursor)
	}
	if st.Pending != "m2" {
		t.Fatalf("pending = %q, want m2", st.Pending)
	}
}

func TestCLIInboxAckAdvancesCursor(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "inbox-cursor.json")
	writeInboxStateFile(t, statePath, inboxCursorState{Cursor: "", Pending: "m2"})

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--state", statePath, "--ack", "m2"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("inbox --ack exited %d: stderr=%s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty in ack mode", out.String())
	}
	st := readInboxStateFile(t, statePath)
	if st.Cursor != "m2" {
		t.Fatalf("cursor = %q, want m2", st.Cursor)
	}
	if st.Pending != "" {
		t.Fatalf("pending = %q, want cleared", st.Pending)
	}
}

func TestCLIInboxFetchSendsCursorAsSince(t *testing.T) {
	var gotSince string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSince = r.URL.Query().Get("since")
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer srv.Close()

	statePath := filepath.Join(t.TempDir(), "inbox-cursor.json")
	writeInboxStateFile(t, statePath, inboxCursorState{Cursor: "m7", Pending: ""})

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--url", srv.URL, "--state", statePath}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("inbox exited %d: stderr=%s", code, errBuf.String())
	}
	if gotSince != "m7" {
		t.Fatalf("since = %q, want m7 (the stored cursor)", gotSince)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty when no messages", out.String())
	}
	st := readInboxStateFile(t, statePath)
	if st.Cursor != "m7" || st.Pending != "" {
		t.Fatalf("state = %+v, want cursor m7 and empty pending after an empty fetch", st)
	}
}
