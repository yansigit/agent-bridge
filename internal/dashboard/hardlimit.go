package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// HardLimitRequest maps to aiserver.v1.GetHardLimitRequest.
// Optional team_id is emitted only when its pointer is non-nil, and even
// then unconditionally (zero team_id included).
type HardLimitRequest struct {
	TeamID *int32
}

// MarshalProto serializes HardLimitRequest in proto3 wire format.
func (r HardLimitRequest) MarshalProto() []byte {
	var b []byte
	if r.TeamID != nil {
		b = wire.AppendOptionalInt64Field(b, 1, int64(*r.TeamID))
	}
	return b
}

// HardLimit maps to aiserver.v1.GetHardLimitResponse. HardLimit and
// PerUserMonthlyLimitDollars are dollars per the proto field naming;
// SetupPromoAmountCents is cents.
type HardLimit struct {
	HardLimit                                        int32  `json:"hard_limit"`
	NoUsageBasedAllowed                              bool   `json:"no_usage_based_allowed"`
	HardLimitPerUser                                 *int32 `json:"hard_limit_per_user,omitempty"`
	PerUserMonthlyLimitDollars                       int32  `json:"per_user_monthly_limit_dollars"`
	IsDynamicTeamLimit                               bool   `json:"is_dynamic_team_limit"`
	HasPendingSetupOnboardingCreditClaim             bool   `json:"has_pending_setup_onboarding_credit_claim"`
	IsSetupPromoActive                               bool   `json:"is_setup_promo_active"`
	SetupPromoAmountCents                            *int32 `json:"setup_promo_amount_cents,omitempty"`
	SetupPromoCreditValidityDays                     *int32 `json:"setup_promo_credit_validity_days,omitempty"`
	OnDemandSpendDisabledByOrganization              bool   `json:"on_demand_spend_disabled_by_organization"`
	PerUserFirstPartyModelsAdditionalBudgetDollars   *int32 `json:"per_user_first_party_models_additional_budget_dollars,omitempty"`
	PerUserFirstPartyModelsAdditionalBudgetUnlimited *bool  `json:"per_user_first_party_models_additional_budget_unlimited,omitempty"`
}

func unmarshalHardLimit(data []byte) (HardLimit, error) {
	var out HardLimit
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeVarint {
				out.HardLimit = wire.Int32(f)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.NoUsageBasedAllowed = f.Varint != 0
			}
		case 3:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.HardLimitPerUser = &v
			}
		case 4:
			if f.WireType == wire.TypeVarint {
				out.PerUserMonthlyLimitDollars = wire.Int32(f)
			}
		case 5:
			if f.WireType == wire.TypeVarint {
				out.IsDynamicTeamLimit = f.Varint != 0
			}
		case 6:
			if f.WireType == wire.TypeVarint {
				out.HasPendingSetupOnboardingCreditClaim = f.Varint != 0
			}
		case 7:
			if f.WireType == wire.TypeVarint {
				out.IsSetupPromoActive = f.Varint != 0
			}
		case 8:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.SetupPromoAmountCents = &v
			}
		case 9:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.SetupPromoCreditValidityDays = &v
			}
		case 10:
			if f.WireType == wire.TypeVarint {
				out.OnDemandSpendDisabledByOrganization = f.Varint != 0
			}
		case 11:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.PerUserFirstPartyModelsAdditionalBudgetDollars = &v
			}
		case 12:
			if f.WireType == wire.TypeVarint {
				v := f.Varint != 0
				out.PerUserFirstPartyModelsAdditionalBudgetUnlimited = &v
			}
		}
		return nil
	})
	return out, err
}

// GetHardLimit calls DashboardService/GetHardLimit.
func (c *Client) GetHardLimit(ctx context.Context, req HardLimitRequest) (HardLimit, error) {
	raw, err := c.call(ctx, "GetHardLimit", req.MarshalProto())
	if err != nil {
		return HardLimit{}, err
	}
	limit, err := unmarshalHardLimit(raw)
	if err != nil {
		return HardLimit{}, decodeErr("GetHardLimit", err)
	}
	return limit, nil
}
