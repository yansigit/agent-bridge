// agent-bridge — one binary bridging the Grok Bot platform and Muse chat.
//
// Command groups:
//
//	agent-bridge gbot <command>   the original gbot-go toolset (Muse -> Grok Bot)
//	agent-bridge muse <command>   the original muse-cli toolset (post into Muse chats)
//
// Multi-call compatibility: invoked under the name "gbot-go" it behaves
// as `agent-bridge gbot`, and as "muse-cli" it behaves as
// `agent-bridge muse`, so existing scripts and symlinks keep working.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"agent-bridge/internal/cli"
	"agent-bridge/internal/muse"
)

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: agent-bridge <gbot|muse> <command> [args]\n"+
		"  gbot   Grok Bot platform commands (formerly gbot-go)\n"+
		"  muse   Muse chat commands (formerly muse-cli): status|login|chats|open|read|send")
}

func main() {
	args := os.Args[1:]
	switch filepath.Base(os.Args[0]) {
	case "gbot-go":
		args = append([]string{"gbot"}, args...)
	case "muse-cli":
		args = append([]string{"muse"}, args...)
	}
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	switch args[0] {
	case "gbot":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		os.Exit(cli.Run(ctx, args[1:], cli.Options{}))
	case "muse":
		os.Exit(muse.Run(args[1:]))
	default:
		usage()
		os.Exit(2)
	}
}
