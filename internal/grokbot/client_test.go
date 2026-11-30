package grokbot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func encodeAgent(id, agentID, name, harness string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, id)
	b = wire.AppendStringField(b, 3, name)
	b = wire.AppendStringField(b, 12, agentID)
	b = wire.AppendStringField(b, 13, harness)
	b = wire.AppendUint64Field(b, 19, AgentKindAgent)
	return b
}

func TestListAgentsAndResolve(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/ListGrokBotAgents" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var resp []byte
		resp = wire.AppendBytesField(resp, 1, encodeAgent("row-1", "uuid-1", "researcher", "box"))
		resp = wire.AppendBytesField(resp, 1, encodeAgent("row-2", "uuid-2", "planner", "temporal"))
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	client := NewClient(rpc)

	agents, err := client.ListAgents(context.Background(), false)
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	if len(agents) != 2 || agents[0].Name != "researcher" || agents[1].Harness != "temporal" {
		t.Fatalf("unexpected agents: %+v", agents)
	}

	got, err := client.ResolveAgent(context.Background(), "PLANNER")
	if err != nil || got.AgentID != "uuid-2" {
		t.Fatalf("ResolveAgent failed: got=%+v err=%v", got, err)
	}
}

func TestSendMessageAndRefusal(t *testing.T) {
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/"+ServiceGrokBot+"/SendGrokBotUserMessage" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var gotAgent, gotMsgID, gotText, gotSess string
		var gotSource uint64
		if err := wire.Decode(body, func(f wire.Field) error {
			switch f.Num {
			case 1:
				gotAgent = string(f.Bytes)
			case 2:
				gotMsgID = string(f.Bytes)
			case 3:
				gotText = string(f.Bytes)
			case 13:
				gotSource = f.Varint
			case 15:
				gotSess = string(f.Bytes)
			}
			return nil
		}); err != nil {
			t.Fatalf("decode req: %v", err)
		}
		if gotAgent != "uuid-1" || gotText != "hello" || gotMsgID == "" || gotSource != ClientSurfaceDesktop || gotSess != "sess-main" {
			t.Fatalf("unexpected send req: agent=%q msg=%q text=%q src=%d sess=%q", gotAgent, gotMsgID, gotText, gotSource, gotSess)
		}

		var resp []byte
		if mode == "refuse" {
			refusal := wire.AppendStringField(nil, 1, "BUSY")
			refusal = wire.AppendStringField(refusal, 2, "agent is busy")
			resp = wire.AppendUint64Field(resp, 4, DeliveryRefused)
			resp = wire.AppendBytesField(resp, 5, refusal)
		} else {
			resp = wire.AppendBoolField(resp, 1, true)
			resp = wire.AppendUint64Field(resp, 4, DeliveryAcceptedBox)
		}
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	client := NewClient(rpc)

	receipt, err := client.SendMessage(context.Background(), "uuid-1", "sess-main", "hello", "msg-123")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if receipt.MessageID != "msg-123" || !receipt.Dispatched || receipt.Delivery != "ACCEPTED_BOX" {
		t.Fatalf("unexpected receipt: %+v", receipt)
	}

	mode = "refuse"
	_, err = client.SendMessage(context.Background(), "uuid-1", "sess-main", "hello", "msg-124")
	var refErr *RefusalError
	if !errors.As(err, &refErr) || refErr.FailureCode != "BUSY" {
		t.Fatalf("expected RefusalError[BUSY], got %v", err)
	}
}

