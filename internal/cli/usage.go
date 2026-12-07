package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"sort"
	"strconv"
	"text/tabwriter"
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
	fmt.Fprintln(w, "  events  Show aggregated usage events (totals plus per-model cost breakdown)")
	fmt.Fprintln(w, "  daily   Show daily spend by category (per-day totals plus effective limit)")
	fmt.Fprintln(w, "  limit   Show hard limit settings (team limit, per-user limit, usage flags)")
	fmt.Fprintln(w, "  set-limit   Update hard limit settings from a JSON request (requires --yes)")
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
	case "events":
		return runUsageEvents(ctx, args[1:], opts)
	case "daily":
		return runUsageDaily(ctx, args[1:], opts)
	case "limit":
		return runUsageLimit(ctx, args[1:], opts)
	case "set-limit":
		return runUsageSetLimit(ctx, args[1:], opts)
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
	fmt.Fprintf(out, "upgrade_recommendations: %d\n", len(status.UpgradeRecommendations))
	if ods := status.OnDemandSettings; ods != nil {
		visible, _ := ods["visible"].(bool)
		eligible, _ := ods["eligible"].(bool)
		enabled, _ := ods["enabled"].(bool)
		fmt.Fprintf(out, "on_demand_settings: visible=%t eligible=%t enabled=%t\n", visible, eligible, enabled)
	}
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

// formatUSD renders a dollar amount like "$12.34".
func formatUSD(v float64) string {
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s$%.2f", sign, v)
}

// formatDoubleCentsUSD converts a double cents amount to a dollar string.
func formatDoubleCentsUSD(c float64) string {
	return formatUSD(c / 100)
}

func runUsageEvents(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("usage events", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fromFlag := fs.String("from", "", "Start date (RFC3339)")
	toFlag := fs.String("to", "", "End date (RFC3339)")
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	userIDFlag := fs.Int("user-id", 0, "User ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage events [--from RFC3339] [--to RFC3339] [--team-id N] [--user-id N] [--json]")
		return 2
	}

	var req dashboard.AggregatedUsageEventsRequest
	if *fromFlag != "" {
		fromTime, err := time.Parse(time.RFC3339, *fromFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: invalid --from %q: %v\n", *fromFlag, err)
			return 2
		}
		v := fromTime.UnixMilli()
		req.StartDate = &v
	}
	if *toFlag != "" {
		toTime, err := time.Parse(time.RFC3339, *toFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: invalid --to %q: %v\n", *toFlag, err)
			return 2
		}
		v := toTime.UnixMilli()
		req.EndDate = &v
	}
	req.TeamID = int32(*teamIDFlag)

	var setFlags = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})
	if setFlags["user-id"] {
		v := int32(*userIDFlag)
		req.UserID = &v
	}

	gb, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	client := dashboard.NewClient(gb.RPC)

	events, err := client.GetAggregatedUsageEvents(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), events)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "total_input_tokens: %d\n", events.TotalInputTokens)
	fmt.Fprintf(out, "total_output_tokens: %d\n", events.TotalOutputTokens)
	fmt.Fprintf(out, "total_cache_write_tokens: %d\n", events.TotalCacheWriteTokens)
	fmt.Fprintf(out, "total_cache_read_tokens: %d\n", events.TotalCacheReadTokens)
	fmt.Fprintf(out, "total_cost: %s\n", formatDoubleCentsUSD(events.TotalCostCents))
	if events.TotalRequestCost != nil {
		fmt.Fprintf(out, "total_request_cost: %s\n", formatUSD(*events.TotalRequestCost))
	}

	sort.SliceStable(events.Aggregations, func(i, j int) bool {
		return events.Aggregations[i].TotalCents > events.Aggregations[j].TotalCents
	})
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "MODEL_INTENT\tINPUT\tOUTPUT\tCOST")
	for _, agg := range events.Aggregations {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%s\n", agg.ModelIntent, agg.InputTokens, agg.OutputTokens, formatDoubleCentsUSD(agg.TotalCents))
	}
	_ = tw.Flush()
	return 0
}

// usageDailyJSON is the `usage daily --json` payload: the decoded response
// plus the derived per-day totals.
type usageDailyJSON struct {
	dashboard.DailySpend
	DayTotals []dashboard.DayTotal `json:"day_totals"`
}

