package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"agent-bridge/internal/grokbot"
)

func printVaultUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go vault <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  keys [--json]                                                    List form vault key names")
	fmt.Fprintln(w, "  list [--show-values] [--json]                                    List form vault entries (values redacted by default)")
	fmt.Fprintln(w, "  upsert (--file <json> | --stdin) [--json]                        Create or update a form vault entry")
	fmt.Fprintln(w, "  delete <entry-id> --yes [--json]                                 Delete a form vault entry")
	fmt.Fprintln(w, "  form submit <bot> <entry-id> (--file <json> | --stdin) [--session <id>] [--platform <enum>] [--json]")
	fmt.Fprintln(w, "  form dismiss <bot> <entry-id> [--session <id>] [--mode <enum>] [--platform <enum>] [--json]")
}

func runVault(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printVaultUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printVaultUsage(opts.stdout())
		return 0
	case "keys":
		return runVaultKeys(ctx, args[1:], opts)
	case "list":
		return runVaultList(ctx, args[1:], opts)
	case "upsert":
		return runVaultUpsert(ctx, args[1:], opts)
	case "delete":
		return runVaultDelete(ctx, args[1:], opts)
	case "form":
		return runVaultForm(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown vault subcommand %q\n\n", args[0])
		printVaultUsage(opts.stderr())
		return 2
	}
}

func runVaultForm(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault form <submit|dismiss> [flags] [args]")
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printVaultUsage(opts.stdout())
		return 0
	case "submit":
		return runVaultFormSubmit(ctx, args[1:], opts)
	case "dismiss":
		return runVaultFormDismiss(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown vault form subcommand %q\n\n", args[0])
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault form <submit|dismiss> [flags] [args]")
		return 2
	}
}

func runVaultKeys(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("vault keys", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault keys [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListFormVaultKeys(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	keys, _ := res["keys"].([]any)
	if len(keys) == 0 {
		fmt.Fprintln(opts.stdout(), "(no vault keys)")
		return 0
	}
	for _, raw := range keys {
		key, _ := raw.(map[string]any)
		name, _ := key["extra_key"].(string)
		if name != "" {
			fmt.Fprintln(opts.stdout(), name)
		}
	}
	return 0
}

func runVaultList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("vault list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	showValues := fs.Bool("show-values", false, "Show sensitive vault values")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault list [--show-values] [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListFormVaultEntries(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *showValues {
		if *jsonOut {
			writeJSON(opts.stdout(), res)
			return 0
		}
		printMap(opts.stdout(), res)
		return 0
	}
	if *jsonOut {
		writeJSON(opts.stdout(), redactSensitive(res))
		return 0
	}
	entries, _ := res["entries"].([]any)
	if len(entries) == 0 {
		fmt.Fprintln(opts.stdout(), "(no vault entries)")
		return 0
	}
	printMap(opts.stdout(), redactMap(res))
	return 0
}

func runVaultUpsert(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("vault upsert", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request from stdin")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault upsert (--file <json> | --stdin) [--json]")
		return 2
	}
	req, err := readSettingsRequest(*fileFlag, *stdinFlag, opts.stdin())
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.UpsertFormVaultEntry(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), redactSensitive(res))
		return 0
	}
	fmt.Fprintln(opts.stdout(), "upserted form vault entry")
	return 0
}

func runVaultDelete(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("vault delete", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	yes := fs.Bool("yes", false, "Confirm deletion")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault delete <entry-id> --yes [--json]")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault delete <entry-id> --yes [--json] (--yes is required to delete)")
		return 2
	}
	entryID := strings.TrimSpace(pos[0])

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.DeleteFormVaultEntry(ctx, Message{"entry_id": entryID})
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "deleted form vault entry %s\n", entryID)
	return 0
}

func parseFormPlatform(s string) (int32, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "unspecified", "grok_bot_user_form_client_platform_unspecified":
		return 0, true
	case "desktop", "grok_bot_user_form_client_platform_desktop":
		return 1, true
	case "ios", "grok_bot_user_form_client_platform_ios":
		return 2, true
	case "android", "grok_bot_user_form_client_platform_android":
		return 3, true
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	if err != nil {
		return 0, false
	}
	return int32(n), true
}

