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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gbot-go/internal/auth"
	"gbot-go/internal/grokbot"
)

const (
	defaultWatchAccount     = auth.DefaultMainAccountName
	defaultWatchIntervalSec = 30
	defaultStreamBackoff    = 1 * time.Second
	maxStreamBackoff        = 15 * time.Second
	maxWatchHumanRunes      = 200
	maxWatchRecentKeys      = 200
	watchPageSize           = 100
	watchMaxPages           = 20
	watchInlineBodyMaxBytes = 65536
)

var watchStateMu sync.Mutex

// WatchStateFile is the on-disk watch-state.json layout (v2 separates cursors per account).
type WatchStateFile struct {
	Version  int                          `json:"version"`
	Accounts map[string]WatchAccountState `json:"accounts,omitempty"`
	// Legacy v1 field read only during migration into Accounts["main"].
	Cursors map[string]WatchCursor `json:"cursors,omitempty"`
}

// WatchAccountState holds all cursors for one named account.
type WatchAccountState struct {
	Cursors map[string]WatchCursor `json:"cursors"`
}

// WatchState persists per-(bot, session) cursors for one account across watch runs.
type WatchState struct {
	Version int                    `json:"version"`
	Cursors map[string]WatchCursor `json:"cursors"`
}

// WatchCursor tracks the last seen transcript position for one bot session.
type WatchCursor struct {
	BotName         string   `json:"bot_name,omitempty"`
	AgentID         string   `json:"agent_id"`
	SessionID       string   `json:"session_id"`
	Generation      uint32   `json:"generation"`
	LastSeq         uint64   `json:"last_seq"`
	AfterUpdatedSeq uint64   `json:"after_updated_seq,omitempty"`
	LastEntryID     string   `json:"last_entry_id,omitempty"`
	LastTsMs        int64    `json:"last_ts_ms,omitempty"`
	RecentKeys      []string `json:"recent_keys,omitempty"`
	UpdatedAt       string   `json:"updated_at,omitempty"`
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

func loadWatchStateFileLocked(path string) (WatchStateFile, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return WatchStateFile{
				Version:  2,
				Accounts: make(map[string]WatchAccountState),
			}, false, nil
		}
		return WatchStateFile{}, false, fmt.Errorf("read watch state %s: %w", path, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return WatchStateFile{
			Version:  2,
			Accounts: make(map[string]WatchAccountState),
		}, false, nil
	}
	var file WatchStateFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return WatchStateFile{}, false, fmt.Errorf("parse watch state %s: %w", path, err)
	}

	migrated := false
	if file.Accounts == nil && (file.Version < 2 || len(file.Cursors) > 0) {
		file.Accounts = make(map[string]WatchAccountState)
		if len(file.Cursors) > 0 {
			file.Accounts[defaultWatchAccount] = WatchAccountState{
				Cursors: file.Cursors,
			}
		}
		file.Cursors = nil
		file.Version = 2
		migrated = true
	} else {
		if file.Version < 2 {
			file.Version = 2
			migrated = true
		}
		if file.Accounts == nil {
			file.Accounts = make(map[string]WatchAccountState)
		}
	}
	for acct, st := range file.Accounts {
		if st.Cursors == nil {
			st.Cursors = make(map[string]WatchCursor)
			file.Accounts[acct] = st
		}
	}
	return file, migrated, nil
}

func resolveWatchAccountKey(opts Options) string {
	if key := strings.TrimSpace(opts.WatchKey); key != "" {
		return key
	}
	if acct := strings.TrimSpace(opts.Account); acct != "" {
		return acct
	}
	if env := strings.TrimSpace(os.Getenv("GROKBOT_AUTH_FILE")); env != "" {
		cleanEnv := filepath.Clean(env)
		if accPath, err := opts.accountsPath(); err == nil {
			if known, err := auth.KnownAccountsMap(accPath); err == nil {
				for _, name := range auth.SortedAccountNames(known) {
					if filepath.Clean(known[name]) == cleanEnv {
						return name
					}
				}
			}
		}
		sum := sha256.Sum256([]byte(cleanEnv))
		return "file:" + hex.EncodeToString(sum[:8])
	}
	return defaultWatchAccount
}

