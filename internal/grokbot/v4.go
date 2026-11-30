package grokbot

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/wire"
)

// Enum constants for WatchGrokBotTranscripts frames from aiserver/v1/types.proto.
const (
	TurnFailureUnspecified uint64 = 0
	TurnFailureInternal    uint64 = 1
	TurnFailureTimeout     uint64 = 2
	TurnFailureUsageLimit  uint64 = 3
	TurnFailureRateLimit   uint64 = 4

	RosterChangeUnspecified              uint64 = 0
	RosterChangeAgentCreated             uint64 = 1
	RosterChangeAgentUpdated             uint64 = 2
	RosterChangeAgentDeleted             uint64 = 3
	RosterChangeAgentVisibilityChanged   uint64 = 4
	RosterChangeRoomMembersChanged       uint64 = 5
	RosterChangeSidebarVisibilityChanged uint64 = 6
	RosterChangeUserSettingsChanged      uint64 = 7
)

func turnFailureCodeName(v uint64) string {
	switch v {
	case TurnFailureUnspecified:
		return "UNSPECIFIED"
	case TurnFailureInternal:
		return "INTERNAL"
	case TurnFailureTimeout:
		return "TIMEOUT"
	case TurnFailureUsageLimit:
		return "USAGE_LIMIT"
	case TurnFailureRateLimit:
		return "RATE_LIMIT"
	default:
		return strconv.FormatUint(v, 10)
	}
}

func rosterChangeKindName(v uint64) string {
	switch v {
	case RosterChangeUnspecified:
		return "UNSPECIFIED"
	case RosterChangeAgentCreated:
		return "AGENT_CREATED"
	case RosterChangeAgentUpdated:
		return "AGENT_UPDATED"
	case RosterChangeAgentDeleted:
		return "AGENT_DELETED"
	case RosterChangeAgentVisibilityChanged:
		return "AGENT_VISIBILITY_CHANGED"
	case RosterChangeRoomMembersChanged:
		return "ROOM_MEMBERS_CHANGED"
	case RosterChangeSidebarVisibilityChanged:
		return "SIDEBAR_VISIBILITY_CHANGED"
	case RosterChangeUserSettingsChanged:
		return "USER_SETTINGS_CHANGED"
	default:
		return strconv.FormatUint(v, 10)
	}
}

// CreateRoomRequest maps to aiserver.v1.CreateGrokBotRoomRequest.
type CreateRoomRequest struct {
	AgentID            string
	Name               string
	Description        string
	MemberAgentIDs     []string
	HumanMemberUserIDs []int32
}

func (r CreateRoomRequest) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.AgentID)
	b = wire.AppendStringField(b, 2, r.Name)
	b = wire.AppendStringField(b, 3, r.Description)
	for _, id := range r.MemberAgentIDs {
		b = wire.AppendStringField(b, 4, id)
	}
	for _, uid := range r.HumanMemberUserIDs {
		b = wire.AppendInt64Field(b, 5, int64(uid))
	}
	return b
}

func unmarshalRoomAgentResponse(data []byte) (Agent, error) {
	var a Agent
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			parsed, err := unmarshalAgent(f.Bytes)
			if err != nil {
				return err
			}
			a = parsed
		}
		return nil
	})
	return a, err
}

// SetRoomMembersRequest maps to aiserver.v1.SetGrokBotRoomMembersRequest.
type SetRoomMembersRequest struct {
	AgentID        string
	MemberAgentIDs []string
}

func (r SetRoomMembersRequest) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.AgentID)
	for _, id := range r.MemberAgentIDs {
		b = wire.AppendStringField(b, 2, id)
	}
	return b
}

// CreateRoom calls GrokBotService/CreateGrokBotRoom, and if memberAgentIDs were
// provided but omitted from the created room response, follows up with SetGrokBotRoomMembers.
func (c *Client) CreateRoom(ctx context.Context, name, description string, memberAgentIDs []string) (Agent, error) {
	roomID, err := auth.NewUUIDv4()
	if err != nil {
		return Agent{}, err
	}
	req := CreateRoomRequest{
		AgentID:        roomID,
		Name:           name,
		Description:    description,
		MemberAgentIDs: memberAgentIDs,
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "CreateGrokBotRoom", req.MarshalProto())
	if err != nil {
		return Agent{}, err
	}
	room, err := unmarshalRoomAgentResponse(raw)
	if err != nil {
		return Agent{}, err
	}
	if room.AgentID == "" {
		room.AgentID = roomID
	}
	if room.Name == "" {
		room.Name = name
	}
	if len(memberAgentIDs) > 0 && len(room.MemberAgentIDs) == 0 {
		updated, setErr := c.SetRoomMembers(ctx, room.AgentID, memberAgentIDs)
		if setErr != nil {
			return room, setErr
		}
		if updated.AgentID != "" {
			room = updated
		}
	}
	return room, nil
}

