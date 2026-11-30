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

	"agent-bridge/internal/connect"
	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func encodeTestRoom(id, agentID, name, viewerSessionID string, members []string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, id)
	b = wire.AppendStringField(b, 3, name)
	b = wire.AppendStringField(b, 12, agentID)
	b = wire.AppendStringField(b, 18, viewerSessionID)
	b = wire.AppendUint64Field(b, 19, grokbot.AgentKindRoom)
	for _, m := range members {
		b = wire.AppendStringField(b, 20, m)
	}
	return b
}

func TestCLIRoomCommands(t *testing.T) {
	var mu sync.Mutex
	var createdRoomID string
	var createdRoomName string
	var createdMembers []string
	var lastSendAgent, lastSendSession, lastSendText string
	var listReturnsRoom = true

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			resp := wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-a", "alpha"))
			resp = wire.AppendBytesField(resp, 1, encodeTestAgent("id-2", "agent-b", "beta"))
			mu.Lock()
			if listReturnsRoom && createdRoomID != "" {
				resp = wire.AppendBytesField(resp, 1, encodeTestRoom("row-room", createdRoomID, createdRoomName, "sess-viewer", createdMembers))
			}
			mu.Unlock()
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/CreateGrokBotRoom":
			var id, name string
			var members []string
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					id = string(f.Bytes)
				case 2:
					name = string(f.Bytes)
				case 4:
					members = append(members, string(f.Bytes))
				}
				return nil
			})
			mu.Lock()
			createdRoomID = id
			createdRoomName = name
			createdMembers = members
			mu.Unlock()
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestRoom("row-room", id, name, "sess-viewer", members)))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			var agentID string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					agentID = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession(agentID, "sess-group-1", grokbot.SessionKindGroup)))
		case "/" + grokbot.ServiceGrokBot + "/SendGrokBotUserMessage":
			mu.Lock()
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					lastSendAgent = string(f.Bytes)
				case 3:
					lastSendText = string(f.Bytes)
				case 15:
					lastSendSession = string(f.Bytes)
				}
				return nil
			})
			mu.Unlock()
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendUint64Field(resp, 4, grokbot.DeliveryAcceptedTemporal)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			e1 := encodeTestEntry(mockEntry{seq: 1, kind: "message", entryID: "r1", body: `{"role":"user","content":"kickoff"}`})
			e2 := encodeTestEntry(mockEntry{seq: 2, kind: "send-message", entryID: "r2", body: `{"speaker_name":"alpha","text":"on it"}`})
			resp := wire.AppendBytesField(nil, 1, e1)
			resp = wire.AppendBytesField(resp, 1, e2)
			_, _ = w.Write(resp)
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	roomsPath := filepath.Join(t.TempDir(), "rooms.json")
	var out, errBuf bytes.Buffer
	opts := Options{
		Client:    newTestCLIClient(srv),
		RoomsPath: roomsPath,
		Stdout:    &out,
		Stderr:    &errBuf,
	}

	// 1. room create
	if code := Run(context.Background(), []string{"room", "create", "--member", "alpha", "--member", "beta", "standup"}, opts); code != 0 {
		t.Fatalf("room create exited %d: %s", code, errBuf.String())
	}
	roomID := strings.TrimSpace(out.String())
	if roomID == "" || roomID != createdRoomID {
		t.Fatalf("room create printed %q, want %q", roomID, createdRoomID)
	}
	if len(createdMembers) != 2 || createdMembers[0] != "agent-a" || createdMembers[1] != "agent-b" {
		t.Fatalf("unexpected createdMembers: %v", createdMembers)
	}
	info, err := os.Stat(roomsPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("rooms.json stat err=%v mode=%v, want 0600", err, info)
	}
	rawMap, _ := os.ReadFile(roomsPath)
	var roomsMap map[string]string
	if err := json.Unmarshal(rawMap, &roomsMap); err != nil || roomsMap[roomID] != "standup" {
		t.Fatalf("unexpected rooms.json: %s", rawMap)
	}

	// 2. room list
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"room", "list"}, opts); code != 0 {
		t.Fatalf("room list exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "standup") || !strings.Contains(out.String(), roomID) {
		t.Fatalf("unexpected room list output:\n%s", out.String())
	}

	// 3. room send by name (even if server omits room from ListGrokBotAgents, rooms.json resolves it!)
	listReturnsRoom = false
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"room", "send", "--message-id", "rm-1", "standup", "hello", "team"}, opts); code != 0 {
		t.Fatalf("room send exited %d: %s", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "rm-1" {
		t.Fatalf("room send output = %q, want rm-1", out.String())
	}
	if lastSendAgent != roomID || lastSendSession != "sess-group-1" || lastSendText != "hello team" {
		t.Fatalf("unexpected send payload: agent=%q sess=%q text=%q", lastSendAgent, lastSendSession, lastSendText)
	}

	// 4. room thread by ID
	listReturnsRoom = true
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"room", "thread", roomID}, opts); code != 0 {
		t.Fatalf("room thread exited %d: %s", code, errBuf.String())
	}
	wantThread := "[user] kickoff\n[alpha] on it\n"
	if out.String() != wantThread {
		t.Fatalf("room thread output:\ngot:\n%s\nwant:\n%s", out.String(), wantThread)
	}

	// 5. room cancel is explicitly skipped with informative error
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"room", "cancel", "standup", "alpha"}, opts); code != 2 {
		t.Fatalf("room cancel exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "nonce") {
		t.Fatalf("expected nonce explanation on room cancel, got %q", errBuf.String())
	}
}

