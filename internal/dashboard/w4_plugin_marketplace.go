package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for the DashboardService plugin marketplace read messages. Field
// numbers come from spec/proto/aiserver/v1/types.proto. Schemas already
// declared by W4-9 (Plugin, Publisher, Marketplace, descriptors, ...) are
// reused from w4_plugins.go.

var schemaListMarketplacePluginsRequest = &wire.Schema{Name: "ListMarketplacePluginsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "search", Kind: wire.KString, Optional: true},
	{Num: 2, Name: "tags", Kind: wire.KString, Repeated: true},
	{Num: 3, Name: "page_size", Kind: wire.KInt32, Optional: true},
	{Num: 4, Name: "page_token", Kind: wire.KString, Optional: true},
	{Num: 5, Name: "marketplace_id", Kind: wire.KInt64, Optional: true},
	{Num: 6, Name: "publisher_id", Kind: wire.KInt64, Optional: true},
	{Num: 7, Name: "skip_team_admin_filter", Kind: wire.KBool, Optional: true},
	{Num: 8, Name: "exclude_cloud_agent_plugins", Kind: wire.KBool, Optional: true},
}}

var schemaListMarketplacePluginsResponse = &wire.Schema{Name: "ListMarketplacePluginsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugins", Kind: wire.KMessage, Repeated: true, Msg: schemaPlugin},
	{Num: 2, Name: "next_page_token", Kind: wire.KString, Optional: true},
	{Num: 3, Name: "has_more", Kind: wire.KBool},
}}

var schemaListMarketplacesRequest = &wire.Schema{Name: "ListMarketplacesRequest", Fields: []wire.FieldSpec{}}

var schemaListMarketplacesResponse = &wire.Schema{Name: "ListMarketplacesResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "marketplaces", Kind: wire.KMessage, Repeated: true, Msg: schemaMarketplace},
}}

var schemaGetManagedSkillsRequest = &wire.Schema{Name: "GetManagedSkillsRequest", Fields: []wire.FieldSpec{}}

var schemaGetManagedSkillsResponse = &wire.Schema{Name: "GetManagedSkillsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "skills", Kind: wire.KMessage, Repeated: true, Msg: schemaManagedSkill},
}}

var schemaManagedSkill = &wire.Schema{Name: "ManagedSkill", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "description", Kind: wire.KString},
	{Num: 3, Name: "content", Kind: wire.KString},
	{Num: 4, Name: "disable_model_invocation", Kind: wire.KBool},
	{Num: 5, Name: "environments", Kind: wire.KString, Repeated: true},
	{Num: 6, Name: "disabled_environments", Kind: wire.KString, Repeated: true},
	{Num: 7, Name: "enabled", Kind: wire.KBool, Optional: true},
	// proto gap: agent.v1.CustomModeDescriptor not in spec/proto; carried as raw bytes
	{Num: 8, Name: "custom_mode", Kind: wire.KBytes, Optional: true},
	{Num: 9, Name: "resources", Kind: wire.KMapStringString},
}}

var schemaGetTeamPluginPopularityRequest = &wire.Schema{Name: "GetTeamPluginPopularityRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "team_id", Kind: wire.KInt32},
	{Num: 2, Name: "use_replica", Kind: wire.KBool, Optional: true},
}}

var schemaGetTeamPluginPopularityResponse = &wire.Schema{Name: "GetTeamPluginPopularityResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "counts", Kind: wire.KMessage, Repeated: true, Msg: schemaTeamPluginPopularityCount},
}}

var schemaTeamPluginPopularityCount = &wire.Schema{Name: "TeamPluginPopularityCount", Fields: []wire.FieldSpec{
	{Num: 1, Name: "plugin_id", Kind: wire.KInt64},
	{Num: 2, Name: "member_install_count", Kind: wire.KInt32},
}}

// ListMarketplacePlugins calls DashboardService/ListMarketplacePlugins.
func (c *Client) ListMarketplacePlugins(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaListMarketplacePluginsRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "ListMarketplacePlugins", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaListMarketplacePluginsResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("ListMarketplacePlugins", err)
	}
	return resp, nil
}

// ListMarketplaces calls DashboardService/ListMarketplaces.
func (c *Client) ListMarketplaces(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaListMarketplacesRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "ListMarketplaces", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaListMarketplacesResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("ListMarketplaces", err)
	}
	return resp, nil
}

// GetManagedSkills calls DashboardService/GetManagedSkills.
func (c *Client) GetManagedSkills(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaGetManagedSkillsRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetManagedSkills", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetManagedSkillsResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetManagedSkills", err)
	}
	return resp, nil
}

// GetTeamPluginPopularity calls DashboardService/GetTeamPluginPopularity.
func (c *Client) GetTeamPluginPopularity(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaGetTeamPluginPopularityRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetTeamPluginPopularity", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetTeamPluginPopularityResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetTeamPluginPopularity", err)
	}
	return resp, nil
}