// SetRoomMembers calls GrokBotService/SetGrokBotRoomMembers.
func (c *Client) SetRoomMembers(ctx context.Context, roomAgentID string, memberAgentIDs []string) (Agent, error) {
	req := SetRoomMembersRequest{
		AgentID:        roomAgentID,
		MemberAgentIDs: memberAgentIDs,
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "SetGrokBotRoomMembers", req.MarshalProto())
	if err != nil {
		return Agent{}, err
	}
	return unmarshalRoomAgentResponse(raw)
}

// ListRooms calls GrokBotService/ListGrokBotAgents and filters to entries with kind == ROOM.
// There is no dedicated ListGrokBotRooms RPC in GrokBotService.proto.
func (c *Client) ListRooms(ctx context.Context, includeTeam bool) ([]Agent, error) {
	agents, err := c.ListAgents(ctx, includeTeam)
	if err != nil {
		return nil, err
	}
	var rooms []Agent
	for _, a := range agents {
		if a.Kind == "ROOM" {
			rooms = append(rooms, a)
		}
	}
	return rooms, nil
}

// EnsureRoomSession resolves the room's transcript session ID by checking
// ListGrokBotAgentSessions (preferring GROUP, then MAIN, then first), then falling
// back to viewerSessionID or "".
func (c *Client) EnsureRoomSession(ctx context.Context, roomAgentID, viewerSessionID string) (string, error) {
	sessions, err := c.ListAgentSessions(ctx, roomAgentID)
	if err != nil {
		return "", err
	}
	for _, s := range sessions {
		if s.Kind == "GROUP" {
			return s.SessionID, nil
		}
	}
	for _, s := range sessions {
		if s.Kind == "MAIN" {
			return s.SessionID, nil
		}
	}
	if len(sessions) > 0 {
		return sessions[0].SessionID, nil
	}
	return strings.TrimSpace(viewerSessionID), nil
}

// TranscriptCursor maps to aiserver.v1.GrokBotTranscriptCursor.
type TranscriptCursor struct {
	AgentID         string
	Generation      uint32
	AfterUpdatedSeq uint64
	SessionID       string
}

func (c TranscriptCursor) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, c.AgentID)
	b = wire.AppendUint32Field(b, 2, c.Generation)
	b = wire.AppendUint64Field(b, 3, c.AfterUpdatedSeq)
	b = wire.AppendStringField(b, 4, c.SessionID)
	return b
}

// WatchTranscriptsRequest maps to aiserver.v1.WatchGrokBotTranscriptsRequest.
type WatchTranscriptsRequest struct {
	Cursors               []TranscriptCursor
	IncludeUnlistedAgents *bool
	InlineBodyMaxBytes    uint32
}

func (r WatchTranscriptsRequest) MarshalProto() []byte {
	var b []byte
	for _, c := range r.Cursors {
		b = wire.AppendBytesField(b, 1, c.MarshalProto())
	}
	if r.IncludeUnlistedAgents != nil {
		b = wire.AppendOptionalBoolField(b, 2, *r.IncludeUnlistedAgents)
	}
	b = wire.AppendUint32Field(b, 3, r.InlineBodyMaxBytes)
	return b
}

// TranscriptEntryDelete maps to aiserver.v1.GrokBotTranscriptEntryDelete.
type TranscriptEntryDelete struct {
	Seq        uint64
	UpdatedSeq uint64
	EntryID    string
}

// TranscriptWatchConnected maps to aiserver.v1.GrokBotTranscriptWatchConnected.
type TranscriptWatchConnected struct {
	StreamID           string
	ServerTimeMs       int64
	AbsoluteLifetimeMs int64
}

// TranscriptWatchRows maps to aiserver.v1.GrokBotTranscriptWatchRows.
type TranscriptWatchRows struct {
	AgentID    string
	Generation uint32
	Entries    []TranscriptEntry
	Deletes    []TranscriptEntryDelete
	Replay     bool
	SessionID  string
}

