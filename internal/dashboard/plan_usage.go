package dashboard

import (
	"context"
	"time"

	"agent-bridge/internal/wire"
)

// CurrentPeriodUsageRequest maps to aiserver.v1.GetCurrentPeriodUsageRequest.
// Optional fields are emitted only when their pointer is non-nil, and even
// then unconditionally (zero team_id / false include_pooled_usage included).
type CurrentPeriodUsageRequest struct {
	TeamID             *int32
	IncludePooledUsage *bool
}

// MarshalProto serializes CurrentPeriodUsageRequest in proto3 wire format.
func (r CurrentPeriodUsageRequest) MarshalProto() []byte {
	var b []byte
	if r.TeamID != nil {
		b = wire.AppendOptionalInt64Field(b, 1, int64(*r.TeamID))
	}
	if r.IncludePooledUsage != nil {
		b = wire.AppendOptionalBoolField(b, 2, *r.IncludePooledUsage)
	}
	return b
}

// FreeBestOfNPromotion maps to
// aiserver.v1.GetCurrentPeriodUsageResponse.FreeBestOfNPromotion.
type FreeBestOfNPromotion struct {
	TrialsUsed      int32 `json:"trials_used"`
	TrialsRemaining int32 `json:"trials_remaining"`
}

// PlanUsage maps to aiserver.v1.GetCurrentPeriodUsageResponse.PlanUsage.
// All int32 amounts are in cents.
type PlanUsage struct {
	TotalSpend       int32    `json:"total_spend"`
	IncludedSpend    int32    `json:"included_spend"`
	BonusSpend       int32    `json:"bonus_spend"`
	Remaining        int32    `json:"remaining"`
	Limit            int32    `json:"limit"`
	RemainingBonus   *bool    `json:"remaining_bonus,omitempty"`
	BonusTooltip     *string  `json:"bonus_tooltip,omitempty"`
	AutoSpend        *int32   `json:"auto_spend,omitempty"`
	APISpend         *int32   `json:"api_spend,omitempty"`
	AutoLimit        *int32   `json:"auto_limit,omitempty"`
	APILimit         *int32   `json:"api_limit,omitempty"`
	AutoPercentUsed  *float64 `json:"auto_percent_used,omitempty"`
	APIPercentUsed   *float64 `json:"api_percent_used,omitempty"`
	TotalPercentUsed *float64 `json:"total_percent_used,omitempty"`
}

// SpendLimitUsage maps to
// aiserver.v1.GetCurrentPeriodUsageResponse.SpendLimitUsage.
// All int32 amounts are in cents.
type SpendLimitUsage struct {
	TotalSpend          int32  `json:"total_spend"`
	PooledLimit         *int32 `json:"pooled_limit,omitempty"`
	PooledUsed          *int32 `json:"pooled_used,omitempty"`
	PooledRemaining     *int32 `json:"pooled_remaining,omitempty"`
	IndividualLimit     *int32 `json:"individual_limit,omitempty"`
	IndividualUsed      int32  `json:"individual_used"`
	IndividualRemaining int32  `json:"individual_remaining"`
	LimitType           string `json:"limit_type"`
	OverallLimit        *int32 `json:"overall_limit,omitempty"`
	OverallUsed         *int32 `json:"overall_used,omitempty"`
	OverallRemaining    *int32 `json:"overall_remaining,omitempty"`
}

// CurrentPeriodUsage maps to aiserver.v1.GetCurrentPeriodUsageResponse.
// BillingCycleStart/BillingCycleEnd are epoch milliseconds; the
// *_time convenience fields carry the same instants as RFC3339 UTC strings.
type CurrentPeriodUsage struct {
	BillingCycleStart                int64                 `json:"billing_cycle_start"`
	BillingCycleEnd                  int64                 `json:"billing_cycle_end"`
	BillingCycleStartTime            string                `json:"billing_cycle_start_time,omitempty"`
	BillingCycleEndTime              string                `json:"billing_cycle_end_time,omitempty"`
	PlanUsage                        *PlanUsage            `json:"plan_usage,omitempty"`
	SpendLimitUsage                  *SpendLimitUsage      `json:"spend_limit_usage,omitempty"`
	DisplayThreshold                 *int32                `json:"display_threshold,omitempty"`
	Enabled                          bool                  `json:"enabled"`
	DisplayMessage                   string                `json:"display_message,omitempty"`
	FreeBestOfNPromotion             *FreeBestOfNPromotion `json:"free_best_of_n_promotion,omitempty"`
	AutoModelSelectedDisplayMessage  *string               `json:"auto_model_selected_display_message,omitempty"`
	NamedModelSelectedDisplayMessage *string               `json:"named_model_selected_display_message,omitempty"`
	AutoBucketModels                 []string              `json:"auto_bucket_models,omitempty"`
}

func unmarshalFreeBestOfNPromotion(data []byte) (FreeBestOfNPromotion, error) {
	var out FreeBestOfNPromotion
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeVarint {
				out.TrialsUsed = wire.Int32(f)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.TrialsRemaining = wire.Int32(f)
			}
		}
		return nil
	})
	return out, err
}

