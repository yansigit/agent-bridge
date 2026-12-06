package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/grokbot"
)

func printComputersUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go computers <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  credential <machine-id> [--show] [--json]")
	fmt.Fprintln(w, "  poll <machine-id> (--credential-stdin | --credential-file <path>) [--ack id,id] [--limit N] [--json]")
	fmt.Fprintln(w, "  submit <machine-id> (--credential-stdin | --credential-file <path>) --frames-file <json> [--json]")
	fmt.Fprintln(w, "  cancel <machine-id> <request-id> [--json]")
	fmt.Fprintln(w, "  open <machine-id> (--exec-json <server_message_json> | --download <path> | --cancel) [--request-id <id>] [--idempotency-key <key>] [--timeout <duration>] [--json]")
}

// readComputerCredential reads a secret credential from stdin or a file. It
// returns an exit code alongside the value (0 on success). The value is never
// written to stdout or stderr.
func readComputerCredential(opts Options, fromStdin bool, file string) (string, int) {
	file = strings.TrimSpace(file)
	if fromStdin == (file != "") {
		fmt.Fprintln(opts.stderr(), "error: specify exactly one of --credential-stdin or --credential-file")
		return "", 2
	}
	var raw []byte
	var err error
	if fromStdin {
		raw, err = io.ReadAll(opts.stdin())
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading credential from stdin: %v\n", err)
			return "", 1
		}
	} else {
		raw, err = os.ReadFile(file)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading credential file %s: %v\n", file, err)
			return "", 1
		}
	}
	value := strings.TrimSuffix(string(raw), "\n")
	value = strings.TrimSuffix(value, "\r")
	if strings.TrimSpace(value) == "" {
		fmt.Fprintln(opts.stderr(), "error: credential is required (use --credential-stdin or --credential-file)")
		return "", 2
	}
	return value, 0
}

func parseComputerAckIDs(raw string) []string {
	var ids []string
	for _, part := range strings.Split(raw, ",") {
		id := strings.TrimSpace(part)
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func runComputersCredential(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("computers credential", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	showFlag := fs.Bool("show", false, "Print the credential value")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go computers credential <machine-id> [--show] [--json]")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	cred, err := client.IssueComputerCredential(ctx, machineID)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		type credentialReport struct {
			Credential          string `json:"credential,omitempty"`
			ExpiresAtMs         int64  `json:"expires_at_ms"`
			ServerAuthoritative bool   `json:"server_authoritative"`
		}
		report := credentialReport{
			ExpiresAtMs:         cred.ExpiresAtMs,
			ServerAuthoritative: cred.ServerAuthoritative,
		}
		if *showFlag {
			report.Credential = cred.Credential
		}
		writeJSON(opts.stdout(), report)
		return 0
	}

	if *showFlag {
		fmt.Fprintf(opts.stdout(), "credential: %s\n", cred.Credential)
	} else {
		fmt.Fprintf(opts.stdout(), "credential: <redacted, %d chars>\n", len(cred.Credential))
	}
	fmt.Fprintf(opts.stdout(), "expires_at: %s (%d)\n", formatMs(cred.ExpiresAtMs), cred.ExpiresAtMs)
	fmt.Fprintf(opts.stdout(), "server_authoritative: %t\n", cred.ServerAuthoritative)
	return 0
}

func runComputersPoll(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("computers poll", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	credStdin := fs.Bool("credential-stdin", false, "Read credential from stdin")
	credFile := fs.String("credential-file", "", "Read credential from a file")
	ackFlag := fs.String("ack", "", "Comma-separated request IDs to acknowledge")
	limitFlag := fs.Uint("limit", 0, "Maximum number of requests to return")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go computers poll <machine-id> (--credential-stdin | --credential-file <path>) [--ack id,id] [--limit N] [--json]")
		return 2
	}
	if *limitFlag > 1<<32-1 {
		fmt.Fprintln(opts.stderr(), "error: --limit must fit in uint32")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])

	credential, code := readComputerCredential(opts, *credStdin, *credFile)
	if code != 0 {
		return code
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	requests, err := client.PollComputerRequests(ctx, machineID, credential, parseComputerAckIDs(*ackFlag), uint32(*limitFlag))
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if requests == nil {
		requests = []grokbot.QueuedComputerRequest{}
	}

	if *jsonOut {
		writeJSON(opts.stdout(), requests)
		return 0
	}
	if len(requests) == 0 {
		fmt.Fprintln(opts.stdout(), "No pending computer requests.")
		return 0
	}
	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tKIND\tREQUEST_ID\tENQUEUED")
	for _, r := range requests {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.ID, r.Frame.Kind, r.Frame.RequestID, formatMs(r.EnqueuedAtMs))
	}
	_ = tw.Flush()
	return 0
}

