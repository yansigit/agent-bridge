package grokbot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"agent-bridge/internal/wire"
)

// DeleteAgentRequest maps to aiserver.v1.DeleteGrokBotAgentRequest.
// Note: field 1 is the agent's internal `id`, not the `agent_id` UUID.
type DeleteAgentRequest struct {
	ID string
}

// MarshalProto serializes DeleteAgentRequest in proto3 wire format.
func (r DeleteAgentRequest) MarshalProto() []byte {
	return wire.AppendStringField(nil, 1, r.ID)
}

// UpdateAgentRequest maps to aiserver.v1.UpdateGrokBotAgentRequest.
type UpdateAgentRequest struct {
	ID          string
	Name        string
	Description string
	Title       string
	AvatarShape string
	AvatarColor string
}

// MarshalProto serializes UpdateAgentRequest in proto3 wire format.
func (r UpdateAgentRequest) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.ID)
	b = wire.AppendStringField(b, 2, r.Name)
	b = wire.AppendStringField(b, 3, r.Description)
	b = wire.AppendStringField(b, 4, r.Title)
	b = wire.AppendStringField(b, 5, r.AvatarShape)
	b = wire.AppendStringField(b, 6, r.AvatarColor)
	return b
}

// UpdateAgentPatch specifies optional fields to modify on an existing agent.
// Unset (nil) fields preserve the fetched agent's current values.
type UpdateAgentPatch struct {
	Name        *string
	Description *string
	Title       *string
}

func unmarshalUpdateAgentResponse(data []byte) (Agent, error) {
	var out Agent
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			a, err := unmarshalAgent(f.Bytes)
			if err != nil {
				return err
			}
			out = a
		}
		return nil
	})
	return out, err
}

// ResolveAgentExact finds a single agent by exact case-sensitive name,
// exact base name when the stored name has a " · <title>" suffix, or exact ID/AgentID.
// Exact full-name matches take precedence; unlike ResolveAgent, it never falls back
// to case-insensitive name matching.
func (c *Client) ResolveAgentExact(ctx context.Context, nameOrID string) (Agent, error) {
	target := strings.TrimSpace(nameOrID)
	if target == "" {
		return Agent{}, errors.New("agent name or id is required")
	}
	agents, err := c.ListAgents(ctx, true)
	if err != nil {
		return Agent{}, err
	}

	var exactName []Agent
	var titleName []Agent
	for _, a := range agents {
		if a.Name == target {
			exactName = append(exactName, a)
		} else if matchesTitleBase(a.Name, target, false) {
			titleName = append(titleName, a)
		}
	}
	if len(exactName) == 1 {
		return exactName[0], nil
	}
	if len(exactName) > 1 {
		return Agent{}, ambiguousAgentErr(target, exactName)
	}
	if len(titleName) == 1 {
		return titleName[0], nil
	}
	if len(titleName) > 1 {
		return Agent{}, ambiguousAgentErr(target, titleName)
	}

	var exactID []Agent
	for _, a := range agents {
		if a.AgentID == target || a.ID == target {
			exactID = append(exactID, a)
		}
	}
	if len(exactID) == 1 {
		return exactID[0], nil
	}
	if len(exactID) > 1 {
		return Agent{}, ambiguousAgentErr(target, exactID)
	}

	return Agent{}, fmt.Errorf("agent not found (exact name or id required): %q", target)
}

// DeleteAgent resolves the agent by exact name or ID and deletes it via
// GrokBotService/DeleteGrokBotAgent using the agent's internal `id` field.
func (c *Client) DeleteAgent(ctx context.Context, nameOrID string) (Agent, error) {
	agent, err := c.ResolveAgentExact(ctx, nameOrID)
	if err != nil {
		return Agent{}, err
	}
	if strings.TrimSpace(agent.ID) == "" {
		return Agent{}, fmt.Errorf("agent %q is missing internal id", nameOrID)
	}
	req := DeleteAgentRequest{ID: agent.ID}
	if _, err := c.RPC.Unary(ctx, ServiceGrokBot, "DeleteGrokBotAgent", req.MarshalProto()); err != nil {
		return Agent{}, err
	}
	return agent, nil
}

// UpdateAgent fetches the current agent, preserves any fields not present in patch,
// and calls GrokBotService/UpdateGrokBotAgent.
func (c *Client) UpdateAgent(ctx context.Context, nameOrID string, patch UpdateAgentPatch) (Agent, error) {
	agent, err := c.ResolveAgent(ctx, nameOrID)
	if err != nil {
		return Agent{}, err
	}
	if strings.TrimSpace(agent.ID) == "" {
		return Agent{}, fmt.Errorf("agent %q is missing internal id", nameOrID)
	}

	req := UpdateAgentRequest{
		ID:          agent.ID,
		Name:        agent.Name,
		Description: agent.Description,
		Title:       agent.Title,
		AvatarShape: agent.AvatarShape,
		AvatarColor: agent.AvatarColor,
	}
	if patch.Name != nil {
		trimmed := strings.TrimSpace(*patch.Name)
		if trimmed == "" {
			return Agent{}, errors.New("agent name must not be empty")
		}
		req.Name = trimmed
	}
	if patch.Description != nil {
		req.Description = *patch.Description
	}
	if patch.Title != nil {
		req.Title = *patch.Title
	}

	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "UpdateGrokBotAgent", req.MarshalProto())
	if err != nil {
		return Agent{}, err
	}
	updated, err := unmarshalUpdateAgentResponse(raw)
	if err != nil {
		return Agent{}, err
	}
	if updated.ID == "" {
		updated.ID = agent.ID
	}
	if updated.AgentID == "" {
		updated.AgentID = agent.AgentID
	}
	if updated.Name == "" {
		updated.Name = req.Name
	}
	return updated, nil
}
