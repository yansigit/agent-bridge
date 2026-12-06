package grokbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"agent-bridge/internal/connect"
	"agent-bridge/internal/wire"
)

func computerStrPtr(s string) *string { return &s }

func encodeQueuedComputerRequestForTest(id string, frame []byte, enqueuedAtMs int64) []byte {
	b := wire.AppendStringField(nil, 1, id)
	b = wire.AppendBytesField(b, 2, frame)
	b = wire.AppendInt64Field(b, 3, enqueuedAtMs)
	return b
}

func TestIssueComputerCredentialRPC(t *testing.T) {
	method := "IssueGrokBotUserComputerCredential"
	wantReq := wire.AppendStringField(nil, 1, "machine-1")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			resp := wire.AppendStringField(nil, 1, "cred-abc")
			resp = wire.AppendInt64Field(resp, 2, 1700000000123)
			resp = wire.AppendBoolField(resp, 3, true)
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		cred, err := newTestClient(srv).IssueComputerCredential(context.Background(), "machine-1")
		if err != nil {
			t.Fatalf("IssueComputerCredential: %v", err)
		}
		if cred.Credential != "cred-abc" || cred.ExpiresAtMs != 1700000000123 || !cred.ServerAuthoritative {
			t.Fatalf("unexpected credential: %+v", cred)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()
		_, err := newTestClient(srv).IssueComputerCredential(context.Background(), "machine-1")
		assertRPCError(t, err, method)
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()
		_, err := newTestClient(srv).IssueComputerCredential(context.Background(), "machine-1")
		assertRPCError(t, err, method)
	})
}

func TestPollComputerRequestsRPC(t *testing.T) {
	method := "PollGrokBotUserComputerRequests"
	wantReq := wire.AppendStringField(nil, 1, "machine-1")
	wantReq = wire.AppendStringField(wantReq, 2, "cred-xyz")
	wantReq = wire.AppendStringField(wantReq, 3, "ack-1")
	wantReq = wire.AppendStringField(wantReq, 3, "ack-2")
	wantReq = wire.AppendUint32Field(wantReq, 4, 5)

	t.Run("request_and_full_response", func(t *testing.T) {
		execFrame := wire.AppendStringField(nil, 1, "req-exec")
		execInner := wire.AppendStringField(nil, 1, `{"argv":["ls"]}`)
		execInner = wire.AppendOptionalStringField(execInner, 2, "approval-1")
		execInner = wire.AppendBoolField(execInner, 3, true)
		execInner = wire.AppendBoolField(execInner, 4, true)
		execFrame = wire.AppendBytesField(execFrame, 2, execInner)

		opFrame := wire.AppendStringField(nil, 1, "req-op")
		opInner := wire.AppendStringField(nil, 1, `{"op":"send"}`)
		opInner = wire.AppendOptionalStringField(opInner, 2, "")
		opInner = wire.AppendOptionalStringField(opInner, 3, "key-1")
		opFrame = wire.AppendBytesField(opFrame, 7, opInner)

		fullResp := wire.AppendBytesField(nil, 1, encodeQueuedComputerRequestForTest("q-1", execFrame, 1700000000001))
		fullResp = wire.AppendBytesField(fullResp, 1, encodeQueuedComputerRequestForTest("q-2", opFrame, 1700000000002))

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

		requests, err := newTestClient(srv).PollComputerRequests(context.Background(), "machine-1", "cred-xyz", []string{"ack-1", "ack-2"}, 5)
		if err != nil {
			t.Fatalf("PollComputerRequests: %v", err)
		}
		if len(requests) != 2 {
			t.Fatalf("expected 2 requests, got %d", len(requests))
		}
		q := requests[0]
		if q.ID != "q-1" || q.EnqueuedAtMs != 1700000000001 || q.Frame.RequestID != "req-exec" || q.Frame.Kind != ComputerKindExec {
			t.Fatalf("unexpected queued exec request: %+v", q)
		}
		if q.Frame.Exec == nil || q.Frame.Exec.ServerMessageJSON != `{"argv":["ls"]}` ||
			q.Frame.Exec.ApprovalID == nil || *q.Frame.Exec.ApprovalID != "approval-1" ||
			!q.Frame.Exec.AuthorizedByStanding || !q.Frame.Exec.AuthorizedByApproval {
			t.Fatalf("unexpected exec payload: %+v", q.Frame.Exec)
		}
		q2 := requests[1]
		if q2.ID != "q-2" || q2.Frame.Kind != ComputerKindMessagesOp || q2.Frame.MessagesOp == nil {
			t.Fatalf("unexpected queued messages_op request: %+v", q2)
		}
		if q2.Frame.MessagesOp.OpJSON != `{"op":"send"}` || q2.Frame.MessagesOp.ApprovalID == nil || *q2.Frame.MessagesOp.ApprovalID != "" ||
			q2.Frame.MessagesOp.SendKey == nil || *q2.Frame.MessagesOp.SendKey != "key-1" {
			t.Fatalf("unexpected messages_op payload: %+v", q2.Frame.MessagesOp)
		}
	})

	t.Run("absent_optional_fields", func(t *testing.T) {
		frame := wire.AppendStringField(nil, 1, "req-cancel")
		frame = wire.AppendOptionalBytesField(frame, 6, nil)
		resp := wire.AppendBytesField(nil, 1, encodeQueuedComputerRequestForTest("q-3", frame, 1))
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(resp)
		}))
		defer srv.Close()

		requests, err := newTestClient(srv).PollComputerRequests(context.Background(), "machine-1", "cred-xyz", nil, 0)
		if err != nil {
			t.Fatalf("PollComputerRequests: %v", err)
		}
		if len(requests) != 1 || requests[0].Frame.Kind != ComputerKindCancel || requests[0].Frame.Cancel == nil {
			t.Fatalf("unexpected cancel frame: %+v", requests)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()
		_, err := newTestClient(srv).PollComputerRequests(context.Background(), "machine-1", "cred-xyz", nil, 0)
		assertRPCError(t, err, method)
	})

	t.Run("truncated_nested_frame", func(t *testing.T) {
		// A complete queued-request envelope whose inner id string declares a
		// length that runs past the nested payload.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x03, 0x0a, 0x05, 0x61})
		}))
		defer srv.Close()
		_, err := newTestClient(srv).PollComputerRequests(context.Background(), "machine-1", "cred-xyz", nil, 0)
		assertRPCError(t, err, method)
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()
		_, err := newTestClient(srv).PollComputerRequests(context.Background(), "machine-1", "cred-xyz", nil, 0)
		assertRPCError(t, err, method)
	})
}