type computerFileJSON struct {
	DataBase64 *string `json:"data_base64,omitempty"`
	Data       []byte  `json:"data,omitempty"`
	Seq        uint32  `json:"seq,omitempty"`
	Last       bool    `json:"last,omitempty"`
}

type computerResponseFrameJSON struct {
	RequestID             string                                 `json:"request_id,omitempty"`
	Kind                  string                                 `json:"kind,omitempty"`
	Client                *grokbot.ComputerClientMessage         `json:"client,omitempty"`
	Control               *grokbot.ComputerControlMessage        `json:"control,omitempty"`
	File                  *computerFileJSON                      `json:"file,omitempty"`
	FileError             *grokbot.ComputerFileError             `json:"file_error,omitempty"`
	MessagesResult        *grokbot.ComputerMessagesResult        `json:"messages_result,omitempty"`
	MessagesError         *grokbot.ComputerMessagesError         `json:"messages_error,omitempty"`
	MessagesConsentResult *grokbot.ComputerMessagesConsentResult `json:"messages_consent_result,omitempty"`
	MessagesAccepted      *grokbot.ComputerMessagesAccepted      `json:"messages_accepted,omitempty"`
}

func (f computerFileJSON) toComputerFile() (grokbot.ComputerFile, error) {
	data := f.Data
	if f.DataBase64 != nil {
		decoded, err := base64.StdEncoding.DecodeString(*f.DataBase64)
		if err != nil {
			return grokbot.ComputerFile{}, fmt.Errorf("invalid data_base64: %w", err)
		}
		data = decoded
	}
	return grokbot.ComputerFile{Data: data, Seq: f.Seq, Last: f.Last}, nil
}

func (f computerResponseFrameJSON) toComputerResponseFrame() (grokbot.ComputerResponseFrame, error) {
	out := grokbot.ComputerResponseFrame{RequestID: f.RequestID, Kind: f.Kind}
	switch f.Kind {
	case grokbot.ComputerKindClient:
		if f.Client == nil {
			return out, fmt.Errorf("frame kind %q requires a client object", f.Kind)
		}
		out.Client = f.Client
	case grokbot.ComputerKindControl:
		if f.Control == nil {
			return out, fmt.Errorf("frame kind %q requires a control object", f.Kind)
		}
		out.Control = f.Control
	case grokbot.ComputerKindFile:
		if f.File == nil {
			return out, fmt.Errorf("frame kind %q requires a file object", f.Kind)
		}
		file, err := f.File.toComputerFile()
		if err != nil {
			return out, err
		}
		out.File = &file
	case grokbot.ComputerKindFileError:
		if f.FileError == nil {
			return out, fmt.Errorf("frame kind %q requires a file_error object", f.Kind)
		}
		out.FileError = f.FileError
	case grokbot.ComputerKindMessagesResult:
		if f.MessagesResult == nil {
			return out, fmt.Errorf("frame kind %q requires a messages_result object", f.Kind)
		}
		out.MessagesResult = f.MessagesResult
	case grokbot.ComputerKindMessagesError:
		if f.MessagesError == nil {
			return out, fmt.Errorf("frame kind %q requires a messages_error object", f.Kind)
		}
		out.MessagesError = f.MessagesError
	case grokbot.ComputerKindMessagesConsentResult:
		if f.MessagesConsentResult == nil {
			return out, fmt.Errorf("frame kind %q requires a messages_consent_result object", f.Kind)
		}
		out.MessagesConsentResult = f.MessagesConsentResult
	case grokbot.ComputerKindMessagesAccepted:
		if f.MessagesAccepted == nil {
			return out, fmt.Errorf("frame kind %q requires a messages_accepted object", f.Kind)
		}
		out.MessagesAccepted = f.MessagesAccepted
	default:
		return out, fmt.Errorf("unknown frame kind %q", f.Kind)
	}
	return out, nil
}