func parseFormDismissMode(s string) (int32, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "unspecified", "grok_bot_user_form_dismiss_mode_unspecified":
		return 0, true
	case "dismissed", "grok_bot_user_form_dismiss_mode_dismissed":
		return 1, true
	case "escalated", "grok_bot_user_form_dismiss_mode_escalated":
		return 2, true
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	if err != nil {
		return 0, false
	}
	return int32(n), true
}

func runVaultFormSubmit(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("vault form submit", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	fileFlag := fs.String("file", "", "JSON values file")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON values from stdin")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	platformFlag := fs.String("platform", "", "Client platform (0..3 or desktop/ios/android)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, entryID, ok := widgetBotAndEntry(*botFlag, pos)
	if !ok || botTarget == "" || entryID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault form submit [--bot <name>] <bot> <entry-id> (--file <json> | --stdin) [--session <id>] [--platform <enum>] [--json]")
		return 2
	}
	values, err := readSettingsRequest(*fileFlag, *stdinFlag, opts.stdin())
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}
	var platform int32
	if templateFlagSet(fs, "platform") {
		var ok bool
		platform, ok = parseFormPlatform(*platformFlag)
		if !ok {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go vault form submit <bot> <entry-id> (--file <json> | --stdin) [--session <id>] [--platform <enum>] [--json] (platform must be 0..3 or desktop/ios/android)")
			return 2
		}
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
	req := Message{
		"agent_id":   agent.AgentID,
		"entry_id":   entryID,
		"values":     values,
		"session_id": sessionID,
	}
	if platform != 0 {
		req["platform"] = platform
	}
	res, err := client.SubmitUserForm(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleFormAck(opts, res, "form submitted", *jsonOut)
}

func runVaultFormDismiss(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("vault form dismiss", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	modeFlag := fs.String("mode", "", "Dismiss mode (0..2 or dismissed/escalated)")
	platformFlag := fs.String("platform", "", "Client platform (0..3 or desktop/ios/android)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, entryID, ok := widgetBotAndEntry(*botFlag, pos)
	if !ok || botTarget == "" || entryID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go vault form dismiss [--bot <name>] <bot> <entry-id> [--session <id>] [--mode <enum>] [--platform <enum>] [--json]")
		return 2
	}
	var mode, platform int32
	if templateFlagSet(fs, "mode") {
		var ok bool
		mode, ok = parseFormDismissMode(*modeFlag)
		if !ok {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go vault form dismiss <bot> <entry-id> [--session <id>] [--mode <enum>] [--platform <enum>] [--json] (mode must be 0..2 or dismissed/escalated)")
			return 2
		}
	}
	if templateFlagSet(fs, "platform") {
		var ok bool
		platform, ok = parseFormPlatform(*platformFlag)
		if !ok {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go vault form dismiss <bot> <entry-id> [--session <id>] [--mode <enum>] [--platform <enum>] [--json] (platform must be 0..3 or desktop/ios/android)")
			return 2
		}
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
	req := Message{
		"agent_id":   agent.AgentID,
		"entry_id":   entryID,
		"session_id": sessionID,
	}
	if mode != 0 {
		req["mode"] = mode
	}
	if platform != 0 {
		req["platform"] = platform
	}
	res, err := client.DismissUserForm(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	return handleFormAck(opts, res, "form dismissed", *jsonOut)
}

func handleFormAck(opts Options, res grokbot.Message, successMsg string, jsonOut bool) int {
	if refusal, ok := res["refusal"].(map[string]any); ok && refusal != nil {
		code, _ := refusal["failure_code"].(string)
		message, _ := refusal["message"].(string)
		if code != "" || message != "" {
			if code != "" {
				fmt.Fprintf(opts.stderr(), "refused [%s]: %s\n", code, message)
			} else {
				fmt.Fprintf(opts.stderr(), "refused: %s\n", message)
			}
			return 1
		}
	}
	accepted, _ := res["accepted"].(bool)
	if !accepted {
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
