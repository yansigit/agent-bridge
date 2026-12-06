package grokbot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/wire"
)

func TestMarshalAttachmentRequests(t *testing.T) {
	readReq := wire.AppendStringField(nil, 1, "dir/file.txt")
	readReq = wire.AppendInt64Field(readReq, 2, 7)
	readReq = wire.AppendUint32Field(readReq, 3, 4)
	readReq = wire.AppendOptionalStringField(readReq, 4, "sess-1")
	if got := marshalReadGrokBotAgentAttachmentChunkRequest("dir/file.txt", 7, 4, "sess-1"); !bytes.Equal(got, readReq) {
		t.Fatalf("read chunk request: got %x want %x", got, readReq)
	}

	// Zero offset/length and empty session are omitted by proto3 rules.
	minRead := wire.AppendStringField(nil, 1, "dir/file.txt")
	if got := marshalReadGrokBotAgentAttachmentChunkRequest("dir/file.txt", 0, 0, ""); !bytes.Equal(got, minRead) {
		t.Fatalf("minimal read chunk request: got %x want %x", got, minRead)
	}

	upload := UploadChunkRequest{
		AgentID:   "agent-1",
		UploadID:  "upload-2",
		FileName:  "report.txt",
		Offset:    3,
		TotalSize: 10,
		Data:      []byte("abc"),
		SHA256Hex: "deadbeef",
		SessionID: "sess-3",
	}
	wantUpload := wire.AppendStringField(nil, 1, "agent-1")
	wantUpload = wire.AppendStringField(wantUpload, 2, "upload-2")
	wantUpload = wire.AppendStringField(wantUpload, 3, "report.txt")
	wantUpload = wire.AppendInt64Field(wantUpload, 4, 3)
	wantUpload = wire.AppendInt64Field(wantUpload, 5, 10)
	wantUpload = wire.AppendBytesField(wantUpload, 6, []byte("abc"))
	wantUpload = wire.AppendOptionalStringField(wantUpload, 7, "deadbeef")
	wantUpload = wire.AppendOptionalStringField(wantUpload, 8, "sess-3")
	if got := marshalUploadGrokBotAgentAttachmentChunkRequest(upload); !bytes.Equal(got, wantUpload) {
		t.Fatalf("upload chunk request: got %x want %x", got, wantUpload)
	}

	// Optional sha/session are omitted when empty.
	upload.SHA256Hex = ""
	upload.SessionID = ""
	wantUpload = wire.AppendStringField(nil, 1, "agent-1")
	wantUpload = wire.AppendStringField(wantUpload, 2, "upload-2")
	wantUpload = wire.AppendStringField(wantUpload, 3, "report.txt")
	wantUpload = wire.AppendInt64Field(wantUpload, 4, 3)
	wantUpload = wire.AppendInt64Field(wantUpload, 5, 10)
	wantUpload = wire.AppendBytesField(wantUpload, 6, []byte("abc"))
	if got := marshalUploadGrokBotAgentAttachmentChunkRequest(upload); !bytes.Equal(got, wantUpload) {
		t.Fatalf("upload chunk request without optionals: got %x want %x", got, wantUpload)
	}
}

func TestUnmarshalAttachmentResponses(t *testing.T) {
	readResp := wire.AppendBytesField(nil, 1, []byte("abcd"))
	readResp = wire.AppendInt64Field(readResp, 2, 99)
	got, err := unmarshalReadGrokBotAgentAttachmentChunkResponse(readResp)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if !bytes.Equal(got.Data, []byte("abcd")) || got.TotalSize != 99 {
		t.Fatalf("unexpected read response: %+v", got)
	}

	uploadResp := wire.AppendInt64Field(nil, 1, 12)
	uploadResp = wire.AppendOptionalStringField(uploadResp, 2, "srv/path")
	up, err := unmarshalUploadGrokBotAgentAttachmentChunkResponse(uploadResp)
	if err != nil {
		t.Fatalf("upload response: %v", err)
	}
	if up.ReceivedBytes != 12 || up.Path == nil || *up.Path != "srv/path" {
		t.Fatalf("unexpected upload response: %+v", up)
	}

	up, err = unmarshalUploadGrokBotAgentAttachmentChunkResponse(nil)
	if err != nil {
		t.Fatalf("empty upload response: %v", err)
	}
	if up.ReceivedBytes != 0 || up.Path != nil {
		t.Fatalf("expected empty upload response, got %+v", up)
	}
}

