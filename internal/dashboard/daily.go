package dashboard

import (
	"context"
	"sort"

	"agent-bridge/internal/wire"
)

// SpendGroupByCategory maps to aiserver.v1.SpendGroupByCategory.
type SpendGroupByCategory int32

const (
	SpendGroupByCategoryUnspecified SpendGroupByCategory = 0
	SpendGroupByCategoryModel       SpendGroupByCategory = 1
	SpendGroupByCategoryUsageType   SpendGroupByCategory = 2
)

// SpendType maps to aiserver.v1.SpendType.
type SpendType int32

const (
	SpendTypeUnspecified SpendType = 0
	SpendTypeOnDemand    SpendType = 1
	SpendTypeIncluded    SpendType = 2
	SpendTypeAll         SpendType = 3
)

// DailySpendRequest maps to aiserver.v1.GetDailySpendByCategoryRequest.
// Pointer fields (proto3 optional) are emitted whenever non-nil, even when
// zero or empty; the non-optional int64/enum fields are emitted only when
// non-zero.
type DailySpendRequest struct {
	TeamID                *int32
	UserID                *int32
	PeriodStartMs         int64
	PeriodEndMs           int64
	GroupBy               SpendGroupByCategory
	SpendType             *SpendType
	ServiceAccountID      *string
	CloudAgentID          *string
	AutomationID          *string
	AutomationManagedType *string
	ClientType            *string
	Products              []string
}

// MarshalProto serializes DailySpendRequest in proto3 wire format.
func (r DailySpendRequest) MarshalProto() []byte {
	var b []byte
	if r.TeamID != nil {
		b = wire.AppendOptionalInt64Field(b, 1, int64(*r.TeamID))
	}
	if r.UserID != nil {
		b = wire.AppendOptionalInt64Field(b, 2, int64(*r.UserID))
	}
	b = wire.AppendInt64Field(b, 3, r.PeriodStartMs)
	b = wire.AppendInt64Field(b, 4, r.PeriodEndMs)
	b = wire.AppendInt64Field(b, 5, int64(r.GroupBy))
	if r.SpendType != nil {
		b = wire.AppendOptionalInt64Field(b, 6, int64(*r.SpendType))
	}
	if r.ServiceAccountID != nil {
		b = wire.AppendOptionalStringField(b, 7, *r.ServiceAccountID)
	}
	if r.CloudAgentID != nil {
		b = wire.AppendOptionalStringField(b, 8, *r.CloudAgentID)
	}
	if r.AutomationID != nil {
		b = wire.AppendOptionalStringField(b, 9, *r.AutomationID)
	}
	if r.AutomationManagedType != nil {
		b = wire.AppendOptionalStringField(b, 10, *r.AutomationManagedType)
	}
	if r.ClientType != nil {
		b = wire.AppendOptionalStringField(b, 11, *r.ClientType)
	}
	for _, p := range r.Products {
		b = wire.AppendOptionalStringField(b, 12, p)
	}
	return b
}

// DailySpendByCategory maps to aiserver.v1.DailySpendByCategory.
// Day is epoch milliseconds.
type DailySpendByCategory struct {
	Day         int64  `json:"day"`
	Category    string `json:"category,omitempty"`
	SpendCents  int32  `json:"spend_cents"`
	TotalTokens int64  `json:"total_tokens"`
}

// DayTotal carries the per-day sums derived from DailySpend.
// Day is epoch milliseconds.
type DayTotal struct {
	Day         int64 `json:"day"`
	SpendCents  int32 `json:"spend_cents"`
	TotalTokens int64 `json:"total_tokens"`
}

// DailySpend maps to aiserver.v1.GetDailySpendByCategoryResponse.
type DailySpend struct {
	DailySpend          []DailySpendByCategory `json:"daily_spend,omitempty"`
	Categories          []string               `json:"categories,omitempty"`
	EffectiveLimitCents *int32                 `json:"effective_limit_cents,omitempty"`
}

// DayTotals sums spend cents and tokens per day across categories, returning
// one DayTotal per day sorted ascending by day.
func (d DailySpend) DayTotals() []DayTotal {
	idx := make(map[int64]int, len(d.DailySpend))
	var totals []DayTotal
	for _, e := range d.DailySpend {
		if i, ok := idx[e.Day]; ok {
			totals[i].SpendCents += e.SpendCents
			totals[i].TotalTokens += e.TotalTokens
			continue
		}
		idx[e.Day] = len(totals)
		totals = append(totals, DayTotal{Day: e.Day, SpendCents: e.SpendCents, TotalTokens: e.TotalTokens})
	}
	sort.Slice(totals, func(i, j int) bool { return totals[i].Day < totals[j].Day })
	return totals
}

func unmarshalDailySpendByCategory(data []byte) (DailySpendByCategory, error) {
	var out DailySpendByCategory
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeVarint {
				out.Day = wire.Int64(f)
			}
		case 2:
			if f.WireType == wire.TypeBytes {
				out.Category = string(f.Bytes)
			}
		case 3:
			if f.WireType == wire.TypeVarint {
				out.SpendCents = wire.Int32(f)
			}
		case 4:
			if f.WireType == wire.TypeVarint {
				out.TotalTokens = wire.Int64(f)
			}
		}
		return nil
	})
	return out, err
}

func unmarshalDailySpend(data []byte) (DailySpend, error) {
	var out DailySpend
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				entry, err := unmarshalDailySpendByCategory(f.Bytes)
				if err != nil {
					return err
				}
				out.DailySpend = append(out.DailySpend, entry)
			}
		case 2:
			if f.WireType == wire.TypeBytes {
				out.Categories = append(out.Categories, string(f.Bytes))
			}
		case 3:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.EffectiveLimitCents = &v
			}
		}
		return nil
	})
	return out, err
}

// GetDailySpendByCategory calls DashboardService/GetDailySpendByCategory.
func (c *Client) GetDailySpendByCategory(ctx context.Context, req DailySpendRequest) (DailySpend, error) {
	raw, err := c.call(ctx, "GetDailySpendByCategory", req.MarshalProto())
	if err != nil {
		return DailySpend{}, err
	}
	spend, err := unmarshalDailySpend(raw)
	if err != nil {
		return DailySpend{}, decodeErr("GetDailySpendByCategory", err)
	}
	return spend, nil
}
