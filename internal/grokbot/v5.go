package grokbot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"agent-bridge/internal/wire"
)

// Enum constants from aiserver/v1/types.proto and agent/v1/types.proto.
const (
	TodoStatusUnspecified uint64 = 0
	TodoStatusPending     uint64 = 1
	TodoStatusInProgress  uint64 = 2
	TodoStatusCompleted   uint64 = 3
	TodoStatusCancelled   uint64 = 4

	HarnessKindUnspecified uint64 = 0
	HarnessKindBox         uint64 = 1
	HarnessKindTemporal    uint64 = 2

	ConnectorTypeUnspecified uint64 = 0
	ConnectorTypeUser        uint64 = 1
	ConnectorTypeTeam        uint64 = 2
)

func todoStatusName(v uint64) string {
	switch v {
	case TodoStatusUnspecified:
		return "UNSPECIFIED"
	case TodoStatusPending:
		return "PENDING"
	case TodoStatusInProgress:
		return "IN_PROGRESS"
	case TodoStatusCompleted:
		return "COMPLETED"
	case TodoStatusCancelled:
		return "CANCELLED"
	default:
		return strconv.FormatUint(v, 10)
	}
}

func harnessKindName(v uint64) string {
	switch v {
	case HarnessKindUnspecified:
		return "UNSPECIFIED"
	case HarnessKindBox:
		return "BOX"
	case HarnessKindTemporal:
		return "TEMPORAL"
	default:
		return strconv.FormatUint(v, 10)
	}
}

func connectorTypeName(v uint64) string {
	switch v {
	case ConnectorTypeUnspecified:
		return "UNSPECIFIED"
	case ConnectorTypeUser:
		return "USER"
	case ConnectorTypeTeam:
		return "TEAM"
	default:
		return strconv.FormatUint(v, 10)
	}
}

func unmarshalStringMapEntry(data []byte) (string, string, error) {
	var k, v string
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				k = string(f.Bytes)
			}
		case 2:
			if f.WireType == wire.TypeBytes {
				v = string(f.Bytes)
			}
		}
		return nil
	})
	return k, v, err
}

// --- 1. AdminGetGrokBotAgentDefinition ---

// AgentDefinitionSlack maps to aiserver.v1.GrokBotAgentDefinitionSlack.
type AgentDefinitionSlack struct {
	Linked               bool   `json:"linked"`
	AppID                string `json:"app_id,omitempty"`
	BotUserID            string `json:"bot_user_id,omitempty"`
	TeamID               string `json:"team_id,omitempty"`
	WorkspaceName        string `json:"workspace_name,omitempty"`
	LinkedAtMs           *int64 `json:"linked_at_ms,omitempty"`
	PendingAdminApproval bool   `json:"pending_admin_approval,omitempty"`
	PendingReinstall     bool   `json:"pending_reinstall,omitempty"`
}

// AgentDefinitionIdentity maps to aiserver.v1.GrokBotAgentDefinitionIdentity.
type AgentDefinitionIdentity struct {
	ID              string                `json:"id"`
	AgentID         string                `json:"agent_id"`
	LegacyAgentID   string                `json:"legacy_agent_id,omitempty"`
	AuthID          string                `json:"auth_id,omitempty"`
	UserID          int32                 `json:"user_id,omitempty"`
	Name            string                `json:"name"`
	Description     string                `json:"description,omitempty"`
	Title           string                `json:"title,omitempty"`
	Role            string                `json:"role,omitempty"`
	AvatarShape     string                `json:"avatar_shape,omitempty"`
	AvatarColor     string                `json:"avatar_color,omitempty"`
	HasCustomAvatar bool                  `json:"has_custom_avatar,omitempty"`
	Harness         string                `json:"harness,omitempty"`
	Kind            string                `json:"kind,omitempty"`
	Visibility      string                `json:"visibility,omitempty"`
	TeamID          *int32                `json:"team_id,omitempty"`
	CreatedAtMs     int64                 `json:"created_at_ms,omitempty"`
	UpdatedAtMs     int64                 `json:"updated_at_ms,omitempty"`
	DeletedAtMs     *int64                `json:"deleted_at_ms,omitempty"`
	Slack           *AgentDefinitionSlack `json:"slack,omitempty"`
}

// AgentDefinitionSession maps to aiserver.v1.GrokBotAgentDefinitionSession.
type AgentDefinitionSession struct {
	SessionID      string `json:"session_id"`
	Kind           string `json:"kind,omitempty"`
	CreatedAtMs    int64  `json:"created_at_ms,omitempty"`
	UpdatedAtMs    int64  `json:"updated_at_ms,omitempty"`
	LastActivityMs *int64 `json:"last_activity_at_ms,omitempty"`
	BoxKey         string `json:"box_key,omitempty"`
}

// AgentDefinitionRef maps to aiserver.v1.GrokBotAgentDefinitionAgentRef.
type AgentDefinitionRef struct {
	ID      string `json:"id"`
	AgentID string `json:"agent_id"`
	Name    string `json:"name,omitempty"`
	Harness string `json:"harness,omitempty"`
	Kind    string `json:"kind,omitempty"`
}

// AgentDefinitionTemplateImport maps to aiserver.v1.GrokBotAgentDefinitionTemplateImport.
type AgentDefinitionTemplateImport struct {
	TemplateID        string `json:"template_id,omitempty"`
	TemplateVersionID string `json:"template_version_id,omitempty"`
	ImportType        string `json:"import_type,omitempty"`
	ImportedAtMs      int64  `json:"imported_at_ms,omitempty"`
	TemplateName      string `json:"template_name,omitempty"`
	TemplateVersion   uint32 `json:"template_version,omitempty"`
	ShareID           string `json:"share_id,omitempty"`
}

// AgentDefinitionMemoryShard maps to aiserver.v1.GrokBotAgentDefinitionMemoryShard (metadata only).
type AgentDefinitionMemoryShard struct {
	Scope         string   `json:"scope,omitempty"`
	ScopeKey      string   `json:"scope_key,omitempty"`
	Version       uint32   `json:"version"`
	BoxBackfilled bool     `json:"box_backfilled,omitempty"`
	UpdatedAtMs   int64    `json:"updated_at_ms,omitempty"`
	ProfileBytes  int      `json:"profile_bytes,omitempty"`
	LogKeys       []string `json:"log_keys,omitempty"`
}

