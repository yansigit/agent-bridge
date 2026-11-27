package grokbot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gbot-go/internal/auth"
	"gbot-go/internal/connect"
	"gbot-go/internal/wire"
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
