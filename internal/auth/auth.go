// Package auth implements Cursor authentication strategies and PKCE device login
// matching grokbot/auth.py and grokbot_mcp/login.py.
package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBackend     = "https://api2.cursor.sh"
	LoginPageURL       = "https://cursor.com/loginDeepControl"
	PollPath           = "/auth/poll"
	APIKeyExchangePath = "/auth/exchange_user_api_key"
	OAuthTokenPath     = "/oauth/token"

	DefaultPollTimeout  = 300 * time.Second
	DefaultPollInterval = 2 * time.Second
	DefaultMargin       = 30 * time.Second
)

// ErrAuth indicates no usable credential is available or credential acquisition failed.
type ErrAuth struct {
	Msg string
}

func (e *ErrAuth) Error() string { return e.Msg }

// Strategy provides Bearer tokens for Connect-RPC calls.
type Strategy interface {
	Token(ctx context.Context) (string, error)
	OnUnauthorized(ctx context.Context) error
}

// ConfigAuthPath returns the saved PKCE credential file path.
// $GROKBOT_AUTH_FILE overrides the default ~/.config/grokbot-go/cursor-auth.json.
func ConfigAuthPath() (string, error) {
	if env := strings.TrimSpace(os.Getenv("GROKBOT_AUTH_FILE")); env != "" {
		return env, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "grokbot-go", "cursor-auth.json"), nil
}

// HostCandidatePaths returns the Cursor host auth files in fallback order.
func HostCandidatePaths() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	return []string{
		filepath.Join(home, ".config", "cursor", "auth.json"),
		filepath.Join(home, ".cursor", "auth.json"),
		filepath.Join(home, ".cursor", "cli-config.json"),
	}, nil
}

// JWTPayload decodes the payload claims of a 3-segment JWT without verifying its signature.
func JWTPayload(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	seg := strings.TrimRight(parts[1], "=")
	raw, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	return payload
}

