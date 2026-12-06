package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func fullSlackWorkspaceValues() map[string]any {
	return map[string]any{
		"slack_team_id":              "T123",
		"slack_team_name":            "Acme",
		"manager_auth_updated_at_ms": int64(1700000000000),
	}
}

func fullSlackInstallStateValues() map[string]any {
	return map[string]any{
		"status":                     int32(3),
		"slack_team_id":              "T123",
		"workspace_name":             "Acme Workspace",
		"workspaces":                 []any{fullSlackWorkspaceValues()},
		"needs_manifest_update":      true,
		"pending_reinstall_approval": true,
		"oauth_authorize_url":        "https://slack.com/oauth/authorize?code=OAUTH_CODE_SENTINEL",
		"approval_request_filed":     true,
	}
}

func fullSlackConnectValues() map[string]any {
	return map[string]any{
		"url":     "https://slack.com/connect?token=CONNECT_TOKEN_SENTINEL",
		"outcome": int32(1),
	}
}

func fullSlackInstallValues() map[string]any {
	return map[string]any{
		"outcome":                int32(4),
		"slack_team_id":          "T123",
		"workspace_name":         "Acme Workspace",
		"oauth_authorize_url":    "https://slack.com/oauth/authorize?code=INSTALL_CODE_SENTINEL",
		"workspaces":             []any{fullSlackWorkspaceValues()},
		"slack_error":            "workspace is required",
		"retry_after_seconds":    uint32(30),
		"approval_request_filed": true,
		"app_removed":            true,
	}
}

func fullSlackReinstallValues() map[string]any {
	return map[string]any{
		"outcome":                int32(3),
		"slack_team_id":          "T123",
		"workspace_name":         "Acme Workspace",
		"slack_error":            "recreate required",
		"retry_after_seconds":    uint32(45),
		"oauth_authorize_url":    "https://slack.com/oauth/authorize?code=REINSTALL_CODE_SENTINEL",
		"approval_request_filed": true,
	}
}

func fullSlackUninstallValues() map[string]any {
	return map[string]any{
		"outcome":             int32(1),
		"slack_team_id":       "T123",
		"slack_error":         "none",
		"retry_after_seconds": uint32(10),
	}
}

func testSlackRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
	t.Helper()

	t.Run(method+"/request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(fixture)
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s decoded response mismatch\n got: %#v\nwant: %#v", method, got, want)
		}
	})

	t.Run(method+"/truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run(method+"/http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestW3SlackSchemaRoundTrips(t *testing.T) {
	workspace := fullSlackWorkspaceValues()
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"GrokBotSlackWorkspace", schemaGrokBotSlackWorkspace, workspace},
		{"GetGrokBotSlackInstallStateRequest", schemaGetGrokBotSlackInstallStateRequest, map[string]any{"agent_id": "agent-1"}},
		{"GetGrokBotSlackInstallStateResponse", schemaGetGrokBotSlackInstallStateResponse, fullSlackInstallStateValues()},
		{"StartGrokBotSlackConnectRequest", schemaStartGrokBotSlackConnectRequest, map[string]any{"agent_id": "agent-1"}},
		{"StartGrokBotSlackConnectResponse", schemaStartGrokBotSlackConnectResponse, fullSlackConnectValues()},
		{"InstallGrokBotSlackAppRequest", schemaInstallGrokBotSlackAppRequest, map[string]any{
			"agent_id": "agent-1", "slack_team_id": "T123",
		}},
		{"InstallGrokBotSlackAppResponse", schemaInstallGrokBotSlackAppResponse, fullSlackInstallValues()},
		{"ReinstallGrokBotSlackAppRequest", schemaReinstallGrokBotSlackAppRequest, map[string]any{"agent_id": "agent-1"}},
		{"ReinstallGrokBotSlackAppResponse", schemaReinstallGrokBotSlackAppResponse, fullSlackReinstallValues()},
		{"UninstallGrokBotSlackAppRequest", schemaUninstallGrokBotSlackAppRequest, map[string]any{"agent_id": "agent-1"}},
		{"UninstallGrokBotSlackAppResponse", schemaUninstallGrokBotSlackAppResponse, fullSlackUninstallValues()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := tc.schema.Encode(tc.values)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			decoded, err := tc.schema.Decode(encoded)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if !reflect.DeepEqual(decoded, tc.values) {
				t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", decoded, tc.values)
			}
		})
	}
}

