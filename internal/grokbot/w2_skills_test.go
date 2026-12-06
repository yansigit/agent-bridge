package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func TestW2UpdateGrokBotAgentSkill(t *testing.T) {
	wantReq := wire.AppendStringField(nil, 1, "agent-1")
	wantReq = wire.AppendOptionalStringField(wantReq, 2, "deploy")
	wantReq = wire.AppendOptionalStringField(wantReq, 3, "Ship things")
	wantReq = wire.AppendStringField(wantReq, 4, "# Deploy\nRun checks.")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/UpdateGrokBotAgentSkill" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}

			nested := wire.AppendStringField(nil, 1, "nested")
			nested = wire.AppendStringField(nested, 2, "nested desc")
			nested = wire.AppendStringField(nested, 3, "skills/nested/SKILL.md")
			nested = wire.AppendStringField(nested, 4, "https://example.test/nested")
			nested = wire.AppendBytesField(nested, 5, []byte("# nested"))
			nested = wire.AppendStringField(nested, 6, "linux")
			nested = wire.AppendStringField(nested, 6, "darwin")

			plugin := wire.AppendInt64Field(nil, 1, 11)
			plugin = wire.AppendStringField(plugin, 2, "slack")
			plugin = wire.AppendStringField(plugin, 3, "Slack")
			plugin = wire.AppendStringField(plugin, 4, "Slack plugin")
			plugin = wire.AppendStringField(plugin, 5, "https://example.test/logo.png")
			plugin = wire.AppendBoolField(plugin, 6, true)
			plugin = wire.AppendStringField(plugin, 7, "DEFAULT")
			plugin = wire.AppendStringField(plugin, 8, "SLACK_TOKEN")
			plugin = wire.AppendBoolField(plugin, 9, true)
			plugin = wire.AppendBytesField(plugin, 11, nested)
			plugin = wire.AppendStringField(plugin, 12, "slack-mcp")
			plugin = wire.AppendBoolField(plugin, 13, true)
			plugin = wire.AppendUint64Field(plugin, 14, 0)
			plugin = wire.AppendBoolField(plugin, 16, true)

			marketplace := wire.AppendInt64Field(nil, 1, 7)
			marketplace = wire.AppendStringField(marketplace, 2, "Store")
			marketplace = wire.AppendStringField(marketplace, 3, "Store desc")

			skill := wire.AppendStringField(nil, 1, "deploy")
			skill = wire.AppendStringField(skill, 2, "Ship things")
			skill = wire.AppendStringField(skill, 3, "skills/deploy/SKILL.md")
			skill = wire.AppendStringField(skill, 4, "https://example.test/deploy")
			skill = wire.AppendBytesField(skill, 5, []byte("# Deploy body"))
			skill = wire.AppendStringField(skill, 6, "linux")

			resp := wire.AppendBytesField(nil, 1, marketplace)
			resp = wire.AppendBytesField(resp, 2, plugin)
			resp = wire.AppendBytesField(resp, 3, skill)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		res, err := newTestClient(srv).UpdateAgentSkill(context.Background(), "agent-1", "deploy", "Ship things", "# Deploy\nRun checks.")
		if err != nil {
			t.Fatalf("UpdateAgentSkill: %v", err)
		}
		if res.Marketplace == nil || res.Marketplace.MarketplaceID != 7 || res.Marketplace.DisplayName != "Store" {
			t.Fatalf("unexpected marketplace: %+v", res.Marketplace)
		}
		if len(res.Plugins) != 1 {
			t.Fatalf("unexpected plugins: %+v", res.Plugins)
		}
		p := res.Plugins[0]
		if p.PluginID != 11 || p.Name != "slack" || !p.OwnedByMarketplace || !p.HasConfiguredVariables {
			t.Fatalf("unexpected plugin: %+v", p)
		}
		if len(p.Skills) != 1 || p.Skills[0].Name != "nested" || p.Skills[0].ContentBytes != len("# nested") {
			t.Fatalf("unexpected plugin skills: %+v", p.Skills)
		}
		if res.Skill == nil || res.Skill.Name != "deploy" || res.Skill.SourcePath != "skills/deploy/SKILL.md" {
			t.Fatalf("unexpected skill: %+v", res.Skill)
		}
		if res.Skill.SourceURL == nil || *res.Skill.SourceURL != "https://example.test/deploy" {
			t.Fatalf("unexpected skill source url: %+v", res.Skill.SourceURL)
		}
		if res.Skill.ContentBytes != len("# Deploy body") {
			t.Fatalf("unexpected skill content bytes: %d", res.Skill.ContentBytes)
		}
		if len(res.Skill.Environments) != 1 || res.Skill.Environments[0] != "linux" {
			t.Fatalf("unexpected skill environments: %+v", res.Skill.Environments)
		}
	})

	t.Run("absent_optional_description", func(t *testing.T) {
		want := wire.AppendStringField(nil, 1, "agent-1")
		want = wire.AppendOptionalStringField(want, 2, "deploy")
		want = wire.AppendStringField(want, 4, "# Deploy")

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, want) {
				t.Errorf("unexpected request bytes: got %x want %x", body, want)
			}
			skill := wire.AppendStringField(nil, 1, "deploy")
			_, _ = w.Write(wire.AppendBytesField(nil, 3, skill))
		}))
		defer srv.Close()

		res, err := newTestClient(srv).UpdateAgentSkill(context.Background(), "agent-1", "deploy", "", "# Deploy")
		if err != nil {
			t.Fatalf("UpdateAgentSkill: %v", err)
		}
		if res.Skill == nil || res.Skill.Name != "deploy" {
			t.Fatalf("unexpected skill: %+v", res.Skill)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).UpdateAgentSkill(context.Background(), "agent-1", "deploy", "", "# Deploy")
		assertRPCError(t, err, "UpdateGrokBotAgentSkill")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).UpdateAgentSkill(context.Background(), "agent-1", "deploy", "", "# Deploy")
		assertRPCError(t, err, "UpdateGrokBotAgentSkill")
	})
}

