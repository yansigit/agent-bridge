package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
)

func printMcpUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go mcp <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  servers [--agent <agent-id>] [--json]   List available MCP servers")
	fmt.Fprintln(w, "  config get [--team-id N] [--show-secrets] [--json]   Show the MCP config")
	fmt.Fprintln(w, "  config set (--file <json> | --stdin) --yes [--team-id N] [--json]   Replace the MCP config")
	fmt.Fprintln(w, "  plugin-config <plugin-id> [--show-secrets] [--json]   Show a plugin's MCP config")
	fmt.Fprintln(w, "  check (--file <json> | --server-id N...) [--show-url] [--json]   Check HTTP MCP server status")
	fmt.Fprintln(w, "  oauth <subcommand>   Complete, delete, rename, or validate MCP OAuth accounts and tokens")
	fmt.Fprintln(w, "  tools <subcommand>   List and execute sand MCP tools (list, exec)")
}

func runMcp(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printMcpUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printMcpUsage(opts.stdout())
		return 0
	case "servers":
		return runMcpServers(ctx, args[1:], opts)
	case "config":
		return runMcpConfig(ctx, args[1:], opts)
	case "plugin-config":
		return runMcpPluginConfig(ctx, args[1:], opts)
	case "check":
		return runMcpCheck(ctx, args[1:], opts)
	case "oauth":
		return runMcpOAuth(ctx, args[1:], opts)
	case "tools":
		return runMcpTools(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown mcp subcommand %q\n\n", args[0])
		printMcpUsage(opts.stderr())
		return 2
	}
}

func runMcpServers(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp servers", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	agentFlag := fs.String("agent", "", "Agent ID to scope the server list")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp servers [--agent <agent-id>] [--json]")
		return 2
	}

	req := Message{}
	if agent := strings.TrimSpace(*agentFlag); agent != "" {
		req["grok_bot_agent_id"] = agent
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetAvailableMcpServers(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tTYPE\tENABLED\tTEAM\tURL")
	for _, entry := range messageSlice(res, "servers") {
		server := messageMap(entry)
		fmt.Fprintf(tw, "%d\t%s\t%s\t%t\t%t\t%s\n",
			messageInt32(server, "id"),
			messageString(server, "name"),
			messageString(server, "type"),
			messageBool(server, "enabled"),
			messageBool(server, "is_team_server"),
			messageString(server, "url"),
		)
	}
	_ = tw.Flush()
	return 0
}

func runMcpConfig(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp config <get|set> [flags]")
		return 2
	}
	switch args[0] {
	case "get":
		return runMcpConfigGet(ctx, args[1:], opts)
	case "set":
		return runMcpConfigSet(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown mcp config subcommand %q\n\n", args[0])
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp config <get|set> [flags]")
		return 2
	}
}

func runMcpConfigGet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp config get", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	teamIDFlag := fs.Int("team-id", 0, "Team ID (requires team scope)")
	showSecrets := fs.Bool("show-secrets", false, "Show secret config values in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp config get [--team-id N] [--show-secrets] [--json]")
		return 2
	}

	teamScope := false
	teamID := int32(0)
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "team-id" {
			teamScope = true
			teamID = int32(*teamIDFlag)
		}
	})

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetMcpConfig(ctx, teamScope, teamID, !*showSecrets)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), redactMcpConfigJSON(res, *showSecrets))
		return 0
	}

	out := opts.stdout()
	if *showSecrets {
		fmt.Fprintf(out, "config_json: %s\n", messageString(res, "config_json"))
	} else {
		fmt.Fprintf(out, "config_json: [redacted] (%d bytes)\n", len(messageString(res, "config_json")))
	}
	if meta, ok := res["server_metadata_by_name"]; ok {
		printMap(out, map[string]any{"server_metadata_by_name": meta})
	}
	return 0
}

