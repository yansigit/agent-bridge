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

func assertAckEqual(t *testing.T, got, want AckResult) {
	t.Helper()
	if got.Accepted != want.Accepted {
		t.Fatalf("accepted: got %t want %t", got.Accepted, want.Accepted)
	}
	if (got.Refusal == nil) != (want.Refusal == nil) {
		t.Fatalf("refusal presence: got %+v want %+v", got.Refusal, want.Refusal)
	}
	if got.Refusal != nil && *got.Refusal != *want.Refusal {
		t.Fatalf("refusal: got %+v want %+v", *got.Refusal, *want.Refusal)
	}
}

func testChatAckRPC(t *testing.T, label, method string, wantReq []byte, fullResp []byte, wantFull AckResult, absentResp []byte, wantAbsent AckResult, call func(context.Context, *Client) (AckResult, error)) {
	t.Helper()

	t.Run(label+"/request_and_full_response", func(t *testing.T) {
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

		res, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		assertAckEqual(t, res, wantFull)
	})

	t.Run(label+"/absent_optional", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			_, _ = w.Write(absentResp)
		}))
		defer srv.Close()

		res, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		assertAckEqual(t, res, wantAbsent)
	})

	t.Run(label+"/truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run(label+"/http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func testChatInterruptRPC(t *testing.T, label, method string, wantReq []byte, fullResp []byte, wantFull bool, absentResp []byte, wantAbsent bool, call func(context.Context, *Client) (InterruptResult, error)) {
	t.Helper()

	t.Run(label+"/request_and_full_response", func(t *testing.T) {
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

		res, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if res.HadActiveRun != wantFull {
			t.Fatalf("HadActiveRun: got %t want %t", res.HadActiveRun, wantFull)
		}
	})

	t.Run(label+"/absent_optional", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/"+method {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			_, _ = w.Write(absentResp)
		}))
		defer srv.Close()

		res, err := call(context.Background(), newTestClient(srv))
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if res.HadActiveRun != wantAbsent {
			t.Fatalf("HadActiveRun: got %t want %t", res.HadActiveRun, wantAbsent)
		}
	})

	t.Run(label+"/truncated_payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte{0x0a, 0x05, 0x61})
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})

	t.Run(label+"/http_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := call(context.Background(), newTestClient(srv))
		assertRPCError(t, err, method)
	})
}

func TestMarshalGrokBotDrafts(t *testing.T) {
	email := EmailDraft{
		From:    "from@example.com",
		To:      []string{"a@example.com", "b@example.com"},
		Cc:      []string{"c@example.com"},
		Subject: "Subject",
		Body:    "Body",
	}
	wantEmail := wire.AppendStringField(nil, 1, "from@example.com")
	wantEmail = wire.AppendStringField(wantEmail, 2, "a@example.com")
	wantEmail = wire.AppendStringField(wantEmail, 2, "b@example.com")
	wantEmail = wire.AppendStringField(wantEmail, 3, "c@example.com")
	wantEmail = wire.AppendStringField(wantEmail, 4, "Subject")
	wantEmail = wire.AppendStringField(wantEmail, 5, "Body")
	if got := marshalGrokBotEmailDraft(email); !bytes.Equal(got, wantEmail) {
		t.Fatalf("email draft: got %x want %x", got, wantEmail)
	}

	workspace := "ws-1"
	slack := SlackDraft{Workspace: &workspace, Target: "#chan", Body: "hi"}
	wantSlack := wire.AppendOptionalStringField(nil, 1, "ws-1")
	wantSlack = wire.AppendStringField(wantSlack, 2, "#chan")
	wantSlack = wire.AppendStringField(wantSlack, 4, "hi")
	if got := marshalGrokBotSlackDraft(slack); !bytes.Equal(got, wantSlack) {
		t.Fatalf("slack draft without thread: got %x want %x", got, wantSlack)
	}

	thread := "ts-9"
	slack = SlackDraft{Target: "#other", Thread: &thread, Body: "yo"}
	wantSlack = wire.AppendStringField(nil, 2, "#other")
	wantSlack = wire.AppendOptionalStringField(wantSlack, 3, "ts-9")
	wantSlack = wire.AppendStringField(wantSlack, 4, "yo")
	if got := marshalGrokBotSlackDraft(slack); !bytes.Equal(got, wantSlack) {
		t.Fatalf("slack draft without workspace: got %x want %x", got, wantSlack)
	}
}

