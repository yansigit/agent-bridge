package dashboard

import (
	"context"
	"fmt"

	"agent-bridge/internal/wire"
)

var schemaGetTeamsRequest = &wire.Schema{Name: "GetTeamsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "active_only", Kind: wire.KBool, Optional: true},
}}

var schemaGetTeamsResponse = &wire.Schema{Name: "GetTeamsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "teams", Kind: wire.KMessage, Repeated: true, Msg: schemaTeam},
}}

var schemaTeam = &wire.Schema{Name: "Team", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "id", Kind: wire.KInt32},
	{Num: 3, Name: "role", Kind: wire.KEnum},
	{Num: 4, Name: "seats", Kind: wire.KInt32},
	{Num: 5, Name: "has_billing", Kind: wire.KBool},
	{Num: 6, Name: "request_quota_per_seat", Kind: wire.KInt32},
	{Num: 7, Name: "privacy_mode_forced", Kind: wire.KBool},
	{Num: 8, Name: "allow_sso", Kind: wire.KBool},
	{Num: 9, Name: "admin_only_usage_pricing", Kind: wire.KBool},
	{Num: 10, Name: "subscription_status", Kind: wire.KString},
	{Num: 11, Name: "bedrock_iam_role", Kind: wire.KString},
	{Num: 12, Name: "verified", Kind: wire.KBool},
	{Num: 13, Name: "is_enterprise", Kind: wire.KBool},
	{Num: 14, Name: "privacy_mode_migration_opted_out", Kind: wire.KBool},
	{Num: 15, Name: "bedrock_external_id", Kind: wire.KString},
	{Num: 16, Name: "membership_type", Kind: wire.KString},
	{Num: 17, Name: "purchased_seats", Kind: wire.KInt32, Optional: true},
	{Num: 18, Name: "billing_cycle_start", Kind: wire.KInt64, Optional: true},
	{Num: 19, Name: "billing_cycle_end", Kind: wire.KInt64, Optional: true},
	{Num: 20, Name: "pricing_strategy", Kind: wire.KString, Optional: true},
	{Num: 21, Name: "total_committed_dollars", Kind: wire.KInt32, Optional: true},
	{Num: 22, Name: "data_sharing_discount_eligible", Kind: wire.KBool},
	{Num: 23, Name: "dashboard_analytics_requires_admin", Kind: wire.KBool},
	{Num: 24, Name: "individual_spend_limits_blocked", Kind: wire.KBool},
	{Num: 25, Name: "allow_domain_join", Kind: wire.KBool},
	{Num: 26, Name: "domain_join_domains", Kind: wire.KString, Repeated: true},
	{Num: 27, Name: "sso_enabled", Kind: wire.KBool},
	{Num: 28, Name: "customer_balance_cents", Kind: wire.KInt64, Optional: true},
	{Num: 29, Name: "scim_require_user_directory", Kind: wire.KBool},
	{Num: 30, Name: "self_serve_tiered_pricing_enabled", Kind: wire.KBool},
	{Num: 31, Name: "new_member_usage_promo_eligible", Kind: wire.KBool},
	{Num: 34, Name: "deleted_at_ms", Kind: wire.KInt64, Optional: true},
	{Num: 35, Name: "granted_permissions", Kind: wire.KString, Repeated: true},
	{Num: 36, Name: "is_direct_member", Kind: wire.KBool},
	{Num: 37, Name: "team_slug", Kind: wire.KString},
	{Num: 38, Name: "private_inference_enablement", Kind: wire.KEnum},
}}

var schemaGetTeamMembersRequest = &wire.Schema{Name: "GetTeamMembersRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "team_id", Kind: wire.KInt32},
}}

var schemaGetTeamMembersResponse = &wire.Schema{Name: "GetTeamMembersResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "team_members", Kind: wire.KMessage, Repeated: true, Msg: schemaTeamMember},
	{Num: 2, Name: "user_id", Kind: wire.KInt32},
	{Num: 3, Name: "is_scim_synced", Kind: wire.KBool},
}}

var schemaTeamMember = &wire.Schema{Name: "TeamMember", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "id", Kind: wire.KInt32},
	{Num: 3, Name: "role", Kind: wire.KEnum},
	{Num: 4, Name: "email", Kind: wire.KString},
	{Num: 5, Name: "is_removed", Kind: wire.KBool},
	{Num: 6, Name: "billing_tier", Kind: wire.KEnum},
	{Num: 7, Name: "pending_billing_tier", Kind: wire.KEnum},
	{Num: 8, Name: "role_is_managed", Kind: wire.KBool},
}}

// GetTeams calls DashboardService/GetTeams. active_only is emitted only when
// activeOnly is non-nil, even when it is false.
func (c *Client) GetTeams(ctx context.Context, activeOnly *bool) (Message, error) {
	values := map[string]any{}
	if activeOnly != nil {
		values["active_only"] = *activeOnly
	}
	req, err := schemaGetTeamsRequest.Encode(values)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetTeams", req)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetTeamsResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetTeams", err)
	}
	return resp, nil
}

// GetTeamMembers calls DashboardService/GetTeamMembers. teamID must be positive.
func (c *Client) GetTeamMembers(ctx context.Context, teamID int32) (Message, error) {
	if teamID <= 0 {
		return nil, fmt.Errorf("team id must be a positive integer, got %d", teamID)
	}
	req, err := schemaGetTeamMembersRequest.Encode(map[string]any{"team_id": teamID})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetTeamMembers", req)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetTeamMembersResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetTeamMembers", err)
	}
	return resp, nil
}
