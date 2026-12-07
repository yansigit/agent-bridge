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

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
	"agent-bridge/internal/grokbot"
)

// Options configures CLI execution (overrideable for testing).
type Options struct {
	Backend        string
	AuthPath       string
	AccountsPath   string
	ConfigPath     string
	Account        string
	WatchStatePath string
	WatchKey       string
	RoomsPath      string
	WatchInterval  time.Duration
	StreamBackoff  time.Duration
	Client         *grokbot.Client
	HTTPClient     *http.Client
	PollFunc       auth.PollerFunc
	PollTimeout    time.Duration
	PollEvery      time.Duration
	Now            func() time.Time
	Stdin          io.Reader
	Stdout         io.Writer
	Stderr         io.Writer
}

func (o *Options) stdin() io.Reader {
	if o.Stdin != nil {
		return o.Stdin
	}
	return os.Stdin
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

func (o *Options) accountsPath() (string, error) {
	if p := strings.TrimSpace(o.AccountsPath); p != "" {
		return p, nil
	}
	return auth.DefaultAccountsPath()
}

func (o *Options) resolveAccountAuthPath() (string, error) {
	accPath, err := o.accountsPath()
	if err != nil {
		return "", err
	}
	return auth.ResolveAccountAuthFile(accPath, o.Account)
}

func (o *Options) client() (*grokbot.Client, error) {
	if o.Client != nil {
		return o.Client, nil
	}
	var strat auth.Strategy
	var err error
	if strings.TrimSpace(o.Account) != "" {
		var accPath string
		accPath, err = o.accountsPath()
		if err != nil {
			return nil, err
		}
		strat, _, err = auth.StrategyForAccount(accPath, o.Account)
	} else {
		strat, err = auth.Auto()
	}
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

// extractGlobalAccountFlag extracts `--account <name>` / `--account=<name>` from args
// while preserving `admin automations --account` when used as a boolean flag.
func extractGlobalAccountFlag(args []string) (account string, hasAccount bool, rest []string, err error) {
	rest = make([]string, 0, len(args))
	var cmdTokens []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		isAdminAutomations := len(cmdTokens) >= 2 && cmdTokens[0] == "admin" && cmdTokens[1] == "automations"

		if strings.HasPrefix(arg, "--account=") || strings.HasPrefix(arg, "-account=") {
			_, val, _ := strings.Cut(arg, "=")
			if isAdminAutomations && (val == "true" || val == "false") {
				rest = append(rest, arg)
				continue
			}
			if strings.TrimSpace(val) == "" {
				return "", false, nil, fmt.Errorf("--account value must not be empty")
			}
			account = val
			hasAccount = true
			continue
		}

		if arg == "--account" || arg == "-account" {
			if isAdminAutomations {
				rest = append(rest, arg)
				continue
			}
			if i+1 >= len(args) {
				return "", false, nil, fmt.Errorf("flag needs an argument: %s", arg)
			}
			i++
			val := args[i]
			if strings.TrimSpace(val) == "" {
				return "", false, nil, fmt.Errorf("--account value must not be empty")
			}
			account = val
			hasAccount = true
			continue
		}

		rest = append(rest, arg)
		if arg == "" || arg[0] != '-' {
			cmdTokens = append(cmdTokens, arg)
		}
	}
	return account, hasAccount, rest, nil
}

// Run dispatches a CLI invocation and returns a process exit code.
func Run(ctx context.Context, args []string, opts Options) int {
	account, hasAccount, rest, err := extractGlobalAccountFlag(args)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}
	if hasAccount {
		opts.Account = account
	}

	if len(rest) == 0 {
		printUsage(opts.stderr())
		return 2
	}

	switch rest[0] {
	case "-h", "--help", "help":
		printUsage(opts.stdout())
		return 0
	case "login":
		return runLogin(ctx, rest[1:], opts)
	}

	if strings.TrimSpace(opts.Account) != "" && isKnownCommand(rest[0]) {
		if _, err := opts.resolveAccountAuthPath(); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}

	switch rest[0] {
	case "accounts":
		return runAccounts(rest[1:], opts)
	case "bots":
		return runBots(ctx, rest[1:], opts)
	case "send":
		return runSend(ctx, rest[1:], opts)
	case "post":
		return runPost(ctx, rest[1:], opts)
	case "inbox":
		return runInbox(ctx, rest[1:], opts)
	case "thread":
		return runThread(ctx, rest[1:], opts)
	case "watch":
		return runWatch(ctx, rest[1:], opts)
	case "room":
		return runRoom(ctx, rest[1:], opts)
	case "status":
		return runStatus(ctx, rest[1:], opts)
	case "computers":
		return runComputers(ctx, rest[1:], opts)
	case "sandbox":
		return runSandbox(ctx, rest[1:], opts)
	case "admin":
		return runAdmin(ctx, rest[1:], opts)
	case "store":
		return runStore(ctx, rest[1:], opts)
	case "agent":
		return runAgent(ctx, rest[1:], opts)
	case "usage":
		return runUsage(ctx, rest[1:], opts)
	case "team":
		return runTeam(ctx, rest[1:], opts)
	case "machine":
		return runMachine(ctx, rest[1:], opts)
	case "me":
		return runMe(ctx, rest[1:], opts)
	case "widget":
		return runWidget(ctx, rest[1:], opts)
	case "chat":
		return runChat(ctx, rest[1:], opts)
	case "template":
		return runTemplate(ctx, rest[1:], opts)
	case "settings":
		return runSettings(ctx, rest[1:], opts)
	case "slack":
		return runSlack(ctx, rest[1:], opts)
	case "onepassword":
		return runOnePassword(ctx, rest[1:], opts)
	case "vault":
		return runVault(ctx, rest[1:], opts)
	case "card":
		return runCard(ctx, rest[1:], opts)
	case "marketplace":
		return runMarketplace(ctx, rest[1:], opts)
	case "feedback":
		return runFeedback(ctx, rest[1:], opts)
	case "presence":
		return runPresence(ctx, rest[1:], opts)
	case "user":
		return runUser(ctx, rest[1:], opts)
	case "mcp":
		return runMcp(ctx, rest[1:], opts)
	case "plugin":
		return runPlugin(ctx, rest[1:], opts)
	case "canvas":
		return runCanvas(ctx, rest[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown command %q\n\n", rest[0])
		printUsage(opts.stderr())
		return 2
	}
}

func isKnownCommand(cmd string) bool {
	switch cmd {
	case "accounts", "bots", "send", "post", "inbox", "thread", "watch", "room", "status", "computers", "sandbox", "admin", "store", "agent", "usage", "team", "machine", "me", "widget", "chat", "template", "settings", "slack", "onepassword", "vault", "card", "marketplace", "feedback", "presence", "user", "mcp", "plugin", "canvas":
		return true
	default:
		return false
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go [--account <name>] <command> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global flags:")
	fmt.Fprintln(w, "  --account <name>              Select named account from registry (main, grok2, ...)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  accounts                      List known named accounts and auth files")
	fmt.Fprintln(w, "  login                         Sign in via Cursor PKCE browser flow")
	fmt.Fprintln(w, "  bots                          List account bots (name + id)")
	fmt.Fprintln(w, "  send [<bot-name>] <message>   Send a message to a bot (fire-and-forget; defaults to main agent)")
	fmt.Fprintln(w, "  post [--url <base>] [--token <t>] [--room <room>] [--thread <id>] <text...>   Post a message to the mailbox inbox (sender side; prints the message id)")
	fmt.Fprintln(w, "  inbox [--url <base>] [--token <t>] [--ack <id[,id...]>]   Fetch unread inbox messages as JSON lines, or ack message ids (mark read)")
	fmt.Fprintln(w, "  thread [<bot-name>]           Print recent messages in a bot's thread (defaults to main agent)")
	fmt.Fprintln(w, "  watch                         Poll or stream bot transcripts for new messages")
	fmt.Fprintln(w, "  room <subcommand>             Manage and message shared rooms (create, list, send, thread)")
	fmt.Fprintln(w, "  status <message-id>           Check delivery status of a sent message")
	fmt.Fprintln(w, "  computers                     List user computers registered on the account")
	fmt.Fprintln(w, "  sandbox [<bot-name>]          Inspect read-only sandbox state for a bot (defaults to main agent)")
	fmt.Fprintln(w, "  admin <subcommand>            Inspect bot definitions, todos, automations, skills, secrets, memory, plugins, capabilities, templates")
	fmt.Fprintln(w, "  store <subcommand>            Read, stat, or push files in the sandbox object store (list, put, stat, get, presign-read)")
	fmt.Fprintln(w, "  agent <subcommand>            Create and manage GrokBot agents (create, probe-create, update, delete, main, sessions)")
	fmt.Fprintln(w, "  usage <subcommand>            Show Grok Bot usage and billing (sand, plan, cycle, events, daily, limit)")
	fmt.Fprintln(w, "  team <subcommand>             List teams and team members (list, members)")
	fmt.Fprintln(w, "  machine <subcommand>          List sand machines and manage access, labels, and messages (list, access, trial, label, messages)")
	fmt.Fprintln(w, "  me [--team-id N] [--mobile] [--json]   Show the signed-in account identity (email, ids, team)")
	fmt.Fprintln(w, "  widget <subcommand>           Respond to, dismiss, or submit secrets for bot widgets (respond, dismiss, submit-secret)")
	fmt.Fprintln(w, "  chat <subcommand>             React to messages, interrupt runs, manage drafts, and upload/read attachments (react, interrupt, draft-send, draft-discard, attach-upload, attach-read)")
	fmt.Fprintln(w, "  template <subcommand>         Create, delete, and inspect templates (create, delete, visibility, activate-version, version, for-agent, export-policy, public, import-details, create-agent)")
	fmt.Fprintln(w, "  settings <subcommand>         Get or update user MCP and runtime settings (mcp get, mcp set, runtime update)")
	fmt.Fprintln(w, "  slack <subcommand>            Manage the Slack app for a bot (state, connect, install, reinstall, uninstall)")
	fmt.Fprintln(w, "  onepassword <subcommand>      Manage 1Password connections (state, begin, complete, sync, delete)")
	fmt.Fprintln(w, "  vault <subcommand>            Manage the form vault and submit/dismiss user forms (keys, list, upsert, delete, form)")
	fmt.Fprintln(w, "  card <subcommand>             Raise virtual card requests and list Stripe Link payment methods (raise, payment-methods)")
	fmt.Fprintln(w, "  marketplace <subcommand>      Browse public marketplace listings (list, get)")
	fmt.Fprintln(w, "  feedback <subcommand>         Vote on bot messages (vote)")
	fmt.Fprintln(w, "  presence <subcommand>         Report this CLI as a viewing client (report; not automatic)")
	fmt.Fprintln(w, "  user <subcommand>             Update account name and inspect the privacy mode (set-name, privacy)")
	fmt.Fprintln(w, "  mcp <subcommand>              List, read, and write MCP config, check HTTP MCP status, manage MCP OAuth, and use sand MCP tools (servers, config, plugin-config, check, oauth, tools)")
	fmt.Fprintln(w, "  plugin <subcommand>           Install, uninstall, update, and inspect user plugins (install, uninstall, update, effective)")
	fmt.Fprintln(w, "  canvas <subcommand>           List canvases and fetch canvas payloads (list, get)")
}

func runAccounts(args []string, opts Options) int {
	fs := flag.NewFlagSet("accounts", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go accounts [--json]")
		return 2
	}

	accountsPath, err := opts.accountsPath()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	entries, err := auth.ListAccounts(accountsPath)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), entries)
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tAUTH_FILE\tEXISTS\tUSER_ID")
	for _, e := range entries {
		fmt.Fprintf(tw, "%s\t%s\t%t\t%s\n", e.Name, e.AuthFile, e.Exists, nonEmptyOrDash(e.UserID))
	}
	_ = tw.Flush()
	return 0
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
	accountName := strings.TrimSpace(opts.Account)
	var accountsPath string
	if accountName != "" {
		var err error
		accountsPath, err = opts.accountsPath()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		targetPath, err = auth.ResolveOrAllocateAccountAuthFile(accountsPath, accountName)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	} else if targetPath == "" {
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
	if accountName != "" {
		if err := auth.RegisterAccount(accountsPath, accountName, targetPath); err != nil {
			fmt.Fprintf(opts.stderr(), "save account registry failed: %v\n", err)
			return 1
		}
	}

	who := auth.JWTSubject(toks.AccessToken)
	accountSuffix := ""
	if accountName != "" {
		accountSuffix = fmt.Sprintf(" (account %q)", accountName)
	}
	if who != "" {
		fmt.Fprintf(opts.stderr(), "Signed in as %s%s. Credentials saved to %s\n", who, accountSuffix, targetPath)
	} else {
		fmt.Fprintf(opts.stderr(), "Signed in%s. Credentials saved to %s\n", accountSuffix, targetPath)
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
	botFlag := fs.String("bot", "", "Bot name or agent ID (defaults to account's designated main agent)")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN / empty session)")
	msgIDFlag := fs.String("message-id", "", "Explicit message ID for idempotent retries")
	jsonOut := fs.Bool("json", false, "Output JSON")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	var botName, message string
	if explicitBot := strings.TrimSpace(*botFlag); explicitBot != "" {
		if len(rest) < 1 {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go send [--bot <name>] [<bot-name>] <message>")
			return 2
		}
		botName = explicitBot
		message = strings.Join(rest, " ")
	} else {
		switch len(rest) {
		case 0:
			fmt.Fprintln(opts.stderr(), "usage: gbot-go send [--bot <name>] <bot-name> <message>")
			return 2
		case 1:
			mainBot, ok, err := getMainAgent(opts)
			if err != nil {
				fmt.Fprintf(opts.stderr(), "error: %v\n", err)
				return 1
			}
			if !ok {
				fmt.Fprintln(opts.stderr(), "usage: gbot-go send <bot-name> <message>")
				return 2
			}
			botName = mainBot
			message = rest[0]
		default:
			botName = rest[0]
			message = strings.Join(rest[1:], " ")
		}
	}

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
	botFlag := fs.String("bot", "", "Bot name or agent ID (defaults to account's designated main agent)")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN / empty session)")
	limitFlag := fs.Uint("limit", 40, "Max transcript entries to fetch (1..100)")
	showAll := fs.Bool("all", false, "Include entries with empty text (e.g. spend-initiation)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botName, ok, err := resolveSingleBotArg(*botFlag, rest)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go thread [--bot <name>] [<bot-name>]")
		return 2
	}
	if !ok {
		botName, ok, err = getMainAgent(opts)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		if !ok {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go thread <bot-name>")
			return 2
		}
	}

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