// AgentDefinitionSkill maps to metadata of aiserver.v1.GrokBotAgentDefinitionSkill.
type AgentDefinitionSkill struct {
	ID           string `json:"id"`
	Description  string `json:"description,omitempty"`
	ContentBytes int    `json:"content_bytes,omitempty"`
}

// AgentDefinitionMcpServer maps to aiserver.v1.GrokBotAgentDefinitionMcpServer.
type AgentDefinitionMcpServer struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Type        string  `json:"type,omitempty"`
	Scope       string  `json:"scope,omitempty"`
	PluginID    *string `json:"plugin_id,omitempty"`
	CreatedAtMs int64   `json:"created_at_ms,omitempty"`
}

// UserMcpServerSettings maps to aiserver.v1.GrokBotUserMcpServerSettings.
type UserMcpServerSettings struct {
	ServerID           string   `json:"server_id"`
	CustomInstructions *string  `json:"custom_instructions,omitempty"`
	DisabledTools      []string `json:"disabled_tools,omitempty"`
}

// UserAutoReviewInstructions maps to aiserver.v1.GrokBotUserAutoReviewInstructions.
type UserAutoReviewInstructions struct {
	IsEnabled         bool     `json:"is_enabled"`
	AllowInstructions []string `json:"allow_instructions,omitempty"`
	BlockInstructions []string `json:"block_instructions,omitempty"`
}

// UserMcpSettings maps to aiserver.v1.GrokBotUserMcpSettings.
type UserMcpSettings struct {
	Servers                  []UserMcpServerSettings     `json:"servers,omitempty"`
	CustomInstructionsByName map[string]string           `json:"custom_instructions_by_name,omitempty"`
	UserTimeZone             *string                     `json:"user_time_zone,omitempty"`
	UserTimeZoneOverride     *string                     `json:"user_time_zone_override,omitempty"`
	UpdatedAtMs              int64                       `json:"updated_at_ms,omitempty"`
	AutoReviewInstructions   *UserAutoReviewInstructions `json:"auto_review_instructions,omitempty"`
}

// AgentDefinition maps to aiserver.v1.GrokBotAgentDefinition.
type AgentDefinition struct {
	Sessions        []AgentDefinitionSession        `json:"sessions,omitempty"`
	RoomMembers     []AgentDefinitionRef            `json:"room_members,omitempty"`
	MemberOfRooms   []AgentDefinitionRef            `json:"member_of_rooms,omitempty"`
	TemplateImports []AgentDefinitionTemplateImport `json:"template_imports,omitempty"`
	MemoryShards    []AgentDefinitionMemoryShard    `json:"memory_shards,omitempty"`
	Routines        []AgentAutomation               `json:"routines,omitempty"`
	RecipeSkills    []AgentDefinitionSkill          `json:"recipe_skills,omitempty"`
	McpSettings     *UserMcpSettings                `json:"mcp_settings,omitempty"`
	McpServers      []AgentDefinitionMcpServer      `json:"mcp_servers,omitempty"`
}

// AgentDefinitionResult maps to aiserver.v1.AdminGetGrokBotAgentDefinitionResponse.
type AgentDefinitionResult struct {
	Identity   *AgentDefinitionIdentity `json:"identity,omitempty"`
	Definition *AgentDefinition         `json:"definition,omitempty"`
	Refusal    string                   `json:"refusal,omitempty"`
}

func marshalAdminGetAgentDefinitionRequest(agentRef string, identityOnly bool) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentRef)
	b = wire.AppendBoolField(b, 2, identityOnly)
	return b
}

func unmarshalDefinitionSlack(data []byte) (AgentDefinitionSlack, error) {
	var s AgentDefinitionSlack
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.Linked = f.Varint != 0
		case 2:
			s.AppID = string(f.Bytes)
		case 3:
			s.BotUserID = string(f.Bytes)
		case 4:
			s.TeamID = string(f.Bytes)
		case 5:
			s.WorkspaceName = string(f.Bytes)
		case 6:
			v := int64(f.Varint)
			s.LinkedAtMs = &v
		case 7:
			s.PendingAdminApproval = f.Varint != 0
		case 8:
			s.PendingReinstall = f.Varint != 0
		}
		return nil
	})
	return s, err
}

func unmarshalDefinitionIdentity(data []byte) (AgentDefinitionIdentity, error) {
	var id AgentDefinitionIdentity
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			id.ID = string(f.Bytes)
		case 2:
			id.AgentID = string(f.Bytes)
		case 3:
			id.LegacyAgentID = string(f.Bytes)
		case 4:
			id.AuthID = string(f.Bytes)
		case 5:
			id.UserID = int32(f.Varint)
		case 6:
			id.Name = string(f.Bytes)
		case 7:
			id.Description = string(f.Bytes)
		case 8:
			id.Title = string(f.Bytes)
		case 9:
			id.Role = string(f.Bytes)
		case 10:
			id.AvatarShape = string(f.Bytes)
		case 11:
			id.AvatarColor = string(f.Bytes)
		case 12:
			id.HasCustomAvatar = f.Varint != 0
		case 13:
			id.Harness = string(f.Bytes)
		case 14:
			id.Kind = string(f.Bytes)
		case 15:
			id.Visibility = string(f.Bytes)
		case 16:
			v := int32(f.Varint)
			id.TeamID = &v
		case 17:
			id.CreatedAtMs = int64(f.Varint)
		case 18:
			id.UpdatedAtMs = int64(f.Varint)
		case 19:
			v := int64(f.Varint)
			id.DeletedAtMs = &v
		case 20:
			if f.WireType == wire.TypeBytes {
				s, err := unmarshalDefinitionSlack(f.Bytes)
				if err != nil {
					return err
				}
				id.Slack = &s
			}
		}
		return nil
	})
	return id, err
}

func unmarshalDefinitionSession(data []byte) (AgentDefinitionSession, error) {
	var s AgentDefinitionSession
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.SessionID = string(f.Bytes)
		case 2:
			s.Kind = string(f.Bytes)
		case 3:
			s.CreatedAtMs = int64(f.Varint)
		case 4:
			s.UpdatedAtMs = int64(f.Varint)
		case 5:
			v := int64(f.Varint)
			s.LastActivityMs = &v
		case 6:
			s.BoxKey = string(f.Bytes)
		}
		return nil
	})
	return s, err
}

func unmarshalDefinitionRef(data []byte) (AgentDefinitionRef, error) {
	var r AgentDefinitionRef
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			r.ID = string(f.Bytes)
		case 2:
			r.AgentID = string(f.Bytes)
		case 3:
			r.Name = string(f.Bytes)
		case 4:
			r.Harness = string(f.Bytes)
		case 5:
			r.Kind = string(f.Bytes)
		}
		return nil
	})
	return r, err
}

