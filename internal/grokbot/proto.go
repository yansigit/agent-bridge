// Package grokbot implements the Grok Bot Connect-RPC messaging core
// (aiserver.v1.GrokBotService) ported from grokbot-client.
package grokbot

import (
	"gbot-go/internal/wire"
)

const ServiceGrokBot = "aiserver.v1.GrokBotService"

// Enum constants from aiserver/v1/types.proto.
const (
	ClientSurfaceUnspecified uint64 = 0
	ClientSurfaceDesktop     uint64 = 1
	ClientSurfaceMobile      uint64 = 2

	AgentKindUnspecified uint64 = 0
	AgentKindAgent       uint64 = 1
	AgentKindRoom        uint64 = 2

	SessionKindUnspecified uint64 = 0
	SessionKindMain        uint64 = 1
	SessionKindSlackDM     uint64 = 2
	SessionKindSlackThread uint64 = 3
	SessionKindDM          uint64 = 4
	SessionKindGroup       uint64 = 5

	DeliveryUnspecified      uint64 = 0
	DeliveryAcceptedBox      uint64 = 1
	DeliveryAcceptedTemporal uint64 = 2
	DeliveryDuplicate        uint64 = 3
	DeliveryRefused          uint64 = 4
)

func agentKindName(v uint64) string {
	switch v {
	case AgentKindAgent:
		return "AGENT"
	case AgentKindRoom:
		return "ROOM"
	case AgentKindUnspecified:
		return "UNSPECIFIED"
	default:
		return ""
	}
}

func sessionKindName(v uint64) string {
	switch v {
	case SessionKindMain:
		return "MAIN"
	case SessionKindSlackDM:
		return "SLACK_DM"
	case SessionKindSlackThread:
		return "SLACK_THREAD"
	case SessionKindDM:
		return "DM"
	case SessionKindGroup:
		return "GROUP"
	case SessionKindUnspecified:
		return "UNSPECIFIED"
	default:
		return ""
	}
}

func deliveryName(v uint64) string {
	switch v {
	case DeliveryAcceptedBox:
		return "ACCEPTED_BOX"
	case DeliveryAcceptedTemporal:
		return "ACCEPTED_TEMPORAL"
	case DeliveryDuplicate:
		return "DUPLICATE"
	case DeliveryRefused:
		return "REFUSED"
	case DeliveryUnspecified:
		return "UNSPECIFIED"
	default:
		return ""
	}
}

// ListAgentsRequest maps to aiserver.v1.ListGrokBotAgentsRequest.
type ListAgentsRequest struct {
	Role              string
	IncludeTeamAgents *bool
}

func (r ListAgentsRequest) MarshalProto() []byte {
	var b []byte
	if r.Role != "" {
		b = wire.AppendOptionalStringField(b, 1, r.Role)
	}
	if r.IncludeTeamAgents != nil {
		b = wire.AppendOptionalBoolField(b, 2, *r.IncludeTeamAgents)
	}
	return b
}

// Agent maps to aiserver.v1.GrokBotAgent.
type Agent struct {
	ID              string `json:"id"`
	LegacyAgentID   string `json:"legacy_agent_id,omitempty"`
	AgentID         string `json:"agent_id"`
	Name            string `json:"name"`
	Description     string `json:"description,omitempty"`
	Title           string `json:"title,omitempty"`
	Harness         string `json:"harness,omitempty"`
	Role            string `json:"role,omitempty"`
	Kind            string `json:"kind,omitempty"`
	ViewerSessionID string `json:"viewer_session_id,omitempty"`
	CreatedAtMs     int64  `json:"created_at_ms,omitempty"`
	UpdatedAtMs     int64  `json:"updated_at_ms,omitempty"`
}

