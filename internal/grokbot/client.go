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

	"gbot-go/internal/auth"
	"gbot-go/internal/connect"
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

// ResolveAgent finds a single bot by exact name, case-insensitive name, or ID.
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
	var fold []Agent
	for _, a := range agents {
		if a.Name == target {
			exact = append(exact, a)
		} else if strings.EqualFold(a.Name, target) {
			fold = append(fold, a)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return Agent{}, ambiguousAgentErr(target, exact)
	}
	if len(fold) == 1 {
		return fold[0], nil
	}
	if len(fold) > 1 {
		return Agent{}, ambiguousAgentErr(target, fold)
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

	var omitted []string
	seen := make(map[string]struct{})
	for _, e := range page.Entries {
		if e.BodyOmitted && e.BlobHash != "" {
			if _, ok := seen[e.BlobHash]; !ok {
				seen[e.BlobHash] = struct{}{}
				omitted = append(omitted, e.BlobHash)
			}
		}
	}
	if len(omitted) > 0 {
		blobs, err := c.fetchBlobs(ctx, omitted)
		if err == nil {
			for i := range page.Entries {
				e := &page.Entries[i]
				if e.BodyOmitted && e.BlobHash != "" {
					if data, ok := blobs[e.BlobHash]; ok {
						e.BodyRaw = data
						e.BodyOmitted = false
					}
				}
			}
		}
	}

	sort.SliceStable(page.Entries, func(i, j int) bool {
		return page.Entries[i].Seq < page.Entries[j].Seq
	})
	return page, nil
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
	out := make(map[string][]byte, len(insts))
	for _, inst := range insts {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, inst.URL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("fetch blob %s: HTTP %d", inst.RelPath, resp.StatusCode)
		}
		out[inst.RelPath] = data
	}
	return out, nil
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
				out.Text = firstNonEmptyString(obj, "text", "content", "prompt")
				out.Role = firstNonEmptyString(obj, "role", "author", "from")

				if msg, ok := obj["message"].(map[string]any); ok {
					if out.Text == "" {
						out.Text = firstNonEmptyString(msg, "content", "text")
					}
					if out.Role == "" {
						out.Role = firstNonEmptyString(msg, "role", "author", "from")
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
		out.Text = "[omitted body: " + e.BlobHash + "]"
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
