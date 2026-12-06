package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

// --- RespondGrokBotWidget ---

func marshalRespondGrokBotWidgetRequest(agentID, entryID, value, sessionID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, entryID)
	b = wire.AppendStringField(b, 3, value)
	b = wire.AppendStringField(b, 4, sessionID)
	return b
}

func unmarshalRespondGrokBotWidgetResponse(data []byte) (AckResult, error) {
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

// RespondWidget calls GrokBotService/RespondGrokBotWidget.
func (c *Client) RespondWidget(ctx context.Context, agentID, sessionID, entryID, value string) (AckResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AckResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(entryID) == "" {
		return AckResult{}, errors.New("entry_id is required")
	}
	req := marshalRespondGrokBotWidgetRequest(agentID, entryID, value, sessionID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "RespondGrokBotWidget", req)
	if err != nil {
		return AckResult{}, err
	}
	out, err := unmarshalRespondGrokBotWidgetResponse(raw)
	if err != nil {
		return AckResult{}, decodeRPCErr("RespondGrokBotWidget", err)
	}
	return out, nil
}

// --- DismissGrokBotWidget ---

func marshalDismissGrokBotWidgetRequest(agentID, entryID, sessionID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, entryID)
	b = wire.AppendStringField(b, 3, sessionID)
	return b
}

func unmarshalDismissGrokBotWidgetResponse(data []byte) (AckResult, error) {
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

// DismissWidget calls GrokBotService/DismissGrokBotWidget.
func (c *Client) DismissWidget(ctx context.Context, agentID, sessionID, entryID string) (AckResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AckResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(entryID) == "" {
		return AckResult{}, errors.New("entry_id is required")
	}
	req := marshalDismissGrokBotWidgetRequest(agentID, entryID, sessionID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "DismissGrokBotWidget", req)
	if err != nil {
		return AckResult{}, err
	}
	out, err := unmarshalDismissGrokBotWidgetResponse(raw)
	if err != nil {
		return AckResult{}, decodeRPCErr("DismissGrokBotWidget", err)
	}
	return out, nil
}

// --- SubmitGrokBotSecret ---

func marshalSubmitGrokBotSecretRequest(agentID, entryID, value, sessionID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, entryID)
	b = wire.AppendStringField(b, 3, value)
	b = wire.AppendStringField(b, 4, sessionID)
	return b
}

func unmarshalSubmitGrokBotSecretResponse(data []byte) (AckResult, error) {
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

// SubmitSecret calls GrokBotService/SubmitGrokBotSecret.
func (c *Client) SubmitSecret(ctx context.Context, agentID, sessionID, entryID, value string) (AckResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AckResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(entryID) == "" {
		return AckResult{}, errors.New("entry_id is required")
	}
	req := marshalSubmitGrokBotSecretRequest(agentID, entryID, value, sessionID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "SubmitGrokBotSecret", req)
	if err != nil {
		return AckResult{}, err
	}
	out, err := unmarshalSubmitGrokBotSecretResponse(raw)
	if err != nil {
		return AckResult{}, decodeRPCErr("SubmitGrokBotSecret", err)
	}
	return out, nil
}
