package dashboard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func canvasMetadataValues() map[string]any {
	return map[string]any{
		"store_id":          "store-1",
		"canvas_id":         "canvas-1",
		"title":             "My Canvas",
		"created_at":        "2026-01-01T00:00:00Z",
		"updated_at":        "2026-01-02T00:00:00Z",
		"visibility":        int32(2),
		"can_share_to_team": true,
	}
}

func getCanvasPayloadResponseValues() map[string]any {
	return map[string]any{
		"metadata":           canvasMetadataValues(),
		"render_bundle_gzip": []byte("gzipdata"),
		"data_json":          []byte(`{"a":1}`),
	}
}

func listUserCanvasesResponseValues() map[string]any {
	return map[string]any{
		"store_id":        "store-1",
		"canvases":        []any{canvasMetadataValues()},
		"next_page_token": "next",
	}
}

func TestCanvasSchemasRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		schema *wire.Schema
		values map[string]any
	}{
		{"CloudCanvasMetadata", schemaCloudCanvasMetadata, canvasMetadataValues()},
		{"GetCanvasPayloadRequest", schemaGetCanvasPayloadRequest, map[string]any{
			"store_id":  "store-1",
			"canvas_id": "canvas-1",
		}},
		{"GetCanvasPayloadResponse", schemaGetCanvasPayloadResponse, getCanvasPayloadResponseValues()},
		{"ListUserCanvasesRequest", schemaListUserCanvasesRequest, map[string]any{
			"page_size":   int32(25),
			"page_token":  "tok",
			"shared_only": true,
		}},
		{"ListUserCanvasesResponse", schemaListUserCanvasesResponse, listUserCanvasesResponseValues()},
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

func TestListUserCanvases(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaListUserCanvasesResponse.Encode(listUserCanvasesResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.ListUserCanvases(context.Background(), 25, "tok", true)
	if err != nil {
		t.Fatalf("ListUserCanvases: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/ListUserCanvases"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "08191203746f6b1801"
	if hex := hexString(gotBody); hex != wantHex {
		t.Fatalf("request body = %s, want %s", hex, wantHex)
	}
	if want := listUserCanvasesResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestGetCanvasPayload(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		fixture, err := schemaGetCanvasPayloadResponse.Encode(getCanvasPayloadResponseValues())
		if err != nil {
			t.Fatalf("build fixture: %v", err)
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := newTestClient(srv)
	got, err := client.GetCanvasPayload(context.Background(), "store-1", "canvas-1")
	if err != nil {
		t.Fatalf("GetCanvasPayload: %v", err)
	}
	if wantPath := "/" + ServiceDashboard + "/GetCanvasPayload"; gotPath != wantPath {
		t.Fatalf("request path = %q, want %q", gotPath, wantPath)
	}
	const wantHex = "0a0773746f72652d31120863616e7661732d31"
	if hex := hexString(gotBody); hex != wantHex {
		t.Fatalf("request body = %s, want %s", hex, wantHex)
	}
	if want := getCanvasPayloadResponseValues(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded response mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestCanvasRPCsTruncated(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"ListUserCanvases", func(c *Client) error {
			_, err := c.ListUserCanvases(context.Background(), 25, "tok", true)
			return err
		}},
		{"GetCanvasPayload", func(c *Client) error {
			_, err := c.GetCanvasPayload(context.Background(), "store-1", "canvas-1")
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte{0x0a, 0x05, 0x01})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	for _, tc := range cases {
		err := tc.call(client)
		var rpcErr *connect.RPCError
		if !errors.As(err, &rpcErr) {
			t.Fatalf("%s: expected *connect.RPCError, got %T: %v", tc.method, err, err)
		}
		if want := ServiceDashboard + "/" + tc.method; rpcErr.RPC != want {
			t.Fatalf("%s: RPC = %q, want %q", tc.method, rpcErr.RPC, want)
		}
	}
}

func TestCanvasRPCsHTTPError(t *testing.T) {
	cases := []struct {
		method string
		call   func(*Client) error
	}{
		{"ListUserCanvases", func(c *Client) error {
			_, err := c.ListUserCanvases(context.Background(), 25, "tok", true)
			return err
		}},
		{"GetCanvasPayload", func(c *Client) error {
			_, err := c.GetCanvasPayload(context.Background(), "store-1", "canvas-1")
			return err
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	client := newTestClient(srv)
	for _, tc := range cases {
		err := tc.call(client)
		var rpcErr *connect.RPCError
		if !errors.As(err, &rpcErr) {
			t.Fatalf("%s: expected *connect.RPCError, got %T: %v", tc.method, err, err)
		}
		if want := ServiceDashboard + "/" + tc.method; rpcErr.RPC != want {
			t.Fatalf("%s: RPC = %q, want %q", tc.method, rpcErr.RPC, want)
		}
		if rpcErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("%s: StatusCode = %d, want %d", tc.method, rpcErr.StatusCode, http.StatusInternalServerError)
		}
		if !strings.Contains(rpcErr.Message, "boom") {
			t.Fatalf("%s: message = %q, want boom detail", tc.method, rpcErr.Message)
		}
	}
}
