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
	"time"

	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func buildCLIListSandBoxesFixture() []byte {
	first := wire.AppendBoolField(nil, 1, true)
	first = wire.AppendBoolField(first, 2, true)
	second := wire.AppendOptionalBoolField(nil, 2, false)
	var b []byte
	b = wire.AppendBytesField(b, 1, first)
	b = wire.AppendBytesField(b, 1, second)
	return b
}

func buildCLIAgentMessageResponse(delivery int64) []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, delivery)
	b = wire.AppendStringField(b, 2, "agent-target")
	b = wire.AppendStringField(b, 3, "Target Bot")
	b = wire.AppendOptionalStringField(b, 4, "wf-123")
	return b
}

func TestCLISandboxList(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/"+grokbot.ServiceGrokBot+"/ListSandBoxes" {
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if len(body) != 0 {
			t.Errorf("ListSandBoxes request = %x, want empty", body)
		}
		_, _ = w.Write(buildCLIListSandBoxesFixture())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"sandbox", "list"}, opts); code != 0 {
		t.Fatalf("sandbox list exited %d: %s", code, errBuf.String())
	}
	for _, want := range []string{"sandboxes: 2", "box 1: running=true", "box 2: running=false"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("sandbox list output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"sandbox", "list", "--json"}, opts); code != 0 {
		t.Fatalf("sandbox list --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode sandbox list json: %v\n%s", err, out.String())
	}
	boxes, ok := res["boxes"].([]any)
	if !ok || len(boxes) != 2 {
		t.Fatalf("unexpected sandbox list json: %#v", res)
	}
	first, _ := boxes[0].(map[string]any)
	second, _ := boxes[1].(map[string]any)
	if first["running"] != true || second["running"] != false {
		t.Fatalf("unexpected box running flags: %#v", boxes)
	}
	if strings.Contains(out.String(), "SECRET_TOKEN_SENTINEL") || strings.Contains(errBuf.String(), "SECRET_TOKEN_SENTINEL") {
		t.Fatalf("sandbox list leaked token: out=%q err=%q", out.String(), errBuf.String())
	}

	before := calls
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"sandbox", "list", "extra"}, opts); code != 2 {
		t.Fatalf("sandbox list extra exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
	if calls != before {
		t.Fatalf("sandbox list usage error made %d extra RPC calls", calls-before)
	}
}

func TestCLISandboxListRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	if code := Run(context.Background(), []string{"sandbox", "list"}, opts); code != 1 {
		t.Fatalf("sandbox list exited %d, want 1 (stderr: %s)", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("sandbox list wrote stdout on RPC error: %q", out.String())
	}
	if !strings.HasPrefix(errBuf.String(), "error: ") || !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/ListSandBoxes") {
		t.Fatalf("sandbox list stderr missing RPC name: %q", errBuf.String())
	}
}