func unmarshalAgent(data []byte) (Agent, error) {
	var a Agent
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			a.ID = string(f.Bytes)
		case 2:
			a.LegacyAgentID = string(f.Bytes)
		case 3:
			a.Name = string(f.Bytes)
		case 4:
			a.Description = string(f.Bytes)
		case 5:
			a.Title = string(f.Bytes)
		case 10:
			a.CreatedAtMs = int64(f.Varint)
		case 11:
			a.UpdatedAtMs = int64(f.Varint)
		case 12:
			a.AgentID = string(f.Bytes)
		case 13:
			a.Harness = string(f.Bytes)
		case 14:
			a.Role = string(f.Bytes)
		case 18:
			a.ViewerSessionID = string(f.Bytes)
		case 19:
			a.Kind = agentKindName(f.Varint)
		}
		return nil
	})
	if a.AgentID == "" {
		if a.LegacyAgentID != "" {
			a.AgentID = a.LegacyAgentID
		} else {
			a.AgentID = a.ID
		}
	}
	return a, err
}

func unmarshalListAgentsResponse(data []byte) ([]Agent, error) {
	var agents []Agent
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			a, err := unmarshalAgent(f.Bytes)
			if err != nil {
				return err
			}
			agents = append(agents, a)
		}
		return nil
	})
	return agents, err
}

// Session maps to aiserver.v1.GrokBotAgentSession.
type Session struct {
	AgentID     string
	SessionID   string
	Kind        string
	CreatedAtMs int64
	UpdatedAtMs int64
}

func marshalListSessionsRequest(agentID string) []byte {
	return wire.AppendStringField(nil, 1, agentID)
}

func unmarshalSession(data []byte) (Session, error) {
	var s Session
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.AgentID = string(f.Bytes)
		case 2:
			s.SessionID = string(f.Bytes)
		case 3:
			s.Kind = sessionKindName(f.Varint)
		case 4:
			s.CreatedAtMs = int64(f.Varint)
		case 5:
			s.UpdatedAtMs = int64(f.Varint)
		}
		return nil
	})
	return s, err
}

func unmarshalListSessionsResponse(data []byte) ([]Session, error) {
	var sessions []Session
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			s, err := unmarshalSession(f.Bytes)
			if err != nil {
				return err
			}
			sessions = append(sessions, s)
		}
		return nil
	})
	return sessions, err
}

// SendUserMessageRequest maps to aiserver.v1.SendGrokBotUserMessageRequest.
type SendUserMessageRequest struct {
	AgentID         string
	MessageID       string
	Text            string
	SentAtMs        int64
	RichText        string
	ReplyToID       string
	IsFork          bool
	AttachmentPaths []string
	AttachmentNames []string
	Source          uint64
	SessionID       string
}

func (r SendUserMessageRequest) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.AgentID)
	b = wire.AppendStringField(b, 2, r.MessageID)
	b = wire.AppendStringField(b, 3, r.Text)
	b = wire.AppendInt64Field(b, 4, r.SentAtMs)
	if r.RichText != "" {
		b = wire.AppendOptionalStringField(b, 5, r.RichText)
	}
	if r.ReplyToID != "" {
		b = wire.AppendOptionalStringField(b, 6, r.ReplyToID)
	}
	b = wire.AppendBoolField(b, 7, r.IsFork)
	for _, p := range r.AttachmentPaths {
		b = wire.AppendStringField(b, 8, p)
	}
	for _, n := range r.AttachmentNames {
		b = wire.AppendStringField(b, 9, n)
	}
	if r.Source != 0 {
		b = wire.AppendUint64Field(b, 13, r.Source)
	}
	b = wire.AppendStringField(b, 15, r.SessionID)
	return b
}

// HarnessRefusal maps to aiserver.v1.GrokBotHarnessRefusal.
type HarnessRefusal struct {
	FailureCode string
	Message     string
}

// SendUserMessageResponse maps to aiserver.v1.SendGrokBotUserMessageResponse.
type SendUserMessageResponse struct {
	Dispatched bool
	Mode       uint64
	WorkflowID string
	Delivery   string
	Refusal    *HarnessRefusal
}

