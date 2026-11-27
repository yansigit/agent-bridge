package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"gbot-go/internal/grokbot"
)

// DefaultRoomsPath returns ~/.config/grokbot-go/rooms.json.
func DefaultRoomsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "grokbot-go", "rooms.json"), nil
}

func resolveRoomsPath(opts Options) (string, error) {
	if p := strings.TrimSpace(opts.RoomsPath); p != "" {
		return p, nil
	}
	return DefaultRoomsPath()
}

func loadRoomsMap(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return make(map[string]string), nil
		}
		return nil, fmt.Errorf("read rooms map %s: %w", path, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return make(map[string]string), nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse rooms map %s: %w", path, err)
	}
	if m == nil {
		m = make(map[string]string)
	}
	return m, nil
}

func saveRoomsMap(path string, m map[string]string) error {
	if m == nil {
		m = make(map[string]string)
	}
	return writeAtomicJSON0600(path, m)
}

func writeAtomicJSON0600(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename file: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod 0600 %s: %w", path, err)
	}
	return nil
}

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(val string) error {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return errors.New("value must not be empty")
	}
	*s = append(*s, trimmed)
	return nil
}

func printRoomUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gbot-go room <subcommand> [flags] [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  create <name> [--member <bot-name>]...   Create a room and save id->name mapping")
	fmt.Fprintln(w, "  list [--include-team] [--json]           List rooms (via ListGrokBotAgents kind=ROOM)")
	fmt.Fprintln(w, "  send <room-id-or-name> <message>         Send a user message to a room")
	fmt.Fprintln(w, "  thread <room-id-or-name>                 Print recent messages in a room's thread")
}

func runRoom(ctx context.Context, args []string, opts Options) int {
	if len(args) == 0 {
		printRoomUsage(opts.stderr())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printRoomUsage(opts.stdout())
		return 0
	case "create":
		return runRoomCreate(ctx, args[1:], opts)
	case "list":
		return runRoomList(ctx, args[1:], opts)
	case "send":
		return runRoomSend(ctx, args[1:], opts)
	case "thread":
		return runRoomThread(ctx, args[1:], opts)
	case "cancel":
		fmt.Fprintln(opts.stderr(), "room cancel is not supported: CancelGrokBotRoomMemberTurn requires an internal turn nonce not exposed by list/transcript/watch RPCs")
		return 2
	default:
		fmt.Fprintf(opts.stderr(), "unknown room subcommand %q\n\n", args[0])
		printRoomUsage(opts.stderr())
		return 2
	}
}

func runRoomCreate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("room create", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	var members stringSliceFlag
	fs.Var(&members, "member", "Bot name or ID to add as a room member (repeatable)")
	descFlag := fs.String("description", "", "Optional room description")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) != 1 || strings.TrimSpace(rest[0]) == "" {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room create <name> [--member <bot-name>]... [--description <text>] [--json]")
		return 2
	}
	roomName := strings.TrimSpace(rest[0])

	roomsPath, err := resolveRoomsPath(opts)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	memberIDs := make([]string, 0, len(members))
	seen := make(map[string]struct{}, len(members))
	for _, m := range members {
		a, err := client.ResolveAgent(ctx, m)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error resolving member %q: %v\n", m, err)
			return 1
		}
		if _, ok := seen[a.AgentID]; !ok {
			seen[a.AgentID] = struct{}{}
			memberIDs = append(memberIDs, a.AgentID)
		}
	}

	room, err := client.CreateRoom(ctx, roomName, *descFlag, memberIDs)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	roomsMap, err := loadRoomsMap(roomsPath)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	roomsMap[room.AgentID] = roomName
	if err := saveRoomsMap(roomsPath, roomsMap); err != nil {
		fmt.Fprintf(opts.stderr(), "error saving rooms map: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), room)
		return 0
	}
	fmt.Fprintln(opts.stdout(), room.AgentID)
	return 0
}

