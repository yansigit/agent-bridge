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
	fmt.Fprintln(w, "  plan    Show current period usage (billing cycle, spend amounts, limits)")
	fmt.Fprintln(w, "  cycle   Show monthly billing cycle (start/end, days remaining)")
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
	case "plan":
		return runUsagePlan(ctx, args[1:], opts)
	case "cycle":
		return runUsageCycle(ctx, args[1:], opts)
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

// formatCentsUSD renders a cents amount as a dollar string like "$12.34".
func formatCentsUSD(c int32) string {
	sign := ""
	if c < 0 {
		sign = "-"
		c = -c
	}
	return fmt.Sprintf("%s$%d.%02d", sign, c/100, c%100)
}

func formatCycleTime(ms int64) string {
	if ms == 0 {
		return "n/a"
	}
	return time.UnixMilli(ms).Local().Format(time.RFC3339)
}

func runUsagePlan(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("usage plan", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	includePooledFlag := fs.Bool("include-pooled", false, "Include pooled usage")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage plan [--team-id N] [--include-pooled] [--json]")
		return 2
	}

	var setFlags = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	var req dashboard.CurrentPeriodUsageRequest
	if setFlags["team-id"] {
		v := int32(*teamIDFlag)
		req.TeamID = &v
	}
	if setFlags["include-pooled"] {
		v := *includePooledFlag
		req.IncludePooledUsage = &v
	}

	gb, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	client := dashboard.NewClient(gb.RPC)

	usage, err := client.GetCurrentPeriodUsage(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), usage)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "billing_cycle_start: %s\n", formatCycleTime(usage.BillingCycleStart))
	fmt.Fprintf(out, "billing_cycle_end: %s\n", formatCycleTime(usage.BillingCycleEnd))
	pu := usage.PlanUsage
	if pu != nil {
		fmt.Fprintf(out, "total_spend: %s\n", formatCentsUSD(pu.TotalSpend))
		fmt.Fprintf(out, "included_spend: %s\n", formatCentsUSD(pu.IncludedSpend))
		fmt.Fprintf(out, "bonus_spend: %s\n", formatCentsUSD(pu.BonusSpend))
		fmt.Fprintf(out, "remaining: %s\n", formatCentsUSD(pu.Remaining))
		fmt.Fprintf(out, "limit: %s\n", formatCentsUSD(pu.Limit))
		fmt.Fprintf(out, "total_percent_used: %s\n", formatUsagePercent(pu.TotalPercentUsed))
		fmt.Fprintf(out, "auto_percent_used: %s\n", formatUsagePercent(pu.AutoPercentUsed))
		fmt.Fprintf(out, "api_percent_used: %s\n", formatUsagePercent(pu.APIPercentUsed))
	} else {
		fmt.Fprintln(out, "plan_usage: n/a")
	}
	if usage.DisplayMessage != "" {
		fmt.Fprintf(out, "display_message: %s\n", usage.DisplayMessage)
	}
	return 0
}

func runUsageCycle(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("usage cycle", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage cycle [--team-id N] [--json]")
		return 2
	}

	var setFlags = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	var req dashboard.MonthlyBillingCycleRequest
	if setFlags["team-id"] {
		v := int32(*teamIDFlag)
		req.TeamID = &v
	}

	gb, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	client := dashboard.NewClient(gb.RPC)

	cycle, err := client.GetMonthlyBillingCycle(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), cycle)
		return 0
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()

	out := opts.stdout()
	fmt.Fprintf(out, "start_time: %s\n", formatCycleTime(cycle.StartDateEpochMillis))
	fmt.Fprintf(out, "end_time: %s\n", formatCycleTime(cycle.EndDateEpochMillis))
	if cycle.EndDateEpochMillis != 0 {
		days := int64(time.UnixMilli(cycle.EndDateEpochMillis).Sub(now) / (24 * time.Hour))
		fmt.Fprintf(out, "days_remaining: %d\n", days)
	} else {
		fmt.Fprintln(out, "days_remaining: n/a")
	}
	return 0
}