func unmarshalDefinitionTemplateImport(data []byte) (AgentDefinitionTemplateImport, error) {
	var ti AgentDefinitionTemplateImport
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			ti.TemplateID = string(f.Bytes)
		case 2:
			ti.TemplateVersionID = string(f.Bytes)
		case 3:
			ti.ImportType = string(f.Bytes)
		case 4:
			ti.ImportedAtMs = int64(f.Varint)
		case 5:
			ti.TemplateName = string(f.Bytes)
		case 6:
			ti.TemplateVersion = uint32(f.Varint)
		case 7:
			ti.ShareID = string(f.Bytes)
		}
		return nil
	})
	return ti, err
}

func unmarshalMemoryFolderMeta(data []byte) (profileBytes int, logKeys []string, err error) {
	seen := make(map[string]struct{})
	err = wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				profileBytes = len(f.Bytes)
			}
		case 2:
			if f.WireType == wire.TypeBytes {
				k, _, kerr := unmarshalStringMapEntry(f.Bytes)
				if kerr != nil {
					return kerr
				}
				if _, ok := seen[k]; !ok {
					seen[k] = struct{}{}
					logKeys = append(logKeys, k)
				}
			}
		}
		return nil
	})
	sort.Strings(logKeys)
	return profileBytes, logKeys, err
}

func unmarshalDefinitionMemoryShard(data []byte) (AgentDefinitionMemoryShard, error) {
	var ms AgentDefinitionMemoryShard
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			ms.Scope = string(f.Bytes)
		case 2:
			ms.ScopeKey = string(f.Bytes)
		case 3:
			ms.Version = uint32(f.Varint)
		case 4:
			ms.BoxBackfilled = f.Varint != 0
		case 5:
			ms.UpdatedAtMs = int64(f.Varint)
		case 6:
			if f.WireType == wire.TypeBytes {
				pb, keys, err := unmarshalMemoryFolderMeta(f.Bytes)
				if err != nil {
					return err
				}
				ms.ProfileBytes = pb
				ms.LogKeys = keys
			}
		}
		return nil
	})
	return ms, err
}

func unmarshalDefinitionSkill(data []byte) (AgentDefinitionSkill, error) {
	var s AgentDefinitionSkill
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.ID = string(f.Bytes)
		case 2:
			s.Description = string(f.Bytes)
		case 3:
			s.ContentBytes = len(f.Bytes)
		}
		return nil
	})
	return s, err
}

func unmarshalDefinitionMcpServer(data []byte) (AgentDefinitionMcpServer, error) {
	var m AgentDefinitionMcpServer
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			m.ID = string(f.Bytes)
		case 2:
			m.Name = string(f.Bytes)
		case 3:
			m.Type = string(f.Bytes)
		case 4:
			m.Scope = string(f.Bytes)
		case 5:
			v := string(f.Bytes)
			m.PluginID = &v
		case 6:
			m.CreatedAtMs = int64(f.Varint)
		}
		return nil
	})
	return m, err
}

func unmarshalUserMcpServerSettings(data []byte) (UserMcpServerSettings, error) {
	var s UserMcpServerSettings
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.ServerID = string(f.Bytes)
		case 2:
			v := string(f.Bytes)
			s.CustomInstructions = &v
		case 3:
			s.DisabledTools = append(s.DisabledTools, string(f.Bytes))
		}
		return nil
	})
	return s, err
}

func unmarshalUserAutoReviewInstructions(data []byte) (UserAutoReviewInstructions, error) {
	var a UserAutoReviewInstructions
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			a.IsEnabled = f.Varint != 0
		case 2:
			a.AllowInstructions = append(a.AllowInstructions, string(f.Bytes))
		case 3:
			a.BlockInstructions = append(a.BlockInstructions, string(f.Bytes))
		}
		return nil
	})
	return a, err
}

func unmarshalUserMcpSettings(data []byte) (UserMcpSettings, error) {
	var ms UserMcpSettings
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				s, err := unmarshalUserMcpServerSettings(f.Bytes)
				if err != nil {
					return err
				}
				ms.Servers = append(ms.Servers, s)
			}
		case 2:
			if f.WireType == wire.TypeBytes {
				k, v, err := unmarshalStringMapEntry(f.Bytes)
				if err != nil {
					return err
				}
				if ms.CustomInstructionsByName == nil {
					ms.CustomInstructionsByName = make(map[string]string)
				}
				ms.CustomInstructionsByName[k] = v
			}
		case 3:
			v := string(f.Bytes)
			ms.UserTimeZone = &v
		case 4:
			v := string(f.Bytes)
			ms.UserTimeZoneOverride = &v
		case 5:
			ms.UpdatedAtMs = int64(f.Varint)
		case 6:
			if f.WireType == wire.TypeBytes {
				ar, err := unmarshalUserAutoReviewInstructions(f.Bytes)
				if err != nil {
					return err
				}
				ms.AutoReviewInstructions = &ar
			}
		}
		return nil
	})
	return ms, err
}

func unmarshalAgentDefinition(data []byte) (AgentDefinition, error) {
	var def AgentDefinition
	err := wire.Decode(data, func(f wire.Field) error {
		if f.WireType != wire.TypeBytes {
			return nil
		}
		switch f.Num {
		case 1:
			v, err := unmarshalDefinitionSession(f.Bytes)
			if err != nil {
				return err
			}
			def.Sessions = append(def.Sessions, v)
		case 2:
			v, err := unmarshalDefinitionRef(f.Bytes)
			if err != nil {
				return err
			}
			def.RoomMembers = append(def.RoomMembers, v)
		case 3:
			v, err := unmarshalDefinitionRef(f.Bytes)
			if err != nil {
				return err
			}
			def.MemberOfRooms = append(def.MemberOfRooms, v)
		case 4:
			v, err := unmarshalDefinitionTemplateImport(f.Bytes)
			if err != nil {
				return err
			}
			def.TemplateImports = append(def.TemplateImports, v)
		case 5:
			v, err := unmarshalDefinitionMemoryShard(f.Bytes)
			if err != nil {
				return err
			}
			def.MemoryShards = append(def.MemoryShards, v)
		case 6:
			v, err := unmarshalAgentAutomation(f.Bytes)
			if err != nil {
				return err
			}
			def.Routines = append(def.Routines, v)
		case 7:
			v, err := unmarshalDefinitionSkill(f.Bytes)
			if err != nil {
				return err
			}
			def.RecipeSkills = append(def.RecipeSkills, v)
		case 8:
			v, err := unmarshalUserMcpSettings(f.Bytes)
			if err != nil {
				return err
			}
			def.McpSettings = &v
		case 9:
			v, err := unmarshalDefinitionMcpServer(f.Bytes)
			if err != nil {
				return err
			}
			def.McpServers = append(def.McpServers, v)
		}
		return nil
	})
	return def, err
}

