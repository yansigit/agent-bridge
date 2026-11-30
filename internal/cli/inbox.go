package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// One-shot CLI-to-CLI inbox channel.
//
//	gbot-go post   (sender side: a bot on its own machine posts a message)
//	gbot-go inbox  (receiver side: a one-shot reader fetches + acks)
//
// There is no daemon and no streaming: `post` performs a single HTTP POST
// and exits; `inbox` performs a single HTTP GET and exits. Delivery state
// lives in a small JSON cursor file on the receiver side and follows the
// Telegram-offset pattern: fetching records the last seen id as "pending"
// only, and the durable "cursor" advances exclusively via `inbox --ack`,
// after the caller has consumed the messages.

// inboxMessage is one message in the inbox channel.
type inboxMessage struct {
	ID     string `json:"id"`
	Sender string `json:"sender"`
	Text   string `json:"text"`
	TsMs   int64  `json:"ts_ms"`
}

// inboxCursorState is the on-disk receiver state.
type inboxCursorState struct {
	Cursor  string `json:"cursor"`
	Pending string `json:"pending"`
}

// DefaultInboxStatePath returns ~/.config/grokbot-go/inbox-cursor.json.
func DefaultInboxStatePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "grokbot-go", "inbox-cursor.json"), nil
}

func loadInboxState(path string) (inboxCursorState, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return inboxCursorState{}, nil
		}
		return inboxCursorState{}, fmt.Errorf("read inbox state %s: %w", path, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return inboxCursorState{}, nil
	}
	var st inboxCursorState
	if err := json.Unmarshal(raw, &st); err != nil {
		return inboxCursorState{}, fmt.Errorf("parse inbox state %s: %w", path, err)
	}
	return st, nil
}

func saveInboxState(path string, st inboxCursorState) error {
	return writeAtomicJSON0600(path, st)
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

func runPost(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("post", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	urlFlag := fs.String("url", "", "Inbox server base URL (env GBOT_INBOX_URL)")
	tokenFlag := fs.String("token", "", "Bearer token (env GBOT_INBOX_TOKEN)")
	senderFlag := fs.String("sender", "", "Sender name (env GBOT_INBOX_SENDER, default Orchestrator)")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	base := inboxBaseURL(*urlFlag)
	if base == "" {
		fmt.Fprintln(opts.stderr(), "error: inbox URL not configured (pass --url or set GBOT_INBOX_URL)")
		return 1
	}
	token := inboxConfig(*tokenFlag, "GBOT_INBOX_TOKEN", "")
	sender := inboxConfig(*senderFlag, "GBOT_INBOX_SENDER", "Orchestrator")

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
		fmt.Fprintln(opts.stderr(), "usage: gbot-go post [--url <base>] [--token <t>] [--sender <name>] <text...>")
		return 2
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	payload, err := json.Marshal(inboxMessage{
		Sender: sender,
		Text:   text,
		TsMs:   nowFn().UnixMilli(),
	})
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/inbox", bytes.NewReader(payload))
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
	var ack struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &ack); err != nil {
		fmt.Fprintf(opts.stderr(), "error: parse post response: %v\n", err)
		return 1
	}
	fmt.Fprintln(opts.stdout(), ack.ID)
	return 0
}

func runInbox(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("inbox", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	urlFlag := fs.String("url", "", "Inbox server base URL (env GBOT_INBOX_URL)")
	tokenFlag := fs.String("token", "", "Bearer token (env GBOT_INBOX_TOKEN)")
	stateFlag := fs.String("state", "", "Cursor state file (default ~/.config/grokbot-go/inbox-cursor.json)")
	ackFlag := fs.String("ack", "", "Acknowledge a message id: advance the cursor to it and exit")
	_ = fs.Bool("json", false, "Output JSON lines (always on; accepted for parity)")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(rest) > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go inbox [--url <base>] [--token <t>] [--state <path>] [--ack <id>] [--json]")
		return 2
	}

	statePath := strings.TrimSpace(*stateFlag)
	if statePath == "" {
		statePath, err = DefaultInboxStatePath()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}

	ackSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "ack" {
			ackSet = true
		}
	})

	st, err := loadInboxState(statePath)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if ackSet {
		st.Cursor = strings.TrimSpace(*ackFlag)
		st.Pending = ""
		if err := saveInboxState(statePath, st); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		return 0
	}

	base := inboxBaseURL(*urlFlag)
	if base == "" {
		fmt.Fprintln(opts.stderr(), "error: inbox URL not configured (pass --url or set GBOT_INBOX_URL)")
		return 1
	}
	token := inboxConfig(*tokenFlag, "GBOT_INBOX_TOKEN", "")

	endpoint := base + "/inbox?since=" + url.QueryEscape(st.Cursor)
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
		Messages []inboxMessage `json:"messages"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		fmt.Fprintf(opts.stderr(), "error: parse inbox response: %v\n", err)
		return 1
	}

	enc := json.NewEncoder(opts.stdout())
	for _, m := range page.Messages {
		if err := enc.Encode(m); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}
	if len(page.Messages) > 0 {
		st.Pending = page.Messages[len(page.Messages)-1].ID
		if err := saveInboxState(statePath, st); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}
	return 0
}
