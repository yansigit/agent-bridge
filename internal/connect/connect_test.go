package connect

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"gbot-go/internal/auth"
)

type countingAuth struct {
	tokens  int
	unauths int
}

func (c *countingAuth) Token(context.Context) (string, error) {
	c.tokens++
	return "tok-v1", nil
}

func (c *countingAuth) OnUnauthorized(context.Context) error {
	c.unauths++
	return nil
}

func TestEncodeAndDecodeFrames(t *testing.T) {
	raw := EncodeFrame([]byte("abcdef"), 0)
	if len(raw) != 11 || raw[0] != 0 {
		t.Fatalf("unexpected encoded frame: %x", raw)
	}
	trailer := EncodeFrame([]byte(`{"error":null}`), FlagTrailer)

	var dec FrameDecoder
	if got := dec.Feed(raw[:3]); len(got) != 0 {
		t.Fatalf("expected 0 frames on partial feed, got %d", len(got))
	}
	frames := dec.Feed(append(raw[3:], trailer...))
	if len(frames) != 2 {
		t.Fatalf("expected 2 frames, got %d", len(frames))
	}
	if !bytes.Equal(frames[0].Payload, []byte("abcdef")) {
		t.Fatalf("frame 0 payload mismatch: %q", frames[0].Payload)
	}
	if frames[1].Flags&FlagTrailer == 0 {
		t.Fatalf("frame 1 missing trailer flag")
	}
}

func TestUnaryHeadersAnd401Retry(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/aiserver.v1.GrokBotService/ListGrokBotAgents" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("x-cursor-client-type") != "sand-desktop" {
			t.Fatalf("missing x-cursor-client-type")
		}
		if r.Header.Get("x-cursor-client-version") != "0.51.0" {
			t.Fatalf("missing x-cursor-client-version")
		}
		if r.Header.Get("User-Agent") != "connect-es/1.6.1" {
			t.Fatalf("unexpected User-Agent: %s", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("Content-Type") != "application/proto" {
			t.Fatalf("unexpected Content-Type: %s", r.Header.Get("Content-Type"))
		}
		if calls == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"unauthenticated","message":"expired"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte{0x0a, 0x02, 'o', 'k'})
	}))
	defer srv.Close()

	ca := &countingAuth{}
	c := NewClient(ca)
	c.BaseURL = srv.URL
	c.HTTP = srv.Client()

	resp, err := c.Unary(context.Background(), "aiserver.v1.GrokBotService", "ListGrokBotAgents", []byte{})
	if err != nil {
		t.Fatalf("Unary failed: %v", err)
	}
	if !bytes.Equal(resp, []byte{0x0a, 0x02, 'o', 'k'}) {
		t.Fatalf("unexpected resp: %x", resp)
	}
	if calls != 2 || ca.unauths != 1 || ca.tokens != 2 {
		t.Fatalf("unexpected retry counts: calls=%d unauths=%d tokens=%d", calls, ca.unauths, ca.tokens)
	}
}

func TestUnaryNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"not_found","message":"gone"}`))
	}))
	defer srv.Close()

	st, _ := auth.NewStatic("t")
	c := NewClient(st)
	c.BaseURL = srv.URL
	c.HTTP = srv.Client()

	_, err := c.Unary(context.Background(), "aiserver.v1.GrokBotService", "ListGrokBotAgents", nil)
	if !IsNotFound(err) {
		t.Fatalf("expected NotFound error, got %v", err)
	}
}
