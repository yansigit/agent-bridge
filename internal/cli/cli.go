// Package cli implements the gbot-go command-line interface.
package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"gbot-go/internal/auth"
	"gbot-go/internal/connect"
	"gbot-go/internal/grokbot"
)

// Options configures CLI execution (overrideable for testing).
type Options struct {
	Backend        string
	AuthPath       string
	WatchStatePath string
	RoomsPath      string
	WatchInterval  time.Duration
	StreamBackoff  time.Duration
	Client         *grokbot.Client
	HTTPClient     *http.Client
	PollFunc       auth.PollerFunc
	PollTimeout    time.Duration
	PollEvery      time.Duration
	Now            func() time.Time
	Stdout         io.Writer
	Stderr         io.Writer
}

func (o *Options) stdout() io.Writer {
	if o.Stdout != nil {
		return o.Stdout
	}
	return os.Stdout
}

func (o *Options) stderr() io.Writer {
	if o.Stderr != nil {
		return o.Stderr
	}
	return os.Stderr
}

func (o *Options) backend() string {
	if strings.TrimSpace(o.Backend) != "" {
		return strings.TrimSpace(o.Backend)
	}
	if env := strings.TrimSpace(os.Getenv("GROKBOT_BACKEND")); env != "" {
		return env
	}
	return connect.DefaultBackend
}

func (o *Options) client() (*grokbot.Client, error) {
	if o.Client != nil {
		return o.Client, nil
	}
	strat, err := auth.Auto()
	if err != nil {
		return nil, err
	}
	rpc := connect.NewClient(strat)
	rpc.BaseURL = o.backend()
	if o.HTTPClient != nil {
		rpc.HTTP = o.HTTPClient
	}
	return grokbot.NewClient(rpc), nil
}

// Run dispatches a CLI invocation and returns a process exit code.
func Run(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printUsage(opts.stderr())
		return 2
	}

	switch args[0] {
	case "-h", "--help", "help":
		printUsage(opts.stdout())
		return 0
	case "login":
		return runLogin(ctx, args[1:], opts)
	case "bots":
		return runBots(ctx, args[1:], opts)
	case "send":
		return runSend(ctx, args[1:], opts)
	case "thread":
		return runThread(ctx, args[1:], opts)
	case "watch":
		return runWatch(ctx, args[1:], opts)
	case "room":
		return runRoom(ctx, args[1:], opts)
	case "status":
		return runStatus(ctx, args[1:], opts)
	case "computers":
		return runComputers(ctx, args[1:], opts)
	case "sandbox":
		return runSandbox(ctx, args[1:], opts)
	case "admin":
		return runAdmin(ctx, args[1:], opts)
	case "store":
		return runStore(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown command %q\n\n", args[0])
		printUsage(opts.stderr())
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go <command> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  login                         Sign in via Cursor PKCE browser flow")
	fmt.Fprintln(w, "  bots                          List account bots (name + id)")
	fmt.Fprintln(w, "  send <bot-name> <message>     Send a message to a bot (fire-and-forget)")
	fmt.Fprintln(w, "  thread <bot-name>             Print recent messages in a bot's thread")
	fmt.Fprintln(w, "  watch                         Poll or stream bot transcripts for new messages")
	fmt.Fprintln(w, "  room <subcommand>             Manage and message shared rooms (create, list, send, thread)")
	fmt.Fprintln(w, "  status <message-id>           Check delivery status of a sent message")
	fmt.Fprintln(w, "  computers                     List user computers registered on the account")
	fmt.Fprintln(w, "  sandbox <bot-name>            Inspect read-only sandbox state for a bot")
	fmt.Fprintln(w, "  admin <subcommand>            Inspect bot definitions, todos, automations, skills, secrets, memory, plugins, capabilities, templates")
	fmt.Fprintln(w, "  store <subcommand>            List or push files in the sandbox object store (list, put)")
}

func runLogin(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	timeoutSec := fs.Int("timeout", int(auth.DefaultPollTimeout.Seconds()), "Seconds to wait for browser sign-in")
	printToken := fs.Bool("print-token", false, "Print access JWT to stdout after sign-in")
	_ = fs.Bool("no-open", false, "Do not open a browser automatically (accepted for parity; URL is always printed)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	targetPath := opts.AuthPath
	if targetPath == "" {
		var err error
		targetPath, err = auth.ConfigAuthPath()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}

	verifier, challenge, err := auth.NewPKCEPair()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	loginID, err := auth.NewUUIDv4()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	url := auth.LoginURL(challenge, loginID)
	fmt.Fprintln(opts.stdout(), "Open this URL in a browser to sign in with Cursor:")
	fmt.Fprintln(opts.stdout())
	fmt.Fprintln(opts.stdout(), url)
	fmt.Fprintln(opts.stdout())

	timeout := opts.PollTimeout
	if timeout <= 0 {
		if *timeoutSec <= 0 {
			timeout = auth.DefaultPollTimeout
		} else {
			timeout = time.Duration(*timeoutSec) * time.Second
		}
	}
	interval := opts.PollEvery
	if interval <= 0 {
		interval = auth.DefaultPollInterval
	}
	fmt.Fprintf(opts.stderr(), "Waiting for approval (timeout %ds)...\n", int(timeout.Seconds()))

	poller := opts.PollFunc
	if poller == nil {
		httpClient := opts.HTTPClient
		if httpClient == nil {
			httpClient = &http.Client{Timeout: 20 * time.Second}
		}
		backend := opts.backend()
		poller = func(ctx context.Context, id, ver string) (*auth.Tokens, error) {
			return auth.PollOnce(ctx, httpClient, backend, id, ver)
		}
	}

	toks, err := auth.WaitForTokens(ctx, loginID, verifier, timeout, interval, poller)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "login failed: %v\n", err)
		return 1
	}
	if err := auth.SaveTokens(targetPath, *toks); err != nil {
		fmt.Fprintf(opts.stderr(), "save credentials failed: %v\n", err)
		return 1
	}

	who := auth.JWTSubject(toks.AccessToken)
	if who != "" {
		fmt.Fprintf(opts.stderr(), "Signed in as %s. Credentials saved to %s\n", who, targetPath)
	} else {
		fmt.Fprintf(opts.stderr(), "Signed in. Credentials saved to %s\n", targetPath)
	}
	if *printToken {
		fmt.Fprintln(opts.stdout(), toks.AccessToken)
	}
	return 0
}

