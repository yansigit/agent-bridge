package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/wire"
)

// RPC method names for agent creation on aiserver.v1.GrokBotService.
const (
	MethodCreateAgent         = "CreateGrokBotAgent"
	MethodCreateTemporalAgent = "CreateGrokBotTemporalAgent"
)

// CreateAgentRequest maps to aiserver.v1.CreateGrokBotAgentRequest.
// Both CreateGrokBotAgent and CreateGrokBotTemporalAgent accept this message.
type CreateAgentRequest struct {
	LegacyAgentID          string
	Name                   string
	Description            string
	Title                  string
	AvatarShape            string
	AvatarColor            string
	AvatarDataURL          *string
	AgentID                string
	Harness                uint64
	KickstartRequested     *bool
	IntroductionSuppressed *bool
	Purpose                *string
	Origin                 *string
	Language               *string
}

// MarshalProto serializes CreateAgentRequest in proto3 wire format.
func (r CreateAgentRequest) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.LegacyAgentID)
	b = wire.AppendStringField(b, 2, r.Name)
	b = wire.AppendStringField(b, 3, r.Description)
	b = wire.AppendStringField(b, 4, r.Title)
	b = wire.AppendStringField(b, 5, r.AvatarShape)
	b = wire.AppendStringField(b, 6, r.AvatarColor)
	if r.AvatarDataURL != nil {
		b = wire.AppendOptionalStringField(b, 7, *r.AvatarDataURL)
	}
	b = wire.AppendStringField(b, 8, r.AgentID)
	b = wire.AppendUint64Field(b, 9, r.Harness)
	if r.KickstartRequested != nil {
		b = wire.AppendOptionalBoolField(b, 10, *r.KickstartRequested)
	}
	if r.IntroductionSuppressed != nil {
		b = wire.AppendOptionalBoolField(b, 11, *r.IntroductionSuppressed)
	}
	if r.Purpose != nil {
		b = wire.AppendOptionalStringField(b, 12, *r.Purpose)
	}
	if r.Origin != nil {
		b = wire.AppendOptionalStringField(b, 13, *r.Origin)
	}
	if r.Language != nil {
		b = wire.AppendOptionalStringField(b, 14, *r.Language)
	}
	return b
}

func harnessProtoLabel(v uint64) string {
	switch v {
	case HarnessKindBox:
		return "box"
	case HarnessKindTemporal:
		return "temporal"
	default:
		return ""
	}
}

func unmarshalCreateAgentResponse(data []byte) (Agent, error) {
	var out Agent
	var respHarness uint64
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				parsed, err := unmarshalAgent(f.Bytes)
				if err != nil {
					return err
				}
				out = parsed
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				respHarness = f.Varint
			}
		}
		return nil
	})
	if err != nil {
		return Agent{}, err
	}
	if out.Harness == "" {
		out.Harness = harnessProtoLabel(respHarness)
	}
	return out, nil
}

// CreateAgentWithRequest calls the specified GrokBotService agent-creation RPC
// ("CreateGrokBotTemporalAgent" or "CreateGrokBotAgent") with req.
func (c *Client) CreateAgentWithRequest(ctx context.Context, method string, req CreateAgentRequest) (Agent, error) {
	if method == "" {
		method = MethodCreateTemporalAgent
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, method, req.MarshalProto())
	if err != nil {
		return Agent{}, err
	}
	agent, err := unmarshalCreateAgentResponse(raw)
	if err != nil {
		return Agent{}, err
	}
	if agent.AgentID == "" {
		agent.AgentID = req.AgentID
	}
	if agent.ID == "" {
		agent.ID = agent.AgentID
	}
	if agent.Name == "" {
		agent.Name = req.Name
	}
	if agent.Harness == "" {
		agent.Harness = harnessProtoLabel(req.Harness)
	}
	return agent, nil
}

// CreateTemporalAgent calls GrokBotService/CreateGrokBotTemporalAgent to create
// a new temporal-harness agent with the given name and description.
// CreateGrokBotTemporalAgent rejects the optional purpose field (HTTP 400),
// so Purpose is always omitted on the wire.
func (c *Client) CreateTemporalAgent(ctx context.Context, name, description string) (Agent, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return Agent{}, errors.New("agent name is required")
	}

	desc := strings.TrimSpace(description)

	id, err := auth.NewUUIDv4()
	if err != nil {
		return Agent{}, err
	}

	req := CreateAgentRequest{
		LegacyAgentID: id,
		Name:          trimmedName,
		Description:   desc,
		Title:         "",
		AvatarShape:   "",
		AvatarColor:   "",
		AgentID:       id,
		Harness:       HarnessKindTemporal,
	}

	return c.CreateAgentWithRequest(ctx, MethodCreateTemporalAgent, req)
}
