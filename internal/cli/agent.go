package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"agent-bridge/internal/grokbot"
)

func printAgentUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go agent <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  create --name <name> --instructions-file <path> [--description <text>] [--send-instructions] [--json]")
	fmt.Fprintln(w, "      Create a new temporal-harness GrokBot agent.")
	fmt.Fprintln(w, "  probe-create [--json]")
	fmt.Fprintln(w, "      Diagnostic matrix: probe CreateGrokBotTemporalAgent / CreateGrokBotAgent variants.")
	fmt.Fprintln(w, "  update <name-or-id> [--name <name>] [--description <text>] [--title <text>] [--purpose-file <path>] [--json]")
	fmt.Fprintln(w, "      Update an agent via UpdateGrokBotAgent (preserves unchanged fields including avatar).")
	fmt.Fprintln(w, "  delete <name-or-id> [--json]")
	fmt.Fprintln(w, "      Delete an agent via DeleteGrokBotAgent (requires exact name or ID match).")
	fmt.Fprintln(w, "  main [<name>] [--json]")
	fmt.Fprintln(w, "      Get or set the local default (main) agent for an account in ~/.config/grokbot-go/config.json.")
	fmt.Fprintln(w, "  sessions <name-or-id> [--json]")
	fmt.Fprintln(w, "      List sessions for an agent via ListGrokBotAgentSessions.")
	fmt.Fprintln(w, "  message <from-bot> --to <agent-id> (--text <text> | --stdin) [--message-id <id>] [--json]")
	fmt.Fprintln(w, "      Send an agent-to-agent message via SendGrokBotAgentMessage.")
	fmt.Fprintln(w, "  visibility <bot> --value <enum> [--json]")
	fmt.Fprintln(w, "      Set agent visibility via SetGrokBotAgentVisibility (0..2 or owner/team/unspecified).")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "RPC choice:")
	fmt.Fprintln(w, "  Calls aiserver.v1.GrokBotService/CreateGrokBotTemporalAgent without the")
	fmt.Fprintln(w, "  purpose field (temporal create rejects purpose with HTTP 400, while box")
	fmt.Fprintln(w, "  agents created via CreateGrokBotAgent cannot receive messages without a box).")
}

func printAgentCreateUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go agent create --name <name> --instructions-file <path> [--description <text>] [--send-instructions] [--json]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --name <name>                 Agent display name (required)")
	fmt.Fprintln(w, "  --instructions-file <path>    Path to non-empty instructions file (required; not attached via create API)")
	fmt.Fprintln(w, "  --description <text>          Optional description (default \"\")")
	fmt.Fprintln(w, "  --send-instructions           Send the instructions file content as the first message after creation")
	fmt.Fprintln(w, "  --json                        Output created agent as JSON")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "RPC choice:")
	fmt.Fprintln(w, "  Uses CreateGrokBotTemporalAgent (with CreateGrokBotAgentRequest, harness=TEMPORAL)")
	fmt.Fprintln(w, "  without the purpose field, because the backend rejects purpose on temporal")
	fmt.Fprintln(w, "  create (HTTP 400). Pass --send-instructions to send the file as the first message.")
}

func printAgentUpdateUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go agent update <name-or-id> [--name <name>] [--description <text>] [--title <text>] [--purpose-file <path>] [--json]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --name <name>                 New display name")
	fmt.Fprintln(w, "  --description <text>          New description")
	fmt.Fprintln(w, "  --title <text>                New title")
	fmt.Fprintln(w, "  --purpose-file <path>         Unsupported by UpdateGrokBotAgentRequest in schema 0.51.0 (no purpose field)")
	fmt.Fprintln(w, "  --json                        Output updated agent as JSON")
}