func TestW2PublishGrokBotUserSkillsSnapshot(t *testing.T) {
	wantReq := wire.AppendStringField(nil, 1, "deadbeef")

	t.Run("request_and_empty_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/PublishGrokBotUserSkillsSnapshot" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		if err := newTestClient(srv).PublishUserSkillsSnapshot(context.Background(), "deadbeef"); err != nil {
			t.Fatalf("PublishUserSkillsSnapshot: %v", err)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		err := newTestClient(srv).PublishUserSkillsSnapshot(context.Background(), "deadbeef")
		assertRPCError(t, err, "PublishGrokBotUserSkillsSnapshot")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		err := newTestClient(srv).PublishUserSkillsSnapshot(context.Background(), "deadbeef")
		assertRPCError(t, err, "PublishGrokBotUserSkillsSnapshot")
	})
}

func TestW2InvalidateGrokBotUserSkillsCache(t *testing.T) {
	t.Run("empty_request_and_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/InvalidateGrokBotUserSkillsCache" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if len(body) != 0 {
				t.Errorf("unexpected request bytes: got %x want empty", body)
			}
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		if err := newTestClient(srv).InvalidateUserSkillsCache(context.Background()); err != nil {
			t.Fatalf("InvalidateUserSkillsCache: %v", err)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		err := newTestClient(srv).InvalidateUserSkillsCache(context.Background())
		assertRPCError(t, err, "InvalidateGrokBotUserSkillsCache")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		err := newTestClient(srv).InvalidateUserSkillsCache(context.Background())
		assertRPCError(t, err, "InvalidateGrokBotUserSkillsCache")
	})
}

func TestW2SkillsValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()

	cases := []struct {
		name string
		call func() error
	}{
		{"update missing agent", func() error {
			_, err := c.UpdateAgentSkill(ctx, "", "deploy", "", "# Deploy")
			return err
		}},
		{"update missing name", func() error {
			_, err := c.UpdateAgentSkill(ctx, "agent-1", "", "", "# Deploy")
			return err
		}},
		{"update missing content", func() error {
			_, err := c.UpdateAgentSkill(ctx, "agent-1", "deploy", "", "")
			return err
		}},
		{"publish missing fingerprint", func() error {
			return c.PublishUserSkillsSnapshot(ctx, "")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatalf("expected validation error")
			}
			var re *connect.RPCError
			if errors.As(err, &re) {
				t.Fatalf("validation error must not be an RPCError: %v", err)
			}
		})
	}
}
