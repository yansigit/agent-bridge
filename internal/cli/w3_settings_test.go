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

const cliSettingsSecret = "SENTINEL_PLUGIN_VARIABLE_SECRET_9f3"

func buildCLISettingsMcpResponse() []byte {
	var server []byte
	server = wire.AppendStringField(server, 1, "srv-1")
	server = wire.AppendOptionalStringField(server, 2, "server instructions")
	server = wire.AppendStringField(server, 3, "tool-a")

	var entry []byte
	entry = wire.AppendStringField(entry, 1, "srv-1")
	entry = wire.AppendStringField(entry, 2, "custom instructions")

	var auto []byte
	auto = wire.AppendBoolField(auto, 1, true)
	auto = wire.AppendStringField(auto, 2, "allow-a")
	auto = wire.AppendStringField(auto, 3, "block-a")

	var settings []byte
	settings = wire.AppendBytesField(settings, 1, server)
	settings = wire.AppendBytesField(settings, 2, entry)
	settings = wire.AppendOptionalStringField(settings, 3, "UTC")
	settings = wire.AppendOptionalStringField(settings, 4, "America/Chicago")
	settings = wire.AppendInt64Field(settings, 5, 1700000000000)
	settings = wire.AppendBytesField(settings, 6, auto)
	return wire.AppendBytesField(nil, 1, settings)
}

func buildCLISettingsRuntimeResponse() []byte {
	pinned := wire.AppendStringField(nil, 1, "agent-1")

	var section []byte
	section = wire.AppendStringField(section, 1, "sec-1")
	section = wire.AppendStringField(section, 2, "Core")
	section = wire.AppendStringField(section, 3, "agent-1")
	sections := wire.AppendBytesField(nil, 1, section)

	var settings []byte
	settings = wire.AppendInt64Field(settings, 5, 1700000001000)
	settings = wire.AppendBytesField(settings, 6, pinned)
	settings = wire.AppendBytesField(settings, 7, sections)
	settings = wire.AppendOptionalBoolField(settings, 8, true)
	return wire.AppendBytesField(nil, 1, settings)
}

func buildCLISettingsPluginResponse() []byte {
	var marketplace []byte
	marketplace = wire.AppendInt64Field(marketplace, 1, 7)
	marketplace = wire.AppendStringField(marketplace, 2, "Marketplace")
	marketplace = wire.AppendStringField(marketplace, 3, "marketplace description")

	var plugin []byte
	plugin = wire.AppendInt64Field(plugin, 1, 42)
	plugin = wire.AppendStringField(plugin, 2, "slack")
	plugin = wire.AppendStringField(plugin, 3, "Slack")
	plugin = wire.AppendStringField(plugin, 4, "slack plugin")
	plugin = wire.AppendStringField(plugin, 7, "DEFAULT")
	plugin = wire.AppendStringField(plugin, 8, "SLACK_BOT_TOKEN")
	plugin = wire.AppendOptionalStringField(plugin, 15, `{"SLACK_BOT_TOKEN":"`+cliSettingsSecret+`"}`)
	plugin = wire.AppendBoolField(plugin, 16, true)

	var resp []byte
	resp = wire.AppendBytesField(resp, 1, marketplace)
	resp = wire.AppendBytesField(resp, 2, plugin)
	return resp
}

func buildCLISettingsVisibilityResponse() []byte {
	var resp []byte
	resp = wire.AppendBytesField(resp, 1, buildCLIAgentMessage())
	resp = wire.AppendInt64Field(resp, 2, 1)
	return resp
}

func buildCLISettingsMcpRequest() []byte {
	var server []byte
	server = wire.AppendStringField(server, 1, "srv-1")
	server = wire.AppendOptionalStringField(server, 2, "instructions")
	server = wire.AppendStringField(server, 3, "tool-a")

	var entry []byte
	entry = wire.AppendStringField(entry, 1, "srv-1")
	entry = wire.AppendStringField(entry, 2, "instr")

	var settings []byte
	settings = wire.AppendBytesField(settings, 1, server)
	settings = wire.AppendBytesField(settings, 2, entry)
	settings = wire.AppendStringField(settings, 3, "UTC")
	settings = wire.AppendInt64Field(settings, 5, 1700000000000)
	return wire.AppendBytesField(nil, 1, settings)
}

