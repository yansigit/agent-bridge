package grokbot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
)

// RefusalError is returned when the Grok Bot harness refuses a send.
type RefusalError struct {
	FailureCode string
	Message     string
}

func (e *RefusalError) Error() string {
	if e.FailureCode != "" {
		return fmt.Sprintf("send refused [%s]: %s", e.FailureCode, e.Message)
	}
	return fmt.Sprintf("send refused: %s", e.Message)
}

// SendReceipt summarizes a successful SendGrokBotUserMessage call.
type SendReceipt struct {
	MessageID  string `json:"message_id"`
	Dispatched bool   `json:"dispatched"`
	Delivery   string `json:"delivery"`
	WorkflowID string `json:"workflow_id,omitempty"`
}

// Client wraps a Connect-RPC transport with typed Grok Bot messaging methods.
type Client struct {
	RPC  *connect.Client
	HTTP *http.Client
	Now  func() time.Time
}

// NewClient creates a Grok Bot client using the given Connect transport.
func NewClient(rpc *connect.Client) *Client {
	httpClient := rpc.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{
		RPC:  rpc,
		HTTP: httpClient,
		Now:  time.Now,
	}
}

// ListAgents calls GrokBotService/ListGrokBotAgents.
func (c *Client) ListAgents(ctx context.Context, includeTeam bool) ([]Agent, error) {
	req := ListAgentsRequest{}
	if includeTeam {
		v := true
		req.IncludeTeamAgents = &v
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotAgents", req.MarshalProto())
	if err != nil {
		return nil, err
	}
	return unmarshalListAgentsResponse(raw)
}

const agentTitleSep = " · "

func matchesTitleBase(storedName, query string, fold bool) bool {
	if !fold {
		return strings.HasPrefix(storedName, query+agentTitleSep)
	}
	if strings.HasPrefix(storedName, query+agentTitleSep) {
		return true
	}
	rest := storedName
	offset := 0
	for {
		idx := strings.Index(rest, agentTitleSep)
		if idx < 0 {
			return false
		}
		if strings.EqualFold(storedName[:offset+idx], query) {
			return true
		}
		step := idx + len(agentTitleSep)
		offset += step
		rest = rest[step:]
	}
}

// ResolveAgent finds a single bot by exact name, title-suffixed base name ("<query> · <title>"),
// case-insensitive name, or ID.
func (c *Client) ResolveAgent(ctx context.Context, nameOrID string) (Agent, error) {
	target := strings.TrimSpace(nameOrID)
	if target == "" {
		return Agent{}, errors.New("bot name is required")
	}
	agents, err := c.ListAgents(ctx, true)
	if err != nil {
		return Agent{}, err
	}

	var exact []Agent
	var titleExact []Agent
	var fold []Agent
	var titleFold []Agent
	for _, a := range agents {
		switch {
		case a.Name == target:
			exact = append(exact, a)
		case matchesTitleBase(a.Name, target, false):
			titleExact = append(titleExact, a)
		case strings.EqualFold(a.Name, target):
			fold = append(fold, a)
		case matchesTitleBase(a.Name, target, true):
			titleFold = append(titleFold, a)
		}
	}
	for _, group := range [][]Agent{exact, titleExact, fold, titleFold} {
		if len(group) == 1 {
			return group[0], nil
		}
		if len(group) > 1 {
			return Agent{}, ambiguousAgentErr(target, group)
		}
	}

	for _, a := range agents {
		if a.AgentID == target || a.ID == target {
			return a, nil
		}
	}
	return Agent{}, fmt.Errorf("bot not found: %q", target)
}

func ambiguousAgentErr(name string, matches []Agent) error {
	ids := make([]string, 0, len(matches))
	for _, a := range matches {
		ids = append(ids, a.AgentID)
	}
	return fmt.Errorf("multiple bots named %q (%s); specify an agent_id instead", name, strings.Join(ids, ", "))
}

// ListAgentSessions calls GrokBotService/ListGrokBotAgentSessions.
func (c *Client) ListAgentSessions(ctx context.Context, agentID string) ([]Session, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotAgentSessions", marshalListSessionsRequest(agentID))
	if err != nil {
		return nil, err
	}
	return unmarshalListSessionsResponse(raw)
}

// EnsureSession mirrors ChatSession._ensure_session in grokbot/chat.py:
// picks the MAIN session if present, else the first session, else "".
func (c *Client) EnsureSession(ctx context.Context, agentID string) (string, error) {
	sessions, err := c.ListAgentSessions(ctx, agentID)
	if err != nil {
		return "", err
	}
	for _, s := range sessions {
		if s.Kind == "MAIN" {
			return s.SessionID, nil
		}
	}
	if len(sessions) > 0 {
		return sessions[0].SessionID, nil
	}
	return "", nil
}

// SendMessage calls GrokBotService/SendGrokBotUserMessage (fire-and-forget).
func (c *Client) SendMessage(ctx context.Context, agentID, sessionID, text, messageID string) (SendReceipt, error) {
	if strings.TrimSpace(messageID) == "" {
		var err error
		messageID, err = auth.NewUUIDv4()
		if err != nil {
			return SendReceipt{}, err
		}
	}
	nowFn := c.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	req := SendUserMessageRequest{
		AgentID:   agentID,
		MessageID: messageID,
		Text:      text,
		SentAtMs:  nowFn().UnixMilli(),
		IsFork:    false,
		Source:    ClientSurfaceDesktop,
		SessionID: sessionID,
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "SendGrokBotUserMessage", req.MarshalProto())
	if err != nil {
		return SendReceipt{}, err
	}
	resp, err := unmarshalSendUserMessageResponse(raw)
	if err != nil {
		return SendReceipt{}, err
	}
	if resp.Refusal != nil && (resp.Refusal.FailureCode != "" || resp.Refusal.Message != "") {
		msg := resp.Refusal.Message
		if msg == "" {
			msg = "send refused"
		}
		return SendReceipt{}, &RefusalError{
			FailureCode: resp.Refusal.FailureCode,
			Message:     msg,
		}
	}
	if resp.Delivery == "REFUSED" {
		return SendReceipt{}, &RefusalError{
			FailureCode: "REFUSED",
			Message:     "send refused",
		}
	}
	return SendReceipt{
		MessageID:  messageID,
		Dispatched: resp.Dispatched,
		Delivery:   resp.Delivery,
		WorkflowID: resp.WorkflowID,
	}, nil
}

// GetSendStatus calls GrokBotService/GetGrokBotSendStatus.
func (c *Client) GetSendStatus(ctx context.Context, agentID, sessionID, messageID string) (SendStatus, error) {
	req := GetSendStatusRequest{
		AgentID:   agentID,
		MessageID: messageID,
		SessionID: sessionID,
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "GetGrokBotSendStatus", req.MarshalProto())
	if err != nil {
		return SendStatus{}, err
	}
	st, err := unmarshalGetSendStatusResponse(raw)
	if err != nil {
		return SendStatus{}, err
	}
	st.MessageID = messageID
	st.AgentID = agentID
	st.SessionID = sessionID
	return st, nil
}

// ListUserComputers calls GrokBotService/ListGrokBotUserComputers.
func (c *Client) ListUserComputers(ctx context.Context) ([]UserComputerPresence, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotUserComputers", nil)
	if err != nil {
		return nil, err
	}
	return unmarshalListUserComputersResponse(raw)
}

// GetSandBoxRunState calls GrokBotService/GetSandBoxRunState (read-only).
func (c *Client) GetSandBoxRunState(ctx context.Context) (SandBoxRunStateResult, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "GetSandBoxRunState", nil)
	if err != nil {
		return SandBoxRunStateResult{}, err
	}
	return unmarshalGetSandBoxRunStateResponse(raw)
}

