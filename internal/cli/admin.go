package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"agent-bridge/internal/grokbot"
)

type boolFlagger interface {
	IsBoolFlag() bool
}

// parseInterspersedFlags allows flags to appear before, between, or after positional args.
func parseInterspersedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs, posArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if len(arg) > 1 && arg[0] == '-' {
			name := strings.TrimPrefix(arg, "--")
			if name == arg {
				name = strings.TrimPrefix(arg, "-")
			}
			if strings.ContainsRune(name, '=') {
				flagArgs = append(flagArgs, arg)
				continue
			}
			flagArgs = append(flagArgs, arg)
			if f := fs.Lookup(name); f != nil {
				if bf, ok := f.Value.(boolFlagger); !ok || !bf.IsBoolFlag() {
					if i+1 < len(args) {
						i++
						flagArgs = append(flagArgs, args[i])
					}
				}
			}
			continue
		}
		posArgs = append(posArgs, arg)
	}
	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}
	if fs.NArg() > 0 {
		posArgs = append(posArgs, fs.Args()...)
	}
	return posArgs, nil
}

func resolveSingleBotArg(botFlag string, pos []string) (string, bool, error) {
	bf := strings.TrimSpace(botFlag)
	switch len(pos) {
	case 0:
		if bf == "" {
			return "", false, nil
		}
		return bf, true, nil
	case 1:
		p := strings.TrimSpace(pos[0])
		if p == "" {
			return "", false, errors.New("bot name must not be empty")
		}
		if bf != "" && bf != p {
			return "", false, fmt.Errorf("conflicting bot arguments %q and %q", bf, p)
		}
		return p, true, nil
	default:
		return "", false, fmt.Errorf("unexpected extra arguments: %s", strings.Join(pos[1:], " "))
	}
}

func printAdminUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go admin <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  definition <bot>              Inspect agent definition metadata (AdminGetGrokBotAgentDefinition)")
	fmt.Fprintln(w, "  todos <bot>                   List agent todos (ListGrokBotAgentTodos)")
	fmt.Fprintln(w, "  automations [<bot>|--account] List agent or account automations")
	fmt.Fprintln(w, "  automations delete <bot> <automation-id> [--time-zone <tz>]")
	fmt.Fprintln(w, "  automations enable|disable <bot> <automation-id> [--time-zone <tz>]")
	fmt.Fprintln(w, "  skills <bot>                  List agent skills (also: skills add/remove/update)")
	fmt.Fprintln(w, "  skills publish-snapshot --fingerprint <hex>   Publish a user skills snapshot")
	fmt.Fprintln(w, "  skills invalidate-cache       Invalidate the user skills cache")
	fmt.Fprintln(w, "  secrets [<bot>]               List secret names/metadata (never prints values)")
	fmt.Fprintln(w, "  secrets put [<bot>] --name <name> (--value-stdin | --value-file <path>) [--description <text>]")
	fmt.Fprintln(w, "  secrets delete [<bot>] --name <name>")
	fmt.Fprintln(w, "  memory [<bot>|--all]          List memory shard metadata")
	fmt.Fprintln(w, "  memory put <bot> [--profile-file <path>|--profile-stdin] [--log key=file ...]")
	fmt.Fprintln(w, "  plugins <bot>                 List agent plugins/connectors (read-only)")
	fmt.Fprintln(w, "  plugins set <bot> (--file <json> | --stdin)          Replace agent plugins (SetGrokBotAgentPlugins)")
	fmt.Fprintln(w, "  plugins set-variables <bot> (--file <json> | --stdin) Set plugin variables (SetGrokBotAgentPluginVariables)")
	fmt.Fprintln(w, "  capabilities                  Show runtime capabilities and user runtime settings")
	fmt.Fprintln(w, "  templates                     List agent templates (names/ids/descriptions)")
	fmt.Fprintln(w, "  transcript commit <bot>       Commit transcript entries/deletes from a JSON file")
}