func buildCLISettingsRuntimeRequest() []byte {
	pinned := wire.AppendStringField(nil, 1, "agent-1")

	var section []byte
	section = wire.AppendStringField(section, 1, "sec-1")
	section = wire.AppendStringField(section, 2, "Core")
	section = wire.AppendStringField(section, 3, "agent-1")
	sections := wire.AppendBytesField(nil, 1, section)

	var b []byte
	b = wire.AppendBytesField(b, 5, pinned)
	b = wire.AppendBytesField(b, 6, sections)
	b = wire.AppendOptionalBoolField(b, 7, true)
	return b
}

func buildCLISettingsPluginsRequest() []byte {
	var inline []byte
	inline = wire.AppendStringField(inline, 1, "inline")
	inline = wire.AppendStringField(inline, 2, "Inline")
	inline = wire.AppendStringField(inline, 3, "desc")
	inline = wire.AppendStringField(inline, 4, `{"command":"x"}`)

	var entry []byte
	entry = wire.AppendInt64Field(entry, 1, 42)
	entry = wire.AppendBytesField(entry, 2, inline)

	var b []byte
	b = wire.AppendStringField(b, 1, "agent-1")
	b = wire.AppendBytesField(b, 2, entry)
	return b
}

func buildCLISettingsVariablesRequest() []byte {
	var entry []byte
	entry = wire.AppendStringField(entry, 1, "API_KEY")
	entry = wire.AppendBytesField(entry, 2, wire.AppendStringField(nil, 3, cliSettingsSecret))
	var variables []byte
	variables = wire.AppendBytesField(variables, 1, entry)

	var b []byte
	b = wire.AppendStringField(b, 1, "agent-1")
	b = wire.AppendInt64Field(b, 2, 42)
	b = wire.AppendBytesField(b, 3, variables)
	return b
}

func buildCLISettingsVisibilityRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "agent-1")
	b = wire.AppendInt64Field(b, 2, 2)
	return b
}

func writeCLISettingsFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func newSettingsServer(t *testing.T, bodies map[string][]byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies[r.URL.Path] = body
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(buildCLIListAgentsResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotUserMcpSettings":
			_, _ = w.Write(buildCLISettingsMcpResponse())
		case "/" + grokbot.ServiceGrokBot + "/SetGrokBotUserMcpSettings":
			_, _ = w.Write(buildCLISettingsMcpResponse())
		case "/" + grokbot.ServiceGrokBot + "/UpdateGrokBotUserRuntimeSettings":
			_, _ = w.Write(buildCLISettingsRuntimeResponse())
		case "/" + grokbot.ServiceGrokBot + "/SetGrokBotAgentPluginVariables":
			_, _ = w.Write(buildCLISettingsPluginResponse())
		case "/" + grokbot.ServiceGrokBot + "/SetGrokBotAgentPlugins":
			_, _ = w.Write(buildCLISettingsPluginResponse())
		case "/" + grokbot.ServiceGrokBot + "/SetGrokBotAgentVisibility":
			_, _ = w.Write(buildCLISettingsVisibilityResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotAgentPlugins":
			_, _ = w.Write(buildCLISettingsPluginResponse())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestCLISettings(t *testing.T) {
	dir := t.TempDir()
	mcpFile := writeCLISettingsFile(t, dir, "mcp.json", `{
		"settings":{
			"servers":[{"server_id":"srv-1","custom_instructions":"instructions","disabled_tools":["tool-a"]}],
			"custom_instructions_by_name":{"srv-1":"instr"},
			"user_time_zone":"UTC",
			"updated_at_ms":1700000000000
		}
	}`)
	runtimeFile := writeCLISettingsFile(t, dir, "runtime.json", `{
		"pinned_agents":{"agent_ids":["agent-1"]},
		"sidebar_sections":{"sections":[{"id":"sec-1","name":"Core","agent_ids":["agent-1"]}]},
		"has_seen_onboarding":true
	}`)
	pluginsFile := writeCLISettingsFile(t, dir, "plugins.json", `{
		"plugins":[{"plugin_id":42,"inline":{"name":"inline","display_name":"Inline","description":"desc","mcp_config_json":"{\"command\":\"x\"}"}}]
	}`)
	variablesFile := writeCLISettingsFile(t, dir, "variables.json", `{
		"plugin_id":42,
		"variables":{"API_KEY":"`+cliSettingsSecret+`"}
	}`)

	bodies := map[string][]byte{}
	srv := newSettingsServer(t, bodies)
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	ctx := context.Background()

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, errBuf.String())
		}
		return out.String()
	}
	body := func(method string) []byte {
		return bodies["/"+grokbot.ServiceGrokBot+"/"+method]
	}
	assertBody := func(method string, want []byte) {
		t.Helper()
		if got := body(method); !bytes.Equal(got, want) {
			t.Fatalf("%s request body = %x, want %x", method, got, want)
		}
	}

	text := run("settings", "mcp", "get")
	if !strings.Contains(text, "settings.user_time_zone: UTC") ||
		!strings.Contains(text, "settings.servers[0].server_id: srv-1") ||
		!strings.Contains(text, "settings.custom_instructions_by_name.srv-1: custom instructions") {
		t.Fatalf("settings mcp get output = %q", text)
	}
	if len(body("GetGrokBotUserMcpSettings")) != 0 {
		t.Fatalf("settings mcp get sent body %x, want empty", body("GetGrokBotUserMcpSettings"))
	}
	text = run("settings", "mcp", "get", "--json")
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode settings mcp get json: %v\n%s", err, text)
	}
	if settings, _ := decoded["settings"].(map[string]any); settings["user_time_zone"] != "UTC" {
		t.Fatalf("unexpected settings mcp get response: %#v", decoded)
	}

	text = run("settings", "mcp", "set", "--file", mcpFile)
	if !strings.Contains(text, "updated user mcp settings") || !strings.Contains(text, "settings.servers[0].server_id: srv-1") {
		t.Fatalf("settings mcp set output = %q", text)
	}
	assertBody("SetGrokBotUserMcpSettings", buildCLISettingsMcpRequest())
	run("settings", "mcp", "set", "--file", mcpFile, "--json")

	text = run("settings", "runtime", "update", "--file", runtimeFile)
	if !strings.Contains(text, "updated user runtime settings") ||
		!strings.Contains(text, "settings.pinned_agents.agent_ids[0]: agent-1") ||
		!strings.Contains(text, "settings.sidebar_sections.sections[0].name: Core") {
		t.Fatalf("settings runtime update output = %q", text)
	}
	assertBody("UpdateGrokBotUserRuntimeSettings", buildCLISettingsRuntimeRequest())
	text = run("settings", "runtime", "update", "--file", runtimeFile, "--json")
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode settings runtime json: %v\n%s", err, text)
	}
	if settings, _ := decoded["settings"].(map[string]any); settings["updated_at_ms"].(float64) != 1700000001000 {
		t.Fatalf("unexpected settings runtime response: %#v", decoded)
	}

	text = run("admin", "plugins", "set", "Ada", "--file", pluginsFile)
	if !strings.Contains(text, "updated agent plugins") || !strings.Contains(text, "plugins[0].name: slack") {
		t.Fatalf("admin plugins set output = %q", text)
	}
	assertBody("SetGrokBotAgentPlugins", buildCLISettingsPluginsRequest())
	run("admin", "plugins", "set", "Ada", "--file", pluginsFile, "--json")

	text = run("admin", "plugins", "set-variables", "Ada", "--file", variablesFile)
	if !strings.Contains(text, "updated plugin variables") {
		t.Fatalf("admin plugins set-variables output = %q", text)
	}
	assertBody("SetGrokBotAgentPluginVariables", buildCLISettingsVariablesRequest())
	if strings.Contains(text, cliSettingsSecret) {
		t.Fatalf("admin plugins set-variables leaked secret: %q", text)
	}

	opts.Stdin = strings.NewReader(`{"plugin_id":42,"variables":{"API_KEY":"` + cliSettingsSecret + `"}}`)
	text = run("admin", "plugins", "set-variables", "Ada", "--stdin", "--json")
	if strings.Contains(text, cliSettingsSecret) {
		t.Fatalf("admin plugins set-variables --stdin leaked secret: %q", text)
	}
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode set-variables json: %v\n%s", err, text)
	}
	plugins, _ := decoded["plugins"].([]any)
	plugin, _ := plugins[0].(map[string]any)
	if plugin["variables_json"] != "<redacted>" {
		t.Fatalf("variables_json not redacted: %#v", plugin)
	}
	assertBody("SetGrokBotAgentPluginVariables", buildCLISettingsVariablesRequest())
	if errBuf.Len() != 0 {
		t.Fatalf("admin plugins set-variables wrote stderr: %q", errBuf.String())
	}

	text = run("agent", "visibility", "Ada", "--value", "team")
	if !strings.Contains(text, "updated agent agent-1 visibility=2") || !strings.Contains(text, "outcome: 1") {
		t.Fatalf("agent visibility output = %q", text)
	}
	assertBody("SetGrokBotAgentVisibility", buildCLISettingsVisibilityRequest())
	text = run("agent", "visibility", "Ada", "--value", "2", "--json")
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode agent visibility json: %v\n%s", err, text)
	}
	if agent, _ := decoded["agent"].(map[string]any); agent["agent_id"] != "agent-1" {
		t.Fatalf("unexpected agent visibility response: %#v", decoded)
	}

	text = run("admin", "plugins", "Ada", "--json")
	if !strings.Contains(text, "slack") || strings.Contains(text, cliSettingsSecret) {
		t.Fatalf("admin plugins listing changed or leaked secret: %q", text)
	}
}

func TestCLISettingsUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"settings"},
		{"settings", "bogus"},
		{"settings", "mcp"},
		{"settings", "mcp", "bogus"},
		{"settings", "mcp", "get", "extra"},
		{"settings", "mcp", "set"},
		{"settings", "mcp", "set", "--file", "/does/not/exist"},
		{"settings", "runtime"},
		{"settings", "runtime", "bogus"},
		{"settings", "runtime", "update"},
		{"settings", "runtime", "update", "--file", "/does/not/exist"},
		{"admin", "plugins", "set"},
		{"admin", "plugins", "set", "Ada"},
		{"admin", "plugins", "set", "Ada", "--file", "/does/not/exist"},
		{"admin", "plugins", "set-variables"},
		{"admin", "plugins", "set-variables", "Ada"},
		{"agent", "visibility"},
		{"agent", "visibility", "Ada"},
		{"agent", "visibility", "Ada", "--value", "bogus"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
		if errBuf.Len() == 0 {
			t.Fatalf("%v produced no stderr", args)
		}
	}
}

func TestCLISettingsRPCErrors(t *testing.T) {
	dir := t.TempDir()
	mcpFile := writeCLISettingsFile(t, dir, "mcp.json", `{"settings":{"user_time_zone":"UTC"}}`)
	runtimeFile := writeCLISettingsFile(t, dir, "runtime.json", `{"has_seen_onboarding":true}`)
	pluginsFile := writeCLISettingsFile(t, dir, "plugins.json", `{"plugins":[{"plugin_id":42}]}`)
	variablesFile := writeCLISettingsFile(t, dir, "variables.json", `{"plugin_id":42,"variables":{"API_KEY":"x"}}`)

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"settings", "mcp", "get"}, "GetGrokBotUserMcpSettings"},
		{[]string{"settings", "mcp", "set", "--file", mcpFile}, "SetGrokBotUserMcpSettings"},
		{[]string{"settings", "runtime", "update", "--file", runtimeFile}, "UpdateGrokBotUserRuntimeSettings"},
		{[]string{"admin", "plugins", "set", "Ada", "--file", pluginsFile}, "SetGrokBotAgentPlugins"},
		{[]string{"admin", "plugins", "set-variables", "Ada", "--file", variablesFile}, "SetGrokBotAgentPluginVariables"},
		{[]string{"agent", "visibility", "Ada", "--value", "1"}, "SetGrokBotAgentVisibility"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+grokbot.ServiceGrokBot+"/ListGrokBotAgents" {
			_, _ = w.Write(buildCLIListAgentsResponse())
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		if out.Len() != 0 {
			t.Fatalf("%v wrote stdout on RPC error: %q", tc.args, out.String())
		}
		errStr := errBuf.String()
		if !strings.HasPrefix(errStr, "error: ") {
			t.Fatalf("%v stderr should start with \"error: \": %q", tc.args, errStr)
		}
		if !strings.Contains(errStr, "aiserver.v1.GrokBotService/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
	}
}
