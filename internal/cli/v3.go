package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"text/tabwriter"
	"time"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/grokbot"
)

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func runStatus(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or ID (resolves agent_id and MAIN session; defaults to main agent if configured)")
	sessionFlag := fs.String("session", "", "Explicit session ID")
	jsonOut := fs.Bool("json", false, "Output JSON")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(rest) != 1 || strings.TrimSpace(rest[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go status [--bot <name>] [--session <id>] [--json] <message-id>")
		return 2
	}
	messageID := strings.TrimSpace(rest[0])

	botTarget, hasBot, err := resolveBotOrMain(opts, *botFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	var agentID string
	sessionID := *sessionFlag
	if hasBot {
		agent, err := client.ResolveAgent(ctx, botTarget)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		agentID = agent.AgentID
		if sessionID == "" {
			sessionID, err = client.EnsureSession(ctx, agentID)
			if err != nil {
				fmt.Fprintf(opts.stderr(), "error resolving session: %v\n", err)
				return 1
			}
		}
	}

	st, err := client.GetSendStatus(ctx, agentID, sessionID, messageID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), st)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "message_id: %s\n", st.MessageID)
	fmt.Fprintf(out, "state: %s\n", st.State)
	if st.AgentID != "" {
		fmt.Fprintf(out, "agent_id: %s\n", st.AgentID)
	}
	if st.SessionID != "" {
		fmt.Fprintf(out, "session_id: %s\n", st.SessionID)
	}
	if st.EchoEntryID != "" {
		fmt.Fprintf(out, "echo_entry_id: %s\n", st.EchoEntryID)
	}
	if st.RejectionCode != "" {
		fmt.Fprintf(out, "rejection_code: %s\n", st.RejectionCode)
	}
	if st.AcceptedAtMs > 0 {
		ts := time.UnixMilli(st.AcceptedAtMs).UTC().Format(time.RFC3339)
		fmt.Fprintf(out, "accepted_at: %s (%d)\n", ts, st.AcceptedAtMs)
	}
	return 0
}