func TestSubmitComputerResponsesRPC(t *testing.T) {
	method := "SubmitGrokBotUserComputerResponses"

	fileInner := wire.AppendBytesField(nil, 1, []byte("abc"))
	fileInner = wire.AppendUint32Field(fileInner, 2, 3)
	fileInner = wire.AppendBoolField(fileInner, 3, true)
	fileFrame := wire.AppendStringField(nil, 1, "req-1")
	fileFrame = wire.AppendBytesField(fileFrame, 4, fileInner)

	clientInner := wire.AppendStringField(nil, 1, `{"message":"hi"}`)
	clientFrame := wire.AppendStringField(nil, 1, "req-2")
	clientFrame = wire.AppendBytesField(clientFrame, 2, clientInner)

	wantReq := wire.AppendStringField(nil, 1, "machine-1")
	wantReq = wire.AppendStringField(wantReq, 2, "cred-xyz")
	wantReq = wire.AppendBytesField(wantReq, 3, fileFrame)
	wantReq = wire.AppendBytesField(wantReq, 3, clientFrame)

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(wire.AppendUint32Field(nil, 1, 2))
		}))
		defer srv.Close()

		frames := []ComputerResponseFrame{
			{RequestID: "req-1", Kind: ComputerKindFile, File: &ComputerFile{Data: []byte("abc"), Seq: 3, Last: true}},
			{RequestID: "req-2", Kind: ComputerKindClient, Client: &ComputerClientMessage{MessageJSON: `{"message":"hi"}`}},
		}
		accepted, err := newTestClient(srv).SubmitComputerResponses(context.Background(), "machine-1", "cred-xyz", frames)
		if err != nil {
			t.Fatalf("SubmitComputerResponses: %v", err)
		}
		if accepted != 2 {
			t.Fatalf("unexpected accepted count: %d", accepted)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()
		_, err := newTestClient(srv).SubmitComputerResponses(context.Background(), "machine-1", "cred-xyz", nil)
		assertRPCError(t, err, method)
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()
		_, err := newTestClient(srv).SubmitComputerResponses(context.Background(), "machine-1", "cred-xyz", nil)
		assertRPCError(t, err, method)
	})
}

