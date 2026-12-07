package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// Schemas for the DashboardService canvas messages. Field numbers come from
// spec/proto/aiserver/v1/types.proto.

var schemaCloudCanvasMetadata = &wire.Schema{Name: "CloudCanvasMetadata", Fields: []wire.FieldSpec{
	{Num: 1, Name: "store_id", Kind: wire.KString},
	{Num: 2, Name: "canvas_id", Kind: wire.KString},
	{Num: 3, Name: "title", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "created_at", Kind: wire.KString},
	{Num: 5, Name: "updated_at", Kind: wire.KString},
	{Num: 6, Name: "visibility", Kind: wire.KEnum, Optional: true},
	{Num: 7, Name: "can_share_to_team", Kind: wire.KBool, Optional: true},
}}

var schemaGetCanvasPayloadRequest = &wire.Schema{Name: "GetCanvasPayloadRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "store_id", Kind: wire.KString},
	{Num: 2, Name: "canvas_id", Kind: wire.KString},
}}

var schemaGetCanvasPayloadResponse = &wire.Schema{Name: "GetCanvasPayloadResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "metadata", Kind: wire.KMessage, Msg: schemaCloudCanvasMetadata},
	{Num: 2, Name: "render_bundle_gzip", Kind: wire.KBytes},
	{Num: 3, Name: "data_json", Kind: wire.KBytes, Optional: true},
}}

var schemaListUserCanvasesRequest = &wire.Schema{Name: "ListUserCanvasesRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "page_size", Kind: wire.KInt32},
	{Num: 2, Name: "page_token", Kind: wire.KString},
	{Num: 3, Name: "shared_only", Kind: wire.KBool},
}}

var schemaListUserCanvasesResponse = &wire.Schema{Name: "ListUserCanvasesResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "store_id", Kind: wire.KString, Optional: true},
	{Num: 2, Name: "canvases", Kind: wire.KMessage, Repeated: true, Msg: schemaCloudCanvasMetadata},
	{Num: 3, Name: "next_page_token", Kind: wire.KString, Optional: true},
}}

// ListUserCanvases calls DashboardService/ListUserCanvases.
func (c *Client) ListUserCanvases(ctx context.Context, pageSize int32, pageToken string, sharedOnly bool) (Message, error) {
	encoded, err := schemaListUserCanvasesRequest.Encode(map[string]any{
		"page_size":   pageSize,
		"page_token":  pageToken,
		"shared_only": sharedOnly,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "ListUserCanvases", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaListUserCanvasesResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("ListUserCanvases", err)
	}
	return resp, nil
}

// GetCanvasPayload calls DashboardService/GetCanvasPayload.
func (c *Client) GetCanvasPayload(ctx context.Context, storeID, canvasID string) (Message, error) {
	encoded, err := schemaGetCanvasPayloadRequest.Encode(map[string]any{
		"store_id":  storeID,
		"canvas_id": canvasID,
	})
	if err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "GetCanvasPayload", encoded)
	if err != nil {
		return nil, err
	}
	resp, err := schemaGetCanvasPayloadResponse.Decode(raw)
	if err != nil {
		return nil, decodeErr("GetCanvasPayload", err)
	}
	return resp, nil
}