func loadWatchStateForAccount(path, accountKey string) (WatchState, error) {
	if strings.TrimSpace(accountKey) == "" {
		accountKey = defaultWatchAccount
	}
	watchStateMu.Lock()
	defer watchStateMu.Unlock()

	file, migrated, err := loadWatchStateFileLocked(path)
	if err != nil {
		return WatchState{}, err
	}
	if migrated {
		if err := writeAtomicJSON0600(path, file); err != nil {
			return WatchState{}, err
		}
	}
	cursors := make(map[string]WatchCursor)
	if acctState, ok := file.Accounts[accountKey]; ok {
		for k, v := range acctState.Cursors {
			cursors[k] = v
		}
	}
	return WatchState{
		Version: file.Version,
		Cursors: cursors,
	}, nil
}

func saveWatchStateForAccount(path, accountKey string, st WatchState) error {
	if strings.TrimSpace(accountKey) == "" {
		accountKey = defaultWatchAccount
	}
	watchStateMu.Lock()
	defer watchStateMu.Unlock()

	file, _, err := loadWatchStateFileLocked(path)
	if err != nil {
		return err
	}
	cursors := make(map[string]WatchCursor, len(st.Cursors))
	for k, v := range st.Cursors {
		cursors[k] = v
	}
	file.Version = 2
	file.Cursors = nil
	file.Accounts[accountKey] = WatchAccountState{
		Cursors: cursors,
	}
	return writeAtomicJSON0600(path, file)
}

func loadWatchState(path string) (WatchState, error) {
	return loadWatchStateForAccount(path, defaultWatchAccount)
}

func saveWatchState(path string, st WatchState) error {
	if st.Version == 1 {
		if st.Cursors == nil {
			st.Cursors = make(map[string]WatchCursor)
		}
		watchStateMu.Lock()
		defer watchStateMu.Unlock()
		return writeAtomicJSON0600(path, st)
	}
	return saveWatchStateForAccount(path, defaultWatchAccount, st)
}

