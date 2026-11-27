package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gbot-go/internal/grokbot"
)

const (
	defaultWatchIntervalSec = 30
	maxWatchHumanRunes      = 200
	maxWatchRecentKeys      = 200
	watchPageSize           = 100
	watchMaxPages           = 20
)

// WatchState persists per-(bot, session) cursors across watch runs.
type WatchState struct {
	Version int                    `json:"version"`
	Cursors map[string]WatchCursor `json:"cursors"`
}

// WatchCursor tracks the last seen transcript position for one bot session.
type WatchCursor struct {
	BotName     string   `json:"bot_name,omitempty"`
	AgentID     string   `json:"agent_id"`
	SessionID   string   `json:"session_id"`
	Generation  uint32   `json:"generation"`
	LastSeq     uint64   `json:"last_seq"`
	LastEntryID string   `json:"last_entry_id,omitempty"`
	LastTsMs    int64    `json:"last_ts_ms,omitempty"`
	RecentKeys  []string `json:"recent_keys,omitempty"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
}

// WatchEvent is the JSONL line emitted by `gbot-go watch --json`.
type WatchEvent struct {
	Bot        string `json:"bot"`
	AgentID    string `json:"agent_id,omitempty"`
	SessionID  string `json:"session_id,omitempty"`
	Sender     string `json:"sender"`
	Role       string `json:"role,omitempty"`
	EntryKind  string `json:"entry_kind,omitempty"`
	Text       string `json:"text"`
	Seq        uint64 `json:"seq"`
	Generation uint32 `json:"generation,omitempty"`
	EntryID    string `json:"entry_id,omitempty"`
	TsMs       int64  `json:"ts_ms,omitempty"`
	Widget     string `json:"widget,omitempty"`
}

// DefaultWatchStatePath returns ~/.config/grokbot-go/watch-state.json.
func DefaultWatchStatePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "grokbot-go", "watch-state.json"), nil
}

func loadWatchState(path string) (WatchState, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return WatchState{
				Version: 1,
				Cursors: make(map[string]WatchCursor),
			}, nil
		}
		return WatchState{}, fmt.Errorf("read watch state %s: %w", path, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return WatchState{
			Version: 1,
			Cursors: make(map[string]WatchCursor),
		}, nil
	}
	var st WatchState
	if err := json.Unmarshal(raw, &st); err != nil {
		return WatchState{}, fmt.Errorf("parse watch state %s: %w", path, err)
	}
	if st.Version == 0 {
		st.Version = 1
	}
	if st.Cursors == nil {
		st.Cursors = make(map[string]WatchCursor)
	}
	return st, nil
}

func saveWatchState(path string, st WatchState) error {
	if st.Version == 0 {
		st.Version = 1
	}
	if st.Cursors == nil {
		st.Cursors = make(map[string]WatchCursor)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create watch state directory %s: %w", dir, err)
	}

	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write temp watch state: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename watch state: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod 0600 watch state: %w", err)
	}
	return nil
}

func runWatch(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or ID to watch (default: all bots)")
	intervalSec := fs.Int("interval", defaultWatchIntervalSec, "Polling interval in seconds")
	once := fs.Bool("once", false, "Poll once and exit")
	jsonOut := fs.Bool("json", false, "Emit one JSON object per line")
	fromStart := fs.Bool("from-start", false, "Emit existing history on first run for a bot")
	includeTeam := fs.Bool("include-team", false, "Include team bots when --bot is not specified")
	showAll := fs.Bool("all", false, "Include entries with empty text")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go watch [--bot <name>] [--interval <seconds>] [--once] [--json] [--from-start]")
		return 2
	}
	if *intervalSec <= 0 && opts.WatchInterval <= 0 {
		fmt.Fprintln(opts.stderr(), "error: --interval must be >= 1")
		return 2
	}

	interval := time.Duration(*intervalSec) * time.Second
	if opts.WatchInterval > 0 {
		interval = opts.WatchInterval
	}

	statePath := strings.TrimSpace(opts.WatchStatePath)
	if statePath == "" {
		var err error
		statePath, err = DefaultWatchStatePath()
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
	}

	state, err := loadWatchState(statePath)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}

	var fixedAgent *grokbot.Agent
	if strings.TrimSpace(*botFlag) != "" {
		a, err := client.ResolveAgent(ctx, *botFlag)
		if err != nil {
			if ctx.Err() != nil {
				return 0
			}
			fmt.Fprintf(opts.stderr(), "error: %v\n", err)
			return 1
		}
		fixedAgent = &a
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	cfg := watchConfig{
		client:      client,
		statePath:   statePath,
		state:       &state,
		fixedAgent:  fixedAgent,
		includeTeam: *includeTeam,
		fromStart:   *fromStart,
		showAll:     *showAll,
		jsonOut:     *jsonOut,
		stdout:      opts.stdout(),
		stderr:      opts.stderr(),
		now:         nowFn,
	}

	for {
		pollErr := pollWatchOnce(ctx, cfg)
		if ctx.Err() != nil {
			return 0
		}
		if *once {
			if pollErr != nil {
				return 1
			}
			return 0
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return 0
		case <-timer.C:
		}
	}
}

type watchConfig struct {
	client      *grokbot.Client
	statePath   string
	state       *WatchState
	fixedAgent  *grokbot.Agent
	includeTeam bool
	fromStart   bool
	showAll     bool
	jsonOut     bool
	stdout      io.Writer
	stderr      io.Writer
	now         func() time.Time
}

func pollWatchOnce(ctx context.Context, cfg watchConfig) error {
	var agents []grokbot.Agent
	if cfg.fixedAgent != nil {
		agents = []grokbot.Agent{*cfg.fixedAgent}
	} else {
		var err error
		agents, err = cfg.client.ListAgents(ctx, cfg.includeTeam)
		if err != nil {
			if ctx.Err() == nil {
				fmt.Fprintf(cfg.stderr, "watch: list bots: %v\n", err)
			}
			return err
		}
	}

	var errs []error
	for _, agent := range agents {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := pollAgentWatch(ctx, cfg, agent); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			botLabel := agentDisplayName(agent)
			fmt.Fprintf(cfg.stderr, "watch [%s]: %v\n", botLabel, err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func pollAgentWatch(ctx context.Context, cfg watchConfig, agent grokbot.Agent) error {
	sessionID, err := cfg.client.EnsureSession(ctx, agent.AgentID)
	if err != nil {
		return err
	}

	key := cursorKey(agent.AgentID, sessionID)
	cur, exists := cfg.state.Cursors[key]
	botName := agentDisplayName(agent)

	// First run without --from-start: initialize cursor at tail without emitting history.
	if !exists && !cfg.fromStart {
		page, err := cfg.client.FetchTranscriptSince(ctx, agent.AgentID, sessionID, 0, 0, watchPageSize, 1)
		if err != nil {
			return err
		}
		nextCur := buildCursor(botName, agent.AgentID, sessionID, page.Generation, page.Entries, nil, cfg.now())
		cfg.state.Cursors[key] = nextCur
		return saveWatchState(cfg.statePath, *cfg.state)
	}

	prevGen := cur.Generation
	afterSeq := cur.LastSeq
	if !exists {
		prevGen = 0
		afterSeq = 0
	}

	page, err := cfg.client.FetchTranscriptSince(ctx, agent.AgentID, sessionID, prevGen, afterSeq, watchPageSize, watchMaxPages)
	if err != nil {
		return err
	}

	genChanged := exists && page.Generation != cur.Generation
	recentSet := make(map[string]struct{}, len(cur.RecentKeys))
	if !genChanged {
		for _, k := range cur.RecentKeys {
			recentSet[k] = struct{}{}
		}
	}

	var newEntries []grokbot.TranscriptEntry
	for _, e := range page.Entries {
		if !exists || genChanged {
			newEntries = append(newEntries, e)
			continue
		}
		if e.Seq > 0 {
			if e.Seq > cur.LastSeq {
				newEntries = append(newEntries, e)
			}
			continue
		}
		// Fallback for unsequenced entries (Seq == 0): EntryID or content fingerprint.
		if cur.LastSeq == 0 {
			fp := entryFingerprint(e)
			if _, seen := recentSet[fp]; !seen {
				newEntries = append(newEntries, e)
			}
		}
	}

	for _, raw := range newEntries {
		pub := grokbot.ExtractPublicEntry(raw)
		if !cfg.showAll && strings.TrimSpace(pub.Text) == "" {
			continue
		}
		emitWatchEvent(cfg.stdout, cfg.jsonOut, botName, agent.AgentID, sessionID, page.Generation, pub)
	}

	if !exists || len(newEntries) > 0 || genChanged || cur.BotName != botName {
		var priorRecent []string
		if !genChanged {
			priorRecent = cur.RecentKeys
		}
		nextCur := buildCursor(botName, agent.AgentID, sessionID, page.Generation, page.Entries, priorRecent, cfg.now())
		// Preserve previous cursor fields if the server returned an empty page on a subsequent poll.
		if len(page.Entries) == 0 && exists && !genChanged {
			nextCur.LastSeq = cur.LastSeq
			nextCur.LastEntryID = cur.LastEntryID
			nextCur.LastTsMs = cur.LastTsMs
			nextCur.RecentKeys = cur.RecentKeys
		}
		cfg.state.Cursors[key] = nextCur
		return saveWatchState(cfg.statePath, *cfg.state)
	}
	return nil
}

func emitWatchEvent(w io.Writer, jsonOut bool, botName, agentID, sessionID string, gen uint32, pub grokbot.PublicEntry) {
	sender := entrySender(pub)
	if jsonOut {
		ev := WatchEvent{
			Bot:        botName,
			AgentID:    agentID,
			SessionID:  sessionID,
			Sender:     sender,
			Role:       pub.Role,
			EntryKind:  pub.EntryKind,
			Text:       pub.Text,
			Seq:        pub.Seq,
			Generation: gen,
			EntryID:    pub.EntryID,
			TsMs:       pub.TsMs,
			Widget:     pub.Widget,
		}
		enc := json.NewEncoder(w)
		_ = enc.Encode(ev)
		return
	}
	fmt.Fprintf(w, "[%s] [%s] %s\n", botName, sender, formatWatchLineText(pub.Text, maxWatchHumanRunes))
}

func buildCursor(botName, agentID, sessionID string, gen uint32, entries []grokbot.TranscriptEntry, priorRecent []string, now time.Time) WatchCursor {
	cur := WatchCursor{
		BotName:    botName,
		AgentID:    agentID,
		SessionID:  sessionID,
		Generation: gen,
		UpdatedAt:  now.UTC().Format(time.RFC3339),
	}

	recent := append([]string(nil), priorRecent...)
	recentSeen := make(map[string]struct{}, len(recent))
	for _, k := range recent {
		recentSeen[k] = struct{}{}
	}

	for _, e := range entries {
		if e.Seq >= cur.LastSeq {
			cur.LastSeq = e.Seq
			if e.EntryID != "" {
				cur.LastEntryID = e.EntryID
			}
			pub := grokbot.ExtractPublicEntry(e)
			if pub.TsMs > 0 {
				cur.LastTsMs = pub.TsMs
			}
		}
		if e.Seq == 0 {
			fp := entryFingerprint(e)
			if _, ok := recentSeen[fp]; !ok {
				recentSeen[fp] = struct{}{}
				recent = append(recent, fp)
			}
		}
	}

	if len(recent) > maxWatchRecentKeys {
		recent = recent[len(recent)-maxWatchRecentKeys:]
	}
	cur.RecentKeys = recent
	return cur
}

func entryFingerprint(e grokbot.TranscriptEntry) string {
	if e.EntryID != "" {
		return "id:" + e.EntryID
	}
	pub := grokbot.ExtractPublicEntry(e)
	h := sha256.New()
	h.Write([]byte(e.EntryKind))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatInt(pub.TsMs, 10)))
	h.Write([]byte{0})
	h.Write([]byte(pub.Role))
	h.Write([]byte{0})
	h.Write([]byte(pub.Text))
	h.Write([]byte{0})
	h.Write(e.BodyRaw)
	return "h:" + hex.EncodeToString(h.Sum(nil)[:16])
}

func cursorKey(agentID, sessionID string) string {
	return agentID + "::" + sessionID
}

func agentDisplayName(a grokbot.Agent) string {
	if strings.TrimSpace(a.Name) != "" {
		return a.Name
	}
	return a.AgentID
}

func formatWatchLineText(s string, maxRunes int) string {
	oneLine := strings.Join(strings.Fields(s), " ")
	if maxRunes <= 0 {
		return oneLine
	}
	runes := []rune(oneLine)
	if len(runes) <= maxRunes {
		return oneLine
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}
