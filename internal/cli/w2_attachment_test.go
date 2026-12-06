package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func TestCLIChatAttachmentCommands(t *testing.T) {
	readPayload := []byte("attachment-body-0123456789")

	var failMethod string
	var gotRead struct {
		paths    []string
		offsets  []int64
		sessions []string
	}
	var gotUpload struct {
		names    []string
		offsets  []int64
		shas     []string
		sessions []string
		data     []byte
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
		case "/" + grokbot.ServiceGrokBot + "/ReadGrokBotAgentAttachmentChunk":
			var offset int64
			var length uint32
			if err := wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotRead.paths = append(gotRead.paths, string(f.Bytes))
				case 2:
					offset = wire.Int64(f)
				case 3:
					length = uint32(f.Varint)
				case 4:
					gotRead.sessions = append(gotRead.sessions, string(f.Bytes))
				}
				return nil
			}); err != nil {
				t.Errorf("decode read request: %v", err)
			}
			end := offset + int64(length)
			if end > int64(len(readPayload)) {
				end = int64(len(readPayload))
			}
			gotRead.offsets = append(gotRead.offsets, offset)
			resp := wire.AppendBytesField(nil, 1, readPayload[offset:end])
			resp = wire.AppendInt64Field(resp, 2, int64(len(readPayload)))
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/UploadGrokBotAgentAttachmentChunk":
			var offset, total int64
			var name, sha, session string
			var data []byte
			if err := wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					if string(f.Bytes) != "agent-1" {
						t.Errorf("unexpected agent: %q", f.Bytes)
					}
				case 3:
					name = string(f.Bytes)
				case 4:
					offset = wire.Int64(f)
				case 5:
					total = wire.Int64(f)
				case 6:
					data = append([]byte(nil), f.Bytes...)
				case 7:
					sha = string(f.Bytes)
				case 8:
					session = string(f.Bytes)
				}
				return nil
			}); err != nil {
				t.Errorf("decode upload request: %v", err)
			}
			gotUpload.names = append(gotUpload.names, name)
			gotUpload.offsets = append(gotUpload.offsets, offset)
			gotUpload.shas = append(gotUpload.shas, sha)
			gotUpload.sessions = append(gotUpload.sessions, session)
			gotUpload.data = append(gotUpload.data, data...)
			end := offset + int64(len(data))
			resp := wire.AppendInt64Field(nil, 1, end)
			if total > 0 && end >= total {
				resp = wire.AppendOptionalStringField(resp, 2, "/srv/attach/"+name)
			}
			_, _ = w.Write(resp)
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	uploadContent := []byte("hello attachment data")
	localFile := filepath.Join(t.TempDir(), "local.bin")
	if err := os.WriteFile(localFile, uploadContent, 0o600); err != nil {
		t.Fatalf("write local file: %v", err)
	}

	// 1. attach-upload human output with multi-chunk upload.
	if code := Run(ctx, []string{"chat", "attach-upload", "alpha", localFile, "--chunk-size", "4", "--session", "sess-u"}, opts); code != 0 {
		t.Fatalf("attach-upload exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "uploaded /srv/attach/local.bin") {
		t.Fatalf("unexpected upload output:\n%s", out.String())
	}
	if !bytes.Equal(gotUpload.data, uploadContent) {
		t.Fatalf("reconstructed upload %q, want %q", gotUpload.data, uploadContent)
	}
	wantSum := sha256.Sum256(uploadContent)
	wantSHA := hex.EncodeToString(wantSum[:])
	if len(gotUpload.offsets) < 2 {
		t.Fatalf("expected multi-chunk upload, got offsets %v", gotUpload.offsets)
	}
	for i := range gotUpload.offsets {
		if gotUpload.names[i] != "local.bin" || gotUpload.sessions[i] != "sess-u" {
			t.Fatalf("unexpected upload envelope at %d: %+v", i, gotUpload)
		}
		if i == len(gotUpload.offsets)-1 {
			if gotUpload.shas[i] != wantSHA {
				t.Fatalf("final sha: got %q want %q", gotUpload.shas[i], wantSHA)
			}
		} else if gotUpload.shas[i] != "" {
			t.Fatalf("non-final sha must be absent: %v", gotUpload.shas)
		}
	}
	if strings.Contains(errBuf.String(), string(uploadContent)) {
		t.Fatalf("upload content leaked to stderr: %q", errBuf.String())
	}

	// 2. attach-upload --json with a custom name.
	out.Reset()
	errBuf.Reset()
	gotUpload = struct {
		names    []string
		offsets  []int64
		shas     []string
		sessions []string
		data     []byte
	}{}
	jsonContent := []byte("abc")
	jsonFile := filepath.Join(t.TempDir(), "json.bin")
	if err := os.WriteFile(jsonFile, jsonContent, 0o600); err != nil {
		t.Fatalf("write json file: %v", err)
	}
	if code := Run(ctx, []string{"chat", "attach-upload", "alpha", jsonFile, "--name", "custom.txt", "--json"}, opts); code != 0 {
		t.Fatalf("attach-upload --json exited %d: %s", code, errBuf.String())
	}
	var up grokbot.UploadChunkResult
	if err := json.Unmarshal(out.Bytes(), &up); err != nil {
		t.Fatalf("unmarshal upload json: %v out=%s", err, out.String())
	}
	if up.Path == nil || *up.Path != "/srv/attach/custom.txt" || up.ReceivedBytes != int64(len(jsonContent)) {
		t.Fatalf("unexpected upload json: %+v", up)
	}
	if len(gotUpload.names) != 1 || gotUpload.names[0] != "custom.txt" {
		t.Fatalf("unexpected custom name: %v", gotUpload.names)
	}

	// 3. attach-read to stdout, multi-chunk.
	out.Reset()
	errBuf.Reset()
	gotRead = struct {
		paths    []string
		offsets  []int64
		sessions []string
	}{}
	if code := Run(ctx, []string{"chat", "attach-read", "/srv/file", "--chunk-size", "3", "--session", "sess-r"}, opts); code != 0 {
		t.Fatalf("attach-read exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(out.Bytes(), readPayload) {
		t.Fatalf("read stdout %q, want %q", out.Bytes(), readPayload)
	}
	if len(gotRead.offsets) < 2 || gotRead.offsets[0] != 0 {
		t.Fatalf("expected multi-chunk read, got offsets %v", gotRead.offsets)
	}
	for i := range gotRead.offsets {
		if gotRead.paths[i] != "/srv/file" || gotRead.sessions[i] != "sess-r" {
			t.Fatalf("unexpected read envelope at %d: %+v", i, gotRead)
		}
	}

	// 4. attach-read -o with --json.
	out.Reset()
	errBuf.Reset()
	gotRead = struct {
		paths    []string
		offsets  []int64
		sessions []string
	}{}
	jsonOutFile := filepath.Join(t.TempDir(), "downloaded.json.bin")
	if code := Run(ctx, []string{"chat", "attach-read", "/srv/file", "--chunk-size", "5", "-o", jsonOutFile, "--json", "--session", "sess-r"}, opts); code != 0 {
		t.Fatalf("attach-read -o --json exited %d: %s", code, errBuf.String())
	}
	written, err := os.ReadFile(jsonOutFile)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(written, readPayload) {
		t.Fatalf("downloaded file %q, want %q", written, readPayload)
	}
	var readJSON struct {
		Path      string `json:"path"`
		Bytes     int64  `json:"bytes"`
		TotalSize int64  `json:"total_size"`
	}
	if err := json.Unmarshal(out.Bytes(), &readJSON); err != nil {
		t.Fatalf("unmarshal read json: %v out=%s", err, out.String())
	}
	if readJSON.Path != "/srv/file" || readJSON.Bytes != int64(len(readPayload)) || readJSON.TotalSize != int64(len(readPayload)) {
		t.Fatalf("unexpected read json: %+v", readJSON)
	}

	// 5. attach-read -o human output.
	out.Reset()
	errBuf.Reset()
	humanOutFile := filepath.Join(t.TempDir(), "downloaded.bin")
	if code := Run(ctx, []string{"chat", "attach-read", "/srv/file", "-o", humanOutFile}, opts); code != 0 {
		t.Fatalf("attach-read -o exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "downloaded /srv/file") {
		t.Fatalf("unexpected read output:\n%s", out.String())
	}
	if written, err := os.ReadFile(humanOutFile); err != nil || !bytes.Equal(written, readPayload) {
		t.Fatalf("human downloaded file: err=%v content=%q", err, written)
	}

	// 6. usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	usageCases := [][]string{
		{"chat", "attach-upload"},
		{"chat", "attach-upload", "alpha"},
		{"chat", "attach-upload", "alpha", localFile, "--chunk-size", "-1"},
		{"chat", "attach-read"},
		{"chat", "attach-read", "/srv/file", "--json"},
		{"chat", "attach-read", "/srv/file", "--chunk-size", "-2"},
	}
	for _, args := range usageCases {
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}

	// 7. RPC errors exit 1 with the fully-qualified RPC name on stderr.
	out.Reset()
	errBuf.Reset()
	failMethod = "ReadGrokBotAgentAttachmentChunk"
	if code := Run(ctx, []string{"chat", "attach-read", "/srv/file", "-o", filepath.Join(t.TempDir(), "x.bin")}, opts); code != 1 {
		t.Fatalf("read rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/ReadGrokBotAgentAttachmentChunk") {
		t.Fatalf("read rpc name missing from stderr:\n%s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	failMethod = "UploadGrokBotAgentAttachmentChunk"
	if code := Run(ctx, []string{"chat", "attach-upload", "alpha", localFile}, opts); code != 1 {
		t.Fatalf("upload rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/UploadGrokBotAgentAttachmentChunk") {
		t.Fatalf("upload rpc name missing from stderr:\n%s", errBuf.String())
	}
	failMethod = ""
}