func TestCancelComputerRequestRPC(t *testing.T) {
	method := "CancelGrokBotUserComputerRequest"
	wantReq := wire.AppendStringField(nil, 1, "machine-1")
	wantReq = wire.AppendStringField(wantReq, 2, "req-9")

	t.Run("request_and_full_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(wire.AppendStringField(nil, 99, "future-field"))
		}))
		defer srv.Close()

		if err := newTestClient(srv).CancelComputerRequest(context.Background(), "machine-1", "req-9"); err != nil {
			t.Fatalf("CancelComputerRequest: %v", err)
		}
	})

	t.Run("truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()
		err := newTestClient(srv).CancelComputerRequest(context.Background(), "machine-1", "req-9")
		assertRPCError(t, err, method)
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()
		err := newTestClient(srv).CancelComputerRequest(context.Background(), "machine-1", "req-9")
		assertRPCError(t, err, method)
	})
}

func TestComputerRequestFrameEncodeArms(t *testing.T) {
	execInner := wire.AppendStringField(nil, 1, "json")
	execInner = wire.AppendOptionalStringField(execInner, 2, "appr")
	execInner = wire.AppendBoolField(execInner, 3, true)
	execInner = wire.AppendBoolField(execInner, 4, true)

	uploadInner := wire.AppendStringField(nil, 1, "a/b")
	uploadInner = wire.AppendOptionalStringField(uploadInner, 2, "appr")
	uploadInner = wire.AppendBytesField(uploadInner, 3, []byte("data"))
	uploadInner = wire.AppendBoolField(uploadInner, 4, true)
	uploadInner = wire.AppendBoolField(uploadInner, 5, true)

	downloadInner := wire.AppendStringField(nil, 1, "a/b")
	downloadInner = wire.AppendOptionalStringField(downloadInner, 2, "appr")
	downloadInner = wire.AppendBoolField(downloadInner, 3, true)
	downloadInner = wire.AppendBoolField(downloadInner, 4, true)

	retireInner := wire.AppendStringField(nil, 1, "appr-retire")

	opInner := wire.AppendStringField(nil, 1, "op-json")
	opInner = wire.AppendOptionalStringField(opInner, 2, "appr")
	opInner = wire.AppendOptionalStringField(opInner, 3, "key")

	cases := []struct {
		name  string
		frame ComputerRequestFrame
		want  []byte
	}{
		{
			name:  "exec",
			frame: ComputerRequestFrame{RequestID: "req", Kind: ComputerKindExec, Exec: &ComputerExec{ServerMessageJSON: "json", ApprovalID: computerStrPtr("appr"), AuthorizedByStanding: true, AuthorizedByApproval: true}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "req"), 2, execInner),
		},
		{
			name:  "upload",
			frame: ComputerRequestFrame{RequestID: "req", Kind: ComputerKindUpload, Upload: &ComputerUpload{Path: "a/b", ApprovalID: computerStrPtr("appr"), Data: []byte("data"), AuthorizedByStanding: true, AuthorizedByApproval: true}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "req"), 3, uploadInner),
		},
		{
			name:  "download",
			frame: ComputerRequestFrame{RequestID: "req", Kind: ComputerKindDownload, Download: &ComputerDownload{Path: "a/b", ApprovalID: computerStrPtr("appr"), AuthorizedByStanding: true, AuthorizedByApproval: true}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "req"), 4, downloadInner),
		},
		{
			name:  "retire_approval",
			frame: ComputerRequestFrame{RequestID: "req", Kind: ComputerKindRetireApproval, RetireApproval: &ComputerRetireApproval{ApprovalID: "appr-retire"}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "req"), 5, retireInner),
		},
		{
			name:  "cancel",
			frame: ComputerRequestFrame{RequestID: "req", Kind: ComputerKindCancel, Cancel: &ComputerCancel{}},
			want:  wire.AppendOptionalBytesField(wire.AppendStringField(nil, 1, "req"), 6, nil),
		},
		{
			name:  "messages_op",
			frame: ComputerRequestFrame{RequestID: "req", Kind: ComputerKindMessagesOp, MessagesOp: &ComputerMessagesOp{OpJSON: "op-json", ApprovalID: computerStrPtr("appr"), SendKey: computerStrPtr("key")}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "req"), 7, opInner),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := marshalGrokBotUserComputerRequestFrame(tc.frame)
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("unexpected bytes: got %x want %x", got, tc.want)
			}
		})
	}
}