func TestW3SlackRPCs(t *testing.T) {
	agentReq := wire.AppendStringField(nil, 1, "agent-1")

	stateResp := fullSlackInstallStateValues()
	stateRespBytes, err := schemaGetGrokBotSlackInstallStateResponse.Encode(stateResp)
	if err != nil {
		t.Fatalf("encode install state response: %v", err)
	}
	testSlackRPC(t, "GetGrokBotSlackInstallState", agentReq, stateRespBytes, stateResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.GetSlackInstallState(ctx, "agent-1")
		})

	connectResp := fullSlackConnectValues()
	connectRespBytes, err := schemaStartGrokBotSlackConnectResponse.Encode(connectResp)
	if err != nil {
		t.Fatalf("encode connect response: %v", err)
	}
	testSlackRPC(t, "StartGrokBotSlackConnect", agentReq, connectRespBytes, connectResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.StartSlackConnect(ctx, "agent-1")
		})

	installReq := wire.AppendStringField(nil, 1, "agent-1")
	installReq = wire.AppendOptionalStringField(installReq, 2, "T123")
	installResp := fullSlackInstallValues()
	installRespBytes, err := schemaInstallGrokBotSlackAppResponse.Encode(installResp)
	if err != nil {
		t.Fatalf("encode install response: %v", err)
	}
	testSlackRPC(t, "InstallGrokBotSlackApp", installReq, installRespBytes, installResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.InstallSlackApp(ctx, Message{"agent_id": "agent-1", "slack_team_id": "T123"})
		})

	reinstallResp := fullSlackReinstallValues()
	reinstallRespBytes, err := schemaReinstallGrokBotSlackAppResponse.Encode(reinstallResp)
	if err != nil {
		t.Fatalf("encode reinstall response: %v", err)
	}
	testSlackRPC(t, "ReinstallGrokBotSlackApp", agentReq, reinstallRespBytes, reinstallResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ReinstallSlackApp(ctx, "agent-1")
		})

	uninstallResp := fullSlackUninstallValues()
	uninstallRespBytes, err := schemaUninstallGrokBotSlackAppResponse.Encode(uninstallResp)
	if err != nil {
		t.Fatalf("encode uninstall response: %v", err)
	}
	testSlackRPC(t, "UninstallGrokBotSlackApp", agentReq, uninstallRespBytes, uninstallResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.UninstallSlackApp(ctx, "agent-1")
		})
}

func TestW3SlackRequiredIDs(t *testing.T) {
	client := &Client{}
	cases := []struct {
		name string
		call func() error
	}{
		{"GetSlackInstallState", func() error {
			_, err := client.GetSlackInstallState(context.Background(), "  ")
			return err
		}},
		{"StartSlackConnect", func() error {
			_, err := client.StartSlackConnect(context.Background(), "")
			return err
		}},
		{"InstallSlackApp", func() error {
			_, err := client.InstallSlackApp(context.Background(), Message{})
			return err
		}},
		{"ReinstallSlackApp", func() error {
			_, err := client.ReinstallSlackApp(context.Background(), "")
			return err
		}},
		{"UninstallSlackApp", func() error {
			_, err := client.UninstallSlackApp(context.Background(), "")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatalf("%s = nil error, want plain error", tc.name)
			}
			var rpcErr *connect.RPCError
			if errors.As(err, &rpcErr) {
				t.Fatalf("%s error = %T, want plain error", tc.name, err)
			}
		})
	}
}