func TestW2ChatRPCs(t *testing.T) {
	refusalBytes := wire.AppendStringField(nil, 1, "RATE_LIMITED")
	refusalBytes = wire.AppendStringField(refusalBytes, 2, "slow down")
	refusal := &HarnessRefusal{FailureCode: "RATE_LIMITED", Message: "slow down"}

	reactReq := wire.AppendStringField(nil, 1, "agent-1")
	reactReq = wire.AppendStringField(reactReq, 2, "entry-2")
	reactReq = wire.AppendStringField(reactReq, 3, "sparkle")
	reactReq = wire.AppendStringField(reactReq, 4, "sess-3")
	reactFull := wire.AppendBytesField(nil, 1, refusalBytes)
	testChatAckRPC(t, "ReactToGrokBotMessage", "ReactToGrokBotMessage", reactReq,
		reactFull, AckResult{Accepted: false, Refusal: refusal},
		nil, AckResult{Accepted: true},
		func(ctx context.Context, c *Client) (AckResult, error) {
			return c.ReactToMessage(ctx, "agent-1", "sess-3", "entry-2", "sparkle")
		})

	interruptReq := wire.AppendStringField(nil, 1, "agent-1")
	interruptReq = wire.AppendStringField(interruptReq, 2, "stop now")
	interruptReq = wire.AppendStringField(interruptReq, 3, "sess-3")
	testChatInterruptRPC(t, "InterruptGrokBotAgentRun", "InterruptGrokBotAgentRun", interruptReq,
		wire.AppendBoolField(nil, 1, true), true,
		nil, false,
		func(ctx context.Context, c *Client) (InterruptResult, error) {
			return c.InterruptRun(ctx, "agent-1", "sess-3", "stop now")
		})

	// Interrupt without a session omits field 3 entirely.
	t.Run("InterruptGrokBotAgentRun/optional_session_absent", func(t *testing.T) {
		wantReq := wire.AppendStringField(nil, 1, "agent-1")
		wantReq = wire.AppendStringField(wantReq, 2, "stop now")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/"+ServiceGrokBot+"/InterruptGrokBotAgentRun" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if !bytes.Equal(body, wantReq) {
				t.Errorf("unexpected request bytes: got %x want %x", body, wantReq)
			}
			_, _ = w.Write(wire.AppendBoolField(nil, 1, false))
		}))
		defer srv.Close()
		res, err := newTestClient(srv).InterruptRun(context.Background(), "agent-1", "", "stop now")
		if err != nil {
			t.Fatalf("InterruptRun: %v", err)
		}
		if res.HadActiveRun {
			t.Fatalf("expected no active run")
		}
	})

	emailDraft := EmailDraft{
		From:    "from@example.com",
		To:      []string{"a@example.com"},
		Cc:      []string{"c@example.com"},
		Subject: "Subject",
		Body:    "Body",
	}
	emailReq := wire.AppendStringField(nil, 1, "agent-1")
	emailReq = wire.AppendStringField(emailReq, 2, "entry-2")
	emailReq = wire.AppendStringField(emailReq, 3, "sess-3")
	emailReq = wire.AppendOptionalBytesField(emailReq, 4, marshalGrokBotEmailDraft(emailDraft))
	sendFull := wire.AppendBoolField(nil, 1, true)
	sendFull = wire.AppendBytesField(sendFull, 2, refusalBytes)
	testChatAckRPC(t, "SendGrokBotDraft/email", "SendGrokBotDraft", emailReq,
		sendFull, AckResult{Accepted: true, Refusal: refusal},
		wire.AppendBoolField(nil, 1, true), AckResult{Accepted: true},
		func(ctx context.Context, c *Client) (AckResult, error) {
			return c.SendDraft(ctx, "agent-1", "sess-3", "entry-2", &emailDraft, nil)
		})

	workspace := "ws-1"
	slackDraft := SlackDraft{Workspace: &workspace, Target: "#chan", Body: "hi"}
	slackReq := wire.AppendStringField(nil, 1, "agent-1")
	slackReq = wire.AppendStringField(slackReq, 2, "entry-2")
	slackReq = wire.AppendStringField(slackReq, 3, "sess-3")
	slackReq = wire.AppendOptionalBytesField(slackReq, 5, marshalGrokBotSlackDraft(slackDraft))
	testChatAckRPC(t, "SendGrokBotDraft/slack", "SendGrokBotDraft", slackReq,
		wire.AppendBoolField(nil, 1, true), AckResult{Accepted: true},
		wire.AppendBoolField(nil, 1, true), AckResult{Accepted: true},
		func(ctx context.Context, c *Client) (AckResult, error) {
			return c.SendDraft(ctx, "agent-1", "sess-3", "entry-2", nil, &slackDraft)
		})

	discardReq := wire.AppendStringField(nil, 1, "agent-1")
	discardReq = wire.AppendStringField(discardReq, 2, "entry-2")
	discardReq = wire.AppendStringField(discardReq, 3, "sess-3")
	testChatAckRPC(t, "DiscardGrokBotDraft", "DiscardGrokBotDraft", discardReq,
		sendFull, AckResult{Accepted: true, Refusal: refusal},
		wire.AppendBoolField(nil, 1, true), AckResult{Accepted: true},
		func(ctx context.Context, c *Client) (AckResult, error) {
			return c.DiscardDraft(ctx, "agent-1", "sess-3", "entry-2")
		})
}

