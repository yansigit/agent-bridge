package grokbot

import (
	"context"
	"errors"
	"sort"
	"strings"

	"agent-bridge/internal/wire"
)

// --- PutGrokBotMemoryShard ---

func marshalStringMapEntry(k, v string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, k)
	b = wire.AppendStringField(b, 2, v)
	return b
}

func marshalGrokBotMemoryFolder(profile string, logs map[string]string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, profile)
	keys := make([]string, 0, len(logs))
	for k := range logs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b = wire.AppendBytesField(b, 2, marshalStringMapEntry(k, logs[k]))
	}
	return b
}

func marshalPutGrokBotMemoryShardRequest(agentID, profile string, logs map[string]string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendBytesField(b, 2, marshalGrokBotMemoryFolder(profile, logs))
	return b
}

func unmarshalPutGrokBotMemoryShardResponse(data []byte) (uint32, error) {
	var out uint32
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out = uint32(f.Varint)
		}
		return nil
	})
	return out, err
}

// PutMemoryShard calls GrokBotService/PutGrokBotMemoryShard.
func (c *Client) PutMemoryShard(ctx context.Context, agentID, profile string, logs map[string]string) (uint32, error) {
	if strings.TrimSpace(agentID) == "" {
		return 0, errors.New("agent_id is required")
	}
	req := marshalPutGrokBotMemoryShardRequest(agentID, profile, logs)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "PutGrokBotMemoryShard", req)
	if err != nil {
		return 0, err
	}
	out, err := unmarshalPutGrokBotMemoryShardResponse(raw)
	if err != nil {
		return 0, decodeRPCErr("PutGrokBotMemoryShard", err)
	}
	return out, nil
}

// --- DeleteGrokBotAgentAutomation ---

func marshalDeleteGrokBotAgentAutomationRequest(agentID, automationID, timeZone string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, automationID)
	if timeZone != "" {
		b = wire.AppendOptionalStringField(b, 3, timeZone)
	}
	return b
}

func unmarshalDeleteGrokBotAgentAutomationResponse(data []byte) ([]AgentAutomation, error) {
	var out []AgentAutomation
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				a, err := unmarshalAgentAutomation(f.Bytes)
				if err != nil {
					return err
				}
				out = append(out, a)
			}
		}
		return nil
	})
	return out, err
}

// DeleteAgentAutomation calls GrokBotService/DeleteGrokBotAgentAutomation.
func (c *Client) DeleteAgentAutomation(ctx context.Context, agentID, automationID, timeZone string) ([]AgentAutomation, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent_id is required")
	}
	if strings.TrimSpace(automationID) == "" {
		return nil, errors.New("automation_id is required")
	}
	req := marshalDeleteGrokBotAgentAutomationRequest(agentID, automationID, timeZone)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "DeleteGrokBotAgentAutomation", req)
	if err != nil {
		return nil, err
	}
	out, err := unmarshalDeleteGrokBotAgentAutomationResponse(raw)
	if err != nil {
		return nil, decodeRPCErr("DeleteGrokBotAgentAutomation", err)
	}
	return out, nil
}

// --- SetGrokBotAgentAutomationEnabled ---

func marshalSetGrokBotAgentAutomationEnabledRequest(agentID, automationID string, enabled bool, timeZone string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendStringField(b, 2, automationID)
	b = wire.AppendOptionalBoolField(b, 3, enabled)
	if timeZone != "" {
		b = wire.AppendOptionalStringField(b, 4, timeZone)
	}
	return b
}

func unmarshalSetGrokBotAgentAutomationEnabledResponse(data []byte) ([]AgentAutomation, error) {
	var out []AgentAutomation
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				a, err := unmarshalAgentAutomation(f.Bytes)
				if err != nil {
					return err
				}
				out = append(out, a)
			}
		}
		return nil
	})
	return out, err
}

// SetAgentAutomationEnabled calls GrokBotService/SetGrokBotAgentAutomationEnabled.
func (c *Client) SetAgentAutomationEnabled(ctx context.Context, agentID, automationID string, enabled bool, timeZone string) ([]AgentAutomation, error) {
	if strings.TrimSpace(agentID) == "" {
		return nil, errors.New("agent_id is required")
	}
	if strings.TrimSpace(automationID) == "" {
		return nil, errors.New("automation_id is required")
	}
	req := marshalSetGrokBotAgentAutomationEnabledRequest(agentID, automationID, enabled, timeZone)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "SetGrokBotAgentAutomationEnabled", req)
	if err != nil {
		return nil, err
	}
	out, err := unmarshalSetGrokBotAgentAutomationEnabledResponse(raw)
	if err != nil {
		return nil, decodeRPCErr("SetGrokBotAgentAutomationEnabled", err)
	}
	return out, nil
}
