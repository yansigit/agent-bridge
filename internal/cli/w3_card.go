package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
)

const cardRedactedSecret = "<redacted; pass --show-secrets>"

func printCardUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go card <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  raise (--file <json>) [--show-secrets] [--json]   Raise a virtual card request (approval stays in the app)")
	fmt.Fprintln(w, "  payment-methods [--show-secrets] [--json]         List Stripe Link payment methods")
}

func runCard(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printCardUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printCardUsage(opts.stdout())
		return 0
	case "raise":
		return runCardRaise(ctx, args[1:], opts)
	case "payment-methods":
		return runCardPaymentMethods(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown card subcommand %q\n\n", args[0])
		printCardUsage(opts.stderr())
		return 2
	}
}

func cardSensitiveKey(name string) bool {
	l := strings.ToLower(name)
	for _, needle := range []string{"number", "cvc", "cvv", "token", "secret", "pan", "url"} {
		if strings.Contains(l, needle) {
			return true
		}
	}
	return false
}

func redactCardMessage(m Message, showSecrets bool) Message {
	if m == nil {
		return nil
	}
	out := make(Message, len(m))
	for k, v := range m {
		out[k] = redactCardValue(k, v, showSecrets)
	}
	return out
}

func redactCardValue(key string, v any, showSecrets bool) any {
	switch x := v.(type) {
	case map[string]any:
		return redactCardMessage(x, showSecrets)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = redactCardValue(key, x[i], showSecrets)
		}
		return out
	case string:
		if cardSensitiveKey(key) && !showSecrets {
			return cardRedactedSecret
		}
		return x
	default:
		return v
	}
}

func runCardRaise(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("card raise", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	showSecrets := fs.Bool("show-secrets", false, "Show sensitive fields such as card numbers, tokens, and URLs")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 || strings.TrimSpace(*fileFlag) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go card raise (--file <json>) [--show-secrets] [--json]")
		return 2
	}
	req, err := readJSONObjectFile(*fileFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.RaiseVirtualCard(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactCardMessage(res, *showSecrets)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "raised virtual card request (approval stays in the app)")
	printMap(opts.stdout(), display)
	return 0
}

func runCardPaymentMethods(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("card payment-methods", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	showSecrets := fs.Bool("show-secrets", false, "Show sensitive fields such as card numbers, tokens, and URLs")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go card payment-methods [--show-secrets] [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListStripeLinkPaymentMethods(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	display := redactCardMessage(res, *showSecrets)
	if *jsonOut {
		writeJSON(opts.stdout(), display)
		return 0
	}
	printMap(opts.stdout(), display)
	return 0
}
