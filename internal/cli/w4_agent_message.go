package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"agent-bridge/internal/grokbot"
)

// w4AgentMessageID generates the default 16-byte hex message id.
// It is a variable so tests can make it deterministic.
var w4AgentMessageID = func() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func runSandboxList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("sandbox list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go sandbox list [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListSandBoxes(ctx)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	boxes := messageSlice(res, "boxes")
	fmt.Fprintf(opts.stdout(), "sandboxes: %d\n", len(boxes))
	for i, box := range boxes {
		fmt.Fprintf(opts.stdout(), "box %d: running=%t\n", i+1, messageBool(messageMap(box), "running"))
	}
	return 0
}

func runAgentMessage(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("agent message", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	toFlag := fs.String("to", "", "Target agent ID")
	textFlag := fs.String("text", "", "Message text")
	stdinFlag := fs.Bool("stdin", false, "Read the message text from stdin")
	messageIDFlag := fs.String("message-id", "", "Message ID (defaults to a random 16-byte hex id)")
	jsonOut := fs.Bool("json", false, "Output JSON")

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	fromTarget, ok, err := resolveSingleBotArg("", pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent message <from-bot> --to <agent-id> (--text <text> | --stdin) [--message-id <id>] [--json]")
		return 2
	}
	if !ok {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent message <from-bot> --to <agent-id> (--text <text> | --stdin) [--message-id <id>] [--json]")
		return 2
	}
	toAgentID := strings.TrimSpace(*toFlag)
	if toAgentID == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent message <from-bot> --to <agent-id> (--text <text> | --stdin) [--message-id <id>] [--json] (--to is required)")
		return 2
	}

	textSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "text" {
			textSet = true
		}
	})
	if textSet == *stdinFlag {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go agent message <from-bot> --to <agent-id> (--text <text> | --stdin) [--message-id <id>] [--json] (choose exactly one of --text or --stdin)")
		return 2
	}

	text := *textFlag
	if *stdinFlag {
		data, err := io.ReadAll(opts.stdin())
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading stdin: %v\n", err)
			return 1
		}
		text = string(data)
	}

	messageID := strings.TrimSpace(*messageIDFlag)
	if messageID == "" {
		messageID, err = w4AgentMessageID()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error generating message id: %v\n", err)
			return 1
		}
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	sentAtMs := nowFn().UnixMilli()

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	fromAgent, err := client.ResolveAgent(ctx, fromTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	res, err := client.SendAgentMessage(ctx, fromAgent.AgentID, toAgentID, messageID, text, sentAtMs)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	delivery := messageInt32(res, "delivery")
	deliveryName := grokbot.AgentMessageDeliveryName(delivery)

	if *jsonOut {
		writeJSON(opts.stdout(), res)
	} else {
		out := opts.stdout()
		fmt.Fprintf(out, "delivery: %s\n", deliveryName)
		fmt.Fprintf(out, "target_agent_id: %s\n", messageString(res, "target_agent_id"))
		fmt.Fprintf(out, "target_name: %s\n", messageString(res, "target_name"))
		if workflowID := messageString(res, "workflow_id"); workflowID != "" {
			fmt.Fprintf(out, "workflow_id: %s\n", workflowID)
		}
	}

	if agentMessageDeliveryFailed(delivery) {
		fmt.Fprintln(opts.stderr(), deliveryName)
		return 1
	}
	return 0
}

func agentMessageDeliveryFailed(delivery int32) bool {
	switch delivery {
	case 4, 5, 6, 7, 8:
		return true
	default:
		return false
	}
}
