package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCLIPostPrintsID(t *testing.T) {
	var gotAuth, gotContentType string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/post" {
			t.Errorf("path = %s, want /api/post", r.URL.Path)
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
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":42,"message_id":42,"room":"general","thread_id":"t-1","sender":"grokbot","body":"hello inbox","created_at":"2026-11-29T00:00:00Z"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"post", "--url", srv.URL, "--token", "sekret", "hello", "inbox"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("post exited %d: stderr=%s", code, errBuf.String())
	}
	if out.String() != "42\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "42\n")
	}
	if gotAuth != "Bearer sekret" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer sekret")
	}
	if gotContentType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", gotContentType)
	}
	if gotBody["body"] != "hello inbox" {
		t.Fatalf("body = %v, want %q", gotBody["body"], "hello inbox")
	}
	if gotBody["room"] != "general" {
		t.Fatalf("room = %v, want default general", gotBody["room"])
	}
	if _, present := gotBody["thread_id"]; present {
		t.Fatalf("thread_id = %v, want absent when --thread is not passed", gotBody["thread_id"])
	}
	if _, present := gotBody["sender"]; present {
		t.Fatalf("sender = %v, want absent (identity comes from the token)", gotBody["sender"])
	}
}

func TestCLIPostRoomAndThread(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"id":7}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"post", "--url", srv.URL, "--room", "dev", "--thread", "t-9", "status update"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("post exited %d: stderr=%s", code, errBuf.String())
	}
	if out.String() != "7\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "7\n")
	}
	if gotBody["room"] != "dev" {
		t.Fatalf("room = %v, want dev", gotBody["room"])
	}
	if gotBody["thread_id"] != "t-9" {
		t.Fatalf("thread_id = %v, want t-9", gotBody["thread_id"])
	}
}

func TestCLIPostReadsStdin(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"id":11}`))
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
	if out.String() != "11\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "11\n")
	}
	if gotBody["body"] != "piped message" {
		t.Fatalf("body = %v, want %q", gotBody["body"], "piped message")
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

func TestCLIInboxFetchMapsBodyToText(t *testing.T) {
	var gotUnreadOnly, gotLimit, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/inbox" {
			t.Errorf("path = %s, want /api/inbox", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		gotUnreadOnly = r.URL.Query().Get("unread_only")
		gotLimit = r.URL.Query().Get("limit")
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"messages":[
			{"id":1,"room":"general","thread_id":"t-1","sender":"Orchestrator","body":"first","created_at":"2026-11-29T01:00:00Z","read":false},
			{"id":2,"room":"dev","thread_id":"t-2","sender":"Orchestrator","body":"second","created_at":"2026-11-29T02:00:00Z","read":false}
		],"count":2}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--url", srv.URL, "--token", "sekret"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("inbox exited %d: stderr=%s", code, errBuf.String())
	}
	if gotUnreadOnly != "true" {
		t.Fatalf("unread_only = %q, want true", gotUnreadOnly)
	}
	if gotLimit != "50" {
		t.Fatalf("limit = %q, want 50", gotLimit)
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
	if first.ID != 1 || first.Sender != "Orchestrator" || first.Text != "first" ||
		first.Room != "general" || first.ThreadID != "t-1" || first.CreatedAt != "2026-11-29T01:00:00Z" {
		t.Fatalf("line 1 = %+v, want id 1, sender Orchestrator, text mapped from body %q, room general, thread t-1", first, "first")
	}
	var second inboxMessage
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatalf("decode line 2: %v", err)
	}
	if second.ID != 2 || second.Text != "second" || second.Room != "dev" || second.ThreadID != "t-2" {
		t.Fatalf("line 2 = %+v, want id 2, text %q, room dev, thread t-2", second, "second")
	}
	if strings.Contains(out.String(), `"body"`) {
		t.Fatalf("stdout = %q, want the wire field body renamed to text", out.String())
	}
}

func TestCLIInboxFetchEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"messages":[],"count":0}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--url", srv.URL}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("inbox exited %d: stderr=%s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty when no messages", out.String())
	}
}

func TestCLIInboxAckMarksRead(t *testing.T) {
	var gotAuth string
	var gotPayload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/mark_read" {
			t.Errorf("path = %s, want /api/mark_read", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &gotPayload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		_, _ = w.Write([]byte(`{"marked":2,"message_ids":[3,5],"read_at":"2026-11-29T03:00:00Z"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--url", srv.URL, "--token", "sekret", "--ack", "3,5"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("inbox --ack exited %d: stderr=%s", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want silent on ack success", out.String())
	}
	if gotAuth != "Bearer sekret" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer sekret")
	}
	ids, ok := gotPayload["message_ids"].([]any)
	if !ok || len(ids) != 2 || ids[0] != float64(3) || ids[1] != float64(5) {
		t.Fatalf("message_ids = %v, want [3 5]", gotPayload["message_ids"])
	}
}

func TestCLIInboxAckServerErrorExits1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad ids"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--url", srv.URL, "--ack", "3"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("inbox --ack exited %d, want 1 (stdout=%s)", code, out.String())
	}
	if !strings.Contains(errBuf.String(), "400") {
		t.Fatalf("stderr = %q, want it to mention the 400 status", errBuf.String())
	}
}

func TestCLIInboxAckInvalidIDExits2(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"inbox", "--url", srv.URL, "--ack", "abc"}, Options{
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 2 {
		t.Fatalf("inbox --ack abc exited %d, want 2", code)
	}
	if called {
		t.Fatal("server was called despite the invalid id")
	}
}
