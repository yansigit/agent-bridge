package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
)

func printMcpToolsUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go mcp tools <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  list [--server <identifier>...] [--file <json>] [--json]   List sand MCP tools")
	fmt.Fprintln(w, "  exec (--file <json> | --stdin) [--json]   Execute a sand MCP tool")
}

func runMcpTools(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printMcpToolsUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printMcpToolsUsage(opts.stdout())
		return 0
	case "list":
		return runMcpToolsList(ctx, args[1:], opts)
	case "exec":
		return runMcpToolsExec(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown mcp tools subcommand %q\n\n", args[0])
		printMcpToolsUsage(opts.stderr())
		return 2
	}
}

func runMcpToolsList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp tools list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	var servers stringSliceFlag
	fs.Var(&servers, "server", "MCP server identifier to list tools for (repeatable)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp tools list [--server <identifier>...] [--file <json>] [--json]")
		return 2
	}

	req := Message{}
	if strings.TrimSpace(*fileFlag) != "" {
		var err error
		req, err = readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	}
	if len(servers) > 0 {
		ids := make([]any, 0, len(servers))
		for _, raw := range servers {
			id := strings.TrimSpace(raw)
			if id == "" {
				fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp tools list [--server <identifier>...] [--file <json>] [--json] (server identifier must be non-empty)")
				return 2
			}
			ids = append(ids, id)
		}
		req["server_identifiers"] = ids
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListSandMcpTools(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	for i, entry := range messageSlice(res, "servers") {
		server := messageMap(entry)
		fmt.Fprintf(out, "servers[%d].server_identifier: %s\n", i, messageString(server, "server_identifier"))
		fmt.Fprintf(out, "servers[%d].status: %s\n", i, messageString(server, "status"))
		fmt.Fprintf(out, "servers[%d].account_label: %s\n", i, messageString(server, "account_label"))
		fmt.Fprintf(out, "servers[%d].row_server_identifier: %s\n", i, messageString(server, "row_server_identifier"))
		fmt.Fprintf(out, "servers[%d].served_by: %d\n", i, messageInt32(server, "served_by"))
		tools := messageSlice(server, "tools")
		fmt.Fprintf(out, "servers[%d].tools: %d\n", i, len(tools))
		for j, tool := range tools {
			fmt.Fprintf(out, "servers[%d].tools[%d].bytes: %d\n", i, j, len(messageBytesValue(tool)))
		}
	}
	return 0
}

func runMcpToolsExec(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("mcp tools exec", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp tools exec (--file <json> | --stdin) [--json]")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go mcp tools exec (--file <json> | --stdin) [--json] (choose exactly one of --file or --stdin)")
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

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ExecuteSandMcpTool(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "result: %d bytes\n", len(messageBytesValue(res["result"])))
	return 0
}

func messageBytesValue(v any) []byte {
	if b, ok := v.([]byte); ok {
		return b
	}
	return nil
}
