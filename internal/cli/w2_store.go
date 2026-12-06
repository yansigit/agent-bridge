package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
)

func runStoreStat(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("store stat", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go store stat [--json] <remote-path>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	path := strings.TrimSpace(pos[0])
	st, err := client.StatStoreObject(ctx, path)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), st)
		return 0
	}
	if !st.Exists {
		fmt.Fprintf(opts.stdout(), "%s does not exist\n", path)
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "PATH\tEXISTS\tETAG\tSIZE_BYTES\tLAST_MODIFIED_MS")
	fmt.Fprintf(tw, "%s\t%t\t%s\t%d\t%d\n", path, st.Exists, st.ETag, st.SizeBytes, st.LastModifiedMs)
	_ = tw.Flush()
	return 0
}

// StoreGetReport is the JSON view of `gbot-go store get --json -o <file>`.
type StoreGetReport struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

func runStoreGet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("store get", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	outFlag := fs.String("o", "", "Write object bytes to this local file (default: stdout)")
	jsonOut := fs.Bool("json", false, "Output JSON (requires -o)")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go store get [-o <local-file>] [--json] <remote-path>")
		return 2
	}
	if *jsonOut && strings.TrimSpace(*outFlag) == "" {
		fmt.Fprintln(opts.stderr(), "error: --json requires -o <local-file>")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	path := strings.TrimSpace(pos[0])
	localFile := strings.TrimSpace(*outFlag)

	if localFile == "" {
		if _, err := client.GetStoreObject(ctx, path, opts.stdout()); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		return 0
	}

	f, err := os.Create(localFile)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error creating %s: %v\n", localFile, err)
		return 1
	}
	n, err := client.GetStoreObject(ctx, path, f)
	closeErr := f.Close()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if closeErr != nil {
		fmt.Fprintf(opts.stderr(), "error writing %s: %v\n", localFile, closeErr)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), StoreGetReport{Path: path, Bytes: n})
		return 0
	}
	fmt.Fprintf(opts.stdout(), "wrote %s (%d bytes) to %s\n", path, n, localFile)
	return 0
}

type storePresignReadRow struct {
	RelPath     string `json:"rel_path"`
	URL         string `json:"url,omitempty"`
	ExpiresAtMs int64  `json:"expires_at_ms"`
}

func runStorePresignRead(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("store presign-read", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	showURLs := fs.Bool("show-urls", false, "Print presigned URLs")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) == 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go store presign-read [--show-urls] [--json] <remote-path>...")
		return 2
	}
	paths := make([]string, 0, len(pos))
	for _, p := range pos {
		if strings.TrimSpace(p) == "" {
			fmt.Fprintln(opts.stderr(), "error: remote path must not be empty")
			return 2
		}
		paths = append(paths, strings.TrimSpace(p))
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	insts, err := client.PresignStoreReads(ctx, paths)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	rows := make([]storePresignReadRow, 0, len(insts))
	for _, inst := range insts {
		row := storePresignReadRow{RelPath: inst.RelPath, ExpiresAtMs: inst.ExpiresAtMs}
		if *showURLs {
			row.URL = inst.URL
		}
		rows = append(rows, row)
	}

	if *jsonOut {
		writeJSON(opts.stdout(), rows)
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "REL_PATH\tEXPIRES_AT_MS\tURL")
	for _, row := range rows {
		url := "<redacted>"
		if *showURLs {
			url = row.URL
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\n", row.RelPath, row.ExpiresAtMs, url)
	}
	_ = tw.Flush()
	return 0
}
