package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func fullTemplateValues() map[string]any {
	return map[string]any{
		"share_id":        "share-1",
		"name":            "Template One",
		"avatar_shape":    "circle",
		"avatar_color":    "#ff0000",
		"source_agent_id": "agent-src",
		"created_at_ms":   int64(1700000000000),
		"updated_at_ms":   int64(1700000001000),
		"blob_object_key": "templates/share-1/blob",
		"published":       true,
		"active_version":  uint32(3),
		"description":     "template description",
		"visibility":      int32(1),
		"owner_type":      int32(2),
		"image_url":       "https://example.com/template.png",
	}
}

func fullRoomPersonValues() map[string]any {
	return map[string]any{
		"display_name": "Ada",
		"avatar_url":   "https://example.com/ada.png",
		"is_viewer":    true,
	}
}

func secondRoomPersonValues() map[string]any {
	return map[string]any{
		"display_name": "Bob",
		"avatar_url":   "https://example.com/bob.png",
	}
}

func fullAgentValues() map[string]any {
	return map[string]any{
		"id":                 "id-1",
		"legacy_agent_id":    "legacy-1",
		"name":               "Agent One",
		"description":        "agent description",
		"title":              "Agent Title",
		"avatar_shape":       "square",
		"avatar_color":       "#00ff00",
		"avatar_version":     "v2",
		"avatar_url":         "https://example.com/avatar.png",
		"created_at_ms":      int64(1700000002000),
		"updated_at_ms":      int64(1700000003000),
		"agent_id":           "agent-1",
		"harness":            "grok",
		"role":               "owner",
		"visibility":         int32(2),
		"team_id":            int32(7),
		"viewer_is_owner":    true,
		"viewer_session_id":  "sess-1",
		"kind":               int32(1),
		"member_agent_ids":   []any{"agent-2", "agent-3"},
		"owner_display_name": "Ada",
		"people":             []any{fullRoomPersonValues(), secondRoomPersonValues()},
	}
}

func buildW3TemplateMessage(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["share_id"].(string))
	b = wire.AppendStringField(b, 2, v["name"].(string))
	b = wire.AppendStringField(b, 3, v["avatar_shape"].(string))
	b = wire.AppendStringField(b, 4, v["avatar_color"].(string))
	b = wire.AppendOptionalStringField(b, 6, v["source_agent_id"].(string))
	b = wire.AppendInt64Field(b, 7, v["created_at_ms"].(int64))
	b = wire.AppendInt64Field(b, 8, v["updated_at_ms"].(int64))
	b = wire.AppendOptionalStringField(b, 9, v["blob_object_key"].(string))
	b = wire.AppendBoolField(b, 10, v["published"].(bool))
	b = wire.AppendOptionalUint32Field(b, 11, v["active_version"].(uint32))
	b = wire.AppendStringField(b, 12, v["description"].(string))
	b = wire.AppendInt64Field(b, 13, int64(v["visibility"].(int32)))
	b = wire.AppendInt64Field(b, 14, int64(v["owner_type"].(int32)))
	b = wire.AppendOptionalStringField(b, 15, v["image_url"].(string))
	return b
}

func buildW3RoomPerson(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["display_name"].(string))
	b = wire.AppendOptionalStringField(b, 2, v["avatar_url"].(string))
	if isViewer, ok := v["is_viewer"].(bool); ok {
		b = wire.AppendBoolField(b, 3, isViewer)
	}
	return b
}

