package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func TestCLIComputerCommands(t *testing.T) {
	const secret = "sup3r-secret-cred"

	var failMethod string
	var pollCredential string
	var pollMachine string
	var pollAckIDs []string
	var pollLimit uint32
	var submitCredential string
	var submitMachine string
	var submitFrames [][]byte
	var cancelMachine, cancelRequest string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/IssueGrokBotUserComputerCredential":
			resp := wire.AppendStringField(nil, 1, secret)
			resp = wire.AppendInt64Field(resp, 2, 1700000000123)
			resp = wire.AppendBoolField(resp, 3, true)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/PollGrokBotUserComputerRequests":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					pollMachine = string(f.Bytes)
				case 2:
					pollCredential = string(f.Bytes)
				case 3:
					pollAckIDs = append(pollAckIDs, string(f.Bytes))
				case 4:
					pollLimit = uint32(f.Varint)
				}
				return nil
			})
			frame := wire.AppendStringField(nil, 1, "req-exec")
			inner := wire.AppendStringField(nil, 1, `{"argv":["ls"]}`)
			frame = wire.AppendBytesField(frame, 2, inner)
			queued := wire.AppendStringField(nil, 1, "q-1")
			queued = wire.AppendBytesField(queued, 2, frame)
			queued = wire.AppendInt64Field(queued, 3, 1700000000001)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, queued))
		case "/" + grokbot.ServiceGrokBot + "/SubmitGrokBotUserComputerResponses":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					submitMachine = string(f.Bytes)
				case 2:
					submitCredential = string(f.Bytes)
				case 3:
					submitFrames = append(submitFrames, append([]byte(nil), f.Bytes...))
				}
				return nil
			})
			_, _ = w.Write(wire.AppendUint32Field(nil, 1, 8))
		case "/" + grokbot.ServiceGrokBot + "/CancelGrokBotUserComputerRequest":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					cancelMachine = string(f.Bytes)
				case 2:
					cancelRequest = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(nil)
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	assertNoSecret := func(t *testing.T) {
		t.Helper()
		if strings.Contains(out.String(), secret) || strings.Contains(errBuf.String(), secret) {
			t.Fatalf("secret leaked to output: out=%q err=%q", out.String(), errBuf.String())
		}
	}

	// 1. credential: human output redacts the credential.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "credential", "machine-1"}, opts); code != 0 {
		t.Fatalf("computers credential exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "credential: <redacted,") {
		t.Fatalf("expected redacted credential output:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "server_authoritative: true") {
		t.Fatalf("expected server_authoritative output:\n%s", out.String())
	}
	assertNoSecret(t)

	// 2. credential --json omits the credential unless --show.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "credential", "machine-1", "--json"}, opts); code != 0 {
		t.Fatalf("computers credential --json exited %d: %s", code, errBuf.String())
	}
	var credJSON map[string]any
	if err := json.Unmarshal(out.Bytes(), &credJSON); err != nil {
		t.Fatalf("invalid credential json: %v (%s)", err, out.String())
	}
	if _, ok := credJSON["credential"]; ok {
		t.Fatalf("credential must be omitted without --show: %s", out.String())
	}
	if credJSON["expires_at_ms"].(float64) != 1700000000123 || credJSON["server_authoritative"].(bool) != true {
		t.Fatalf("unexpected credential json: %s", out.String())
	}
	assertNoSecret(t)

	// 3. credential --show prints it, and --json --show includes it.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "credential", "machine-1", "--show"}, opts); code != 0 {
		t.Fatalf("computers credential --show exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), secret) {
		t.Fatalf("expected credential with --show:\n%s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "credential", "machine-1", "--show", "--json"}, opts); code != 0 {
		t.Fatalf("computers credential --show --json exited %d: %s", code, errBuf.String())
	}
	credJSON = nil
	if err := json.Unmarshal(out.Bytes(), &credJSON); err != nil {
		t.Fatalf("invalid credential json: %v (%s)", err, out.String())
	}
	if credJSON["credential"] != secret {
		t.Fatalf("expected credential in --show json: %s", out.String())
	}

	// 4. poll via stdin: human output, credential not echoed.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(secret + "\n")
	if code := Run(ctx, []string{"computers", "poll", "machine-1", "--credential-stdin", "--ack", " a1, ,a2 ", "--limit", "3"}, opts); code != 0 {
		t.Fatalf("computers poll exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "q-1") || !strings.Contains(out.String(), "exec") || !strings.Contains(out.String(), "req-exec") {
		t.Fatalf("unexpected poll output:\n%s", out.String())
	}
	if pollMachine != "machine-1" || pollCredential != secret {
		t.Fatalf("unexpected poll request: machine=%q credential=%q", pollMachine, pollCredential)
	}
	if len(pollAckIDs) != 2 || pollAckIDs[0] != "a1" || pollAckIDs[1] != "a2" || pollLimit != 3 {
		t.Fatalf("unexpected poll ack/limit: ack=%v limit=%d", pollAckIDs, pollLimit)
	}
	assertNoSecret(t)

	// 5. poll via file: --json output.
	out.Reset()
	errBuf.Reset()
	pollCredential = ""
	credFile := filepath.Join(t.TempDir(), "cred.txt")
	if err := os.WriteFile(credFile, []byte(secret+"\n"), 0o600); err != nil {
		t.Fatalf("write credential file: %v", err)
	}
	if code := Run(ctx, []string{"computers", "poll", "machine-1", "--credential-file", credFile, "--json"}, opts); code != 0 {
		t.Fatalf("computers poll --json exited %d: %s", code, errBuf.String())
	}
	var polled []grokbot.QueuedComputerRequest
	if err := json.Unmarshal(out.Bytes(), &polled); err != nil {
		t.Fatalf("invalid poll json: %v (%s)", err, out.String())
	}
	if len(polled) != 1 || polled[0].ID != "q-1" || polled[0].Frame.Kind != grokbot.ComputerKindExec || polled[0].Frame.Exec == nil {
		t.Fatalf("unexpected poll json: %s", out.String())
	}
	if pollCredential != secret {
		t.Fatalf("expected credential from file, got %q", pollCredential)
	}
	assertNoSecret(t)

	// 6. submit all response-frame kinds via a frames file.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = nil
	framesDoc := []map[string]any{
		{"request_id": "r-client", "kind": "client", "client": map[string]any{"message_json": "m"}},
		{"request_id": "r-control", "kind": "control", "control": map[string]any{"message_json": "c", "cwd_state": "/tmp"}},
		{"request_id": "r-file", "kind": "file", "file": map[string]any{"data_base64": base64.StdEncoding.EncodeToString([]byte("hello")), "seq": 2, "last": true}},
		{"request_id": "r-file-error", "kind": "file_error", "file_error": map[string]any{"error": "bad"}},
		{"request_id": "r-result", "kind": "messages_result", "messages_result": map[string]any{"result_json": "{}"}},
		{"request_id": "r-msg-error", "kind": "messages_error", "messages_error": map[string]any{"error": "e"}},
		{"request_id": "r-consent", "kind": "messages_consent_result", "messages_consent_result": map[string]any{"verdict": 2, "reason": "ask"}},
		{"request_id": "r-accepted", "kind": "messages_accepted", "messages_accepted": map[string]any{}},
	}
	framesRaw, _ := json.Marshal(framesDoc)
	framesFile := filepath.Join(t.TempDir(), "frames.json")
	if err := os.WriteFile(framesFile, framesRaw, 0o600); err != nil {
		t.Fatalf("write frames file: %v", err)
	}
	submitFrames = nil
	opts.Stdin = strings.NewReader(secret + "\n")
	if code := Run(ctx, []string{"computers", "submit", "machine-1", "--credential-stdin", "--frames-file", framesFile}, opts); code != 0 {
		t.Fatalf("computers submit exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "accepted=8") {
		t.Fatalf("unexpected submit output:\n%s", out.String())
	}
	if submitMachine != "machine-1" || submitCredential != secret {
		t.Fatalf("unexpected submit request: machine=%q credential=%q", submitMachine, submitCredential)
	}
	wantKinds := []string{"client", "control", "file", "file_error", "messages_result", "messages_error", "messages_consent_result", "messages_accepted"}
	if len(submitFrames) != len(wantKinds) {
		t.Fatalf("expected %d frames, got %d", len(wantKinds), len(submitFrames))
	}
	for i, raw := range submitFrames {
		kind := responseFrameKindForTest(t, raw)
		if kind != wantKinds[i] {
			t.Fatalf("frame %d: got kind %q want %q", i, kind, wantKinds[i])
		}
	}
	assertNoSecret(t)

	// 7. submit --json output.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(secret + "\n")
	if code := Run(ctx, []string{"computers", "submit", "machine-1", "--credential-stdin", "--frames-file", framesFile, "--json"}, opts); code != 0 {
		t.Fatalf("computers submit --json exited %d: %s", code, errBuf.String())
	}
	var submitJSON map[string]any
	if err := json.Unmarshal(out.Bytes(), &submitJSON); err != nil {
		t.Fatalf("invalid submit json: %v (%s)", err, out.String())
	}
	if submitJSON["accepted_count"].(float64) != 8 {
		t.Fatalf("unexpected submit json: %s", out.String())
	}
	assertNoSecret(t)

	// 8. cancel human and --json output.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = nil
	if code := Run(ctx, []string{"computers", "cancel", "machine-1", "req-9"}, opts); code != 0 {
		t.Fatalf("computers cancel exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "cancelled request req-9") {
		t.Fatalf("unexpected cancel output:\n%s", out.String())
	}
	if cancelMachine != "machine-1" || cancelRequest != "req-9" {
		t.Fatalf("unexpected cancel request: machine=%q request=%q", cancelMachine, cancelRequest)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "cancel", "machine-1", "req-10", "--json"}, opts); code != 0 {
		t.Fatalf("computers cancel --json exited %d: %s", code, errBuf.String())
	}
	var cancelJSON map[string]any
	if err := json.Unmarshal(out.Bytes(), &cancelJSON); err != nil {
		t.Fatalf("invalid cancel json: %v (%s)", err, out.String())
	}
	if cancelJSON["cancelled"] != true || cancelJSON["request_id"] != "req-10" {
		t.Fatalf("unexpected cancel json: %s", out.String())
	}

	// 9. usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	usageCases := [][]string{
		{"computers", "credential"},
		{"computers", "poll"},
		{"computers", "poll", "machine-1"},
		{"computers", "submit", "machine-1", "--credential-stdin"},
		{"computers", "cancel", "machine-1"},
	}
	for _, args := range usageCases {
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2", args, code)
		}
	}
	badFrames := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(badFrames, []byte("not-json"), 0o600); err != nil {
		t.Fatalf("write bad frames file: %v", err)
	}
	opts.Stdin = strings.NewReader(secret + "\n")
	if code := Run(ctx, []string{"computers", "submit", "machine-1", "--credential-stdin", "--frames-file", badFrames}, opts); code != 2 {
		t.Fatalf("bad frames exited %d, want 2", code)
	}
	opts.Stdin = nil

	// 10. RPC errors exit 1 with the fully-qualified RPC name on stderr.
	rpcCases := []struct {
		method string
		args   []string
		stdin  string
	}{
		{"IssueGrokBotUserComputerCredential", []string{"computers", "credential", "machine-1"}, ""},
		{"PollGrokBotUserComputerRequests", []string{"computers", "poll", "machine-1", "--credential-stdin"}, secret + "\n"},
		{"SubmitGrokBotUserComputerResponses", []string{"computers", "submit", "machine-1", "--credential-stdin", "--frames-file", framesFile}, secret + "\n"},
		{"CancelGrokBotUserComputerRequest", []string{"computers", "cancel", "machine-1", "req-9"}, ""},
	}
	for _, tc := range rpcCases {
		out.Reset()
		errBuf.Reset()
		if tc.stdin != "" {
			opts.Stdin = strings.NewReader(tc.stdin)
		} else {
			opts.Stdin = nil
		}
		failMethod = tc.method
		if code := Run(ctx, tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1", tc.args, code)
		}
		if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/"+tc.method) {
			t.Fatalf("rpc name missing from stderr for %s:\n%s", tc.method, errBuf.String())
		}
		if strings.Contains(errBuf.String(), secret) {
			t.Fatalf("secret leaked to stderr for %s: %s", tc.method, errBuf.String())
		}
		failMethod = ""
	}
}

