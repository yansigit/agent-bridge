package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"agent-bridge/internal/grokbot"
)

func printTemplateUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go template <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  create --file <json> [--json]                               Create a template from a JSON request")
	fmt.Fprintln(w, "  delete <template-id> --yes [--json]                         Delete a template")
	fmt.Fprintln(w, "  visibility <template-id> --value <enum> [--json]            Set template visibility (0..2 or name)")
	fmt.Fprintln(w, "  activate-version --file <json> [--json]                     Activate a template version")
	fmt.Fprintln(w, "  version --file <json> [--json]                              Get a template version")
	fmt.Fprintln(w, "  for-agent <bot> [--json]                                    Get the template for a source agent")
	fmt.Fprintln(w, "  export-policy [--json]                                      Get the template export policy")
	fmt.Fprintln(w, "  public --file <json> [--json]                               Get a public template")
	fmt.Fprintln(w, "  import-details --file <json> [--json]                       Get template import details")
	fmt.Fprintln(w, "  create-agent --file <json> [--json]                         Create an agent from a template")
}

func runTemplate(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printTemplateUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printTemplateUsage(opts.stdout())
		return 0
	case "create":
		return runTemplateCreate(ctx, args[1:], opts)
	case "delete":
		return runTemplateDelete(ctx, args[1:], opts)
	case "visibility":
		return runTemplateVisibility(ctx, args[1:], opts)
	case "activate-version":
		return runTemplateActivateVersion(ctx, args[1:], opts)
	case "version":
		return runTemplateVersion(ctx, args[1:], opts)
	case "for-agent":
		return runTemplateForAgent(ctx, args[1:], opts)
	case "export-policy":
		return runTemplateExportPolicy(ctx, args[1:], opts)
	case "public":
		return runTemplatePublic(ctx, args[1:], opts)
	case "import-details":
		return runTemplateImportDetails(ctx, args[1:], opts)
	case "create-agent":
		return runTemplateCreateAgent(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown template subcommand %q\n\n", args[0])
		printTemplateUsage(opts.stderr())
		return 2
	}
}

func templateFlagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func parseTemplateVisibility(s string) (int32, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "unspecified", "grok_bot_template_visibility_unspecified":
		return 0, true
	case "public", "grok_bot_template_visibility_public":
		return 1, true
	case "team", "grok_bot_template_visibility_team":
		return 2, true
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	if err != nil {
		return 0, false
	}
	return int32(n), true
}

func runTemplateCreate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("template create", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 || strings.TrimSpace(*fileFlag) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template create --file <json> [--json]")
		return 2
	}
	req, err := readJSONObjectFile(*fileFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.CreateTemplate(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "created template")
	printMap(opts.stdout(), res)
	return 0
}

func runTemplateDelete(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("template delete", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	yes := fs.Bool("yes", false, "Confirm deletion")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template delete <template-id> --yes [--json]")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template delete <template-id> --yes [--json] (--yes is required to delete)")
		return 2
	}
	templateID := strings.TrimSpace(pos[0])

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if err := client.DeleteTemplate(ctx, templateID); err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res := Message{"share_id": templateID, "deleted": true}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "deleted template %s\n", templateID)
	return 0
}

