package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"
)

func runSandboxRecreate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("sandbox recreate", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fileFlag := fs.String("file", "", "JSON request file keyed by proto field name")
	yes := fs.Bool("yes", false, "Confirm the sandbox recreation")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go sandbox recreate [--file <json>] --yes [--json] (destructive: the sandbox is recreated)")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go sandbox recreate [--file <json>] --yes [--json] (--yes is required; the sandbox is recreated)")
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

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.RecreateSandBox(ctx, req)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "sandbox recreation requested")
	printMap(opts.stdout(), res)
	return 0
}

func runSandboxForceRecreate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("sandbox force-recreate", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	yes := fs.Bool("yes", false, "Confirm the forced sandbox recreation")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go sandbox force-recreate --yes [--json] (destructive: the sandbox is forcibly recreated)")
		return 2
	}
	if !*yes {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go sandbox force-recreate --yes [--json] (--yes is required; the sandbox is forcibly recreated)")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ForceRecreateSandBox(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), "sandbox forcible recreation requested")
	printMap(opts.stdout(), res)
	return 0
}
