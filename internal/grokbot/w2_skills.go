package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

// --- UpdateGrokBotAgentSkill ---

func marshalUpdateGrokBotAgentSkillRequest(agentID, name, description, content string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	if name != "" {
		b = wire.AppendOptionalStringField(b, 2, name)
	}
	if description != "" {
		b = wire.AppendOptionalStringField(b, 3, description)
	}
	b = wire.AppendStringField(b, 4, content)
	return b
}

func unmarshalUpdateGrokBotAgentSkillResponse(data []byte) (AgentPluginsResult, error) {
	return unmarshalAgentPluginsResult(data, true)
}

// UpdateAgentSkill calls GrokBotService/UpdateGrokBotAgentSkill. agentID, name
// and content are required; description is only emitted when non-empty.
func (c *Client) UpdateAgentSkill(ctx context.Context, agentID, name, description, content string) (AgentPluginsResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AgentPluginsResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(name) == "" {
		return AgentPluginsResult{}, errors.New("skill name is required")
	}
	if strings.TrimSpace(content) == "" {
		return AgentPluginsResult{}, errors.New("skill content is required")
	}
	req := marshalUpdateGrokBotAgentSkillRequest(agentID, name, description, content)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "UpdateGrokBotAgentSkill", req)
	if err != nil {
		return AgentPluginsResult{}, err
	}
	out, err := unmarshalUpdateGrokBotAgentSkillResponse(raw)
	if err != nil {
		return AgentPluginsResult{}, decodeRPCErr("UpdateGrokBotAgentSkill", err)
	}
	return out, nil
}

// --- PublishGrokBotUserSkillsSnapshot ---

func marshalPublishGrokBotUserSkillsSnapshotRequest(fingerprint string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, fingerprint)
	return b
}

func unmarshalPublishGrokBotUserSkillsSnapshotResponse(data []byte) (struct{}, error) {
	var out struct{}
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		}
		return nil
	})
	return out, err
}

// PublishUserSkillsSnapshot calls GrokBotService/PublishGrokBotUserSkillsSnapshot.
func (c *Client) PublishUserSkillsSnapshot(ctx context.Context, fingerprint string) error {
	if strings.TrimSpace(fingerprint) == "" {
		return errors.New("fingerprint is required")
	}
	req := marshalPublishGrokBotUserSkillsSnapshotRequest(fingerprint)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "PublishGrokBotUserSkillsSnapshot", req)
	if err != nil {
		return err
	}
	if _, err := unmarshalPublishGrokBotUserSkillsSnapshotResponse(raw); err != nil {
		return decodeRPCErr("PublishGrokBotUserSkillsSnapshot", err)
	}
	return nil
}

// --- InvalidateGrokBotUserSkillsCache ---

func marshalInvalidateGrokBotUserSkillsCacheRequest() []byte {
	return []byte{}
}

func unmarshalInvalidateGrokBotUserSkillsCacheResponse(data []byte) (struct{}, error) {
	var out struct{}
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		}
		return nil
	})
	return out, err
}

// InvalidateUserSkillsCache calls GrokBotService/InvalidateGrokBotUserSkillsCache.
func (c *Client) InvalidateUserSkillsCache(ctx context.Context) error {
	req := marshalInvalidateGrokBotUserSkillsCacheRequest()
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "InvalidateGrokBotUserSkillsCache", req)
	if err != nil {
		return err
	}
	if _, err := unmarshalInvalidateGrokBotUserSkillsCacheResponse(raw); err != nil {
		return decodeRPCErr("InvalidateGrokBotUserSkillsCache", err)
	}
	return nil
}
