package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// One-shot CLI-to-CLI inbox channel, backed by the mailbox Worker REST
// API (~/workspace/mcp-mailbox/worker/worker.js):
//
//	gbot-go post    POST <base>/api/post       (sender side)
//	gbot-go inbox   GET  <base>/api/inbox      (receiver side: fetch unread)
//	gbot-go inbox --ack <id[,id...]>
//	                POST <base>/api/mark_read  (receiver side: ack)
//
// There is no daemon, no streaming, and no local state file: each
// invocation performs a single HTTP call and exits. Sender identity is
// derived from the Bearer token server-side, and read state lives on
// the server (mark_read), so the receiver keeps no cursor of its own.

// inboxMessage is one message as printed by `inbox` (JSON lines). The
// wire field "body" is mapped to "text" here.
type inboxMessage struct {
	ID        int64  `json:"id"`
	Sender    string `json:"sender"`
	Text      string `json:"text"`
	Room      string `json:"room"`
	ThreadID  string `json:"thread_id"`
	CreatedAt string `json:"created_at"`
}

// inboxWireMessage is one message as returned by GET /api/inbox.
type inboxWireMessage struct {
	ID        int64  `json:"id"`
	Room      string `json:"room"`
	ThreadID  string `json:"thread_id"`
	Sender    string `json:"sender"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	Read      bool   `json:"read"`
}

// inboxHTTPClient returns the client for inbox HTTP calls: the
// caller-provided client when set, otherwise a default with a 10s timeout.
func inboxHTTPClient(opts Options) *http.Client {
	if opts.HTTPClient != nil {
		return opts.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// inboxConfig resolves one config value: flag > env var > default.
func inboxConfig(flagVal, envName, def string) string {
	if strings.TrimSpace(flagVal) != "" {
		return strings.TrimSpace(flagVal)
	}
	if env := strings.TrimSpace(os.Getenv(envName)); env != "" {
		return env
	}
	return def
}

func inboxBaseURL(flagVal string) string {
	return strings.TrimRight(inboxConfig(flagVal, "GBOT_INBOX_URL", ""), "/")
}

func setInboxAuth(req *http.Request, token string) {
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
}

// inboxEndpoint resolves and validates the shared --url/--token config.
// It returns the base URL, the token, and whether the config is usable.
func inboxEndpoint(opts Options, urlFlag, tokenFlag string) (string, string, bool) {
	base := inboxBaseURL(urlFlag)
	if base == "" {
		fmt.Fprintln(opts.stderr(), "error: inbox URL not configured (pass --url or set GBOT_INBOX_URL)")
		return "", "", false
	}
	return base, inboxConfig(tokenFlag, "GBOT_INBOX_TOKEN", ""), true
}

func runPost(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("post", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	urlFlag := fs.String("url", "", "Mailbox server base URL (env GBOT_INBOX_URL)")
	tokenFlag := fs.String("token", "", "Bearer token (env GBOT_INBOX_TOKEN)")
	roomFlag := fs.String("room", "general", "Room to post to")
	threadFlag := fs.String("thread", "", "Thread id to post into (optional)")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	base, token, ok := inboxEndpoint(opts, *urlFlag, *tokenFlag)
	if !ok {
		return 1
	}

	text := strings.Join(rest, " ")
	if len(rest) == 0 || strings.TrimSpace(text) == "-" {
		raw, err := io.ReadAll(opts.stdin())
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: read stdin: %v\n", err)
			return 1
		}
		text = strings.TrimSpace(string(raw))
	}
	if strings.TrimSpace(text) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go post [--url <base>] [--token <t>] [--room <room>] [--thread <id>] <text...>")
		return 2
	}

	room := strings.TrimSpace(*roomFlag)
	if room == "" {
		room = "general"
	}
	payload := map[string]any{
		"body": text,
		"room": room,
	}
	if thread := strings.TrimSpace(*threadFlag); thread != "" {
		payload["thread_id"] = thread
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/post", bytes.NewReader(raw))
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	req.Header.Set("Content-Type", "application/json")
	setInboxAuth(req, token)

	resp, err := inboxHTTPClient(opts).Do(req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: post inbox message: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		fmt.Fprintf(opts.stderr(), "error: post inbox message: server returned %s: %s\n", resp.Status, strings.TrimSpace(string(body)))
		return 1
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		fmt.Fprintf(opts.stderr(), "error: parse post response: %v\n", err)
		return 1
	}
	fmt.Fprintln(opts.stdout(), created.ID)
	return 0
}

func runInbox(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("inbox", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	urlFlag := fs.String("url", "", "Mailbox server base URL (env GBOT_INBOX_URL)")
	tokenFlag := fs.String("token", "", "Bearer token (env GBOT_INBOX_TOKEN)")
	ackFlag := fs.String("ack", "", "Acknowledge message ids (comma-separated): mark them read on the server and exit")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(rest) > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go inbox [--url <base>] [--token <t>] [--ack <id[,id...]>]")
		return 2
	}

	base, token, ok := inboxEndpoint(opts, *urlFlag, *tokenFlag)
	if !ok {
		return 1
	}

	if strings.TrimSpace(*ackFlag) != "" {
		return runInboxAck(ctx, opts, base, token, *ackFlag)
	}
	return runInboxFetch(ctx, opts, base, token)
}

func runInboxFetch(ctx context.Context, opts Options, base, token string) int {
	endpoint := base + "/api/inbox?unread_only=true&limit=50"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	setInboxAuth(req, token)

	resp, err := inboxHTTPClient(opts).Do(req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: fetch inbox messages: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		fmt.Fprintf(opts.stderr(), "error: fetch inbox messages: server returned %s: %s\n", resp.Status, strings.TrimSpace(string(body)))
		return 1
	}
	var page struct {
		Messages []inboxWireMessage `json:"messages"`
		Count    int                `json:"count"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		fmt.Fprintf(opts.stderr(), "error: parse inbox response: %v\n", err)
		return 1
	}

	enc := json.NewEncoder(opts.stdout())
	for _, m := range page.Messages {
		out := inboxMessage{
			ID:        m.ID,
			Sender:    m.Sender,
			Text:      m.Body,
			Room:      m.Room,
			ThreadID:  m.ThreadID,
			CreatedAt: m.CreatedAt,
		}
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}
	return 0
}

func runInboxAck(ctx context.Context, opts Options, base, token, ack string) int {
	var ids []int64
	for _, part := range strings.Split(ack, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id < 1 {
			fmt.Fprintf(opts.stderr(), "error: invalid message id %q in --ack\n", part)
			return 2
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go inbox [--url <base>] [--token <t>] [--ack <id[,id...]>]")
		return 2
	}

	raw, err := json.Marshal(map[string]any{"message_ids": ids})
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/mark_read", bytes.NewReader(raw))
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	req.Header.Set("Content-Type", "application/json")
	setInboxAuth(req, token)

	resp, err := inboxHTTPClient(opts).Do(req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: mark inbox messages read: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		fmt.Fprintf(opts.stderr(), "error: mark inbox messages read: server returned %s: %s\n", resp.Status, strings.TrimSpace(string(body)))
		return 1
	}
	return 0
}