func buildW3Agent(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["id"].(string))
	b = wire.AppendStringField(b, 2, v["legacy_agent_id"].(string))
	b = wire.AppendStringField(b, 3, v["name"].(string))
	b = wire.AppendStringField(b, 4, v["description"].(string))
	b = wire.AppendStringField(b, 5, v["title"].(string))
	b = wire.AppendStringField(b, 6, v["avatar_shape"].(string))
	b = wire.AppendStringField(b, 7, v["avatar_color"].(string))
	b = wire.AppendOptionalStringField(b, 8, v["avatar_version"].(string))
	b = wire.AppendOptionalStringField(b, 9, v["avatar_url"].(string))
	b = wire.AppendInt64Field(b, 10, v["created_at_ms"].(int64))
	b = wire.AppendInt64Field(b, 11, v["updated_at_ms"].(int64))
	b = wire.AppendStringField(b, 12, v["agent_id"].(string))
	b = wire.AppendStringField(b, 13, v["harness"].(string))
	b = wire.AppendStringField(b, 14, v["role"].(string))
	b = wire.AppendOptionalInt64Field(b, 15, int64(v["visibility"].(int32)))
	b = wire.AppendOptionalInt64Field(b, 16, int64(v["team_id"].(int32)))
	b = wire.AppendOptionalBoolField(b, 17, v["viewer_is_owner"].(bool))
	b = wire.AppendStringField(b, 18, v["viewer_session_id"].(string))
	b = wire.AppendInt64Field(b, 19, int64(v["kind"].(int32)))
	for _, id := range v["member_agent_ids"].([]any) {
		b = wire.AppendStringField(b, 20, id.(string))
	}
	b = wire.AppendOptionalStringField(b, 21, v["owner_display_name"].(string))
	for _, p := range v["people"].([]any) {
		b = wire.AppendBytesField(b, 22, buildW3RoomPerson(p.(map[string]any)))
	}
	return b
}

func buildW3CreateTemplateRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["name"].(string))
	b = wire.AppendStringField(b, 2, v["avatar_shape"].(string))
	b = wire.AppendStringField(b, 3, v["avatar_color"].(string))
	b = wire.AppendStringField(b, 5, v["source_agent_id"].(string))
	b = wire.AppendOptionalStringField(b, 6, v["blob_content_type"].(string))
	b = wire.AppendOptionalInt64Field(b, 7, v["blob_byte_size"].(int64))
	b = wire.AppendStringField(b, 8, v["description"].(string))
	b = wire.AppendOptionalInt64Field(b, 10, int64(v["requested_visibility"].(int32)))
	return b
}

func buildW3CreateAgentFromTemplateRequest(v map[string]any) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, v["share_id"].(string))
	b = wire.AppendStringField(b, 2, v["agent_id"].(string))
	b = wire.AppendOptionalUint32Field(b, 3, v["expected_active_version"].(uint32))
	b = wire.AppendOptionalInt64Field(b, 4, int64(v["first_party_template"].(int32)))
	b = wire.AppendOptionalStringField(b, 5, v["creator_context"].(string))
	b = wire.AppendOptionalBoolField(b, 6, v["setup_delegation_supported"].(bool))
	return b
}