func TestW2AttachmentReadRPC(t *testing.T) {
	method := "ReadGrokBotAgentAttachmentChunk"
	wantReq := wire.AppendStringField(nil, 1, "dir/file.txt")
	wantReq = wire.AppendInt64Field(wantReq, 2, 7)
	wantReq = wire.AppendUint32Field(wantReq, 3, 4)
	wantReq = wire.AppendOptionalStringField(wantReq, 4, "sess-1")
	fullResp := wire.AppendBytesField(nil, 1, []byte("abcd"))
	fullResp = wire.AppendInt64Field(fullResp, 2, 123)
	call := func(ctx context.Context, c *Client) (AttachmentChunk, error) {
		return c.ReadAttachmentChunk(ctx, "dir/file.txt", 7, 4, "sess-1")
	}

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(fullResp)
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if !bytes.Equal(got.Data, []byte("abcd")) || got.TotalSize != 123 {
			t.Fatalf("unexpected response: %+v", got)
		}
	})

	t.Run("absent_optional", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(nil)
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if got.Data != nil || got.TotalSize != 0 {
			t.Fatalf("expected empty response, got %+v", got)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestW2AttachmentUploadRPC(t *testing.T) {
	method := "UploadGrokBotAgentAttachmentChunk"
	req := UploadChunkRequest{
		AgentID:   "agent-1",
		UploadID:  "upload-2",
		FileName:  "report.txt",
		Offset:    3,
		TotalSize: 10,
		Data:      []byte("abc"),
		SHA256Hex: "deadbeef",
		SessionID: "sess-3",
	}
	wantReq := marshalUploadGrokBotAgentAttachmentChunkRequest(req)
	fullResp := wire.AppendInt64Field(nil, 1, 7)
	fullResp = wire.AppendOptionalStringField(fullResp, 2, "srv/report.txt")
	call := func(ctx context.Context, c *Client) (UploadChunkResult, error) {
		return c.UploadAttachmentChunk(ctx, req)
	}

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(fullResp)
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if got.ReceivedBytes != 7 || got.Path == nil || *got.Path != "srv/report.txt" {
			t.Fatalf("unexpected response: %+v", got)
		}
	})

	t.Run("absent_optional_path", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(wire.AppendInt64Field(nil, 1, 3))
		}))
		defer srv.Close()

		got, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if got.ReceivedBytes != 3 || got.Path != nil {
			t.Fatalf("expected absent path, got %+v", got)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestW2AttachmentDownloadMultiChunk(t *testing.T) {
	payload := []byte("abcdef")
	var offsets []int64
	var sessions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/ReadGrokBotAgentAttachmentChunk" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		var offset int64
		var length uint32
		var session string
		if err := wire.Decode(body, func(f wire.Field) error {
			switch f.Num {
			case 1:
				if string(f.Bytes) != "dir/file.txt" {
					t.Errorf("unexpected path field: %q", f.Bytes)
				}
			case 2:
				offset = wire.Int64(f)
			case 3:
				length = uint32(f.Varint)
			case 4:
				session = string(f.Bytes)
			}
			return nil
		}); err != nil {
			t.Errorf("decode request: %v", err)
		}
		offsets = append(offsets, offset)
		sessions = append(sessions, session)
		end := offset + int64(length)
		if end > int64(len(payload)) {
			end = int64(len(payload))
		}
		resp := wire.AppendBytesField(nil, 1, payload[offset:end])
		resp = wire.AppendInt64Field(resp, 2, int64(len(payload)))
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	var out bytes.Buffer
	n, err := newTestClient(srv).DownloadAttachment(context.Background(), "dir/file.txt", "sess-9", 2, &out)
	if err != nil {
		t.Fatalf("DownloadAttachment: %v", err)
	}
	if n != int64(len(payload)) || !bytes.Equal(out.Bytes(), payload) {
		t.Fatalf("downloaded %d bytes %q, want %q", n, out.Bytes(), payload)
	}
	if len(offsets) != 3 || offsets[0] != 0 || offsets[1] != 2 || offsets[2] != 4 {
		t.Fatalf("unexpected offsets: %v", offsets)
	}
	for _, s := range sessions {
		if s != "sess-9" {
			t.Fatalf("unexpected session: %q", s)
		}
	}
}

func TestW2AttachmentDownloadZeroChunkGuard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := wire.AppendInt64Field(nil, 2, 10)
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	var out bytes.Buffer
	n, err := newTestClient(srv).DownloadAttachment(context.Background(), "dir/file.txt", "", 4, &out)
	if err == nil {
		t.Fatalf("expected zero-byte guard error")
	}
	if !strings.Contains(err.Error(), "zero bytes") {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 || out.Len() != 0 {
		t.Fatalf("unexpected partial output: n=%d out=%q", n, out.Bytes())
	}
}

func TestW2AttachmentDownloadEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	var out bytes.Buffer
	n, err := newTestClient(srv).DownloadAttachment(context.Background(), "dir/empty", "", 0, &out)
	if err != nil {
		t.Fatalf("DownloadAttachment empty: %v", err)
	}
	if n != 0 || out.Len() != 0 {
		t.Fatalf("unexpected empty result: n=%d out=%q", n, out.Bytes())
	}
}

