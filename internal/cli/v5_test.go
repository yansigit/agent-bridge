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

func encodeMapEntry(k, v string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, k)
	b = wire.AppendStringField(b, 2, v)
	return b
}

func TestCLIAdminCommands(t *testing.T) {
	var addedSkillName, addedSkillContent, removedSkillName string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			a1 := encodeTestAgent("id-1", "agent-1", "alpha")
			a2 := encodeTestAgent("id-2", "agent-2", "beta")
			resp := wire.AppendBytesField(nil, 1, a1)
			resp = wire.AppendBytesField(resp, 1, a2)
			_, _ = w.Write(resp)

		case "/" + grokbot.ServiceGrokBot + "/AdminGetGrokBotAgentDefinition":
			ident := wire.AppendStringField(nil, 1, "id-1")
			ident = wire.AppendStringField(ident, 2, "agent-1")
			ident = wire.AppendStringField(ident, 6, "alpha")
			ident = wire.AppendStringField(ident, 13, "box")
			ident = wire.AppendStringField(ident, 14, "AGENT")
			ident = wire.AppendStringField(ident, 15, "OWNER")

			sess := wire.AppendStringField(nil, 1, "sess-main")
			sess = wire.AppendStringField(sess, 2, "MAIN")
			def := wire.AppendBytesField(nil, 1, sess)

			resp := wire.AppendBytesField(nil, 1, ident)
			resp = wire.AppendBytesField(resp, 2, def)
			_, _ = w.Write(resp)

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentTodos":
			t1 := wire.AppendStringField(nil, 1, "todo-1")
			t1 = wire.AppendStringField(t1, 2, "Check logs")
			t1 = wire.AppendUint64Field(t1, 3, grokbot.TodoStatusInProgress)
			t2 := wire.AppendStringField(nil, 1, "todo-2")
			t2 = wire.AppendStringField(t2, 2, "Ship report")
			t2 = wire.AppendUint64Field(t2, 3, grokbot.TodoStatusCompleted)
			resp := wire.AppendBytesField(nil, 1, t1)
			resp = wire.AppendBytesField(resp, 1, t2)
			_, _ = w.Write(resp)

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentAutomations":
			a := wire.AppendStringField(nil, 1, "auto-1")
			a = wire.AppendStringField(a, 2, `{"name":"daily-sync","cron":"0 9 * * *","enabled":true}`)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, a))

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAccountAutomations":
			a := wire.AppendStringField(nil, 1, "auto-2")
			a = wire.AppendStringField(a, 2, `{"name":"weekly-digest","enabled":false}`)
			grp := wire.AppendStringField(nil, 1, "agent-2")
			grp = wire.AppendBytesField(grp, 2, a)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, grp))

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSkills":
			sk := wire.AppendStringField(nil, 1, "sk-1")
			sk = wire.AppendStringField(sk, 2, "triage")
			sk = wire.AppendStringField(sk, 3, "Triage issues")
			sk = wire.AppendStringField(sk, 4, "# Triage\nCheck labels.")
			sk = wire.AppendStringField(sk, 5, "agent")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, sk))

		case "/" + grokbot.ServiceGrokBot + "/AddGrokBotAgentSkill":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 2:
					addedSkillName = string(f.Bytes)
				case 4:
					addedSkillContent = string(f.Bytes)
				}
				return nil
			})
			sk := wire.AppendStringField(nil, 1, addedSkillName)
			sk = wire.AppendStringField(sk, 3, "skills/"+addedSkillName+"/SKILL.md")
			_, _ = w.Write(wire.AppendBytesField(nil, 3, sk))

		case "/" + grokbot.ServiceGrokBot + "/RemoveGrokBotAgentSkill":
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 2 {
					removedSkillName = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(nil)

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotSecrets":
			sec := wire.AppendStringField(nil, 1, "GITHUB_PAT")
			sec = wire.AppendStringField(sec, 2, "Repo read token")
			sec = wire.AppendInt64Field(sec, 4, 1700000000000)
			// Secret value in unexpected field 9 must never be decoded or printed.
			sec = wire.AppendStringField(sec, 9, "ghp_DO_NOT_LEAK_SECRET")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, sec))

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotMemoryShards":
			f1 := wire.AppendStringField(nil, 1, "PRIVATE_PROFILE_CONTENT_1")
			f1 = wire.AppendBytesField(f1, 2, encodeMapEntry("2026-11-26", "PRIVATE_LOG_CONTENT_1"))
			s1 := wire.AppendStringField(nil, 1, "agent-1")
			s1 = wire.AppendUint64Field(s1, 2, grokbot.HarnessKindBox)
			s1 = wire.AppendBytesField(s1, 3, f1)
			s1 = wire.AppendUint32Field(s1, 4, 4)

			s2 := wire.AppendStringField(nil, 1, "agent-2")
			s2 = wire.AppendUint64Field(s2, 2, grokbot.HarnessKindTemporal)
			s2 = wire.AppendUint32Field(s2, 4, 1)

			resp := wire.AppendBytesField(nil, 1, s1)
			resp = wire.AppendBytesField(resp, 1, s2)
			_, _ = w.Write(resp)

		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotAgentPlugins":
			pl := wire.AppendInt64Field(nil, 1, 7)
			pl = wire.AppendStringField(pl, 2, "slack")
			pl = wire.AppendStringField(pl, 3, "Slack")
			pl = wire.AppendStringField(pl, 7, "DEFAULT")
			pl = wire.AppendStringField(pl, 8, "SLACK_BOT_TOKEN")
			pl = wire.AppendStringField(pl, 15, `{"SLACK_BOT_TOKEN":"xoxb-NEVER-PRINT"}`)
			pl = wire.AppendBoolField(pl, 16, true)
			_, _ = w.Write(wire.AppendBytesField(nil, 2, pl))

		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotRuntimeCapabilities":
			caps := wire.AppendBoolField(nil, 1, true)
			caps = wire.AppendBoolField(caps, 3, true)
			caps = wire.AppendBoolField(caps, 5, true)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, caps))

		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotUserRuntimeSettings":
			pinned := wire.AppendStringField(nil, 1, "agent-1")
			sec := wire.AppendStringField(nil, 1, "sec-1")
			sec = wire.AppendStringField(sec, 2, "Core")
			sec = wire.AppendStringField(sec, 3, "agent-1")
			secs := wire.AppendBytesField(nil, 1, sec)
			st := wire.AppendInt64Field(nil, 5, 1700000000000)
			st = wire.AppendBytesField(st, 6, pinned)
			st = wire.AppendBytesField(st, 7, secs)
			st = wire.AppendOptionalBoolField(st, 8, true)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, st))

		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotTemplates":
			tpl := wire.AppendStringField(nil, 1, "tpl-share-1")
			tpl = wire.AppendStringField(tpl, 2, "On-call Triager")
			tpl = wire.AppendStringField(tpl, 12, "Handles pager alerts")
			_, _ = w.Write(wire.AppendBytesField(nil, 1, tpl))

		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// 1. admin definition (positional bot + --json)
	if code := Run(ctx, []string{"admin", "definition", "alpha"}, opts); code != 0 {
		t.Fatalf("admin definition exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "name: alpha") || !strings.Contains(out.String(), "visibility: OWNER") || !strings.Contains(out.String(), "sess-main") {
		t.Fatalf("unexpected definition output:\n%s", out.String())
	}

	// 2. admin todos (--bot flag)
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "todos", "--bot", "alpha", "--json"}, opts); code != 0 {
		t.Fatalf("admin todos exited %d: %s", code, errBuf.String())
	}
	var todos []grokbot.TodoItem
	if err := json.Unmarshal(out.Bytes(), &todos); err != nil || len(todos) != 2 || todos[0].Status != "IN_PROGRESS" {
		t.Fatalf("unexpected todos json: err=%v out=%s", err, out.String())
	}

	// 3. admin automations (bot + --account)
	out.Reset()
	if code := Run(ctx, []string{"admin", "automations", "alpha"}, opts); code != 0 {
		t.Fatalf("admin automations exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "auto-1") || !strings.Contains(out.String(), "daily-sync") {
		t.Fatalf("unexpected agent automations:\n%s", out.String())
	}
	out.Reset()
	if code := Run(ctx, []string{"admin", "automations", "--account", "--json"}, opts); code != 0 {
		t.Fatalf("admin automations --account exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "auto-2") || !strings.Contains(out.String(), "weekly-digest") {
		t.Fatalf("unexpected account automations json:\n%s", out.String())
	}

	// 4. admin skills (list, add, remove)
	out.Reset()
	if code := Run(ctx, []string{"admin", "skills", "alpha"}, opts); code != 0 {
		t.Fatalf("admin skills exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "triage") {
		t.Fatalf("unexpected skills list:\n%s", out.String())
	}
	out.Reset()
	if code := Run(ctx, []string{"admin", "skills", "add", "alpha", "deploy", "--content", "# Deploy\nRun checks."}, opts); code != 0 {
		t.Fatalf("admin skills add exited %d: %s", code, errBuf.String())
	}
	if addedSkillName != "deploy" || !strings.Contains(addedSkillContent, "Run checks.") {
		t.Fatalf("unexpected add skill payload: name=%q content=%q", addedSkillName, addedSkillContent)
	}
	out.Reset()
	if code := Run(ctx, []string{"admin", "skills", "remove", "--bot", "alpha", "deploy"}, opts); code != 0 {
		t.Fatalf("admin skills remove exited %d: %s", code, errBuf.String())
	}
	if removedSkillName != "deploy" {
		t.Fatalf("unexpected remove skill name: %q", removedSkillName)
	}

	// 5. admin secrets (works with or without bot; never leaks secret value)
	out.Reset()
	if code := Run(ctx, []string{"admin", "secrets", "--json"}, opts); code != 0 {
		t.Fatalf("admin secrets exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "ghp_DO_NOT_LEAK_SECRET") || !strings.Contains(out.String(), "GITHUB_PAT") {
		t.Fatalf("unexpected secrets json:\n%s", out.String())
	}

	// 6. admin memory (filters to bot, metadata only)
	out.Reset()
	if code := Run(ctx, []string{"admin", "memory", "alpha", "--json"}, opts); code != 0 {
		t.Fatalf("admin memory exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "PRIVATE_PROFILE_CONTENT_1") || strings.Contains(out.String(), "PRIVATE_LOG_CONTENT_1") {
		t.Fatalf("memory command leaked shard content:\n%s", out.String())
	}
	var shards []grokbot.MemoryShardMetadata
	if err := json.Unmarshal(out.Bytes(), &shards); err != nil || len(shards) != 1 || shards[0].AgentID != "agent-1" || shards[0].LogCount != 1 {
		t.Fatalf("unexpected memory json: err=%v out=%s", err, out.String())
	}

	// 7. admin plugins (read-only, excludes variables_json)
	out.Reset()
	if code := Run(ctx, []string{"admin", "plugins", "alpha", "--json"}, opts); code != 0 {
		t.Fatalf("admin plugins exited %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "xoxb-NEVER-PRINT") || !strings.Contains(out.String(), "SLACK_BOT_TOKEN") {
		t.Fatalf("unexpected plugins json:\n%s", out.String())
	}

	// 8. admin capabilities
	out.Reset()
	if code := Run(ctx, []string{"admin", "capabilities", "--json"}, opts); code != 0 {
		t.Fatalf("admin capabilities exited %d: %s", code, errBuf.String())
	}
	var capRep CapabilitiesReport
	if err := json.Unmarshal(out.Bytes(), &capRep); err != nil || !capRep.Capabilities.ServerRoomsEnabled || len(capRep.Settings.PinnedAgentIDs) != 1 {
		t.Fatalf("unexpected capabilities json: err=%v out=%s", err, out.String())
	}

	// 9. admin templates
	out.Reset()
	if code := Run(ctx, []string{"admin", "templates"}, opts); code != 0 {
		t.Fatalf("admin templates exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "tpl-share-1") || !strings.Contains(out.String(), "On-call Triager") {
		t.Fatalf("unexpected templates output:\n%s", out.String())
	}
}

func TestCLIStoreCommands(t *testing.T) {
	var uploadedBytes []byte
	var uploadedHeader string

	uploadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Fatalf("expected PUT, got %s", r.Method)
		}
		uploadedHeader = r.Header.Get("Content-Type")
		uploadedBytes, _ = io.ReadAll(r.Body)
		w.Header().Set("ETag", `"put-etag-1"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer uploadSrv.Close()

	rpcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			a1 := encodeTestAgent("id-1", "agent-box", "boxbot")
			a2 := wire.AppendStringField(nil, 1, "id-2")
			a2 = wire.AppendStringField(a2, 3, "tempbot")
			a2 = wire.AppendStringField(a2, 12, "agent-temp")
			a2 = wire.AppendStringField(a2, 13, "temporal")
			resp := wire.AppendBytesField(nil, 1, a1)
			resp = wire.AppendBytesField(resp, 1, a2)
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-box", "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/ListSandBoxStoreObjects":
			var cursor string
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 2 {
					cursor = string(f.Bytes)
				}
				return nil
			})
			if cursor == "" {
				e1 := wire.AppendStringField(nil, 1, "notes/a.txt")
				e1 = wire.AppendInt64Field(e1, 3, 12)
				resp := wire.AppendBytesField(nil, 1, e1)
				resp = wire.AppendStringField(resp, 2, "c2")
				resp = wire.AppendBoolField(resp, 3, true)
				_, _ = w.Write(resp)
				return
			}
			e2 := wire.AppendStringField(nil, 1, "notes/b.txt")
			e2 = wire.AppendInt64Field(e2, 3, 34)
			_, _ = w.Write(wire.AppendBytesField(nil, 1, e2))
		case "/" + grokbot.ServiceGrokBot + "/PresignSandBoxStoreWrites":
			inst := wire.AppendStringField(nil, 1, "remote/hello.txt")
			inst = wire.AppendStringField(inst, 2, uploadSrv.URL+"/put")
			inst = wire.AppendBytesField(inst, 3, encodeMapEntry("Content-Type", "text/plain"))
			_, _ = w.Write(wire.AppendBytesField(nil, 1, inst))
		default:
			t.Fatalf("unexpected RPC path: %s", r.URL.Path)
		}
	}))
	defer rpcSrv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(rpcSrv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// 1. store list paginates and prints paths + sizes
	if code := Run(ctx, []string{"store", "list", "boxbot"}, opts); code != 0 {
		t.Fatalf("store list exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "notes/a.txt") || !strings.Contains(out.String(), "notes/b.txt") || !strings.Contains(out.String(), "34") {
		t.Fatalf("unexpected store list output:\n%s", out.String())
	}

	// 2. store list rejects temporal bots
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "list", "tempbot"}, opts); code != 1 {
		t.Fatalf("store list temporal exited %d, want 1", code)
	}

	// 3. store put reads local file, presigns, and PUTs bytes
	localFile := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(localFile, []byte("hello remote"), 0o600); err != nil {
		t.Fatalf("write localFile: %v", err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"store", "put", "boxbot", localFile, "remote/hello.txt", "--json"}, opts); code != 0 {
		t.Fatalf("store put exited %d: %s", code, errBuf.String())
	}
	if string(uploadedBytes) != "hello remote" || uploadedHeader != "text/plain" {
		t.Fatalf("unexpected uploaded body/header: %q / %q", uploadedBytes, uploadedHeader)
	}
	var putRep StorePutReport
	if err := json.Unmarshal(out.Bytes(), &putRep); err != nil || putRep.RelPath != "remote/hello.txt" || putRep.SizeBytes != 12 || putRep.ETag != `"put-etag-1"` {
		t.Fatalf("unexpected store put json: err=%v out=%s", err, out.String())
	}
}
