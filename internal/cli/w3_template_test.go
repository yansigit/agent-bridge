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

const cliTemplateSecret = "SECRET_TEMPLATE_TOKEN_SENTINEL"

func buildCLITemplateMessage() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "share-1")
	b = wire.AppendStringField(b, 2, "Template One")
	b = wire.AppendStringField(b, 3, "circle")
	b = wire.AppendStringField(b, 4, "#ff0000")
	b = wire.AppendOptionalStringField(b, 6, "agent-src")
	b = wire.AppendInt64Field(b, 7, 1700000000000)
	b = wire.AppendInt64Field(b, 8, 1700000001000)
	b = wire.AppendOptionalStringField(b, 9, "templates/share-1/blob")
	b = wire.AppendBoolField(b, 10, true)
	b = wire.AppendOptionalUint32Field(b, 11, 3)
	b = wire.AppendStringField(b, 12, "template description")
	b = wire.AppendInt64Field(b, 13, 1)
	b = wire.AppendInt64Field(b, 14, 2)
	b = wire.AppendOptionalStringField(b, 15, "https://example.com/template.png")
	return b
}

func buildCLIAgentMessage() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "id-1")
	b = wire.AppendStringField(b, 3, "Ada")
	b = wire.AppendStringField(b, 12, "agent-1")
	b = wire.AppendStringField(b, 13, "grok")
	b = wire.AppendInt64Field(b, 19, 1)
	return b
}

func buildCLICreateTemplateRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "Template One")
	b = wire.AppendStringField(b, 2, "circle")
	b = wire.AppendStringField(b, 3, "#ff0000")
	b = wire.AppendStringField(b, 5, "agent-src")
	b = wire.AppendOptionalStringField(b, 6, "application/json")
	b = wire.AppendOptionalInt64Field(b, 7, 2048)
	b = wire.AppendStringField(b, 8, "desc")
	b = wire.AppendOptionalInt64Field(b, 10, 1)
	return b
}

func buildCLIVersionRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "share-1")
	b = wire.AppendUint32Field(b, 2, 3)
	return b
}

func buildCLIVisibilityRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "share-1")
	b = wire.AppendInt64Field(b, 2, 1)
	return b
}

func buildCLIShareRequest() []byte {
	return wire.AppendStringField(nil, 1, "share-1")
}

func buildCLICreateAgentFromTemplateRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "share-1")
	b = wire.AppendStringField(b, 2, "agent-1")
	b = wire.AppendOptionalUint32Field(b, 3, 3)
	b = wire.AppendOptionalInt64Field(b, 4, 1)
	b = wire.AppendOptionalStringField(b, 5, "ctx")
	b = wire.AppendOptionalBoolField(b, 6, true)
	return b
}

func buildCLICreateTemplateResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLITemplateMessage())
	b = wire.AppendOptionalStringField(b, 2, "https://example.com/put")
	b = wire.AppendUint32Field(b, 3, 4)
	return b
}

func buildCLITemplateResponse() []byte {
	return wire.AppendBytesField(nil, 1, buildCLITemplateMessage())
}

func buildCLIVersionResponse() []byte {
	var b []byte
	b = wire.AppendUint32Field(b, 1, 3)
	b = wire.AppendBoolField(b, 2, true)
	b = wire.AppendInt64Field(b, 3, 1700000000000)
	b = wire.AppendStringField(b, 4, "templates/share-1/blob")
	b = wire.AppendStringField(b, 5, "https://example.com/get")
	b = wire.AppendInt64Field(b, 6, 1)
	return b
}

func buildCLIForAgentResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLITemplateMessage())
	b = wire.AppendOptionalStringField(b, 2, "team_only")
	b = wire.AppendOptionalBoolField(b, 3, true)
	return b
}

func buildCLIExportPolicyResponse() []byte {
	var b []byte
	b = wire.AppendOptionalStringField(b, 1, "team_only")
	b = wire.AppendOptionalBoolField(b, 2, true)
	return b
}

func buildCLIPublicTemplateResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLITemplateMessage())
	b = wire.AppendStringField(b, 2, "Ada")
	return b
}

func buildCLIImportDetailsResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLITemplateMessage())
	b = wire.AppendStringField(b, 2, "https://example.com/get")
	b = wire.AppendUint32Field(b, 3, 3)
	b = wire.AppendStringField(b, 4, "Ada")
	return b
}

func buildCLICreateAgentResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLIAgentMessage())
	b = wire.AppendOptionalStringField(b, 2, "https://example.com/get")
	b = wire.AppendBoolField(b, 3, true)
	b = wire.AppendBoolField(b, 4, true)
	b = wire.AppendBoolField(b, 5, true)
	return b
}

func buildCLIListAgentsResponse() []byte {
	return wire.AppendBytesField(nil, 1, buildCLIAgentMessage())
}

func writeCLITemplateFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestCLITemplate(t *testing.T) {
	dir := t.TempDir()
	createFile := writeCLITemplateFile(t, dir, "create.json", `{
		"name":"Template One","avatar_shape":"circle","avatar_color":"#ff0000",
		"source_agent_id":"agent-src","blob_content_type":"application/json",
		"blob_byte_size":2048,"description":"desc","requested_visibility":1
	}`)
	activateFile := writeCLITemplateFile(t, dir, "activate.json", `{"share_id":"share-1","version":3}`)
	versionFile := writeCLITemplateFile(t, dir, "version.json", `{"share_id":"share-1","version":3}`)
	publicFile := writeCLITemplateFile(t, dir, "public.json", `{"share_id":"share-1"}`)
	importFile := writeCLITemplateFile(t, dir, "import.json", `{"share_id":"share-1"}`)
	createAgentFile := writeCLITemplateFile(t, dir, "create-agent.json", `{
		"share_id":"share-1","agent_id":"agent-1","expected_active_version":3,
		"first_party_template":1,"creator_context":"ctx","setup_delegation_supported":true
	}`)

	var bodies = map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies[r.URL.Path] = body
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(buildCLIListAgentsResponse())
		case "/" + grokbot.ServiceGrokBot + "/CreateGrokBotTemplate":
			_, _ = w.Write(buildCLICreateTemplateResponse())
		case "/" + grokbot.ServiceGrokBot + "/DeleteGrokBotTemplate":
			_, _ = w.Write(nil)
		case "/" + grokbot.ServiceGrokBot + "/SetGrokBotTemplateVisibility":
			_, _ = w.Write(buildCLITemplateResponse())
		case "/" + grokbot.ServiceGrokBot + "/ActivateGrokBotTemplateVersion":
			_, _ = w.Write(buildCLITemplateResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotTemplateVersion":
			_, _ = w.Write(buildCLIVersionResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotTemplateForSourceAgent":
			_, _ = w.Write(buildCLIForAgentResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotTemplateExportPolicy":
			_, _ = w.Write(buildCLIExportPolicyResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetPublicGrokBotTemplate":
			_, _ = w.Write(buildCLIPublicTemplateResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetGrokBotTemplateImportDetails":
			_, _ = w.Write(buildCLIImportDetailsResponse())
		case "/" + grokbot.ServiceGrokBot + "/CreateGrokBotAgentFromTemplate":
			_, _ = w.Write(buildCLICreateAgentResponse())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, cliTemplateSecret, &out, &errBuf)
	ctx := context.Background()

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, errBuf.String())
		}
		if strings.Contains(out.String(), cliTemplateSecret) || strings.Contains(errBuf.String(), cliTemplateSecret) {
			t.Fatalf("%v leaked auth token:\nstdout: %s\nstderr: %s", args, out.String(), errBuf.String())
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

	text := run("template", "create", "--file", createFile)
	if !strings.Contains(text, "created template") || !strings.Contains(text, "share-1") {
		t.Fatalf("template create output = %q", text)
	}
	assertBody("CreateGrokBotTemplate", buildCLICreateTemplateRequest())
	text = run("template", "create", "--file", createFile, "--json")
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode template create json: %v\n%s", err, text)
	}
	if tmpl, _ := decoded["template"].(map[string]any); tmpl["name"] != "Template One" {
		t.Fatalf("unexpected template create response: %#v", decoded)
	}

	text = run("template", "delete", "share-1", "--yes")
	if !strings.Contains(text, "deleted template share-1") {
		t.Fatalf("template delete output = %q", text)
	}
	assertBody("DeleteGrokBotTemplate", buildCLIShareRequest())
	text = run("template", "delete", "share-1", "--yes", "--json")
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode template delete json: %v\n%s", err, text)
	}
	if decoded["deleted"] != true || decoded["share_id"] != "share-1" {
		t.Fatalf("unexpected template delete json: %#v", decoded)
	}

	text = run("template", "visibility", "share-1", "--value", "public")
	if !strings.Contains(text, "updated template share-1 visibility=1") || !strings.Contains(text, "share-1") {
		t.Fatalf("template visibility output = %q", text)
	}
	assertBody("SetGrokBotTemplateVisibility", buildCLIVisibilityRequest())
	run("template", "visibility", "share-1", "--value", "1", "--json")

	text = run("template", "activate-version", "--file", activateFile)
	if !strings.Contains(text, "share-1") {
		t.Fatalf("template activate-version output = %q", text)
	}
	assertBody("ActivateGrokBotTemplateVersion", buildCLIVersionRequest())
	run("template", "activate-version", "--file", activateFile, "--json")

	text = run("template", "version", "--file", versionFile)
	if !strings.Contains(text, "blob_get_url: https://example.com/get") {
		t.Fatalf("template version output = %q", text)
	}
	assertBody("GetGrokBotTemplateVersion", buildCLIVersionRequest())
	text = run("template", "version", "share-1", "--version", "3", "--json")
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode template version json: %v\n%s", err, text)
	}
	if decoded["active"] != true {
		t.Fatalf("unexpected template version json: %#v", decoded)
	}

	text = run("template", "for-agent", "Ada")
	if !strings.Contains(text, "export_policy: team_only") {
		t.Fatalf("template for-agent output = %q", text)
	}
	if got := body("GetGrokBotTemplateForSourceAgent"); !bytes.Equal(got, wire.AppendStringField(nil, 1, "agent-1")) {
		t.Fatalf("for-agent request body = %x", got)
	}
	run("template", "for-agent", "Ada", "--json")

	text = run("template", "export-policy")
	if !strings.Contains(text, "export_policy: team_only") || !strings.Contains(text, "has_team: true") {
		t.Fatalf("template export-policy output = %q", text)
	}
	if len(body("GetGrokBotTemplateExportPolicy")) != 0 {
		t.Fatalf("export-policy sent body %x, want empty", body("GetGrokBotTemplateExportPolicy"))
	}
	run("template", "export-policy", "--json")

	text = run("template", "public", "--file", publicFile)
	if !strings.Contains(text, "owner_display_name: Ada") {
		t.Fatalf("template public output = %q", text)
	}
	assertBody("GetPublicGrokBotTemplate", buildCLIShareRequest())
	run("template", "public", "share-1", "--json")

	text = run("template", "import-details", "--file", importFile)
	if !strings.Contains(text, "creator_display_name: Ada") {
		t.Fatalf("template import-details output = %q", text)
	}
	assertBody("GetGrokBotTemplateImportDetails", buildCLIShareRequest())
	run("template", "import-details", "share-1", "--json")

	text = run("template", "create-agent", "--file", createAgentFile)
	if !strings.Contains(text, "created agent from template") || !strings.Contains(text, "agent-1") {
		t.Fatalf("template create-agent output = %q", text)
	}
	assertBody("CreateGrokBotAgentFromTemplate", buildCLICreateAgentFromTemplateRequest())
	text = run("template", "create-agent", "--file", createAgentFile, "--json")
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode template create-agent json: %v\n%s", err, text)
	}
	if agent, _ := decoded["agent"].(map[string]any); agent["agent_id"] != "agent-1" {
		t.Fatalf("unexpected create-agent response: %#v", decoded)
	}
}

func TestCLITemplateUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"template"},
		{"template", "bogus"},
		{"template", "create"},
		{"template", "create", "--file", "/does/not/exist"},
		{"template", "delete"},
		{"template", "delete", "share-1"},
		{"template", "delete", "", "--yes"},
		{"template", "visibility", "share-1"},
		{"template", "visibility", "share-1", "--value", "bogus"},
		{"template", "visibility", "", "--value", "1"},
		{"template", "activate-version"},
		{"template", "version"},
		{"template", "for-agent"},
		{"template", "for-agent", ""},
		{"template", "export-policy", "extra"},
		{"template", "public"},
		{"template", "import-details"},
		{"template", "create-agent"},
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

func TestCLITemplateRPCErrors(t *testing.T) {
	dir := t.TempDir()
	createFile := writeCLITemplateFile(t, dir, "create.json", `{"name":"n"}`)
	versionFile := writeCLITemplateFile(t, dir, "version.json", `{"share_id":"share-1","version":3}`)
	publicFile := writeCLITemplateFile(t, dir, "public.json", `{"share_id":"share-1"}`)
	importFile := writeCLITemplateFile(t, dir, "import.json", `{"share_id":"share-1"}`)
	createAgentFile := writeCLITemplateFile(t, dir, "create-agent.json", `{"share_id":"share-1","agent_id":"agent-1"}`)

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"template", "create", "--file", createFile}, "CreateGrokBotTemplate"},
		{[]string{"template", "delete", "share-1", "--yes"}, "DeleteGrokBotTemplate"},
		{[]string{"template", "visibility", "share-1", "--value", "1"}, "SetGrokBotTemplateVisibility"},
		{[]string{"template", "activate-version", "--file", versionFile}, "ActivateGrokBotTemplateVersion"},
		{[]string{"template", "version", "--file", versionFile}, "GetGrokBotTemplateVersion"},
		{[]string{"template", "for-agent", "Ada"}, "GetGrokBotTemplateForSourceAgent"},
		{[]string{"template", "export-policy"}, "GetGrokBotTemplateExportPolicy"},
		{[]string{"template", "public", "--file", publicFile}, "GetPublicGrokBotTemplate"},
		{[]string{"template", "import-details", "--file", importFile}, "GetGrokBotTemplateImportDetails"},
		{[]string{"template", "create-agent", "--file", createAgentFile}, "CreateGrokBotAgentFromTemplate"},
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
