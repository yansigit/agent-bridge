package grokbot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/wire"
)

func encodeStringMapEntry(k, v string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, k)
	b = wire.AppendStringField(b, 2, v)
	return b
}

func TestV5CodecsAndSecretExclusion(t *testing.T) {
	t.Run("AdminGetGrokBotAgentDefinition", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/AdminGetGrokBotAgentDefinition" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			var agentRef string
			var idOnly bool
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					agentRef = string(f.Bytes)
				case 2:
					idOnly = f.Varint != 0
				}
				return nil
			})
			if agentRef != "agent-1" || !idOnly {
				t.Fatalf("unexpected req: ref=%q idOnly=%v", agentRef, idOnly)
			}

			slack := wire.AppendBoolField(nil, 1, true)
			slack = wire.AppendStringField(slack, 2, "app-1")
			slack = wire.AppendStringField(slack, 5, "Acme")

			ident := wire.AppendStringField(nil, 1, "row-1")
			ident = wire.AppendStringField(ident, 2, "agent-1")
			ident = wire.AppendInt64Field(ident, 5, 42)
			ident = wire.AppendStringField(ident, 6, "helper")
			ident = wire.AppendStringField(ident, 13, "box")
			ident = wire.AppendStringField(ident, 14, "AGENT")
			ident = wire.AppendStringField(ident, 15, "TEAM")
			ident = wire.AppendInt64Field(ident, 16, 7)
			ident = wire.AppendBytesField(ident, 20, slack)

			sess := wire.AppendStringField(nil, 1, "sess-main")
			sess = wire.AppendStringField(sess, 2, "MAIN")
			sess = wire.AppendStringField(sess, 6, "box-key-1")

			member := wire.AppendStringField(nil, 1, "r-m")
			member = wire.AppendStringField(member, 2, "agent-2")
			member = wire.AppendStringField(member, 3, "beta")
			member = wire.AppendStringField(member, 4, "temporal")

			folder := wire.AppendStringField(nil, 1, "secret profile body")
			folder = wire.AppendBytesField(folder, 2, encodeStringMapEntry("2026-11-25", "log text"))
			ms := wire.AppendStringField(nil, 1, "agent")
			ms = wire.AppendStringField(ms, 2, "agent-1")
			ms = wire.AppendUint32Field(ms, 3, 3)
			ms = wire.AppendBytesField(ms, 6, folder)

			mcpSrv := wire.AppendStringField(nil, 1, "srv-1")
			mcpSrv = wire.AppendStringField(mcpSrv, 2, "github")
			mcpSrv = wire.AppendStringField(mcpSrv, 3, "http")
			mcpSrv = wire.AppendStringField(mcpSrv, 4, "agent")

			def := wire.AppendBytesField(nil, 1, sess)
			def = wire.AppendBytesField(def, 2, member)
			def = wire.AppendBytesField(def, 5, ms)
			def = wire.AppendBytesField(def, 9, mcpSrv)

			resp := wire.AppendBytesField(nil, 1, ident)
			resp = wire.AppendBytesField(resp, 2, def)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		c := newTestClient(srv)
		res, err := c.GetAgentDefinition(context.Background(), "agent-1", true)
		if err != nil {
			t.Fatalf("GetAgentDefinition: %v", err)
		}
		if res.Identity == nil || res.Identity.Name != "helper" || res.Identity.Visibility != "TEAM" || res.Identity.TeamID == nil || *res.Identity.TeamID != 7 {
			t.Fatalf("unexpected identity: %+v", res.Identity)
		}
		if res.Identity.Slack == nil || !res.Identity.Slack.Linked || res.Identity.Slack.WorkspaceName != "Acme" {
			t.Fatalf("unexpected slack: %+v", res.Identity.Slack)
		}
		if res.Definition == nil || len(res.Definition.Sessions) != 1 || res.Definition.Sessions[0].BoxKey != "box-key-1" {
			t.Fatalf("unexpected sessions: %+v", res.Definition)
		}
		if len(res.Definition.MemoryShards) != 1 || res.Definition.MemoryShards[0].ProfileBytes != len("secret profile body") || len(res.Definition.MemoryShards[0].LogKeys) != 1 {
			t.Fatalf("unexpected memory shards: %+v", res.Definition.MemoryShards)
		}
		if len(res.Definition.McpServers) != 1 || res.Definition.McpServers[0].Name != "github" {
			t.Fatalf("unexpected mcp servers: %+v", res.Definition.McpServers)
		}
	})

	t.Run("Secrets and Plugins drop value fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/ListGrokBotSecrets":
				sec := wire.AppendStringField(nil, 1, "API_KEY")
				sec = wire.AppendStringField(sec, 2, "Service API key")
				sec = wire.AppendInt64Field(sec, 3, 1700000000000)
				// Hypothetical unknown field 5 carrying a secret value must be dropped.
				sec = wire.AppendStringField(sec, 5, "SHOULD_NEVER_BE_DECODED")
				_, _ = w.Write(wire.AppendBytesField(nil, 1, sec))
			case "/" + ServiceGrokBot + "/GetGrokBotAgentPlugins":
				var includeMcp bool
				_ = wire.Decode(body, func(f wire.Field) error {
					if f.Num == 2 {
						includeMcp = f.Varint != 0
					}
					return nil
				})
				if includeMcp {
					t.Fatalf("expected include_mcp_config=false")
				}
				pl := wire.AppendInt64Field(nil, 1, 99)
				pl = wire.AppendStringField(pl, 2, "linear")
				pl = wire.AppendStringField(pl, 3, "Linear")
				pl = wire.AppendStringField(pl, 8, "LINEAR_TOKEN")
				pl = wire.AppendStringField(pl, 10, `{"env":{"TOKEN":"SECRET_MCP_TOKEN"}}`)
				pl = wire.AppendStringField(pl, 12, "linear-mcp")
				pl = wire.AppendUint64Field(pl, 14, ConnectorTypeTeam)
				pl = wire.AppendStringField(pl, 15, `{"LINEAR_TOKEN":"SECRET_PLUGIN_VALUE"}`)
				pl = wire.AppendBoolField(pl, 16, true)
				_, _ = w.Write(wire.AppendBytesField(nil, 2, pl))
			default:
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
		}))
		defer srv.Close()

		c := newTestClient(srv)
		secs, err := c.ListSecrets(context.Background(), "agent-1")
		if err != nil {
			t.Fatalf("ListSecrets: %v", err)
		}
		rawSec, _ := json.Marshal(secs)
		if strings.Contains(string(rawSec), "SHOULD_NEVER_BE_DECODED") || len(secs) != 1 || secs[0].Name != "API_KEY" {
			t.Fatalf("unexpected secrets output: %s", rawSec)
		}

		plugs, err := c.GetAgentPlugins(context.Background(), "agent-1")
		if err != nil {
			t.Fatalf("GetAgentPlugins: %v", err)
		}
		rawPlug, _ := json.Marshal(plugs)
		if strings.Contains(string(rawPlug), "SECRET_MCP_TOKEN") || strings.Contains(string(rawPlug), "SECRET_PLUGIN_VALUE") {
			t.Fatalf("plugin response leaked secret json: %s", rawPlug)
		}
		if len(plugs.Plugins) != 1 || plugs.Plugins[0].ConnectorType != "TEAM" || !plugs.Plugins[0].HasConfiguredVariables {
			t.Fatalf("unexpected plugin: %+v", plugs.Plugins)
		}
	})

	t.Run("PutSandBoxStoreObject presigns and PUTs with headers without leaking auth", func(t *testing.T) {
		payload := []byte("hello cloud sandbox\n")
		expectedSum := sha256.Sum256(payload)
		expectedHex := hex.EncodeToString(expectedSum[:])

		var putCalled bool
		var gotPutBody []byte
		var gotPutHeader, gotAuthHeader string

		putSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut {
				t.Fatalf("expected PUT, got %s", r.Method)
			}
			putCalled = true
			gotPutHeader = r.Header.Get("X-Upload-Meta")
			gotAuthHeader = r.Header.Get("Authorization")
			gotPutBody, _ = io.ReadAll(r.Body)
			w.Header().Set("ETag", `"etag-42"`)
			w.WriteHeader(http.StatusOK)
		}))
		defer putSrv.Close()

		rpcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/PresignSandBoxStoreWrites" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			var gotPath, gotSHA string
			var gotSize int64
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 && f.WireType == wire.TypeBytes {
					_ = wire.Decode(f.Bytes, func(ff wire.Field) error {
						switch ff.Num {
						case 1:
							gotPath = string(ff.Bytes)
						case 2:
							gotSHA = string(ff.Bytes)
						case 3:
							gotSize = int64(ff.Varint)
						}
						return nil
					})
				}
				return nil
			})
			if gotPath != "work/note.txt" || gotSHA != expectedHex || gotSize != int64(len(payload)) {
				t.Fatalf("unexpected presign write file: path=%q sha=%q size=%d", gotPath, gotSHA, gotSize)
			}

			inst := wire.AppendStringField(nil, 1, "work/note.txt")
			inst = wire.AppendStringField(inst, 2, putSrv.URL+"/upload")
			inst = wire.AppendBytesField(inst, 3, encodeStringMapEntry("X-Upload-Meta", "ok"))
			_, _ = w.Write(wire.AppendBytesField(nil, 1, inst))
		}))
		defer rpcSrv.Close()

		c := newTestClient(rpcSrv)
		res, err := c.PutSandBoxStoreObject(context.Background(), "/work/note.txt", payload, "", false)
		if err != nil {
			t.Fatalf("PutSandBoxStoreObject: %v", err)
		}
		if !putCalled || string(gotPutBody) != string(payload) || gotPutHeader != "ok" {
			t.Fatalf("unexpected PUT state: called=%v header=%q body=%q", putCalled, gotPutHeader, gotPutBody)
		}
		if gotAuthHeader != "" {
			t.Fatalf("Authorization header leaked to presigned URL: %q", gotAuthHeader)
		}
		if res.ETag != `"etag-42"` || res.SHA256 != expectedHex || res.StatusCode != 200 {
			t.Fatalf("unexpected PutResult: %+v", res)
		}
	})
}