func unmarshalHarnessRefusal(data []byte) (HarnessRefusal, error) {
	var hr HarnessRefusal
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			hr.FailureCode = string(f.Bytes)
		case 2:
			hr.Message = string(f.Bytes)
		}
		return nil
	})
	return hr, err
}

func unmarshalSendUserMessageResponse(data []byte) (SendUserMessageResponse, error) {
	var out SendUserMessageResponse
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Dispatched = f.Varint != 0
		case 2:
			out.Mode = f.Varint
		case 3:
			out.WorkflowID = string(f.Bytes)
		case 4:
			out.Delivery = deliveryName(f.Varint)
		case 5:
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

// ListTranscriptEntriesRequest maps to aiserver.v1.ListGrokBotTranscriptEntriesRequest.
type ListTranscriptEntriesRequest struct {
	AgentID    string
	Generation *uint32
	BeforeSeq  *uint64
	Limit      uint32
	SessionID  string
}

func (r ListTranscriptEntriesRequest) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.AgentID)
	if r.Generation != nil {
		b = wire.AppendOptionalUint32Field(b, 2, *r.Generation)
	}
	if r.BeforeSeq != nil {
		b = wire.AppendOptionalUint64Field(b, 3, *r.BeforeSeq)
	}
	b = wire.AppendUint32Field(b, 4, r.Limit)
	b = wire.AppendStringField(b, 5, r.SessionID)
	return b
}

// TranscriptEntry maps to aiserver.v1.GrokBotTranscriptEntry.
type TranscriptEntry struct {
	Seq         uint64
	EntryKind   string
	BodyRaw     []byte
	BlobHash    string
	UpdatedSeq  uint64
	EntryID     string
	BodyOmitted bool
}

// TranscriptPage maps to aiserver.v1.ListGrokBotTranscriptEntriesResponse.
type TranscriptPage struct {
	Entries    []TranscriptEntry
	Generation uint32
}

func unmarshalTranscriptEntry(data []byte) (TranscriptEntry, error) {
	var e TranscriptEntry
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			e.Seq = f.Varint
		case 2:
			e.EntryKind = string(f.Bytes)
		case 3:
			cp := make([]byte, len(f.Bytes))
			copy(cp, f.Bytes)
			e.BodyRaw = cp
		case 4:
			e.BlobHash = string(f.Bytes)
		case 5:
			e.UpdatedSeq = f.Varint
		case 6:
			e.EntryID = string(f.Bytes)
		case 7:
			e.BodyOmitted = f.Varint != 0
		}
		return nil
	})
	return e, err
}

func unmarshalListTranscriptEntriesResponse(data []byte) (TranscriptPage, error) {
	var page TranscriptPage
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				e, err := unmarshalTranscriptEntry(f.Bytes)
				if err != nil {
					return err
				}
				page.Entries = append(page.Entries, e)
			}
		case 2:
			page.Generation = uint32(f.Varint)
		}
		return nil
	})
	return page, err
}

// SandBoxStoreReadInstruction maps to aiserver.v1.SandBoxStoreReadInstruction.
type SandBoxStoreReadInstruction struct {
	RelPath     string
	URL         string
	ExpiresAtMs int64
}

func marshalPresignReadsRequest(relPaths []string) []byte {
	var b []byte
	for _, p := range relPaths {
		b = wire.AppendStringField(b, 1, p)
	}
	return b
}

func unmarshalReadInstruction(data []byte) (SandBoxStoreReadInstruction, error) {
	var inst SandBoxStoreReadInstruction
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			inst.RelPath = string(f.Bytes)
		case 2:
			inst.URL = string(f.Bytes)
		case 3:
			inst.ExpiresAtMs = int64(f.Varint)
		}
		return nil
	})
	return inst, err
}

func unmarshalPresignReadsResponse(data []byte) ([]SandBoxStoreReadInstruction, error) {
	var out []SandBoxStoreReadInstruction
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			inst, err := unmarshalReadInstruction(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, inst)
		}
		return nil
	})
	return out, err
}