// TranscriptWatchCleared maps to aiserver.v1.GrokBotTranscriptWatchCleared.
type TranscriptWatchCleared struct {
	AgentID       string
	NewGeneration uint32
	SessionID     string
}

// TranscriptWatchCursorTooOld maps to aiserver.v1.GrokBotTranscriptWatchCursorTooOld.
type TranscriptWatchCursorTooOld struct {
	AgentID    string
	Generation uint32
	SessionID  string
}

// TranscriptWatchHeartbeat maps to aiserver.v1.GrokBotTranscriptWatchHeartbeat.
type TranscriptWatchHeartbeat struct {
	ServerTimeMs int64
}

// TranscriptWatchTurnFailed maps to aiserver.v1.GrokBotTranscriptWatchTurnFailed.
type TranscriptWatchTurnFailed struct {
	AgentID    string
	SessionID  string
	TurnID     string
	Code       string
	Summary    string
	FailedAtMs int64
}

// TranscriptWatchRosterChanged maps to aiserver.v1.GrokBotTranscriptWatchRosterChanged.
type TranscriptWatchRosterChanged struct {
	Kind        string
	AgentID     string
	ChangedAtMs int64
	Agent       *Agent
}

// TranscriptWatchFrame maps to aiserver.v1.GrokBotTranscriptWatchFrame.
type TranscriptWatchFrame struct {
	Kind          string
	Connected     *TranscriptWatchConnected
	Rows          *TranscriptWatchRows
	Cleared       *TranscriptWatchCleared
	CursorTooOld  *TranscriptWatchCursorTooOld
	Heartbeat     *TranscriptWatchHeartbeat
	TurnFailed    *TranscriptWatchTurnFailed
	RosterChanged *TranscriptWatchRosterChanged
}

func unmarshalTranscriptEntryDelete(data []byte) (TranscriptEntryDelete, error) {
	var d TranscriptEntryDelete
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			d.Seq = f.Varint
		case 2:
			d.UpdatedSeq = f.Varint
		case 3:
			if f.WireType == wire.TypeBytes {
				d.EntryID = string(f.Bytes)
			}
		}
		return nil
	})
	return d, err
}

func unmarshalWatchConnected(data []byte) (TranscriptWatchConnected, error) {
	var c TranscriptWatchConnected
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			c.StreamID = string(f.Bytes)
		case 2:
			c.ServerTimeMs = int64(f.Varint)
		case 3:
			c.AbsoluteLifetimeMs = int64(f.Varint)
		}
		return nil
	})
	return c, err
}

func unmarshalWatchRows(data []byte) (TranscriptWatchRows, error) {
	var r TranscriptWatchRows
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			r.AgentID = string(f.Bytes)
		case 2:
			r.Generation = uint32(f.Varint)
		case 3:
			if f.WireType == wire.TypeBytes {
				e, err := unmarshalTranscriptEntry(f.Bytes)
				if err != nil {
					return err
				}
				r.Entries = append(r.Entries, e)
			}
		case 4:
			if f.WireType == wire.TypeBytes {
				d, err := unmarshalTranscriptEntryDelete(f.Bytes)
				if err != nil {
					return err
				}
				r.Deletes = append(r.Deletes, d)
			}
		case 5:
			r.Replay = f.Varint != 0
		case 6:
			r.SessionID = string(f.Bytes)
		}
		return nil
	})
	sort.SliceStable(r.Entries, func(i, j int) bool {
		return r.Entries[i].Seq < r.Entries[j].Seq
	})
	return r, err
}

func unmarshalWatchCleared(data []byte) (TranscriptWatchCleared, error) {
	var c TranscriptWatchCleared
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			c.AgentID = string(f.Bytes)
		case 2:
			c.NewGeneration = uint32(f.Varint)
		case 3:
			c.SessionID = string(f.Bytes)
		}
		return nil
	})
	return c, err
}

func unmarshalWatchCursorTooOld(data []byte) (TranscriptWatchCursorTooOld, error) {
	var c TranscriptWatchCursorTooOld
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			c.AgentID = string(f.Bytes)
		case 2:
			c.Generation = uint32(f.Varint)
		case 3:
			c.SessionID = string(f.Bytes)
		}
		return nil
	})
	return c, err
}