func TestW2ChatValidation(t *testing.T) {
	c := &Client{}
	ctx := context.Background()

	cases := []struct {
		name string
		call func() error
	}{
		{"react missing agent", func() error {
			_, err := c.ReactToMessage(ctx, "", "sess", "entry", "sparkle")
			return err
		}},
		{"react missing entry", func() error {
			_, err := c.ReactToMessage(ctx, "agent", "sess", "", "sparkle")
			return err
		}},
		{"react missing emoji", func() error {
			_, err := c.ReactToMessage(ctx, "agent", "sess", "entry", "")
			return err
		}},
		{"interrupt missing agent", func() error {
			_, err := c.InterruptRun(ctx, "", "", "reason")
			return err
		}},
		{"send draft missing agent", func() error {
			_, err := c.SendDraft(ctx, "", "sess", "entry", &EmailDraft{}, nil)
			return err
		}},
		{"send draft missing entry", func() error {
			_, err := c.SendDraft(ctx, "agent", "sess", "", &EmailDraft{}, nil)
			return err
		}},
		{"send draft neither", func() error {
			_, err := c.SendDraft(ctx, "agent", "sess", "entry", nil, nil)
			return err
		}},
		{"send draft both", func() error {
			_, err := c.SendDraft(ctx, "agent", "sess", "entry", &EmailDraft{}, &SlackDraft{})
			return err
		}},
		{"discard missing agent", func() error {
			_, err := c.DiscardDraft(ctx, "", "sess", "entry")
			return err
		}},
		{"discard missing entry", func() error {
			_, err := c.DiscardDraft(ctx, "agent", "sess", "")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatalf("expected error")
			}
			var re *connect.RPCError
			if errors.As(err, &re) {
				t.Fatalf("expected plain validation error, got RPC error: %v", err)
			}
		})
	}
}