func runAgent(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printAgentUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printAgentUsage(opts.stdout())
		return 0
	case "create":
		return runAgentCreate(ctx, args[1:], opts)
	case "probe-create":
		return runAgentProbeCreate(ctx, args[1:], opts)
	case "update":
		return runAgentUpdate(ctx, args[1:], opts)
	case "delete":
		return runAgentDelete(ctx, args[1:], opts)
	case "main":
		return runAgentMain(args[1:], opts)
	case "sessions":
		return runAgentSessions(ctx, args[1:], opts)
	case "message":
		return runAgentMessage(ctx, args[1:], opts)
	case "visibility":
		return runAgentVisibility(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown agent subcommand %q\n\n", args[0])
		printAgentUsage(opts.stderr())
		return 2
	}
}

// CreateAgentReport is the JSON output of `gbot-go agent create`.
type CreateAgentReport struct {
	grokbot.Agent
	InstructionsAttached  bool   `json:"instructions_attached"`
	Note                  string `json:"note"`
	InstructionsMessageID string `json:"instructions_message_id,omitempty"`
}

const temporalNoPresetInstructionsNote = "temporal agents cannot take preset instructions through this API; --instructions-file was NOT attached"

func runAgentCreate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("agent create", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	nameFlag := fs.String("name", "", "Agent display name (required)")
	instructionsFileFlag := fs.String("instructions-file", "", "Path to instructions file (required)")
	descFlag := fs.String("description", "", "Optional description (default \"\")")
	sendInstructions := fs.Bool("send-instructions", false, "Send instructions file content as first message")
	jsonOut := fs.Bool("json", false, "Output JSON")
	fs.Usage = func() {
		printAgentCreateUsage(opts.stderr())
	}

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintf(opts.stderr(), "error: unexpected positional arguments: %s\n", strings.Join(pos, " "))
		printAgentCreateUsage(opts.stderr())
		return 2
	}

	name := strings.TrimSpace(*nameFlag)
	if name == "" {
		fmt.Fprintln(opts.stderr(), "error: --name is required")
		printAgentCreateUsage(opts.stderr())
		return 2
	}
	instrPath := strings.TrimSpace(*instructionsFileFlag)
	if instrPath == "" {
		fmt.Fprintln(opts.stderr(), "error: --instructions-file is required")
		printAgentCreateUsage(opts.stderr())
		return 2
	}

	rawInstr, err := os.ReadFile(instrPath)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error reading instructions file %s: %v\n", instrPath, err)
		return 1
	}
	instructions := string(rawInstr)
	if strings.TrimSpace(instructions) == "" {
		fmt.Fprintf(opts.stderr(), "error: instructions file %s is empty\n", instrPath)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	agent, err := client.CreateTemporalAgent(ctx, name, *descFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	var sentMsgID string
	if *sendInstructions {
		sessionID, err := client.EnsureSession(ctx, agent.AgentID)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "created agent %s (%s), but error resolving session: %v\n", agent.AgentID, agent.Name, err)
			return 1
		}
		receipt, err := client.SendMessage(ctx, agent.AgentID, sessionID, instructions, "")
		if err != nil {
			fmt.Fprintf(opts.stderr(), "created agent %s (%s), but error sending instructions: %v\n", agent.AgentID, agent.Name, err)
			return 1
		}
		sentMsgID = receipt.MessageID
	}

	if *jsonOut {
		writeJSON(opts.stdout(), CreateAgentReport{
			Agent:                 agent,
			InstructionsAttached:  false,
			Note:                  temporalNoPresetInstructionsNote,
			InstructionsMessageID: sentMsgID,
		})
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "id: %s\n", agent.AgentID)
	fmt.Fprintf(out, "name: %s\n", agent.Name)
	if agent.Harness != "" {
		fmt.Fprintf(out, "harness: %s\n", agent.Harness)
	}
	fmt.Fprintf(out, "note: %s\n", temporalNoPresetInstructionsNote)
	if sentMsgID != "" {
		fmt.Fprintf(out, "message_id: %s\n", sentMsgID)
	}
	return 0
}

func printAgentProbeCreateUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go agent probe-create [--account <name>] [--json]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Diagnostic command: attempts agent creation across 10 request variants using")
	fmt.Fprintln(w, "throwaway names (probe-<variant>-<6 random lowercase letters>) and prints one")
	fmt.Fprintln(w, "line per variant: variant name, HTTP status / Connect code, created agent_id.")
}

func formatProbeResultLine(r grokbot.CreateProbeResult) string {
	status := "ERROR"
	if r.StatusCode > 0 {
		if r.ConnectCode != "" {
			status = fmt.Sprintf("HTTP %d [%s]", r.StatusCode, r.ConnectCode)
		} else {
			status = fmt.Sprintf("HTTP %d", r.StatusCode)
		}
	}
	if r.AgentID != "" {
		return fmt.Sprintf("%-18s  %-28s  agent_id=%s  name=%s", r.Variant, status, r.AgentID, r.RequestName)
	}
	msg := strings.Join(strings.Fields(r.Error), " ")
	if msg != "" {
		return fmt.Sprintf("%-18s  %-28s  name=%s  err=%s", r.Variant, status, r.RequestName, msg)
	}
	return fmt.Sprintf("%-18s  %-28s  name=%s", r.Variant, status, r.RequestName)
}

func runAgentProbeCreate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("agent probe-create", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	fs.Usage = func() {
		printAgentProbeCreateUsage(opts.stderr())
	}

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintf(opts.stderr(), "error: unexpected positional arguments: %s\n", strings.Join(pos, " "))
		printAgentProbeCreateUsage(opts.stderr())
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	var onResult func(grokbot.CreateProbeResult)
	if !*jsonOut {
		out := opts.stdout()
		onResult = func(r grokbot.CreateProbeResult) {
			fmt.Fprintln(out, formatProbeResultLine(r))
		}
	}

	results, err := client.ProbeCreate(ctx, onResult)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), results)
	}
	return 0
}

func runAgentUpdate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("agent update", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	nameFlag := fs.String("name", "", "New display name")
	descFlag := fs.String("description", "", "New description")
	titleFlag := fs.String("title", "", "New title")
	purposeFileFlag := fs.String("purpose-file", "", "Path to purpose/instructions file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	fs.Usage = func() {
		printAgentUpdateUsage(opts.stderr())
	}

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		printAgentUpdateUsage(opts.stderr())
		return 2
	}
	target := strings.TrimSpace(pos[0])

	var setFlags = make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	if setFlags["purpose-file"] || strings.TrimSpace(*purposeFileFlag) != "" {
		fmt.Fprintln(opts.stderr(), "error: --purpose-file is not supported: aiserver.v1.UpdateGrokBotAgentRequest has no purpose field in proto schema 0.51.0 (only id, name, description, title, and avatar fields; use \"agent create\" or \"admin skills add\")")
		return 2
	}

	var patch grokbot.UpdateAgentPatch
	if setFlags["name"] {
		trimmed := strings.TrimSpace(*nameFlag)
		if trimmed == "" {
			fmt.Fprintln(opts.stderr(), "error: --name must not be empty")
			return 2
		}
		patch.Name = &trimmed
	}
	if setFlags["description"] {
		v := *descFlag
		patch.Description = &v
	}
	if setFlags["title"] {
		v := *titleFlag
		patch.Title = &v
	}
	if patch.Name == nil && patch.Description == nil && patch.Title == nil {
		fmt.Fprintln(opts.stderr(), "error: at least one of --name, --description, or --title is required")
		printAgentUpdateUsage(opts.stderr())
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	updated, err := client.UpdateAgent(ctx, target, patch)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), updated)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "id: %s\n", updated.ID)
	fmt.Fprintf(out, "agent_id: %s\n", updated.AgentID)
	fmt.Fprintf(out, "name: %s\n", updated.Name)
	if updated.Title != "" {
		fmt.Fprintf(out, "title: %s\n", updated.Title)
	}
	if updated.Description != "" {
		fmt.Fprintf(out, "description: %s\n", updated.Description)
	}
	return 0
}

