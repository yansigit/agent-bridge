package cli

import (
	"fmt"

	"agent-bridge/internal/grokbot"
)

func handleWidgetAck(opts Options, res grokbot.AckResult, successMsg string, jsonOut bool) int {
	if res.Refusal != nil && (res.Refusal.FailureCode != "" || res.Refusal.Message != "") {
		if res.Refusal.FailureCode != "" {
			fmt.Fprintf(opts.stderr(), "refused [%s]: %s\n", res.Refusal.FailureCode, res.Refusal.Message)
		} else {
			fmt.Fprintf(opts.stderr(), "refused: %s\n", res.Refusal.Message)
		}
		return 1
	}
	if !res.Accepted {
		fmt.Fprintln(opts.stderr(), "not accepted")
		return 1
	}
	if jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	fmt.Fprintln(opts.stdout(), successMsg)
	return 0
}