func runUsageDaily(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("usage daily", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fromFlag := fs.String("from", "", "Start date (RFC3339); defaults to 30 days before now")
	toFlag := fs.String("to", "", "End date (RFC3339); defaults to now")
	groupByFlag := fs.String("group-by", "", "Category grouping (model|usage-type)")
	spendTypeFlag := fs.String("spend-type", "", "Spend type (on-demand|included|all)")
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	userIDFlag := fs.Int("user-id", 0, "User ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage daily [--from RFC3339] [--to RFC3339] [--group-by model|usage-type] [--spend-type on-demand|included|all] [--team-id N] [--user-id N] [--json]")
		return 2
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()

	var req dashboard.DailySpendRequest
	if *fromFlag != "" {
		fromTime, err := time.Parse(time.RFC3339, *fromFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: invalid --from %q: %v\n", *fromFlag, err)
			return 2
		}
		req.PeriodStartMs = fromTime.UnixMilli()
	} else {
		req.PeriodStartMs = now.Add(-30 * 24 * time.Hour).UnixMilli()
	}
	if *toFlag != "" {
		toTime, err := time.Parse(time.RFC3339, *toFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: invalid --to %q: %v\n", *toFlag, err)
			return 2
		}
		req.PeriodEndMs = toTime.UnixMilli()
	} else {
		req.PeriodEndMs = now.UnixMilli()
	}

	switch *groupByFlag {
	case "":
	case "model":
		req.GroupBy = dashboard.SpendGroupByCategoryModel
	case "usage-type":
		req.GroupBy = dashboard.SpendGroupByCategoryUsageType
	default:
		fmt.Fprintf(opts.stderr(), "error: invalid --group-by %q (want \"model\" or \"usage-type\")\n", *groupByFlag)
		return 2
	}

	switch *spendTypeFlag {
	case "":
	case "on-demand":
		v := dashboard.SpendTypeOnDemand
		req.SpendType = &v
	case "included":
		v := dashboard.SpendTypeIncluded
		req.SpendType = &v
	case "all":
		v := dashboard.SpendTypeAll
		req.SpendType = &v
	default:
		fmt.Fprintf(opts.stderr(), "error: invalid --spend-type %q (want \"on-demand\", \"included\" or \"all\")\n", *spendTypeFlag)
		return 2
	}

	var setFlags = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})
	if setFlags["team-id"] {
		v := int32(*teamIDFlag)
		req.TeamID = &v
	}
	if setFlags["user-id"] {
		v := int32(*userIDFlag)
		req.UserID = &v
	}

	gb, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	client := dashboard.NewClient(gb.RPC)

	spend, err := client.GetDailySpendByCategory(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	totals := spend.DayTotals()
	if totals == nil {
		totals = []dashboard.DayTotal{}
	}

	if *jsonOut {
		writeJSON(opts.stdout(), usageDailyJSON{DailySpend: spend, DayTotals: totals})
		return 0
	}

	out := opts.stdout()
	for _, dt := range totals {
		date := time.UnixMilli(dt.Day).Local().Format("2006-01-02")
		fmt.Fprintf(out, "%s  spend: %s  tokens: %d\n", date, formatCentsUSD(dt.SpendCents), dt.TotalTokens)
	}
	if spend.EffectiveLimitCents != nil {
		fmt.Fprintf(out, "effective_limit: %s\n", formatCentsUSD(*spend.EffectiveLimitCents))
	}
	return 0
}

func runUsageLimit(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("usage limit", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage limit [--team-id N] [--json]")
		return 2
	}

	var setFlags = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	var req dashboard.HardLimitRequest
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

	limit, err := client.GetHardLimit(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), limit)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "hard_limit: $%d\n", limit.HardLimit)
	perUser := "n/a"
	if limit.HardLimitPerUser != nil {
		perUser = fmt.Sprintf("$%d", *limit.HardLimitPerUser)
	}
	fmt.Fprintf(out, "hard_limit_per_user: %s\n", perUser)
	fmt.Fprintf(out, "per_user_monthly_limit_dollars: %d\n", limit.PerUserMonthlyLimitDollars)
	fmt.Fprintf(out, "no_usage_based_allowed: %t\n", limit.NoUsageBasedAllowed)
	fmt.Fprintf(out, "is_dynamic_team_limit: %t\n", limit.IsDynamicTeamLimit)
	fmt.Fprintf(out, "on_demand_spend_disabled_by_organization: %t\n", limit.OnDemandSpendDisabledByOrganization)
	return 0
}
