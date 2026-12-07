package dashboard

import (
	"context"
	"time"

	"agent-bridge/internal/wire"
)

// SandUsageStatus maps to aiserver.v1.GetSandUsageStatusResponse.
// Nested SandUpgradeRecommendation (fields 9 and 12) and SandOnDemandSettings
// (field 13) messages are decoded with the schemas in w4_sand_usage.go.
type SandUsageStatus struct {
	CurrentPeriodStart            *time.Time `json:"current_period_start,omitempty"`
	NextResetTimestampUTC         *time.Time `json:"next_reset_timestamp_utc,omitempty"`
	UsagePercent                  *float64   `json:"usage_percent,omitempty"`
	IncludedLimitZero             bool       `json:"included_limit_zero"`
	AvailableBankedResetCount     int64      `json:"available_banked_reset_count"`
	UsesPooledEnterpriseAllowance bool       `json:"uses_pooled_enterprise_allowance"`
	HasAvailableUsage             bool       `json:"has_available_usage"`
	HasNonZeroIncludedLimit       bool       `json:"has_non_zero_included_limit"`
	UpgradeRecommendation         Message    `json:"upgrade_recommendation,omitempty"`
	SandTrialExpiresAt            *time.Time `json:"sand_trial_expires_at,omitempty"`
	SandTrialCancelable           bool       `json:"sand_trial_cancelable"`
	UpgradeRecommendations        []Message  `json:"upgrade_recommendations,omitempty"`
	OnDemandSettings              Message    `json:"on_demand_settings,omitempty"`
	IncludedUsageSuperGrokPlan    string     `json:"included_usage_super_grok_plan,omitempty"`
	GrokPlanLabel                 string     `json:"grok_plan_label,omitempty"`
	IsTeamSeat                    bool       `json:"is_team_seat"`
	CursorPlanName                string     `json:"cursor_plan_name"`
}

func decodeTimestampField(f wire.Field) (*time.Time, error) {
	if f.WireType != wire.TypeBytes {
		return nil, nil
	}
	ts, err := wire.DecodeTimestamp(f.Bytes)
	if err != nil {
		return nil, err
	}
	t := ts.Time()
	return &t, nil
}

func unmarshalSandUsageStatus(data []byte) (SandUsageStatus, error) {
	var out SandUsageStatus
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			t, err := decodeTimestampField(f)
			if err != nil {
				return err
			}
			if t != nil {
				out.CurrentPeriodStart = t
			}
		case 2:
			t, err := decodeTimestampField(f)
			if err != nil {
				return err
			}
			if t != nil {
				out.NextResetTimestampUTC = t
			}
		case 3:
			if f.WireType == wire.TypeI64 {
				v := wire.Float64(f)
				out.UsagePercent = &v
			}
		case 4:
			if f.WireType == wire.TypeVarint {
				out.IncludedLimitZero = f.Varint != 0
			}
		case 5:
			if f.WireType == wire.TypeVarint {
				out.AvailableBankedResetCount = int64(f.Varint)
			}
		case 6:
			if f.WireType == wire.TypeVarint {
				out.UsesPooledEnterpriseAllowance = f.Varint != 0
			}
		case 7:
			if f.WireType == wire.TypeVarint {
				out.HasAvailableUsage = f.Varint != 0
			}
		case 8:
			if f.WireType == wire.TypeVarint {
				out.HasNonZeroIncludedLimit = f.Varint != 0
			}
		case 9:
			if f.WireType == wire.TypeBytes {
				m, err := schemaSandUpgradeRecommendation.Decode(f.Bytes)
				if err != nil {
					return err
				}
				out.UpgradeRecommendation = m
			}
		case 10:
			t, err := decodeTimestampField(f)
			if err != nil {
				return err
			}
			if t != nil {
				out.SandTrialExpiresAt = t
			}
		case 11:
			if f.WireType == wire.TypeVarint {
				out.SandTrialCancelable = f.Varint != 0
			}
		case 12:
			if f.WireType == wire.TypeBytes {
				m, err := schemaSandUpgradeRecommendation.Decode(f.Bytes)
				if err != nil {
					return err
				}
				out.UpgradeRecommendations = append(out.UpgradeRecommendations, m)
			}
		case 13:
			if f.WireType == wire.TypeBytes {
				m, err := schemaSandOnDemandSettings.Decode(f.Bytes)
				if err != nil {
					return err
				}
				out.OnDemandSettings = m
			}
		case 14:
			if f.WireType == wire.TypeBytes {
				out.IncludedUsageSuperGrokPlan = string(f.Bytes)
			}
		case 15:
			if f.WireType == wire.TypeBytes {
				out.GrokPlanLabel = string(f.Bytes)
			}
		case 16:
			if f.WireType == wire.TypeVarint {
				out.IsTeamSeat = f.Varint != 0
			}
		case 17:
			if f.WireType == wire.TypeBytes {
				out.CursorPlanName = string(f.Bytes)
			}
		}
		return nil
	})
	return out, err
}

// GetSandUsageStatus calls DashboardService/GetSandUsageStatus with an empty request.
func (c *Client) GetSandUsageStatus(ctx context.Context) (SandUsageStatus, error) {
	raw, err := c.call(ctx, "GetSandUsageStatus", nil)
	if err != nil {
		return SandUsageStatus{}, err
	}
	status, err := unmarshalSandUsageStatus(raw)
	if err != nil {
		return SandUsageStatus{}, decodeErr("GetSandUsageStatus", err)
	}
	return status, nil
}
