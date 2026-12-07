package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"
)

func runPluginMarketplacePlugins(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin marketplace-plugins", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	searchFlag := fs.String("search", "", "Search text")
	var tagFlags stringSliceFlag
	fs.Var(&tagFlags, "tag", "Tag filter (repeatable)")
	pageSizeFlag := fs.Int("page-size", 0, "Maximum plugins per page")
	pageTokenFlag := fs.String("page-token", "", "Pagination token")
	marketplaceIDFlag := fs.Int64("marketplace-id", 0, "Marketplace ID")
	publisherIDFlag := fs.Int64("publisher-id", 0, "Publisher ID")
	skipTeamAdminFlag := fs.Bool("skip-team-admin-filter", false, "Skip the team admin filter")
	excludeCloudAgentFlag := fs.Bool("exclude-cloud-agent-plugins", false, "Exclude cloud agent plugins")
	showSecrets := fs.Bool("show-secrets", false, "Show secret variable values in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin marketplace-plugins [--file <json>] [--show-secrets] [--json]")
		return 2
	}
	if templateFlagSet(fs, "page-size") && *pageSizeFlag < 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin marketplace-plugins [--file <json>] [--show-secrets] [--json] (page-size must be non-negative)")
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
	if templateFlagSet(fs, "search") {
		req["search"] = *searchFlag
	}
	if templateFlagSet(fs, "tag") {
		req["tags"] = []string(tagFlags)
	}
	if templateFlagSet(fs, "page-size") {
		req["page_size"] = int32(*pageSizeFlag)
	}
	if templateFlagSet(fs, "page-token") {
		req["page_token"] = *pageTokenFlag
	}
	if templateFlagSet(fs, "marketplace-id") {
		req["marketplace_id"] = *marketplaceIDFlag
	}
	if templateFlagSet(fs, "publisher-id") {
		req["publisher_id"] = *publisherIDFlag
	}
	if templateFlagSet(fs, "skip-team-admin-filter") {
		req["skip_team_admin_filter"] = *skipTeamAdminFlag
	}
	if templateFlagSet(fs, "exclude-cloud-agent-plugins") {
		req["exclude_cloud_agent_plugins"] = *excludeCloudAgentFlag
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListMarketplacePlugins(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if plugins, ok := res["plugins"].([]any); ok {
		res["plugins"] = redactPluginSecrets(plugins, *showSecrets)
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	plugins := messageSlice(res, "plugins")
	fmt.Fprintf(out, "plugins: %d\n", len(plugins))
	for _, entry := range plugins {
		plugin := messageMap(entry)
		fmt.Fprintf(out, "plugin %d %s status=%d marketplace_id=%d\n",
			messageInt64(plugin, "id"),
			messageString(plugin, "name"),
			messageInt32(plugin, "status"),
			messageInt64(plugin, "marketplace_id"),
		)
	}
	fmt.Fprintf(out, "has_more: %t\n", messageBool(res, "has_more"))
	if token := messageString(res, "next_page_token"); token != "" {
		fmt.Fprintf(out, "next_page_token: %s\n", token)
	}
	return 0
}

func runPluginMarketplaces(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin marketplaces", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin marketplaces [--file <json>] [--json]")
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

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListMarketplaces(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res = redactPluginSecrets(res, false).(map[string]any)

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	marketplaces := messageSlice(res, "marketplaces")
	fmt.Fprintf(out, "marketplaces: %d\n", len(marketplaces))
	for _, entry := range marketplaces {
		marketplace := messageMap(entry)
		fmt.Fprintf(out, "marketplace %d %s %s\n",
			messageInt64(marketplace, "id"),
			messageString(marketplace, "name"),
			messageString(marketplace, "git_url"),
		)
	}
	return 0
}

func runPluginManagedSkills(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin managed-skills", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin managed-skills [--file <json>] [--json]")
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

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetManagedSkills(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res = redactPluginSecrets(res, false).(map[string]any)

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	skills := messageSlice(res, "skills")
	fmt.Fprintf(out, "skills: %d\n", len(skills))
	for _, entry := range skills {
		skill := messageMap(entry)
		fmt.Fprintf(out, "skill %s %s enabled=%t disable_model_invocation=%t\n",
			messageString(skill, "id"),
			messageString(skill, "description"),
			messageBool(skill, "enabled"),
			messageBool(skill, "disable_model_invocation"),
		)
	}
	return 0
}

func runPluginPopularity(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin popularity", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	teamIDFlag := fs.Int("team-id", 0, "Team ID")
	useReplicaFlag := fs.Bool("use-replica", false, "Read from a replica")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin popularity [--file <json> | --team-id N] [--json]")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile && templateFlagSet(fs, "team-id") {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin popularity [--file <json> | --team-id N] [--json] (choose exactly one of --file or --team-id)")
		return 2
	}

	req := Message{}
	if hasFile {
		var err error
		req, err = readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	} else if templateFlagSet(fs, "team-id") {
		req["team_id"] = int32(*teamIDFlag)
	}
	if templateFlagSet(fs, "use-replica") {
		req["use_replica"] = *useReplicaFlag
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetTeamPluginPopularity(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	counts := messageSlice(res, "counts")
	fmt.Fprintf(out, "counts: %d\n", len(counts))
	for _, entry := range counts {
		count := messageMap(entry)
		fmt.Fprintf(out, "plugin_id: %d  member_install_count: %d\n",
			messageInt64(count, "plugin_id"),
			messageInt32(count, "member_install_count"),
		)
	}
	return 0
}
