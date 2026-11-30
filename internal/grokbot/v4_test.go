package grokbot

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func encodeTestRoomAgent(id, agentID, name, viewerSessionID string, members []string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, id)
	b = wire.AppendStringField(b, 3, name)
	b = wire.AppendStringField(b, 12, agentID)
	b = wire.AppendStringField(b, 18, viewerSessionID)
	b = wire.AppendUint64Field(b, 19, AgentKindRoom)
	for _, m := range members {
		b = wire.AppendStringField(b, 20, m)
	}
	person := wire.AppendStringField(nil, 1, "Ada")
	person = wire.AppendBoolField(person, 3, true)
	b = wire.AppendBytesField(b, 22, person)
	return b
}

func TestCreateRoomAndSetRoomMembers(t *testing.T) {
	t.Run("CreateGrokBotRoom includes members directly", func(t *testing.T) {
		var setCalls int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/CreateGrokBotRoom":
				var gotAgentID, gotName, gotDesc string
				var gotMembers []string
				_ = wire.Decode(body, func(f wire.Field) error {
					switch f.Num {
					case 1:
						gotAgentID = string(f.Bytes)
					case 2:
						gotName = string(f.Bytes)
					case 3:
						gotDesc = string(f.Bytes)
					case 4:
						gotMembers = append(gotMembers, string(f.Bytes))
					}
					return nil
				})
				if gotAgentID == "" || gotName != "war-room" || gotDesc != "incident" || len(gotMembers) != 2 {
					t.Fatalf("unexpected CreateGrokBotRoom req: id=%q name=%q desc=%q members=%v", gotAgentID, gotName, gotDesc, gotMembers)
				}
				agentBytes := encodeTestRoomAgent("row-r1", gotAgentID, gotName, "sess-room-1", gotMembers)
				_, _ = w.Write(wire.AppendBytesField(nil, 1, agentBytes))
			case "/" + ServiceGrokBot + "/SetGrokBotRoomMembers":
				setCalls++
			default:
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
		}))
		defer srv.Close()

		client := newTestClient(srv)
		room, err := client.CreateRoom(context.Background(), "war-room", "incident", []string{"a1", "a2"})
		if err != nil {
			t.Fatalf("CreateRoom: %v", err)
		}
		if setCalls != 0 {
			t.Fatalf("expected 0 SetGrokBotRoomMembers calls when CreateGrokBotRoom returns members, got %d", setCalls)
		}
		if room.Kind != "ROOM" || room.Name != "war-room" || room.ViewerSessionID != "sess-room-1" || len(room.MemberAgentIDs) != 2 || len(room.People) != 1 || !room.People[0].IsViewer {
			t.Fatalf("unexpected room: %+v", room)
		}
	})

	t.Run("follows up with SetGrokBotRoomMembers when response omits members", func(t *testing.T) {
		var setCalls int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/CreateGrokBotRoom":
				agentBytes := encodeTestRoomAgent("row-r2", "room-2", "sync", "", nil)
				_, _ = w.Write(wire.AppendBytesField(nil, 1, agentBytes))
			case "/" + ServiceGrokBot + "/SetGrokBotRoomMembers":
				setCalls++
				var gotID string
				var gotMembers []string
				_ = wire.Decode(body, func(f wire.Field) error {
					switch f.Num {
					case 1:
						gotID = string(f.Bytes)
					case 2:
						gotMembers = append(gotMembers, string(f.Bytes))
					}
					return nil
				})
				if gotID != "room-2" || len(gotMembers) != 1 || gotMembers[0] != "bot-x" {
					t.Fatalf("unexpected SetGrokBotRoomMembers req: id=%q members=%v", gotID, gotMembers)
				}
				agentBytes := encodeTestRoomAgent("row-r2", "room-2", "sync", "sess-2", gotMembers)
				_, _ = w.Write(wire.AppendBytesField(nil, 1, agentBytes))
			default:
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
		}))
		defer srv.Close()

		client := newTestClient(srv)
		room, err := client.CreateRoom(context.Background(), "sync", "", []string{"bot-x"})
		if err != nil {
			t.Fatalf("CreateRoom: %v", err)
		}
		if setCalls != 1 {
			t.Fatalf("expected 1 SetGrokBotRoomMembers call, got %d", setCalls)
		}
		if len(room.MemberAgentIDs) != 1 || room.MemberAgentIDs[0] != "bot-x" {
			t.Fatalf("unexpected members after SetGrokBotRoomMembers: %+v", room.MemberAgentIDs)
		}
	})
}