func TestCLIAgentMessage(t *testing.T) {
	oldID := w4AgentMessageID
	w4AgentMessageID = func() (string, error) {
		return "0123456789abcdef0123456789abcdef", nil
	}
	defer func() { w4AgentMessageID = oldID }()

	var lastBody []byte
	delivery := int64(2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
		case "/" + grokbot.ServiceGrokBot + "/SendGrokBotAgentMessage":
			lastBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write(buildCLIAgentMessageResponse(delivery))
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	opts.Now = func() time.Time { return time.UnixMilli(1700000000000) }
	ctx := context.Background()

	if code := Run(ctx, []string{"agent", "message", "alpha", "--to", "agent-target", "--text", "hello"}, opts); code != 0 {
		t.Fatalf("agent message exited %d: %s", code, errBuf.String())
	}
	for _, want := range []string{
		"delivery: GROK_BOT_AGENT_MESSAGE_DELIVERY_DELIVERED_BOX",
		"target_agent_id: agent-target",
		"target_name: Target Bot",
		"workflow_id: wf-123",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("agent message output missing %q:\n%s", want, out.String())
		}
	}
	req := decodeCLIAgentMessageRequest(t, lastBody)
	if req["from_agent_id"] != "agent-1" || req["to_agent_id"] != "agent-target" {
		t.Fatalf("unexpected agent/target in request: %#v", req)
	}
	if req["message_id"] != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("default message_id = %v", req["message_id"])
	}
	if req["text"] != "hello" || req["sent_at_ms"] != int64(1700000000000) {
		t.Fatalf("unexpected text/sent_at in request: %#v", req)
	}

	out.Reset()
	errBuf.Reset()
	delivery = 1
	if code := Run(ctx, []string{"agent", "message", "alpha", "--to", "agent-target", "--text", "hi", "--message-id", "msg-1", "--json"}, opts); code != 0 {
		t.Fatalf("agent message --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode agent message json: %v\n%s", err, out.String())
	}
	if res["delivery"].(float64) != 1 || res["target_agent_id"] != "agent-target" || res["workflow_id"] != "wf-123" {
		t.Fatalf("unexpected agent message json: %#v", res)
	}
	req = decodeCLIAgentMessageRequest(t, lastBody)
	if req["message_id"] != "msg-1" {
		t.Fatalf("explicit message_id = %v, want msg-1", req["message_id"])
	}

	out.Reset()
	errBuf.Reset()
	delivery = 2
	opts.Stdin = strings.NewReader("SECRET_TEXT_SENTINEL")
	if code := Run(ctx, []string{"agent", "message", "alpha", "--to", "agent-target", "--stdin"}, opts); code != 0 {
		t.Fatalf("agent message --stdin exited %d: %s", code, errBuf.String())
	}
	req = decodeCLIAgentMessageRequest(t, lastBody)
	if req["text"] != "SECRET_TEXT_SENTINEL" {
		t.Fatalf("stdin text = %v", req["text"])
	}
	if strings.Contains(out.String(), "SECRET_TEXT_SENTINEL") || strings.Contains(errBuf.String(), "SECRET_TEXT_SENTINEL") {
		t.Fatalf("agent message leaked text: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	delivery = 5
	if code := Run(ctx, []string{"agent", "message", "alpha", "--to", "agent-target", "--text", "nope"}, opts); code != 1 {
		t.Fatalf("forbidden delivery exited %d, want 1 (stderr: %s)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "GROK_BOT_AGENT_MESSAGE_DELIVERY_FORBIDDEN") {
		t.Fatalf("forbidden stderr missing enum name: %q", errBuf.String())
	}
	if strings.Contains(out.String(), "SECRET_TOKEN_SENTINEL") || strings.Contains(errBuf.String(), "SECRET_TOKEN_SENTINEL") {
		t.Fatalf("agent message leaked token: out=%q err=%q", out.String(), errBuf.String())
	}
	delivery = 2
}

func decodeCLIAgentMessageRequest(t *testing.T, body []byte) map[string]any {
	t.Helper()
	req := make(map[string]any)
	err := wire.Decode(body, func(f wire.Field) error {
		switch f.Num {
		case 1:
			req["from_agent_id"] = string(f.Bytes)
		case 2:
			req["to_agent_id"] = string(f.Bytes)
		case 3:
			req["message_id"] = string(f.Bytes)
		case 4:
			req["text"] = string(f.Bytes)
		case 5:
			req["sent_at_ms"] = int64(f.Varint)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("decode agent message request: %v", err)
	}
	return req
}

func TestCLIAgentMessageUsageErrors(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"agent", "message"},
		{"agent", "message", "alpha"},
		{"agent", "message", "alpha", "--to", ""},
		{"agent", "message", "alpha", "--to", "agent-target"},
		{"agent", "message", "alpha", "--to", "agent-target", "--text", "x", "--stdin"},
		{"agent", "message", "alpha", "--to", "agent-target", "--text", "x", "extra"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
	if calls != 0 {
		t.Fatalf("usage errors made %d RPC calls, want 0", calls)
	}
}

func TestCLIAgentMessageRPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
		case "/" + grokbot.ServiceGrokBot + "/SendGrokBotAgentMessage":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	if code := Run(context.Background(), []string{"agent", "message", "alpha", "--to", "agent-target", "--text", "hi"}, opts); code != 1 {
		t.Fatalf("agent message exited %d, want 1 (stderr: %s)", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("agent message wrote stdout on RPC error: %q", out.String())
	}
	if !strings.HasPrefix(errBuf.String(), "error: ") || !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/SendGrokBotAgentMessage") {
		t.Fatalf("agent message stderr missing RPC name: %q", errBuf.String())
	}
}
