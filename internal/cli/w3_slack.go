package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
)

const slackRedactedSecret = "<redacted; pass --show-secrets>"
const slackRedactedURL = "<redacted; pass --show-url>"

func printSlackUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go slack <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  state <bot> [--show-secrets] [--json]        Show Slack install state for a bot")
	fmt.Fprintln(w, "  connect <bot> [--show-url] [--json]          Start the Slack connect flow")
	fmt.Fprintln(w, "  install <bot> [--file <json>] [--show-secrets] [--json]   Install the Slack app")
	fmt.Fprintln(w, "  reinstall <bot> [--show-secrets] [--json]    Reinstall or update the Slack app")
	fmt.Fprintln(w, "  uninstall <bot> --yes [--json]               Uninstall the Slack app")
}

func runSlack(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printSlackUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printSlackUsage(opts.stdout())
		return 0
	case "state":
		return runSlackState(ctx, args[1:], opts)
	case "connect":
		return runSlackConnect(ctx, args[1:], opts)
	case "install":
		return runSlackInstall(ctx, args[1:], opts)
	case "reinstall":
		return runSlackReinstall(ctx, args[1:], opts)
	case "uninstall":
		return runSlackUninstall(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown slack subcommand %q\n\n", args[0])
		printSlackUsage(opts.stderr())
		return 2
	}
}

func slackSensitiveKey(name string) bool {
	l := strings.ToLower(name)
	return strings.Contains(l, "token") || strings.Contains(l, "secret") ||
		strings.Contains(l, "code") || strings.Contains(l, "url")
}

func slackURLKey(name string) bool {
	return strings.Contains(strings.ToLower(name), "url")
}

// redactSlackMessage returns a deep copy of m with sensitive string fields
// replaced. Secrets (token/secret/code) are revealed by showSecrets, URLs by
// showURL (or showSecrets, which reveals everything).
func redactSlackMessage(m Message, showSecrets, showURL bool, urlRedaction string) Message {
	out := make(Message, len(m))
	for k, v := range m {
		out[k] = redactSlackValue(k, v, showSecrets, showURL, urlRedaction)
	}
	return out
}

func redactSlackValue(key string, v any, showSecrets, showURL bool, urlRedaction string) any {
	switch x := v.(type) {
	case map[string]any:
		return redactSlackMessage(x, showSecrets, showURL, urlRedaction)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = redactSlackValue(key, x[i], showSecrets, showURL, urlRedaction)
		}
		return out
	case string:
		if slackURLKey(key) {
			if showURL || showSecrets {
				return x
			}
			return urlRedaction
		}
		if slackSensitiveKey(key) && !showSecrets {
			return slackRedactedSecret
		}
		return x
	default:
		return v
	}
}

func resolveSlackBot(args []string, fs *flag.FlagSet, opts Options, usage string) (string, int) {
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return "", 2
	}
	botName, ok, err := resolveSingleBotArg("", pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), usage)
		return "", 2
	}
	if !ok {
		fmt.Fprintln(opts.stderr(), usage)
		return "", 2
	}
	return botName, 0
}

func runSlackState(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("slack state", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	showSecrets := fs.Bool("show-secrets", false, "Show sensitive fields such as OAuth URLs")
	botName, code := resolveSlackBot(args, fs, opts, "usage: gbot-go slack state <bot> [--show-secrets] [--json]")
	if code != 0 {
		return code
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
	res, err := client.GetSlackInstallState(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactSlackMessage(res, *showSecrets, false, slackRedactedSecret)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	printMap(opts.stdout(), display)
	return 0
}

func runSlackConnect(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("slack connect", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	showURL := fs.Bool("show-url", false, "Show the Slack connect URL")
	botName, code := resolveSlackBot(args, fs, opts, "usage: gbot-go slack connect <bot> [--show-url] [--json]")
	if code != 0 {
		return code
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
	res, err := client.StartSlackConnect(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactSlackMessage(res, false, *showURL, slackRedactedURL)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "started Slack connect for %s\n", agent.AgentID)
	printMap(opts.stdout(), display)
	return 0
}

func runSlackInstall(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("slack install", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	jsonOut := fs.Bool("json", false, "Output JSON")
	showSecrets := fs.Bool("show-secrets", false, "Show sensitive fields such as OAuth URLs")
	botName, code := resolveSlackBot(args, fs, opts, "usage: gbot-go slack install <bot> [--file <json>] [--show-secrets] [--json]")
	if code != 0 {
		return code
	}

	req := Message{}
	if strings.TrimSpace(*fileFlag) != "" {
		values, err := readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
		for k, v := range values {
			req[k] = v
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
	req["agent_id"] = agent.AgentID

	res, err := client.InstallSlackApp(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactSlackMessage(res, *showSecrets, false, slackRedactedSecret)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "install requested for %s\n", agent.AgentID)
	printMap(opts.stdout(), display)
	return 0
}

func runSlackReinstall(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("slack reinstall", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	showSecrets := fs.Bool("show-secrets", false, "Show sensitive fields such as OAuth URLs")
	botName, code := resolveSlackBot(args, fs, opts, "usage: gbot-go slack reinstall <bot> [--show-secrets] [--json]")
	if code != 0 {
		return code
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
	res, err := client.ReinstallSlackApp(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactSlackMessage(res, *showSecrets, false, slackRedactedSecret)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "reinstall requested for %s\n", agent.AgentID)
	printMap(opts.stdout(), display)
	return 0
}

func runSlackUninstall(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("slack uninstall", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	fs.Bool("yes", false, "Confirm uninstalling the Slack app")
	botName, code := resolveSlackBot(args, fs, opts, "usage: gbot-go slack uninstall <bot> --yes [--json]")
	if code != 0 {
		return code
	}
	yesSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "yes" {
			yesSet = true
		}
	})
	if !yesSet {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go slack uninstall <bot> --yes [--json] (--yes is required to uninstall)")
		return 2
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
	res, err := client.UninstallSlackApp(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "uninstalled Slack app for %s\n", agent.AgentID)
	printMap(opts.stdout(), res)
	return 0
}