func unmarshalPlanUsage(data []byte) (PlanUsage, error) {
	var out PlanUsage
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeVarint {
				out.TotalSpend = wire.Int32(f)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.IncludedSpend = wire.Int32(f)
			}
		case 3:
			if f.WireType == wire.TypeVarint {
				out.BonusSpend = wire.Int32(f)
			}
		case 4:
			if f.WireType == wire.TypeVarint {
				out.Remaining = wire.Int32(f)
			}
		case 5:
			if f.WireType == wire.TypeVarint {
				out.Limit = wire.Int32(f)
			}
		case 6:
			if f.WireType == wire.TypeVarint {
				v := f.Varint != 0
				out.RemainingBonus = &v
			}
		case 7:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.BonusTooltip = &v
			}
		case 8:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.AutoSpend = &v
			}
		case 9:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.APISpend = &v
			}
		case 10:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.AutoLimit = &v
			}
		case 11:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.APILimit = &v
			}
		case 12:
			if f.WireType == wire.TypeI64 {
				v := wire.Float64(f)
				out.AutoPercentUsed = &v
			}
		case 13:
			if f.WireType == wire.TypeI64 {
				v := wire.Float64(f)
				out.APIPercentUsed = &v
			}
		case 14:
			if f.WireType == wire.TypeI64 {
				v := wire.Float64(f)
				out.TotalPercentUsed = &v
			}
		}
		return nil
	})
	return out, err
}

func unmarshalSpendLimitUsage(data []byte) (SpendLimitUsage, error) {
	var out SpendLimitUsage
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeVarint {
				out.TotalSpend = wire.Int32(f)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.PooledLimit = &v
			}
		case 3:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.PooledUsed = &v
			}
		case 4:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.PooledRemaining = &v
			}
		case 5:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.IndividualLimit = &v
			}
		case 6:
			if f.WireType == wire.TypeVarint {
				out.IndividualUsed = wire.Int32(f)
			}
		case 7:
			if f.WireType == wire.TypeVarint {
				out.IndividualRemaining = wire.Int32(f)
			}
		case 8:
			if f.WireType == wire.TypeBytes {
				out.LimitType = string(f.Bytes)
			}
		case 9:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.OverallLimit = &v
			}
		case 10:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.OverallUsed = &v
			}
		case 11:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.OverallRemaining = &v
			}
		}
		return nil
	})
	return out, err
}

func unmarshalCurrentPeriodUsage(data []byte) (CurrentPeriodUsage, error) {
	var out CurrentPeriodUsage
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeVarint {
				out.BillingCycleStart = wire.Int64(f)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.BillingCycleEnd = wire.Int64(f)
			}
		case 3:
			if f.WireType == wire.TypeBytes {
				pu, err := unmarshalPlanUsage(f.Bytes)
				if err != nil {
					return err
				}
				out.PlanUsage = &pu
			}
		case 4:
			if f.WireType == wire.TypeBytes {
				su, err := unmarshalSpendLimitUsage(f.Bytes)
				if err != nil {
					return err
				}
				out.SpendLimitUsage = &su
			}
		case 5:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.DisplayThreshold = &v
			}
		case 6:
			if f.WireType == wire.TypeVarint {
				out.Enabled = f.Varint != 0
			}
		case 7:
			if f.WireType == wire.TypeBytes {
				out.DisplayMessage = string(f.Bytes)
			}
		case 8:
			if f.WireType == wire.TypeBytes {
				pr, err := unmarshalFreeBestOfNPromotion(f.Bytes)
				if err != nil {
					return err
				}
				out.FreeBestOfNPromotion = &pr
			}
		case 11:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.AutoModelSelectedDisplayMessage = &v
			}
		case 12:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.NamedModelSelectedDisplayMessage = &v
			}
		case 13:
			if f.WireType == wire.TypeBytes {
				out.AutoBucketModels = append(out.AutoBucketModels, string(f.Bytes))
			}
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if out.BillingCycleStart != 0 {
		out.BillingCycleStartTime = time.UnixMilli(out.BillingCycleStart).UTC().Format(time.RFC3339)
	}
	if out.BillingCycleEnd != 0 {
		out.BillingCycleEndTime = time.UnixMilli(out.BillingCycleEnd).UTC().Format(time.RFC3339)
	}
	return out, nil
}

// GetCurrentPeriodUsage calls DashboardService/GetCurrentPeriodUsage.
func (c *Client) GetCurrentPeriodUsage(ctx context.Context, req CurrentPeriodUsageRequest) (CurrentPeriodUsage, error) {
	raw, err := c.call(ctx, "GetCurrentPeriodUsage", req.MarshalProto())
	if err != nil {
		return CurrentPeriodUsage{}, err
	}
	usage, err := unmarshalCurrentPeriodUsage(raw)
	if err != nil {
		return CurrentPeriodUsage{}, decodeErr("GetCurrentPeriodUsage", err)
	}
	return usage, nil
}