func TestComputerRequestFrameDecodeArms(t *testing.T) {
	execInner := wire.AppendStringField(nil, 1, "json")
	execInner = wire.AppendOptionalStringField(execInner, 2, "")
	execInner = wire.AppendBoolField(execInner, 3, true)

	uploadInner := wire.AppendStringField(nil, 1, "p")
	uploadInner = wire.AppendBytesField(uploadInner, 3, []byte{1, 2, 3})
	uploadInner = wire.AppendBoolField(uploadInner, 5, true)

	downloadInner := wire.AppendStringField(nil, 1, "p")
	downloadInner = wire.AppendBoolField(downloadInner, 3, true)

	retireInner := wire.AppendStringField(nil, 1, "a")
	opInner := wire.AppendStringField(nil, 1, "o")
	opInner = wire.AppendOptionalStringField(opInner, 3, "k")

	cases := []struct {
		name string
		kind string
		body []byte
	}{
		{"exec", ComputerKindExec, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 2, execInner)},
		{"upload", ComputerKindUpload, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 3, uploadInner)},
		{"download", ComputerKindDownload, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 4, downloadInner)},
		{"retire_approval", ComputerKindRetireApproval, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 5, retireInner)},
		{"cancel", ComputerKindCancel, wire.AppendOptionalBytesField(wire.AppendStringField(nil, 1, "rid"), 6, nil)},
		{"messages_op", ComputerKindMessagesOp, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 7, opInner)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame, err := unmarshalGrokBotUserComputerRequestFrame(tc.body)
			if err != nil {
				t.Fatalf("unmarshal request frame: %v", err)
			}
			if frame.RequestID != "rid" || frame.Kind != tc.kind {
				t.Fatalf("unexpected frame: %+v", frame)
			}
		})
	}

	// Spot-check optional string preservation (empty pointer is still present).
	execFrame, err := unmarshalGrokBotUserComputerRequestFrame(cases[0].body)
	if err != nil {
		t.Fatalf("unmarshal exec frame: %v", err)
	}
	if execFrame.Exec == nil || execFrame.Exec.ApprovalID == nil || *execFrame.Exec.ApprovalID != "" || !execFrame.Exec.AuthorizedByStanding {
		t.Fatalf("unexpected exec payload: %+v", execFrame.Exec)
	}
	uploadFrame, _ := unmarshalGrokBotUserComputerRequestFrame(cases[1].body)
	if uploadFrame.Upload == nil || !bytes.Equal(uploadFrame.Upload.Data, []byte{1, 2, 3}) || !uploadFrame.Upload.AuthorizedByApproval || uploadFrame.Upload.ApprovalID != nil {
		t.Fatalf("unexpected upload payload: %+v", uploadFrame.Upload)
	}
}

func TestComputerResponseFrameEncodeArms(t *testing.T) {
	controlInner := wire.AppendStringField(nil, 1, "ctl")
	controlInner = wire.AppendOptionalStringField(controlInner, 2, "cwd")

	fileInner := wire.AppendBytesField(nil, 1, []byte("payload"))
	fileInner = wire.AppendUint32Field(fileInner, 2, 7)
	fileInner = wire.AppendBoolField(fileInner, 3, true)

	consentInner := wire.AppendUint32Field(nil, 1, ComputerConsentAsk)
	consentInner = wire.AppendOptionalStringField(consentInner, 2, "why")

	cases := []struct {
		name  string
		frame ComputerResponseFrame
		want  []byte
	}{
		{
			name:  "client",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindClient, Client: &ComputerClientMessage{MessageJSON: "m"}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 2, wire.AppendStringField(nil, 1, "m")),
		},
		{
			name:  "control",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindControl, Control: &ComputerControlMessage{MessageJSON: "ctl", CwdState: computerStrPtr("cwd")}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 3, controlInner),
		},
		{
			name:  "file",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindFile, File: &ComputerFile{Data: []byte("payload"), Seq: 7, Last: true}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 4, fileInner),
		},
		{
			name:  "file_error",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindFileError, FileError: &ComputerFileError{Error: "bad"}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 5, wire.AppendStringField(nil, 1, "bad")),
		},
		{
			name:  "messages_result",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindMessagesResult, MessagesResult: &ComputerMessagesResult{ResultJSON: "r"}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 6, wire.AppendStringField(nil, 1, "r")),
		},
		{
			name:  "messages_error",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindMessagesError, MessagesError: &ComputerMessagesError{Error: "e"}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 7, wire.AppendStringField(nil, 1, "e")),
		},
		{
			name:  "messages_consent_result",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindMessagesConsentResult, MessagesConsentResult: &ComputerMessagesConsentResult{Verdict: ComputerConsentAsk, Reason: computerStrPtr("why")}},
			want:  wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 8, consentInner),
		},
		{
			name:  "messages_accepted",
			frame: ComputerResponseFrame{RequestID: "rid", Kind: ComputerKindMessagesAccepted, MessagesAccepted: &ComputerMessagesAccepted{}},
			want:  wire.AppendOptionalBytesField(wire.AppendStringField(nil, 1, "rid"), 9, nil),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := marshalGrokBotUserComputerResponseFrame(tc.frame)
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("unexpected bytes: got %x want %x", got, tc.want)
			}
		})
	}
}

