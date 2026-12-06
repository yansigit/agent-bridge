package dashboard

import (
	"context"
	"fmt"

	"agent-bridge/internal/wire"
)

// Schemas for the SandMachine DashboardService RPCs. Field numbers come from
// spec/proto/aiserver/v1/types.proto.

var schemaSandMachine = &wire.Schema{Name: "SandMachine", Fields: []wire.FieldSpec{
	{Num: 1, Name: "machine_id", Kind: wire.KString},
	{Num: 2, Name: "label", Kind: wire.KString},
	{Num: 3, Name: "local_tool_permission", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "messages_enabled", Kind: wire.KBool},
}}

var schemaListSandMachinesRequest = &wire.Schema{Name: "ListSandMachinesRequest", Fields: []wire.FieldSpec{}}

var schemaListSandMachinesResponse = &wire.Schema{Name: "ListSandMachinesResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "machines", Kind: wire.KMessage, Repeated: true, Msg: schemaSandMachine},
}}

var schemaGetSandAccessStatusRequest = &wire.Schema{Name: "GetSandAccessStatusRequest", Fields: []wire.FieldSpec{}}

var schemaGetSandAccessStatusResponse = &wire.Schema{Name: "GetSandAccessStatusResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "state", Kind: wire.KEnum},
	{Num: 2, Name: "purchase_channel", Kind: wire.KEnum},
	{Num: 3, Name: "block_reason", Kind: wire.KEnum},
	{Num: 4, Name: "purchasable_tiers", Kind: wire.KString, Repeated: true},
	{Num: 6, Name: "is_paid_trial_plan", Kind: wire.KBool, Optional: true},
	{Num: 7, Name: "unpaid_admin_needs_paid_seat", Kind: wire.KBool},
	{Num: 9, Name: "privacy_disclaimer_required", Kind: wire.KBool},
	{Num: 10, Name: "can_skip_onboarding", Kind: wire.KBool},
	{Num: 11, Name: "pro_and_super_grok_plans_grant_access", Kind: wire.KBool},
}}

var schemaGetSandTrialClaimStatusRequest = &wire.Schema{Name: "GetSandTrialClaimStatusRequest", Fields: []wire.FieldSpec{}}

var schemaGetSandTrialClaimStatusResponse = &wire.Schema{Name: "GetSandTrialClaimStatusResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "status", Kind: wire.KEnum},
}}

var schemaUpdateSandMachineLabelRequest = &wire.Schema{Name: "UpdateSandMachineLabelRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "machine_id", Kind: wire.KString},
	{Num: 2, Name: "label", Kind: wire.KString},
}}

var schemaUpdateSandMachineLabelResponse = &wire.Schema{Name: "UpdateSandMachineLabelResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "machine", Kind: wire.KMessage, Msg: schemaSandMachine},
}}

var schemaUpdateSandMachineMessagesEnabledRequest = &wire.Schema{Name: "UpdateSandMachineMessagesEnabledRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "machine_id", Kind: wire.KString},
	{Num: 2, Name: "messages_enabled", Kind: wire.KBool},
}}

var schemaUpdateSandMachineMessagesEnabledResponse = &wire.Schema{Name: "UpdateSandMachineMessagesEnabledResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "machine", Kind: wire.KMessage, Msg: schemaSandMachine},
}}

var schemaGetSandMachineMessagesEnabledRequest = &wire.Schema{Name: "GetSandMachineMessagesEnabledRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "machine_id", Kind: wire.KString},
}}

var schemaGetSandMachineMessagesEnabledResponse = &wire.Schema{Name: "GetSandMachineMessagesEnabledResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "messages_enabled", Kind: wire.KBool},
}}

// ListSandMachines calls DashboardService/ListSandMachines with an empty request.
func (c *Client) ListSandMachines(ctx context.Context) (Message, error) {
	raw, err := c.call(ctx, "ListSandMachines", nil)
	if err != nil {
		return nil, err
	}
	resp, err := schemaListSandMachinesResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("ListSandMachines", err)
	}
	return resp, nil
}

// GetSandAccessStatus calls DashboardService/GetSandAccessStatus with an empty request.
func (c *Client) GetSandAccessStatus(ctx context.Context) (Message, error) {
	raw, err := c.call(ctx, "GetSandAccessStatus", nil)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetSandAccessStatusResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetSandAccessStatus", err)
	}
	return resp, nil
}

// GetSandTrialClaimStatus calls DashboardService/GetSandTrialClaimStatus with an
// empty request.
func (c *Client) GetSandTrialClaimStatus(ctx context.Context) (Message, error) {
	raw, err := c.call(ctx, "GetSandTrialClaimStatus", nil)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetSandTrialClaimStatusResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetSandTrialClaimStatus", err)
	}
	return resp, nil
}

// UpdateSandMachineLabel calls DashboardService/UpdateSandMachineLabel.
// machineID must be non-empty.
func (c *Client) UpdateSandMachineLabel(ctx context.Context, machineID, label string) (Message, error) {
	if machineID == "" {
		return nil, fmt.Errorf("machine id must not be empty")
	}
	req, err := schemaUpdateSandMachineLabelRequest.Encode(map[string]any{
		"machine_id": machineID,
		"label":      label,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "UpdateSandMachineLabel", req)
	if err != nil {
		return nil, err
	}
	resp, err := schemaUpdateSandMachineLabelResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("UpdateSandMachineLabel", err)
	}
	return resp, nil
}

// UpdateSandMachineMessagesEnabled calls
// DashboardService/UpdateSandMachineMessagesEnabled. machineID must be non-empty.
func (c *Client) UpdateSandMachineMessagesEnabled(ctx context.Context, machineID string, enabled bool) (Message, error) {
	if machineID == "" {
		return nil, fmt.Errorf("machine id must not be empty")
	}
	req, err := schemaUpdateSandMachineMessagesEnabledRequest.Encode(map[string]any{
		"machine_id":       machineID,
		"messages_enabled": enabled,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "UpdateSandMachineMessagesEnabled", req)
	if err != nil {
		return nil, err
	}
	resp, err := schemaUpdateSandMachineMessagesEnabledResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("UpdateSandMachineMessagesEnabled", err)
	}
	return resp, nil
}

// GetSandMachineMessagesEnabled calls
// DashboardService/GetSandMachineMessagesEnabled. machineID must be non-empty.
func (c *Client) GetSandMachineMessagesEnabled(ctx context.Context, machineID string) (Message, error) {
	if machineID == "" {
		return nil, fmt.Errorf("machine id must not be empty")
	}
	req, err := schemaGetSandMachineMessagesEnabledRequest.Encode(map[string]any{
		"machine_id": machineID,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetSandMachineMessagesEnabled", req)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetSandMachineMessagesEnabledResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetSandMachineMessagesEnabled", err)
	}
	return resp, nil
}
