package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"agent-bridge/internal/grokbot"
)

func printRoomTurnUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go room turn <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  request (--file <json> | --stdin) [--json]    Request a room member turn (RequestGrokBotRoomMemberTurn)")
	fmt.Fprintln(w, "  cancel --nonce <n> --member <agent-id> [--reason <text>] [--json]   Cancel a room member turn")
	fmt.Fprintln(w, "  deliver (--file <json> | --stdin) [--json]    Deliver a room member turn result (DeliverGrokBotRoomMemberTurnResult)")
}

func runRoomTurn(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printRoomTurnUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printRoomTurnUsage(opts.stdout())
		return 0
	case "request":
		return runRoomTurnRequest(ctx, args[1:], opts)
	case "cancel":
		return runRoomTurnCancel(ctx, args[1:], opts)
	case "deliver":
		return runRoomTurnDeliver(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown room turn subcommand %q\n\n", args[0])
		printRoomTurnUsage(opts.stderr())
		return 2
	}
}

func readRoomTurnRequest(fileFlag string, stdinFlag bool, opts Options) (Message, error) {
	if strings.TrimSpace(fileFlag) != "" {
		return readJSONObjectFile(fileFlag)
	}
	return readJSONObjectReader(opts.stdin(), "stdin")
}

func runRoomTurnRequest(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("room turn request", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room turn request (--file <json> | --stdin) [--json]")
		return 2
	}
	if (strings.TrimSpace(*fileFlag) != "") == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room turn request (--file <json> | --stdin) [--json] (choose exactly one of --file or --stdin)")
		return 2
	}

	req, err := readRoomTurnRequest(*fileFlag, *stdinFlag, opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.RequestRoomMemberTurn(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "dispatch: %s\n", grokbot.RoomMemberTurnDispatchName(messageInt32(res, "dispatch")))
	fmt.Fprintf(out, "member_agent_id: %s\n", messageString(res, "member_agent_id"))
	fmt.Fprintf(out, "workflow_id: %s\n", messageString(res, "workflow_id"))
	return 0
}

func runRoomTurnCancel(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("room turn cancel", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	nonceFlag := fs.String("nonce", "", "Turn nonce to cancel")
	memberFlag := fs.String("member", "", "Target member agent ID")
	reasonFlag := fs.String("reason", "", "Optional cancellation reason")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room turn cancel --nonce <n> --member <agent-id> [--reason <text>] [--json]")
		return 2
	}
	nonce := strings.TrimSpace(*nonceFlag)
	memberAgentID := strings.TrimSpace(*memberFlag)
	if nonce == "" || memberAgentID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room turn cancel --nonce <n> --member <agent-id> [--reason <text>] [--json] (--nonce and --member are required)")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.CancelRoomMemberTurn(ctx, nonce, memberAgentID, *reasonFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "cancelled room member turn (delivered: %t)\n", messageBool(res, "delivered"))
	return 0
}

func runRoomTurnDeliver(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("room turn deliver", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room turn deliver (--file <json> | --stdin) [--json]")
		return 2
	}
	if (strings.TrimSpace(*fileFlag) != "") == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room turn deliver (--file <json> | --stdin) [--json] (choose exactly one of --file or --stdin)")
		return 2
	}

	req, err := readRoomTurnRequest(*fileFlag, *stdinFlag, opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.DeliverRoomMemberTurnResult(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "intake: %s\n", grokbot.RoomMemberTurnResultIntakeName(messageInt32(res, "intake")))
	return 0
}