func TestComputerResponseFrameDecodeArms(t *testing.T) {
	controlInner := wire.AppendStringField(nil, 1, "ctl")
	controlInner = wire.AppendOptionalStringField(controlInner, 2, "cwd")

	fileInner := wire.AppendBytesField(nil, 1, []byte("payload"))
	fileInner = wire.AppendUint32Field(fileInner, 2, 7)
	fileInner = wire.AppendBoolField(fileInner, 3, true)

	consentInner := wire.AppendUint32Field(nil, 1, ComputerConsentRefused)
	consentInner = wire.AppendOptionalStringField(consentInner, 2, "")

	cases := []struct {
		name string
		kind string
		body []byte
	}{
		{"client", ComputerKindClient, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 2, wire.AppendStringField(nil, 1, "m"))},
		{"control", ComputerKindControl, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 3, controlInner)},
		{"file", ComputerKindFile, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 4, fileInner)},
		{"file_error", ComputerKindFileError, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 5, wire.AppendStringField(nil, 1, "bad"))},
		{"messages_result", ComputerKindMessagesResult, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 6, wire.AppendStringField(nil, 1, "r"))},
		{"messages_error", ComputerKindMessagesError, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 7, wire.AppendStringField(nil, 1, "e"))},
		{"messages_consent_result", ComputerKindMessagesConsentResult, wire.AppendBytesField(wire.AppendStringField(nil, 1, "rid"), 8, consentInner)},
		{"messages_accepted", ComputerKindMessagesAccepted, wire.AppendOptionalBytesField(wire.AppendStringField(nil, 1, "rid"), 9, nil)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame, err := unmarshalGrokBotUserComputerResponseFrame(tc.body)
			if err != nil {
				t.Fatalf("unmarshal response frame: %v", err)
			}
			if frame.RequestID != "rid" || frame.Kind != tc.kind {
				t.Fatalf("unexpected frame: %+v", frame)
			}
		})
	}

	controlFrame, _ := unmarshalGrokBotUserComputerResponseFrame(cases[1].body)
	if controlFrame.Control == nil || controlFrame.Control.CwdState == nil || *controlFrame.Control.CwdState != "cwd" {
		t.Fatalf("unexpected control payload: %+v", controlFrame.Control)
	}
	fileFrame, _ := unmarshalGrokBotUserComputerResponseFrame(cases[2].body)
	if fileFrame.File == nil || !bytes.Equal(fileFrame.File.Data, []byte("payload")) || fileFrame.File.Seq != 7 || !fileFrame.File.Last {
		t.Fatalf("unexpected file payload: %+v", fileFrame.File)
	}
	consentFrame, _ := unmarshalGrokBotUserComputerResponseFrame(cases[6].body)
	if consentFrame.MessagesConsentResult == nil || consentFrame.MessagesConsentResult.Verdict != ComputerConsentRefused ||
		consentFrame.MessagesConsentResult.Reason == nil || *consentFrame.MessagesConsentResult.Reason != "" {
		t.Fatalf("unexpected consent payload: %+v", consentFrame.MessagesConsentResult)
	}
}

func TestComputerRPCValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()
	cases := []struct {
		name string
		call func() error
	}{
		{"credential missing machine", func() error {
			_, err := c.IssueComputerCredential(ctx, "")
			return err
		}},
		{"poll missing machine", func() error {
			_, err := c.PollComputerRequests(ctx, "", "cred", nil, 0)
			return err
		}},
		{"poll missing credential", func() error {
			_, err := c.PollComputerRequests(ctx, "machine", "", nil, 0)
			return err
		}},
		{"submit missing machine", func() error {
			_, err := c.SubmitComputerResponses(ctx, "", "cred", nil)
			return err
		}},
		{"submit missing credential", func() error {
			_, err := c.SubmitComputerResponses(ctx, "machine", "", nil)
			return err
		}},
		{"cancel missing machine", func() error {
			return c.CancelComputerRequest(ctx, "", "req")
		}},
		{"cancel missing request", func() error {
			return c.CancelComputerRequest(ctx, "machine", "")
		}},
		{"open missing machine", func() error {
			return c.OpenComputerRequest(ctx, "", NewCancelFrame("req"), "", nil)
		}},
		{"open missing request", func() error {
			return c.OpenComputerRequest(ctx, "machine", ComputerRequestFrame{}, "", nil)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatalf("expected validation error")
			}
			var re *connect.RPCError
			if errors.As(err, &re) {
				t.Fatalf("validation error must not be an RPCError: %v", err)
			}
		})
	}
}

func TestComputerRequestFrameConstructors(t *testing.T) {
	execInner := wire.AppendStringField(nil, 1, `{"argv":["ls"]}`)
	execFrame := wire.AppendStringField(nil, 1, "req-1")
	execFrame = wire.AppendBytesField(execFrame, 2, execInner)

	downloadInner := wire.AppendStringField(nil, 1, "/tmp/a")
	downloadFrame := wire.AppendStringField(nil, 1, "req-2")
	downloadFrame = wire.AppendBytesField(downloadFrame, 4, downloadInner)

	cancelFrame := wire.AppendOptionalBytesField(wire.AppendStringField(nil, 1, "req-3"), 6, nil)

	cases := []struct {
		name  string
		frame ComputerRequestFrame
		want  []byte
	}{
		{"exec", NewExecFrame("req-1", `{"argv":["ls"]}`), execFrame},
		{"download", NewDownloadFrame("req-2", "/tmp/a"), downloadFrame},
		{"cancel", NewCancelFrame("req-3"), cancelFrame},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := marshalGrokBotUserComputerRequestFrame(tc.frame)
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("unexpected bytes: got %x want %x", got, tc.want)
			}
			switch tc.name {
			case "exec":
				if tc.frame.Exec == nil || tc.frame.Exec.AuthorizedByStanding || tc.frame.Exec.AuthorizedByApproval || tc.frame.Exec.ApprovalID != nil {
					t.Fatalf("exec authorization flags must stay unset: %+v", tc.frame.Exec)
				}
			case "download":
				if tc.frame.Download == nil || tc.frame.Download.AuthorizedByStanding || tc.frame.Download.AuthorizedByApproval || tc.frame.Download.ApprovalID != nil {
					t.Fatalf("download authorization flags must stay unset: %+v", tc.frame.Download)
				}
			}
		})
	}
}

