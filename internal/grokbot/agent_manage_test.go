package grokbot

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/wire"
)

func encodeRichAgent(id, legacyID, agentID, name, desc, title, avatarShape, avatarColor, harness string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, id)
	b = wire.AppendStringField(b, 2, legacyID)
	b = wire.AppendStringField(b, 3, name)
	b = wire.AppendStringField(b, 4, desc)
	b = wire.AppendStringField(b, 5, title)
	b = wire.AppendStringField(b, 6, avatarShape)
	b = wire.AppendStringField(b, 7, avatarColor)
	b = wire.AppendStringField(b, 12, agentID)
	b = wire.AppendStringField(b, 13, harness)
	b = wire.AppendUint64Field(b, 19, AgentKindAgent)
	return b
}

func TestDeleteAgent(t *testing.T) {
	t.Run("resolves exact name or id and sends internal id (not agent_id UUID) to DeleteGrokBotAgent", func(t *testing.T) {
		var listCalls int
		var deleteIDs []string

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/ListGrokBotAgents":
				listCalls++
				resp := wire.AppendBytesField(nil, 1, encodeRichAgent("row-internal-1", "uuid-agent-1", "uuid-agent-1", "TempBot", "desc", "title", "", "", "temporal"))
				resp = wire.AppendBytesField(resp, 1, encodeRichAgent("row-internal-2", "uuid-agent-2", "uuid-agent-2", "OtherBot", "", "", "", "", "box"))
				_, _ = w.Write(resp)
			case "/" + ServiceGrokBot + "/DeleteGrokBotAgent":
				var gotID string
				if err := wire.Decode(body, func(f wire.Field) error {
					if f.Num == 1 {
						gotID = string(f.Bytes)
					}
					return nil
				}); err != nil {
					t.Fatalf("decode delete req: %v", err)
				}
				deleteIDs = append(deleteIDs, gotID)
				_, _ = w.Write(nil)
			default:
				t.Fatalf("unexpected RPC path: %s", r.URL.Path)
			}
		}))
		defer srv.Close()

		client := newTestClient(srv)

		// Delete by exact name: must send internal row id, NOT agent_id UUID.
		deleted, err := client.DeleteAgent(context.Background(), "TempBot")
		if err != nil {
			t.Fatalf("DeleteAgent by exact name: %v", err)
		}
		if deleted.ID != "row-internal-1" || deleted.AgentID != "uuid-agent-1" {
			t.Fatalf("unexpected deleted agent: %+v", deleted)
		}

		// Delete by agent_id UUID: still resolves and sends internal row id.
		deleted2, err := client.DeleteAgent(context.Background(), "uuid-agent-2")
		if err != nil {
			t.Fatalf("DeleteAgent by agent_id: %v", err)
		}
		if deleted2.ID != "row-internal-2" {
			t.Fatalf("unexpected deleted2: %+v", deleted2)
		}

		if listCalls != 2 {
			t.Fatalf("expected 2 ListGrokBotAgents calls, got %d", listCalls)
		}
		if len(deleteIDs) != 2 || deleteIDs[0] != "row-internal-1" || deleteIDs[1] != "row-internal-2" {
			t.Fatalf("DeleteGrokBotAgent received ids %v, want [row-internal-1 row-internal-2]", deleteIDs)
		}

		// Case-mismatched name must NOT match for delete.
		if _, err := client.DeleteAgent(context.Background(), "tempbot"); err == nil {
			t.Fatal("expected DeleteAgent to reject case-mismatched name")
		}
		if len(deleteIDs) != 2 {
			t.Fatalf("expected no DeleteGrokBotAgent call on case-mismatch, got %v", deleteIDs)
		}
	})

	t.Run("rejects ambiguous exact name", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			resp := wire.AppendBytesField(nil, 1, encodeRichAgent("row-1", "uuid-1", "uuid-1", "Dup", "", "", "", "", "temporal"))
			resp = wire.AppendBytesField(resp, 1, encodeRichAgent("row-2", "uuid-2", "uuid-2", "Dup", "", "", "", "", "temporal"))
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		client := newTestClient(srv)
		_, err := client.DeleteAgent(context.Background(), "Dup")
		if err == nil || !strings.Contains(err.Error(), "multiple") {
			t.Fatalf("expected ambiguous error, got %v", err)
		}
	})
}

