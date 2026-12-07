package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func printUserUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go user <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  set-name   Update the account first and last name (--first, --last)")
	fmt.Fprintln(w, "  privacy    Show the account privacy mode (--inferred, --team-id)")
}

func runUser(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printUserUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUserUsage(opts.stdout())
		return 0
	case "set-name":
		return runUserSetName(ctx, args[1:], opts)
	case "privacy":
		return runUserPrivacy(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown user subcommand %q\n\n", args[0])
		printUserUsage(opts.stderr())
		return 2
	}
}

func readJSONObjectReader(r io.Reader, label string) (Message, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("decode %s: %w", label, err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must contain a JSON object", label)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("%s has trailing data", label)
		}
		return nil, fmt.Errorf("%s has trailing data: %w", label, err)
	}
	return obj, nil
}

func runUsageSetLimit(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("usage set-limit", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	yes := fs.Bool("yes", false, "Confirm changing the spending limit")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage set-limit (--file <json> | --stdin) --yes [--json]")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage set-limit (--file <json> | --stdin) --yes [--json] (--yes is required; it changes spending limits)")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go usage set-limit (--file <json> | --stdin) --yes [--json] (choose exactly one of --file or --stdin)")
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
	res, err := client.SetHardLimit(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "updated hard limit settings")
	printMap(opts.stdout(), res)
	return 0
}

func runUserSetName(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("user set-name", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	firstFlag := fs.String("first", "", "First name")
	lastFlag := fs.String("last", "", "Last name")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go user set-name --first <name> --last <name> [--json]")
		return 2
	}
	first := strings.TrimSpace(*firstFlag)
	last := strings.TrimSpace(*lastFlag)
	if first == "" || last == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go user set-name --first <name> --last <name> [--json] (both --first and --last are required and must be non-empty)")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if err := client.UpdateUserName(ctx, first, last); err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), Message{"updated": true, "first_name": first, "last_name": last})
		return 0
	}
	fmt.Fprintf(opts.stdout(), "updated user name to %s %s\n", first, last)
	return 0
}

func parsePrivacyMode(s string) (int32, error) {
	switch s {
	case "", "unspecified", "PRIVACY_MODE_UNSPECIFIED":
		return 0, nil
	case "no_storage", "PRIVACY_MODE_NO_STORAGE":
		return 1, nil
	case "no_training", "PRIVACY_MODE_NO_TRAINING":
		return 2, nil
	case "usage_data_training_allowed", "PRIVACY_MODE_USAGE_DATA_TRAINING_ALLOWED":
		return 3, nil
	case "usage_codebase_training_allowed", "PRIVACY_MODE_USAGE_CODEBASE_TRAINING_ALLOWED":
		return 4, nil
	}
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n < 0 || n > 4 {
		return 0, fmt.Errorf("invalid privacy mode %q (want 0..4 or a PrivacyMode name)", s)
	}
	return int32(n), nil
}

func privacyModeName(v int32) string {
	switch v {
	case 0:
		return "PRIVACY_MODE_UNSPECIFIED"
	case 1:
		return "PRIVACY_MODE_NO_STORAGE"
	case 2:
		return "PRIVACY_MODE_NO_TRAINING"
	case 3:
		return "PRIVACY_MODE_USAGE_DATA_TRAINING_ALLOWED"
	case 4:
		return "PRIVACY_MODE_USAGE_CODEBASE_TRAINING_ALLOWED"
	default:
		return fmt.Sprintf("PRIVACY_MODE_UNKNOWN(%d)", v)
	}
}

func runUserPrivacy(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("user privacy", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	inferredFlag := fs.String("inferred", "", "Inferred privacy mode (0..4 or a PrivacyMode name)")
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go user privacy [--inferred <0..4|name>] [--team-id N] [--json]")
		return 2
	}
	inferred, err := parsePrivacyMode(*inferredFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	var teamID *int32
	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})
	if setFlags["team-id"] {
		v := int32(*teamIDFlag)
		teamID = &v
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetUserPrivacyMode(ctx, inferred, teamID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	mode, _ := res["privacy_mode"].(int32)
	fmt.Fprintf(out, "privacy_mode: %s\n", privacyModeName(mode))
	fmt.Fprintf(out, "hours_remaining_in_grace_period: %d\n", messageInt32(res, "hours_remaining_in_grace_period"))
	fmt.Fprintf(out, "is_enforced_by_team: %t\n", messageBool(res, "is_enforced_by_team"))
	fmt.Fprintf(out, "is_not_migrated_to_server_source_of_truth: %t\n", messageBool(res, "is_not_migrated_to_server_source_of_truth"))
	fmt.Fprintf(out, "partner_data_share: %t\n", messageBool(res, "partner_data_share"))
	fmt.Fprintf(out, "has_acknowledged_grace_period_disclaimer: %t\n", messageBool(res, "has_acknowledged_grace_period_disclaimer"))
	return 0
}