func runMcpConfigSet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp config set", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	yes := fs.Bool("yes", false, "Confirm replacing the MCP config")
	teamIDFlag := fs.Int("team-id", 0, "Team ID (enables team scope)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp config set (--file <json> | --stdin) --yes [--team-id N] [--json]")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp config set (--file <json> | --stdin) --yes [--team-id N] [--json] (--yes is required; it overwrites the MCP config)")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp config set (--file <json> | --stdin) --yes [--team-id N] [--json] (choose exactly one of --file or --stdin)")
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
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "team-id" {
			req["team_scope"] = true
			req["team_id"] = int32(*teamIDFlag)
		}
	})

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.SetMcpConfig(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "updated MCP config")
	return 0
}

func runMcpPluginConfig(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp plugin-config", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	showSecrets := fs.Bool("show-secrets", false, "Show secret config values in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp plugin-config <plugin-id> [--show-secrets] [--json]")
		return 2
	}
	pluginID, err := strconv.ParseInt(strings.TrimSpace(pos[0]), 10, 64)
	if err != nil || pluginID <= 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp plugin-config <plugin-id> [--show-secrets] [--json] (plugin-id must be a positive integer)")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetPluginMcpConfig(ctx, pluginID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), redactMcpConfigJSON(res, *showSecrets))
		return 0
	}

	out := opts.stdout()
	if *showSecrets {
		fmt.Fprintf(out, "config_json: %s\n", messageString(res, "config_json"))
	} else {
		fmt.Fprintf(out, "config_json: [redacted] (%d bytes)\n", len(messageString(res, "config_json")))
	}
	fmt.Fprintf(out, "commit_sha: %s\n", messageString(res, "commit_sha"))
	return 0
}

func runMcpCheck(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp check", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	var serverIDs stringSliceFlag
	fs.Var(&serverIDs, "server-id", "MCP server ID to check (repeatable)")
	showURL := fs.Bool("show-url", false, "Show auth URLs in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp check (--file <json> | --server-id N...) [--show-url] [--json]")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile && len(serverIDs) > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp check (--file <json> | --server-id N...) [--show-url] [--json] (choose --file or --server-id, not both)")
		return 2
	}
	if !hasFile && len(serverIDs) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp check (--file <json> | --server-id N...) [--show-url] [--json] (one of --file or --server-id is required)")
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
		ids := make([]any, 0, len(serverIDs))
		for _, raw := range serverIDs {
			id, parseErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
			if parseErr != nil || id <= 0 {
				fmt.Fprintf(opts.stderr(), "usage: gbot-go mcp check (--file <json> | --server-id N...) [--show-url] [--json] (server-id must be a positive integer, got %q)\n", raw)
				return 2
			}
			ids = append(ids, int32(id))
		}
		req = Message{"server_ids": ids}
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.CheckHttpMcpStatus(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), redactMcpAuthURLs(res, *showURL))
		return 0
	}
	printMap(opts.stdout(), redactMcpAuthURLs(res, *showURL))
	return 0
}

func redactMcpConfigJSON(res Message, show bool) Message {
	if res == nil {
		return nil
	}
	out := make(Message, len(res))
	for k, v := range res {
		out[k] = v
	}
	if !show {
		if _, ok := out["config_json"]; ok {
			out["config_json"] = "[redacted]"
		}
	}
	return out
}

func redactMcpAuthURLs(res Message, show bool) Message {
	if res == nil {
		return nil
	}
	out := make(Message, len(res))
	for k, v := range res {
		out[k] = v
	}
	if show {
		return out
	}
	raw, ok := res["statuses"].([]any)
	if !ok {
		return out
	}
	statuses := make([]any, len(raw))
	for i, entry := range raw {
		status, ok := entry.(map[string]any)
		if !ok {
			statuses[i] = entry
			continue
		}
		copied := make(map[string]any, len(status))
		for k, v := range status {
			copied[k] = v
		}
		if _, ok := copied["auth_url"]; ok {
			copied["auth_url"] = "[redacted]"
		}
		statuses[i] = copied
	}
	out["statuses"] = statuses
	return out
}