// EnsureSandBox calls GrokBotService/EnsureSandBox.
// When wake is false, EnsureSandBoxRequest is sent without wake=true, matching desktop.py.
func (c *Client) EnsureSandBox(ctx context.Context, wake bool) (SandBoxInfo, error) {
	var req EnsureSandBoxRequest
	if wake {
		v := true
		req.Wake = &v
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "EnsureSandBox", req.MarshalProto())
	if err != nil {
		return SandBoxInfo{}, err
	}
	return unmarshalEnsureSandBoxResponse(raw)
}

// ListTranscriptEntries calls GrokBotService/ListGrokBotTranscriptEntries
// and fetches any omitted bodies via GrokBotService/PresignSandBoxStoreReads.
func (c *Client) ListTranscriptEntries(ctx context.Context, agentID, sessionID string, limit uint32, beforeSeq *uint64) (TranscriptPage, error) {
	if limit == 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}
	req := ListTranscriptEntriesRequest{
		AgentID:   agentID,
		SessionID: sessionID,
		Limit:     limit,
		BeforeSeq: beforeSeq,
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotTranscriptEntries", req.MarshalProto())
	if err != nil {
		return TranscriptPage{}, err
	}
	page, err := unmarshalListTranscriptEntriesResponse(raw)
	if err != nil {
		return TranscriptPage{}, err
	}

	fetchErr := c.hydrateOmittedEntries(ctx, page.Entries)

	sort.SliceStable(page.Entries, func(i, j int) bool {
		return page.Entries[i].Seq < page.Entries[j].Seq
	})
	if fetchErr != nil {
		return page, fmt.Errorf("fetch omitted transcript bodies: %w", fetchErr)
	}
	return page, nil
}