func runComputers(ctx context.Context, args []string, opts Options) int {
	if len(args) > 0 {
		switch args[0] {
		case "credential":
			return runComputersCredential(ctx, args[1:], opts)
		case "poll":
			return runComputersPoll(ctx, args[1:], opts)
		case "submit":
			return runComputersSubmit(ctx, args[1:], opts)
		case "cancel":
			return runComputersCancel(ctx, args[1:], opts)
		case "open":
			return runComputersOpen(ctx, args[1:], opts)
		}
	}
	fs := flag.NewFlagSet("computers", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go computers [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	computers, err := client.ListUserComputers(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if computers == nil {
		computers = []grokbot.UserComputerPresence{}
	}

	if *jsonOut {
		writeJSON(opts.stdout(), computers)
		return 0
	}

	if len(computers) == 0 {
		fmt.Fprintln(opts.stdout(), "No computers found.")
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "LABEL\tMACHINE_ID\tVARIANT\tSTANDING\tSUPERVISED\tLAST_SEEN\tLOCAL_ROOT")
	for _, c := range computers {
		label, variant, standing, localRoot := "-", "-", "-", "-"
		supervised := "false"
		if c.Hello != nil {
			if c.Hello.Label != "" {
				label = c.Hello.Label
			}
			if c.Hello.Variant != "" {
				variant = c.Hello.Variant
			}
			if c.Hello.Standing != "" {
				standing = c.Hello.Standing
			}
			if c.Hello.LocalRoot != "" {
				localRoot = c.Hello.LocalRoot
			}
			if c.Hello.Supervised {
				supervised = "true"
			}
		}
		lastSeen := "-"
		if c.LastSeenAtMs > 0 {
			lastSeen = time.UnixMilli(c.LastSeenAtMs).UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			label, nonEmptyOrDash(c.MachineID), variant, standing, supervised, lastSeen, localRoot)
	}
	_ = tw.Flush()
	return 0
}

func nonEmptyOrDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

// SandboxReport is the credential-free JSON/human view of `gbot-go sandbox`.
type SandboxReport struct {
	Bot                  string `json:"bot"`
	AgentID              string `json:"agent_id"`
	SessionID            string `json:"session_id,omitempty"`
	Harness              string `json:"harness,omitempty"`
	RunState             string `json:"run_state"`
	RunStateCode         uint64 `json:"run_state_code"`
	Source               string `json:"source"`
	Cluster              string `json:"cluster,omitempty"`
	TenantID             string `json:"tenant_id,omitempty"`
	PodID                string `json:"pod_id,omitempty"`
	VNCURL               string `json:"vnc_url,omitempty"`
	ExecDaemonURL        string `json:"exec_daemon_url,omitempty"`
	GatewayURL           string `json:"gateway_url,omitempty"`
	ForkVNCBaseURL       string `json:"fork_vnc_base_url,omitempty"`
	TerminalsFolder      string `json:"terminals_folder,omitempty"`
	ImageUpdateAvailable *bool  `json:"image_update_available,omitempty"`
	Note                 string `json:"note,omitempty"`
}

func isUnimplementedOrNotFound(err error) bool {
	if connect.IsNotFound(err) {
		return true
	}
	var re *connect.RPCError
	if errors.As(err, &re) {
		return re.StatusCode == http.StatusNotImplemented || re.Code == "unimplemented"
	}
	return false
}

func applySandBoxInfo(r *SandboxReport, info grokbot.SandBoxInfo) {
	if info.RunState != "" && info.RunState != "UNSPECIFIED" {
		r.RunState = info.RunState
		r.RunStateCode = info.RunStateCode
	} else if r.RunState == "" {
		r.RunState = info.RunState
		r.RunStateCode = info.RunStateCode
	}
	r.Cluster = info.Cluster
	r.TenantID = info.TenantID
	r.PodID = info.PodID
	r.VNCURL = info.VNCURL
	r.ExecDaemonURL = info.ExecDaemonURL
	r.GatewayURL = info.GatewayURL
	r.ForkVNCBaseURL = info.ForkVNCBaseURL
	r.TerminalsFolder = info.TerminalsFolder
	if info.ImageUpdateAvailable != nil {
		r.ImageUpdateAvailable = info.ImageUpdateAvailable
	}
}

func runSandbox(ctx context.Context, args []string, opts Options) int {
	if len(args) > 0 {
		switch args[0] {
		case "recreate":
			return runSandboxRecreate(ctx, args[1:], opts)
		case "force-recreate":
			return runSandboxForceRecreate(ctx, args[1:], opts)
		case "list":
			return runSandboxList(ctx, args[1:], opts)
		}
	}
	fs := flag.NewFlagSet("sandbox", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID (defaults to account's designated main agent)")
	sessionFlag := fs.String("session", "", "Explicit session ID (defaults to MAIN / empty session)")
	ensureFlag := fs.Bool("ensure", false, "Also call EnsureSandBox(wake=false) even when run_state is ABSENT/HIBERNATED")
	jsonOut := fs.Bool("json", false, "Output JSON")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botName, ok, err := resolveSingleBotArg(*botFlag, rest)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go sandbox [--bot <name>] [--session <id>] [--ensure] [--json] [<bot-name>]")
		return 2
	}
	if !ok {
		botName, ok, err = getMainAgent(opts)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		if !ok {
			fmt.Fprintln(opts.stderr(), "usage: gbot-go sandbox [--session <id>] [--ensure] [--json] <bot-name>")
			return 2
		}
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

	sessionID := *sessionFlag
	if sessionID == "" {
		sessionID, err = client.EnsureSession(ctx, agent.AgentID)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error resolving session: %v\n", err)
			return 1
		}
	}

	report := SandboxReport{
		Bot:       agentDisplayName(agent),
		AgentID:   agent.AgentID,
		SessionID: sessionID,
		Harness:   agent.Harness,
	}

	isTemporal := strings.EqualFold(agent.Harness, "temporal")
	rs, rsErr := client.GetSandBoxRunState(ctx)
	if rsErr == nil {
		report.RunState = rs.RunState
		report.RunStateCode = rs.RunStateCode
		report.ImageUpdateAvailable = rs.ImageUpdateAvailable
		report.Source = "GetSandBoxRunState"
		if isTemporal {
			report.Note = "temporal harness agents run as cloud workflows and do not use the account desktop sandbox"
		} else if *ensureFlag || rs.RunState == "RUNNING" || rs.RunState == "STARTING" {
			info, err := client.EnsureSandBox(ctx, false)
			if err != nil {
				if *ensureFlag || !isUnimplementedOrNotFound(err) {
					fmt.Fprintf(opts.stderr(), "error: %v\n", err)
					return 1
				}
			} else {
				applySandBoxInfo(&report, info)
				report.Source = "GetSandBoxRunState+EnsureSandBox"
			}
		}
	} else {
		if !isUnimplementedOrNotFound(rsErr) || isTemporal {
			fmt.Fprintf(opts.stderr(), "error: %v\n", rsErr)
			return 1
		}
		info, err := client.EnsureSandBox(ctx, false)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		applySandBoxInfo(&report, info)
		report.Source = "EnsureSandBox"
	}

	if *jsonOut {
		writeJSON(opts.stdout(), report)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "bot: %s (%s)\n", report.Bot, report.AgentID)
	if report.SessionID != "" {
		fmt.Fprintf(out, "session_id: %s\n", report.SessionID)
	}
	if report.Harness != "" {
		fmt.Fprintf(out, "harness: %s\n", report.Harness)
	}
	fmt.Fprintf(out, "run_state: %s\n", report.RunState)
	fmt.Fprintf(out, "source: %s\n", report.Source)
	if report.Cluster != "" {
		fmt.Fprintf(out, "cluster: %s\n", report.Cluster)
	}
	if report.TenantID != "" {
		fmt.Fprintf(out, "tenant_id: %s\n", report.TenantID)
	}
	if report.PodID != "" {
		fmt.Fprintf(out, "pod_id: %s\n", report.PodID)
	}
	if report.VNCURL != "" {
		fmt.Fprintf(out, "vnc_url: %s\n", report.VNCURL)
	}
	if report.ExecDaemonURL != "" {
		fmt.Fprintf(out, "exec_daemon_url: %s\n", report.ExecDaemonURL)
	}
	if report.GatewayURL != "" {
		fmt.Fprintf(out, "gateway_url: %s\n", report.GatewayURL)
	}
	if report.ForkVNCBaseURL != "" {
		fmt.Fprintf(out, "fork_vnc_base_url: %s\n", report.ForkVNCBaseURL)
	}
	if report.TerminalsFolder != "" {
		fmt.Fprintf(out, "terminals_folder: %s\n", report.TerminalsFolder)
	}
	if report.ImageUpdateAvailable != nil {
		fmt.Fprintf(out, "image_update_available: %t\n", *report.ImageUpdateAvailable)
	}
	if report.Note != "" {
		fmt.Fprintf(out, "note: %s\n", report.Note)
	}
	return 0
}
