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

func printStoreUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go store <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  list <bot>                              List objects in the sandbox store (paths + sizes)")
	fmt.Fprintln(w, "  put <bot> <local-file> <remote-path>    Upload a local file via PresignSandBoxStoreWrites + PUT")
	fmt.Fprintln(w, "  stat <remote-path> [--json]             Stat an account-scoped store object")
	fmt.Fprintln(w, "  get <remote-path> [-o <local-file>] [--json]   Download an account-scoped store object")
	fmt.Fprintln(w, "  presign-read <remote-path>... [--show-urls] [--json]   Presign account-scoped reads")
}

func runStore(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printStoreUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printStoreUsage(opts.stdout())
		return 0
	case "list":
		return runStoreList(ctx, args[1:], opts)
	case "put":
		return runStorePut(ctx, args[1:], opts)
	case "stat":
		return runStoreStat(ctx, args[1:], opts)
	case "get":
		return runStoreGet(ctx, args[1:], opts)
	case "presign-read":
		return runStorePresignRead(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown store subcommand %q\n\n", args[0])
		printStoreUsage(opts.stderr())
		return 2
	}
}

// StoreListReport is the JSON view of `gbot-go store list`.
type StoreListReport struct {
	Bot        string                       `json:"bot"`
	AgentID    string                       `json:"agent_id"`
	SessionID  string                       `json:"session_id,omitempty"`
	Harness    string                       `json:"harness,omitempty"`
	Prefix     string                       `json:"prefix,omitempty"`
	Objects    []grokbot.SandBoxStoreObject `json:"objects"`
	NextCursor string                       `json:"next_cursor,omitempty"`
	Truncated  bool                         `json:"truncated,omitempty"`
	Note       string                       `json:"note,omitempty"`
}

func runStoreList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("store list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	prefixFlag := fs.String("prefix", "", "Optional object path prefix filter")
	cursorFlag := fs.String("cursor", "", "Optional pagination cursor (fetches single page)")
	limitFlag := fs.Int("limit", 0, "Optional max_entries per page (fetches single page if set)")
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
		fmt.Fprintln(opts.stderr(), "usage: gbot-go store list [--bot <name>] [--prefix <prefix>] [--limit <n>] [--cursor <c>] [--json] <bot>")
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
	sessionID := strings.TrimSpace(*sessionFlag)
	if sessionID == "" {
		sessionID, err = client.EnsureSession(ctx, agent.AgentID)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error resolving session: %v\n", err)
			return 1
		}
	}
	if strings.EqualFold(agent.Harness, "temporal") {
		fmt.Fprintf(opts.stderr(), "error: bot %q uses temporal harness and has no sandbox object store\n", agentDisplayName(agent))
		return 1
	}

	singlePage := *cursorFlag != "" || *limitFlag > 0
	cursor := *cursorFlag
	var all []grokbot.SandBoxStoreObject
	var nextCursor string
	var truncated bool
	const maxPages = 100
	for pageNum := 0; pageNum < maxPages; pageNum++ {
		page, err := client.ListSandBoxStoreObjects(ctx, *prefixFlag, cursor, int32(*limitFlag))
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		all = append(all, page.Entries...)
		nextCursor = page.NextCursor
		truncated = page.Truncated
		if singlePage || !page.Truncated || page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if all == nil {
		all = []grokbot.SandBoxStoreObject{}
	}

	report := StoreListReport{
		Bot:        agentDisplayName(agent),
		AgentID:    agent.AgentID,
		SessionID:  sessionID,
		Harness:    agent.Harness,
		Prefix:     *prefixFlag,
		Objects:    all,
		NextCursor: nextCursor,
		Truncated:  truncated,
		Note:       "ListSandBoxStoreObjectsRequest is account-scoped in schema 0.51.0 (no agent_id/session_id field)",
	}
	if *jsonOut {
		writeJSON(opts.stdout(), report)
		return 0
	}
	if len(all) == 0 {
		fmt.Fprintln(opts.stdout(), "No store objects found.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "PATH\tSIZE_BYTES")
	for _, o := range all {
		fmt.Fprintf(tw, "%s\t%d\n", o.RelPath, o.SizeBytes)
	}
	_ = tw.Flush()
	if truncated && nextCursor != "" {
		fmt.Fprintf(opts.stdout(), "(truncated; next_cursor=%s)\n", nextCursor)
	}
	return 0
}

// StorePutReport is the JSON view of `gbot-go store put`.
type StorePutReport struct {
	Bot       string `json:"bot"`
	AgentID   string `json:"agent_id"`
	SessionID string `json:"session_id,omitempty"`
	grokbot.StorePutResult
}

func runStorePut(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("store put", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN)")
	ifMatchFlag := fs.String("if-match", "", "Optional ETag precondition (if_match_etag)")
	expectAbsentFlag := fs.Bool("expect-absent", false, "Fail if remote-path already exists")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}

	var botTarget, localFile, remotePath string
	if strings.TrimSpace(*botFlag) != "" {
		if len(pos) != 2 {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go store put [--bot <name>] [--if-match <etag>] [--expect-absent] [--json] [<bot>] <local-file> <remote-path>")
			return 2
		}
		botTarget = strings.TrimSpace(*botFlag)
		localFile = pos[0]
		remotePath = pos[1]
	} else {
		if len(pos) != 3 {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go store put [--bot <name>] [--if-match <etag>] [--expect-absent] [--json] <bot> <local-file> <remote-path>")
			return 2
		}
		botTarget = pos[0]
		localFile = pos[1]
		remotePath = pos[2]
	}
	if strings.TrimSpace(localFile) == "" || strings.TrimSpace(strings.TrimLeft(remotePath, "/")) == "" {
		fmt.Fprintln(opts.stderr(), "error: both <local-file> and <remote-path> are required")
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
	sessionID := strings.TrimSpace(*sessionFlag)
	if sessionID == "" {
		sessionID, err = client.EnsureSession(ctx, agent.AgentID)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error resolving session: %v\n", err)
			return 1
		}
	}
	if strings.EqualFold(agent.Harness, "temporal") {
		fmt.Fprintf(opts.stderr(), "error: bot %q uses temporal harness and has no sandbox object store\n", agentDisplayName(agent))
		return 1
	}

	data, err := os.ReadFile(localFile)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error reading local file %s: %v\n", localFile, err)
		return 1
	}

	res, err := client.PutSandBoxStoreObject(ctx, remotePath, data, *ifMatchFlag, *expectAbsentFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	report := StorePutReport{
		Bot:            agentDisplayName(agent),
		AgentID:        agent.AgentID,
		SessionID:      sessionID,
		StorePutResult: res,
	}
	if *jsonOut {
		writeJSON(opts.stdout(), report)
		return 0
	}
	fmt.Fprintf(opts.stdout(), "uploaded %s (%d bytes, sha256=%s, http=%d)\n", res.RelPath, res.SizeBytes, res.SHA256, res.StatusCode)
	return 0
}