func (c *Client) hydrateOmittedEntries(ctx context.Context, entries []TranscriptEntry) error {
	var omitted []string
	seen := make(map[string]struct{})
	for _, e := range entries {
		if e.BodyOmitted && e.BlobHash != "" {
			if _, ok := seen[e.BlobHash]; !ok {
				seen[e.BlobHash] = struct{}{}
				omitted = append(omitted, e.BlobHash)
			}
		}
	}
	if len(omitted) == 0 {
		return nil
	}
	blobs, fetchErr := c.fetchBlobs(ctx, omitted)
	for i := range entries {
		e := &entries[i]
		if e.BodyOmitted && e.BlobHash != "" {
			if data, ok := blobs[e.BlobHash]; ok {
				e.BodyRaw = data
				e.BodyOmitted = false
			}
		}
	}
	return fetchErr
}

// FetchTranscriptSince returns transcript entries in ascending Seq order,
// paging backwards via BeforeSeq if more than one page of entries is needed
// to reach afterSeq (within the same generation) or the start of history.
func (c *Client) FetchTranscriptSince(ctx context.Context, agentID, sessionID string, prevGeneration uint32, afterSeq uint64, pageSize uint32, maxPages int) (TranscriptPage, error) {
	if pageSize == 0 {
		pageSize = 100
	}
	if pageSize > 100 {
		pageSize = 100
	}
	if maxPages <= 0 {
		maxPages = 20
	}

	latest, err := c.ListTranscriptEntries(ctx, agentID, sessionID, pageSize, nil)
	if err != nil {
		return TranscriptPage{}, err
	}
	if len(latest.Entries) == 0 {
		return latest, nil
	}

	sameGen := prevGeneration == latest.Generation
	needOlder := func(earliestSeq uint64, gotLen int) bool {
		if gotLen < int(pageSize) || earliestSeq <= 1 {
			return false
		}
		if sameGen && afterSeq > 0 {
			return earliestSeq > afterSeq+1
		}
		return true
	}

	combined := latest.Entries
	earliestSeq := combined[0].Seq
	lastLen := len(latest.Entries)

	for pages := 1; pages < maxPages && needOlder(earliestSeq, lastLen); pages++ {
		before := earliestSeq
		older, err := c.ListTranscriptEntries(ctx, agentID, sessionID, pageSize, &before)
		if err != nil {
			return TranscriptPage{}, err
		}
		if len(older.Entries) == 0 || older.Generation != latest.Generation {
			break
		}
		var prefix []TranscriptEntry
		for _, e := range older.Entries {
			if e.Seq < earliestSeq {
				prefix = append(prefix, e)
			}
		}
		if len(prefix) == 0 {
			break
		}
		combined = append(prefix, combined...)
		earliestSeq = prefix[0].Seq
		lastLen = len(older.Entries)
	}

	sort.SliceStable(combined, func(i, j int) bool {
		return combined[i].Seq < combined[j].Seq
	})
	latest.Entries = combined
	return latest, nil
}

func (c *Client) fetchBlobs(ctx context.Context, relPaths []string) (map[string][]byte, error) {
	if len(relPaths) == 0 {
		return nil, nil
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "PresignSandBoxStoreReads", marshalPresignReadsRequest(relPaths))
	if err != nil {
		return nil, err
	}
	insts, err := unmarshalPresignReadsResponse(raw)
	if err != nil {
		return nil, err
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}

	out := make(map[string][]byte, len(relPaths))
	seenInst := make(map[string]bool, len(relPaths))
	var errs []error
	for i, inst := range insts {
		relPath := inst.RelPath
		if relPath == "" && len(insts) == len(relPaths) {
			relPath = relPaths[i]
		}
		if relPath == "" {
			errs = append(errs, errors.New("presign response missing rel_path"))
			continue
		}
		seenInst[relPath] = true
		if _, done := out[relPath]; done {
			continue
		}
		if strings.TrimSpace(inst.URL) == "" {
			errs = append(errs, fmt.Errorf("presign blob %s: empty URL", relPath))
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, inst.URL, nil)
		if err != nil {
			errs = append(errs, fmt.Errorf("presign blob %s: %w", relPath, err))
			continue
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			errs = append(errs, fmt.Errorf("fetch blob %s: %w", relPath, err))
			continue
		}
		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			errs = append(errs, fmt.Errorf("read blob %s: %w", relPath, readErr))
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			errs = append(errs, fmt.Errorf("fetch blob %s: HTTP %d", relPath, resp.StatusCode))
			continue
		}
		out[relPath] = data
	}

	for _, rp := range relPaths {
		if !seenInst[rp] {
			errs = append(errs, fmt.Errorf("presign blob %s: missing read instruction", rp))
		}
	}

	return out, errors.Join(errs...)
}