// JWTExp returns the numeric "exp" claim (Unix seconds) if present.
func JWTExp(token string) (float64, bool) {
	payload := JWTPayload(token)
	if payload == nil {
		return 0, false
	}
	v, ok := payload["exp"]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// JWTSubject extracts "email" or "sub" from a JWT for display purposes.
func JWTSubject(token string) string {
	payload := JWTPayload(token)
	if payload == nil {
		return ""
	}
	if email, ok := payload["email"].(string); ok && strings.TrimSpace(email) != "" {
		return strings.TrimSpace(email)
	}
	if sub, ok := payload["sub"].(string); ok && strings.TrimSpace(sub) != "" {
		return strings.TrimSpace(sub)
	}
	return ""
}

func tokenFromMapping(data map[string]any) string {
	for _, key := range []string{"accessToken", "access_token"} {
		if v, ok := data[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	if info, ok := data["authInfo"].(map[string]any); ok {
		for _, key := range []string{"accessToken", "access_token"} {
			if v, ok := info[key].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

// StaticStrategy holds a raw access JWT with no refresh capability.
type StaticStrategy struct {
	tok string
}

// NewStatic constructs a StaticStrategy, rejecting empty tokens.
func NewStatic(token string) (*StaticStrategy, error) {
	t := strings.TrimSpace(token)
	if t == "" {
		return nil, &ErrAuth{Msg: "empty static token"}
	}
	return &StaticStrategy{tok: t}, nil
}

func (s *StaticStrategy) Token(context.Context) (string, error) {
	return s.tok, nil
}

func (s *StaticStrategy) OnUnauthorized(context.Context) error {
	return &ErrAuth{Msg: "static token was rejected (401); no refresh available"}
}

// HostFilesStrategy reads access tokens from on-disk JSON credential files on every call.
type HostFilesStrategy struct {
	Paths  []string
	Margin time.Duration
	Now    func() time.Time
}

// NewHostFiles creates a HostFilesStrategy over the given paths.
func NewHostFiles(paths []string) *HostFilesStrategy {
	cp := make([]string, len(paths))
	copy(cp, paths)
	return &HostFilesStrategy{
		Paths:  cp,
		Margin: DefaultMargin,
		Now:    time.Now,
	}
}

func (h *HostFilesStrategy) ReadAccessToken() (string, error) {
	var tried []string
	var lastExpired string
	nowFn := h.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	nowSec := float64(nowFn().UnixNano()) / 1e9

	for _, p := range h.Paths {
		if p == "" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", &ErrAuth{Msg: fmt.Sprintf("%s unreadable: %v", p, err)}
		}
		tried = append(tried, p)
		var data map[string]any
		if err := json.Unmarshal(raw, &data); err != nil {
			return "", &ErrAuth{Msg: fmt.Sprintf("%s unreadable: %v", p, err)}
		}
		if data == nil {
			continue
		}
		tok := tokenFromMapping(data)
		if tok == "" {
			continue
		}
		if exp, ok := JWTExp(tok); ok && exp <= nowSec+h.Margin.Seconds() {
			lastExpired = p
			continue
		}
		return tok, nil
	}

	if lastExpired != "" {
		return "", &ErrAuth{
			Msg: fmt.Sprintf("Cursor token in %s is expired; run `gbot-go login` or re-login in Cursor", lastExpired),
		}
	}
	triedStr := "none of the known paths"
	if len(tried) > 0 {
		triedStr = strings.Join(tried, ", ")
	}
	return "", &ErrAuth{
		Msg: fmt.Sprintf("no Cursor access token found (tried: %s). Run `gbot-go login`, log in with Cursor, or set GROKBOT_TOKEN.", triedStr),
	}
}

func (h *HostFilesStrategy) Token(context.Context) (string, error) {
	return h.ReadAccessToken()
}

func (h *HostFilesStrategy) OnUnauthorized(context.Context) error {
	return nil
}

// APIKeyStrategy exchanges a Cursor dashboard API key via POST /auth/exchange_user_api_key.
type APIKeyStrategy struct {
	Key     string
	BaseURL string
	HTTP    *http.Client
	Margin  time.Duration
	Now     func() time.Time

	mu     sync.Mutex
	access string
	exp    float64
	hasExp bool
}

// NewAPIKey constructs an APIKeyStrategy.
func NewAPIKey(key, baseURL string, httpClient *http.Client) (*APIKeyStrategy, error) {
	k := strings.TrimSpace(key)
	if k == "" {
		return nil, &ErrAuth{Msg: "empty API key"}
	}
	if baseURL == "" {
		baseURL = DefaultBackend
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &APIKeyStrategy{
		Key:     k,
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    httpClient,
		Margin:  60 * time.Second,
		Now:     time.Now,
	}, nil
}

func (a *APIKeyStrategy) Token(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	nowFn := a.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	nowSec := float64(nowFn().UnixNano()) / 1e9
	if a.access != "" && (!a.hasExp || a.exp > nowSec+a.Margin.Seconds()) {
		return a.access, nil
	}
	if err := a.exchangeLocked(ctx); err != nil {
		return "", err
	}
	return a.access, nil
}

func (a *APIKeyStrategy) exchangeLocked(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.BaseURL+APIKeyExchangePath, bytes.NewReader([]byte("{}")))
	if err != nil {
		return &ErrAuth{Msg: fmt.Sprintf("build API key exchange request: %v", err)}
	}
	req.Header.Set("Authorization", "Bearer "+a.Key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.HTTP.Do(req)
	if err != nil {
		return &ErrAuth{Msg: fmt.Sprintf("API key exchange request failed: %v", err)}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return &ErrAuth{Msg: fmt.Sprintf("API key exchange failed HTTP %d: %s", resp.StatusCode, snippet)}
	}

	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		snippet := string(body)
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return &ErrAuth{Msg: fmt.Sprintf("API key exchange returned non-JSON: %s", snippet)}
	}

	var tok string
	for _, key := range []string{"accessToken", "access_token", "token"} {
		if v, ok := data[key].(string); ok && strings.TrimSpace(v) != "" {
			tok = strings.TrimSpace(v)
			break
		}
	}
	if tok == "" {
		return &ErrAuth{Msg: "API key exchange returned no access token"}
	}
	a.access = tok
	a.exp, a.hasExp = JWTExp(tok)
	return nil
}

func (a *APIKeyStrategy) OnUnauthorized(context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.access = ""
	a.exp = 0
	a.hasExp = false
	return nil
}

// RefreshTokenStrategy is a stub for POST /oauth/token (unconfirmed in Cursor CLI).
type RefreshTokenStrategy struct {
	RefreshToken string
}

func (r *RefreshTokenStrategy) Token(context.Context) (string, error) {
	return "", &ErrAuth{
		Msg: fmt.Sprintf("refresh grant at %s is unconfirmed upstream and stubbed; run `gbot-go login` or use HostFiles / APIKey / GROKBOT_TOKEN", OAuthTokenPath),
	}
}

func (r *RefreshTokenStrategy) OnUnauthorized(context.Context) error {
	return nil
}

// Auto resolves credentials in the spec fallback order:
//  1. ~/.config/grokbot-go/cursor-auth.json (or $GROKBOT_AUTH_FILE)
//  2. Cursor host files (~/.config/cursor/auth.json, ~/.cursor/auth.json, ~/.cursor/cli-config.json)
//  3. $GROKBOT_TOKEN (raw JWT)
func Auto() (Strategy, error) {
	var candidates []string
	if saved, err := ConfigAuthPath(); err == nil && saved != "" {
		candidates = append(candidates, saved)
	}
	if hostPaths, err := HostCandidatePaths(); err == nil {
		candidates = append(candidates, hostPaths...)
	}
	return AutoWithPaths(candidates, os.Getenv("GROKBOT_TOKEN"))
}

// AutoWithPaths resolves credentials from explicit candidate paths, then envToken.
func AutoWithPaths(paths []string, envToken string) (Strategy, error) {
	hf := NewHostFiles(paths)
	_, err := hf.ReadAccessToken()
	if err == nil {
		return hf, nil
	}
	if tok := strings.TrimSpace(envToken); tok != "" {
		return NewStatic(tok)
	}
	return nil, err
}

// NewPKCEPair generates a PKCE code_verifier and S256 code_challenge (unpadded base64url).
func NewPKCEPair() (verifier, challenge string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate PKCE verifier: %w", err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

// NewUUIDv4 generates a lowercase RFC 4122 v4 UUID string.
func NewUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate UUID: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// LoginURL builds the Cursor loginDeepControl browser URL.
func LoginURL(challenge, loginID string) string {
	return fmt.Sprintf("%s?challenge=%s&uuid=%s&mode=login&redirectTarget=cli",
		LoginPageURL, url.QueryEscape(challenge), url.QueryEscape(loginID))
}

// Tokens holds credentials returned by /auth/poll.
type Tokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken,omitempty"`
}

// PollOnce performs a single GET /auth/poll request.
// Returns (nil, nil) when the server responds 404 (user has not approved yet).
func PollOnce(ctx context.Context, httpClient *http.Client, baseURL, loginID, verifier string) (*Tokens, error) {
	if baseURL == "" {
		baseURL = DefaultBackend
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	u := strings.TrimRight(baseURL, "/") + PollPath + "?uuid=" + url.QueryEscape(loginID) + "&verifier=" + url.QueryEscape(verifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return nil, fmt.Errorf("cursor poll failed HTTP %d: %s", resp.StatusCode, snippet)
	}

	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("cursor poll returned invalid JSON: %w", err)
	}
	access := ""
	for _, k := range []string{"accessToken", "access_token"} {
		if v, ok := data[k].(string); ok && strings.TrimSpace(v) != "" {
			access = strings.TrimSpace(v)
			break
		}
	}
	if access == "" {
		return nil, errors.New("cursor poll returned no access token")
	}
	refresh := ""
	for _, k := range []string{"refreshToken", "refresh_token"} {
		if v, ok := data[k].(string); ok && strings.TrimSpace(v) != "" {
			refresh = strings.TrimSpace(v)
			break
		}
	}
	return &Tokens{AccessToken: access, RefreshToken: refresh}, nil
}

// PollerFunc abstracts polling for testing.
type PollerFunc func(ctx context.Context, loginID, verifier string) (*Tokens, error)

// WaitForTokens polls until tokens are returned, timeout expires, or ctx is canceled.
func WaitForTokens(ctx context.Context, loginID, verifier string, timeout, interval time.Duration, poller PollerFunc) (*Tokens, error) {
	if timeout <= 0 {
		timeout = DefaultPollTimeout
	}
	if interval <= 0 {
		interval = DefaultPollInterval
	}
	deadline := time.Now().Add(timeout)
	for {
		toks, err := poller(ctx, loginID, verifier)
		if err != nil {
			return nil, err
		}
		if toks != nil {
			return toks, nil
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			return nil, errors.New("timed out waiting for Cursor sign-in")
		}
		wait := interval
		if remain < wait {
			wait = remain
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

// WriteAtomicJSON0600 marshals v as indented JSON and atomically writes it to path with mode 0600.
func WriteAtomicJSON0600(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename file: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod 0600 %s: %w", path, err)
	}
	return nil
}

// SaveTokens atomically writes tokens to path with file mode 0600.
func SaveTokens(path string, toks Tokens) error {
	toks.AccessToken = strings.TrimSpace(toks.AccessToken)
	toks.RefreshToken = strings.TrimSpace(toks.RefreshToken)
	return WriteAtomicJSON0600(path, toks)
}
