package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"agent-bridge/internal/grokbot"
)

func printSettingsUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go settings <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  mcp get [--json]                 Show user MCP settings (GetGrokBotUserMcpSettings)")
	fmt.Fprintln(w, "  mcp set --file <json>            Update user MCP settings (SetGrokBotUserMcpSettings)")
	fmt.Fprintln(w, "  runtime update --file <json>     Update user runtime settings (UpdateGrokBotUserRuntimeSettings)")
}

func runSettings(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printSettingsUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printSettingsUsage(opts.stdout())
		return 0
	case "mcp":
		return runSettingsMcp(ctx, args[1:], opts)
	case "runtime":
		return runSettingsRuntime(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown settings subcommand %q\n\n", args[0])
		printSettingsUsage(opts.stderr())
		return 2
	}
}

func runSettingsMcp(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go settings mcp <get|set> [flags]")
		return 2
	}
	switch args[0] {
	case "get":
		return runSettingsMcpGet(ctx, args[1:], opts)
	case "set":
		return runSettingsMcpSet(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown settings mcp subcommand %q\n\n", args[0])
		fmt.Fprintln(opts.stderr(), "usage: gbot-go settings mcp <get|set> [flags]")
		return 2
	}
}

func runSettingsMcpGet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("settings mcp get", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go settings mcp get [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetUserMcpSettings(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), redactSensitive(res))
		return 0
	}
	printMap(opts.stdout(), redactMap(res))
	return 0
}

func runSettingsMcpSet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("settings mcp set", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 || strings.TrimSpace(*fileFlag) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go settings mcp set --file <json> [--json]")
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
	res, err := client.SetUserMcpSettings(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), redactSensitive(res))
		return 0
	}
	fmt.Fprintln(opts.stdout(), "updated user mcp settings")
	printMap(opts.stdout(), redactMap(res))
	return 0
}

func runSettingsRuntime(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go settings runtime update --file <json> [--json]")
		return 2
	}
	switch args[0] {
	case "update":
		return runSettingsRuntimeUpdate(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown settings runtime subcommand %q\n\n", args[0])
		fmt.Fprintln(opts.stderr(), "usage: gbot-go settings runtime update --file <json> [--json]")
		return 2
	}
}

func runSettingsRuntimeUpdate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("settings runtime update", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 || strings.TrimSpace(*fileFlag) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go settings runtime update --file <json> [--json]")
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
	res, err := client.UpdateUserRuntimeSettings(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), redactSensitive(res))
		return 0
	}
	fmt.Fprintln(opts.stdout(), "updated user runtime settings")
	printMap(opts.stdout(), redactMap(res))
	return 0
}

func runAdminPluginsSet(ctx context.Context, args []string, opts Options) int {
	return runAdminPluginsMutation(ctx, args, opts, "set", "updated agent plugins", func(ctx context.Context, c *grokbot.Client, req Message) (Message, error) {
		return c.SetAgentPlugins(ctx, req)
	})
}

func runAdminPluginsSetVariables(ctx context.Context, args []string, opts Options) int {
	return runAdminPluginsMutation(ctx, args, opts, "set-variables", "updated plugin variables", func(ctx context.Context, c *grokbot.Client, req Message) (Message, error) {
		return c.SetAgentPluginVariables(ctx, req)
	})
}

func runAdminPluginsMutation(ctx context.Context, args []string, opts Options, label, confirm string, call func(context.Context, *grokbot.Client, Message) (Message, error)) int {
	fs := flag.NewFlagSet("admin plugins "+label, flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	fileFlag := fs.String("file", "", "JSON request file")
	stdinFlag := fs.Bool("stdin", false, "Read the JSON request from stdin")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintf(opts.stderr(), "usage: gbot-go admin plugins %s <bot> (--file <json> | --stdin) [--json]\n", label)
		return 2
	}
	if !ok {
		fmt.Fprintf(opts.stderr(), "usage: gbot-go admin plugins %s <bot> (--file <json> | --stdin) [--json]\n", label)
		return 2
	}
	req, err := readSettingsRequest(*fileFlag, *stdinFlag, opts.stdin())
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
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
	req["agent_id"] = agent.AgentID

	res, err := call(ctx, client, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), redactSensitive(res))
		return 0
	}
	fmt.Fprintln(opts.stdout(), confirm)
	printMap(opts.stdout(), redactMap(res))
	return 0
}

func parseAgentVisibility(s string) (int32, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "unspecified", "grok_bot_agent_visibility_unspecified":
		return 0, true
	case "owner", "grok_bot_agent_visibility_owner":
		return 1, true
	case "team", "grok_bot_agent_visibility_team":
		return 2, true
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	if err != nil {
		return 0, false
	}
	return int32(n), true
}

func runAgentVisibility(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("agent visibility", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	valueFlag := fs.String("value", "", "Visibility (0..2 or owner/team/unspecified)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent visibility <bot> --value <enum> [--json]")
		return 2
	}
	if !ok || !templateFlagSet(fs, "value") {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent visibility <bot> --value <enum> [--json]")
		return 2
	}
	visibility, ok := parseAgentVisibility(*valueFlag)
	if !ok {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent visibility <bot> --value <enum> [--json] (value must be 0..2 or owner/team/unspecified)")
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
	res, err := client.SetAgentVisibility(ctx, agent.AgentID, visibility)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), redactSensitive(res))
		return 0
	}
	fmt.Fprintf(opts.stdout(), "updated agent %s visibility=%d\n", agent.AgentID, visibility)
	printMap(opts.stdout(), redactMap(res))
	return 0
}

func readSettingsRequest(filePath string, useStdin bool, stdin io.Reader) (Message, error) {
	filePath = strings.TrimSpace(filePath)
	if useStdin {
		if filePath != "" {
			return nil, errors.New("specify only one of --file or --stdin")
		}
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return decodeSettingsJSON(raw)
	}
	if filePath == "" {
		return nil, errors.New("--file or --stdin is required")
	}
	return readJSONObjectFile(filePath)
}

func decodeSettingsJSON(raw []byte) (Message, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("decode json: %w", err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("json request must be an object, got %T", v)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("json request has trailing data")
		}
		return nil, fmt.Errorf("json request has trailing data: %w", err)
	}
	return obj, nil
}

func isSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	if k == "value" {
		return true
	}
	for _, needle := range []string{"variables", "secret", "token", "mcp_config_json", "password"} {
		if strings.Contains(k, needle) {
			return true
		}
	}
	return false
}

func redactMap(m Message) Message {
	if m == nil {
		return nil
	}
	out, _ := redactSensitive(m).(map[string]any)
	return out
}

// redactSensitive returns a deep copy with values under sensitive keys replaced
// by "<redacted>". Secrets are never printed by the CLI.
func redactSensitive(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if isSensitiveKey(k) {
				out[k] = "<redacted>"
				continue
			}
			out[k] = redactSensitive(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redactSensitive(val)
		}
		return out
	default:
		return v
	}
}