func TestListRoomsAndEnsureRoomSession(t *testing.T) {
	var sessKind uint64 = SessionKindGroup
	var emptySess bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + ServiceGrokBot + "/ListGrokBotAgents":
			resp := wire.AppendBytesField(nil, 1, encodeAgent("row-1", "a1", "helper", "box"))
			resp = wire.AppendBytesField(resp, 1, encodeTestRoomAgent("row-2", "r1", "design-room", "viewer-sess", []string{"a1"}))
			_, _ = w.Write(resp)
		case "/" + ServiceGrokBot + "/ListGrokBotAgentSessions":
			if emptySess {
				_, _ = w.Write(nil)
				return
			}
			s1 := wire.AppendStringField(nil, 1, "r1")
			s1 = wire.AppendStringField(s1, 2, "sess-main")
			s1 = wire.AppendUint64Field(s1, 3, SessionKindMain)
			s2 := wire.AppendStringField(nil, 1, "r1")
			s2 = wire.AppendStringField(s2, 2, "sess-group")
			s2 = wire.AppendUint64Field(s2, 3, sessKind)
			resp := wire.AppendBytesField(nil, 1, s1)
			resp = wire.AppendBytesField(resp, 1, s2)
			_, _ = w.Write(resp)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := newTestClient(srv)
	rooms, err := client.ListRooms(context.Background(), true)
	if err != nil {
		t.Fatalf("ListRooms: %v", err)
	}
	if len(rooms) != 1 || rooms[0].AgentID != "r1" || rooms[0].Kind != "ROOM" {
		t.Fatalf("unexpected rooms: %+v", rooms)
	}

	sid, err := client.EnsureRoomSession(context.Background(), "r1", "viewer-sess")
	if err != nil || sid != "sess-group" {
		t.Fatalf("EnsureRoomSession group = %q, err=%v", sid, err)
	}

	emptySess = true
	sid, err = client.EnsureRoomSession(context.Background(), "r1", "viewer-sess")
	if err != nil || sid != "viewer-sess" {
		t.Fatalf("EnsureRoomSession viewer fallback = %q, err=%v", sid, err)
	}
}