func TestResolveAgentExactWithTitleSuffix(t *testing.T) {
	t.Run("matches stored '<query> · <anything>' when no exact match exists", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			resp := wire.AppendBytesField(nil, 1, encodeRichAgent("row-1", "uuid-1", "uuid-1", "Designer · Principal", "", "Principal", "", "", "temporal"))
			resp = wire.AppendBytesField(resp, 1, encodeRichAgent("row-2", "uuid-2", "uuid-2", "DesignerPlus · Lead", "", "Lead", "", "", "temporal"))
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		client := newTestClient(srv)

		got, err := client.ResolveAgentExact(context.Background(), "Designer")
		if err != nil {
			t.Fatalf("ResolveAgentExact(\"Designer\"): %v", err)
		}
		if got.ID != "row-1" || got.AgentID != "uuid-1" {
			t.Fatalf("unexpected agent: %+v", got)
		}

		// Exact full stored name also matches.
		gotFull, err := client.ResolveAgentExact(context.Background(), "Designer · Principal")
		if err != nil || gotFull.ID != "row-1" {
			t.Fatalf("ResolveAgentExact full name: got=%+v err=%v", gotFull, err)
		}

		// Case-mismatched query must still fail in ResolveAgentExact.
		if _, err := client.ResolveAgentExact(context.Background(), "designer"); err == nil {
			t.Fatal("expected case-mismatched query to fail in ResolveAgentExact")
		}

		// ResolveAgent also resolves plain and case-folded names with " · " suffix.
		gotFold, err := client.ResolveAgent(context.Background(), "designer")
		if err != nil || gotFold.ID != "row-1" {
			t.Fatalf("ResolveAgent(\"designer\"): got=%+v err=%v", gotFold, err)
		}
	})

	t.Run("exact match takes precedence over title-suffixed match", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			resp := wire.AppendBytesField(nil, 1, encodeRichAgent("row-titled", "uuid-titled", "uuid-titled", "Planner · Staff", "", "Staff", "", "", "temporal"))
			resp = wire.AppendBytesField(resp, 1, encodeRichAgent("row-exact", "uuid-exact", "uuid-exact", "Planner", "", "", "", "", "temporal"))
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		client := newTestClient(srv)
		got, err := client.ResolveAgentExact(context.Background(), "Planner")
		if err != nil {
			t.Fatalf("ResolveAgentExact: %v", err)
		}
		if got.ID != "row-exact" {
			t.Fatalf("expected exact match row-exact to win over titled match, got %+v", got)
		}

		gotResolve, err := client.ResolveAgent(context.Background(), "Planner")
		if err != nil || gotResolve.ID != "row-exact" {
			t.Fatalf("expected ResolveAgent exact match row-exact, got=%+v err=%v", gotResolve, err)
		}
	})

	t.Run("multiple title-suffixed matches with same base name error as ambiguous", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			resp := wire.AppendBytesField(nil, 1, encodeRichAgent("row-1", "uuid-1", "uuid-1", "Reviewer · Security", "", "Security", "", "", "temporal"))
			resp = wire.AppendBytesField(resp, 1, encodeRichAgent("row-2", "uuid-2", "uuid-2", "Reviewer · Style", "", "Style", "", "", "temporal"))
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		client := newTestClient(srv)
		_, err := client.ResolveAgentExact(context.Background(), "Reviewer")
		if err == nil || !strings.Contains(err.Error(), "multiple") {
			t.Fatalf("expected ambiguous error for multiple title-suffixed matches, got %v", err)
		}

		_, err = client.ResolveAgent(context.Background(), "reviewer")
		if err == nil || !strings.Contains(err.Error(), "multiple") {
			t.Fatalf("expected ambiguous error in ResolveAgent, got %v", err)
		}
	})
}