func unmarshalAdminGetAgentDefinitionResponse(data []byte) (AgentDefinitionResult, error) {
	var out AgentDefinitionResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				id, err := unmarshalDefinitionIdentity(f.Bytes)
				if err != nil {
					return err
				}
				out.Identity = &id
			}
		case 2:
			if f.WireType == wire.TypeBytes {
				def, err := unmarshalAgentDefinition(f.Bytes)
				if err != nil {
					return err
				}
				out.Definition = &def
			}
		case 3:
			if f.WireType == wire.TypeBytes {
				out.Refusal = string(f.Bytes)
			}
		}
		return nil
	})
	return out, err
}

// GetAgentDefinition calls GrokBotService/AdminGetGrokBotAgentDefinition.
func (c *Client) GetAgentDefinition(ctx context.Context, agentRef string, identityOnly bool) (AgentDefinitionResult, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "AdminGetGrokBotAgentDefinition", marshalAdminGetAgentDefinitionRequest(agentRef, identityOnly))
	if err != nil {
		return AgentDefinitionResult{}, err
	}
	return unmarshalAdminGetAgentDefinitionResponse(raw)
}

// --- 2. ListGrokBotAgentTodos ---

// TodoItem maps to agent.v1.TodoItem.
type TodoItem struct {
	ID           string   `json:"id"`
	Content      string   `json:"content"`
	Status       string   `json:"status"`
	StatusCode   uint64   `json:"status_code"`
	CreatedAt    int64    `json:"created_at,omitempty"`
	UpdatedAt    int64    `json:"updated_at,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
}

func unmarshalTodoItem(data []byte) (TodoItem, error) {
	item := TodoItem{Status: todoStatusName(TodoStatusUnspecified)}
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			item.ID = string(f.Bytes)
		case 2:
			item.Content = string(f.Bytes)
		case 3:
			item.StatusCode = f.Varint
			item.Status = todoStatusName(f.Varint)
		case 4:
			item.CreatedAt = int64(f.Varint)
		case 5:
			item.UpdatedAt = int64(f.Varint)
		case 6:
			item.Dependencies = append(item.Dependencies, string(f.Bytes))
		}
		return nil
	})
	return item, err
}

func unmarshalListTodosResponse(data []byte) ([]TodoItem, error) {
	var out []TodoItem
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			item, err := unmarshalTodoItem(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, item)
		}
		return nil
	})
	return out, err
}

// ListAgentTodos calls GrokBotService/ListGrokBotAgentTodos.
func (c *Client) ListAgentTodos(ctx context.Context, agentID string) ([]TodoItem, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotAgentTodos", wire.AppendStringField(nil, 1, agentID))
	if err != nil {
		return nil, err
	}
	return unmarshalListTodosResponse(raw)
}

// --- 3. ListGrokBotAgentAutomations / ListGrokBotAccountAutomations ---

// AgentAutomation maps to aiserver.v1.GrokBotAgentAutomation.
type AgentAutomation struct {
	AutomationID string         `json:"automation_id"`
	RecordJSON   string         `json:"record_json,omitempty"`
	Record       map[string]any `json:"record,omitempty"`
}

// AccountAutomationGroup maps to aiserver.v1.GrokBotAccountAutomationGroup.
type AccountAutomationGroup struct {
	AgentID          string            `json:"agent_id"`
	Automations      []AgentAutomation `json:"automations,omitempty"`
	Unavailable      bool              `json:"unavailable,omitempty"`
	ReadIndividually bool              `json:"read_individually,omitempty"`
}

func unmarshalAgentAutomation(data []byte) (AgentAutomation, error) {
	var a AgentAutomation
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			a.AutomationID = string(f.Bytes)
		case 2:
			a.RecordJSON = string(f.Bytes)
		}
		return nil
	})
	if a.RecordJSON != "" {
		var parsed map[string]any
		if json.Unmarshal([]byte(a.RecordJSON), &parsed) == nil && parsed != nil {
			a.Record = parsed
		}
	}
	return a, err
}

func unmarshalListAgentAutomationsResponse(data []byte) ([]AgentAutomation, error) {
	var out []AgentAutomation
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			a, err := unmarshalAgentAutomation(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, a)
		}
		return nil
	})
	return out, err
}

func unmarshalAccountAutomationGroup(data []byte) (AccountAutomationGroup, error) {
	var g AccountAutomationGroup
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			g.AgentID = string(f.Bytes)
		case 2:
			if f.WireType == wire.TypeBytes {
				a, err := unmarshalAgentAutomation(f.Bytes)
				if err != nil {
					return err
				}
				g.Automations = append(g.Automations, a)
			}
		case 3:
			g.Unavailable = f.Varint != 0
		case 4:
			g.ReadIndividually = f.Varint != 0
		}
		return nil
	})
	return g, err
}

func unmarshalListAccountAutomationsResponse(data []byte) ([]AccountAutomationGroup, error) {
	var out []AccountAutomationGroup
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			g, err := unmarshalAccountAutomationGroup(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, g)
		}
		return nil
	})
	return out, err
}

// ListAgentAutomations calls GrokBotService/ListGrokBotAgentAutomations.
func (c *Client) ListAgentAutomations(ctx context.Context, agentID, timeZone string) ([]AgentAutomation, error) {
	var req []byte
	req = wire.AppendStringField(req, 1, agentID)
	if timeZone != "" {
		req = wire.AppendOptionalStringField(req, 2, timeZone)
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotAgentAutomations", req)
	if err != nil {
		return nil, err
	}
	return unmarshalListAgentAutomationsResponse(raw)
}

// ListAccountAutomations calls GrokBotService/ListGrokBotAccountAutomations.
func (c *Client) ListAccountAutomations(ctx context.Context, timeZone string, agentIDs []string) ([]AccountAutomationGroup, error) {
	var req []byte
	if timeZone != "" {
		req = wire.AppendOptionalStringField(req, 1, timeZone)
	}
	for _, id := range agentIDs {
		req = wire.AppendStringField(req, 2, id)
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotAccountAutomations", req)
	if err != nil {
		return nil, err
	}
	return unmarshalListAccountAutomationsResponse(raw)
}

// --- 4. Skills (ListGrokBotAgentSkills / AddGrokBotAgentSkill / RemoveGrokBotAgentSkill) ---

// AgentSkill maps to aiserver.v1.GrokBotAgentSkill.
type AgentSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Body        string `json:"body,omitempty"`
	Source      string `json:"source,omitempty"`
}

func unmarshalAgentSkill(data []byte) (AgentSkill, error) {
	var s AgentSkill
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.ID = string(f.Bytes)
		case 2:
			s.Name = string(f.Bytes)
		case 3:
			s.Description = string(f.Bytes)
		case 4:
			s.Body = string(f.Bytes)
		case 5:
			s.Source = string(f.Bytes)
		}
		return nil
	})
	return s, err
}

func unmarshalListAgentSkillsResponse(data []byte) ([]AgentSkill, error) {
	var out []AgentSkill
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			s, err := unmarshalAgentSkill(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return nil
	})
	return out, err
}

// ListAgentSkills calls GrokBotService/ListGrokBotAgentSkills.
func (c *Client) ListAgentSkills(ctx context.Context, agentID string) ([]AgentSkill, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotAgentSkills", wire.AppendStringField(nil, 1, agentID))
	if err != nil {
		return nil, err
	}
	return unmarshalListAgentSkillsResponse(raw)
}

// AgentPluginSkill maps to aiserver.v1.GrokBotAgentPluginSkill (metadata + optional content).
type AgentPluginSkill struct {
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	SourcePath   string   `json:"source_path,omitempty"`
	SourceURL    *string  `json:"source_url,omitempty"`
	ContentBytes int      `json:"content_bytes,omitempty"`
	Environments []string `json:"environments,omitempty"`
}

// AgentMarketplace maps to aiserver.v1.GrokBotAgentMarketplace.
type AgentMarketplace struct {
	MarketplaceID int64  `json:"marketplace_id"`
	DisplayName   string `json:"display_name"`
	Description   string `json:"description,omitempty"`
}

// AgentPlugin maps to the non-secret fields of aiserver.v1.GrokBotAgentPlugin.
// Secret-bearing fields (variables_json, mcp_config_json) are intentionally excluded.
type AgentPlugin struct {
	PluginID               int64              `json:"plugin_id"`
	Name                   string             `json:"name"`
	DisplayName            string             `json:"display_name,omitempty"`
	Description            string             `json:"description,omitempty"`
	LogoURL                *string            `json:"logo_url,omitempty"`
	OwnedByMarketplace     bool               `json:"owned_by_marketplace,omitempty"`
	InstallMode            string             `json:"install_mode,omitempty"`
	VariableNames          []string           `json:"variable_names,omitempty"`
	IsDeprecated           bool               `json:"is_deprecated,omitempty"`
	Skills                 []AgentPluginSkill `json:"skills,omitempty"`
	McpServerNames         []string           `json:"mcp_server_names,omitempty"`
	IsBotSkills            bool               `json:"is_bot_skills,omitempty"`
	ConnectorType          string             `json:"connector_type,omitempty"`
	HasConfiguredVariables bool               `json:"has_configured_variables,omitempty"`
}

// AgentPluginsResult maps to GetGrokBotAgentPluginsResponse / Add / Remove responses.
type AgentPluginsResult struct {
	Marketplace *AgentMarketplace `json:"marketplace,omitempty"`
	Plugins     []AgentPlugin     `json:"plugins,omitempty"`
	Skill       *AgentPluginSkill `json:"skill,omitempty"`
}

func unmarshalAgentPluginSkill(data []byte) (AgentPluginSkill, error) {
	var s AgentPluginSkill
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.Name = string(f.Bytes)
		case 2:
			s.Description = string(f.Bytes)
		case 3:
			s.SourcePath = string(f.Bytes)
		case 4:
			v := string(f.Bytes)
			s.SourceURL = &v
		case 5:
			s.ContentBytes = len(f.Bytes)
		case 6:
			s.Environments = append(s.Environments, string(f.Bytes))
		}
		return nil
	})
	return s, err
}

func unmarshalAgentMarketplace(data []byte) (AgentMarketplace, error) {
	var m AgentMarketplace
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			m.MarketplaceID = int64(f.Varint)
		case 2:
			m.DisplayName = string(f.Bytes)
		case 3:
			m.Description = string(f.Bytes)
		}
		return nil
	})
	return m, err
}

func unmarshalAgentPlugin(data []byte) (AgentPlugin, error) {
	var p AgentPlugin
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			p.PluginID = int64(f.Varint)
		case 2:
			p.Name = string(f.Bytes)
		case 3:
			p.DisplayName = string(f.Bytes)
		case 4:
			p.Description = string(f.Bytes)
		case 5:
			v := string(f.Bytes)
			p.LogoURL = &v
		case 6:
			p.OwnedByMarketplace = f.Varint != 0
		case 7:
			p.InstallMode = string(f.Bytes)
		case 8:
			p.VariableNames = append(p.VariableNames, string(f.Bytes))
		case 9:
			p.IsDeprecated = f.Varint != 0
		// Field 10 (mcp_config_json) intentionally omitted for secret safety.
		case 11:
			if f.WireType == wire.TypeBytes {
				sk, err := unmarshalAgentPluginSkill(f.Bytes)
				if err != nil {
					return err
				}
				p.Skills = append(p.Skills, sk)
			}
		case 12:
			p.McpServerNames = append(p.McpServerNames, string(f.Bytes))
		case 13:
			p.IsBotSkills = f.Varint != 0
		case 14:
			p.ConnectorType = connectorTypeName(f.Varint)
		// Field 15 (variables_json) intentionally omitted for secret safety.
		case 16:
			p.HasConfiguredVariables = f.Varint != 0
		}
		return nil
	})
	return p, err
}

func unmarshalAgentPluginsResult(data []byte, hasSkillField bool) (AgentPluginsResult, error) {
	var out AgentPluginsResult
	err := wire.Decode(data, func(f wire.Field) error {
		if f.WireType != wire.TypeBytes {
			return nil
		}
		switch f.Num {
		case 1:
			m, err := unmarshalAgentMarketplace(f.Bytes)
			if err != nil {
				return err
			}
			out.Marketplace = &m
		case 2:
			p, err := unmarshalAgentPlugin(f.Bytes)
			if err != nil {
				return err
			}
			out.Plugins = append(out.Plugins, p)
		case 3:
			if hasSkillField {
				sk, err := unmarshalAgentPluginSkill(f.Bytes)
				if err != nil {
					return err
				}
				out.Skill = &sk
			}
		}
		return nil
	})
	return out, err
}

// AddAgentSkill calls GrokBotService/AddGrokBotAgentSkill.
func (c *Client) AddAgentSkill(ctx context.Context, agentID, name, description, content string) (AgentPluginsResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AgentPluginsResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(content) == "" {
		return AgentPluginsResult{}, errors.New("skill content is required")
	}
	var req []byte
	req = wire.AppendStringField(req, 1, agentID)
	if name != "" {
		req = wire.AppendOptionalStringField(req, 2, name)
	}
	if description != "" {
		req = wire.AppendOptionalStringField(req, 3, description)
	}
	req = wire.AppendStringField(req, 4, content)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "AddGrokBotAgentSkill", req)
	if err != nil {
		return AgentPluginsResult{}, err
	}
	return unmarshalAgentPluginsResult(raw, true)
}

// RemoveAgentSkill calls GrokBotService/RemoveGrokBotAgentSkill.
func (c *Client) RemoveAgentSkill(ctx context.Context, agentID, name string) (AgentPluginsResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return AgentPluginsResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(name) == "" {
		return AgentPluginsResult{}, errors.New("skill name is required")
	}
	var req []byte
	req = wire.AppendStringField(req, 1, agentID)
	req = wire.AppendStringField(req, 2, name)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "RemoveGrokBotAgentSkill", req)
	if err != nil {
		return AgentPluginsResult{}, err
	}
	return unmarshalAgentPluginsResult(raw, false)
}

// --- 5. Secrets (ListGrokBotSecrets) ---

// SecretMetadata maps to aiserver.v1.GrokBotSecret (metadata only; no value field exists or is decoded).
type SecretMetadata struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	CreatedAtMs int64  `json:"created_at_ms,omitempty"`
	UpdatedAtMs int64  `json:"updated_at_ms,omitempty"`
}

func unmarshalSecretMetadata(data []byte) (SecretMetadata, error) {
	var s SecretMetadata
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				s.Name = string(f.Bytes)
			}
		case 2:
			if f.WireType == wire.TypeBytes {
				s.Description = string(f.Bytes)
			}
		case 3:
			s.CreatedAtMs = int64(f.Varint)
		case 4:
			s.UpdatedAtMs = int64(f.Varint)
		}
		// Any other field numbers (including hypothetical secret value fields) are intentionally ignored.
		return nil
	})
	return s, err
}

func unmarshalListSecretsResponse(data []byte) ([]SecretMetadata, error) {
	var out []SecretMetadata
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			s, err := unmarshalSecretMetadata(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return nil
	})
	return out, err
}

// ListSecrets calls GrokBotService/ListGrokBotSecrets.
func (c *Client) ListSecrets(ctx context.Context, agentID string) ([]SecretMetadata, error) {
	req := wire.AppendStringField(nil, 1, agentID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotSecrets", req)
	if err != nil {
		return nil, err
	}
	return unmarshalListSecretsResponse(raw)
}

// --- 6. Memory Shards (ListGrokBotMemoryShards) ---

// MemoryShardMetadata maps to metadata of aiserver.v1.GrokBotMemoryShard.
// No separate read RPC exists in GrokBotService; folder contents are summarized as sizes/keys only.
type MemoryShardMetadata struct {
	AgentID      string   `json:"agent_id"`
	Harness      string   `json:"harness"`
	HarnessCode  uint64   `json:"harness_code"`
	Version      uint32   `json:"version"`
	HasProfile   bool     `json:"has_profile"`
	ProfileBytes int      `json:"profile_bytes,omitempty"`
	LogCount     int      `json:"log_count"`
	LogKeys      []string `json:"log_keys,omitempty"`
}

func unmarshalMemoryShardMetadata(data []byte) (MemoryShardMetadata, error) {
	m := MemoryShardMetadata{
		Harness: harnessKindName(HarnessKindUnspecified),
	}
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			m.AgentID = string(f.Bytes)
		case 2:
			m.HarnessCode = f.Varint
			m.Harness = harnessKindName(f.Varint)
		case 3:
			if f.WireType == wire.TypeBytes {
				pb, keys, err := unmarshalMemoryFolderMeta(f.Bytes)
				if err != nil {
					return err
				}
				m.HasProfile = pb > 0
				m.ProfileBytes = pb
				m.LogKeys = keys
				m.LogCount = len(keys)
			}
		case 4:
			m.Version = uint32(f.Varint)
		}
		return nil
	})
	return m, err
}

func unmarshalListMemoryShardsResponse(data []byte) ([]MemoryShardMetadata, error) {
	var out []MemoryShardMetadata
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			s, err := unmarshalMemoryShardMetadata(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return nil
	})
	return out, err
}

// ListMemoryShards calls GrokBotService/ListGrokBotMemoryShards.
func (c *Client) ListMemoryShards(ctx context.Context) ([]MemoryShardMetadata, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotMemoryShards", nil)
	if err != nil {
		return nil, err
	}
	return unmarshalListMemoryShardsResponse(raw)
}

// --- 7. Plugins (GetGrokBotAgentPlugins) ---

// GetAgentPlugins calls GrokBotService/GetGrokBotAgentPlugins with include_mcp_config=false.
func (c *Client) GetAgentPlugins(ctx context.Context, agentID string) (AgentPluginsResult, error) {
	req := wire.AppendStringField(nil, 1, agentID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "GetGrokBotAgentPlugins", req)
	if err != nil {
		return AgentPluginsResult{}, err
	}
	return unmarshalAgentPluginsResult(raw, false)
}

// --- 8. Capabilities & User Runtime Settings ---

// RuntimeCapabilities maps to aiserver.v1.GrokBotRuntimeCapabilities.
type RuntimeCapabilities struct {
	DurableIdentityEnabled       bool `json:"durable_identity_enabled"`
	DurableIdentityWritesEnabled bool `json:"durable_identity_writes_enabled"`
	TemporalCreationEnabled      bool `json:"temporal_creation_enabled"`
	AgentMessagingEnabled        bool `json:"agent_messaging_enabled"`
	ServerRoomsEnabled           bool `json:"server_rooms_enabled"`
}

// SidebarSection maps to aiserver.v1.GrokBotSidebarSection.
type SidebarSection struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	AgentIDs []string `json:"agent_ids,omitempty"`
}

// UserRuntimeSettings maps to aiserver.v1.GrokBotUserRuntimeSettings.
type UserRuntimeSettings struct {
	UpdatedAtMs       int64            `json:"updated_at_ms,omitempty"`
	PinnedAgentIDs    []string         `json:"pinned_agent_ids,omitempty"`
	SidebarSections   []SidebarSection `json:"sidebar_sections,omitempty"`
	HasSeenOnboarding *bool            `json:"has_seen_onboarding,omitempty"`
}

func unmarshalRuntimeCapabilities(data []byte) (RuntimeCapabilities, error) {
	var c RuntimeCapabilities
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			c.DurableIdentityEnabled = f.Varint != 0
		case 2:
			c.DurableIdentityWritesEnabled = f.Varint != 0
		case 3:
			c.TemporalCreationEnabled = f.Varint != 0
		case 4:
			c.AgentMessagingEnabled = f.Varint != 0
		case 5:
			c.ServerRoomsEnabled = f.Varint != 0
		}
		return nil
	})
	return c, err
}

func unmarshalGetRuntimeCapabilitiesResponse(data []byte) (RuntimeCapabilities, error) {
	var out RuntimeCapabilities
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			c, err := unmarshalRuntimeCapabilities(f.Bytes)
			if err != nil {
				return err
			}
			out = c
		}
		return nil
	})
	return out, err
}

func unmarshalPinnedAgents(data []byte) ([]string, error) {
	var ids []string
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			ids = append(ids, string(f.Bytes))
		}
		return nil
	})
	return ids, err
}

func unmarshalSidebarSection(data []byte) (SidebarSection, error) {
	var s SidebarSection
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			s.ID = string(f.Bytes)
		case 2:
			s.Name = string(f.Bytes)
		case 3:
			s.AgentIDs = append(s.AgentIDs, string(f.Bytes))
		}
		return nil
	})
	return s, err
}

func unmarshalSidebarSections(data []byte) ([]SidebarSection, error) {
	var out []SidebarSection
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			s, err := unmarshalSidebarSection(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return nil
	})
	return out, err
}

func unmarshalUserRuntimeSettings(data []byte) (UserRuntimeSettings, error) {
	var s UserRuntimeSettings
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 5:
			s.UpdatedAtMs = int64(f.Varint)
		case 6:
			if f.WireType == wire.TypeBytes {
				ids, err := unmarshalPinnedAgents(f.Bytes)
				if err != nil {
					return err
				}
				s.PinnedAgentIDs = ids
			}
		case 7:
			if f.WireType == wire.TypeBytes {
				secs, err := unmarshalSidebarSections(f.Bytes)
				if err != nil {
					return err
				}
				s.SidebarSections = secs
			}
		case 8:
			v := f.Varint != 0
			s.HasSeenOnboarding = &v
		}
		return nil
	})
	return s, err
}

func unmarshalGetUserRuntimeSettingsResponse(data []byte) (UserRuntimeSettings, error) {
	var out UserRuntimeSettings
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			s, err := unmarshalUserRuntimeSettings(f.Bytes)
			if err != nil {
				return err
			}
			out = s
		}
		return nil
	})
	return out, err
}

// GetRuntimeCapabilities calls GrokBotService/GetGrokBotRuntimeCapabilities.
func (c *Client) GetRuntimeCapabilities(ctx context.Context) (RuntimeCapabilities, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "GetGrokBotRuntimeCapabilities", nil)
	if err != nil {
		return RuntimeCapabilities{}, err
	}
	return unmarshalGetRuntimeCapabilitiesResponse(raw)
}

// GetUserRuntimeSettings calls GrokBotService/GetGrokBotUserRuntimeSettings.
func (c *Client) GetUserRuntimeSettings(ctx context.Context) (UserRuntimeSettings, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "GetGrokBotUserRuntimeSettings", nil)
	if err != nil {
		return UserRuntimeSettings{}, err
	}
	return unmarshalGetUserRuntimeSettingsResponse(raw)
}

// --- 9. Templates (ListGrokBotTemplates) ---

// TemplateSummary maps to the names/ids/descriptions subset of aiserver.v1.GrokBotTemplate.
type TemplateSummary struct {
	ShareID     string `json:"share_id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

func unmarshalTemplateSummary(data []byte) (TemplateSummary, error) {
	var t TemplateSummary
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			t.ShareID = string(f.Bytes)
		case 2:
			t.Name = string(f.Bytes)
		case 12:
			t.Description = string(f.Bytes)
		}
		return nil
	})
	return t, err
}

