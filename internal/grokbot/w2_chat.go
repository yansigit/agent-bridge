package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

// EmailDraft maps to aiserver.v1.GrokBotEmailDraft.
type EmailDraft struct {
	From    string   `json:"from"`
	To      []string `json:"to,omitempty"`
	Cc      []string `json:"cc,omitempty"`
	Subject string   `json:"subject"`
	Body    string   `json:"body"`
}

// SlackDraft maps to aiserver.v1.GrokBotSlackDraft.
type SlackDraft struct {
	Workspace *string `json:"workspace,omitempty"`
	Target    string  `json:"target"`
	Thread    *string `json:"thread,omitempty"`
	Body      string  `json:"body"`
}

// InterruptResult maps to aiserver.v1.InterruptGrokBotAgentRunResponse.
type InterruptResult struct {
	HadActiveRun bool `json:"had_active_run"`
}

func marshalGrokBotEmailDraft(d EmailDraft) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, d.From)
	for _, to := range d.To {
		b = wire.AppendStringField(b, 2, to)
	}
	for _, cc := range d.Cc {
		b = wire.AppendStringField(b, 3, cc)
	}
	b = wire.AppendStringField(b, 4, d.Subject)
	b = wire.AppendStringField(b, 5, d.Body)
	return b
}

func marshalGrokBotSlackDraft(d SlackDraft) []byte {
	var b []byte
	if d.Workspace != nil {
		b = wire.AppendOptionalStringField(b, 1, *d.Workspace)
	}
	b = wire.AppendStringField(b, 2, d.Target)
	if d.Thread != nil {
		b = wire.AppendOptionalStringField(b, 3, *d.Thread)
	}
	b = wire.AppendStringField(b, 4, d.Body)
	return b
}

// --- ReactToGrokBotMessage ---

func marshalReactToGrokBotMessageRequest(agentID, entryID, emoji, sessionID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, entryID)
	b = wire.AppendStringField(b, 3, emoji)
	b = wire.AppendStringField(b, 4, sessionID)
	return b
}

// unmarshalReactToGrokBotMessageResponse decodes a response whose only field is
// an optional refusal (field 1). There is no explicit accepted flag: a present
// refusal means the reaction was rejected, so Accepted is true only when the
// refusal field is absent.
func unmarshalReactToGrokBotMessageResponse(data []byte) (AckResult, error) {
	var out AckResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				hr, err := unmarshalHarnessRefusal(f.Bytes)
				if err != nil {
					return err
				}
				out.Refusal = &hr
			}
		}
		return nil
	})
	out.Accepted = out.Refusal == nil
	return out, err
}

// ReactToMessage calls GrokBotService/ReactToGrokBotMessage.
func (c *Client) ReactToMessage(ctx context.Context, agentID, sessionID, entryID, emoji string) (AckResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AckResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(entryID) == "" {
		return AckResult{}, errors.New("entry_id is required")
	}
	if strings.TrimSpace(emoji) == "" {
		return AckResult{}, errors.New("emoji is required")
	}
	req := marshalReactToGrokBotMessageRequest(agentID, entryID, emoji, sessionID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ReactToGrokBotMessage", req)
	if err != nil {
		return AckResult{}, err
	}
	out, err := unmarshalReactToGrokBotMessageResponse(raw)
	if err != nil {
		return AckResult{}, decodeRPCErr("ReactToGrokBotMessage", err)
	}
	return out, nil
}

// --- InterruptGrokBotAgentRun ---

func marshalInterruptGrokBotAgentRunRequest(agentID, reason, sessionID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, reason)
	if sessionID != "" {
		b = wire.AppendOptionalStringField(b, 3, sessionID)
	}
	return b
}

func unmarshalInterruptGrokBotAgentRunResponse(data []byte) (InterruptResult, error) {
	var out InterruptResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.HadActiveRun = f.Varint != 0
		}
		return nil
	})
	return out, err
}

