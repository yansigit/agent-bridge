package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// AggregatedUsageEventsRequest maps to
// aiserver.v1.GetAggregatedUsageEventsRequest. team_id is proto3
// non-optional and omitted when zero; start_date, end_date and user_id are
// optional and emitted whenever their pointer is non-nil, even when the
// value is zero. StartDate and EndDate are epoch milliseconds, as the server
// expects.
type AggregatedUsageEventsRequest struct {
	TeamID    int32
	StartDate *int64
	EndDate   *int64
	UserID    *int32
}

// MarshalProto serializes AggregatedUsageEventsRequest in proto3 wire format.
func (r AggregatedUsageEventsRequest) MarshalProto() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, int64(r.TeamID))
	if r.StartDate != nil {
		b = wire.AppendOptionalInt64Field(b, 2, *r.StartDate)
	}
	if r.EndDate != nil {
		b = wire.AppendOptionalInt64Field(b, 3, *r.EndDate)
	}
	if r.UserID != nil {
		b = wire.AppendOptionalInt64Field(b, 4, int64(*r.UserID))
	}
	return b
}

// ModelUsageAggregation maps to
// aiserver.v1.GetAggregatedUsageEventsResponse.ModelUsageAggregation.
type ModelUsageAggregation struct {
	ModelIntent      string   `json:"model_intent,omitempty"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	CacheWriteTokens int64    `json:"cache_write_tokens"`
	CacheReadTokens  int64    `json:"cache_read_tokens"`
	TotalCents       float64  `json:"total_cents"`
	RequestCost      *float64 `json:"request_cost,omitempty"`
	Tier             *int32   `json:"tier,omitempty"`
}

// AggregatedUsageEvents maps to
// aiserver.v1.GetAggregatedUsageEventsResponse.
type AggregatedUsageEvents struct {
	Aggregations          []ModelUsageAggregation `json:"aggregations,omitempty"`
	TotalInputTokens      int64                   `json:"total_input_tokens"`
	TotalOutputTokens     int64                   `json:"total_output_tokens"`
	TotalCacheWriteTokens int64                   `json:"total_cache_write_tokens"`
	TotalCacheReadTokens  int64                   `json:"total_cache_read_tokens"`
	TotalCostCents        float64                 `json:"total_cost_cents"`
	PercentOfBurstUsed    float64                 `json:"percent_of_burst_used"`
	TotalRequestCost      *float64                `json:"total_request_cost,omitempty"`
}

func unmarshalModelUsageAggregation(data []byte) (ModelUsageAggregation, error) {
	var out ModelUsageAggregation
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				out.ModelIntent = string(f.Bytes)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.InputTokens = wire.Int64(f)
			}
		case 3:
			if f.WireType == wire.TypeVarint {
				out.OutputTokens = wire.Int64(f)
			}
		case 4:
			if f.WireType == wire.TypeVarint {
				out.CacheWriteTokens = wire.Int64(f)
			}
		case 5:
			if f.WireType == wire.TypeVarint {
				out.CacheReadTokens = wire.Int64(f)
			}
		case 6:
			if f.WireType == wire.TypeI64 {
				out.TotalCents = wire.Float64(f)
			}
		case 7:
			if f.WireType == wire.TypeI64 {
				v := wire.Float64(f)
				out.RequestCost = &v
			}
		case 8:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.Tier = &v
			}
		}
		return nil
	})
	return out, err
}

func unmarshalAggregatedUsageEvents(data []byte) (AggregatedUsageEvents, error) {
	var out AggregatedUsageEvents
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				agg, err := unmarshalModelUsageAggregation(f.Bytes)
				if err != nil {
					return err
				}
				out.Aggregations = append(out.Aggregations, agg)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.TotalInputTokens = wire.Int64(f)
			}
		case 3:
			if f.WireType == wire.TypeVarint {
				out.TotalOutputTokens = wire.Int64(f)
			}
		case 4:
			if f.WireType == wire.TypeVarint {
				out.TotalCacheWriteTokens = wire.Int64(f)
			}
		case 5:
			if f.WireType == wire.TypeVarint {
				out.TotalCacheReadTokens = wire.Int64(f)
			}
		case 6:
			if f.WireType == wire.TypeI64 {
				out.TotalCostCents = wire.Float64(f)
			}
		case 7:
			if f.WireType == wire.TypeI64 {
				out.PercentOfBurstUsed = wire.Float64(f)
			}
		case 8:
			if f.WireType == wire.TypeI64 {
				v := wire.Float64(f)
				out.TotalRequestCost = &v
			}
		}
		return nil
	})
	return out, err
}

// GetAggregatedUsageEvents calls DashboardService/GetAggregatedUsageEvents.
func (c *Client) GetAggregatedUsageEvents(ctx context.Context, req AggregatedUsageEventsRequest) (AggregatedUsageEvents, error) {
	raw, err := c.call(ctx, "GetAggregatedUsageEvents", req.MarshalProto())
	if err != nil {
		return AggregatedUsageEvents{}, err
	}
	events, err := unmarshalAggregatedUsageEvents(raw)
	if err != nil {
		return AggregatedUsageEvents{}, decodeErr("GetAggregatedUsageEvents", err)
	}
	return events, nil
}