func unmarshalListTemplatesResponse(data []byte) ([]TemplateSummary, error) {
	var out []TemplateSummary
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			t, err := unmarshalTemplateSummary(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		return nil
	})
	return out, err
}

// ListTemplates calls GrokBotService/ListGrokBotTemplates.
func (c *Client) ListTemplates(ctx context.Context) ([]TemplateSummary, error) {
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListGrokBotTemplates", nil)
	if err != nil {
		return nil, err
	}
	return unmarshalListTemplatesResponse(raw)
}

// --- 10. Sandbox Object Store (ListSandBoxStoreObjects & PresignSandBoxStoreWrites) ---

// SandBoxStoreObject maps to paths + sizes of aiserver.v1.SandBoxStoreObjectEntry.
type SandBoxStoreObject struct {
	RelPath   string `json:"rel_path"`
	SizeBytes int64  `json:"size_bytes"`
}

// ListSandBoxStoreObjectsPage maps to aiserver.v1.ListSandBoxStoreObjectsResponse.
type ListSandBoxStoreObjectsPage struct {
	Entries    []SandBoxStoreObject `json:"entries"`
	NextCursor string               `json:"next_cursor,omitempty"`
	Truncated  bool                 `json:"truncated,omitempty"`
}

func marshalListSandBoxStoreObjectsRequest(prefix, cursor string, maxEntries int32) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, prefix)
	b = wire.AppendStringField(b, 2, cursor)
	if maxEntries > 0 {
		b = wire.AppendInt64Field(b, 3, int64(maxEntries))
	}
	return b
}