func responseFrameKindForTest(t *testing.T, data []byte) string {
	t.Helper()
	kind := ""
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 2:
			kind = "client"
		case 3:
			kind = "control"
		case 4:
			kind = "file"
		case 5:
			kind = "file_error"
		case 6:
			kind = "messages_result"
		case 7:
			kind = "messages_error"
		case 8:
			kind = "messages_consent_result"
		case 9:
			kind = "messages_accepted"
		}
		return nil
	})
	if err != nil {
		t.Fatalf("decode response frame: %v", err)
	}
	return kind
}

func TestCLIComputersOpen(t *testing.T) {
	const fileSecret = "FILE-SECRET-DATA"
	method := "OpenGrokBotUserComputerRequest"

	var failRPC bool
	var gotMachine, gotIdem, gotReqID, gotKind string
	var gotFrame []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+grokbot.ServiceGrokBot+"/"+method {
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var dec connect.FrameDecoder
		frames := dec.Feed(body)
		gotMachine, gotIdem, gotReqID, gotKind, gotFrame = "", "", "", "", nil
		if len(frames) != 1 {
			t.Errorf("expected 1 request frame, got %d", len(frames))
		} else {
			gotFrame = append([]byte(nil), frames[0].Payload...)
			_ = wire.Decode(gotFrame, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotMachine = string(f.Bytes)
				case 2:
					_ = wire.Decode(f.Bytes, func(nf wire.Field) error {
						switch nf.Num {
						case 1:
							gotReqID = string(nf.Bytes)
						case 2:
							gotKind = "exec"
						case 4:
							gotKind = "download"
						case 6:
							gotKind = "cancel"
						}
						return nil
					})
				case 3:
					gotIdem = string(f.Bytes)
				}
				return nil
			})
		}
		if failRPC {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}

		clientFrame := wire.AppendStringField(nil, 1, gotReqID)
		clientFrame = wire.AppendBytesField(clientFrame, 2, wire.AppendStringField(nil, 1, `{"message":"hi"}`))
		fileInner := wire.AppendBytesField(nil, 1, []byte(fileSecret))
		fileInner = wire.AppendUint32Field(fileInner, 2, 1)
		fileInner = wire.AppendBoolField(fileInner, 3, true)
		fileFrame := wire.AppendStringField(nil, 1, gotReqID)
		fileFrame = wire.AppendBytesField(fileFrame, 4, fileInner)

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(connect.EncodeFrame(clientFrame, 0))
		_, _ = w.Write(connect.EncodeFrame(fileFrame, 0))
		_, _ = w.Write(connect.EncodeFrame([]byte(`{}`), connect.FlagTrailer))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// 1. exec (human output): exact request bytes; file data never printed.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "open", "machine-1", "--exec-json", `{"argv":["ls"]}`, "--request-id", "req-1", "--idempotency-key", "idem-1"}, opts); code != 0 {
		t.Fatalf("computers open exec exited %d: %s", code, errBuf.String())
	}
	execInner := wire.AppendStringField(nil, 1, `{"argv":["ls"]}`)
	wantFrame := wire.AppendBytesField(wire.AppendStringField(nil, 1, "req-1"), 2, execInner)
	wantReq := wire.AppendStringField(nil, 1, "machine-1")
	wantReq = wire.AppendBytesField(wantReq, 2, wantFrame)
	wantReq = wire.AppendStringField(wantReq, 3, "idem-1")
	if !bytes.Equal(gotFrame, wantReq) {
		t.Fatalf("unexpected exec request bytes: got %x want %x", gotFrame, wantReq)
	}
	if gotMachine != "machine-1" || gotReqID != "req-1" || gotKind != "exec" || gotIdem != "idem-1" {
		t.Fatalf("unexpected exec request: machine=%q req=%q kind=%q idem=%q", gotMachine, gotReqID, gotKind, gotIdem)
	}
	if !strings.Contains(out.String(), "client request_id=req-1") || !strings.Contains(out.String(), "file request_id=req-1 bytes=16 seq=1 last=true") {
		t.Fatalf("unexpected human output:\n%s", out.String())
	}
	if strings.Contains(out.String(), fileSecret) || strings.Contains(errBuf.String(), fileSecret) {
		t.Fatalf("file data leaked to output: out=%q err=%q", out.String(), errBuf.String())
	}

	// 2. download (JSON lines).
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "open", "machine-1", "--download", "/tmp/a", "--request-id", "req-2", "--idempotency-key", "idem-2", "--json"}, opts); code != 0 {
		t.Fatalf("computers open download exited %d: %s", code, errBuf.String())
	}
	downloadInner := wire.AppendStringField(nil, 1, "/tmp/a")
	wantFrame = wire.AppendBytesField(wire.AppendStringField(nil, 1, "req-2"), 4, downloadInner)
	wantReq = wire.AppendStringField(nil, 1, "machine-1")
	wantReq = wire.AppendBytesField(wantReq, 2, wantFrame)
	wantReq = wire.AppendStringField(wantReq, 3, "idem-2")
	if !bytes.Equal(gotFrame, wantReq) {
		t.Fatalf("unexpected download request bytes: got %x want %x", gotFrame, wantReq)
	}
	if gotReqID != "req-2" || gotKind != "download" || gotIdem != "idem-2" {
		t.Fatalf("unexpected download request: req=%q kind=%q idem=%q", gotReqID, gotKind, gotIdem)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON lines, got %d:\n%s", len(lines), out.String())
	}
	wantKinds := []string{grokbot.ComputerKindClient, grokbot.ComputerKindFile}
	for i, line := range lines {
		var frame grokbot.ComputerResponseFrame
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			t.Fatalf("invalid JSON line %d: %v (%s)", i, err, line)
		}
		if frame.Kind != wantKinds[i] || frame.RequestID != "req-2" {
			t.Fatalf("unexpected JSON line %d: %+v", i, frame)
		}
	}

	// 3. cancel with generated request-id and idempotency key.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "open", "machine-1", "--cancel", "--idempotency-key", "idem-3"}, opts); code != 0 {
		t.Fatalf("computers open cancel exited %d: %s", code, errBuf.String())
	}
	if gotKind != "cancel" || gotMachine != "machine-1" || gotIdem != "idem-3" {
		t.Fatalf("unexpected cancel request: machine=%q kind=%q idem=%q", gotMachine, gotKind, gotIdem)
	}
	if len(gotReqID) != 36 {
		t.Fatalf("expected generated request-id UUID, got %q", gotReqID)
	}
	wantFrame = wire.AppendOptionalBytesField(wire.AppendStringField(nil, 1, gotReqID), 6, nil)
	wantReq = wire.AppendStringField(nil, 1, "machine-1")
	wantReq = wire.AppendBytesField(wantReq, 2, wantFrame)
	wantReq = wire.AppendStringField(wantReq, 3, "idem-3")
	if !bytes.Equal(gotFrame, wantReq) {
		t.Fatalf("unexpected cancel request bytes: got %x want %x", gotFrame, wantReq)
	}

	// 4. both request-id and idempotency-key generated when absent.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"computers", "open", "machine-1", "--cancel"}, opts); code != 0 {
		t.Fatalf("computers open cancel auto exited %d: %s", code, errBuf.String())
	}
	if len(gotReqID) != 36 || len(gotIdem) != 36 {
		t.Fatalf("expected generated UUIDs, got req=%q idem=%q", gotReqID, gotIdem)
	}

	// 5. usage errors exit 2.
	usageCases := [][]string{
		{"computers", "open"},
		{"computers", "open", "machine-1"},
		{"computers", "open", "machine-1", "--exec-json", "{}", "--download", "/tmp/a"},
		{"computers", "open", "machine-1", "--cancel", "--exec-json", "{}"},
		{"computers", "open", "machine-1", "--cancel", "--timeout", "0s"},
	}
	for _, args := range usageCases {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2", args, code)
		}
	}

	// 6. RPC errors exit 1 with the fully-qualified RPC name on stderr.
	out.Reset()
	errBuf.Reset()
	failRPC = true
	if code := Run(ctx, []string{"computers", "open", "machine-1", "--exec-json", "{}"}, opts); code != 1 {
		t.Fatalf("rpc error exited %d, want 1", code)
	}
	failRPC = false
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/"+method) {
		t.Fatalf("RPC name missing from stderr:\n%s", errBuf.String())
	}
	if strings.Contains(out.String(), fileSecret) || strings.Contains(errBuf.String(), fileSecret) {
		t.Fatalf("file data leaked on RPC error: out=%q err=%q", out.String(), errBuf.String())
	}
}