// PublicEntry is the normalized view of a transcript entry, matching grokbot_mcp/serialize.py.
type PublicEntry struct {
	Seq       uint64 `json:"seq"`
	EntryID   string `json:"entry_id,omitempty"`
	EntryKind string `json:"entry_kind"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	TsMs      int64  `json:"ts_ms,omitempty"`
	Widget    string `json:"widget,omitempty"`
}

// ExtractPublicEntry decodes a TranscriptEntry body into sender role and display text.
func ExtractPublicEntry(e TranscriptEntry) PublicEntry {
	out := PublicEntry{
		Seq:       e.Seq,
		EntryID:   e.EntryID,
		EntryKind: e.EntryKind,
	}

	raw := strings.TrimSpace(string(e.BodyRaw))
	if raw != "" {
		if raw[0] == '{' || raw[0] == '[' {
			var obj map[string]any
			if err := json.Unmarshal([]byte(raw), &obj); err == nil && obj != nil {
				out.TsMs = extractTsMs(obj)
				out.Text = extractTextField(obj, "text", "content", "prompt")
				out.Role = firstNonEmptyString(obj, "role", "author", "from", "speaker_name", "sender")

				if msg, ok := obj["message"].(map[string]any); ok {
					if out.Text == "" {
						out.Text = extractTextField(msg, "content", "text")
					}
					if out.Role == "" {
						out.Role = firstNonEmptyString(msg, "role", "author", "from", "speaker_name", "sender")
					}
					if out.TsMs == 0 {
						out.TsMs = extractTsMs(msg)
					}
					if w, ok := msg["widget"].(map[string]any); ok {
						wKind := firstNonEmptyString(w, "type", "kind")
						if wKind == "" {
							wKind = "widget"
						}
						wPrompt := firstNonEmptyString(w, "prompt", "helpText")
						out.Widget = wKind
						if out.Text == "" && wPrompt != "" {
							out.Text = fmt.Sprintf("[widget:%s] %s", wKind, wPrompt)
						}
					} else if strings.EqualFold(firstNonEmptyString(msg, "type"), "widget") {
						wKind := firstNonEmptyString(msg, "kind", "type")
						wPrompt := firstNonEmptyString(msg, "prompt", "helpText")
						out.Widget = wKind
						if out.Text == "" && wPrompt != "" {
							out.Text = fmt.Sprintf("[widget:%s] %s", wKind, wPrompt)
						}
					}
				}

				if out.Widget == "" && strings.Contains(strings.ToLower(e.EntryKind), "form") {
					out.Widget = e.EntryKind
					if p := firstNonEmptyString(obj, "prompt"); p != "" && out.Text == "" {
						out.Text = fmt.Sprintf("[widget:%s] %s", e.EntryKind, p)
					}
				}

				if out.Text == "" && e.EntryKind == "user-attachment" {
					if name := firstNonEmptyString(obj, "filename", "name"); name != "" {
						out.Text = "Attachment: " + name
					}
				}
			} else {
				out.Text = raw
			}
		} else {
			out.Text = raw
		}
	} else if e.BodyOmitted {
		if e.BlobHash != "" {
			out.Text = "[omitted body: " + e.BlobHash + "]"
		} else {
			out.Text = "[omitted body]"
		}
	}

	if out.Role == "" {
		lk := strings.ToLower(e.EntryKind)
		switch {
		case lk == "message" || strings.Contains(lk, "user"):
			out.Role = "user"
		case lk == "send-message" || strings.Contains(lk, "assistant") || strings.Contains(lk, "agent"):
			out.Role = "assistant"
		}
	}
	if strings.EqualFold(out.Role, "human") {
		out.Role = "user"
	}
	return out
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func extractTextField(m map[string]any, keys ...string) string {
	if s := firstNonEmptyString(m, keys...); s != "" {
		return s
	}
	for _, k := range keys {
		parts, ok := m[k].([]any)
		if !ok {
			continue
		}
		var chunks []string
		for _, item := range parts {
			switch p := item.(type) {
			case string:
				if p != "" {
					chunks = append(chunks, p)
				}
			case map[string]any:
				if t := firstNonEmptyString(p, "text", "content"); t != "" {
					chunks = append(chunks, t)
				}
			}
		}
		if len(chunks) > 0 {
			return strings.Join(chunks, "\n")
		}
	}
	return ""
}

func extractTsMs(m map[string]any) int64 {
	for _, k := range []string{"timestampMs", "timestamp_ms", "ts", "timestamp", "created_at_ms", "sent_at_ms"} {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		var n float64
		switch t := v.(type) {
		case float64:
			n = t
		case int64:
			n = float64(t)
		case json.Number:
			var err error
			n, err = t.Float64()
			if err != nil {
				continue
			}
		default:
			continue
		}
		if n <= 0 {
			continue
		}
		if n > 1e12 {
			return int64(n)
		}
		return int64(n * 1000)
	}
	return 0
}
