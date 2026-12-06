package dashboard

import (
	"context"
	"time"

	"agent-bridge/internal/wire"
)

// MonthlyBillingCycleRequest maps to aiserver.v1.GetMonthlyBillingCycleRequest.
// Optional team_id is emitted only when its pointer is non-nil, and even
// then unconditionally (zero team_id included).
type MonthlyBillingCycleRequest struct {
	TeamID *int32
}

// MarshalProto serializes MonthlyBillingCycleRequest in proto3 wire format.
func (r MonthlyBillingCycleRequest) MarshalProto() []byte {
	var b []byte
	if r.TeamID != nil {
		b = wire.AppendOptionalInt64Field(b, 1, int64(*r.TeamID))
	}
	return b
}

// MonthlyBillingCycle maps to aiserver.v1.GetMonthlyBillingCycleResponse.
// StartDateEpochMillis/EndDateEpochMillis are epoch milliseconds; the
// *_time convenience fields carry the same instants (RFC3339 in JSON) and
// stay nil when the underlying value is zero.
type MonthlyBillingCycle struct {
	StartDateEpochMillis int64      `json:"start_date_epoch_millis"`
	EndDateEpochMillis   int64      `json:"end_date_epoch_millis"`
	StartTime            *time.Time `json:"start_time,omitempty"`
	EndTime              *time.Time `json:"end_time,omitempty"`
}

func unmarshalMonthlyBillingCycle(data []byte) (MonthlyBillingCycle, error) {
	var out MonthlyBillingCycle
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeVarint {
				out.StartDateEpochMillis = wire.Int64(f)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.EndDateEpochMillis = wire.Int64(f)
			}
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if out.StartDateEpochMillis != 0 {
		t := time.UnixMilli(out.StartDateEpochMillis).UTC()
		out.StartTime = &t
	}
	if out.EndDateEpochMillis != 0 {
		t := time.UnixMilli(out.EndDateEpochMillis).UTC()
		out.EndTime = &t
	}
	return out, nil
}

// GetMonthlyBillingCycle calls DashboardService/GetMonthlyBillingCycle.
func (c *Client) GetMonthlyBillingCycle(ctx context.Context, req MonthlyBillingCycleRequest) (MonthlyBillingCycle, error) {
	raw, err := c.call(ctx, "GetMonthlyBillingCycle", req.MarshalProto())
	if err != nil {
		return MonthlyBillingCycle{}, err
	}
	cycle, err := unmarshalMonthlyBillingCycle(raw)
	if err != nil {
		return MonthlyBillingCycle{}, decodeErr("GetMonthlyBillingCycle", err)
	}
	return cycle, nil
}