// DeleteAgentReport is the JSON output of `gbot-go agent delete`.
type DeleteAgentReport struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id"`
	AgentID string `json:"agent_id"`
	Name    string `json:"name"`
}

func runAgentDelete(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("agent delete", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent delete [--json] <name-or-id>")
		return 2
	}
	target := strings.TrimSpace(pos[0])

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	deleted, err := client.DeleteAgent(ctx, target)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), DeleteAgentReport{
			Deleted: true,
			ID:      deleted.ID,
			AgentID: deleted.AgentID,
			Name:    deleted.Name,
		})
		return 0
	}

	fmt.Fprintf(opts.stdout(), "deleted agent %s (id=%s, agent_id=%s)\n", agentDisplayName(deleted), deleted.ID, deleted.AgentID)
	return 0
}

// MainAgentEntry describes a single account's designated main agent.
type MainAgentEntry struct {
	Account   string `json:"account"`
	MainAgent string `json:"main_agent"`
}

func runAgentMain(args []string, opts Options) int {
	fs := flag.NewFlagSet("agent main", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	switch len(pos) {
	case 0:
		cfgPath, err := opts.configPath()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		cfg, err := loadConfigFile(cfgPath)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}

		explicitAcct := strings.TrimSpace(opts.Account)
		entries := make([]MainAgentEntry, 0, len(cfg.Accounts))
		if explicitAcct != "" {
			if ac, ok := cfg.Accounts[explicitAcct]; ok && strings.TrimSpace(ac.MainAgent) != "" {
				entries = append(entries, MainAgentEntry{
					Account:   explicitAcct,
					MainAgent: strings.TrimSpace(ac.MainAgent),
				})
			}
		} else {
			for _, acct := range sortedConfigAccountNames(cfg.Accounts) {
				if name := strings.TrimSpace(cfg.Accounts[acct].MainAgent); name != "" {
					entries = append(entries, MainAgentEntry{
						Account:   acct,
						MainAgent: name,
					})
				}
			}
		}

		if *jsonOut {
			writeJSON(opts.stdout(), entries)
			return 0
		}
		if len(entries) == 0 {
			if explicitAcct != "" {
				fmt.Fprintf(opts.stdout(), "No main agent designated for account %q.\n", explicitAcct)
			} else {
				fmt.Fprintln(opts.stdout(), "No main agent designated.")
			}
			return 0
		}
		tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ACCOUNT\tMAIN_AGENT")
		for _, e := range entries {
			fmt.Fprintf(tw, "%s\t%s\n", e.Account, e.MainAgent)
		}
		_ = tw.Flush()
		return 0

	case 1:
		name := strings.TrimSpace(pos[0])
		if name == "" {
			fmt.Fprintln(opts.stderr(), "error: agent name must not be empty")
			return 2
		}
		acct, _, err := setMainAgent(opts, name)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		if *jsonOut {
			writeJSON(opts.stdout(), MainAgentEntry{
				Account:   acct,
				MainAgent: name,
			})
			return 0
		}
		fmt.Fprintf(opts.stdout(), "main agent for account %q set to %s\n", acct, name)
		return 0

	default:
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent main [--json] [<name>]")
		return 2
	}
}

func runAgentSessions(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("agent sessions", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	target, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil || !ok {
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		}
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent sessions [--json] <name-or-id>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, target)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	sessions, err := client.ListAgentSessions(ctx, agent.AgentID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if sessions == nil {
		sessions = []grokbot.Session{}
	}

	if *jsonOut {
		writeJSON(opts.stdout(), sessions)
		return 0
	}
	if len(sessions) == 0 {
		fmt.Fprintln(opts.stdout(), "No sessions found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "SESSION_ID\tKIND\tUPDATED_AT")
	for _, s := range sessions {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", nonEmptyOrDash(s.SessionID), nonEmptyOrDash(s.Kind), formatMs(s.UpdatedAtMs))
	}
	_ = tw.Flush()
	return 0
}
