package grokbot

import (
	"context"

	"agent-bridge/internal/wire"
)

var schemaListPublicGrokBotMarketplaceListingsRequest = &wire.Schema{Name: "ListPublicGrokBotMarketplaceListingsRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "category", Kind: wire.KString, Optional: true},
	{Num: 2, Name: "page_size", Kind: wire.KInt32},
	{Num: 3, Name: "page_token", Kind: wire.KString},
}}

var schemaListPublicGrokBotMarketplaceListingsResponse = &wire.Schema{Name: "ListPublicGrokBotMarketplaceListingsResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "featured_listings", Kind: wire.KMessage, Repeated: true, Msg: schemaPublicGrokBotMarketplaceListing},
	{Num: 2, Name: "listings", Kind: wire.KMessage, Repeated: true, Msg: schemaPublicGrokBotMarketplaceListing},
	{Num: 3, Name: "next_page_token", Kind: wire.KString},
	{Num: 4, Name: "all_categories_order", Kind: wire.KString, Repeated: true},
}}

var schemaPublicGrokBotMarketplaceListing = &wire.Schema{Name: "PublicGrokBotMarketplaceListing", Fields: []wire.FieldSpec{
	{Num: 1, Name: "slug", Kind: wire.KString},
	{Num: 2, Name: "name", Kind: wire.KString},
	{Num: 3, Name: "description", Kind: wire.KString},
	{Num: 4, Name: "image_url", Kind: wire.KString},
	{Num: 5, Name: "default_avatar", Kind: wire.KMessage, Msg: schemaGrokBotMarketplaceDefaultAvatar},
	{Num: 6, Name: "category", Kind: wire.KString},
	{Num: 7, Name: "created_at_ms", Kind: wire.KInt64},
	{Num: 8, Name: "updated_at_ms", Kind: wire.KInt64},
	{Num: 9, Name: "share_id", Kind: wire.KString},
	{Num: 10, Name: "creator", Kind: wire.KMessage, Msg: schemaPublicGrokBotMarketplaceCreator},
	{Num: 11, Name: "categories", Kind: wire.KString, Repeated: true},
}}

var schemaGrokBotMarketplaceDefaultAvatar = &wire.Schema{Name: "GrokBotMarketplaceDefaultAvatar", Fields: []wire.FieldSpec{
	{Num: 1, Name: "shape", Kind: wire.KString},
	{Num: 2, Name: "color", Kind: wire.KString},
}}

var schemaPublicGrokBotMarketplaceCreator = &wire.Schema{Name: "PublicGrokBotMarketplaceCreator", Fields: []wire.FieldSpec{
	{Num: 1, Name: "name", Kind: wire.KString},
	{Num: 2, Name: "profile_photo_url", Kind: wire.KString},
	{Num: 3, Name: "handles", Kind: wire.KMapStringString},
}}

var schemaGetPublicGrokBotMarketplaceListingRequest = &wire.Schema{Name: "GetPublicGrokBotMarketplaceListingRequest", Fields: []wire.FieldSpec{
	{Num: 1, Name: "slug", Kind: wire.KString},
}}

var schemaGetPublicGrokBotMarketplaceListingResponse = &wire.Schema{Name: "GetPublicGrokBotMarketplaceListingResponse", Fields: []wire.FieldSpec{
	{Num: 1, Name: "listing", Kind: wire.KMessage, Msg: schemaPublicGrokBotMarketplaceListing},
	{Num: 2, Name: "template_get_url", Kind: wire.KString},
}}

func (c *Client) marketplaceRPC(ctx context.Context, method string, reqSchema *wire.Schema, values Message, respSchema *wire.Schema) (Message, error) {
	req, err := reqSchema.Encode(values)
	if err != nil {
		return nil, err
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, method, req)
	if err != nil {
		return nil, err
	}
	resp, err := respSchema.Decode(raw)
	if err != nil {
		return nil, decodeRPCErr(method, err)
	}
	return resp, nil
}

// ListPublicMarketplaceListings calls
// GrokBotService/ListPublicGrokBotMarketplaceListings.
func (c *Client) ListPublicMarketplaceListings(ctx context.Context, req Message) (Message, error) {
	return c.marketplaceRPC(ctx, "ListPublicGrokBotMarketplaceListings",
		schemaListPublicGrokBotMarketplaceListingsRequest, req,
		schemaListPublicGrokBotMarketplaceListingsResponse)
}

// GetPublicMarketplaceListing calls
// GrokBotService/GetPublicGrokBotMarketplaceListing.
func (c *Client) GetPublicMarketplaceListing(ctx context.Context, req Message) (Message, error) {
	return c.marketplaceRPC(ctx, "GetPublicGrokBotMarketplaceListing",
		schemaGetPublicGrokBotMarketplaceListingRequest, req,
		schemaGetPublicGrokBotMarketplaceListingResponse)
}
