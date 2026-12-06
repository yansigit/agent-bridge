package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"agent-bridge/internal/grokbot"
)

func printChatUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go chat <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  react <bot> <entry-id> <emoji> [--session <id>] [--json]")
	fmt.Fprintln(w, "  interrupt <bot> [--reason <text>] [--session <id>] [--json]")
	fmt.Fprintln(w, "  draft-send <bot> <entry-id> (--email-file <json> | --slack-file <json>) [--session <id>] [--json]")
	fmt.Fprintln(w, "  draft-discard <bot> <entry-id> [--session <id>] [--json]")
	fmt.Fprintln(w, "  attach-upload <bot> <local-file> [--name <file-name>] [--session <id>] [--chunk-size N] [--json]")
	fmt.Fprintln(w, "  attach-read <path> [--session <id>] [--chunk-size N] [-o <local-file>] [--json]")
}

func runChat(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printChatUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printChatUsage(opts.stdout())
		return 0
	case "react":
		return runChatReact(ctx, args[1:], opts)
	case "interrupt":
		return runChatInterrupt(ctx, args[1:], opts)
	case "draft-send":
		return runChatDraftSend(ctx, args[1:], opts)
	case "draft-discard":
		return runChatDraftDiscard(ctx, args[1:], opts)
	case "attach-upload":
		return runChatAttachUpload(ctx, args[1:], opts)
	case "attach-read":
		return runChatAttachRead(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown chat subcommand %q\n\n", args[0])
		printChatUsage(opts.stderr())
		return 2
	}
}

// chatBotAndRest splits positional args into a bot target and the remaining
// positional arguments, honoring an explicit --bot flag. want is the number of
// trailing positional arguments expected after the bot.
func chatBotAndRest(botFlag string, pos []string, want int) (string, []string, bool) {
	bf := strings.TrimSpace(botFlag)
	if bf != "" {
		if len(pos) != want {
			return "", nil, false
		}
		return bf, pos, true
	}
	if len(pos) != want+1 {
		return "", nil, false
	}
	return strings.TrimSpace(pos[0]), pos[1:], true
}

func runChatReact(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("chat react", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go chat react [--bot <name>] [--session <id>] [--json] <bot> <entry-id> <emoji>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, rest, ok := chatBotAndRest(*botFlag, pos, 2)
	if !ok || botTarget == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	entryID := strings.TrimSpace(rest[0])
	emoji := strings.TrimSpace(rest[1])
	if entryID == "" || emoji == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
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
	res, err := client.ReactToMessage(ctx, agent.AgentID, sessionID, entryID, emoji)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleWidgetAck(opts, res, "reaction sent", *jsonOut)
}

func runChatInterrupt(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("chat interrupt", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	reasonFlag := fs.String("reason", "", "Reason for interrupting the run")
	sessionFlag := fs.String("session", "", "Explicit session ID (omitted when not given)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go chat interrupt [--bot <name>] [--reason <text>] [--session <id>] [--json] <bot>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, _, ok := chatBotAndRest(*botFlag, pos, 0)
	if !ok || botTarget == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.InterruptRun(ctx, agent.AgentID, strings.TrimSpace(*sessionFlag), *reasonFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "had active run: %t\n", res.HadActiveRun)
	return 0
}

func runChatDraftSend(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("chat draft-send", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	emailFile := fs.String("email-file", "", "JSON file describing an email draft")
	slackFile := fs.String("slack-file", "", "JSON file describing a Slack draft")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go chat draft-send [--bot <name>] (--email-file <json> | --slack-file <json>) [--session <id>] [--json] <bot> <entry-id>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, rest, ok := chatBotAndRest(*botFlag, pos, 1)
	if !ok || botTarget == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	entryID := strings.TrimSpace(rest[0])
	if entryID == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	if (*emailFile != "") == (*slackFile != "") {
		fmt.Fprintln(opts.stderr(), "error: specify exactly one of --email-file or --slack-file")
		return 2
	}

	var email *grokbot.EmailDraft
	var slack *grokbot.SlackDraft
	path := strings.TrimSpace(*emailFile)
	kind := "email"
	if path == "" {
		path = strings.TrimSpace(*slackFile)
		kind = "slack"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error reading %s draft file %s: %v\n", kind, path, err)
		return 1
	}
	if kind == "email" {
		var doc grokbot.EmailDraft
		if err := json.Unmarshal(raw, &doc); err != nil {
			fmt.Fprintf(opts.stderr(), "error parsing email draft file %s: %v\n", path, err)
			return 2
		}
		email = &doc
	} else {
		var doc grokbot.SlackDraft
		if err := json.Unmarshal(raw, &doc); err != nil {
			fmt.Fprintf(opts.stderr(), "error parsing slack draft file %s: %v\n", path, err)
			return 2
		}
		slack = &doc
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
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
	res, err := client.SendDraft(ctx, agent.AgentID, sessionID, entryID, email, slack)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleWidgetAck(opts, res, "draft sent", *jsonOut)
}

func runChatDraftDiscard(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("chat draft-discard", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go chat draft-discard [--bot <name>] [--session <id>] [--json] <bot> <entry-id>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, rest, ok := chatBotAndRest(*botFlag, pos, 1)
	if !ok || botTarget == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	entryID := strings.TrimSpace(rest[0])
	if entryID == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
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
	res, err := client.DiscardDraft(ctx, agent.AgentID, sessionID, entryID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleWidgetAck(opts, res, "draft discarded", *jsonOut)
}