func runComputersSubmit(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("computers submit", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	credStdin := fs.Bool("credential-stdin", false, "Read credential from stdin")
	credFile := fs.String("credential-file", "", "Read credential from a file")
	framesFile := fs.String("frames-file", "", "JSON file containing an array of response frames")
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go computers submit <machine-id> (--credential-stdin | --credential-file <path>) --frames-file <json> [--json]")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])
	path := strings.TrimSpace(*framesFile)
	if path == "" {
		fmt.Fprintln(opts.stderr(), "error: frames file is required (--frames-file)")
		return 2
	}

	credential, code := readComputerCredential(opts, *credStdin, *credFile)
	if code != 0 {
		return code
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error reading frames file %s: %v\n", path, err)
		return 1
	}
	var input []computerResponseFrameJSON
	if err := json.Unmarshal(raw, &input); err != nil {
		fmt.Fprintf(opts.stderr(), "error parsing frames file %s: %v\n", path, err)
		return 2
	}
	frames := make([]grokbot.ComputerResponseFrame, 0, len(input))
	for i, in := range input {
		frame, err := in.toComputerResponseFrame()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error in frames file %s [%d]: %v\n", path, i, err)
			return 2
		}
		frames = append(frames, frame)
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	accepted, err := client.SubmitComputerResponses(ctx, machineID, credential, frames)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), struct {
			AcceptedCount uint32 `json:"accepted_count"`
		}{AcceptedCount: accepted})
		return 0
	}
	fmt.Fprintf(opts.stdout(), "submitted responses: accepted=%d\n", accepted)
	return 0
}

func runComputersCancel(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("computers cancel", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 2 || strings.TrimSpace(pos[0]) == "" || strings.TrimSpace(pos[1]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go computers cancel <machine-id> <request-id> [--json]")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])
	requestID := strings.TrimSpace(pos[1])

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if err := client.CancelComputerRequest(ctx, machineID, requestID); err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), struct {
			RequestID string `json:"request_id"`
			Cancelled bool   `json:"cancelled"`
		}{RequestID: requestID, Cancelled: true})
		return 0
	}
	fmt.Fprintf(opts.stdout(), "cancelled request %s\n", requestID)
	return 0
}

func shortenComputerText(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "..."
}

// printComputerResponseFrame prints one human-readable line per streamed frame.
// File payloads are never printed, only their byte count, sequence, and last flag.
func printComputerResponseFrame(w io.Writer, f grokbot.ComputerResponseFrame) {
	switch f.Kind {
	case grokbot.ComputerKindFile:
		if f.File != nil {
			fmt.Fprintf(w, "%s request_id=%s bytes=%d seq=%d last=%t\n", f.Kind, f.RequestID, len(f.File.Data), f.File.Seq, f.File.Last)
			return
		}
	case grokbot.ComputerKindFileError:
		if f.FileError != nil {
			fmt.Fprintf(w, "%s request_id=%s error=%s\n", f.Kind, f.RequestID, f.FileError.Error)
			return
		}
	case grokbot.ComputerKindMessagesError:
		if f.MessagesError != nil {
			fmt.Fprintf(w, "%s request_id=%s error=%s\n", f.Kind, f.RequestID, f.MessagesError.Error)
			return
		}
	case grokbot.ComputerKindMessagesResult:
		if f.MessagesResult != nil {
			fmt.Fprintf(w, "%s request_id=%s result=%s\n", f.Kind, f.RequestID, shortenComputerText(f.MessagesResult.ResultJSON, 120))
			return
		}
	case grokbot.ComputerKindMessagesConsentResult:
		if f.MessagesConsentResult != nil {
			reason := ""
			if f.MessagesConsentResult.Reason != nil {
				reason = shortenComputerText(*f.MessagesConsentResult.Reason, 120)
			}
			fmt.Fprintf(w, "%s request_id=%s verdict=%d reason=%s\n", f.Kind, f.RequestID, f.MessagesConsentResult.Verdict, reason)
			return
		}
	case grokbot.ComputerKindClient:
		if f.Client != nil {
			fmt.Fprintf(w, "%s request_id=%s message=%s\n", f.Kind, f.RequestID, shortenComputerText(f.Client.MessageJSON, 120))
			return
		}
	case grokbot.ComputerKindControl:
		if f.Control != nil {
			fmt.Fprintf(w, "%s request_id=%s message=%s\n", f.Kind, f.RequestID, shortenComputerText(f.Control.MessageJSON, 120))
			return
		}
	case grokbot.ComputerKindMessagesAccepted:
		fmt.Fprintf(w, "%s request_id=%s\n", f.Kind, f.RequestID)
		return
	}
	fmt.Fprintf(w, "%s request_id=%s\n", f.Kind, f.RequestID)
}