func unmarshalSandBoxStoreObjectEntry(data []byte) (SandBoxStoreObject, error) {
	var o SandBoxStoreObject
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			o.RelPath = string(f.Bytes)
		case 3:
			o.SizeBytes = int64(f.Varint)
		}
		return nil
	})
	return o, err
}

func unmarshalListSandBoxStoreObjectsResponse(data []byte) (ListSandBoxStoreObjectsPage, error) {
	var page ListSandBoxStoreObjectsPage
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				o, err := unmarshalSandBoxStoreObjectEntry(f.Bytes)
				if err != nil {
					return err
				}
				page.Entries = append(page.Entries, o)
			}
		case 2:
			page.NextCursor = string(f.Bytes)
		case 3:
			page.Truncated = f.Varint != 0
		}
		return nil
	})
	return page, err
}

// ListSandBoxStoreObjects calls GrokBotService/ListSandBoxStoreObjects for one page.
func (c *Client) ListSandBoxStoreObjects(ctx context.Context, prefix, cursor string, maxEntries int32) (ListSandBoxStoreObjectsPage, error) {
	req := marshalListSandBoxStoreObjectsRequest(prefix, cursor, maxEntries)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ListSandBoxStoreObjects", req)
	if err != nil {
		return ListSandBoxStoreObjectsPage{}, err
	}
	return unmarshalListSandBoxStoreObjectsResponse(raw)
}