func runTemplateVisibility(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("template visibility", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	valueFlag := fs.String("value", "", "Visibility (0..2 or public/team/unspecified)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" || !templateFlagSet(fs, "value") {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template visibility <template-id> --value <enum> [--json]")
		return 2
	}
	visibility, ok := parseTemplateVisibility(*valueFlag)
	if !ok {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template visibility <template-id> --value <enum> [--json] (value must be 0..2 or public/team/unspecified)")
		return 2
	}
	templateID := strings.TrimSpace(pos[0])

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.SetTemplateVisibility(ctx, templateID, visibility)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "updated template %s visibility=%d\n", templateID, visibility)
	printMap(opts.stdout(), res)
	return 0
}

func runTemplateActivateVersion(ctx context.Context, args []string, opts Options) int {
	return runTemplateVersionRequest(ctx, args, opts, "activate-version", "activated template version",
		func(ctx context.Context, c *grokbot.Client, req Message) (Message, error) {
			return c.ActivateTemplateVersion(ctx, req)
		})
}

func runTemplateVersion(ctx context.Context, args []string, opts Options) int {
	return runTemplateVersionRequest(ctx, args, opts, "version", "",
		func(ctx context.Context, c *grokbot.Client, req Message) (Message, error) {
			return c.GetTemplateVersion(ctx, req)
		})
}

func runTemplateVersionRequest(ctx context.Context, args []string, opts Options, label, confirm string, call func(context.Context, *grokbot.Client, Message) (Message, error)) int {
	fs := flag.NewFlagSet("template "+label, flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	shareIDFlag := fs.String("share-id", "", "Template share ID")
	versionFlag := fs.Uint("version", 0, "Template version")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	var req Message
	if strings.TrimSpace(*fileFlag) != "" {
		if len(pos) != 0 || templateFlagSet(fs, "share-id") || templateFlagSet(fs, "version") {
			fmt.Fprintf(opts.stderr(), "usage: gbot-go template %s --file <json> [--json]\n", label)
			return 2
		}
		req, err = readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	} else {
		if len(pos) > 1 {
			fmt.Fprintf(opts.stderr(), "usage: gbot-go template %s --file <json> [--json]\n", label)
			return 2
		}
		shareID := strings.TrimSpace(*shareIDFlag)
		if len(pos) == 1 {
			if shareID != "" && shareID != strings.TrimSpace(pos[0]) {
				fmt.Fprintf(opts.stderr(), "usage: gbot-go template %s --file <json> [--json]\n", label)
				return 2
			}
			shareID = strings.TrimSpace(pos[0])
		}
		if shareID == "" || !templateFlagSet(fs, "version") {
			fmt.Fprintf(opts.stderr(), "usage: gbot-go template %s --file <json> [--json]\n", label)
			return 2
		}
		req = Message{"share_id": shareID, "version": uint32(*versionFlag)}
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := call(ctx, client, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	if confirm != "" {
		fmt.Fprintln(opts.stdout(), confirm)
	}
	printMap(opts.stdout(), res)
	return 0
}

func runTemplateForAgent(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("template for-agent", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botName, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template for-agent <bot> [--json]")
		return 2
	}
	if !ok {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template for-agent <bot> [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botName)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetTemplateForSourceAgent(ctx, agent.AgentID)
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

func runTemplateExportPolicy(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("template export-policy", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template export-policy [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetTemplateExportPolicy(ctx)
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

func runTemplatePublic(ctx context.Context, args []string, opts Options) int {
	return runTemplateShareRequest(ctx, args, opts, "public", "usage: gbot-go template public --file <json> [--json]",
		func(ctx context.Context, c *grokbot.Client, req Message) (Message, error) {
			return c.GetPublicTemplate(ctx, req)
		})
}

func runTemplateImportDetails(ctx context.Context, args []string, opts Options) int {
	return runTemplateShareRequest(ctx, args, opts, "import-details", "usage: gbot-go template import-details --file <json> [--json]",
		func(ctx context.Context, c *grokbot.Client, req Message) (Message, error) {
			return c.GetTemplateImportDetails(ctx, req)
		})
}

func runTemplateShareRequest(ctx context.Context, args []string, opts Options, label, usage string, call func(context.Context, *grokbot.Client, Message) (Message, error)) int {
	fs := flag.NewFlagSet("template "+label, flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	shareIDFlag := fs.String("share-id", "", "Template share ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	var req Message
	if strings.TrimSpace(*fileFlag) != "" {
		if len(pos) != 0 || templateFlagSet(fs, "share-id") {
			fmt.Fprintln(opts.stderr(), usage)
			return 2
		}
		req, err = readJSONObjectFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 2
		}
	} else {
		if len(pos) > 1 {
			fmt.Fprintln(opts.stderr(), usage)
			return 2
		}
		shareID := strings.TrimSpace(*shareIDFlag)
		if len(pos) == 1 {
			if shareID != "" && shareID != strings.TrimSpace(pos[0]) {
				fmt.Fprintln(opts.stderr(), usage)
				return 2
			}
			shareID = strings.TrimSpace(pos[0])
		}
		if shareID == "" {
			fmt.Fprintln(opts.stderr(), usage)
			return 2
		}
		req = Message{"share_id": shareID}
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := call(ctx, client, req)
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

func runTemplateCreateAgent(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("template create-agent", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 || strings.TrimSpace(*fileFlag) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go template create-agent --file <json> [--json]")
		return 2
	}
	req, err := readJSONObjectFile(*fileFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.CreateAgentFromTemplate(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "created agent from template")
	printMap(opts.stdout(), res)
	return 0
}
