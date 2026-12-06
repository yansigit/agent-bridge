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

const cliMarketplaceSecret = "SECRET_MARKETPLACE_TOKEN_SENTINEL"

func buildCLIMarketplaceListing() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "market-1")
	b = wire.AppendStringField(b, 2, "Market One")
	b = wire.AppendStringField(b, 3, "a listing")
	b = wire.AppendStringField(b, 4, "https://example.com/market.png")
	b = wire.AppendStringField(b, 6, "productivity")
	b = wire.AppendInt64Field(b, 7, 1700000000000)
	b = wire.AppendInt64Field(b, 8, 1700000001000)
	b = wire.AppendStringField(b, 9, "share-1")
	for _, c := range []string{"productivity", "tools"} {
		b = wire.AppendStringField(b, 11, c)
	}
	return b
}

func buildCLIListMarketplaceResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLIMarketplaceListing())
	b = wire.AppendBytesField(b, 2, buildCLIMarketplaceListing())
	b = wire.AppendStringField(b, 3, "next-token")
	b = wire.AppendStringField(b, 4, "productivity")
	b = wire.AppendStringField(b, 4, "tools")
	return b
}

func buildCLIGetMarketplaceResponse() []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildCLIMarketplaceListing())
	b = wire.AppendStringField(b, 2, "https://example.com/template")
	return b
}

func buildCLIListMarketplaceRequest() []byte {
	var b []byte
	b = wire.AppendOptionalStringField(b, 1, "productivity")
	b = wire.AppendInt64Field(b, 2, 25)
	b = wire.AppendStringField(b, 3, "tok")
	return b
}

func buildCLIVoteFeedbackRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "agent-1")
	b = wire.AppendStringField(b, 2, "entry-1")
	b = wire.AppendInt64Field(b, 3, 1)
	b = wire.AppendStringField(b, 4, "ui")
	b = wire.AppendStringField(b, 4, "speed")
	b = wire.AppendOptionalStringField(b, 5, "nice")
	b = wire.AppendStringField(b, 6, "sess-1")
	return b
}

func buildCLIPresenceRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "agent-1")
	b = wire.AppendBoolField(b, 2, true)
	b = wire.AppendStringField(b, 3, "cli")
	return b
}

func writeCLIMarketplaceFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestCLIMarketplace(t *testing.T) {
	var bodies = map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies[r.URL.Path] = body
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListPublicGrokBotMarketplaceListings":
			_, _ = w.Write(buildCLIListMarketplaceResponse())
		case "/" + grokbot.ServiceGrokBot + "/GetPublicGrokBotMarketplaceListing":
			_, _ = w.Write(buildCLIGetMarketplaceResponse())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, cliMarketplaceSecret, &out, &errBuf)
	ctx := context.Background()

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, errBuf.String())
		}
		if strings.Contains(out.String(), cliMarketplaceSecret) || strings.Contains(errBuf.String(), cliMarketplaceSecret) {
			t.Fatalf("%v leaked auth token:\nstdout: %s\nstderr: %s", args, out.String(), errBuf.String())
		}
		return out.String()
	}
	body := func(method string) []byte {
		return bodies["/"+grokbot.ServiceGrokBot+"/"+method]
	}

	text := run("marketplace", "list", "--category", "productivity", "--page-size", "25", "--page-token", "tok")
	if !strings.Contains(text, "listings[0].slug: market-1") || !strings.Contains(text, "next_page_token: next-token") {
		t.Fatalf("marketplace list output = %q", text)
	}
	if got := body("ListPublicGrokBotMarketplaceListings"); !bytes.Equal(got, buildCLIListMarketplaceRequest()) {
		t.Fatalf("list request body = %x, want %x", got, buildCLIListMarketplaceRequest())
	}

	text = run("marketplace", "list", "--category", "productivity", "--page-size", "25", "--page-token", "tok", "--json")
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode marketplace list json: %v\n%s", err, text)
	}
	if decoded["next_page_token"] != "next-token" {
		t.Fatalf("unexpected marketplace list json: %#v", decoded)
	}

	text = run("marketplace", "get", "market-1")
	if !strings.Contains(text, "template_get_url: https://example.com/template") {
		t.Fatalf("marketplace get output = %q", text)
	}
	if got := body("GetPublicGrokBotMarketplaceListing"); !bytes.Equal(got, wire.AppendStringField(nil, 1, "market-1")) {
		t.Fatalf("get request body = %x", got)
	}

	text = run("marketplace", "get", "--slug", "market-1", "--json")
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode marketplace get json: %v\n%s", err, text)
	}
	listing, _ := decoded["listing"].(map[string]any)
	if listing["slug"] != "market-1" {
		t.Fatalf("unexpected marketplace get json: %#v", decoded)
	}
}

