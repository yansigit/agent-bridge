package cli

import (
	"bytes"
	"context"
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

func TestCLIAdminTranscriptCommit(t *testing.T) {
	var fail bool
	var gotAgent, gotSession string
	var gotGeneration uint32
	var gotEntries []grokbot.CommitEntry
	var entryBodyPresent []bool
	var gotDeletes []grokbot.CommitDelete

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+grokbot.ServiceGrokBot+"/ListGrokBotAgents" {
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
			return
		}
		if r.URL.Path != "/"+grokbot.ServiceGrokBot+"/CommitGrokBotTranscriptEntries" {
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = wire.Decode(body, func(f wire.Field) error {
			switch f.Num {
			case 1:
				gotAgent = string(f.Bytes)
			case 2:
				gotGeneration = uint32(f.Varint)
			case 3:
				var e grokbot.CommitEntry
				hasBody := false
				_ = wire.Decode(f.Bytes, func(ef wire.Field) error {
					switch ef.Num {
					case 1:
						e.Seq = ef.Varint
					case 2:
						e.EntryKind = string(ef.Bytes)
					case 3:
						hasBody = true
						e.Body = append([]byte(nil), ef.Bytes...)
					case 4:
						e.BlobHash = string(ef.Bytes)
					case 5:
						e.UpdatedSeq = ef.Varint
					case 6:
						e.EntryID = string(ef.Bytes)
					case 7:
						e.BodyOmitted = ef.Varint != 0
					}
					return nil
				})
				gotEntries = append(gotEntries, e)
				entryBodyPresent = append(entryBodyPresent, hasBody)
			case 4:
				var d grokbot.CommitDelete
				_ = wire.Decode(f.Bytes, func(df wire.Field) error {
					switch df.Num {
					case 1:
						d.Seq = df.Varint
					case 2:
						d.UpdatedSeq = df.Varint
					case 3:
						d.EntryID = string(df.Bytes)
					}
					return nil
				})
				gotDeletes = append(gotDeletes, d)
			case 5:
				gotSession = string(f.Bytes)
			}
			return nil
		})

		r1 := wire.AppendUint64Field(nil, 1, 11)
		r1 = wire.AppendUint64Field(r1, 2, 22)
		r2 := wire.AppendUint64Field(nil, 1, 33)
		r2 = wire.AppendUint64Field(r2, 2, 44)
		resp := wire.AppendUint32Field(nil, 1, 3)
		resp = wire.AppendUint32Field(resp, 2, 1)
		resp = wire.AppendBytesField(resp, 3, r1)
		resp = wire.AppendBytesField(resp, 3, r2)
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	dir := t.TempDir()
	validFile := filepath.Join(dir, "transcript.json")
	valid := `{"entries":[{"seq":1,"entry_kind":"message","body_base64":"","blob_hash":"blob-1","updated_seq":2,"entry_id":"e1","body_omitted":true},{"seq":3,"entry_kind":"tool","updated_seq":4}],"deletes":[{"seq":5,"updated_seq":6,"entry_id":"d1"}]}`
	if err := os.WriteFile(validFile, []byte(valid), 0o600); err != nil {
		t.Fatalf("write transcript file: %v", err)
	}

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// 1. valid file, human output, rejections printed as data with exit 0.
	if code := Run(ctx, []string{"admin", "transcript", "commit", "alpha", "--generation", "7", "--session", "sess-9", "--file", validFile}, opts); code != 0 {
		t.Fatalf("transcript commit exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "committed: 3") || !strings.Contains(out.String(), "deleted: 1") {
		t.Fatalf("unexpected human output:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "rejected seq=11 current_updated_seq=22") || !strings.Contains(out.String(), "rejected seq=33 current_updated_seq=44") {
		t.Fatalf("missing rejection lines:\n%s", out.String())
	}
	if gotAgent != "agent-1" || gotSession != "sess-9" || gotGeneration != 7 {
		t.Fatalf("unexpected request metadata: agent=%q session=%q gen=%d", gotAgent, gotSession, gotGeneration)
	}
	if len(gotEntries) != 2 || len(gotDeletes) != 1 {
		t.Fatalf("unexpected request counts: entries=%+v deletes=%+v", gotEntries, gotDeletes)
	}
	if !entryBodyPresent[0] || len(gotEntries[0].Body) != 0 {
		t.Fatalf("expected present-but-empty body on entry 0: present=%v body=%x", entryBodyPresent[0], gotEntries[0].Body)
	}
	if entryBodyPresent[1] {
		t.Fatalf("expected absent body on entry 1")
	}
	if gotEntries[0].BlobHash != "blob-1" || gotEntries[0].UpdatedSeq != 2 || gotEntries[0].EntryID != "e1" || !gotEntries[0].BodyOmitted {
		t.Fatalf("unexpected entry 0: %+v", gotEntries[0])
	}
	if gotDeletes[0].Seq != 5 || gotDeletes[0].UpdatedSeq != 6 || gotDeletes[0].EntryID != "d1" {
		t.Fatalf("unexpected delete: %+v", gotDeletes[0])
	}

	// 2. --json output decodes the full response.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"admin", "transcript", "commit", "alpha", "--generation", "7", "--session", "sess-9", "--file", validFile, "--json"}, opts); code != 0 {
		t.Fatalf("transcript commit --json exited %d: %s", code, errBuf.String())
	}
	var res grokbot.CommitResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, out.String())
	}
	if res.CommittedCount != 3 || res.DeletedCount != 1 || len(res.Rejections) != 2 || res.Rejections[1].CurrentUpdatedSeq != 44 {
		t.Fatalf("unexpected json result: %+v", res)
	}

	// 3. bad JSON exits 2.
	out.Reset()
	errBuf.Reset()
	badFile := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badFile, []byte("{"), 0o600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if code := Run(ctx, []string{"admin", "transcript", "commit", "alpha", "--generation", "1", "--session", "s", "--file", badFile}, opts); code != 2 {
		t.Fatalf("bad json exited %d, want 2", code)
	}

	// 4. missing required arguments exit 2.
	emptyFile := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(emptyFile, []byte(`{"entries":[],"deletes":[]}`), 0o600); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	cases := [][]string{
		{"admin", "transcript", "commit"},
		{"admin", "transcript", "commit", "alpha", "--session", "s", "--file", validFile},
		{"admin", "transcript", "commit", "alpha", "--generation", "1", "--file", validFile},
		{"admin", "transcript", "commit", "alpha", "--generation", "1", "--session", "s"},
		{"admin", "transcript", "commit", "alpha", "--generation", "1", "--session", "s", "--file", emptyFile},
		{"admin", "transcript", "commit", "--generation", "1", "--session", "s", "--file", validFile},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2: %s", args, code, errBuf.String())
		}
	}

	// 5. RPC errors exit 1 with the fully-qualified RPC name on stderr.
	out.Reset()
	errBuf.Reset()
	fail = true
	if code := Run(ctx, []string{"admin", "transcript", "commit", "alpha", "--generation", "1", "--session", "s", "--file", validFile}, opts); code != 1 {
		t.Fatalf("rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/CommitGrokBotTranscriptEntries") {
		t.Fatalf("rpc name missing from stderr:\n%s", errBuf.String())
	}
	fail = false
}