func unmarshalWatchHeartbeat(data []byte) (TranscriptWatchHeartbeat, error) {
	var h TranscriptWatchHeartbeat
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 {
			h.ServerTimeMs = int64(f.Varint)
		}
		return nil
	})
	return h, err
}

func unmarshalWatchTurnFailed(data []byte) (TranscriptWatchTurnFailed, error) {
	var tf TranscriptWatchTurnFailed
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			tf.AgentID = string(f.Bytes)
		case 2:
			tf.SessionID = string(f.Bytes)
		case 3:
			tf.TurnID = string(f.Bytes)
		case 4:
			tf.Code = turnFailureCodeName(f.Varint)
		case 5:
			tf.Summary = string(f.Bytes)
		case 6:
			tf.FailedAtMs = int64(f.Varint)
		}
		return nil
	})
	return tf, err
}

func unmarshalWatchRosterChanged(data []byte) (TranscriptWatchRosterChanged, error) {
	var rc TranscriptWatchRosterChanged
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			rc.Kind = rosterChangeKindName(f.Varint)
		case 2:
			rc.AgentID = string(f.Bytes)
		case 3:
			rc.ChangedAtMs = int64(f.Varint)
		case 4:
			if f.WireType == wire.TypeBytes {
				a, err := unmarshalAgent(f.Bytes)
				if err != nil {
					return err
				}
				rc.Agent = &a
			}
		}
		return nil
	})
	return rc, err
}

// UnmarshalWatchFrame decodes a serialized aiserver.v1.GrokBotTranscriptWatchFrame.
func UnmarshalWatchFrame(data []byte) (TranscriptWatchFrame, error) {
	var out TranscriptWatchFrame
	err := wire.Decode(data, func(f wire.Field) error {
		if f.WireType != wire.TypeBytes {
			return nil
		}
		switch f.Num {
		case 1:
			v, err := unmarshalWatchConnected(f.Bytes)
			if err != nil {
				return err
			}
			out.Kind = "connected"
			out.Connected = &v
		case 2:
			v, err := unmarshalWatchRows(f.Bytes)
			if err != nil {
				return err
			}
			out.Kind = "rows"
			out.Rows = &v
		case 3:
			v, err := unmarshalWatchCleared(f.Bytes)
			if err != nil {
				return err
			}
			out.Kind = "cleared"
			out.Cleared = &v
		case 4:
			v, err := unmarshalWatchCursorTooOld(f.Bytes)
			if err != nil {
				return err
			}
			out.Kind = "cursor_too_old"
			out.CursorTooOld = &v
		case 5:
			v, err := unmarshalWatchHeartbeat(f.Bytes)
			if err != nil {
				return err
			}
			out.Kind = "heartbeat"
			out.Heartbeat = &v
		case 6:
			out.Kind = "agent_state"
		case 7:
			out.Kind = "computer_actions"
		case 8:
			out.Kind = "agent_state_changed"
		case 9:
			v, err := unmarshalWatchTurnFailed(f.Bytes)
			if err != nil {
				return err
			}
			out.Kind = "turn_failed"
			out.TurnFailed = &v
		case 10:
			v, err := unmarshalWatchRosterChanged(f.Bytes)
			if err != nil {
				return err
			}
			out.Kind = "roster_changed"
			out.RosterChanged = &v
		case 11:
			out.Kind = "box_state"
		}
		return nil
	})
	return out, err
}

// WatchTranscripts opens the GrokBotService/WatchGrokBotTranscripts server stream,
// hydrating any omitted entry bodies before passing each decoded frame to onFrame.
func (c *Client) WatchTranscripts(ctx context.Context, req WatchTranscriptsRequest, onFrame func(TranscriptWatchFrame) error) error {
	if req.InlineBodyMaxBytes == 0 {
		req.InlineBodyMaxBytes = 65536
	}
	return c.RPC.ServerStream(ctx, ServiceGrokBot, "WatchGrokBotTranscripts", req.MarshalProto(), func(payload []byte) error {
		frame, err := UnmarshalWatchFrame(payload)
		if err != nil {
			return err
		}
		if frame.Rows != nil && len(frame.Rows.Entries) > 0 {
			if err := c.hydrateOmittedEntries(ctx, frame.Rows.Entries); err != nil {
				return fmt.Errorf("fetch omitted transcript bodies: %w", err)
			}
		}
		if onFrame != nil {
			return onFrame(frame)
		}
		return nil
	})
}
