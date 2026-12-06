package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func printMachineUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go machine <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  list [--json]                                  List sand machines")
	fmt.Fprintln(w, "  access [--json]                                Show sand access status")
	fmt.Fprintln(w, "  trial [--json]                                 Show sand trial claim status")
	fmt.Fprintln(w, "  label <machine-id> --label <text> [--json]     Update a machine label")
	fmt.Fprintln(w, "  messages get <machine-id> [--json]             Show whether messages are enabled")
	fmt.Fprintln(w, "  messages set <machine-id> --enabled=true|false [--json]   Enable or disable messages")
}

func runMachine(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printMachineUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printMachineUsage(opts.stdout())
		return 0
	case "list":
		return runMachineList(ctx, args[1:], opts)
	case "access":
		return runMachineAccess(ctx, args[1:], opts)
	case "trial":
		return runMachineTrial(ctx, args[1:], opts)
	case "label":
		return runMachineLabel(ctx, args[1:], opts)
	case "messages":
		return runMachineMessages(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown machine subcommand %q\n\n", args[0])
		printMachineUsage(opts.stderr())
		return 2
	}
}

func runMachineList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("machine list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine list [--json]")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListSandMachines(ctx)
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

func runMachineAccess(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("machine access", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine access [--json]")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetSandAccessStatus(ctx)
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

func runMachineTrial(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("machine trial", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine trial [--json]")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetSandTrialClaimStatus(ctx)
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

func runMachineLabel(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("machine label", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	labelFlag := fs.String("label", "", "New label for the machine")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine label <machine-id> --label <text> [--json]")
		return 2
	}
	labelSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "label" {
			labelSet = true
		}
	})
	if !labelSet {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine label <machine-id> --label <text> [--json] (--label is required)")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.UpdateSandMachineLabel(ctx, machineID, *labelFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "updated machine %s label\n", machineID)
	printMap(opts.stdout(), res)
	return 0
}

func runMachineMessages(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine messages <get|set> <machine-id> [flags]")
		return 2
	}
	switch args[0] {
	case "get":
		return runMachineMessagesGet(ctx, args[1:], opts)
	case "set":
		return runMachineMessagesSet(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown machine messages subcommand %q\n\n", args[0])
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine messages <get|set> <machine-id> [flags]")
		return 2
	}
}

func runMachineMessagesGet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("machine messages get", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine messages get <machine-id> [--json]")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetSandMachineMessagesEnabled(ctx, machineID)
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

func runMachineMessagesSet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("machine messages set", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	enabledFlag := fs.String("enabled", "", "true or false")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine messages set <machine-id> --enabled=true|false [--json]")
		return 2
	}
	enabledSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "enabled" {
			enabledSet = true
		}
	})
	if !enabledSet {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine messages set <machine-id> --enabled=true|false [--json] (--enabled is required)")
		return 2
	}
	enabled, err := strconv.ParseBool(strings.TrimSpace(*enabledFlag))
	if err != nil {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go machine messages set <machine-id> --enabled=true|false [--json] (--enabled must be true or false)")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.UpdateSandMachineMessagesEnabled(ctx, machineID, enabled)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "updated machine %s messages_enabled=%t\n", machineID, enabled)
	printMap(opts.stdout(), res)
	return 0
}
