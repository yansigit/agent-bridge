package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func runAdminSecretsPut(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin secrets put", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID (PutGrokBotSecretRequest.id)")
	nameFlag := fs.String("name", "", "Secret name")
	descFlag := fs.String("description", "", "Optional secret description")
	valueStdin := fs.Bool("value-stdin", false, "Read secret value from stdin")
	valueFile := fs.String("value-file", "", "Read secret value from a file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, hasBot, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin secrets put [--bot <name>] --name <name> [--description <text>] (--value-stdin | --value-file <path>) [--json] [<bot>]")
		return 2
	}

	name := strings.TrimSpace(*nameFlag)
	if name == "" {
		fmt.Fprintln(opts.stderr(), "error: secret name is required (--name)")
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin secrets put [--bot <name>] --name <name> [--description <text>] (--value-stdin | --value-file <path>) [--json] [<bot>]")
		return 2
	}
	if *valueStdin == (*valueFile != "") {
		fmt.Fprintln(opts.stderr(), "error: specify exactly one of --value-stdin or --value-file")
		return 2
	}

	var raw []byte
	if *valueStdin {
		raw, err = io.ReadAll(opts.stdin())
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading secret from stdin: %v\n", err)
			return 1
		}
	} else {
		raw, err = os.ReadFile(*valueFile)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading secret file %s: %v\n", *valueFile, err)
			return 1
		}
	}
	value := strings.TrimSuffix(string(raw), "\n")
	value = strings.TrimSuffix(value, "\r")
	if value == "" {
		fmt.Fprintln(opts.stderr(), "error: secret value is required (use --value-stdin or --value-file)")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	var id string
	if hasBot {
		agent, err := client.ResolveAgent(ctx, botTarget)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		id = agent.AgentID
	}
	meta, err := client.PutSecret(ctx, id, name, *descFlag, value)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), meta)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "saved secret %s\n", name)
	return 0
}

// DeleteSecretReport is the JSON output of `gbot-go admin secrets delete`.
type DeleteSecretReport struct {
	Name    string `json:"name"`
	Deleted bool   `json:"deleted"`
}

func runAdminSecretsDelete(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin secrets delete", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID (DeleteGrokBotSecretRequest.id)")
	nameFlag := fs.String("name", "", "Secret name")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, hasBot, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin secrets delete [--bot <name>] --name <name> [--json] [<bot>]")
		return 2
	}

	name := strings.TrimSpace(*nameFlag)
	if name == "" {
		fmt.Fprintln(opts.stderr(), "error: secret name is required (--name)")
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin secrets delete [--bot <name>] --name <name> [--json] [<bot>]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	var id string
	if hasBot {
		agent, err := client.ResolveAgent(ctx, botTarget)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		id = agent.AgentID
	}
	if err := client.DeleteSecret(ctx, id, name); err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), DeleteSecretReport{Name: name, Deleted: true})
		return 0
	}
	fmt.Fprintf(opts.stdout(), "deleted secret %s\n", name)
	return 0
}
