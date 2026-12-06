package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func printMarketplaceUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go marketplace <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  list [--category <name>] [--page-size <n>] [--page-token <token>] [--json]   List public marketplace listings")
	fmt.Fprintln(w, "  get <slug> [--slug <slug>] [--json]                                          Get one public marketplace listing")
}

func runMarketplace(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printMarketplaceUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printMarketplaceUsage(opts.stdout())
		return 0
	case "list":
		return runMarketplaceList(ctx, args[1:], opts)
	case "get":
		return runMarketplaceGet(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown marketplace subcommand %q\n\n", args[0])
		printMarketplaceUsage(opts.stderr())
		return 2
	}
}

func runMarketplaceList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("marketplace list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	categoryFlag := fs.String("category", "", "Filter by category")
	pageSizeFlag := fs.Int("page-size", 0, "Maximum listings per page")
	pageTokenFlag := fs.String("page-token", "", "Pagination token")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go marketplace list [--category <name>] [--page-size <n>] [--page-token <token>] [--json]")
		return 2
	}
	if templateFlagSet(fs, "page-size") && *pageSizeFlag < 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go marketplace list [--category <name>] [--page-size <n>] [--page-token <token>] [--json] (page-size must be non-negative)")
		return 2
	}

	req := Message{}
	if templateFlagSet(fs, "category") {
		req["category"] = *categoryFlag
	}
	if templateFlagSet(fs, "page-size") {
		req["page_size"] = int32(*pageSizeFlag)
	}
	if strings.TrimSpace(*pageTokenFlag) != "" {
		req["page_token"] = *pageTokenFlag
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListPublicMarketplaceListings(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	printMap(opts.stdout(), res)
	return 0
}

func runMarketplaceGet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("marketplace get", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	slugFlag := fs.String("slug", "", "Listing slug")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) > 1 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go marketplace get <slug> [--json]")
		return 2
	}
	slug := strings.TrimSpace(*slugFlag)
	if len(pos) == 1 {
		argSlug := strings.TrimSpace(pos[0])
		if argSlug == "" {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go marketplace get <slug> [--json]")
			return 2
		}
		if slug != "" && slug != argSlug {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go marketplace get <slug> [--json] (slug argument conflicts with --slug)")
			return 2
		}
		slug = argSlug
	}
	if slug == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go marketplace get <slug> [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetPublicMarketplaceListing(ctx, Message{"slug": slug})
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	printMap(opts.stdout(), res)
	return 0
}

func printFeedbackUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go feedback <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  vote (--file <json> | --agent-id <id> --entry-id <id> --action <enum> [--categories <name>]... [--comment <text>] [--session-id <id>]) [--json]")
	fmt.Fprintln(w, "       Vote on a bot message. --action is a GrokBotFeedbackAction number (0..4).")
}

func runFeedback(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printFeedbackUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printFeedbackUsage(opts.stdout())
		return 0
	case "vote":
		return runFeedbackVote(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown feedback subcommand %q\n\n", args[0])
		printFeedbackUsage(opts.stderr())
		return 2
	}
}

func runFeedbackVote(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("feedback vote", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	agentIDFlag := fs.String("agent-id", "", "Agent ID")
	entryIDFlag := fs.String("entry-id", "", "Transcript entry ID")
	actionFlag := fs.String("action", "", "Feedback action enum number (0..4)")
	var categories stringSliceFlag
	fs.Var(&categories, "categories", "Feedback category (repeatable)")
	commentFlag := fs.String("comment", "", "Optional comment")
	sessionIDFlag := fs.String("session-id", "", "Session ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go feedback vote (--file <json> | --agent-id <id> --entry-id <id> --action <enum> [--categories <name>]... [--comment <text>] [--session-id <id>]) [--json]")
		return 2
	}

	var req Message
	if strings.TrimSpace(*fileFlag) != "" {
		if templateFlagSet(fs, "agent-id") || templateFlagSet(fs, "entry-id") || templateFlagSet(fs, "action") ||
			templateFlagSet(fs, "categories") || templateFlagSet(fs, "comment") || templateFlagSet(fs, "session-id") {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go feedback vote --file <json> [--json] (do not mix --file with field flags)")
			return 2
		}
		req, err = readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	} else {
		agentID := strings.TrimSpace(*agentIDFlag)
		entryID := strings.TrimSpace(*entryIDFlag)
		if agentID == "" || entryID == "" || !templateFlagSet(fs, "action") {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go feedback vote (--file <json> | --agent-id <id> --entry-id <id> --action <enum> [--categories <name>]... [--comment <text>] [--session-id <id>]) [--json]")
			return 2
		}
		action, perr := strconv.ParseInt(strings.TrimSpace(*actionFlag), 10, 32)
		if perr != nil {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go feedback vote --action <enum> (action must be a number 0..4)")
			return 2
		}
		req = Message{
			"agent_id": agentID,
			"entry_id": entryID,
			"action":   int32(action),
		}
		if len(categories) > 0 {
			req["categories"] = []string(categories)
		}
		if templateFlagSet(fs, "comment") {
			req["comment"] = *commentFlag
		}
		if strings.TrimSpace(*sessionIDFlag) != "" {
			req["session_id"] = *sessionIDFlag
		}
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.VoteFeedback(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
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
	fmt.Fprintln(opts.stdout(), "recorded feedback vote")
	return 0
}

func printPresenceUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go presence <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  report --agent-id <id> [--viewing] [--surface <name>] [--json]   Report this CLI as a viewing client")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Note: presence report reports this CLI as a client; it is NOT run automatically.")
}

func runPresence(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printPresenceUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printPresenceUsage(opts.stdout())
		return 0
	case "report":
		return runPresenceReport(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown presence subcommand %q\n\n", args[0])
		printPresenceUsage(opts.stderr())
		return 2
	}
}

func runPresenceReport(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("presence report", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	agentIDFlag := fs.String("agent-id", "", "Agent ID")
	viewingFlag := fs.Bool("viewing", false, "Whether this client is viewing the agent")
	surfaceFlag := fs.String("surface", "", "Client surface name")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go presence report --agent-id <id> [--viewing] [--surface <name>] [--json]")
		return 2
	}
	agentID := strings.TrimSpace(*agentIDFlag)
	if agentID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go presence report --agent-id <id> [--viewing] [--surface <name>] [--json]")
		return 2
	}
	req := Message{
		"agent_id": agentID,
		"viewing":  *viewingFlag,
	}
	if strings.TrimSpace(*surfaceFlag) != "" {
		req["surface"] = *surfaceFlag
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ReportClientPresence(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "reported client presence")
	printMap(opts.stdout(), res)
	return 0
}
