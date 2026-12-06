package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"time"

	"agent-bridge/internal/dashboard"
)

func printUsageUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go usage <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  sand    Show sand usage status (percent used, period, reset time, plan labels)")
}

func runUsage(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printUsageUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUsageUsage(opts.stdout())
		return 0
	case "sand":
		return runUsageSand(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown usage subcommand %q\n\n", args[0])
		printUsageUsage(opts.stderr())
		return 2
	}
}

func formatUsagePercent(p *float64) string {
	if p == nil {
		return "n/a"
	}
	return strconv.FormatFloat(*p, 'f', -1, 64) + "%"
}

func runUsageSand(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("usage sand", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage sand [--json]")
		return 2
	}

	gb, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	client := dashboard.NewClient(gb.RPC)

	status, err := client.GetSandUsageStatus(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), status)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "usage_percent: %s\n", formatUsagePercent(status.UsagePercent))
	periodStart := "n/a"
	if status.CurrentPeriodStart != nil {
		periodStart = status.CurrentPeriodStart.Local().Format(time.RFC3339)
	}
	fmt.Fprintf(out, "period_start: %s\n", periodStart)
	nextReset := "n/a"
	if status.NextResetTimestampUTC != nil {
		nextReset = status.NextResetTimestampUTC.Local().Format(time.RFC3339)
	}
	fmt.Fprintf(out, "next_reset: %s\n", nextReset)
	fmt.Fprintf(out, "grok_plan_label: %s\n", nonEmptyOrDash(status.GrokPlanLabel))
	fmt.Fprintf(out, "cursor_plan_name: %s\n", nonEmptyOrDash(status.CursorPlanName))
	fmt.Fprintf(out, "has_available_usage: %t\n", status.HasAvailableUsage)
	fmt.Fprintf(out, "has_non_zero_included_limit: %t\n", status.HasNonZeroIncludedLimit)
	fmt.Fprintf(out, "available_banked_reset_count: %d\n", status.AvailableBankedResetCount)
	return 0
}