func testTemplateRPC(t *testing.T, method string, wantReq, fixture []byte, want Message, call func(context.Context, *Client) (Message, error)) {
	t.Helper()

	t.Run(method+"/request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(fixture)
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s decoded response mismatch\n got: %#v\nwant: %#v", method, got, want)
		}
	})

	t.Run(method+"/truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run(method+"/http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestW3TemplateSchemaRoundTrips(t *testing.T) {
	template := fullTemplateValues()
	agent := fullAgentValues()
	person := fullRoomPersonValues()
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"GrokBotTemplate", schemaGrokBotTemplate, template},
		{"GrokBotRoomPerson", schemaGrokBotRoomPerson, person},
		{"GrokBotAgent", schemaGrokBotAgent, agent},
		{"CreateGrokBotTemplateRequest", schemaCreateGrokBotTemplateRequest, map[string]any{
			"name": "Template One", "avatar_shape": "circle", "avatar_color": "#ff0000",
			"source_agent_id": "agent-src", "blob_content_type": "application/json",
			"blob_byte_size": int64(2048), "description": "desc", "requested_visibility": int32(1),
		}},
		{"CreateGrokBotTemplateResponse", schemaCreateGrokBotTemplateResponse, map[string]any{
			"template": template, "blob_put_url": "https://example.com/put", "version": uint32(4),
		}},
		{"DeleteGrokBotTemplateRequest", schemaDeleteGrokBotTemplateRequest, map[string]any{"share_id": "share-1"}},
		{"DeleteGrokBotTemplateResponse", schemaDeleteGrokBotTemplateResponse, map[string]any{}},
		{"SetGrokBotTemplateVisibilityRequest", schemaSetGrokBotTemplateVisibilityRequest, map[string]any{
			"share_id": "share-1", "visibility": int32(2),
		}},
		{"SetGrokBotTemplateVisibilityResponse", schemaSetGrokBotTemplateVisibilityResponse, map[string]any{"template": template}},
		{"ActivateGrokBotTemplateVersionRequest", schemaActivateGrokBotTemplateVersionRequest, map[string]any{
			"share_id": "share-1", "version": uint32(3),
		}},
		{"ActivateGrokBotTemplateVersionResponse", schemaActivateGrokBotTemplateVersionResponse, map[string]any{"template": template}},
		{"GetGrokBotTemplateVersionRequest", schemaGetGrokBotTemplateVersionRequest, map[string]any{
			"share_id": "share-1", "version": uint32(3),
		}},
		{"GetGrokBotTemplateVersionResponse", schemaGetGrokBotTemplateVersionResponse, map[string]any{
			"version": uint32(3), "active": true, "created_at_ms": int64(1700000000000),
			"blob_object_key": "templates/share-1/blob", "blob_get_url": "https://example.com/get",
			"visibility": int32(1),
		}},
		{"GetGrokBotTemplateForSourceAgentRequest", schemaGetGrokBotTemplateForSourceAgentRequest, map[string]any{"source_agent_id": "agent-src"}},
		{"GetGrokBotTemplateForSourceAgentResponse", schemaGetGrokBotTemplateForSourceAgentResponse, map[string]any{
			"template": template, "export_policy": "team_only", "has_team": true,
		}},
		{"GetGrokBotTemplateExportPolicyRequest", schemaGetGrokBotTemplateExportPolicyRequest, map[string]any{}},
		{"GetGrokBotTemplateExportPolicyResponse", schemaGetGrokBotTemplateExportPolicyResponse, map[string]any{
			"export_policy": "team_only", "has_team": true,
		}},
		{"GetPublicGrokBotTemplateRequest", schemaGetPublicGrokBotTemplateRequest, map[string]any{"share_id": "share-1"}},
		{"GetPublicGrokBotTemplateResponse", schemaGetPublicGrokBotTemplateResponse, map[string]any{
			"template": template, "owner_display_name": "Ada",
		}},
		{"GetGrokBotTemplateImportDetailsRequest", schemaGetGrokBotTemplateImportDetailsRequest, map[string]any{"share_id": "share-1"}},
		{"GetGrokBotTemplateImportDetailsResponse", schemaGetGrokBotTemplateImportDetailsResponse, map[string]any{
			"template": template, "blob_get_url": "https://example.com/get",
			"expected_active_version": uint32(3), "creator_display_name": "Ada",
		}},
		{"CreateGrokBotAgentFromTemplateRequest", schemaCreateGrokBotAgentFromTemplateRequest, map[string]any{
			"share_id": "share-1", "agent_id": "agent-1", "expected_active_version": uint32(3),
			"first_party_template": int32(1), "creator_context": "ctx", "setup_delegation_supported": true,
		}},
		{"CreateGrokBotAgentFromTemplateResponse", schemaCreateGrokBotAgentFromTemplateResponse, map[string]any{
			"agent": agent, "blob_get_url": "https://example.com/get",
			"setup_handled_by_server": true, "conversational_setup_enabled": true,
			"getting_started_trusted": true,
		}},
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

func TestW3TemplatesRPCs(t *testing.T) {
	template := fullTemplateValues()
	agent := fullAgentValues()

	createReqValues := map[string]any{
		"name": "Template One", "avatar_shape": "circle", "avatar_color": "#ff0000",
		"source_agent_id": "agent-src", "blob_content_type": "application/json",
		"blob_byte_size": int64(2048), "description": "desc", "requested_visibility": int32(1),
	}
	createReq := buildW3CreateTemplateRequest(createReqValues)
	var createResp []byte
	createResp = wire.AppendBytesField(createResp, 1, buildW3TemplateMessage(template))
	createResp = wire.AppendOptionalStringField(createResp, 2, "https://example.com/put")
	createResp = wire.AppendUint32Field(createResp, 3, 4)
	testTemplateRPC(t, "CreateGrokBotTemplate", createReq, createResp, map[string]any{
		"template": template, "blob_put_url": "https://example.com/put", "version": uint32(4),
	}, func(ctx context.Context, c *Client) (Message, error) {
		return c.CreateTemplate(ctx, createReqValues)
	})

	deleteReq := wire.AppendStringField(nil, 1, "share-1")
	testTemplateRPC(t, "DeleteGrokBotTemplate", deleteReq, nil, Message{},
		func(ctx context.Context, c *Client) (Message, error) {
			return Message{}, c.DeleteTemplate(ctx, "share-1")
		})

	visibilityReq := wire.AppendStringField(nil, 1, "share-1")
	visibilityReq = wire.AppendInt64Field(visibilityReq, 2, 2)
	var templateResp []byte
	templateResp = wire.AppendBytesField(templateResp, 1, buildW3TemplateMessage(template))
	testTemplateRPC(t, "SetGrokBotTemplateVisibility", visibilityReq, templateResp,
		map[string]any{"template": template},
		func(ctx context.Context, c *Client) (Message, error) {
			return c.SetTemplateVisibility(ctx, "share-1", 2)
		})

	versionReq := wire.AppendStringField(nil, 1, "share-1")
	versionReq = wire.AppendUint32Field(versionReq, 2, 3)
	testTemplateRPC(t, "ActivateGrokBotTemplateVersion", versionReq, templateResp,
		map[string]any{"template": template},
		func(ctx context.Context, c *Client) (Message, error) {
			return c.ActivateTemplateVersion(ctx, Message{"share_id": "share-1", "version": uint32(3)})
		})

	var versionResp []byte
	versionResp = wire.AppendUint32Field(versionResp, 1, 3)
	versionResp = wire.AppendBoolField(versionResp, 2, true)
	versionResp = wire.AppendInt64Field(versionResp, 3, int64(1700000000000))
	versionResp = wire.AppendStringField(versionResp, 4, "templates/share-1/blob")
	versionResp = wire.AppendStringField(versionResp, 5, "https://example.com/get")
	versionResp = wire.AppendInt64Field(versionResp, 6, 1)
	testTemplateRPC(t, "GetGrokBotTemplateVersion", versionReq, versionResp, map[string]any{
		"version": uint32(3), "active": true, "created_at_ms": int64(1700000000000),
		"blob_object_key": "templates/share-1/blob", "blob_get_url": "https://example.com/get",
		"visibility": int32(1),
	}, func(ctx context.Context, c *Client) (Message, error) {
		return c.GetTemplateVersion(ctx, Message{"share_id": "share-1", "version": uint32(3)})
	})

	forAgentReq := wire.AppendStringField(nil, 1, "agent-src")
	var forAgentResp []byte
	forAgentResp = wire.AppendBytesField(forAgentResp, 1, buildW3TemplateMessage(template))
	forAgentResp = wire.AppendOptionalStringField(forAgentResp, 2, "team_only")
	forAgentResp = wire.AppendOptionalBoolField(forAgentResp, 3, true)
	testTemplateRPC(t, "GetGrokBotTemplateForSourceAgent", forAgentReq, forAgentResp, map[string]any{
		"template": template, "export_policy": "team_only", "has_team": true,
	}, func(ctx context.Context, c *Client) (Message, error) {
		return c.GetTemplateForSourceAgent(ctx, "agent-src")
	})

	var exportResp []byte
	exportResp = wire.AppendOptionalStringField(exportResp, 1, "team_only")
	exportResp = wire.AppendOptionalBoolField(exportResp, 2, true)
	testTemplateRPC(t, "GetGrokBotTemplateExportPolicy", nil, exportResp, map[string]any{
		"export_policy": "team_only", "has_team": true,
	}, func(ctx context.Context, c *Client) (Message, error) {
		return c.GetTemplateExportPolicy(ctx)
	})

	shareReq := wire.AppendStringField(nil, 1, "share-1")
	var publicResp []byte
	publicResp = wire.AppendBytesField(publicResp, 1, buildW3TemplateMessage(template))
	publicResp = wire.AppendStringField(publicResp, 2, "Ada")
	testTemplateRPC(t, "GetPublicGrokBotTemplate", shareReq, publicResp, map[string]any{
		"template": template, "owner_display_name": "Ada",
	}, func(ctx context.Context, c *Client) (Message, error) {
		return c.GetPublicTemplate(ctx, Message{"share_id": "share-1"})
	})

	var importResp []byte
	importResp = wire.AppendBytesField(importResp, 1, buildW3TemplateMessage(template))
	importResp = wire.AppendStringField(importResp, 2, "https://example.com/get")
	importResp = wire.AppendUint32Field(importResp, 3, 3)
	importResp = wire.AppendStringField(importResp, 4, "Ada")
	testTemplateRPC(t, "GetGrokBotTemplateImportDetails", shareReq, importResp, map[string]any{
		"template": template, "blob_get_url": "https://example.com/get",
		"expected_active_version": uint32(3), "creator_display_name": "Ada",
	}, func(ctx context.Context, c *Client) (Message, error) {
		return c.GetTemplateImportDetails(ctx, Message{"share_id": "share-1"})
	})

	createAgentReqValues := map[string]any{
		"share_id": "share-1", "agent_id": "agent-1", "expected_active_version": uint32(3),
		"first_party_template": int32(1), "creator_context": "ctx", "setup_delegation_supported": true,
	}
	createAgentReq := buildW3CreateAgentFromTemplateRequest(createAgentReqValues)
	var createAgentResp []byte
	createAgentResp = wire.AppendBytesField(createAgentResp, 1, buildW3Agent(agent))
	createAgentResp = wire.AppendOptionalStringField(createAgentResp, 2, "https://example.com/get")
	createAgentResp = wire.AppendBoolField(createAgentResp, 3, true)
	createAgentResp = wire.AppendBoolField(createAgentResp, 4, true)
	createAgentResp = wire.AppendBoolField(createAgentResp, 5, true)
	testTemplateRPC(t, "CreateGrokBotAgentFromTemplate", createAgentReq, createAgentResp, map[string]any{
		"agent": agent, "blob_get_url": "https://example.com/get",
		"setup_handled_by_server": true, "conversational_setup_enabled": true,
		"getting_started_trusted": true,
	}, func(ctx context.Context, c *Client) (Message, error) {
		return c.CreateAgentFromTemplate(ctx, createAgentReqValues)
	})
}

func TestW3TemplatesRequiredIDs(t *testing.T) {
	client := &Client{}
	cases := []struct {
		name string
		call func() error
	}{
		{"DeleteTemplate", func() error { return client.DeleteTemplate(context.Background(), "") }},
		{"SetTemplateVisibility", func() error {
			_, err := client.SetTemplateVisibility(context.Background(), "  ", 1)
			return err
		}},
		{"GetTemplateForSourceAgent", func() error {
			_, err := client.GetTemplateForSourceAgent(context.Background(), "")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatalf("%s = nil error, want plain error", tc.name)
			}
			var rpcErr *connect.RPCError
			if errors.As(err, &rpcErr) {
				t.Fatalf("%s error = %T, want plain error", tc.name, err)
			}
		})
	}
}
