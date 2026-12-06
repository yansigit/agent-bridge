package grokbot

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"agent-bridge/internal/wire"
)

func transcriptCommitFixtures() ([]CommitEntry, []CommitDelete) {
	entries := []CommitEntry{
		{Seq: 1, EntryKind: "message", Body: []byte{}, BlobHash: "blob-1", UpdatedSeq: 2, EntryID: "entry-1", BodyOmitted: true},
		{Seq: 3, EntryKind: "tool", Body: []byte{0xde, 0xad}, UpdatedSeq: 4, EntryID: "entry-2"},
		{Seq: 5, EntryKind: "note", Body: nil, UpdatedSeq: 6},
	}
	deletes := []CommitDelete{
		{Seq: 7, UpdatedSeq: 8, EntryID: "del-1"},
		{Seq: 9, UpdatedSeq: 10},
	}
	return entries, deletes
}

func wantTranscriptEntryOne() []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, 1)
	b = wire.AppendStringField(b, 2, "message")
	b = wire.AppendTag(b, 3, wire.TypeBytes)
	b = wire.AppendVarint(b, 0)
	b = wire.AppendOptionalStringField(b, 4, "blob-1")
	b = wire.AppendUint64Field(b, 5, 2)
	b = wire.AppendOptionalStringField(b, 6, "entry-1")
	b = wire.AppendOptionalBoolField(b, 7, true)
	return b
}

func wantTranscriptEntryTwo() []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, 3)
	b = wire.AppendStringField(b, 2, "tool")
	b = wire.AppendOptionalBytesField(b, 3, []byte{0xde, 0xad})
	b = wire.AppendUint64Field(b, 5, 4)
	b = wire.AppendOptionalStringField(b, 6, "entry-2")
	return b
}

func wantTranscriptEntryThree() []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, 5)
	b = wire.AppendStringField(b, 2, "note")
	b = wire.AppendUint64Field(b, 5, 6)
	return b
}

func wantTranscriptDeleteOne() []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, 7)
	b = wire.AppendUint64Field(b, 2, 8)
	b = wire.AppendOptionalStringField(b, 3, "del-1")
	return b
}

func wantTranscriptDeleteTwo() []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, 9)
	b = wire.AppendUint64Field(b, 2, 10)
	return b
}

func wantTranscriptCommitRequest() []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, "agent-1")
	b = wire.AppendUint32Field(b, 2, 7)
	b = wire.AppendBytesField(b, 3, wantTranscriptEntryOne())
	b = wire.AppendBytesField(b, 3, wantTranscriptEntryTwo())
	b = wire.AppendBytesField(b, 3, wantTranscriptEntryThree())
	b = wire.AppendBytesField(b, 4, wantTranscriptDeleteOne())
	b = wire.AppendBytesField(b, 4, wantTranscriptDeleteTwo())
	b = wire.AppendStringField(b, 5, "sess-9")
	return b
}

func TestW2CommitTranscriptEntriesRPC(t *testing.T) {
	entries, deletes := transcriptCommitFixtures()
	wantReq := wantTranscriptCommitRequest()

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/CommitGrokBotTranscriptEntries" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			r1 := wire.AppendUint64Field(nil, 1, 11)
			r1 = wire.AppendUint64Field(r1, 2, 22)
			r2 := wire.AppendUint64Field(nil, 1, 33)
			r2 = wire.AppendUint64Field(r2, 2, 44)
			resp := wire.AppendUint32Field(nil, 1, 2)
			resp = wire.AppendUint32Field(resp, 2, 1)
			resp = wire.AppendBytesField(resp, 3, r1)
			resp = wire.AppendBytesField(resp, 3, r2)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		res, err := newTestClient(srv).CommitTranscriptEntries(context.Background(), "agent-1", "sess-9", 7, entries, deletes)
		if err != nil {
			t.Fatalf("CommitTranscriptEntries: %v", err)
		}
		if res.CommittedCount != 2 || res.DeletedCount != 1 {
			t.Fatalf("unexpected counts: %+v", res)
		}
		if len(res.Rejections) != 2 {
			t.Fatalf("unexpected rejections: %+v", res.Rejections)
		}
		if res.Rejections[0].Seq != 11 || res.Rejections[0].CurrentUpdatedSeq != 22 {
			t.Fatalf("unexpected rejection 0: %+v", res.Rejections[0])
		}
		if res.Rejections[1].Seq != 33 || res.Rejections[1].CurrentUpdatedSeq != 44 {
			t.Fatalf("unexpected rejection 1: %+v", res.Rejections[1])
		}
	})

	t.Run("absent_optional_response_fields", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/CommitGrokBotTranscriptEntries" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			_, _ = w.Write(wire.AppendUint32Field(nil, 1, 1))
		}))
		defer srv.Close()

		res, err := newTestClient(srv).CommitTranscriptEntries(context.Background(), "agent-1", "sess-9", 7, entries, deletes)
		if err != nil {
			t.Fatalf("CommitTranscriptEntries: %v", err)
		}
		if res.CommittedCount != 1 || res.DeletedCount != 0 || res.Rejections != nil {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("optional_body_present_empty_vs_absent", func(t *testing.T) {
		emptyBody := marshalGrokBotTranscriptEntry(CommitEntry{Seq: 1, EntryKind: "x", Body: []byte{}})
		wantEmpty := []byte{0x08, 0x01, 0x12, 0x01, 'x', 0x1a, 0x00}
		if !bytes.Equal(emptyBody, wantEmpty) {
			t.Fatalf("present-empty body = %x, want %x", emptyBody, wantEmpty)
		}
		absentBody := marshalGrokBotTranscriptEntry(CommitEntry{Seq: 1, EntryKind: "x"})
		wantAbsent := []byte{0x08, 0x01, 0x12, 0x01, 'x'}
		if !bytes.Equal(absentBody, wantAbsent) {
			t.Fatalf("absent body = %x, want %x", absentBody, wantAbsent)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := newTestClient(srv).CommitTranscriptEntries(context.Background(), "agent-1", "sess-9", 7, entries, deletes)
		assertRPCError(t, err, "CommitGrokBotTranscriptEntries")
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := newTestClient(srv).CommitTranscriptEntries(context.Background(), "agent-1", "sess-9", 7, entries, deletes)
		assertRPCError(t, err, "CommitGrokBotTranscriptEntries")
	})
}

func TestW2CommitTranscriptEntriesValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()
	entry := []CommitEntry{{Seq: 1, EntryKind: "message"}}

	if _, err := c.CommitTranscriptEntries(ctx, "", "sess", 1, entry, nil); err == nil {
		t.Fatal("expected missing agent error")
	}
	if _, err := c.CommitTranscriptEntries(ctx, "agent-1", "sess", 1, nil, nil); err == nil {
		t.Fatal("expected empty entries/deletes error")
	}
}