func TestListTranscriptEntriesAndPresignBlob(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			e1 := wire.AppendUint64Field(nil, 1, 2)
			e1 = wire.AppendStringField(e1, 2, "send-message")
			e1 = wire.AppendBytesField(e1, 3, []byte(`{"kind":"send-message","message":{"type":"text","content":"pong"},"timestampMs":1700000002000}`))
			e1 = wire.AppendStringField(e1, 6, "t2s0")

			e2 := wire.AppendUint64Field(nil, 1, 1)
			e2 = wire.AppendStringField(e2, 2, "message")
			e2 = wire.AppendStringField(e2, 4, "blobs/u1")
			e2 = wire.AppendStringField(e2, 6, "t2u")
			e2 = wire.AppendBoolField(e2, 7, true)

			resp := wire.AppendBytesField(nil, 1, e1)
			resp = wire.AppendBytesField(resp, 1, e2)
			resp = wire.AppendUint32Field(resp, 2, 1)
			_, _ = w.Write(resp)
		case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
			inst := wire.AppendStringField(nil, 1, "blobs/u1")
			inst = wire.AppendStringField(inst, 2, srv.URL+"/blob/u1")
			resp := wire.AppendBytesField(nil, 1, inst)
			_, _ = w.Write(resp)
		case "/blob/u1":
			_, _ = w.Write([]byte(`{"kind":"message","role":"user","content":"ping","timestampMs":1700000001500}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	client := NewClient(rpc)

	page, err := client.ListTranscriptEntries(context.Background(), "uuid-1", "", 20, nil)
	if err != nil {
		t.Fatalf("ListTranscriptEntries: %v", err)
	}
	if len(page.Entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(page.Entries))
	}
	// Sorted ascending by seq.
	p0 := ExtractPublicEntry(page.Entries[0])
	p1 := ExtractPublicEntry(page.Entries[1])
	if p0.Role != "user" || p0.Text != "ping" {
		t.Fatalf("entry 0 mismatch: %+v", p0)
	}
	if p1.Role != "assistant" || p1.Text != "pong" {
		t.Fatalf("entry 1 mismatch: %+v", p1)
	}
	if !strings.Contains(p0.EntryID, "t2u") {
		t.Fatalf("unexpected entry id: %+v", p0)
	}
}

func encodeTranscriptEntry(seq uint64, kind string, body []byte, blobHash, entryID string, omitted bool) []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, seq)
	b = wire.AppendStringField(b, 2, kind)
	if len(body) > 0 {
		b = wire.AppendBytesField(b, 3, body)
	}
	if blobHash != "" {
		b = wire.AppendStringField(b, 4, blobHash)
	}
	if entryID != "" {
		b = wire.AppendStringField(b, 6, entryID)
	}
	if omitted {
		b = wire.AppendBoolField(b, 7, true)
	}
	return b
}

func TestOmittedBodyEndToEndAndDeduplication(t *testing.T) {
	var presignReqPaths []string
	var presignCalls int
	blobGets := make(map[string]int)

	// Separate blob host server so we also verify presigned URLs work across hosts
	// and do not receive Cursor Authorization headers.
	blobSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotAuth := r.Header.Get("Authorization"); gotAuth != "" {
			t.Fatalf("presigned blob GET leaked Authorization header: %q", gotAuth)
		}
		blobGets[r.URL.Path]++
		switch r.URL.Path {
		case "/s3/blob-a":
			_, _ = w.Write([]byte(`{"role":"user","content":[{"type":"text","text":"part 1"},{"type":"text","text":"part 2"}],"timestampMs":1700000010000}`))
		case "/s3/blob-b":
			_, _ = w.Write([]byte(`plain text omitted body`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer blobSrv.Close()

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + ServiceGrokBot + "/ListGrokBotTranscriptEntries":
			e1 := encodeTranscriptEntry(10, "message", nil, "blobs/a.json", "e10", true)
			e2 := encodeTranscriptEntry(11, "send-message", []byte(`{"message":{"type":"text","content":"inline reply"},"timestampMs":1700000011000}`), "", "e11", false)
			e3 := encodeTranscriptEntry(12, "message", nil, "blobs/a.json", "e12", true) // duplicate blob_hash
			e4 := encodeTranscriptEntry(13, "send-message", nil, "blobs/b.txt", "e13", true)
			resp := wire.AppendBytesField(nil, 1, e4) // intentionally out of order
			resp = wire.AppendBytesField(resp, 1, e2)
			resp = wire.AppendBytesField(resp, 1, e1)
			resp = wire.AppendBytesField(resp, 1, e3)
			resp = wire.AppendUint32Field(resp, 2, 3)
			_, _ = w.Write(resp)
		case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
			presignCalls++
			body, _ := io.ReadAll(r.Body)
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					presignReqPaths = append(presignReqPaths, string(f.Bytes))
				}
				return nil
			})
			i1 := wire.AppendStringField(nil, 1, "blobs/a.json")
			i1 = wire.AppendStringField(i1, 2, blobSrv.URL+"/s3/blob-a?sig=1")
			i1 = wire.AppendInt64Field(i1, 3, 1700009999000)

			i2 := wire.AppendStringField(nil, 1, "blobs/b.txt")
			i2 = wire.AppendStringField(i2, 2, blobSrv.URL+"/s3/blob-b?sig=2")

			resp := wire.AppendBytesField(nil, 1, i1)
			resp = wire.AppendBytesField(resp, 1, i2)
			_, _ = w.Write(resp)
		default:
			t.Fatalf("unexpected API path: %s", r.URL.Path)
		}
	}))
	defer apiSrv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = apiSrv.URL
	rpc.HTTP = apiSrv.Client()
	client := NewClient(rpc)

	page, err := client.ListTranscriptEntries(context.Background(), "agent-1", "sess-main", 40, nil)
	if err != nil {
		t.Fatalf("ListTranscriptEntries: %v", err)
	}
	if page.Generation != 3 {
		t.Fatalf("generation = %d, want 3", page.Generation)
	}
	if presignCalls != 1 {
		t.Fatalf("presignCalls = %d, want 1", presignCalls)
	}
	if len(presignReqPaths) != 2 || presignReqPaths[0] != "blobs/b.txt" || presignReqPaths[1] != "blobs/a.json" {
		t.Fatalf("presignReqPaths = %v, want deduplicated [blobs/b.txt blobs/a.json]", presignReqPaths)
	}
	if blobGets["/s3/blob-a"] != 1 || blobGets["/s3/blob-b"] != 1 {
		t.Fatalf("unexpected blobGets counts: %+v", blobGets)
	}
	if len(page.Entries) != 4 {
		t.Fatalf("len(entries) = %d, want 4", len(page.Entries))
	}
	for i, e := range page.Entries {
		if e.BodyOmitted {
			t.Fatalf("entry %d still has BodyOmitted=true", i)
		}
	}

	p0 := ExtractPublicEntry(page.Entries[0])
	if p0.Seq != 10 || p0.Role != "user" || p0.Text != "part 1\npart 2" || p0.TsMs != 1700000010000 {
		t.Fatalf("p0 mismatch: %+v", p0)
	}
	p1 := ExtractPublicEntry(page.Entries[1])
	if p1.Seq != 11 || p1.Role != "assistant" || p1.Text != "inline reply" {
		t.Fatalf("p1 mismatch: %+v", p1)
	}
	p2 := ExtractPublicEntry(page.Entries[2])
	if p2.Seq != 12 || p2.Text != "part 1\npart 2" {
		t.Fatalf("p2 mismatch (shared blob): %+v", p2)
	}
	p3 := ExtractPublicEntry(page.Entries[3])
	if p3.Seq != 13 || p3.Role != "assistant" || p3.Text != "plain text omitted body" {
		t.Fatalf("p3 mismatch (plain text blob): %+v", p3)
	}
}

func TestOmittedBodyErrorsExposed(t *testing.T) {
	t.Run("presign RPC failure returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/ListGrokBotTranscriptEntries":
				e1 := encodeTranscriptEntry(1, "message", nil, "blobs/u1", "e1", true)
				_, _ = w.Write(wire.AppendBytesField(nil, 1, e1))
			case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"internal","message":"presign failed"}`))
			}
		}))
		defer srv.Close()

		st, _ := auth.NewStatic("tok")
		rpc := connect.NewClient(st)
		rpc.BaseURL = srv.URL
		rpc.HTTP = srv.Client()
		client := NewClient(rpc)

		_, err := client.ListTranscriptEntries(context.Background(), "a1", "", 20, nil)
		if err == nil || !strings.Contains(err.Error(), "PresignSandBoxStoreReads") {
			t.Fatalf("expected presign error, got %v", err)
		}
	})

	t.Run("partial blob download failure returns error and hydrates healthy blobs", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/ListGrokBotTranscriptEntries":
				e1 := encodeTranscriptEntry(1, "message", nil, "blobs/ok", "e1", true)
				e2 := encodeTranscriptEntry(2, "send-message", nil, "blobs/missing", "e2", true)
				e3 := encodeTranscriptEntry(3, "send-message", nil, "blobs/emptyurl", "e3", true)
				resp := wire.AppendBytesField(nil, 1, e1)
				resp = wire.AppendBytesField(resp, 1, e2)
				resp = wire.AppendBytesField(resp, 1, e3)
				_, _ = w.Write(resp)
			case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
				i1 := wire.AppendStringField(nil, 1, "blobs/ok")
				i1 = wire.AppendStringField(i1, 2, srv.URL+"/blob/ok")
				i2 := wire.AppendStringField(nil, 1, "blobs/missing")
				i2 = wire.AppendStringField(i2, 2, srv.URL+"/blob/missing")
				i3 := wire.AppendStringField(nil, 1, "blobs/emptyurl")
				resp := wire.AppendBytesField(nil, 1, i1)
				resp = wire.AppendBytesField(resp, 1, i2)
				resp = wire.AppendBytesField(resp, 1, i3)
				_, _ = w.Write(resp)
			case "/blob/ok":
				_, _ = w.Write([]byte(`{"role":"user","content":"recovered"}`))
			case "/blob/missing":
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		st, _ := auth.NewStatic("tok")
		rpc := connect.NewClient(st)
		rpc.BaseURL = srv.URL
		rpc.HTTP = srv.Client()
		client := NewClient(rpc)

		page, err := client.ListTranscriptEntries(context.Background(), "a1", "", 20, nil)
		if err == nil {
			t.Fatalf("expected error for failed blob download and empty URL")
		}
		if !strings.Contains(err.Error(), "HTTP 404") || !strings.Contains(err.Error(), "empty URL") {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(page.Entries) != 3 {
			t.Fatalf("len(entries) = %d, want 3", len(page.Entries))
		}
		if page.Entries[0].BodyOmitted || ExtractPublicEntry(page.Entries[0]).Text != "recovered" {
			t.Fatalf("healthy blob was not hydrated: %+v", page.Entries[0])
		}
		if !page.Entries[1].BodyOmitted {
			t.Fatalf("failed blob should remain BodyOmitted=true")
		}
	})

	t.Run("missing presign instruction for requested blob returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/" + ServiceGrokBot + "/ListGrokBotTranscriptEntries":
				e1 := encodeTranscriptEntry(1, "message", nil, "blobs/unreturned", "e1", true)
				_, _ = w.Write(wire.AppendBytesField(nil, 1, e1))
			case "/" + ServiceGrokBot + "/PresignSandBoxStoreReads":
				_, _ = w.Write(nil)
			}
		}))
		defer srv.Close()

		st, _ := auth.NewStatic("tok")
		rpc := connect.NewClient(st)
		rpc.BaseURL = srv.URL
		rpc.HTTP = srv.Client()
		client := NewClient(rpc)

		_, err := client.ListTranscriptEntries(context.Background(), "a1", "", 20, nil)
		if err == nil || !strings.Contains(err.Error(), "missing read instruction") {
			t.Fatalf("expected missing read instruction error, got %v", err)
		}
	})
}