func TestW2AttachmentUploadMultiChunk(t *testing.T) {
	payload := []byte("hello world")
	wantSum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(wantSum[:])

	var data []byte
	var offsets []int64
	var shas []string
	var uploadIDs []string
	var totalSizes []int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/UploadGrokBotAgentAttachmentChunk" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		var req UploadChunkRequest
		if err := wire.Decode(body, func(f wire.Field) error {
			switch f.Num {
			case 1:
				req.AgentID = string(f.Bytes)
			case 2:
				req.UploadID = string(f.Bytes)
			case 3:
				req.FileName = string(f.Bytes)
			case 4:
				req.Offset = wire.Int64(f)
			case 5:
				req.TotalSize = wire.Int64(f)
			case 6:
				req.Data = append([]byte(nil), f.Bytes...)
			case 7:
				req.SHA256Hex = string(f.Bytes)
			case 8:
				req.SessionID = string(f.Bytes)
			}
			return nil
		}); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if req.AgentID != "agent-1" || req.FileName != "report.txt" || req.SessionID != "sess-9" {
			t.Errorf("unexpected envelope: %+v", req)
		}
		offsets = append(offsets, req.Offset)
		shas = append(shas, req.SHA256Hex)
		uploadIDs = append(uploadIDs, req.UploadID)
		totalSizes = append(totalSizes, req.TotalSize)
		data = append(data, req.Data...)

		end := req.Offset + int64(len(req.Data))
		resp := wire.AppendInt64Field(nil, 1, end)
		if end >= req.TotalSize {
			resp = wire.AppendOptionalStringField(resp, 2, "srv/report.txt")
		}
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	res, err := newTestClient(srv).UploadAttachment(context.Background(), "agent-1", "sess-9", "report.txt", bytes.NewReader(payload), int64(len(payload)), 4)
	if err != nil {
		t.Fatalf("UploadAttachment: %v", err)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("reconstructed %q, want %q", data, payload)
	}
	if len(offsets) != 3 || offsets[0] != 0 || offsets[1] != 4 || offsets[2] != 8 {
		t.Fatalf("unexpected offsets: %v", offsets)
	}
	if shas[0] != "" || shas[1] != "" {
		t.Fatalf("sha256 must be absent on non-final chunks: %v", shas)
	}
	if shas[2] != wantSHA {
		t.Fatalf("final sha256: got %q want %q", shas[2], wantSHA)
	}
	for i, id := range uploadIDs {
		if id == "" || id != uploadIDs[0] {
			t.Fatalf("upload_id not stable at chunk %d: %v", i, uploadIDs)
		}
	}
	for i, size := range totalSizes {
		if size != int64(len(payload)) {
			t.Fatalf("total_size at chunk %d: got %d want %d", i, size, len(payload))
		}
	}
	if res.ReceivedBytes != int64(len(payload)) || res.Path == nil || *res.Path != "srv/report.txt" {
		t.Fatalf("unexpected final result: %+v", res)
	}
}

func TestW2AttachmentUploadTooLarge(t *testing.T) {
	c := &Client{}
	_, err := c.UploadAttachment(context.Background(), "agent-1", "", "big.bin", bytes.NewReader(nil), maxInMemoryAttachmentSize+1, 1024)
	if err == nil || !strings.Contains(err.Error(), "attachment too large for in-memory upload") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestW2AttachmentValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()
	if _, err := c.ReadAttachmentChunk(ctx, "", 0, 0, ""); err == nil {
		t.Fatalf("expected path validation error")
	}
	if _, err := c.UploadAttachmentChunk(ctx, UploadChunkRequest{UploadID: "u", FileName: "f"}); err == nil {
		t.Fatalf("expected agent_id validation error")
	}
	if _, err := c.UploadAttachmentChunk(ctx, UploadChunkRequest{AgentID: "a", FileName: "f"}); err == nil {
		t.Fatalf("expected upload_id validation error")
	}
	if _, err := c.UploadAttachmentChunk(ctx, UploadChunkRequest{AgentID: "a", UploadID: "u"}); err == nil {
		t.Fatalf("expected file_name validation error")
	}
	if _, err := c.DownloadAttachment(ctx, "", "", 0, io.Discard); err == nil {
		t.Fatalf("expected download path validation error")
	}
	if _, err := c.UploadAttachment(ctx, "", "", "f", bytes.NewReader(nil), 0, 0); err == nil {
		t.Fatalf("expected upload agent validation error")
	}
	if _, err := c.UploadAttachment(ctx, "a", "", "", bytes.NewReader(nil), 0, 0); err == nil {
		t.Fatalf("expected upload file_name validation error")
	}
}