// SandBoxStoreWriteFile maps to aiserver.v1.SandBoxStoreWriteFile.
type SandBoxStoreWriteFile struct {
	RelPath          string
	SHA256           string
	SizeBytes        int64
	ContentAddressed bool
	IfMatchETag      string
	ExpectAbsent     bool
}

func (f SandBoxStoreWriteFile) MarshalProto() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, f.RelPath)
	b = wire.AppendStringField(b, 2, f.SHA256)
	b = wire.AppendInt64Field(b, 3, f.SizeBytes)
	b = wire.AppendBoolField(b, 4, f.ContentAddressed)
	b = wire.AppendStringField(b, 5, f.IfMatchETag)
	b = wire.AppendBoolField(b, 6, f.ExpectAbsent)
	return b
}

// SandBoxStoreWriteInstruction maps to aiserver.v1.SandBoxStoreWriteInstruction.
type SandBoxStoreWriteInstruction struct {
	RelPath      string
	URL          string
	Headers      map[string]string
	ExpiresAtMs  int64
	HasMultipart bool
}

func unmarshalWriteInstruction(data []byte) (SandBoxStoreWriteInstruction, error) {
	var inst SandBoxStoreWriteInstruction
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			inst.RelPath = string(f.Bytes)
		case 2:
			inst.URL = string(f.Bytes)
		case 3:
			if f.WireType == wire.TypeBytes {
				k, v, err := unmarshalStringMapEntry(f.Bytes)
				if err != nil {
					return err
				}
				if inst.Headers == nil {
					inst.Headers = make(map[string]string)
				}
				inst.Headers[k] = v
			}
		case 4:
			inst.ExpiresAtMs = int64(f.Varint)
		case 5:
			if f.WireType == wire.TypeBytes && len(f.Bytes) > 0 {
				inst.HasMultipart = true
			}
		}
		return nil
	})
	return inst, err
}