func runAdmin(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printAdminUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printAdminUsage(opts.stdout())
		return 0
	case "definition":
		return runAdminDefinition(ctx, args[1:], opts)
	case "todos":
		return runAdminTodos(ctx, args[1:], opts)
	case "automations":
		return runAdminAutomations(ctx, args[1:], opts)
	case "skills":
		return runAdminSkills(ctx, args[1:], opts)
	case "secrets":
		return runAdminSecrets(ctx, args[1:], opts)
	case "memory":
		return runAdminMemory(ctx, args[1:], opts)
	case "plugins":
		return runAdminPlugins(ctx, args[1:], opts)
	case "capabilities":
		return runAdminCapabilities(ctx, args[1:], opts)
	case "templates":
		return runAdminTemplates(ctx, args[1:], opts)
	case "transcript":
		return runAdminTranscript(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown admin subcommand %q\n\n", args[0])
		printAdminUsage(opts.stderr())
		return 2
	}
}

func formatMs(ms int64) string {
	if ms <= 0 {
		return "-"
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func runAdminDefinition(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin definition", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	identityOnly := fs.Bool("identity-only", false, "Request identity metadata only")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil || !ok {
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		}
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin definition [--bot <name>] [--identity-only] [--json] <bot>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetAgentDefinition(ctx, agent.AgentID, *identityOnly)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if res.Refusal != "" && res.Identity == nil && res.Definition == nil {
		fmt.Fprintf(opts.stderr(), "error: definition refused: %s\n", res.Refusal)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	if res.Refusal != "" {
		fmt.Fprintf(out, "refusal: %s\n", res.Refusal)
	}
	if id := res.Identity; id != nil {
		fmt.Fprintf(out, "name: %s\n", nonEmptyOrDash(id.Name))
		fmt.Fprintf(out, "id: %s\n", nonEmptyOrDash(id.ID))
		fmt.Fprintf(out, "agent_id: %s\n", nonEmptyOrDash(id.AgentID))
		if id.LegacyAgentID != "" && id.LegacyAgentID != id.AgentID {
			fmt.Fprintf(out, "legacy_agent_id: %s\n", id.LegacyAgentID)
		}
		fmt.Fprintf(out, "harness: %s\n", nonEmptyOrDash(id.Harness))
		fmt.Fprintf(out, "kind: %s\n", nonEmptyOrDash(id.Kind))
		fmt.Fprintf(out, "visibility: %s\n", nonEmptyOrDash(id.Visibility))
		if id.Role != "" {
			fmt.Fprintf(out, "role: %s\n", id.Role)
		}
		if id.Title != "" {
			fmt.Fprintf(out, "title: %s\n", id.Title)
		}
		if id.Description != "" {
			fmt.Fprintf(out, "description: %s\n", id.Description)
		}
		if id.TeamID != nil {
			fmt.Fprintf(out, "team_id: %d\n", *id.TeamID)
		}
		if id.UserID != 0 {
			fmt.Fprintf(out, "user_id: %d\n", id.UserID)
		}
		if id.CreatedAtMs > 0 {
			fmt.Fprintf(out, "created_at: %s\n", formatMs(id.CreatedAtMs))
		}
		if id.UpdatedAtMs > 0 {
			fmt.Fprintf(out, "updated_at: %s\n", formatMs(id.UpdatedAtMs))
		}
		if id.DeletedAtMs != nil {
			fmt.Fprintf(out, "deleted_at: %s\n", formatMs(*id.DeletedAtMs))
		}
		if id.Slack != nil {
			fmt.Fprintf(out, "slack_linked: %t\n", id.Slack.Linked)
			if id.Slack.WorkspaceName != "" {
				fmt.Fprintf(out, "slack_workspace: %s\n", id.Slack.WorkspaceName)
			}
			if id.Slack.AppID != "" {
				fmt.Fprintf(out, "slack_app_id: %s\n", id.Slack.AppID)
			}
		}
	}
	if def := res.Definition; def != nil {
		fmt.Fprintf(out, "sessions: %d\n", len(def.Sessions))
		for _, s := range def.Sessions {
			fmt.Fprintf(out, "  - %s (%s)\n", s.SessionID, nonEmptyOrDash(s.Kind))
		}
		if len(def.RoomMembers) > 0 {
			fmt.Fprintf(out, "room_members: %d\n", len(def.RoomMembers))
			for _, m := range def.RoomMembers {
				fmt.Fprintf(out, "  - %s (%s, harness=%s)\n", nonEmptyOrDash(m.Name), m.AgentID, nonEmptyOrDash(m.Harness))
			}
		}
		if len(def.MemberOfRooms) > 0 {
			fmt.Fprintf(out, "member_of_rooms: %d\n", len(def.MemberOfRooms))
			for _, r := range def.MemberOfRooms {
				fmt.Fprintf(out, "  - %s (%s)\n", nonEmptyOrDash(r.Name), r.AgentID)
			}
		}
		if len(def.TemplateImports) > 0 {
			fmt.Fprintf(out, "template_imports: %d\n", len(def.TemplateImports))
			for _, ti := range def.TemplateImports {
				fmt.Fprintf(out, "  - %s (share_id=%s, v%d)\n", nonEmptyOrDash(ti.TemplateName), nonEmptyOrDash(ti.ShareID), ti.TemplateVersion)
			}
		}
		if len(def.MemoryShards) > 0 {
			fmt.Fprintf(out, "memory_shards: %d\n", len(def.MemoryShards))
			for _, ms := range def.MemoryShards {
				fmt.Fprintf(out, "  - scope=%s/%s v%d (profile_bytes=%d, logs=%d)\n", nonEmptyOrDash(ms.Scope), nonEmptyOrDash(ms.ScopeKey), ms.Version, ms.ProfileBytes, len(ms.LogKeys))
			}
		}
		if len(def.Routines) > 0 {
			fmt.Fprintf(out, "routines: %d\n", len(def.Routines))
			for _, rt := range def.Routines {
				fmt.Fprintf(out, "  - %s (%s)\n", rt.AutomationID, summarizeAutomation(rt))
			}
		}
		if len(def.RecipeSkills) > 0 {
			fmt.Fprintf(out, "recipe_skills: %d\n", len(def.RecipeSkills))
			for _, sk := range def.RecipeSkills {
				fmt.Fprintf(out, "  - %s: %s (%d bytes)\n", sk.ID, nonEmptyOrDash(sk.Description), sk.ContentBytes)
			}
		}
		if len(def.McpServers) > 0 {
			fmt.Fprintf(out, "mcp_servers: %d\n", len(def.McpServers))
			for _, ms := range def.McpServers {
				fmt.Fprintf(out, "  - %s (id=%s, type=%s, scope=%s)\n", nonEmptyOrDash(ms.Name), ms.ID, nonEmptyOrDash(ms.Type), nonEmptyOrDash(ms.Scope))
			}
		}
		if def.McpSettings != nil {
			tz := "-"
			if def.McpSettings.UserTimeZoneOverride != nil && *def.McpSettings.UserTimeZoneOverride != "" {
				tz = *def.McpSettings.UserTimeZoneOverride
			} else if def.McpSettings.UserTimeZone != nil && *def.McpSettings.UserTimeZone != "" {
				tz = *def.McpSettings.UserTimeZone
			}
			fmt.Fprintf(out, "mcp_settings: servers=%d timezone=%s\n", len(def.McpSettings.Servers), tz)
		}
	}
	return 0
}

func runAdminTodos(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin todos", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil || !ok {
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		}
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin todos [--bot <name>] [--json] <bot>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	todos, err := client.ListAgentTodos(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if todos == nil {
		todos = []grokbot.TodoItem{}
	}

	if *jsonOut {
		writeJSON(opts.stdout(), todos)
		return 0
	}
	if len(todos) == 0 {
		fmt.Fprintln(opts.stdout(), "No todos found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATUS\tCONTENT")
	for _, item := range todos {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", nonEmptyOrDash(item.ID), item.Status, strings.ReplaceAll(item.Content, "\n", " "))
	}
	_ = tw.Flush()
	return 0
}

func summarizeAutomation(a grokbot.AgentAutomation) string {
	if len(a.Record) > 0 {
		var parts []string
		for _, k := range []string{"name", "title", "schedule", "cron"} {
			if v, ok := a.Record[k].(string); ok && v != "" {
				parts = append(parts, fmt.Sprintf("%s=%s", k, v))
			}
		}
		if en, ok := a.Record["enabled"].(bool); ok {
			parts = append(parts, fmt.Sprintf("enabled=%t", en))
		} else if en, ok := a.Record["isEnabled"].(bool); ok {
			parts = append(parts, fmt.Sprintf("enabled=%t", en))
		}
		if len(parts) > 0 {
			return strings.Join(parts, " ")
		}
	}
	raw := strings.TrimSpace(strings.ReplaceAll(a.RecordJSON, "\n", " "))
	if raw == "" {
		return "-"
	}
	if len(raw) > 120 {
		return raw[:117] + "..."
	}
	return raw
}

func runAdminAutomations(ctx context.Context, args []string, opts Options) int {
	if len(args) > 0 {
		switch args[0] {
		case "delete":
			return runAdminAutomationsDelete(ctx, args[1:], opts)
		case "enable":
			return runAdminAutomationsEnable(ctx, args[1:], opts)
		case "disable":
			return runAdminAutomationsDisable(ctx, args[1:], opts)
		}
	}
	fs := flag.NewFlagSet("admin automations", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	accountFlag := fs.Bool("account", false, "List automations across the account (ListGrokBotAccountAutomations)")
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	tzFlag := fs.String("time-zone", "", "Optional IANA time zone (e.g. America/Chicago)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, hasBot, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin automations [--account] [--bot <name>] [--time-zone <tz>] [--json] [<bot>]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *accountFlag {
		var agentIDs []string
		if hasBot {
			agent, err := client.ResolveAgent(ctx, botTarget)
			if err != nil {
				fmt.Fprintf(opts.stderr(), "error: %v\n", err)
				return 1
			}
			agentIDs = []string{agent.AgentID}
		}
		groups, err := client.ListAccountAutomations(ctx, *tzFlag, agentIDs)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		if groups == nil {
			groups = []grokbot.AccountAutomationGroup{}
		}
		if *jsonOut {
			writeJSON(opts.stdout(), groups)
			return 0
		}
		if len(groups) == 0 {
			fmt.Fprintln(opts.stdout(), "No automations found.")
			return 0
		}
		tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "AGENT_ID\tAUTOMATION_ID\tSUMMARY")
		for _, g := range groups {
			if len(g.Automations) == 0 {
				status := "(none)"
				if g.Unavailable {
					status = "(unavailable)"
				} else if g.ReadIndividually {
					status = "(read_individually)"
				}
				fmt.Fprintf(tw, "%s\t-\t%s\n", g.AgentID, status)
				continue
			}
			for _, a := range g.Automations {
				fmt.Fprintf(tw, "%s\t%s\t%s\n", g.AgentID, a.AutomationID, summarizeAutomation(a))
			}
		}
		_ = tw.Flush()
		return 0
	}

	if !hasBot {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin automations [--account] [--bot <name>] [--time-zone <tz>] [--json] [<bot>]")
		return 2
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	autos, err := client.ListAgentAutomations(ctx, agent.AgentID, *tzFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if autos == nil {
		autos = []grokbot.AgentAutomation{}
	}
	if *jsonOut {
		writeJSON(opts.stdout(), autos)
		return 0
	}
	if len(autos) == 0 {
		fmt.Fprintln(opts.stdout(), "No automations found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "AUTOMATION_ID\tSUMMARY")
	for _, a := range autos {
		fmt.Fprintf(tw, "%s\t%s\n", a.AutomationID, summarizeAutomation(a))
	}
	_ = tw.Flush()
	return 0
}

func runAdminSkills(ctx context.Context, args []string, opts Options) int {
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			out := opts.stdout()
			fmt.Fprintln(out, "Usage:")
			fmt.Fprintln(out, "  gbot-go admin skills [list] [--bot <name>] [--json] [<bot>]")
			fmt.Fprintln(out, "  gbot-go admin skills add [--bot <name>] (--content <text> | --file <path>) [--description <text>] [--json] [<bot>] <name> [<content>]")
			fmt.Fprintln(out, "  gbot-go admin skills remove [--bot <name>] [--json] [<bot>] <name>")
			fmt.Fprintln(out, "  gbot-go admin skills update [--bot <name>] --name <skill> [--description <text>] (--content <text> | --content-file <path>) [--json] <bot>")
			fmt.Fprintln(out, "  gbot-go admin skills publish-snapshot --fingerprint <hex> [--json]")
			fmt.Fprintln(out, "  gbot-go admin skills invalidate-cache [--json]")
			return 0
		case "list":
			return runAdminSkillsList(ctx, args[1:], opts)
		case "add":
			return runAdminSkillsAdd(ctx, args[1:], opts)
		case "remove":
			return runAdminSkillsRemove(ctx, args[1:], opts)
		case "update":
			return runAdminSkillsUpdate(ctx, args[1:], opts)
		case "publish-snapshot":
			return runAdminSkillsPublishSnapshot(ctx, args[1:], opts)
		case "invalidate-cache":
			return runAdminSkillsInvalidateCache(ctx, args[1:], opts)
		}
	}
	return runAdminSkillsList(ctx, args, opts)
}

func runAdminSkillsList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin skills", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil || !ok {
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		}
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin skills [--bot <name>] [--json] <bot>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	skills, err := client.ListAgentSkills(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if skills == nil {
		skills = []grokbot.AgentSkill{}
	}
	if *jsonOut {
		writeJSON(opts.stdout(), skills)
		return 0
	}
	if len(skills) == 0 {
		fmt.Fprintln(opts.stdout(), "No skills found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tID\tSOURCE\tDESCRIPTION")
	for _, s := range skills {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", nonEmptyOrDash(s.Name), nonEmptyOrDash(s.ID), nonEmptyOrDash(s.Source), nonEmptyOrDash(strings.ReplaceAll(s.Description, "\n", " ")))
	}
	_ = tw.Flush()
	return 0
}

func runAdminSkillsAdd(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin skills add", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	descFlag := fs.String("description", "", "Optional skill description")
	contentFlag := fs.String("content", "", "Skill content (markdown/text)")
	fileFlag := fs.String("file", "", "Read skill content from local file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	var botTarget, skillName, extraContent string
	if strings.TrimSpace(*botFlag) != "" {
		botTarget = strings.TrimSpace(*botFlag)
		switch len(pos) {
		case 1:
			skillName = pos[0]
		case 2:
			skillName = pos[0]
			extraContent = pos[1]
		default:
			fmt.Fprintln(opts.stderr(), "usage: gbot-go admin skills add [--bot <name>] (--content <text> | --file <path>) [--description <text>] [--json] [<bot>] <name>")
			return 2
		}
	} else {
		switch len(pos) {
		case 2:
			botTarget = pos[0]
			skillName = pos[1]
		case 3:
			botTarget = pos[0]
			skillName = pos[1]
			extraContent = pos[2]
		default:
			fmt.Fprintln(opts.stderr(), "usage: gbot-go admin skills add [--bot <name>] (--content <text> | --file <path>) [--description <text>] [--json] <bot> <name>")
			return 2
		}
	}
	skillName = strings.TrimSpace(skillName)
	if skillName == "" {
		fmt.Fprintln(opts.stderr(), "error: skill name is required")
		return 2
	}

	content := *contentFlag
	if *fileFlag != "" {
		if content != "" || extraContent != "" {
			fmt.Fprintln(opts.stderr(), "error: specify only one of --file, --content, or inline content")
			return 2
		}
		raw, err := os.ReadFile(*fileFlag)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading skill file %s: %v\n", *fileFlag, err)
			return 1
		}
		content = string(raw)
	} else if content == "" {
		content = extraContent
	}
	if strings.TrimSpace(content) == "" {
		fmt.Fprintln(opts.stderr(), "error: AddGrokBotAgentSkill requires non-empty skill content (pass --content <text>, --file <path>, or positional <content>)")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.AddAgentSkill(ctx, agent.AgentID, skillName, *descFlag, content)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	if res.Skill != nil {
		fmt.Fprintf(opts.stdout(), "added skill %s (%s)\n", nonEmptyOrDash(res.Skill.Name), nonEmptyOrDash(res.Skill.SourcePath))
	} else {
		fmt.Fprintf(opts.stdout(), "added skill %s (plugins=%d)\n", skillName, len(res.Plugins))
	}
	return 0
}

func runAdminSkillsRemove(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin skills remove", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	var botTarget, skillName string
	if strings.TrimSpace(*botFlag) != "" {
		if len(pos) != 1 {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go admin skills remove [--bot <name>] [--json] [<bot>] <name>")
			return 2
		}
		botTarget = strings.TrimSpace(*botFlag)
		skillName = pos[0]
	} else {
		if len(pos) != 2 {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go admin skills remove [--bot <name>] [--json] <bot> <name>")
			return 2
		}
		botTarget = pos[0]
		skillName = pos[1]
	}
	skillName = strings.TrimSpace(skillName)
	if skillName == "" {
		fmt.Fprintln(opts.stderr(), "error: skill name is required")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.RemoveAgentSkill(ctx, agent.AgentID, skillName)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "removed skill %s (plugins=%d)\n", skillName, len(res.Plugins))
	return 0
}

func runAdminSecrets(ctx context.Context, args []string, opts Options) int {
	if len(args) > 0 {
		switch args[0] {
		case "put":
			return runAdminSecretsPut(ctx, args[1:], opts)
		case "delete":
			return runAdminSecretsDelete(ctx, args[1:], opts)
		}
	}
	fs := flag.NewFlagSet("admin secrets", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID (ListGrokBotSecretsRequest.id)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, hasBot, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin secrets [--bot <name>] [--json] [<bot>]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	var agentID string
	if hasBot {
		agent, err := client.ResolveAgent(ctx, botTarget)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		agentID = agent.AgentID
	}
	secrets, err := client.ListSecrets(ctx, agentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if secrets == nil {
		secrets = []grokbot.SecretMetadata{}
	}
	if *jsonOut {
		writeJSON(opts.stdout(), secrets)
		return 0
	}
	if len(secrets) == 0 {
		fmt.Fprintln(opts.stdout(), "No secrets found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tDESCRIPTION\tCREATED_AT\tUPDATED_AT")
	for _, s := range secrets {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", nonEmptyOrDash(s.Name), nonEmptyOrDash(strings.ReplaceAll(s.Description, "\n", " ")), formatMs(s.CreatedAtMs), formatMs(s.UpdatedAtMs))
	}
	_ = tw.Flush()
	return 0
}

func runAdminMemory(ctx context.Context, args []string, opts Options) int {
	if len(args) > 0 && args[0] == "put" {
		return runAdminMemoryPut(ctx, args[1:], opts)
	}
	fs := flag.NewFlagSet("admin memory", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	allFlag := fs.Bool("all", false, "Show memory shards for all bots on the account")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, hasBot, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin memory [--bot <name>] [--all] [--json] [<bot>]")
		return 2
	}
	if !*allFlag && !hasBot {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin memory [--bot <name>] [--all] [--json] <bot>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	var filterAgentID string
	if hasBot {
		agent, err := client.ResolveAgent(ctx, botTarget)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		filterAgentID = agent.AgentID
	}

	shards, err := client.ListMemoryShards(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	filtered := make([]grokbot.MemoryShardMetadata, 0, len(shards))
	for _, s := range shards {
		if filterAgentID != "" && s.AgentID != filterAgentID {
			continue
		}
		filtered = append(filtered, s)
	}

	if *jsonOut {
		writeJSON(opts.stdout(), filtered)
		return 0
	}
	if len(filtered) == 0 {
		fmt.Fprintln(opts.stdout(), "No memory shards found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "AGENT_ID\tHARNESS\tVERSION\tPROFILE_BYTES\tLOG_COUNT\tLOG_KEYS")
	for _, s := range filtered {
		keys := "-"
		if len(s.LogKeys) > 0 {
			keys = strings.Join(s.LogKeys, ",")
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%s\n", nonEmptyOrDash(s.AgentID), s.Harness, s.Version, s.ProfileBytes, s.LogCount, keys)
	}
	_ = tw.Flush()
	return 0
}

func runAdminPlugins(ctx context.Context, args []string, opts Options) int {
	if len(args) > 0 {
		switch args[0] {
		case "set":
			return runAdminPluginsSet(ctx, args[1:], opts)
		case "set-variables":
			return runAdminPluginsSetVariables(ctx, args[1:], opts)
		}
	}
	fs := flag.NewFlagSet("admin plugins", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil || !ok {
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		}
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin plugins [--bot <name>] [--json] <bot>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetAgentPlugins(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	out := opts.stdout()
	if res.Marketplace != nil {
		fmt.Fprintf(out, "marketplace: %s (id=%d)\n", nonEmptyOrDash(res.Marketplace.DisplayName), res.Marketplace.MarketplaceID)
	}
	if len(res.Plugins) == 0 {
		fmt.Fprintln(out, "No plugins configured.")
		return 0
	}
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "PLUGIN_ID\tNAME\tDISPLAY_NAME\tMODE\tCONNECTOR\tVAR_NAMES\tCONFIGURED_VARS\tMCP_SERVERS\tSKILLS")
	for _, p := range res.Plugins {
		vars := "-"
		if len(p.VariableNames) > 0 {
			vars = strings.Join(p.VariableNames, ",")
		}
		mcps := "-"
		if len(p.McpServerNames) > 0 {
			mcps = strings.Join(p.McpServerNames, ",")
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%t\t%s\t%d\n",
			p.PluginID,
			nonEmptyOrDash(p.Name),
			nonEmptyOrDash(p.DisplayName),
			nonEmptyOrDash(p.InstallMode),
			nonEmptyOrDash(p.ConnectorType),
			vars,
			p.HasConfiguredVariables,
			mcps,
			len(p.Skills),
		)
	}
	_ = tw.Flush()
	return 0
}

// CapabilitiesReport combines GetGrokBotRuntimeCapabilities and GetGrokBotUserRuntimeSettings.
type CapabilitiesReport struct {
	Capabilities grokbot.RuntimeCapabilities `json:"capabilities"`
	Settings     grokbot.UserRuntimeSettings `json:"settings"`
}

func runAdminCapabilities(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin capabilities", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin capabilities [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	caps, err := client.GetRuntimeCapabilities(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	settings, err := client.GetUserRuntimeSettings(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	report := CapabilitiesReport{
		Capabilities: caps,
		Settings:     settings,
	}
	if *jsonOut {
		writeJSON(opts.stdout(), report)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "durable_identity_enabled: %t\n", caps.DurableIdentityEnabled)
	fmt.Fprintf(out, "durable_identity_writes_enabled: %t\n", caps.DurableIdentityWritesEnabled)
	fmt.Fprintf(out, "temporal_creation_enabled: %t\n", caps.TemporalCreationEnabled)
	fmt.Fprintf(out, "agent_messaging_enabled: %t\n", caps.AgentMessagingEnabled)
	fmt.Fprintf(out, "server_rooms_enabled: %t\n", caps.ServerRoomsEnabled)
	if settings.UpdatedAtMs > 0 {
		fmt.Fprintf(out, "settings_updated_at: %s\n", formatMs(settings.UpdatedAtMs))
	}
	if settings.HasSeenOnboarding != nil {
		fmt.Fprintf(out, "has_seen_onboarding: %t\n", *settings.HasSeenOnboarding)
	}
	fmt.Fprintf(out, "pinned_agent_ids: %s\n", joinOrDash(settings.PinnedAgentIDs))
	fmt.Fprintf(out, "sidebar_sections: %d\n", len(settings.SidebarSections))
	for _, sec := range settings.SidebarSections {
		fmt.Fprintf(out, "  - %s (%s): %s\n", nonEmptyOrDash(sec.Name), sec.ID, joinOrDash(sec.AgentIDs))
	}
	return 0
}

func joinOrDash(items []string) string {
	if len(items) == 0 {
		return "-"
	}
	return strings.Join(items, ",")
}

func runAdminTemplates(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin templates", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin templates [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	templates, err := client.ListTemplates(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if templates == nil {
		templates = []grokbot.TemplateSummary{}
	}
	if *jsonOut {
		writeJSON(opts.stdout(), templates)
		return 0
	}
	if len(templates) == 0 {
		fmt.Fprintln(opts.stdout(), "No templates found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSHARE_ID\tDESCRIPTION")
	for _, t := range templates {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", nonEmptyOrDash(t.Name), nonEmptyOrDash(t.ShareID), nonEmptyOrDash(strings.ReplaceAll(t.Description, "\n", " ")))
	}
	_ = tw.Flush()
	return 0
}

// Keep json import referenced cleanly if needed.
var _ = json.Marshal
