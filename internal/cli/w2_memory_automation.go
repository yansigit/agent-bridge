package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"agent-bridge/internal/grokbot"
)

// MemoryPutReport is the JSON output of `gbot-go admin memory put`.
type MemoryPutReport struct {
	Version uint32 `json:"version"`
}

func runAdminMemoryPut(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin memory put", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	profileFile := fs.String("profile-file", "", "Read the profile body from a local file")
	profileStdin := fs.Bool("profile-stdin", false, "Read the profile body from stdin")
	var logFlags stringSliceFlag
	fs.Var(&logFlags, "log", "Log entry as key=file (repeatable)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	usage := "usage: gbot-go admin memory put [--bot <name>] [--profile-file <path>|--profile-stdin] [--log key=file ...] [--json] <bot>"
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil || !ok {
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		}
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	if *profileStdin && strings.TrimSpace(*profileFile) != "" {
		fmt.Fprintln(opts.stderr(), "error: specify only one of --profile-file or --profile-stdin")
		return 2
	}

	var profile string
	switch {
	case *profileStdin:
		raw, err := io.ReadAll(opts.stdin())
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading profile from stdin: %v\n", err)
			return 1
		}
		profile = string(raw)
	case strings.TrimSpace(*profileFile) != "":
		raw, err := os.ReadFile(*profileFile)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading profile file %s: %v\n", *profileFile, err)
			return 1
		}
		profile = string(raw)
	}

	logs := make(map[string]string, len(logFlags))
	for _, spec := range logFlags {
		key, path, found := strings.Cut(spec, "=")
		key = strings.TrimSpace(key)
		path = strings.TrimSpace(path)
		if !found || key == "" || path == "" {
			fmt.Fprintf(opts.stderr(), "error: --log must be key=file, got %q\n", spec)
			fmt.Fprintln(opts.stderr(), usage)
			return 2
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading log file %s: %v\n", path, err)
			return 1
		}
		logs[key] = string(raw)
	}
	if profile == "" && len(logs) == 0 {
		fmt.Fprintln(opts.stderr(), "error: provide --profile-file, --profile-stdin, or at least one --log")
		fmt.Fprintln(opts.stderr(), usage)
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
	version, err := client.PutMemoryShard(ctx, agent.AgentID, profile, logs)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), MemoryPutReport{Version: version})
		return 0
	}
	fmt.Fprintf(opts.stdout(), "updated memory shard (version %d)\n", version)
	return 0
}

func resolveAutomationArgs(botFlag string, pos []string) (string, string, error) {
	if bf := strings.TrimSpace(botFlag); bf != "" {
		if len(pos) != 1 {
			return "", "", fmt.Errorf("expected exactly one automation id when using --bot, got %d args", len(pos))
		}
		id := strings.TrimSpace(pos[0])
		if id == "" {
			return "", "", fmt.Errorf("automation id must not be empty")
		}
		return bf, id, nil
	}
	if len(pos) != 2 {
		return "", "", fmt.Errorf("expected <bot> <automation-id>, got %d args", len(pos))
	}
	bot := strings.TrimSpace(pos[0])
	id := strings.TrimSpace(pos[1])
	if bot == "" {
		return "", "", fmt.Errorf("bot name must not be empty")
	}
	if id == "" {
		return "", "", fmt.Errorf("automation id must not be empty")
	}
	return bot, id, nil
}

func printAutomationsHuman(w io.Writer, autos []grokbot.AgentAutomation) {
	if len(autos) == 0 {
		fmt.Fprintln(w, "No automations found.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "AUTOMATION_ID\tSUMMARY")
	for _, a := range autos {
		fmt.Fprintf(tw, "%s\t%s\n", a.AutomationID, summarizeAutomation(a))
	}
	_ = tw.Flush()
}

func runAdminAutomationsDelete(ctx context.Context, args []string, opts Options) int {
	return runAdminAutomationMutation(ctx, args, opts, "delete")
}

func runAdminAutomationsEnable(ctx context.Context, args []string, opts Options) int {
	return runAdminAutomationMutation(ctx, args, opts, "enable")
}

func runAdminAutomationsDisable(ctx context.Context, args []string, opts Options) int {
	return runAdminAutomationMutation(ctx, args, opts, "disable")
}

func runAdminAutomationMutation(ctx context.Context, args []string, opts Options, mode string) int {
	fs := flag.NewFlagSet("admin automations "+mode, flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	tzFlag := fs.String("time-zone", "", "Optional IANA time zone (e.g. America/Chicago)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	usage := fmt.Sprintf("usage: gbot-go admin automations %s [--bot <name>] <bot> <automation-id> [--time-zone <tz>] [--json]", mode)
	botTarget, automationID, err := resolveAutomationArgs(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), usage)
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

	var autos []grokbot.AgentAutomation
	switch mode {
	case "delete":
		autos, err = client.DeleteAgentAutomation(ctx, agent.AgentID, automationID, *tzFlag)
	case "enable":
		autos, err = client.SetAgentAutomationEnabled(ctx, agent.AgentID, automationID, true, *tzFlag)
	case "disable":
		autos, err = client.SetAgentAutomationEnabled(ctx, agent.AgentID, automationID, false, *tzFlag)
	}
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
	printAutomationsHuman(opts.stdout(), autos)
	return 0
}
