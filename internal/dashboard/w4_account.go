package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for the DashboardService account settings messages. Field numbers
// come from spec/proto/aiserver/v1/types.proto.

var schemaSetHardLimitRequest = &wire.Schema{Name: "SetHardLimitRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "team_id", Kind: wire.KInt32, Optional: true},
	{Num: 2, Name: "hard_limit", Kind: wire.KInt32},
	{Num: 3, Name: "no_usage_based_allowed", Kind: wire.KBool},
	{Num: 4, Name: "hard_limit_per_user", Kind: wire.KInt32, Optional: true},
	{Num: 5, Name: "preserve_hard_limit_per_user", Kind: wire.KBool},
	{Num: 6, Name: "per_user_monthly_limit_dollars", Kind: wire.KInt32},
	{Num: 7, Name: "clear_per_user_monthly_limit_dollars", Kind: wire.KBool},
	{Num: 8, Name: "is_dynamic_team_limit", Kind: wire.KBool},
	{Num: 9, Name: "clear_conflicting_policy", Kind: wire.KBool},
	{Num: 10, Name: "auto_alerts_enabled", Kind: wire.KBool, Optional: true},
	{Num: 11, Name: "per_user_first_party_models_additional_budget_dollars", Kind: wire.KInt32, Optional: true},
	{Num: 12, Name: "clear_per_user_first_party_models_additional_budget_dollars", Kind: wire.KBool},
	{Num: 13, Name: "per_user_first_party_models_additional_budget_unlimited", Kind: wire.KBool, Optional: true},
	{Num: 14, Name: "clear_per_user_first_party_models_additional_budget_unlimited", Kind: wire.KBool},
}}

var schemaSetHardLimitResponse = &wire.Schema{Name: "SetHardLimitResponse", Fields: []wire.FieldSpec{}}

var schemaUpdateUserNameRequest = &wire.Schema{Name: "UpdateUserNameRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "first_name", Kind: wire.KString},
	{Num: 2, Name: "last_name", Kind: wire.KString},
}}

var schemaUpdateUserNameResponse = &wire.Schema{Name: "UpdateUserNameResponse", Fields: []wire.FieldSpec{}}

var schemaGetUserPrivacyModeRequest = &wire.Schema{Name: "GetUserPrivacyModeRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "inferred_privacy_mode", Kind: wire.KEnum},
	{Num: 2, Name: "team_id", Kind: wire.KInt32, Optional: true},
}}

var schemaGetUserPrivacyModeResponse = &wire.Schema{Name: "GetUserPrivacyModeResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "privacy_mode", Kind: wire.KEnum},
	{Num: 2, Name: "hours_remaining_in_grace_period", Kind: wire.KInt32},
	{Num: 3, Name: "is_enforced_by_team", Kind: wire.KBool},
	{Num: 4, Name: "is_not_migrated_to_server_source_of_truth", Kind: wire.KBool},
	{Num: 5, Name: "partner_data_share", Kind: wire.KBool},
	{Num: 6, Name: "has_acknowledged_grace_period_disclaimer", Kind: wire.KBool},
}}

// SetHardLimit calls DashboardService/SetHardLimit.
func (c *Client) SetHardLimit(ctx context.Context, req Message) (Message, error) {
	encoded, err := schemaSetHardLimitRequest.Encode(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "SetHardLimit", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaSetHardLimitResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("SetHardLimit", err)
	}
	return resp, nil
}

// UpdateUserName calls DashboardService/UpdateUserName.
func (c *Client) UpdateUserName(ctx context.Context, firstName, lastName string) error {
	encoded, err := schemaUpdateUserNameRequest.Encode(map[string]any{
		"first_name": firstName,
		"last_name":  lastName,
	})
	if err != nil {
		return err
	}
	raw, err := c.call(ctx, "UpdateUserName", encoded)
	if err != nil {
		return err
	}
	if _, err := schemaUpdateUserNameResponse.Decode(raw); err != nil {
		return decodeErr("UpdateUserName", err)
	}
	return nil
}

// GetUserPrivacyMode calls DashboardService/GetUserPrivacyMode.
func (c *Client) GetUserPrivacyMode(ctx context.Context, inferred int32, teamID *int32) (Message, error) {
	values := map[string]any{"inferred_privacy_mode": inferred}
	if teamID != nil {
		values["team_id"] = *teamID
	}
	encoded, err := schemaGetUserPrivacyModeRequest.Encode(values)
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetUserPrivacyMode", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetUserPrivacyModeResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetUserPrivacyMode", err)
	}
	return resp, nil
}