func TestCLIRoomArgumentOrder(t *testing.T) {
	var mu sync.Mutex
	var createName, createDesc string
	var createMembers []string
	var lastSendAgent, lastSendSession, lastSendText string
	var lastThreadLimit uint32
	var lastThreadSession string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			resp := wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-a", "alpha"))
			resp = wire.AppendBytesField(resp, 1, encodeTestAgent("id-2", "agent-b", "beta"))
			resp = wire.AppendBytesField(resp, 1, encodeTestRoom("row-room", "room-1", "standup", "sess-viewer", []string{"agent-a"}))
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/CreateGrokBotRoom":
			var id, name, desc string
			var members []string
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					id = string(f.Bytes)
				case 2:
					name = string(f.Bytes)
				case 3:
					desc = string(f.Bytes)
				case 4:
					members = append(members, string(f.Bytes))
				}
				return nil
			})
			mu.Lock()
			createName = name
			createDesc = desc
			createMembers = members
			mu.Unlock()
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestRoom("row-room", id, name, "sess-viewer", members)))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("room-1", "sess-group-1", grokbot.SessionKindGroup)))
		case "/" + grokbot.ServiceGrokBot + "/SendGrokBotUserMessage":
			mu.Lock()
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					lastSendAgent = string(f.Bytes)
				case 3:
					lastSendText = string(f.Bytes)
				case 15:
					lastSendSession = string(f.Bytes)
				}
				return nil
			})
			mu.Unlock()
			resp := wire.AppendBoolField(nil, 1, true)
			resp = wire.AppendUint64Field(resp, 4, grokbot.DeliveryAcceptedTemporal)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			var limit uint32
			var sessionID string
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 4:
					limit = uint32(f.Varint)
				case 5:
					sessionID = string(f.Bytes)
				}
				return nil
			})
			mu.Lock()
			lastThreadLimit = limit
			lastThreadSession = sessionID
			mu.Unlock()
			e1 := encodeTestEntry(mockEntry{seq: 1, kind: "message", entryID: "r1", body: `{"role":"user","content":"kickoff"}`})
			_, _ = w.Write(wire.AppendBytesField(nil, 1, e1))
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	createCases := []struct {
		name        string
		args        []string
		wantName    string
		wantDesc    string
		wantMembers []string
		wantJSON    bool
	}{
		{
			name:        "flags_before_name",
			args:        []string{"room", "create", "--member", "alpha", "--member", "beta", "--description", "sync", "standup"},
			wantName:    "standup",
			wantDesc:    "sync",
			wantMembers: []string{"agent-a", "agent-b"},
		},
		{
			name:        "name_before_flags",
			args:        []string{"room", "create", "standup", "--member", "alpha", "--member", "beta", "--description", "sync", "--json"},
			wantName:    "standup",
			wantDesc:    "sync",
			wantMembers: []string{"agent-a", "agent-b"},
			wantJSON:    true,
		},
		{
			name:        "interspersed_flags",
			args:        []string{"room", "create", "--member=alpha", "standup", "--member", "beta", "--json"},
			wantName:    "standup",
			wantDesc:    "",
			wantMembers: []string{"agent-a", "agent-b"},
			wantJSON:    true,
		},
	}

	for _, tc := range createCases {
		t.Run("create/"+tc.name, func(t *testing.T) {
			roomsPath := filepath.Join(t.TempDir(), "rooms.json")
			var out, errBuf bytes.Buffer
			opts := Options{
				Client:    newTestCLIClient(srv),
				RoomsPath: roomsPath,
				Stdout:    &out,
				Stderr:    &errBuf,
			}
			createName, createDesc, createMembers = "", "", nil
			if code := Run(context.Background(), tc.args, opts); code != 0 {
				t.Fatalf("args=%v exited %d: %s", tc.args, code, errBuf.String())
			}
			if createName != tc.wantName || createDesc != tc.wantDesc {
				t.Fatalf("got name=%q desc=%q, want name=%q desc=%q", createName, createDesc, tc.wantName, tc.wantDesc)
			}
			if strings.Join(createMembers, ",") != strings.Join(tc.wantMembers, ",") {
				t.Fatalf("got members=%v, want %v", createMembers, tc.wantMembers)
			}
			if tc.wantJSON {
				var decoded grokbot.Agent
				if err := json.Unmarshal(out.Bytes(), &decoded); err != nil || decoded.Name != tc.wantName {
					t.Fatalf("expected JSON room output, got %q (err=%v)", out.String(), err)
				}
			}
		})
	}

	sendCases := []struct {
		name string
		args []string
	}{
		{
			name: "flags_before_positional",
			args: []string{"room", "send", "--session", "sess-x", "--message-id", "rm-order-1", "--json", "standup", "hello", "world"},
		},
		{
			name: "flags_after_positional",
			args: []string{"room", "send", "standup", "hello", "world", "--session", "sess-x", "--message-id", "rm-order-1", "--json"},
		},
		{
			name: "flags_between_positional",
			args: []string{"room", "send", "standup", "--message-id", "rm-order-1", "hello", "--session", "sess-x", "world", "--json"},
		},
	}

	for _, tc := range sendCases {
		t.Run("send/"+tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			opts := Options{
				Client:    newTestCLIClient(srv),
				RoomsPath: filepath.Join(t.TempDir(), "rooms.json"),
				Stdout:    &out,
				Stderr:    &errBuf,
			}
			lastSendAgent, lastSendSession, lastSendText = "", "", ""
			if code := Run(context.Background(), tc.args, opts); code != 0 {
				t.Fatalf("args=%v exited %d: %s", tc.args, code, errBuf.String())
			}
			if lastSendAgent != "room-1" || lastSendSession != "sess-x" || lastSendText != "hello world" {
				t.Fatalf("got agent=%q sess=%q text=%q", lastSendAgent, lastSendSession, lastSendText)
			}
			var receipt grokbot.SendReceipt
			if err := json.Unmarshal(out.Bytes(), &receipt); err != nil || receipt.MessageID != "rm-order-1" {
				t.Fatalf("expected JSON receipt with rm-order-1, got %q (err=%v)", out.String(), err)
			}
		})
	}

	threadCases := []struct {
		name string
		args []string
	}{
		{
			name: "flags_before_room",
			args: []string{"room", "thread", "--session", "sess-t1", "--limit", "15", "--all", "--json", "standup"},
		},
		{
			name: "flags_after_room",
			args: []string{"room", "thread", "standup", "--session", "sess-t1", "--limit", "15", "--all", "--json"},
		},
	}

	for _, tc := range threadCases {
		t.Run("thread/"+tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			opts := Options{
				Client:    newTestCLIClient(srv),
				RoomsPath: filepath.Join(t.TempDir(), "rooms.json"),
				Stdout:    &out,
				Stderr:    &errBuf,
			}
			lastThreadLimit = 0
			lastThreadSession = ""
			if code := Run(context.Background(), tc.args, opts); code != 0 {
				t.Fatalf("args=%v exited %d: %s", tc.args, code, errBuf.String())
			}
			if lastThreadLimit != 15 || lastThreadSession != "sess-t1" {
				t.Fatalf("got limit=%d session=%q, want 15 / sess-t1", lastThreadLimit, lastThreadSession)
			}
			var entries []grokbot.PublicEntry
			if err := json.Unmarshal(out.Bytes(), &entries); err != nil || len(entries) != 1 || entries[0].Text != "kickoff" {
				t.Fatalf("expected JSON transcript, got %q (err=%v)", out.String(), err)
			}
		})
	}
}

