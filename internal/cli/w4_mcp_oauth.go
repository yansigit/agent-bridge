package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
)

func printMcpOAuthUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go mcp oauth <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  complete (--file <json> | --stdin) [--show-url] [--json]   Complete an MCP OAuth authorization flow")
	fmt.Fprintln(w, "  delete-account --server-id N --account-key <k> --yes [--json]   Delete an MCP OAuth account")
	fmt.Fprintln(w, "  delete-token (--file <json> | --server-url <url> [--account-key <k>]) --yes [--json]   Delete an MCP OAuth token")
	fmt.Fprintln(w, "  rename --server-id N --account-key <k> --new-account-key <k> [--json]   Rename an MCP OAuth account")
	fmt.Fprintln(w, "  validate (--file <json> | --server-url <url>...) [--json]   Validate MCP OAuth tokens")
}

func runMcpOAuth(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printMcpOAuthUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printMcpOAuthUsage(opts.stdout())
		return 0
	case "complete":
		return runMcpOAuthComplete(ctx, args[1:], opts)
	case "delete-account":
		return runMcpOAuthDeleteAccount(ctx, args[1:], opts)
	case "delete-token":
		return runMcpOAuthDeleteToken(ctx, args[1:], opts)
	case "rename":
		return runMcpOAuthRename(ctx, args[1:], opts)
	case "validate":
		return runMcpOAuthValidate(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown mcp oauth subcommand %q\n\n", args[0])
		printMcpOAuthUsage(opts.stderr())
		return 2
	}
}

func runMcpOAuthComplete(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp oauth complete", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	showURL := fs.Bool("show-url", false, "Show the post-auth return URL in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth complete (--file <json> | --stdin) [--show-url] [--json]")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth complete (--file <json> | --stdin) [--show-url] [--json] (choose exactly one of --file or --stdin)")
		return 2
	}

	var req Message
	var err error
	if hasFile {
		req, err = readJSONObjectFile(*fileFlag)
	} else {
		req, err = readJSONObjectReader(opts.stdin(), "stdin")
	}
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	stateID := strings.TrimSpace(messageString(req, "state_id"))
	authCode := strings.TrimSpace(messageString(req, "authorization_code"))
	if stateID == "" || authCode == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth complete (--file <json> | --stdin) [--show-url] [--json] (state_id and authorization_code are required)")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.CompleteMcpOAuth(ctx, stateID, authCode)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res = redactMcpOAuthComplete(res, *showURL)

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	out := opts.stdout()
	fmt.Fprintf(out, "completed MCP OAuth for account %s\n", messageString(res, "account_key"))
	fmt.Fprintf(out, "post_auth_return_url: %s\n", messageString(res, "post_auth_return_url"))
	return 0
}

func runMcpOAuthDeleteAccount(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp oauth delete-account", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	serverIDFlag := fs.Int("server-id", 0, "MCP server ID")
	accountKeyFlag := fs.String("account-key", "", "OAuth account key")
	yes := fs.Bool("yes", false, "Confirm deleting the MCP OAuth account")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth delete-account --server-id N --account-key <k> --yes [--json]")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth delete-account --server-id N --account-key <k> --yes [--json] (--yes is required; it deletes the MCP OAuth account)")
		return 2
	}
	serverID := *serverIDFlag
	accountKey := strings.TrimSpace(*accountKeyFlag)
	if serverID <= 0 || accountKey == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth delete-account --server-id N --account-key <k> --yes [--json] (server-id must be positive and account-key must be non-empty)")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.DeleteMcpOAuthAccount(ctx, int32(serverID), accountKey)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "deleted MCP OAuth account")
	return 0
}

func runMcpOAuthDeleteToken(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp oauth delete-token", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	serverURLFlag := fs.String("server-url", "", "MCP server URL")
	accountKeyFlag := fs.String("account-key", "", "OAuth account key")
	yes := fs.Bool("yes", false, "Confirm deleting the MCP OAuth token")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth delete-token (--file <json> | --server-url <url> [--account-key <k>]) --yes [--json]")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth delete-token (--file <json> | --server-url <url> [--account-key <k>]) --yes [--json] (--yes is required; it deletes the MCP OAuth token)")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	serverURL := strings.TrimSpace(*serverURLFlag)
	if hasFile == (serverURL != "") {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth delete-token (--file <json> | --server-url <url> [--account-key <k>]) --yes [--json] (choose exactly one of --file or --server-url)")
		return 2
	}

	var req Message
	var err error
	if hasFile {
		req, err = readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	} else {
		req = Message{"server_url": serverURL}
		if accountKey := strings.TrimSpace(*accountKeyFlag); accountKey != "" {
			req["account_key"] = accountKey
		}
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.DeleteMcpOAuthToken(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "deleted MCP OAuth token")
	return 0
}

func runMcpOAuthRename(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp oauth rename", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	serverIDFlag := fs.Int("server-id", 0, "MCP server ID")
	accountKeyFlag := fs.String("account-key", "", "Existing OAuth account key")
	newAccountKeyFlag := fs.String("new-account-key", "", "New OAuth account key")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth rename --server-id N --account-key <k> --new-account-key <k> [--json]")
		return 2
	}
	serverID := *serverIDFlag
	accountKey := strings.TrimSpace(*accountKeyFlag)
	newAccountKey := strings.TrimSpace(*newAccountKeyFlag)
	if serverID <= 0 || accountKey == "" || newAccountKey == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth rename --server-id N --account-key <k> --new-account-key <k> [--json] (server-id must be positive and both account keys must be non-empty)")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.RenameMcpOAuthAccount(ctx, int32(serverID), accountKey, newAccountKey)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "renamed MCP OAuth account")
	return 0
}

func runMcpOAuthValidate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp oauth validate", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	var serverURLs stringSliceFlag
	fs.Var(&serverURLs, "server-url", "MCP server URL to validate (repeatable)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth validate (--file <json> | --server-url <url>...) [--json]")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile && len(serverURLs) > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth validate (--file <json> | --server-url <url>...) [--json] (choose --file or --server-url, not both)")
		return 2
	}
	if !hasFile && len(serverURLs) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth validate (--file <json> | --server-url <url>...) [--json] (one of --file or --server-url is required)")
		return 2
	}

	var req Message
	var err error
	if hasFile {
		req, err = readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	} else {
		urls := make([]any, 0, len(serverURLs))
		for _, raw := range serverURLs {
			url := strings.TrimSpace(raw)
			if url == "" {
				fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp oauth validate (--file <json> | --server-url <url>...) [--json] (server-url must be non-empty)")
				return 2
			}
			urls = append(urls, url)
		}
		req = Message{"server_urls": urls}
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ValidateMcpOAuthTokens(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	out := opts.stdout()
	for _, entry := range messageSlice(res, "results") {
		result := messageMap(entry)
		fmt.Fprintf(out, "server_url: %s has_valid_token: %t\n",
			messageString(result, "server_url"),
			messageBool(result, "has_valid_token"),
		)
	}
	return 0
}

func redactMcpOAuthComplete(res Message, show bool) Message {
	if res == nil {
		return nil
	}
	out := make(Message, len(res))
	for k, v := range res {
		out[k] = v
	}
	if !show {
		if _, ok := out["post_auth_return_url"]; ok {
			out["post_auth_return_url"] = "[redacted]"
		}
	}
	return out
}