func TestCLIFeedbackVote(t *testing.T) {
	var bodies = map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies[r.URL.Path] = body
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/VoteGrokBotFeedback":
			_, _ = w.Write(nil)
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, cliMarketplaceSecret, &out, &errBuf)
	ctx := context.Background()

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, errBuf.String())
		}
		if strings.Contains(out.String(), cliMarketplaceSecret) || strings.Contains(errBuf.String(), cliMarketplaceSecret) {
			t.Fatalf("%v leaked auth token:\nstdout: %s\nstderr: %s", args, out.String(), errBuf.String())
		}
		return out.String()
	}

	text := run("feedback", "vote", "--agent-id", "agent-1", "--entry-id", "entry-1", "--action", "1",
		"--categories", "ui", "--categories", "speed", "--comment", "nice", "--session-id", "sess-1")
	if !strings.Contains(text, "recorded feedback vote") {
		t.Fatalf("feedback vote output = %q", text)
	}
	if got := bodies["/"+grokbot.ServiceGrokBot+"/VoteGrokBotFeedback"]; !bytes.Equal(got, buildCLIVoteFeedbackRequest()) {
		t.Fatalf("vote request body = %x, want %x", got, buildCLIVoteFeedbackRequest())
	}

	text = run("feedback", "vote", "--agent-id", "agent-1", "--entry-id", "entry-1", "--action", "1",
		"--categories", "ui", "--categories", "speed", "--comment", "nice", "--session-id", "sess-1", "--json")
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode feedback vote json: %v\n%s", err, text)
	}
	if len(decoded) != 0 {
		t.Fatalf("unexpected feedback vote json: %#v", decoded)
	}

	dir := t.TempDir()
	file := writeCLIMarketplaceFile(t, dir, "vote.json",
		`{"agent_id":"agent-1","entry_id":"entry-1","action":1,"categories":["ui","speed"],"comment":"nice","session_id":"sess-1"}`)
	text = run("feedback", "vote", "--file", file)
	if !strings.Contains(text, "recorded feedback vote") {
		t.Fatalf("feedback vote --file output = %q", text)
	}
	if got := bodies["/"+grokbot.ServiceGrokBot+"/VoteGrokBotFeedback"]; !bytes.Equal(got, buildCLIVoteFeedbackRequest()) {
		t.Fatalf("vote --file request body = %x, want %x", got, buildCLIVoteFeedbackRequest())
	}
}

func TestCLIPresenceReport(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+grokbot.ServiceGrokBot+"/ReportGrokBotClientPresence" {
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ = io.ReadAll(r.Body)
		_, _ = w.Write(wire.AppendInt64Field(nil, 1, 30000))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, cliMarketplaceSecret, &out, &errBuf)
	ctx := context.Background()

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 0 {
			t.Fatalf("%v exited %d: %s", args, code, errBuf.String())
		}
		if strings.Contains(out.String(), cliMarketplaceSecret) || strings.Contains(errBuf.String(), cliMarketplaceSecret) {
			t.Fatalf("%v leaked auth token:\nstdout: %s\nstderr: %s", args, out.String(), errBuf.String())
		}
		return out.String()
	}

	text := run("presence", "report", "--agent-id", "agent-1", "--viewing=true", "--surface", "cli")
	if !strings.Contains(text, "reported client presence") || !strings.Contains(text, "presence_ttl_ms: 30000") {
		t.Fatalf("presence report output = %q", text)
	}
	if !bytes.Equal(body, buildCLIPresenceRequest()) {
		t.Fatalf("presence request body = %x, want %x", body, buildCLIPresenceRequest())
	}

	text = run("presence", "report", "--agent-id", "agent-1", "--viewing=true", "--surface", "cli", "--json")
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decode presence report json: %v\n%s", err, text)
	}
	if decoded["presence_ttl_ms"] != float64(30000) {
		t.Fatalf("unexpected presence report json: %#v", decoded)
	}
}

func TestCLIMarketplaceUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	cases := [][]string{
		{"marketplace"},
		{"marketplace", "bogus"},
		{"marketplace", "list", "extra"},
		{"marketplace", "list", "--page-size", "-1"},
		{"marketplace", "get"},
		{"marketplace", "get", ""},
		{"marketplace", "get", "one", "two"},
		{"feedback"},
		{"feedback", "bogus"},
		{"feedback", "vote"},
		{"feedback", "vote", "--agent-id", "agent-1"},
		{"feedback", "vote", "--agent-id", "agent-1", "--entry-id", "entry-1", "--action", "notanumber"},
		{"feedback", "vote", "--file", "/does/not/exist"},
		{"presence"},
		{"presence", "bogus"},
		{"presence", "report"},
		{"presence", "report", "--agent-id", ""},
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

func TestCLIMarketplaceRPCErrors(t *testing.T) {
	dir := t.TempDir()
	voteFile := writeCLIMarketplaceFile(t, dir, "vote.json", `{"agent_id":"agent-1","entry_id":"entry-1","action":1}`)
	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"marketplace", "list"}, "ListPublicGrokBotMarketplaceListings"},
		{[]string{"marketplace", "get", "market-1"}, "GetPublicGrokBotMarketplaceListing"},
		{[]string{"feedback", "vote", "--file", voteFile}, "VoteGrokBotFeedback"},
		{[]string{"presence", "report", "--agent-id", "agent-1"}, "ReportGrokBotClientPresence"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