func runRoomList(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("room list", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	includeTeam := fs.Bool("include-team", true, "Include team rooms")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room list [--include-team] [--json]")
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	rooms, err := client.ListRooms(ctx, *includeTeam)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if rooms == nil {
		rooms = []grokbot.Agent{}
	}

	if *jsonOut {
		writeJSON(opts.stdout(), rooms)
		return 0
	}
	if len(rooms) == 0 {
		fmt.Fprintln(opts.stdout(), "No rooms found.")
		return 0
	}

	tw := tabwriter.NewWriter(opts.stdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tID\tMEMBERS")
	for _, r := range rooms {
		members := "-"
		if len(r.MemberAgentIDs) > 0 {
			members = strings.Join(r.MemberAgentIDs, ",")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", nonEmptyOrDash(r.Name), r.AgentID, members)
	}
	_ = tw.Flush()
	return 0
}

func resolveRoomTarget(ctx context.Context, client *grokbot.Client, roomsPath, target string) (grokbot.Agent, error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return grokbot.Agent{}, errors.New("room id or name is required")
	}

	roomsMap, err := loadRoomsMap(roomsPath)
	if err != nil {
		return grokbot.Agent{}, err
	}

	localID, localName, localErr := lookupLocalRoom(roomsMap, trimmed)
	if localErr != nil {
		return grokbot.Agent{}, localErr
	}

	serverRooms, listErr := client.ListRooms(ctx, true)
	if listErr == nil {
		// Prefer a match from serverRooms so ViewerSessionID and metadata are available.
		if match, ok, ambErr := matchRoomList(serverRooms, trimmed); ambErr != nil {
			return grokbot.Agent{}, ambErr
		} else if ok {
			return match, nil
		}
		if localID != "" {
			if match, ok, _ := matchRoomList(serverRooms, localID); ok {
				return match, nil
			}
		}
	}

	if localID != "" {
		return grokbot.Agent{
			ID:      localID,
			AgentID: localID,
			Name:    localName,
			Kind:    "ROOM",
		}, nil
	}
	if listErr != nil {
		return grokbot.Agent{}, listErr
	}
	return grokbot.Agent{}, fmt.Errorf("room not found: %q", trimmed)
}

func lookupLocalRoom(roomsMap map[string]string, target string) (id string, name string, err error) {
	if n, ok := roomsMap[target]; ok {
		return target, n, nil
	}
	var exactIDs, foldIDs []string
	for rid, rname := range roomsMap {
		if rname == target {
			exactIDs = append(exactIDs, rid)
		} else if strings.EqualFold(rname, target) {
			foldIDs = append(foldIDs, rid)
		}
	}
	if len(exactIDs) == 1 {
		return exactIDs[0], roomsMap[exactIDs[0]], nil
	}
	if len(exactIDs) > 1 {
		return "", "", fmt.Errorf("multiple local rooms named %q (%s); specify room id instead", target, strings.Join(exactIDs, ", "))
	}
	if len(foldIDs) == 1 {
		return foldIDs[0], roomsMap[foldIDs[0]], nil
	}
	if len(foldIDs) > 1 {
		return "", "", fmt.Errorf("multiple local rooms matching %q (%s); specify room id instead", target, strings.Join(foldIDs, ", "))
	}
	return "", "", nil
}

func matchRoomList(rooms []grokbot.Agent, target string) (grokbot.Agent, bool, error) {
	var exact, fold []grokbot.Agent
	for _, r := range rooms {
		if r.Name == target {
			exact = append(exact, r)
		} else if strings.EqualFold(r.Name, target) {
			fold = append(fold, r)
		}
	}
	if len(exact) == 1 {
		return exact[0], true, nil
	}
	if len(exact) > 1 {
		return grokbot.Agent{}, false, ambiguousRoomErr(target, exact)
	}
	if len(fold) == 1 {
		return fold[0], true, nil
	}
	if len(fold) > 1 {
		return grokbot.Agent{}, false, ambiguousRoomErr(target, fold)
	}
	for _, r := range rooms {
		if r.AgentID == target || r.ID == target {
			return r, true, nil
		}
	}
	return grokbot.Agent{}, false, nil
}

func ambiguousRoomErr(name string, matches []grokbot.Agent) error {
	ids := make([]string, 0, len(matches))
	for _, r := range matches {
		ids = append(ids, r.AgentID)
	}
	return fmt.Errorf("multiple rooms named %q (%s); specify a room id instead", name, strings.Join(ids, ", "))
}

func resolveRoomAndSession(ctx context.Context, opts Options, roomTarget, explicitSession string) (*grokbot.Client, grokbot.Agent, string, error) {
	roomsPath, err := resolveRoomsPath(opts)
	if err != nil {
		return nil, grokbot.Agent{}, "", err
	}
	client, err := opts.client()
	if err != nil {
		return nil, grokbot.Agent{}, "", err
	}
	room, err := resolveRoomTarget(ctx, client, roomsPath, roomTarget)
	if err != nil {
		return nil, grokbot.Agent{}, "", err
	}
	sessionID := explicitSession
	if sessionID == "" {
		sessionID, err = client.EnsureRoomSession(ctx, room.AgentID, room.ViewerSessionID)
		if err != nil {
			return nil, grokbot.Agent{}, "", fmt.Errorf("resolving room session: %w", err)
		}
	}
	return client, room, sessionID, nil
}

func runRoomSend(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("room send", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	sessionFlag := fs.String("session", "", "Explicit room session ID (defaults to GROUP / MAIN / viewer_session_id)")
	msgIDFlag := fs.String("message-id", "", "Explicit message ID for idempotent retries")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) < 2 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room send [--session <id>] [--message-id <uuid>] [--json] <room-id-or-name> <message>")
		return 2
	}
	roomTarget := rest[0]
	message := strings.Join(rest[1:], " ")

	client, room, sessionID, err := resolveRoomAndSession(ctx, opts, roomTarget, *sessionFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	receipt, err := client.SendMessage(ctx, room.AgentID, sessionID, message, *msgIDFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	if *jsonOut {
		writeJSON(opts.stdout(), receipt)
		return 0
	}
	fmt.Fprintln(opts.stdout(), receipt.MessageID)
	return 0
}

func runRoomThread(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("room thread", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	sessionFlag := fs.String("session", "", "Explicit room session ID (defaults to GROUP / MAIN / viewer_session_id)")
	limitFlag := fs.Uint("limit", 40, "Max transcript entries to fetch (1..100)")
	showAll := fs.Bool("all", false, "Include entries with empty text")
	jsonOut := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) != 1 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go room thread [--session <id>] [--limit <n>] [--all] [--json] <room-id-or-name>")
		return 2
	}
	roomTarget := rest[0]

	client, room, sessionID, err := resolveRoomAndSession(ctx, opts, roomTarget, *sessionFlag)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	page, err := client.ListTranscriptEntries(ctx, room.AgentID, sessionID, uint32(*limitFlag), nil)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	renderTranscript(opts.stdout(), page.Entries, *showAll, *jsonOut)
	return 0
}
