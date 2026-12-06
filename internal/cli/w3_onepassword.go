package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
)

const onePasswordRedactedSecret = "<redacted>"

func printOnePasswordUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go onepassword <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  state [--json]                                    Show 1Password connection and item state")
	fmt.Fprintln(w, "  begin (--file <json> | --stdin) [--show-secrets] [--json]   Begin a 1Password connection")
	fmt.Fprintln(w, "  complete (--file <json> | --stdin) [--show-secrets] [--json] Complete a 1Password connection")
	fmt.Fprintln(w, "  sync [--json]                                     Sync 1Password connections")
	fmt.Fprintln(w, "  delete <connection-id> --yes [--json]             Delete a 1Password connection")
}

func runOnePassword(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printOnePasswordUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printOnePasswordUsage(opts.stdout())
		return 0
	case "state":
		return runOnePasswordState(ctx, args[1:], opts)
	case "begin":
		return runOnePasswordBegin(ctx, args[1:], opts)
	case "complete":
		return runOnePasswordComplete(ctx, args[1:], opts)
	case "sync":
		return runOnePasswordSync(ctx, args[1:], opts)
	case "delete":
		return runOnePasswordDelete(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown onepassword subcommand %q\n\n", args[0])
		printOnePasswordUsage(opts.stderr())
		return 2
	}
}

func onePasswordSensitiveKey(name string) bool {
	l := strings.ToLower(name)
	for _, needle := range []string{"token", "secret", "code", "key", "password", "url", "ticket"} {
		if strings.Contains(l, needle) {
			return true
		}
	}
	return false
}

func redactOnePasswordMessage(m Message, showSecrets bool) Message {
	if m == nil {
		return nil
	}
	out := make(Message, len(m))
	for k, v := range m {
		out[k] = redactOnePasswordValue(k, v, showSecrets)
	}
	return out
}

func redactOnePasswordValue(key string, v any, showSecrets bool) any {
	switch x := v.(type) {
	case map[string]any:
		return redactOnePasswordMessage(x, showSecrets)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = redactOnePasswordValue(key, x[i], showSecrets)
		}
		return out
	case string:
		if onePasswordSensitiveKey(key) && !showSecrets {
			return onePasswordRedactedSecret
		}
		return x
	default:
		return v
	}
}

func runOnePasswordState(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("onepassword state", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go onepassword state [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetOnePasswordState(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactOnePasswordMessage(res, false)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	printMap(opts.stdout(), display)
	return 0
}

func runOnePasswordSync(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("onepassword sync", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go onepassword sync [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.SyncOnePasswordConnections(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactOnePasswordMessage(res, false)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "synced 1Password connections")
	printMap(opts.stdout(), display)
	return 0
}

func readOnePasswordRequest(filePath string, useStdin bool, stdin io.Reader) (Message, error) {
	return readSettingsRequest(filePath, useStdin, stdin)
}

func runOnePasswordBegin(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("onepassword begin", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	showSecrets := fs.Bool("show-secrets", false, "Show sensitive fields such as tokens, codes, keys and URLs")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go onepassword begin (--file <json> | --stdin) [--show-secrets] [--json]")
		return 2
	}
	req, err := readOnePasswordRequest(*fileFlag, *stdinFlag, opts.stdin())
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.BeginOnePasswordConnection(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactOnePasswordMessage(res, *showSecrets)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "began 1Password connection")
	printMap(opts.stdout(), display)
	return 0
}

func runOnePasswordComplete(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("onepassword complete", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	showSecrets := fs.Bool("show-secrets", false, "Show sensitive fields such as tokens, codes, keys and URLs")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go onepassword complete (--file <json> | --stdin) [--show-secrets] [--json]")
		return 2
	}
	req, err := readOnePasswordRequest(*fileFlag, *stdinFlag, opts.stdin())
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.CompleteOnePasswordConnection(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactOnePasswordMessage(res, *showSecrets)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "completed 1Password connection")
	printMap(opts.stdout(), display)
	return 0
}

func runOnePasswordDelete(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("onepassword delete", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	fs.Bool("yes", false, "Confirm deleting the 1Password connection")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(rest) != 1 || strings.TrimSpace(rest[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go onepassword delete <connection-id> --yes [--json]")
		return 2
	}
	yesSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "yes" {
			yesSet = true
		}
	})
	if !yesSet {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go onepassword delete <connection-id> --yes [--json] (--yes is required to delete)")
		return 2
	}

	connectionID := strings.TrimSpace(rest[0])
	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.DeleteOnePasswordConnection(ctx, connectionID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactOnePasswordMessage(res, false)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "deleted 1Password connection %s\n", connectionID)
	printMap(opts.stdout(), display)
	return 0
}
