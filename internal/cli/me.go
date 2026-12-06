package cli

import (
	"context"
	"flag"
	"fmt"
	"strconv"
	"text/tabwriter"

	"agent-bridge/internal/dashboard"
)

func runMe(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("me", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	mobileFlag := fs.Bool("mobile", false, "Include mobile app session status")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go me [--team-id N] [--mobile] [--json]")
		return 2
	}

	var setFlags = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	var req dashboard.MeRequest
	if setFlags["team-id"] {
		v := int32(*teamIDFlag)
		req.TeamID = &v
	}
	if setFlags["mobile"] {
		v := *mobileFlag
		req.IncludeMobileAppStatus = &v
	}

	gb, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	client := dashboard.NewClient(gb.RPC)

	me, err := client.GetMe(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), me)
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintf(tw, "auth_id\t%s\n", nonEmptyOrDash(me.AuthID))
	fmt.Fprintf(tw, "user_id\t%d\n", me.UserID)
	fmt.Fprintf(tw, "email\t%s\n", meStringOrDash(me.Email))
	fmt.Fprintf(tw, "name\t%s\n", meFullNameOrDash(me.FirstName, me.LastName))
	fmt.Fprintf(tw, "team_id\t%s\n", meInt32OrDash(me.TeamID))
	fmt.Fprintf(tw, "team_name\t%s\n", meStringOrDash(me.TeamName))
	fmt.Fprintf(tw, "created_at\t%s\n", meStringOrDash(me.CreatedAt))
	fmt.Fprintf(tw, "is_enterprise_user\t%s\n", meBoolOrDash(me.IsEnterpriseUser))
	fmt.Fprintf(tw, "is_team_admin\t%s\n", meBoolOrDash(me.IsTeamAdmin))
	fmt.Fprintf(tw, "public_user_id\t%s\n", meStringOrDash(me.PublicUserID))
	_ = tw.Flush()
	return 0
}

func meStringOrDash(s *string) string {
	if s == nil || *s == "" {
		return "-"
	}
	return *s
}

func meFullNameOrDash(first, last *string) string {
	name := ""
	if first != nil {
		name = *first
	}
	if last != nil && *last != "" {
		if name != "" {
			name += " "
		}
		name += *last
	}
	if name == "" {
		return "-"
	}
	return name
}

func meInt32OrDash(v *int32) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatInt(int64(*v), 10)
}

func meBoolOrDash(v *bool) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatBool(*v)
}
