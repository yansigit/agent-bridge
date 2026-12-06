package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"agent-bridge/internal/grokbot"
)

type transcriptCommitEntryJSON struct {
	Seq         uint64  `json:"seq"`
	EntryKind   string  `json:"entry_kind"`
	BodyBase64  *string `json:"body_base64,omitempty"`
	BlobHash    string  `json:"blob_hash,omitempty"`
	UpdatedSeq  uint64  `json:"updated_seq"`
	EntryID     string  `json:"entry_id,omitempty"`
	BodyOmitted bool    `json:"body_omitted,omitempty"`
}

type transcriptCommitDeleteJSON struct {
	Seq        uint64 `json:"seq"`
	UpdatedSeq uint64 `json:"updated_seq"`
	EntryID    string `json:"entry_id,omitempty"`
}

type transcriptCommitFileJSON struct {
	Entries []transcriptCommitEntryJSON  `json:"entries"`
	Deletes []transcriptCommitDeleteJSON `json:"deletes"`
}

func runAdminTranscript(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go admin transcript commit [--bot <name>] --generation <n> --session <id> --file <path.json> [--json] <bot>")
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(opts.stdout(), "Usage:")
		fmt.Fprintln(opts.stdout(), "  gbot-go admin transcript commit [--bot <name>] --generation <n> --session <id> --file <path.json> [--json] <bot>")
		return 0
	case "commit":
		return runAdminTranscriptCommit(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown admin transcript subcommand %q\n", args[0])
		return 2
	}
}

func runAdminTranscriptCommit(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin transcript commit", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	generationFlag := fs.Uint("generation", 0, "Transcript generation")
	sessionFlag := fs.String("session", "", "Session ID")
	fileFlag := fs.String("file", "", "JSON file describing entries and deletes")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go admin transcript commit [--bot <name>] --generation <n> --session <id> --file <path.json> [--json] <bot>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	generationSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "generation" {
			generationSet = true
		}
	})
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	if !ok {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	sessionID := strings.TrimSpace(*sessionFlag)
	if !generationSet || *generationFlag > 1<<32-1 {
		fmt.Fprintln(opts.stderr(), "error: --generation is required (uint32)")
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	if sessionID == "" {
		fmt.Fprintln(opts.stderr(), "error: session is required (--session)")
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	path := strings.TrimSpace(*fileFlag)
	if path == "" {
		fmt.Fprintln(opts.stderr(), "error: transcript file is required (--file)")
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error reading transcript file %s: %v\n", path, err)
		return 1
	}
	var doc transcriptCommitFileJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		fmt.Fprintf(opts.stderr(), "error parsing transcript file %s: %v\n", path, err)
		return 2
	}
	entries := make([]grokbot.CommitEntry, 0, len(doc.Entries))
	for _, e := range doc.Entries {
		var body []byte
		if e.BodyBase64 != nil {
			body, err = base64.StdEncoding.DecodeString(*e.BodyBase64)
			if err != nil {
				fmt.Fprintf(opts.stderr(), "error decoding body_base64 for seq %d: %v\n", e.Seq, err)
				return 2
			}
			if body == nil {
				body = []byte{}
			}
		}
		entries = append(entries, grokbot.CommitEntry{
			Seq:         e.Seq,
			EntryKind:   e.EntryKind,
			Body:        body,
			BlobHash:    e.BlobHash,
			UpdatedSeq:  e.UpdatedSeq,
			EntryID:     e.EntryID,
			BodyOmitted: e.BodyOmitted,
		})
	}
	deletes := make([]grokbot.CommitDelete, 0, len(doc.Deletes))
	for _, d := range doc.Deletes {
		deletes = append(deletes, grokbot.CommitDelete{
			Seq:        d.Seq,
			UpdatedSeq: d.UpdatedSeq,
			EntryID:    d.EntryID,
		})
	}
	if len(entries) == 0 && len(deletes) == 0 {
		fmt.Fprintln(opts.stderr(), "error: transcript file must contain at least one entry or delete")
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
	res, err := client.CommitTranscriptEntries(ctx, agent.AgentID, sessionID, uint32(*generationFlag), entries, deletes)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	out := opts.stdout()
	fmt.Fprintf(out, "committed: %d\n", res.CommittedCount)
	fmt.Fprintf(out, "deleted: %d\n", res.DeletedCount)
	for _, r := range res.Rejections {
		fmt.Fprintf(out, "rejected seq=%d current_updated_seq=%d\n", r.Seq, r.CurrentUpdatedSeq)
	}
	return 0
}