func runWatch(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or ID to watch (default: all bots)")
	intervalSec := fs.Int("interval", defaultWatchIntervalSec, "Polling interval in seconds")
	once := fs.Bool("once", false, "Poll once (or read one stream) and exit")
	streamMode := fs.Bool("stream", false, "Use WatchGrokBotTranscripts server-streaming RPC")
	jsonOut := fs.Bool("json", false, "Emit one JSON object per line")
	fromStart := fs.Bool("from-start", false, "Emit existing history on first run for a bot")
	includeTeam := fs.Bool("include-team", false, "Include team bots when --bot is not specified")
	showAll := fs.Bool("all", false, "Include entries with empty text")
	watchKey := fs.String("watch-key", "", "Watch-state namespace override (independent cursors, e.g. for notify listeners)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*watchKey) != "" {
		opts.WatchKey = *watchKey
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(opts.stderr(), "usage: gbot-go watch [--stream] [--bot <name>] [--interval <seconds>] [--once] [--json] [--from-start]")
		return 2
	}
	if !*streamMode && *intervalSec <= 0 && opts.WatchInterval <= 0 {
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

	accountKey := resolveWatchAccountKey(opts)
	state, err := loadWatchStateForAccount(statePath, accountKey)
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
		accountKey:  accountKey,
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

	if *streamMode {
		return runStreamWatch(ctx, cfg, *once, opts.StreamBackoff)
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
	accountKey  string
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

func ensureAgentWatchSession(ctx context.Context, client *grokbot.Client, agent grokbot.Agent) (string, error) {
	if agent.Kind == "ROOM" {
		return client.EnsureRoomSession(ctx, agent.AgentID, agent.ViewerSessionID)
	}
	return client.EnsureSession(ctx, agent.AgentID)
}

func pollAgentWatch(ctx context.Context, cfg watchConfig, agent grokbot.Agent) error {
	sessionID, err := ensureAgentWatchSession(ctx, cfg.client, agent)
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
		nextCur := advanceCursor(WatchCursor{}, false, botName, agent.AgentID, sessionID, page.Generation, page.Entries, nil, cfg.now())
		cfg.state.Cursors[key] = nextCur
		return saveWatchStateForAccount(cfg.statePath, cfg.accountKey, *cfg.state)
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
	newEntries := filterUnseenEntries(cur, exists, genChanged, page.Entries)
	emitFilteredWatchEntries(cfg, botName, agent.AgentID, sessionID, page.Generation, newEntries)

	if !exists || len(newEntries) > 0 || genChanged || cur.BotName != botName {
		nextCur := advanceCursor(cur, exists && !genChanged, botName, agent.AgentID, sessionID, page.Generation, page.Entries, nil, cfg.now())
		cfg.state.Cursors[key] = nextCur
		return saveWatchStateForAccount(cfg.statePath, cfg.accountKey, *cfg.state)
	}
	return nil
}

func filterUnseenEntries(cur WatchCursor, exists, genChanged bool, entries []grokbot.TranscriptEntry) []grokbot.TranscriptEntry {
	recentSet := make(map[string]struct{}, len(cur.RecentKeys))
	if exists && !genChanged {
		for _, k := range cur.RecentKeys {
			recentSet[k] = struct{}{}
		}
	}

	var out []grokbot.TranscriptEntry
	for _, e := range entries {
		if !exists || genChanged {
			out = append(out, e)
			continue
		}
		if e.Seq > 0 {
			if e.Seq > cur.LastSeq {
				out = append(out, e)
			}
			continue
		}
		// Fallback for unsequenced entries (Seq == 0): EntryID or content fingerprint.
		if cur.LastSeq == 0 {
			fp := entryFingerprint(e)
			if _, seen := recentSet[fp]; !seen {
				out = append(out, e)
			}
		}
	}
	return out
}

func emitFilteredWatchEntries(cfg watchConfig, botName, agentID, sessionID string, gen uint32, entries []grokbot.TranscriptEntry) {
	for _, raw := range entries {
		pub := grokbot.ExtractPublicEntry(raw)
		if !cfg.showAll && strings.TrimSpace(pub.Text) == "" {
			continue
		}
		emitWatchEvent(cfg.stdout, cfg.jsonOut, botName, agentID, sessionID, gen, pub)
	}
}

func advanceCursor(prev WatchCursor, keepPrior bool, botName, agentID, sessionID string, gen uint32, entries []grokbot.TranscriptEntry, deletes []grokbot.TranscriptEntryDelete, now time.Time) WatchCursor {
	cur := WatchCursor{
		BotName:    botName,
		AgentID:    agentID,
		SessionID:  sessionID,
		Generation: gen,
		UpdatedAt:  now.UTC().Format(time.RFC3339),
	}
	if keepPrior {
		cur.LastSeq = prev.LastSeq
		cur.AfterUpdatedSeq = prev.AfterUpdatedSeq
		cur.LastEntryID = prev.LastEntryID
		cur.LastTsMs = prev.LastTsMs
		cur.RecentKeys = append([]string(nil), prev.RecentKeys...)
	}

	recentSeen := make(map[string]struct{}, len(cur.RecentKeys))
	for _, k := range cur.RecentKeys {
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
		if e.UpdatedSeq > cur.AfterUpdatedSeq {
			cur.AfterUpdatedSeq = e.UpdatedSeq
		}
		if e.Seq == 0 {
			fp := entryFingerprint(e)
			if _, ok := recentSeen[fp]; !ok {
				recentSeen[fp] = struct{}{}
				cur.RecentKeys = append(cur.RecentKeys, fp)
			}
		}
	}
	for _, d := range deletes {
		if d.UpdatedSeq > cur.AfterUpdatedSeq {
			cur.AfterUpdatedSeq = d.UpdatedSeq
		}
	}

	if len(cur.RecentKeys) > maxWatchRecentKeys {
		cur.RecentKeys = cur.RecentKeys[len(cur.RecentKeys)-maxWatchRecentKeys:]
	}
	return cur
}

func runStreamWatch(ctx context.Context, cfg watchConfig, once bool, baseBackoff time.Duration) int {
	agentNames := make(map[string]string)
	for _, c := range cfg.state.Cursors {
		if c.AgentID != "" && strings.TrimSpace(c.BotName) != "" {
			agentNames[c.AgentID] = c.BotName
		}
	}
	if cfg.fixedAgent != nil {
		agentNames[cfg.fixedAgent.AgentID] = agentDisplayName(*cfg.fixedAgent)
	} else if agents, err := cfg.client.ListAgents(ctx, cfg.includeTeam); err == nil {
		for _, a := range agents {
			agentNames[a.AgentID] = agentDisplayName(a)
		}
	} else if ctx.Err() != nil {
		return 0
	} else {
		fmt.Fprintf(cfg.stderr, "watch: list bots: %v\n", err)
	}

	initBackoff := baseBackoff
	if initBackoff <= 0 {
		initBackoff = defaultStreamBackoff
	}
	maxBackoff := maxStreamBackoff
	if initBackoff > maxBackoff {
		maxBackoff = initBackoff
	}
	backoff := initBackoff

	for {
		if ctx.Err() != nil {
			return 0
		}
		receivedData, err := runStreamOnce(ctx, cfg, agentNames, once)
		if ctx.Err() != nil {
			return 0
		}
		if once {
			if err != nil {
				fmt.Fprintf(cfg.stderr, "watch: %v\n", err)
				return 1
			}
			return 0
		}
		if err != nil {
			fmt.Fprintf(cfg.stderr, "watch: stream error: %v\n", err)
		}
		if receivedData {
			backoff = initBackoff
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return 0
		case <-timer.C:
		}
		if !receivedData {
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}
}

func runStreamOnce(ctx context.Context, cfg watchConfig, agentNames map[string]string, once bool) (bool, error) {
	req := buildWatchStreamRequest(cfg)
	streamCtx, streamCancel := context.WithCancel(ctx)
	defer streamCancel()

	var mu sync.Mutex
	var lifetimeTimer *time.Timer
	var lifetimeExpired bool
	defer func() {
		mu.Lock()
		if lifetimeTimer != nil {
			lifetimeTimer.Stop()
		}
		mu.Unlock()
	}()

	receivedData := false
	err := cfg.client.WatchTranscripts(streamCtx, req, func(frame grokbot.TranscriptWatchFrame) error {
		switch frame.Kind {
		case "connected":
			if !once && frame.Connected != nil && frame.Connected.AbsoluteLifetimeMs > 0 {
				d := streamLifetimeTimeout(frame.Connected.AbsoluteLifetimeMs)
				mu.Lock()
				if lifetimeTimer != nil {
					lifetimeTimer.Stop()
				}
				lifetimeTimer = time.AfterFunc(d, func() {
					mu.Lock()
					lifetimeExpired = true
					mu.Unlock()
					streamCancel()
				})
				mu.Unlock()
			}
		case "heartbeat":
			return nil
		case "roster_changed":
			if frame.RosterChanged != nil && frame.RosterChanged.Agent != nil {
				a := *frame.RosterChanged.Agent
				if a.AgentID != "" {
					agentNames[a.AgentID] = agentDisplayName(a)
				}
			}
		case "turn_failed":
			if frame.TurnFailed != nil {
				tf := frame.TurnFailed
				if cfg.fixedAgent != nil && tf.AgentID != cfg.fixedAgent.AgentID {
					return nil
				}
				botName := streamBotName(agentNames, cfg.state, tf.AgentID)
				fmt.Fprintf(cfg.stderr, "watch [%s]: turn failed [%s]: %s\n", botName, tf.Code, tf.Summary)
			}
		case "cleared":
			if frame.Cleared != nil {
				c := *frame.Cleared
				if cfg.fixedAgent != nil && c.AgentID != cfg.fixedAgent.AgentID {
					return nil
				}
				receivedData = true
				botName := streamBotName(agentNames, cfg.state, c.AgentID)
				key := cursorKey(c.AgentID, c.SessionID)
				cfg.state.Cursors[key] = WatchCursor{
					BotName:    botName,
					AgentID:    c.AgentID,
					SessionID:  c.SessionID,
					Generation: c.NewGeneration,
					UpdatedAt:  cfg.now().UTC().Format(time.RFC3339),
				}
				if err := saveWatchStateForAccount(cfg.statePath, cfg.accountKey, *cfg.state); err != nil {
					return err
				}
			}
		case "cursor_too_old":
			if frame.CursorTooOld != nil {
				c := *frame.CursorTooOld
				if cfg.fixedAgent != nil && c.AgentID != cfg.fixedAgent.AgentID {
					return nil
				}
				receivedData = true
				if err := handleStreamCursorTooOld(streamCtx, cfg, agentNames, c); err != nil {
					return err
				}
			}
		case "rows":
			if frame.Rows != nil {
				r := *frame.Rows
				if cfg.fixedAgent != nil && r.AgentID != cfg.fixedAgent.AgentID {
					return nil
				}
				receivedData = true
				if err := handleStreamRows(cfg, agentNames, r); err != nil {
					return err
				}
			}
		}
		return nil
	})
	mu.Lock()
	expired := lifetimeExpired
	mu.Unlock()
	if expired && ctx.Err() == nil {
		return receivedData, nil
	}
	return receivedData, err
}

func buildWatchStreamRequest(cfg watchConfig) grokbot.WatchTranscriptsRequest {
	includeUnlisted := cfg.includeTeam || cfg.fixedAgent != nil
	req := grokbot.WatchTranscriptsRequest{
		IncludeUnlistedAgents: &includeUnlisted,
		InlineBodyMaxBytes:    watchInlineBodyMaxBytes,
	}
	keys := make([]string, 0, len(cfg.state.Cursors))
	for k, c := range cfg.state.Cursors {
		if cfg.fixedAgent != nil && c.AgentID != cfg.fixedAgent.AgentID {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c := cfg.state.Cursors[k]
		req.Cursors = append(req.Cursors, grokbot.TranscriptCursor{
			AgentID:         c.AgentID,
			Generation:      c.Generation,
			AfterUpdatedSeq: c.AfterUpdatedSeq,
			SessionID:       c.SessionID,
		})
	}
	return req
}

func streamLifetimeTimeout(lifetimeMs int64) time.Duration {
	slackMs := lifetimeMs / 10
	if slackMs < 500 {
		slackMs = 500
	}
	if slackMs > 5000 {
		slackMs = 5000
	}
	effectiveMs := lifetimeMs - slackMs
	if effectiveMs < 1000 {
		effectiveMs = 1000
	}
	return time.Duration(effectiveMs) * time.Millisecond
}

func streamBotName(agentNames map[string]string, state *WatchState, agentID string) string {
	if name := strings.TrimSpace(agentNames[agentID]); name != "" {
		return name
	}
	if state != nil {
		for _, c := range state.Cursors {
			if c.AgentID == agentID && strings.TrimSpace(c.BotName) != "" {
				return c.BotName
			}
		}
	}
	return agentID
}

func handleStreamRows(cfg watchConfig, agentNames map[string]string, rows grokbot.TranscriptWatchRows) error {
	key := cursorKey(rows.AgentID, rows.SessionID)
	cur, exists := cfg.state.Cursors[key]
	botName := streamBotName(agentNames, cfg.state, rows.AgentID)
	genChanged := exists && rows.Generation != cur.Generation

	suppressEmit := !exists && !cfg.fromStart && rows.Replay
	if !suppressEmit {
		newEntries := filterUnseenEntries(cur, exists, genChanged, rows.Entries)
		emitFilteredWatchEntries(cfg, botName, rows.AgentID, rows.SessionID, rows.Generation, newEntries)
	}

	nextCur := advanceCursor(cur, exists && !genChanged, botName, rows.AgentID, rows.SessionID, rows.Generation, rows.Entries, rows.Deletes, cfg.now())
	cfg.state.Cursors[key] = nextCur
	return saveWatchStateForAccount(cfg.statePath, cfg.accountKey, *cfg.state)
}

func handleStreamCursorTooOld(ctx context.Context, cfg watchConfig, agentNames map[string]string, c grokbot.TranscriptWatchCursorTooOld) error {
	page, err := cfg.client.ListTranscriptEntries(ctx, c.AgentID, c.SessionID, watchPageSize, nil)
	if err != nil {
		return err
	}
	key := cursorKey(c.AgentID, c.SessionID)
	cur, exists := cfg.state.Cursors[key]
	botName := streamBotName(agentNames, cfg.state, c.AgentID)
	genChanged := exists && page.Generation != cur.Generation

	if exists || cfg.fromStart {
		newEntries := filterUnseenEntries(cur, exists, genChanged, page.Entries)
		emitFilteredWatchEntries(cfg, botName, c.AgentID, c.SessionID, page.Generation, newEntries)
	}

	nextCur := advanceCursor(cur, exists && !genChanged, botName, c.AgentID, c.SessionID, page.Generation, page.Entries, nil, cfg.now())
	cfg.state.Cursors[key] = nextCur
	return saveWatchStateForAccount(cfg.statePath, cfg.accountKey, *cfg.state)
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