// InterruptRun calls GrokBotService/InterruptGrokBotAgentRun. The session is
// optional: an empty sessionID omits the field entirely.
func (c *Client) InterruptRun(ctx context.Context, agentID, sessionID, reason string) (InterruptResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return InterruptResult{}, errors.New("agent_id is required")
	}
	req := marshalInterruptGrokBotAgentRunRequest(agentID, reason, sessionID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "InterruptGrokBotAgentRun", req)
	if err != nil {
		return InterruptResult{}, err
	}
	out, err := unmarshalInterruptGrokBotAgentRunResponse(raw)
	if err != nil {
		return InterruptResult{}, decodeRPCErr("InterruptGrokBotAgentRun", err)
	}
	return out, nil
}

// --- SendGrokBotDraft ---

func marshalSendGrokBotDraftRequest(agentID, entryID, sessionID string, email *EmailDraft, slack *SlackDraft) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, entryID)
	b = wire.AppendStringField(b, 3, sessionID)
	if email != nil {
		b = wire.AppendOptionalBytesField(b, 4, marshalGrokBotEmailDraft(*email))
	}
	if slack != nil {
		b = wire.AppendOptionalBytesField(b, 5, marshalGrokBotSlackDraft(*slack))
	}
	return b
}

func unmarshalSendGrokBotDraftResponse(data []byte) (AckResult, error) {
	var out AckResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Accepted = f.Varint != 0
		case 2:
			if f.WireType == wire.TypeBytes {
				hr, err := unmarshalHarnessRefusal(f.Bytes)
				if err != nil {
					return err
				}
				out.Refusal = &hr
			}
		}
		return nil
	})
	return out, err
}

// SendDraft calls GrokBotService/SendGrokBotDraft. Exactly one of email or
// slack must be supplied for the request oneof.
func (c *Client) SendDraft(ctx context.Context, agentID, sessionID, entryID string, email *EmailDraft, slack *SlackDraft) (AckResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AckResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(entryID) == "" {
		return AckResult{}, errors.New("entry_id is required")
	}
	if (email == nil) == (slack == nil) {
		return AckResult{}, errors.New("exactly one of email or slack draft is required")
	}
	req := marshalSendGrokBotDraftRequest(agentID, entryID, sessionID, email, slack)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "SendGrokBotDraft", req)
	if err != nil {
		return AckResult{}, err
	}
	out, err := unmarshalSendGrokBotDraftResponse(raw)
	if err != nil {
		return AckResult{}, decodeRPCErr("SendGrokBotDraft", err)
	}
	return out, nil
}

// --- DiscardGrokBotDraft ---

func marshalDiscardGrokBotDraftRequest(agentID, entryID, sessionID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, entryID)
	b = wire.AppendStringField(b, 3, sessionID)
	return b
}

func unmarshalDiscardGrokBotDraftResponse(data []byte) (AckResult, error) {
	var out AckResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Accepted = f.Varint != 0
		case 2:
			if f.WireType == wire.TypeBytes {
				hr, err := unmarshalHarnessRefusal(f.Bytes)
				if err != nil {
					return err
				}
				out.Refusal = &hr
			}
		}
		return nil
	})
	return out, err
}

// DiscardDraft calls GrokBotService/DiscardGrokBotDraft.
func (c *Client) DiscardDraft(ctx context.Context, agentID, sessionID, entryID string) (AckResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AckResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(entryID) == "" {
		return AckResult{}, errors.New("entry_id is required")
	}
	req := marshalDiscardGrokBotDraftRequest(agentID, entryID, sessionID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "DiscardGrokBotDraft", req)
	if err != nil {
		return AckResult{}, err
	}
	out, err := unmarshalDiscardGrokBotDraftResponse(raw)
	if err != nil {
		return AckResult{}, decodeRPCErr("DiscardGrokBotDraft", err)
	}
	return out, nil
}