func TestWatchTranscriptsCodecAndHydration(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + ServiceGrokBot + "/WatchGrokBotTranscripts":
			body, _ := io.ReadAll(r.Body)
			var dec connect.FrameDecoder
			reqFrames := dec.Feed(body)
			if len(reqFrames) != 1 {
				t.Fatalf("expected 1 request frame, got %d", len(reqFrames))
			}
			var cursorCount int
			var inlineMax uint64
			var includeUnlisted bool
			_ = wire.Decode(reqFrames[0].Payload, func(f wire.Field) error {
				switch f.Num {
				case 1:
					cursorCount++
				case 2:
					includeUnlisted = f.Varint != 0
				case 3:
					inlineMax = f.Varint
				}
				return nil
			})
			if cursorCount != 1 || !includeUnlisted || inlineMax != 65536 {
				t.Fatalf("unexpected WatchGrokBotTranscriptsRequest: cursors=%d unlisted=%v max=%d", cursorCount, includeUnlisted, inlineMax)
			}

			// 1. connected frame
			connMsg := wire.AppendStringField(nil, 1, "stream-1")
			connMsg = wire.AppendInt64Field(connMsg, 2, 1700000000000)
			connMsg = wire.AppendInt64Field(connMsg, 3, 60000)
			f1 := wire.AppendBytesField(nil, 1, connMsg)

			// 2. heartbeat frame
			hbMsg := wire.AppendInt64Field(nil, 1, 1700000001000)
			f2 := wire.AppendBytesField(nil, 5, hbMsg)

			// 3. rows frame with one inline and one omitted blob entry + one delete
			e1 := encodeTranscriptEntry(10, "message", []byte(`{"role":"user","content":"inline hi"}`), "", "e10", false)
			e1 = wire.AppendUint64Field(e1, 5, 100)
			e2 := encodeTranscriptEntry(11, "send-message", nil, "blobs/s1", "e11", true)
			e2 = wire.AppendUint64Field(e2, 5, 101)
			del := wire.AppendUint64Field(nil, 1, 9)
			del = wire.AppendUint64Field(del, 2, 102)
			del = wire.AppendStringField(del, 3, "e9")

			rowsMsg := wire.AppendStringField(nil, 1, "agent-1")
			rowsMsg = wire.AppendUint32Field(rowsMsg, 2, 2)
			rowsMsg = wire.AppendBytesField(rowsMsg, 3, e2)
			rowsMsg = wire.AppendBytesField(rowsMsg, 3, e1)
			rowsMsg = wire.AppendBytesField(rowsMsg, 4, del)
			rowsMsg = wire.AppendBoolField(rowsMsg, 5, true)
			rowsMsg = wire.AppendStringField(rowsMsg, 6, "sess-1")
			f3 := wire.AppendBytesField(nil, 2, rowsMsg)

			// 4. turn_failed frame
			tfMsg := wire.AppendStringField(nil, 1, "agent-1")
			tfMsg = wire.AppendStringField(tfMsg, 2, "sess-1")
			tfMsg = wire.AppendStringField(tfMsg, 3, "turn-1")
			tfMsg = wire.AppendUint64Field(tfMsg, 4, TurnFailureTimeout)
			tfMsg = wire.AppendStringField(tfMsg, 5, "timed out")
			f4 := wire.AppendBytesField(nil, 9, tfMsg)

			// 5. cleared frame
			clMsg := wire.AppendStringField(nil, 1, "agent-1")
			clMsg = wire.AppendUint32Field(clMsg, 2, 3)
			clMsg = wire.AppendStringField(clMsg, 3, "sess-1")
			f5 := wire.AppendBytesField(nil, 3, clMsg)

			// 6. cursor_too_old frame
			ctoMsg := wire.AppendStringField(nil, 1, "agent-1")
			ctoMsg = wire.AppendUint32Field(ctoMsg, 2, 3)
			ctoMsg = wire.AppendStringField(ctoMsg, 3, "sess-1")
			f6 := wire.AppendBytesField(nil, 4, ctoMsg)

			w.WriteHeader(http.StatusOK)
			for _, payload := range [][]byte{f1, f2, f3, f4, f5, f6} {
				_, _ = w.Write(connect.EncodeFrame(payload, 0))
			}
			_, _ = w.Write(connect.EncodeFrame([]byte(`{}`), connect.FlagTrailer))
		case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
			inst := wire.AppendStringField(nil, 1, "blobs/s1")
			inst = wire.AppendStringField(inst, 2, srv.URL+"/blob/s1")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, inst))
		case "/blob/s1":
			_, _ = w.Write([]byte(`{"message":{"type":"text","content":"omitted reply"}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := newTestClient(srv)
	unlisted := true
	req := WatchTranscriptsRequest{
		Cursors: []TranscriptCursor{{
			AgentID:         "agent-1",
			Generation:      1,
			AfterUpdatedSeq: 50,
			SessionID:       "sess-1",
		}},
		IncludeUnlistedAgents: &unlisted,
	}

	var kinds []string
	var gotRows *TranscriptWatchRows
	err := client.WatchTranscripts(context.Background(), req, func(f TranscriptWatchFrame) error {
		kinds = append(kinds, f.Kind)
		if f.Rows != nil {
			gotRows = f.Rows
		}
		if f.TurnFailed != nil && f.TurnFailed.Code != "TIMEOUT" {
			t.Fatalf("unexpected turn_failed code: %+v", f.TurnFailed)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WatchTranscripts: %v", err)
	}
	wantKinds := []string{"connected", "heartbeat", "rows", "turn_failed", "cleared", "cursor_too_old"}
	if strings.Join(kinds, ",") != strings.Join(wantKinds, ",") {
		t.Fatalf("kinds = %v, want %v", kinds, wantKinds)
	}
	if gotRows == nil || len(gotRows.Entries) != 2 || !gotRows.Replay || len(gotRows.Deletes) != 1 {
		t.Fatalf("unexpected rows: %+v", gotRows)
	}
	if gotRows.Entries[1].BodyOmitted || ExtractPublicEntry(gotRows.Entries[1]).Text != "omitted reply" {
		t.Fatalf("omitted entry not hydrated: %+v", gotRows.Entries[1])
	}
}