func encodeStreamRowsFrame(agentID, sessionID string, gen uint32, replay bool, entries []mockEntry, updatedSeqs []uint64) []byte {
	rows := wire.AppendStringField(nil, 1, agentID)
	rows = wire.AppendUint32Field(rows, 2, gen)
	for i, e := range entries {
		eb := encodeTestEntry(e)
		if i < len(updatedSeqs) && updatedSeqs[i] > 0 {
			eb = wire.AppendUint64Field(eb, 5, updatedSeqs[i])
		}
		rows = wire.AppendBytesField(rows, 3, eb)
	}
	rows = wire.AppendBoolField(rows, 5, replay)
	rows = wire.AppendStringField(rows, 6, sessionID)
	return wire.AppendBytesField(nil, 2, rows)
}

func TestCLIWatchStreamAndCursorInterop(t *testing.T) {
	var mu sync.Mutex
	pollEntries := []mockEntry{
		{seq: 1, kind: "message", entryID: "e1", body: `{"role":"user","content":"poll one","timestampMs":1700000001000}`},
		{seq: 2, kind: "send-message", entryID: "e2", body: `{"message":{"type":"text","content":"poll two"},"timestampMs":1700000002000}`},
	}
	var streamCalls int
	var gotReqCursors [][]byte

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
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession(agentID, "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			var agentID string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					agentID = string(f.Bytes)
				}
				return nil
			})
			if agentID != "agent-1" {
				_, _ = w.Write(wire.AppendUint32Field(nil, 2, 1))
				return
			}
			mu.Lock()
			snapshot := append([]mockEntry(nil), pollEntries...)
			mu.Unlock()
			var resp []byte
			for _, e := range snapshot {
				eb := encodeTestEntry(e)
				eb = wire.AppendUint64Field(eb, 5, e.seq*10)
				resp = wire.AppendBytesField(resp, 1, eb)
			}
			resp = wire.AppendUint32Field(resp, 2, 1)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/WatchGrokBotTranscripts":
			mu.Lock()
			streamCalls++
			call := streamCalls
			var dec connect.FrameDecoder
			reqFrames := dec.Feed(body)
			if len(reqFrames) == 1 {
				gotReqCursors = append(gotReqCursors, reqFrames[0].Payload)
			}
			mu.Unlock()

			w.WriteHeader(http.StatusOK)
			conn := wire.AppendStringField(nil, 1, "s-1")
			conn = wire.AppendInt64Field(conn, 2, 1700000000000)
			_, _ = w.Write(connect.EncodeFrame(wire.AppendBytesField(nil, 1, conn), 0))

			if call == 1 {
				// Replay includes seq=2 (already emitted by poll!) + new seq=3, plus another bot filtered out by --bot alpha.
				fAlpha := encodeStreamRowsFrame("agent-1", "sess-main", 1, true, []mockEntry{
					{seq: 2, kind: "send-message", entryID: "e2", body: `{"message":{"type":"text","content":"poll two"}}`},
					{seq: 3, kind: "send-message", entryID: "e3", body: `{"message":{"type":"text","content":"stream three"}}`},
				}, []uint64{20, 30})
				fBeta := encodeStreamRowsFrame("agent-2", "sess-main", 1, false, []mockEntry{
					{seq: 1, kind: "send-message", entryID: "b1", body: `{"message":{"type":"text","content":"beta ignored"}}`},
				}, []uint64{10})
				_, _ = w.Write(connect.EncodeFrame(fAlpha, 0))
				_, _ = w.Write(connect.EncodeFrame(fBeta, 0))
			}
			_, _ = w.Write(connect.EncodeFrame([]byte(`{}`), connect.FlagTrailer))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	statePath := filepath.Join(t.TempDir(), "watch-state.json")
	var out, errBuf bytes.Buffer
	opts := Options{
		Client:         newTestCLIClient(srv),
		WatchStatePath: statePath,
		Stdout:         &out,
		Stderr:         &errBuf,
		Now:            func() time.Time { return time.Unix(1700000100, 0) },
	}

	// 1. Poll --from-start --once emits seq 1 and seq 2.
	if code := Run(context.Background(), []string{"watch", "--bot", "alpha", "--from-start", "--once"}, opts); code != 0 {
		t.Fatalf("poll watch exited %d: %s", code, errBuf.String())
	}
	if out.String() != "[alpha] [user] poll one\n[alpha] [assistant] poll two\n" {
		t.Fatalf("unexpected initial poll output:\n%s", out.String())
	}

	// 2. Stream --once emits ONLY seq 3 (does not double-emit seq 2, filters out beta).
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"watch", "--stream", "--bot", "alpha", "--once"}, opts); code != 0 {
		t.Fatalf("stream watch exited %d: %s", code, errBuf.String())
	}
	if out.String() != "[alpha] [assistant] stream three\n" {
		t.Fatalf("unexpected stream output:\n%s", out.String())
	}

	// Verify WatchGrokBotTranscriptsRequest received cursor with AfterUpdatedSeq=20 from poll.
	if len(gotReqCursors) != 1 {
		t.Fatalf("expected 1 stream request, got %d", len(gotReqCursors))
	}
	var gotAfterSeq uint64
	_ = wire.Decode(gotReqCursors[0], func(f wire.Field) error {
		if f.Num == 1 {
			_ = wire.Decode(f.Bytes, func(cf wire.Field) error {
				if cf.Num == 3 {
					gotAfterSeq = cf.Varint
				}
				return nil
			})
		}
		return nil
	})
	if gotAfterSeq != 20 {
		t.Fatalf("stream request cursor after_updated_seq = %d, want 20", gotAfterSeq)
	}

	// 3. Subsequent poll sees seq 3 in cursor and emits ONLY seq 4 (no double-emit of stream three!).
	mu.Lock()
	pollEntries = append(pollEntries,
		mockEntry{seq: 3, kind: "send-message", entryID: "e3", body: `{"message":{"type":"text","content":"stream three"}}`},
		mockEntry{seq: 4, kind: "send-message", entryID: "e4", body: `{"message":{"type":"text","content":"poll four"}}`},
	)
	mu.Unlock()
	out.Reset()
	if code := Run(context.Background(), []string{"watch", "--bot", "alpha", "--once", "--json"}, opts); code != 0 {
		t.Fatalf("follow-up poll exited %d: %s", code, errBuf.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 json line after stream, got %d:\n%s", len(lines), out.String())
	}
	var ev WatchEvent
	if err := json.Unmarshal([]byte(lines[0]), &ev); err != nil {
		t.Fatalf("unmarshal WatchEvent: %v", err)
	}
	if ev.Seq != 4 || ev.Text != "poll four" || ev.Bot != "alpha" {
		t.Fatalf("unexpected WatchEvent: %+v", ev)
	}
}