func runBots(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("bots", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	includeTeam := fs.Bool("include-team", false, "Include team agents")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agents, err := client.ListAgents(ctx, *includeTeam)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		enc := json.NewEncoder(opts.stdout())
		enc.SetIndent("", "  ")
		_ = enc.Encode(agents)
		return 0
	}

	if len(agents) == 0 {
		fmt.Fprintln(opts.stdout(), "No bots found.")
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tID\tHARNESS")
	for _, a := range agents {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", a.Name, a.AgentID, a.Harness)
	}
	_ = tw.Flush()
	return 0
}

func runSend(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN / empty session)")
	msgIDFlag := fs.String("message-id", "", "Explicit message ID for idempotent retries")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) < 2 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go send <bot-name> <message>")
		return 2
	}
	botName := rest[0]
	message := strings.Join(rest[1:], " ")

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botName)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	sessionID := *sessionFlag
	if sessionID == "" {
		sessionID, err = client.EnsureSession(ctx, agent.AgentID)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error resolving session: %v\n", err)
			return 1
		}
	}

	receipt, err := client.SendMessage(ctx, agent.AgentID, sessionID, message, *msgIDFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		enc := json.NewEncoder(opts.stdout())
		enc.SetIndent("", "  ")
		_ = enc.Encode(receipt)
		return 0
	}
	fmt.Fprintln(opts.stdout(), receipt.MessageID)
	return 0
}

func runThread(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("thread", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN / empty session)")
	limitFlag := fs.Uint("limit", 40, "Max transcript entries to fetch (1..100)")
	showAll := fs.Bool("all", false, "Include entries with empty text (e.g. spend-initiation)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) != 1 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go thread <bot-name>")
		return 2
	}
	botName := rest[0]

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botName)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	sessionID := *sessionFlag
	if sessionID == "" {
		sessionID, err = client.EnsureSession(ctx, agent.AgentID)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error resolving session: %v\n", err)
			return 1
		}
	}

	page, err := client.ListTranscriptEntries(ctx, agent.AgentID, sessionID, uint32(*limitFlag), nil)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	renderTranscript(opts.stdout(), page.Entries, *showAll, *jsonOut)
	return 0
}

func renderTranscript(w io.Writer, rawEntries []grokbot.TranscriptEntry, showAll, jsonOut bool) {
	entries := make([]grokbot.PublicEntry, 0, len(rawEntries))
	for _, raw := range rawEntries {
		pub := grokbot.ExtractPublicEntry(raw)
		if !showAll && strings.TrimSpace(pub.Text) == "" {
			continue
		}
		entries = append(entries, pub)
	}

	if jsonOut {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(entries)
		return
	}

	if len(entries) == 0 {
		fmt.Fprintln(w, "(no messages)")
		return
	}

	for _, e := range entries {
		fmt.Fprintf(w, "[%s] %s\n", entrySender(e), e.Text)
	}
}

func entrySender(e grokbot.PublicEntry) string {
	if e.Role != "" {
		return e.Role
	}
	if e.EntryKind != "" {
		return e.EntryKind
	}
	return "unknown"
}