func unmarshalPresignWritesResponse(data []byte) ([]SandBoxStoreWriteInstruction, error) {
	var out []SandBoxStoreWriteInstruction
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			inst, err := unmarshalWriteInstruction(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, inst)
		}
		return nil
	})
	return out, err
}

// PresignSandBoxStoreWrites calls GrokBotService/PresignSandBoxStoreWrites.
func (c *Client) PresignSandBoxStoreWrites(ctx context.Context, files []SandBoxStoreWriteFile) ([]SandBoxStoreWriteInstruction, error) {
	var req []byte
	for _, f := range files {
		req = wire.AppendBytesField(req, 1, f.MarshalProto())
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "PresignSandBoxStoreWrites", req)
	if err != nil {
		return nil, err
	}
	return unmarshalPresignWritesResponse(raw)
}

// StorePutResult summarizes a completed single-PUT upload to the sandbox object store.
type StorePutResult struct {
	RelPath    string `json:"rel_path"`
	SizeBytes  int64  `json:"size_bytes"`
	SHA256     string `json:"sha256"`
	StatusCode int    `json:"status_code"`
	ETag       string `json:"etag,omitempty"`
}

// PutSandBoxStoreObject presigns a write via PresignSandBoxStoreWrites and uploads data via HTTP PUT.
func (c *Client) PutSandBoxStoreObject(ctx context.Context, relPath string, data []byte, ifMatchETag string, expectAbsent bool) (StorePutResult, error) {
	cleanPath := strings.TrimLeft(strings.TrimSpace(relPath), "/")
	if cleanPath == "" {
		return StorePutResult{}, errors.New("remote_path is required")
	}
	sum := sha256.Sum256(data)
	sumHex := hex.EncodeToString(sum[:])

	insts, err := c.PresignSandBoxStoreWrites(ctx, []SandBoxStoreWriteFile{{
		RelPath:      cleanPath,
		SHA256:       sumHex,
		SizeBytes:    int64(len(data)),
		IfMatchETag:  ifMatchETag,
		ExpectAbsent: expectAbsent,
	}})
	if err != nil {
		return StorePutResult{}, err
	}
	if len(insts) == 0 {
		return StorePutResult{}, fmt.Errorf("presign write %s: empty instructions", cleanPath)
	}
	var inst SandBoxStoreWriteInstruction
	found := false
	for _, candidate := range insts {
		if candidate.RelPath == cleanPath || candidate.RelPath == "" {
			inst = candidate
			found = true
			break
		}
	}
	if !found {
		inst = insts[0]
	}
	if inst.HasMultipart && strings.TrimSpace(inst.URL) == "" {
		return StorePutResult{}, fmt.Errorf("presign write %s: server requested multipart upload, which is not supported", cleanPath)
	}
	if strings.TrimSpace(inst.URL) == "" {
		return StorePutResult{}, fmt.Errorf("presign write %s: empty upload URL", cleanPath)
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, inst.URL, bytes.NewReader(data))
	if err != nil {
		return StorePutResult{}, fmt.Errorf("build PUT request for %s: %w", cleanPath, err)
	}
	req.ContentLength = int64(len(data))
	for k, v := range inst.Headers {
		req.Header.Set(k, v)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return StorePutResult{}, fmt.Errorf("upload %s: %w", cleanPath, err)
	}
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return StorePutResult{}, fmt.Errorf("upload %s: HTTP %d: %s", cleanPath, resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	return StorePutResult{
		RelPath:    cleanPath,
		SizeBytes:  int64(len(data)),
		SHA256:     sumHex,
		StatusCode: resp.StatusCode,
		ETag:       strings.TrimSpace(resp.Header.Get("ETag")),
	}, nil
}
