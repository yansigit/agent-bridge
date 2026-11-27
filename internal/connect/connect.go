// Package connect implements Connect-RPC unary transport and streaming
// envelope framing over net/http.
package connect

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"gbot-go/internal/auth"
)

const (
	DefaultBackend     = auth.DefaultBackend
	ClientType         = "sand-desktop"
	ClientVersion      = "0.51.0"
	UserAgent          = "connect-es/1.6.1"
	NetworkTokenHeader = "x-anyrun-network-token"

	FlagTrailer byte = 0x02
)

// RPCError represents a Connect-RPC or HTTP error response.
type RPCError struct {
	RPC        string
	StatusCode int
	Code       string
	Message    string
}

func (e *RPCError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%s -> HTTP %d [%s]: %s", e.RPC, e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("%s -> HTTP %d: %s", e.RPC, e.StatusCode, e.Message)
}

// IsUnauthorized reports whether the error is a 401 / unauthenticated response.
func IsUnauthorized(err error) bool {
	var re *RPCError
	if errors.As(err, &re) {
		return re.StatusCode == http.StatusUnauthorized || re.Code == "unauthenticated"
	}
	return false
}

// IsNotFound reports whether the error is a 404 / not_found response.
func IsNotFound(err error) bool {
	var re *RPCError
	if errors.As(err, &re) {
		return re.StatusCode == http.StatusNotFound || re.Code == "not_found"
	}
	return false
}

// Frame represents a single Connect streaming envelope.
type Frame struct {
	Flags   byte
	Payload []byte
}

// EncodeFrame wraps payload in a 5-byte Connect envelope (flags + 4-byte BE length).
func EncodeFrame(payload []byte, flags byte) []byte {
	out := make([]byte, 5+len(payload))
	out[0] = flags
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[5:], payload)
	return out
}

// FrameDecoder incrementally decodes Connect streaming envelopes.
type FrameDecoder struct {
	buf []byte
}

// Feed appends chunk and returns all complete frames buffered so far.
func (d *FrameDecoder) Feed(chunk []byte) []Frame {
	d.buf = append(d.buf, chunk...)
	var out []Frame
	for len(d.buf) >= 5 {
		flags := d.buf[0]
		length := int(binary.BigEndian.Uint32(d.buf[1:5]))
		if len(d.buf) < 5+length {
			break
		}
		body := make([]byte, length)
		copy(body, d.buf[5:5+length])
		d.buf = d.buf[5+length:]
		out = append(out, Frame{Flags: flags, Payload: body})
	}
	return out
}

// Client is a Connect-RPC HTTP client speaking protobuf over POST.
type Client struct {
	BaseURL       string
	ClientVersion string
	GhostMode     bool
	Auth          auth.Strategy
	HTTP          *http.Client
}

// NewClient constructs a Client with default Cursor desktop headers and timeouts.
func NewClient(strategy auth.Strategy) *Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 30 * time.Second,
	}
	return &Client{
		BaseURL:       DefaultBackend,
		ClientVersion: ClientVersion,
		GhostMode:     true,
		Auth:          strategy,
		HTTP: &http.Client{
			Transport: transport,
			Timeout:   120 * time.Second,
		},
	}
}

func (c *Client) setHeaders(h http.Header, token string, streaming bool, reqID string) {
	h.Set("Authorization", "Bearer "+token)
	h.Set("Connect-Protocol-Version", "1")
	if streaming {
		h.Set("Content-Type", "application/connect+proto")
	} else {
		h.Set("Content-Type", "application/proto")
	}
	h.Set("User-Agent", UserAgent)
	h.Set("x-cursor-client-type", ClientType)
	h.Set("x-cursor-client-source", ClientType)
	ver := c.ClientVersion
	if ver == "" {
		ver = ClientVersion
	}
	h.Set("x-cursor-client-version", ver)
	if c.GhostMode {
		h.Set("x-ghost-mode", "true")
	} else {
		h.Set("x-ghost-mode", "false")
	}
	h.Set("x-request-id", reqID)
}

// Unary calls a unary Connect-RPC method with raw protobuf bytes, retrying once on 401.
func (c *Client) Unary(ctx context.Context, service, method string, reqBody []byte) ([]byte, error) {
	if c.Auth == nil {
		return nil, &auth.ErrAuth{Msg: "client has no auth strategy"}
	}
	rpc := service + "/" + method
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/" + rpc
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 120 * time.Second}
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := c.Auth.Token(ctx)
		if err != nil {
			return nil, err
		}
		reqID, err := auth.NewUUIDv4()
		if err != nil {
			reqID = fmt.Sprintf("req-%d", time.Now().UnixNano())
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
		if err != nil {
			return nil, fmt.Errorf("%s: build request: %w", rpc, err)
		}
		c.setHeaders(req.Header, tok, false, reqID)

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rpc, err)
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("%s: read response: %w", rpc, readErr)
		}

		if resp.StatusCode == http.StatusOK {
			return body, nil
		}

		rpcErr := parseRPCError(rpc, resp.StatusCode, body)
		lastErr = rpcErr
		if IsUnauthorized(rpcErr) && attempt == 0 {
			if onErr := c.Auth.OnUnauthorized(ctx); onErr != nil {
				return nil, rpcErr
			}
			continue
		}
		return nil, rpcErr
	}
	return nil, lastErr
}

func parseRPCError(rpc string, status int, body []byte) *RPCError {
	text := string(body)
	snippet := text
	if len(snippet) > 500 {
		snippet = snippet[:500]
	}

	var data map[string]any
	if err := json.Unmarshal(body, &data); err == nil && data != nil {
		errObj := data
		if inner, ok := data["error"].(map[string]any); ok {
			errObj = inner
		}
		code, _ := errObj["code"].(string)
		msg, _ := errObj["message"].(string)
		if msg == "" {
			msg, _ = errObj["msg"].(string)
		}
		if msg == "" {
			msg = snippet
		}
		return &RPCError{
			RPC:        rpc,
			StatusCode: status,
			Code:       code,
			Message:    msg,
		}
	}

	return &RPCError{
		RPC:        rpc,
		StatusCode: status,
		Message:    snippet,
	}
}