func TestUpdateAgent(t *testing.T) {
	t.Run("fetches current agent first and preserves unchanged fields including avatar", func(t *testing.T) {
		var sawID, sawName, sawDesc, sawTitle, sawShape, sawColor string
		var sawExtra []uint32

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/ListGrokBotAgents":
				resp := wire.AppendBytesField(nil, 1, encodeRichAgent(
					"row-upd-1", "uuid-upd-1", "uuid-upd-1",
					"OriginalName", "OriginalDesc", "OriginalTitle", "hexagon", "#3366ff", "temporal",
				))
				_, _ = w.Write(resp)
			case "/" + ServiceGrokBot + "/UpdateGrokBotAgent":
				sawID, sawName, sawDesc, sawTitle, sawShape, sawColor = "", "", "", "", "", ""
				sawExtra = nil
				if err := wire.Decode(body, func(f wire.Field) error {
					switch f.Num {
					case 1:
						sawID = string(f.Bytes)
					case 2:
						sawName = string(f.Bytes)
					case 3:
						sawDesc = string(f.Bytes)
					case 4:
						sawTitle = string(f.Bytes)
					case 5:
						sawShape = string(f.Bytes)
					case 6:
						sawColor = string(f.Bytes)
					default:
						sawExtra = append(sawExtra, f.Num)
					}
					return nil
				}); err != nil {
					t.Fatalf("decode update req: %v", err)
				}
				agentBytes := encodeRichAgent(
					sawID, "uuid-upd-1", "uuid-upd-1",
					sawName, sawDesc, sawTitle, sawShape, sawColor, "temporal",
				)
				_, _ = w.Write(wire.AppendBytesField(nil, 1, agentBytes))
			default:
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
		}))
		defer srv.Close()

		client := newTestClient(srv)
		newTitle := "Staff Architect"
		updated, err := client.UpdateAgent(context.Background(), "OriginalName", UpdateAgentPatch{
			Title: &newTitle,
		})
		if err != nil {
			t.Fatalf("UpdateAgent: %v", err)
		}

		if sawID != "row-upd-1" {
			t.Fatalf("UpdateGrokBotAgent id = %q, want row-upd-1", sawID)
		}
		if sawName != "OriginalName" || sawDesc != "OriginalDesc" || sawTitle != "Staff Architect" {
			t.Fatalf("unexpected updated fields: name=%q desc=%q title=%q", sawName, sawDesc, sawTitle)
		}
		if sawShape != "hexagon" || sawColor != "#3366ff" {
			t.Fatalf("avatar fields not preserved: shape=%q color=%q", sawShape, sawColor)
		}
		if len(sawExtra) > 0 {
			t.Fatalf("unexpected extra wire fields in UpdateGrokBotAgentRequest: %v", sawExtra)
		}
		if updated.Title != "Staff Architect" || updated.AvatarShape != "hexagon" || updated.AvatarColor != "#3366ff" {
			t.Fatalf("unexpected returned agent: %+v", updated)
		}

		// Explicitly clearing description sends empty string (omits field 3) while keeping name/title/avatar.
		emptyDesc := ""
		if _, err := client.UpdateAgent(context.Background(), "uuid-upd-1", UpdateAgentPatch{Description: &emptyDesc}); err != nil {
			t.Fatalf("UpdateAgent clear desc: %v", err)
		}
		if sawDesc != "" || sawName != "OriginalName" || sawTitle != "OriginalTitle" || sawShape != "hexagon" || sawColor != "#3366ff" {
			t.Fatalf("unexpected fields when clearing description: name=%q desc=%q title=%q shape=%q color=%q", sawName, sawDesc, sawTitle, sawShape, sawColor)
		}
	})
}

func TestListAgentSessionsFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/ListGrokBotAgentSessions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		s := wire.AppendStringField(nil, 1, "agent-1")
		s = wire.AppendStringField(s, 2, "sess-main-1")
		s = wire.AppendUint64Field(s, 3, SessionKindMain)
		s = wire.AppendInt64Field(s, 4, 1700000001000)
		s = wire.AppendInt64Field(s, 5, 1700000002000)
		s = wire.AppendInt64Field(s, 6, 1700000003000)
		_, _ = w.Write(wire.AppendBytesField(nil, 1, s))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	sessions, err := client.ListAgentSessions(context.Background(), "agent-1")
	if err != nil {
		t.Fatalf("ListAgentSessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("len(sessions) = %d, want 1", len(sessions))
	}
	got := sessions[0]
	if got.SessionID != "sess-main-1" || got.Kind != "MAIN" || got.CreatedAtMs != 1700000001000 || got.UpdatedAtMs != 1700000002000 || got.LastActivityAtMs == nil || *got.LastActivityAtMs != 1700000003000 {
		t.Fatalf("unexpected session: %+v", got)
	}
}
