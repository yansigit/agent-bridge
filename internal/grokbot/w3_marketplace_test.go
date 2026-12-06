package grokbot

import (
	"context"
	"reflect"
	"testing"

	"agent-bridge/internal/wire"
)

func fullMarketplaceDefaultAvatarValues() map[string]any {
	return map[string]any{
		"shape": "circle",
		"color": "#ff0000",
	}
}

func fullMarketplaceCreatorValues() map[string]any {
	return map[string]any{
		"name":              "Ada",
		"profile_photo_url": "https://example.com/ada.png",
		"handles":           map[string]any{"github": "ada"},
	}
}

func fullPublicMarketplaceListingValues() map[string]any {
	return map[string]any{
		"slug":           "market-1",
		"name":           "Market One",
		"description":    "a listing",
		"image_url":      "https://example.com/market.png",
		"default_avatar": fullMarketplaceDefaultAvatarValues(),
		"category":       "productivity",
		"created_at_ms":  int64(1700000000000),
		"updated_at_ms":  int64(1700000001000),
		"share_id":       "share-1",
		"creator":        fullMarketplaceCreatorValues(),
		"categories":     []any{"productivity", "tools"},
	}
}

func buildW3MarketplaceDefaultAvatar(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["shape"].(string))
	b = wire.AppendStringField(b, 2, v["color"].(string))
	return b
}

func buildW3MarketplaceCreator(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["name"].(string))
	b = wire.AppendStringField(b, 2, v["profile_photo_url"].(string))
	handles := v["handles"].(map[string]any)
	entry := wire.AppendOptionalStringField(nil, 1, "github")
	entry = wire.AppendOptionalStringField(entry, 2, handles["github"].(string))
	b = wire.AppendBytesField(b, 3, entry)
	return b
}

func buildW3PublicMarketplaceListing(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["slug"].(string))
	b = wire.AppendStringField(b, 2, v["name"].(string))
	b = wire.AppendStringField(b, 3, v["description"].(string))
	b = wire.AppendStringField(b, 4, v["image_url"].(string))
	b = wire.AppendBytesField(b, 5, buildW3MarketplaceDefaultAvatar(v["default_avatar"].(map[string]any)))
	b = wire.AppendStringField(b, 6, v["category"].(string))
	b = wire.AppendInt64Field(b, 7, v["created_at_ms"].(int64))
	b = wire.AppendInt64Field(b, 8, v["updated_at_ms"].(int64))
	b = wire.AppendStringField(b, 9, v["share_id"].(string))
	b = wire.AppendBytesField(b, 10, buildW3MarketplaceCreator(v["creator"].(map[string]any)))
	for _, c := range v["categories"].([]any) {
		b = wire.AppendStringField(b, 11, c.(string))
	}
	return b
}

func buildW3ListMarketplaceRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendOptionalStringField(b, 1, v["category"].(string))
	b = wire.AppendInt64Field(b, 2, int64(v["page_size"].(int32)))
	b = wire.AppendStringField(b, 3, v["page_token"].(string))
	return b
}

func buildW3ListMarketplaceResponse(listing map[string]any) []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildW3PublicMarketplaceListing(listing))
	b = wire.AppendBytesField(b, 2, buildW3PublicMarketplaceListing(listing))
	b = wire.AppendStringField(b, 3, "next-token")
	b = wire.AppendStringField(b, 4, "productivity")
	b = wire.AppendStringField(b, 4, "tools")
	return b
}

func buildW3GetMarketplaceResponse(listing map[string]any) []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, buildW3PublicMarketplaceListing(listing))
	b = wire.AppendStringField(b, 2, "https://example.com/template")
	return b
}

func TestW3MarketplaceSchemaRoundTrips(t *testing.T) {
	listing := fullPublicMarketplaceListingValues()
	avatar := fullMarketplaceDefaultAvatarValues()
	creator := fullMarketplaceCreatorValues()
	listReq := map[string]any{
		"category":   "productivity",
		"page_size":  int32(25),
		"page_token": "tok",
	}
	listResp := map[string]any{
		"featured_listings":    []any{listing},
		"listings":             []any{listing},
		"next_page_token":      "next-token",
		"all_categories_order": []any{"productivity", "tools"},
	}
	getReq := map[string]any{"slug": "market-1"}
	getResp := map[string]any{
		"listing":          listing,
		"template_get_url": "https://example.com/template",
	}
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"ListPublicGrokBotMarketplaceListingsRequest", schemaListPublicGrokBotMarketplaceListingsRequest, listReq},
		{"ListPublicGrokBotMarketplaceListingsResponse", schemaListPublicGrokBotMarketplaceListingsResponse, listResp},
		{"PublicGrokBotMarketplaceListing", schemaPublicGrokBotMarketplaceListing, listing},
		{"GrokBotMarketplaceDefaultAvatar", schemaGrokBotMarketplaceDefaultAvatar, avatar},
		{"PublicGrokBotMarketplaceCreator", schemaPublicGrokBotMarketplaceCreator, creator},
		{"GetPublicGrokBotMarketplaceListingRequest", schemaGetPublicGrokBotMarketplaceListingRequest, getReq},
		{"GetPublicGrokBotMarketplaceListingResponse", schemaGetPublicGrokBotMarketplaceListingResponse, getResp},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := tc.schema.Encode(tc.values)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			decoded, err := tc.schema.Decode(encoded)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if !reflect.DeepEqual(decoded, tc.values) {
				t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", decoded, tc.values)
			}
		})
	}
}

func TestW3MarketplaceRPCs(t *testing.T) {
	listing := fullPublicMarketplaceListingValues()

	listReq := map[string]any{
		"category":   "productivity",
		"page_size":  int32(25),
		"page_token": "tok",
	}
	listResp := map[string]any{
		"featured_listings":    []any{listing},
		"listings":             []any{listing},
		"next_page_token":      "next-token",
		"all_categories_order": []any{"productivity", "tools"},
	}
	testFormVaultRPC(t, "ListPublicGrokBotMarketplaceListings",
		buildW3ListMarketplaceRequest(listReq), buildW3ListMarketplaceResponse(listing), listResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ListPublicMarketplaceListings(ctx, listReq)
		})

	getReq := map[string]any{"slug": "market-1"}
	getResp := map[string]any{
		"listing":          listing,
		"template_get_url": "https://example.com/template",
	}
	testFormVaultRPC(t, "GetPublicGrokBotMarketplaceListing",
		wire.AppendStringField(nil, 1, "market-1"), buildW3GetMarketplaceResponse(listing), getResp,
		func(ctx context.Context, c *Client) (Message, error) {
			return c.GetPublicMarketplaceListing(ctx, getReq)
		})
}
