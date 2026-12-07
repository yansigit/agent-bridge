package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
)

func printPluginUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go plugin <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  install (--file <json> | --stdin) [--show-secrets] [--json]   Install a plugin")
	fmt.Fprintln(w, "  uninstall (--file <json> | --plugin-id N) --yes [--json]   Uninstall a plugin")
	fmt.Fprintln(w, "  update (--file <json> | --stdin) [--show-secrets] [--json]   Update a plugin install")
	fmt.Fprintln(w, "  effective [--file <json>] [--show-secrets] [--json]   Show effective user plugins")
	fmt.Fprintln(w, "  marketplace-plugins [--file <json>] [--show-secrets] [--json]   List marketplace plugins")
	fmt.Fprintln(w, "  marketplaces [--file <json>] [--json]   List marketplaces")
	fmt.Fprintln(w, "  managed-skills [--file <json>] [--json]   List managed skills")
	fmt.Fprintln(w, "  popularity [--file <json> | --team-id N] [--json]   Show team plugin popularity")
}

func runPlugin(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printPluginUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printPluginUsage(opts.stdout())
		return 0
	case "install":
		return runPluginInstall(ctx, args[1:], opts)
	case "uninstall":
		return runPluginUninstall(ctx, args[1:], opts)
	case "update":
		return runPluginUpdate(ctx, args[1:], opts)
	case "effective":
		return runPluginEffective(ctx, args[1:], opts)
	case "marketplace-plugins":
		return runPluginMarketplacePlugins(ctx, args[1:], opts)
	case "marketplaces":
		return runPluginMarketplaces(ctx, args[1:], opts)
	case "managed-skills":
		return runPluginManagedSkills(ctx, args[1:], opts)
	case "popularity":
		return runPluginPopularity(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown plugin subcommand %q\n\n", args[0])
		printPluginUsage(opts.stderr())
		return 2
	}
}

func runPluginInstall(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin install", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	showSecrets := fs.Bool("show-secrets", false, "Show secret variable values in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin install (--file <json> | --stdin) [--show-secrets] [--json]")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin install (--file <json> | --stdin) [--show-secrets] [--json] (choose exactly one of --file or --stdin)")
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
	res, err := client.InstallUserPlugin(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), redactPluginSecrets(res, *showSecrets))
		return 0
	}
	printPluginInstallSummary(opts.stdout(), "installed plugin", res)
	return 0
}

func runPluginUpdate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin update", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request object from stdin")
	showSecrets := fs.Bool("show-secrets", false, "Show secret variable values in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin update (--file <json> | --stdin) [--show-secrets] [--json]")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	if hasFile == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin update (--file <json> | --stdin) [--show-secrets] [--json] (choose exactly one of --file or --stdin)")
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
	res, err := client.UpdateUserPluginInstall(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), redactPluginSecrets(res, *showSecrets))
		return 0
	}
	printPluginInstallSummary(opts.stdout(), "updated plugin install", res)
	return 0
}

func runPluginUninstall(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin uninstall", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	pluginIDFlag := fs.Int64("plugin-id", 0, "Plugin ID to uninstall")
	yes := fs.Bool("yes", false, "Confirm uninstalling the plugin")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin uninstall (--file <json> | --plugin-id N) --yes [--json]")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin uninstall (--file <json> | --plugin-id N) --yes [--json] (--yes is required; it uninstalls the plugin)")
		return 2
	}
	hasFile := strings.TrimSpace(*fileFlag) != ""
	hasPluginID := *pluginIDFlag != 0
	if hasFile == hasPluginID {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin uninstall (--file <json> | --plugin-id N) --yes [--json] (choose exactly one of --file or --plugin-id)")
		return 2
	}

	var req Message
	var err error
	if hasFile {
		req, err = readJSONObjectFile(*fileFlag)
	} else {
		if *pluginIDFlag <= 0 {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin uninstall (--file <json> | --plugin-id N) --yes [--json] (plugin-id must be a positive integer)")
			return 2
		}
		req = Message{"plugin_id": *pluginIDFlag}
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
	res, err := client.UninstallUserPlugin(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), redactPluginSecrets(res, true))
		return 0
	}
	fmt.Fprintf(opts.stdout(), "plugin_id: %d\n", messageInt64(req, "plugin_id"))
	fmt.Fprintf(opts.stdout(), "success: %t\n", messageBool(res, "success"))
	return 0
}

func runPluginEffective(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("plugin effective", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	showSecrets := fs.Bool("show-secrets", false, "Show secret variable values in output")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go plugin effective [--file <json>] [--show-secrets] [--json]")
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
	res, err := client.GetEffectiveUserPlugins(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), redactPluginSecrets(res, *showSecrets))
		return 0
	}

	out := opts.stdout()
	for _, entry := range messageSlice(res, "plugins") {
		effective := messageMap(entry)
		plugin := messageMap(effective["plugin"])
		fmt.Fprintf(out, "plugin %d %s enabled=%t team_required=%t install_mode=%d\n",
			messageInt64(plugin, "id"),
			messageString(plugin, "name"),
			messageBool(effective, "is_enabled"),
			messageBool(effective, "is_team_required"),
			messageInt32(effective, "install_mode"),
		)
	}
	for _, entry := range messageSlice(res, "marketplaces") {
		marketplace := messageMap(entry)
		fmt.Fprintf(out, "marketplace %d %s\n",
			messageInt64(marketplace, "id"),
			messageString(marketplace, "name"),
		)
	}
	return 0
}

func printPluginInstallSummary(w io.Writer, label string, res Message) {
	install := messageMap(res["install"])
	plugin := messageMap(install["plugin"])
	fmt.Fprintf(w, "%s: %s (id %d)\n", label, messageString(plugin, "name"), messageInt64(plugin, "id"))
	fmt.Fprintf(w, "plugin_id: %d\n", messageInt64(install, "plugin_id"))
	fmt.Fprintf(w, "user_id: %d\n", messageInt32(install, "user_id"))
	fmt.Fprintf(w, "is_enabled: %t\n", messageBool(install, "is_enabled"))
	if ref := messageString(install, "pinned_git_ref"); ref != "" {
		fmt.Fprintf(w, "pinned_git_ref: %s\n", ref)
	}
}

func messageInt64(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case int64:
		return v
	case int32:
		return int64(v)
	case int:
		return int64(v)
	}
	return 0
}

func isPluginSecretKey(key string) bool {
	lower := strings.ToLower(key)
	switch lower {
	case "variables", "configured_variables", "team_marketplace_configured_variables", "config_json":
		return true
	}
	return strings.Contains(lower, "token") ||
		strings.Contains(lower, "secret") ||
		strings.Contains(lower, "password") ||
		strings.Contains(lower, "api_key") ||
		strings.Contains(lower, "mcp_config")
}

func redactPluginSecrets(v any, showSecrets bool) any {
	if showSecrets {
		return v
	}
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if isPluginSecretKey(k) {
				out[k] = "[redacted]"
				continue
			}
			out[k] = redactPluginSecrets(val, false)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redactPluginSecrets(val, false)
		}
		return out
	default:
		return v
	}
}