func TestOpenComputerRequestRPC(t *testing.T) {
	method := "OpenGrokBotUserComputerRequest"
	requestFrame := NewExecFrame("req-1", `{"argv":["ls"]}`)

	execInner := wire.AppendStringField(nil, 1, `{"argv":["ls"]}`)
	requestFrameBytes := wire.AppendStringField(nil, 1, "req-1")
	requestFrameBytes = wire.AppendBytesField(requestFrameBytes, 2, execInner)
	wantReq := wire.AppendStringField(nil, 1, "machine-1")
	wantReq = wire.AppendBytesField(wantReq, 2, requestFrameBytes)
	wantReq = wire.AppendStringField(wantReq, 3, "idem-1")

	t.Run("request_and_streaming_frames", func(t *testing.T) {
		fileInner := wire.AppendBytesField(nil, 1, []byte("hello"))
		fileInner = wire.AppendUint32Field(fileInner, 2, 2)
		fileInner = wire.AppendBoolField(fileInner, 3, true)
		fileFrame := wire.AppendStringField(nil, 1, "req-1")
		fileFrame = wire.AppendBytesField(fileFrame, 4, fileInner)

		controlInner := wire.AppendStringField(nil, 1, "ctl")
		controlFrame := wire.AppendStringField(nil, 1, "req-1")
		controlFrame = wire.AppendBytesField(controlFrame, 3, controlInner)

		consentInner := wire.AppendUint32Field(nil, 1, ComputerConsentAsk)
		consentInner = wire.AppendOptionalStringField(consentInner, 2, "why")
		consentFrame := wire.AppendStringField(nil, 1, "req-1")
		consentFrame = wire.AppendBytesField(consentFrame, 8, consentInner)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			var dec connect.FrameDecoder
			frames := dec.Feed(body)
			if len(frames) != 1 {
				t.Fatalf("expected 1 request frame, got %d", len(frames))
			}
			if !bytes.Equal(frames[0].Payload, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", frames[0].Payload, wantReq)
			}
			w.WriteHeader(http.StatusOK)
			for _, payload := range [][]byte{fileFrame, controlFrame, consentFrame} {
				_, _ = w.Write(connect.EncodeFrame(payload, 0))
			}
			_, _ = w.Write(connect.EncodeFrame([]byte(`{}`), connect.FlagTrailer))
		}))
		defer srv.Close()

		var got []ComputerResponseFrame
		err := newTestClient(srv).OpenComputerRequest(context.Background(), "machine-1", requestFrame, "idem-1", func(f ComputerResponseFrame) error {
			got = append(got, f)
			return nil
		})
		if err != nil {
			t.Fatalf("OpenComputerRequest: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("expected 3 frames, got %d", len(got))
		}
		if got[0].Kind != ComputerKindFile || got[0].File == nil || !bytes.Equal(got[0].File.Data, []byte("hello")) || got[0].File.Seq != 2 || !got[0].File.Last {
			t.Fatalf("unexpected file frame: %+v", got[0])
		}
		if got[1].Kind != ComputerKindControl || got[1].Control == nil || got[1].Control.MessageJSON != "ctl" || got[1].Control.CwdState != nil {
			t.Fatalf("unexpected control frame (optional cwd should be absent): %+v", got[1])
		}
		if got[2].Kind != ComputerKindMessagesConsentResult || got[2].MessagesConsentResult == nil ||
			got[2].MessagesConsentResult.Verdict != ComputerConsentAsk ||
			got[2].MessagesConsentResult.Reason == nil || *got[2].MessagesConsentResult.Reason != "why" {
			t.Fatalf("unexpected consent frame: %+v", got[2])
		}
	})

	t.Run("generates_idempotency_key_when_absent", func(t *testing.T) {
		var gotKey string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			var dec connect.FrameDecoder
			frames := dec.Feed(body)
			if len(frames) != 1 {
				t.Fatalf("expected 1 request frame, got %d", len(frames))
			}
			_ = wire.Decode(frames[0].Payload, func(f wire.Field) error {
				if f.Num == 3 {
					gotKey = string(f.Bytes)
				}
				return nil
			})
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(connect.EncodeFrame([]byte(`{}`), connect.FlagTrailer))
		}))
		defer srv.Close()

		err := newTestClient(srv).OpenComputerRequest(context.Background(), "machine-1", requestFrame, "", nil)
		if err != nil {
			t.Fatalf("OpenComputerRequest: %v", err)
		}
		if gotKey == "" || len(gotKey) != 36 {
			t.Fatalf("expected generated UUID idempotency key, got %q", gotKey)
		}
	})

	t.Run("truncated_frame_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(connect.EncodeFrame([]byte{0x0a, 0x05, 0x61}, 0))
		}))
		defer srv.Close()
		err := newTestClient(srv).OpenComputerRequest(context.Background(), "machine-1", requestFrame, "idem-1", nil)
		assertRPCError(t, err, method)
	})

	t.Run("http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()
		err := newTestClient(srv).OpenComputerRequest(context.Background(), "machine-1", requestFrame, "idem-1", nil)
		assertRPCError(t, err, method)
	})

	t.Run("trailer_error_frame", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(connect.EncodeFrame(nil, 0))
			_, _ = w.Write(connect.EncodeFrame([]byte(`{"error":{"code":"failed_precondition","message":"nope"}}`), connect.FlagTrailer))
		}))
		defer srv.Close()
		err := newTestClient(srv).OpenComputerRequest(context.Background(), "machine-1", requestFrame, "idem-1", nil)
		var se *connect.StreamError
		if !errors.As(err, &se) {
			t.Fatalf("expected *connect.StreamError, got %T: %v", err, err)
		}
		if se.RPC != ServiceGrokBot+"/"+method || se.Code != "failed_precondition" || se.Message != "nope" {
			t.Fatalf("unexpected stream error: %+v", se)
		}
	})
}