func TestCLIWatchStreamReconnectAndCancel(t *testing.T) {
	var mu sync.Mutex
	var streamAttempts int
	secondStreamSeen := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "streamer")))
		case "/" + grokbot.ServiceGrokBot + "/WatchGrokBotTranscripts":
			mu.Lock()
			streamAttempts++
			attempt := streamAttempts
			mu.Unlock()

			w.WriteHeader(http.StatusOK)
			if attempt == 1 {
				// First stream sends initial replay (suppressed without --from-start), then ends.
				f1 := encodeStreamRowsFrame("agent-1", "sess-main", 1, true, []mockEntry{
					{seq: 1, kind: "send-message", entryID: "e1", body: `{"message":{"type":"text","content":"historical"}}`},
				}, []uint64{10})
				_, _ = w.Write(connect.EncodeFrame(f1, 0))
				_, _ = w.Write(connect.EncodeFrame([]byte(`{}`), connect.FlagTrailer))
				return
			}
			// Second stream delivers live message and stays open until client cancels.
			f2 := encodeStreamRowsFrame("agent-1", "sess-main", 1, false, []mockEntry{
				{seq: 2, kind: "send-message", entryID: "e2", body: `{"message":{"type":"text","content":"live msg"}}`},
			}, []uint64{20})
			_, _ = w.Write(connect.EncodeFrame(f2, 0))
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			mu.Lock()
			select {
			case <-secondStreamSeen:
			default:
				close(secondStreamSeen)
			}
			mu.Unlock()
			<-r.Context().Done()
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var out, errBuf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan int, 1)
	go func() {
		done <- Run(ctx, []string{"watch", "--stream"}, Options{
			Client:         newTestCLIClient(srv),
			ConfigPath:     filepath.Join(t.TempDir(), "config.json"),
			WatchStatePath: filepath.Join(t.TempDir(), "watch-state.json"),
			StreamBackoff:  10 * time.Millisecond,
			Stdout:         &out,
			Stderr:         &errBuf,
		})
	}()

	select {
	case <-secondStreamSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stream reconnect")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), "[streamer] [assistant] live msg") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()

	code := <-done
	if code != 0 {
		t.Fatalf("stream watch loop exited %d: stderr=%s", code, errBuf.String())
	}
	if out.String() != "[streamer] [assistant] live msg\n" {
		t.Fatalf("unexpected stream loop output: %q", out.String())
	}
}

