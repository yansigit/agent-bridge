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

const cliW4RoomTurnRequestJSON = `{
  "nonce": "nonce-1",
  "room": {"id": "room-1", "name": "Room", "description": "Desc"},
  "member_agent_id": "agent-1",
  "peers": [{"id": "peer-1", "name": "Peer", "description": "PD"}],
  "new_messages": [{"speaker_kind": 2, "speaker_name": "Bob", "is_self": true, "text": "hi"}],
  "is_winding_down": true,
  "deadline_ms": 1234,
  "parent_request_id": "parent-1",
  "root_parent_request_id": "root-1"
}`

const cliW4RoomTurnDeliverJSON = `{
  "room_id": "room-1",
  "nonce": "nonce-1",
  "member_agent_id": "agent-1",
  "outcome": 1,
  "messages": ["m1", "m2"],
  "error": "boom"
}`

func writeCLIW4RoomTurnFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}
	return path
}

func buildCLIW4RoomTurnResponseFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 1)
	b = wire.AppendStringField(b, 2, "agent-1")
	b = wire.AppendOptionalStringField(b, 3, "wf-1")
	return b
}

func TestCLIRoomTurn(t *testing.T) {
	var fail bool
	var lastPath string
	var lastBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
			return
		}
		lastPath = r.URL.Path
		lastBody, _ = io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/RequestGrokBotRoomMemberTurn":
			_, _ = w.Write(buildCLIW4RoomTurnResponseFixture())
		case "/" + grokbot.ServiceGrokBot + "/CancelGrokBotRoomMemberTurn":
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		case "/" + grokbot.ServiceGrokBot + "/DeliverGrokBotRoomMemberTurnResult":
			_, _ = w.Write(wire.AppendInt64Field(nil, 1, 1))
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	requestPath := writeCLIW4RoomTurnFile(t, "request.json", cliW4RoomTurnRequestJSON)
	deliverPath := writeCLIW4RoomTurnFile(t, "deliver.json", cliW4RoomTurnDeliverJSON)

	// Request human output.
	if code := Run(ctx, []string{"room", "turn", "request", "--file", requestPath}, opts); code != 0 {
		t.Fatalf("room turn request exited %d: %s", code, errBuf.String())
	}
	if lastPath != "/"+grokbot.ServiceGrokBot+"/RequestGrokBotRoomMemberTurn" {
		t.Fatalf("request path = %q", lastPath)
	}
	if len(lastBody) == 0 {
		t.Fatal("request body is empty")
	}
	for _, want := range []string{
		"dispatch: GROK_BOT_ROOM_MEMBER_TURN_DISPATCH_ACCEPTED",
		"member_agent_id: agent-1",
		"workflow_id: wf-1",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("request output missing %q: %q", want, out.String())
		}
	}

	// Request JSON output via stdin.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(cliW4RoomTurnRequestJSON)
	if code := Run(ctx, []string{"room", "turn", "request", "--stdin", "--json"}, opts); code != 0 {
		t.Fatalf("room turn request --json exited %d: %s", code, errBuf.String())
	}
	var reqRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &reqRes); err != nil {
		t.Fatalf("decode request json: %v\n%s", err, out.String())
	}
	if reqRes["member_agent_id"] != "agent-1" || reqRes["workflow_id"] != "wf-1" {
		t.Fatalf("unexpected request json: %#v", reqRes)
	}

	// Cancel human output.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = nil
	if code := Run(ctx, []string{"room", "turn", "cancel", "--nonce", "nonce-1", "--member", "agent-1", "--reason", "stop"}, opts); code != 0 {
		t.Fatalf("room turn cancel exited %d: %s", code, errBuf.String())
	}
	if lastPath != "/"+grokbot.ServiceGrokBot+"/CancelGrokBotRoomMemberTurn" {
		t.Fatalf("cancel path = %q", lastPath)
	}
	if got, want := hexBytes(lastBody), "0a076e6f6e63652d3112076167656e742d311a0473746f70"; got != want {
		t.Fatalf("cancel body = %s, want %s", got, want)
	}
	if !strings.Contains(out.String(), "cancelled room member turn (delivered: true)") {
		t.Fatalf("cancel output = %q", out.String())
	}

	// Cancel JSON output.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"room", "turn", "cancel", "--nonce", "nonce-1", "--member", "agent-1", "--json"}, opts); code != 0 {
		t.Fatalf("room turn cancel --json exited %d: %s", code, errBuf.String())
	}
	var cancelRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &cancelRes); err != nil {
		t.Fatalf("decode cancel json: %v\n%s", err, out.String())
	}
	if cancelRes["delivered"] != true {
		t.Fatalf("unexpected cancel json: %#v", cancelRes)
	}

	// Deliver human output.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"room", "turn", "deliver", "--file", deliverPath}, opts); code != 0 {
		t.Fatalf("room turn deliver exited %d: %s", code, errBuf.String())
	}
	if lastPath != "/"+grokbot.ServiceGrokBot+"/DeliverGrokBotRoomMemberTurnResult" {
		t.Fatalf("deliver path = %q", lastPath)
	}
	if len(lastBody) == 0 {
		t.Fatal("deliver body is empty")
	}
	if !strings.Contains(out.String(), "intake: GROK_BOT_ROOM_MEMBER_TURN_RESULT_INTAKE_ACCEPTED") {
		t.Fatalf("deliver output = %q", out.String())
	}

	// Deliver JSON output via stdin.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(cliW4RoomTurnDeliverJSON)
	if code := Run(ctx, []string{"room", "turn", "deliver", "--stdin", "--json"}, opts); code != 0 {
		t.Fatalf("room turn deliver --json exited %d: %s", code, errBuf.String())
	}
	var deliverRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &deliverRes); err != nil {
		t.Fatalf("decode deliver json: %v\n%s", err, out.String())
	}
	if deliverRes["intake"] != float64(1) {
		t.Fatalf("unexpected deliver json: %#v", deliverRes)
	}

	// No secret ever appears in output.
	if strings.Contains(out.String(), "SECRET_TOKEN_SENTINEL") || strings.Contains(errBuf.String(), "SECRET_TOKEN_SENTINEL") {
		t.Fatalf("room turn leaked token: out=%q err=%q", out.String(), errBuf.String())
	}

	// Usage errors exit 2 without any RPC.
	for _, args := range [][]string{
		{"room", "turn"},
		{"room", "turn", "bogus"},
		{"room", "turn", "request"},
		{"room", "turn", "request", "--file", requestPath, "--stdin"},
		{"room", "turn", "request", "--file", requestPath, "extra"},
		{"room", "turn", "cancel"},
		{"room", "turn", "cancel", "--nonce", "n"},
		{"room", "turn", "cancel", "--member", "agent-1"},
		{"room", "turn", "cancel", "--nonce", "n", "--member", "a", "extra"},
		{"room", "turn", "deliver"},
		{"room", "turn", "deliver", "--file", deliverPath, "--stdin"},
		{"room", "turn", "deliver", "--file", deliverPath, "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}

	// RPC errors exit 1 and carry the fully-qualified RPC name.
	fail = true
	for _, tc := range []struct {
		args   []string
		method string
	}{
		{[]string{"room", "turn", "request", "--file", requestPath}, "RequestGrokBotRoomMemberTurn"},
		{[]string{"room", "turn", "cancel", "--nonce", "n", "--member", "a"}, "CancelGrokBotRoomMemberTurn"},
		{[]string{"room", "turn", "deliver", "--file", deliverPath}, "DeliverGrokBotRoomMemberTurnResult"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		errStr := errBuf.String()
		if !strings.HasPrefix(errStr, "error: ") {
			t.Fatalf("%v stderr should start with \"error: \": %q", tc.args, errStr)
		}
		wantRPC := "aiserver.v1.GrokBotService/" + tc.method
		if !strings.Contains(errStr, wantRPC) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, wantRPC, errStr)
		}
		if strings.Contains(out.String(), "SECRET_TOKEN_SENTINEL") || strings.Contains(errStr, "SECRET_TOKEN_SENTINEL") {
			t.Fatalf("%v leaked token: out=%q err=%q", tc.args, out.String(), errStr)
		}
	}
}
