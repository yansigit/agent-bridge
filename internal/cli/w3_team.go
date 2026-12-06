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

func printTeamUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go team <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  list [--active-only] [--json]   List teams on the account")
	fmt.Fprintln(w, "  members <team-id> [--json]      List the members of a team")
	fmt.Fprintln(w, "  admin-settings [--team-id N] [--json]   Show team admin settings")
}

func runTeam(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printTeamUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printTeamUsage(opts.stdout())
		return 0
	case "list":
		return runTeamList(ctx, args[1:], opts)
	case "members":
		return runTeamMembers(ctx, args[1:], opts)
	case "admin-settings":
		return runTeamAdminSettings(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown team subcommand %q\n\n", args[0])
		printTeamUsage(opts.stderr())
		return 2
	}
}

func runTeamList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("team list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	activeOnlyFlag := fs.Bool("active-only", false, "Only list active teams")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go team list [--active-only] [--json]")
		return 2
	}

	var activeOnly *bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "active-only" {
			v := *activeOnlyFlag
			activeOnly = &v
		}
	})

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	teams, err := client.GetTeams(ctx, activeOnly)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), teams)
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tROLE\tSEATS\tMEMBERSHIP_TYPE")
	for _, entry := range messageSlice(teams, "teams") {
		team := messageMap(entry)
		fmt.Fprintf(tw, "%d\t%s\t%d\t%d\t%s\n",
			messageInt32(team, "id"),
			messageString(team, "name"),
			messageInt32(team, "role"),
			messageInt32(team, "seats"),
			messageString(team, "membership_type"),
		)
	}
	_ = tw.Flush()
	return 0
}

func runTeamMembers(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("team members", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go team members <team-id> [--json]")
		return 2
	}
	teamID, err := strconv.ParseInt(strings.TrimSpace(pos[0]), 10, 32)
	if err != nil || teamID <= 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go team members <team-id> [--json] (team-id must be a positive integer)")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetTeamMembers(ctx, int32(teamID))
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tEMAIL\tROLE\tIS_REMOVED")
	for _, entry := range messageSlice(res, "team_members") {
		member := messageMap(entry)
		fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%t\n",
			messageInt32(member, "id"),
			messageString(member, "name"),
			messageString(member, "email"),
			messageInt32(member, "role"),
			messageBool(member, "is_removed"),
		)
	}
	_ = tw.Flush()
	return 0
}

func messageMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func messageSlice(m map[string]any, key string) []any {
	if v, ok := m[key]; ok {
		if a, ok := v.([]any); ok {
			return a
		}
	}
	return nil
}

func messageString(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func messageBool(m map[string]any, key string) bool {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

func messageInt32(m map[string]any, key string) int32 {
	switch v := m[key].(type) {
	case int32:
		return v
	case int64:
		return int32(v)
	case int:
		return int32(v)
	}
	return 0
}

func runTeamAdminSettings(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("team admin-settings", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	teamIDFlag := fs.Int("team-id", 0, "Team ID (defaults to the current team)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go team admin-settings [--team-id N] [--json]")
		return 2
	}

	var teamID *int32
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "team-id" {
			v := int32(*teamIDFlag)
			teamID = &v
		}
	})

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetTeamAdminSettings(ctx, teamID)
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