func TestCLIWatchStreamClearedAndCursorTooOld(t *testing.T) {
	var resyncCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "resyncer")))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			resyncCalls++
			e1 := encodeTestEntry(mockEntry{seq: 1, kind: "send-message", entryID: "e1", body: `{"message":{"type":"text","content":"already seen"}}`})
			e1 = wire.AppendUint64Field(e1, 5, 10)
			e2 := encodeTestEntry(mockEntry{seq: 2, kind: "send-message", entryID: "e2", body: `{"message":{"type":"text","content":"missed in gap"}}`})
			e2 = wire.AppendUint64Field(e2, 5, 20)
			resp := wire.AppendBytesField(nil, 1, e1)
			resp = wire.AppendBytesField(resp, 1, e2)
			resp = wire.AppendUint32Field(resp, 2, 1)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/WatchGrokBotTranscripts":
			w.WriteHeader(http.StatusOK)
			cto := wire.AppendStringField(nil, 1, "agent-1")
			cto = wire.AppendUint32Field(cto, 2, 1)
			cto = wire.AppendStringField(cto, 3, "sess-main")

			cl := wire.AppendStringField(nil, 1, "agent-1")
			cl = wire.AppendUint32Field(cl, 2, 4)
			cl = wire.AppendStringField(cl, 3, "sess-main")

			afterClear := encodeStreamRowsFrame("agent-1", "sess-main", 4, false, []mockEntry{
				{seq: 1, kind: "send-message", entryID: "e-new", body: `{"message":{"type":"text","content":"after clear"}}`},
			}, []uint64{1})

			_, _ = w.Write(connect.EncodeFrame(wire.AppendBytesField(nil, 4, cto), 0))
			_, _ = w.Write(connect.EncodeFrame(wire.AppendBytesField(nil, 3, cl), 0))
			_, _ = w.Write(connect.EncodeFrame(afterClear, 0))
			_, _ = w.Write(connect.EncodeFrame([]byte(`{}`), connect.FlagTrailer))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	statePath := filepath.Join(t.TempDir(), "watch-state.json")
	if err := saveWatchState(statePath, WatchState{
		Version: 1,
		Cursors: map[string]WatchCursor{
			"agent-1::sess-main": {
				BotName:         "resyncer",
				AgentID:         "agent-1",
				SessionID:       "sess-main",
				Generation:      1,
				LastSeq:         1,
				AfterUpdatedSeq: 10,
			},
		},
	}); err != nil {
		t.Fatalf("seed watch state: %v", err)
	}

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"watch", "--stream", "--once"}, Options{
		Client:         newTestCLIClient(srv),
		ConfigPath:     filepath.Join(t.TempDir(), "config.json"),
		WatchStatePath: statePath,
		Stdout:         &out,
		Stderr:         &errBuf,
	})
	if code != 0 {
		t.Fatalf("watch --stream --once exited %d: %s", code, errBuf.String())
	}
	if resyncCalls != 1 {
		t.Fatalf("expected 1 resync ListGrokBotTranscriptEntries call, got %d", resyncCalls)
	}
	want := "[resyncer] [assistant] missed in gap\n[resyncer] [assistant] after clear\n"
	if out.String() != want {
		t.Fatalf("unexpected output:\ngot:\n%s\nwant:\n%s", out.String(), want)
	}
	st, err := loadWatchState(statePath)
	if err != nil {
		t.Fatalf("reload watch state: %v", err)
	}
	cur := st.Cursors["agent-1::sess-main"]
	if cur.Generation != 4 || cur.LastSeq != 1 || cur.AfterUpdatedSeq != 1 {
		t.Fatalf("unexpected final cursor after cleared: %+v", cur)
	}
}
