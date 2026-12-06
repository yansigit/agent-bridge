package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func runChatAttachUpload(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("chat attach-upload", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	nameFlag := fs.String("name", "", "File name to store on the server (defaults to the local base name)")
	sessionFlag := fs.String("session", "", "Explicit session ID (omitted when not given)")
	chunkSize := fs.Int("chunk-size", 0, "Chunk size in bytes (default 256 KiB)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go chat attach-upload [--bot <name>] [--name <file-name>] [--session <id>] [--chunk-size N] [--json] <bot> <local-file>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, rest, ok := chatBotAndRest(*botFlag, pos, 1)
	if !ok || botTarget == "" {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	localPath := strings.TrimSpace(rest[0])
	if localPath == "" || *chunkSize < 0 {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	f, err := os.Open(localPath)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error opening %s: %v\n", localPath, err)
		return 1
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error stating %s: %v\n", localPath, err)
		return 1
	}
	fileName := strings.TrimSpace(*nameFlag)
	if fileName == "" {
		fileName = filepath.Base(localPath)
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
	res, err := client.UploadAttachment(ctx, agent.AgentID, strings.TrimSpace(*sessionFlag), fileName, f, info.Size(), *chunkSize)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	if res.Path != nil {
		fmt.Fprintf(opts.stdout(), "uploaded %s (%d bytes)\n", *res.Path, res.ReceivedBytes)
	} else {
		fmt.Fprintf(opts.stdout(), "uploaded %d bytes\n", res.ReceivedBytes)
	}
	return 0
}

type attachmentReadJSON struct {
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	TotalSize int64  `json:"total_size"`
}

func runChatAttachRead(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("chat attach-read", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	sessionFlag := fs.String("session", "", "Explicit session ID (omitted when not given)")
	chunkSize := fs.Int("chunk-size", 0, "Chunk size in bytes (default 256 KiB)")
	output := fs.String("o", "", "Write the attachment to this file instead of stdout")
	jsonOut := fs.Bool("json", false, "Output JSON (requires -o)")
	usage := "usage: gbot-go chat attach-read [--session <id>] [--chunk-size N] [-o <local-file>] [--json] <path>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" || *chunkSize < 0 {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	path := strings.TrimSpace(pos[0])
	outPath := strings.TrimSpace(*output)
	if *jsonOut && outPath == "" {
		fmt.Fprintln(opts.stderr(), "error: --json requires -o <local-file>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	var w io.Writer = opts.stdout()
	var file *os.File
	if outPath != "" {
		file, err = os.Create(outPath)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error creating %s: %v\n", outPath, err)
			return 1
		}
		defer file.Close()
		w = file
	}
	n, err := client.DownloadAttachment(ctx, path, strings.TrimSpace(*sessionFlag), uint32(*chunkSize), w)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), attachmentReadJSON{Path: path, Bytes: n, TotalSize: n})
		return 0
	}
	if outPath != "" {
		fmt.Fprintf(opts.stdout(), "downloaded %s (%d bytes)\n", path, n)
	}
	return 0
}
