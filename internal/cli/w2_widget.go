package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"agent-bridge/internal/grokbot"
)

func printWidgetUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go widget <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  respond <bot> <entry-id> --value <text> [--session <id>] [--json]")
	fmt.Fprintln(w, "  dismiss <bot> <entry-id> [--session <id>] [--json]")
	fmt.Fprintln(w, "  submit-secret <bot> <entry-id> (--value-stdin | --value-file <path>) [--session <id>] [--json]")
}

func runWidget(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printWidgetUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printWidgetUsage(opts.stdout())
		return 0
	case "respond":
		return runWidgetRespond(ctx, args[1:], opts)
	case "dismiss":
		return runWidgetDismiss(ctx, args[1:], opts)
	case "submit-secret":
		return runWidgetSubmitSecret(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown widget subcommand %q\n\n", args[0])
		printWidgetUsage(opts.stderr())
		return 2
	}
}

// widgetBotAndEntry splits positional args into bot and entry-id, honoring an
// explicit --bot flag. It returns ok=false when the argument count is wrong.
func widgetBotAndEntry(botFlag string, pos []string) (string, string, bool) {
	bf := strings.TrimSpace(botFlag)
	if bf != "" {
		if len(pos) != 1 {
			return "", "", false
		}
		return bf, strings.TrimSpace(pos[0]), true
	}
	if len(pos) != 2 {
		return "", "", false
	}
	return strings.TrimSpace(pos[0]), strings.TrimSpace(pos[1]), true
}

func handleWidgetAck(opts Options, res grokbot.AckResult, successMsg string, jsonOut bool) int {
	if res.Refusal != nil && (res.Refusal.FailureCode != "" || res.Refusal.Message != "") {
		if res.Refusal.FailureCode != "" {
			fmt.Fprintf(opts.stderr(), "refused [%s]: %s\n", res.Refusal.FailureCode, res.Refusal.Message)
		} else {
			fmt.Fprintf(opts.stderr(), "refused: %s\n", res.Refusal.Message)
		}
		return 1
	}
	if !res.Accepted {
		fmt.Fprintln(opts.stderr(), "not accepted")
		return 1
	}
	if jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), successMsg)
	return 0
}

func runWidgetRespond(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("widget respond", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	valueFlag := fs.String("value", "", "Widget response value")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, entryID, ok := widgetBotAndEntry(*botFlag, pos)
	if !ok || botTarget == "" || entryID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go widget respond [--bot <name>] --value <text> [--session <id>] [--json] <bot> <entry-id>")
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
	res, err := client.RespondWidget(ctx, agent.AgentID, sessionID, entryID, *valueFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleWidgetAck(opts, res, "widget response accepted", *jsonOut)
}

func runWidgetDismiss(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("widget dismiss", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, entryID, ok := widgetBotAndEntry(*botFlag, pos)
	if !ok || botTarget == "" || entryID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go widget dismiss [--bot <name>] [--session <id>] [--json] <bot> <entry-id>")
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
	res, err := client.DismissWidget(ctx, agent.AgentID, sessionID, entryID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleWidgetAck(opts, res, "widget dismissed", *jsonOut)
}

func runWidgetSubmitSecret(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("widget submit-secret", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	valueStdin := fs.Bool("value-stdin", false, "Read secret value from stdin")
	valueFile := fs.String("value-file", "", "Read secret value from a file")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, entryID, ok := widgetBotAndEntry(*botFlag, pos)
	if !ok || botTarget == "" || entryID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go widget submit-secret [--bot <name>] (--value-stdin | --value-file <path>) [--session <id>] [--json] <bot> <entry-id>")
		return 2
	}
	if *valueStdin == (*valueFile != "") {
		fmt.Fprintln(opts.stderr(), "error: specify exactly one of --value-stdin or --value-file")
		return 2
	}

	var raw []byte
	if *valueStdin {
		raw, err = io.ReadAll(opts.stdin())
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading secret from stdin: %v\n", err)
			return 1
		}
	} else {
		raw, err = os.ReadFile(*valueFile)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading secret file %s: %v\n", *valueFile, err)
			return 1
		}
	}
	value := strings.TrimSuffix(string(raw), "\n")
	value = strings.TrimSuffix(value, "\r")
	if value == "" {
		fmt.Fprintln(opts.stderr(), "error: secret value is required (use --value-stdin or --value-file)")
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
	res, err := client.SubmitSecret(ctx, agent.AgentID, sessionID, entryID, value)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleWidgetAck(opts, res, "secret submitted", *jsonOut)
}