func runComputersOpen(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("computers open", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	execJSON := fs.String("exec-json", "", "Server message JSON for an exec request")
	downloadPath := fs.String("download", "", "Path to download from the machine")
	cancelFlag := fs.Bool("cancel", false, "Cancel an in-flight request")
	requestIDFlag := fs.String("request-id", "", "Request ID (generated when omitted)")
	idempotencyFlag := fs.String("idempotency-key", "", "Idempotency key (generated when omitted)")
	timeoutFlag := fs.Duration("timeout", 60*time.Second, "Maximum time to listen for response frames")
	jsonOut := fs.Bool("json", false, "Emit one JSON object per line")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go computers open <machine-id> (--exec-json <json> | --download <path> | --cancel) [--request-id <id>] [--idempotency-key <key>] [--timeout <duration>] [--json]")
		return 2
	}
	machineID := strings.TrimSpace(pos[0])

	execValue := strings.TrimSpace(*execJSON)
	downloadValue := strings.TrimSpace(*downloadPath)
	selected := 0
	if *execJSON != "" {
		selected++
	}
	if *downloadPath != "" {
		selected++
	}
	if *cancelFlag {
		selected++
	}
	if selected != 1 {
		fmt.Fprintln(opts.stderr(), "error: specify exactly one of --exec-json, --download, or --cancel")
		return 2
	}
	if *cancelFlag && (*execJSON != "" || *downloadPath != "") {
		fmt.Fprintln(opts.stderr(), "error: --cancel cannot be combined with --exec-json or --download")
		return 2
	}
	if *timeoutFlag <= 0 {
		fmt.Fprintln(opts.stderr(), "error: --timeout must be greater than zero")
		return 2
	}

	requestID := strings.TrimSpace(*requestIDFlag)
	if requestID == "" {
		requestID, err = auth.NewUUIDv4()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}

	// Only exec/download/cancel are exposed here. The client constructors leave
	// authorized_by_standing / authorized_by_approval false, and the CLI
	// deliberately offers no flag to set them.
	var frame grokbot.ComputerRequestFrame
	switch {
	case *cancelFlag:
		frame = grokbot.NewCancelFrame(requestID)
	case downloadValue != "":
		frame = grokbot.NewDownloadFrame(requestID, downloadValue)
	default:
		frame = grokbot.NewExecFrame(requestID, execValue)
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	streamCtx, cancel := context.WithTimeout(ctx, *timeoutFlag)
	defer cancel()

	var enc *json.Encoder
	if *jsonOut {
		enc = json.NewEncoder(opts.stdout())
	}
	listenErr := client.OpenComputerRequest(streamCtx, machineID, frame, strings.TrimSpace(*idempotencyFlag), func(f grokbot.ComputerResponseFrame) error {
		if enc != nil {
			return enc.Encode(f)
		}
		printComputerResponseFrame(opts.stdout(), f)
		return nil
	})
	if listenErr != nil {
		if errors.Is(listenErr, context.DeadlineExceeded) && ctx.Err() == nil {
			return 0
		}
		fmt.Fprintf(opts.stderr(), "error: %v\n", listenErr)
		return 1
	}
	return 0
}
