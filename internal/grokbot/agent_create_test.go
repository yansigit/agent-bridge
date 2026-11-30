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

func TestCreateTemporalAgent(t *testing.T) {
	t.Run("omits purpose on the wire and encodes required fields", func(t *testing.T) {
		var gotLegacyID, gotName, gotDesc, gotAgentID string
		var gotHarness uint64
		var extraFields []uint32

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/CreateGrokBotTemporalAgent" {
				t.Fatalf("unexpected RPC path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if err := wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotLegacyID = string(f.Bytes)
				case 2:
					gotName = string(f.Bytes)
				case 3:
					gotDesc = string(f.Bytes)
				case 8:
					gotAgentID = string(f.Bytes)
				case 9:
					gotHarness = f.Varint
				default:
					extraFields = append(extraFields, f.Num)
				}
				return nil
			}); err != nil {
				t.Fatalf("decode request: %v", err)
			}

			agentBytes := wire.AppendStringField(nil, 1, "row-123")
			agentBytes = wire.AppendStringField(agentBytes, 2, gotLegacyID)
			agentBytes = wire.AppendStringField(agentBytes, 3, gotName)
			agentBytes = wire.AppendStringField(agentBytes, 4, gotDesc)
			agentBytes = wire.AppendStringField(agentBytes, 12, gotAgentID)
			agentBytes = wire.AppendStringField(agentBytes, 13, "temporal")
			agentBytes = wire.AppendUint64Field(agentBytes, 19, AgentKindAgent)

			resp := wire.AppendBytesField(nil, 1, agentBytes)
			resp = wire.AppendUint64Field(resp, 2, HarnessKindTemporal)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		client := newTestClient(srv)
		agent, err := client.CreateTemporalAgent(context.Background(), "Career Designer", "")
		if err != nil {
			t.Fatalf("CreateTemporalAgent: %v", err)
		}

		if gotName != "Career Designer" {
			t.Fatalf("gotName = %q, want Career Designer", gotName)
		}
		if gotDesc != "" {
			t.Fatalf("gotDesc = %q, want empty string", gotDesc)
		}
		if gotAgentID == "" || gotLegacyID != gotAgentID {
			t.Fatalf("expected matching generated UUIDs: agent_id=%q legacy_agent_id=%q", gotAgentID, gotLegacyID)
		}
		if gotHarness != HarnessKindTemporal {
			t.Fatalf("gotHarness = %d, want %d", gotHarness, HarnessKindTemporal)
		}
		if len(extraFields) > 0 {
			t.Fatalf("expected purpose (12) and optional/empty fields unset on wire, but saw fields: %v", extraFields)
		}

		if agent.ID != "row-123" || agent.AgentID != gotAgentID || agent.Name != "Career Designer" || agent.Harness != "temporal" {
			t.Fatalf("unexpected returned agent: %+v", agent)
		}
	})

	t.Run("sends non-empty description and still omits purpose field 12", func(t *testing.T) {
		var gotLegacyID, gotName, gotDesc, gotAgentID string
		var gotHarness uint64
		var sawPurpose bool

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if err := wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotLegacyID = string(f.Bytes)
				case 2:
					gotName = string(f.Bytes)
				case 3:
					gotDesc = string(f.Bytes)
				case 8:
					gotAgentID = string(f.Bytes)
				case 9:
					gotHarness = f.Varint
				case 12:
					sawPurpose = true
				}
				return nil
			}); err != nil {
				t.Fatalf("decode request: %v", err)
			}

			agentBytes := wire.AppendStringField(nil, 1, "row-456")
			agentBytes = wire.AppendStringField(agentBytes, 3, gotName)
			agentBytes = wire.AppendStringField(agentBytes, 12, gotAgentID)
			resp := wire.AppendBytesField(nil, 1, agentBytes)
			resp = wire.AppendUint64Field(resp, 2, HarnessKindTemporal)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		client := newTestClient(srv)
		_, err := client.CreateTemporalAgent(context.Background(), "Career Designer", "Helps with resumes")
		if err != nil {
			t.Fatalf("CreateTemporalAgent: %v", err)
		}
		if gotDesc != "Helps with resumes" {
			t.Fatalf("gotDesc = %q, want %q", gotDesc, "Helps with resumes")
		}
		if gotAgentID == "" || gotLegacyID != gotAgentID {
			t.Fatalf("expected matching UUIDs: agent_id=%q legacy_agent_id=%q", gotAgentID, gotLegacyID)
		}
		if gotHarness != HarnessKindTemporal {
			t.Fatalf("gotHarness = %d, want %d", gotHarness, HarnessKindTemporal)
		}
		if sawPurpose {
			t.Fatalf("expected purpose field 12 omitted on CreateTemporalAgent wire request")
		}
	})

	t.Run("MarshalProto encodes title, avatar_shape, avatar_color, and optional purpose", func(t *testing.T) {
		purpose := "probe purpose"
		req := CreateAgentRequest{
			LegacyAgentID: "uuid-1",
			Name:          "Test",
			Description:   "Desc",
			Title:         "Advisor",
			AvatarShape:   "circle",
			AvatarColor:   "blue",
			AgentID:       "uuid-1",
			Harness:       HarnessKindTemporal,
			Purpose:       &purpose,
		}
		got := make(map[uint32]wire.Field)
		if err := wire.Decode(req.MarshalProto(), func(f wire.Field) error {
			got[f.Num] = f
			return nil
		}); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if string(got[1].Bytes) != "uuid-1" || string(got[8].Bytes) != "uuid-1" {
			t.Fatalf("expected matching id fields 1 and 8, got %q and %q", got[1].Bytes, got[8].Bytes)
		}
		if string(got[2].Bytes) != "Test" || string(got[3].Bytes) != "Desc" {
			t.Fatalf("unexpected name/desc: %q / %q", got[2].Bytes, got[3].Bytes)
		}
		if string(got[4].Bytes) != "Advisor" || string(got[5].Bytes) != "circle" || string(got[6].Bytes) != "blue" {
			t.Fatalf("unexpected title/avatar fields: %q %q %q", got[4].Bytes, got[5].Bytes, got[6].Bytes)
		}
		if got[9].Varint != 2 {
			t.Fatalf("harness field 9 = %d, want 2 (GROK_BOT_AGENT_HARNESS_KIND_TEMPORAL)", got[9].Varint)
		}
		if string(got[12].Bytes) != "probe purpose" {
			t.Fatalf("purpose field 12 = %q, want %q", got[12].Bytes, "probe purpose")
		}
	})

	t.Run("server error surfaces cleanly", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"temporal creation failed"}`))
		}))
		defer srv.Close()

		client := newTestClient(srv)
		_, err := client.CreateTemporalAgent(context.Background(), "Career Designer", "")
		if err == nil || !strings.Contains(err.Error(), "temporal creation failed") {
			t.Fatalf("expected server error message, got %v", err)
		}
	})
}
