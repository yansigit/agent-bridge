package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

func printCanvasUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go canvas <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  list   List canvases (store, canvas, title, updated time)")
	fmt.Fprintln(w, "  get    Fetch a canvas payload (metadata, render bundle, data JSON)")
}

func runCanvas(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printCanvasUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printCanvasUsage(opts.stdout())
		return 0
	case "list":
		return runCanvasList(ctx, args[1:], opts)
	case "get":
		return runCanvasGet(ctx, args[1:], opts)
	default:
		fmt.Fprintf(opts.stderr(), "unknown canvas subcommand %q\n\n", args[0])
		printCanvasUsage(opts.stderr())
		return 2
	}
}

func runCanvasList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("canvas list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	pageSizeFlag := fs.Int("page-size", 0, "Maximum canvases per page")
	pageTokenFlag := fs.String("page-token", "", "Pagination token")
	sharedOnlyFlag := fs.Bool("shared-only", false, "Only list canvases shared to the team")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go canvas list [--page-size N] [--page-token T] [--shared-only] [--json]")
		return 2
	}
	if *pageSizeFlag < 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go canvas list [--page-size N] [--page-token T] [--shared-only] [--json] (page-size must be non-negative)")
		return 2
	}

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.ListUserCanvases(ctx, int32(*pageSizeFlag), *pageTokenFlag, *sharedOnlyFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	canvases := messageSlice(res, "canvases")
	if len(canvases) == 0 {
		fmt.Fprintln(out, "No canvases found.")
	} else {
		tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "STORE_ID\tCANVAS_ID\tTITLE\tUPDATED_AT")
		for _, entry := range canvases {
			canvas := messageMap(entry)
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n",
				messageString(canvas, "store_id"),
				messageString(canvas, "canvas_id"),
				messageString(canvas, "title"),
				messageString(canvas, "updated_at"),
			)
		}
		_ = tw.Flush()
	}
	if token := messageString(res, "next_page_token"); token != "" {
		fmt.Fprintf(out, "next_page_token: %s\n", token)
	}
	return 0
}

func writeCanvasFile(path string, data []byte, force bool) error {
	flags := os.O_WRONLY | os.O_CREATE
	if force {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		if !force && errors.Is(err, os.ErrExist) {
			return fmt.Errorf("refusing to overwrite existing file %q (use --force)", path)
		}
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func runCanvasGet(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("canvas get", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	outFlag := fs.String("out", "", "Write render_bundle_gzip bytes to this file")
	dataOutFlag := fs.String("data-out", "", "Write data_json bytes to this file")
	forceFlag := fs.Bool("force", false, "Overwrite existing output files")
	jsonOut := fs.Bool("json", false, "Output JSON")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(rest) != 2 || strings.TrimSpace(rest[0]) == "" || strings.TrimSpace(rest[1]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go canvas get <store-id> <canvas-id> [--out <path>] [--data-out <path>] [--force] [--json]")
		return 2
	}
	storeID := strings.TrimSpace(rest[0])
	canvasID := strings.TrimSpace(rest[1])

	client, err := dashboardClient(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.GetCanvasPayload(ctx, storeID, canvasID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	metadata := messageMap(res["metadata"])
	renderBytes, _ := res["render_bundle_gzip"].([]byte)
	dataBytes, _ := res["data_json"].([]byte)
	outPath := strings.TrimSpace(*outFlag)
	dataOutPath := strings.TrimSpace(*dataOutFlag)

	if outPath != "" {
		if err := writeCanvasFile(outPath, renderBytes, *forceFlag); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}
	if dataOutPath != "" {
		if err := writeCanvasFile(dataOutPath, dataBytes, *forceFlag); err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}

	if *jsonOut {
		if outPath != "" {
			res["render_bundle_gzip"] = len(renderBytes)
		}
		if dataOutPath != "" {
			res["data_json"] = len(dataBytes)
		}
		writeJSON(opts.stdout(), res)
		return 0
	}

	out := opts.stdout()
	fmt.Fprintf(out, "store_id: %s\n", messageString(metadata, "store_id"))
	fmt.Fprintf(out, "canvas_id: %s\n", messageString(metadata, "canvas_id"))
	if title := messageString(metadata, "title"); title != "" {
		fmt.Fprintf(out, "title: %s\n", title)
	}
	fmt.Fprintf(out, "created_at: %s\n", messageString(metadata, "created_at"))
	fmt.Fprintf(out, "updated_at: %s\n", messageString(metadata, "updated_at"))
	if _, ok := metadata["visibility"]; ok {
		fmt.Fprintf(out, "visibility: %d\n", messageInt32(metadata, "visibility"))
	}
	if _, ok := metadata["can_share_to_team"]; ok {
		fmt.Fprintf(out, "can_share_to_team: %t\n", messageBool(metadata, "can_share_to_team"))
	}
	fmt.Fprintf(out, "render_bundle_gzip_bytes: %d\n", len(renderBytes))
	fmt.Fprintf(out, "data_json_bytes: %d\n", len(dataBytes))
	if outPath != "" {
		fmt.Fprintf(out, "wrote: %s (%d bytes)\n", outPath, len(renderBytes))
	}
	if dataOutPath != "" {
		fmt.Fprintf(out, "wrote: %s (%d bytes)\n", dataOutPath, len(dataBytes))
	}
	return 0
}
