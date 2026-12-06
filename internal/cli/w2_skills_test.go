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

func TestCLIW2SkillsCommands(t *testing.T) {
	var failMethod string
	var gotUpdate struct {
		agentID     string
		name        string
		description string
		content     string
	}
	var gotPublish string
	var invalidateCalled bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))

		case "/" + grokbot.ServiceGrokBot + "/UpdateGrokBotAgentSkill":
			gotUpdate = struct {
				agentID     string
				name        string
				description string
				content     string
			}{}
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotUpdate.agentID = string(f.Bytes)
				case 2:
					gotUpdate.name = string(f.Bytes)
				case 3:
					gotUpdate.description = string(f.Bytes)
				case 4:
					gotUpdate.content = string(f.Bytes)
				}
				return nil
			})
			skill := wire.AppendStringField(nil, 1, "deploy")
			skill = wire.AppendStringField(skill, 3, "skills/deploy/SKILL.md")
			_, _ = w.Write(wire.AppendBytesField(nil, 3, skill))

		case "/" + grokbot.ServiceGrokBot + "/PublishGrokBotUserSkillsSnapshot":
			gotPublish = ""
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					gotPublish = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(nil)

		case "/" + grokbot.ServiceGrokBot + "/InvalidateGrokBotUserSkillsCache":
			invalidateCalled = true
			if len(body) != 0 {
				t.Errorf("unexpected invalidate request bytes: %x", body)
			}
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

	dir := t.TempDir()
	contentPath := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(contentPath, []byte("SECRET_SKILL_BODY"), 0o600); err != nil {
		t.Fatalf("write skill file: %v", err)
	}

	// 1. update with inline content, human output.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "skills", "update", "alpha", "--name", "deploy", "--description", "Ship things", "--content", "INLINE_SKILL_BODY"}, opts); code != 0 {
		t.Fatalf("admin skills update exited %d: %s", code, errBuf.String())
	}
	if gotUpdate.agentID != "agent-1" || gotUpdate.name != "deploy" || gotUpdate.description != "Ship things" || gotUpdate.content != "INLINE_SKILL_BODY" {
		t.Fatalf("unexpected update request: %+v", gotUpdate)
	}
	if !strings.Contains(out.String(), "updated skill deploy") || !strings.Contains(out.String(), "skills/deploy/SKILL.md") {
		t.Fatalf("unexpected update output:\n%s", out.String())
	}
	if strings.Contains(out.String(), "INLINE_SKILL_BODY") || strings.Contains(errBuf.String(), "INLINE_SKILL_BODY") {
		t.Fatalf("skill content leaked: out=%q err=%q", out.String(), errBuf.String())
	}

	// 2. update with --content-file and --json.
	out.Reset()
	errBuf.Reset()
	gotUpdate = struct {
		agentID     string
		name        string
		description string
		content     string
	}{}
	if code := Run(ctx, []string{"admin", "skills", "update", "--bot", "alpha", "--name", "deploy", "--content-file", contentPath, "--json"}, opts); code != 0 {
		t.Fatalf("admin skills update --json exited %d: %s", code, errBuf.String())
	}
	if gotUpdate.agentID != "agent-1" || gotUpdate.name != "deploy" || gotUpdate.description != "" || gotUpdate.content != "SECRET_SKILL_BODY" {
		t.Fatalf("unexpected update request: %+v", gotUpdate)
	}
	var res grokbot.AgentPluginsResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.Skill == nil || res.Skill.Name != "deploy" {
		t.Fatalf("unexpected update json: err=%v out=%s", err, out.String())
	}
	if strings.Contains(out.String(), "SECRET_SKILL_BODY") || strings.Contains(errBuf.String(), "SECRET_SKILL_BODY") {
		t.Fatalf("skill content leaked: out=%q err=%q", out.String(), errBuf.String())
	}

	// 3. publish snapshot, human and JSON.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "skills", "publish-snapshot", "--fingerprint", "deadbeef"}, opts); code != 0 {
		t.Fatalf("admin skills publish-snapshot exited %d: %s", code, errBuf.String())
	}
	if gotPublish != "deadbeef" {
		t.Fatalf("unexpected publish fingerprint: %q", gotPublish)
	}
	if !strings.Contains(out.String(), "published skills snapshot") {
		t.Fatalf("unexpected publish output:\n%s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "skills", "publish-snapshot", "--fingerprint", "cafebabe", "--json"}, opts); code != 0 {
		t.Fatalf("admin skills publish-snapshot --json exited %d: %s", code, errBuf.String())
	}
	if gotPublish != "cafebabe" {
		t.Fatalf("unexpected publish fingerprint: %q", gotPublish)
	}
	var pub SkillsSnapshotReport
	if err := json.Unmarshal(out.Bytes(), &pub); err != nil || !pub.Published || pub.Fingerprint != "cafebabe" {
		t.Fatalf("unexpected publish json: err=%v out=%s", err, out.String())
	}

	// 4. invalidate cache, human and JSON.
	out.Reset()
	errBuf.Reset()
	invalidateCalled = false
	if code := Run(ctx, []string{"admin", "skills", "invalidate-cache"}, opts); code != 0 {
		t.Fatalf("admin skills invalidate-cache exited %d: %s", code, errBuf.String())
	}
	if !invalidateCalled {
		t.Fatalf("invalidate RPC was not called")
	}
	if !strings.Contains(out.String(), "invalidated user skills cache") {
		t.Fatalf("unexpected invalidate output:\n%s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "skills", "invalidate-cache", "--json"}, opts); code != 0 {
		t.Fatalf("admin skills invalidate-cache --json exited %d: %s", code, errBuf.String())
	}
	var inv SkillsCacheReport
	if err := json.Unmarshal(out.Bytes(), &inv); err != nil || !inv.Invalidated {
		t.Fatalf("unexpected invalidate json: err=%v out=%s", err, out.String())
	}

	// 5. usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "skills", "update", "--name", "deploy", "--content", "x"}, opts); code != 2 {
		t.Fatalf("update missing bot exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "skills", "update", "alpha", "--content", "x"}, opts); code != 2 {
		t.Fatalf("update missing name exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "skills", "update", "alpha", "--name", "deploy"}, opts); code != 2 {
		t.Fatalf("update missing content exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "skills", "update", "alpha", "--name", "deploy", "--content", "x", "--content-file", contentPath}, opts); code != 2 {
		t.Fatalf("update both content sources exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "skills", "publish-snapshot"}, opts); code != 2 {
		t.Fatalf("publish missing fingerprint exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"admin", "skills", "invalidate-cache", "extra"}, opts); code != 2 {
		t.Fatalf("invalidate extra args exited %d, want 2", code)
	}

	// 6. RPC errors exit 1 with the RPC name and never leak content.
	out.Reset()
	errBuf.Reset()
	failMethod = "UpdateGrokBotAgentSkill"
	if code := Run(ctx, []string{"admin", "skills", "update", "alpha", "--name", "deploy", "--content-file", contentPath}, opts); code != 1 {
		t.Fatalf("update rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/UpdateGrokBotAgentSkill") {
		t.Fatalf("update rpc name missing from stderr:\n%s", errBuf.String())
	}
	if strings.Contains(out.String(), "SECRET_SKILL_BODY") || strings.Contains(errBuf.String(), "SECRET_SKILL_BODY") {
		t.Fatalf("skill content leaked on rpc failure: out=%q err=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	failMethod = "PublishGrokBotUserSkillsSnapshot"
	if code := Run(ctx, []string{"admin", "skills", "publish-snapshot", "--fingerprint", "deadbeef"}, opts); code != 1 {
		t.Fatalf("publish rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/PublishGrokBotUserSkillsSnapshot") {
		t.Fatalf("publish rpc name missing from stderr:\n%s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	failMethod = "InvalidateGrokBotUserSkillsCache"
	if code := Run(ctx, []string{"admin", "skills", "invalidate-cache"}, opts); code != 1 {
		t.Fatalf("invalidate rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/InvalidateGrokBotUserSkillsCache") {
		t.Fatalf("invalidate rpc name missing from stderr:\n%s", errBuf.String())
	}
	failMethod = ""
}