func TestFetchTranscriptSincePagination(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+ServiceGrokBot+"/ListGrokBotTranscriptEntries" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		calls++
		body, _ := io.ReadAll(r.Body)
		var beforeSeq *uint64
		_ = wire.Decode(body, func(f wire.Field) error {
			if f.Num == 3 {
				v := f.Varint
				beforeSeq = &v
			}
			return nil
		})

		var resp []byte
		switch {
		case beforeSeq == nil:
			// Tail page: seq 5, 6
			resp = wire.AppendBytesField(resp, 1, encodeTranscriptEntry(5, "message", []byte(`{"text":"m5"}`), "", "e5", false))
			resp = wire.AppendBytesField(resp, 1, encodeTranscriptEntry(6, "send-message", []byte(`{"text":"m6"}`), "", "e6", false))
		case *beforeSeq == 5:
			// Earlier page: seq 3, 4
			resp = wire.AppendBytesField(resp, 1, encodeTranscriptEntry(3, "message", []byte(`{"text":"m3"}`), "", "e3", false))
			resp = wire.AppendBytesField(resp, 1, encodeTranscriptEntry(4, "send-message", []byte(`{"text":"m4"}`), "", "e4", false))
		default:
			t.Fatalf("unexpected beforeSeq=%d", *beforeSeq)
		}
		resp = wire.AppendUint32Field(resp, 2, 1)
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("tok")
	rpc := connect.NewClient(st)
	rpc.BaseURL = srv.URL
	rpc.HTTP = srv.Client()
	client := NewClient(rpc)

	// Cursor was at seq=2 (gen=1), pageSize=2 -> should page back once to get 3,4,5,6.
	page, err := client.FetchTranscriptSince(context.Background(), "a1", "s1", 1, 2, 2, 10)
	if err != nil {
		t.Fatalf("FetchTranscriptSince: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if len(page.Entries) != 4 {
		t.Fatalf("len(entries) = %d, want 4", len(page.Entries))
	}
	for i, wantSeq := range []uint64{3, 4, 5, 6} {
		if page.Entries[i].Seq != wantSeq {
			t.Fatalf("entry[%d].Seq = %d, want %d", i, page.Entries[i].Seq, wantSeq)
		}
	}
}
