package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeJWT(exp int64, email string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{"exp": exp, "email": email})
	payload := base64.RawURLEncoding.EncodeToString(claims)
	return header + "." + payload + ".sig"
}

func TestPKCEAndLoginURL(t *testing.T) {
	verifier, challenge, err := NewPKCEPair()
	if err != nil {
		t.Fatalf("NewPKCEPair: %v", err)
	}
	if verifier == "" || challenge == "" || verifier == challenge {
		t.Fatalf("invalid PKCE pair: verifier=%q challenge=%q", verifier, challenge)
	}
	sum := sha256.Sum256([]byte(verifier))
	want := base64.RawURLEncoding.EncodeToString(sum[:])
	if challenge != want {
		t.Fatalf("challenge mismatch: got %q want %q", challenge, want)
	}

	id, err := NewUUIDv4()
	if err != nil {
		t.Fatalf("NewUUIDv4: %v", err)
	}
	u := LoginURL(challenge, id)
	if !strings.Contains(u, "loginDeepControl") || !strings.Contains(u, "challenge="+challenge) || !strings.Contains(u, "uuid="+id) || !strings.Contains(u, "redirectTarget=cli") {
		t.Fatalf("unexpected LoginURL: %s", u)
	}
}

func TestSaveTokensMode0600(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "cursor-auth.json")
	if err := SaveTokens(path, Tokens{AccessToken: "jwt-1", RefreshToken: "ref-1"}); err != nil {
		t.Fatalf("SaveTokens: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("file mode = %o, want 0600", mode)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var got Tokens
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got.AccessToken != "jwt-1" || got.RefreshToken != "ref-1" {
		t.Fatalf("unexpected tokens: %+v", got)
	}
}

func TestHostFilesAndAutoFallback(t *testing.T) {
	dir := t.TempDir()
	expiredPath := filepath.Join(dir, "expired.json")
	validPath := filepath.Join(dir, "valid.json")

	expTok := makeJWT(time.Now().Add(-10*time.Minute).Unix(), "old@example.com")
	valTok := makeJWT(time.Now().Add(10*time.Minute).Unix(), "ok@example.com")

	if err := os.WriteFile(expiredPath, []byte(`{"accessToken":"`+expTok+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(validPath, []byte(`{"authInfo":{"accessToken":"`+valTok+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	strat, err := AutoWithPaths([]string{filepath.Join(dir, "missing.json"), expiredPath, validPath}, "env-tok")
	if err != nil {
		t.Fatalf("AutoWithPaths failed: %v", err)
	}
	got, err := strat.Token(context.Background())
	if err != nil {
		t.Fatalf("Token failed: %v", err)
	}
	if got != valTok {
		t.Fatalf("got %q, want %q", got, valTok)
	}
	if sub := JWTSubject(got); sub != "ok@example.com" {
		t.Fatalf("JWTSubject = %q, want ok@example.com", sub)
	}

	// Fallback to $GROKBOT_TOKEN when files are missing or expired.
	strat2, err := AutoWithPaths([]string{filepath.Join(dir, "missing.json"), expiredPath}, "env-tok")
	if err != nil {
		t.Fatalf("AutoWithPaths env fallback failed: %v", err)
	}
	got2, err := strat2.Token(context.Background())
	if err != nil || got2 != "env-tok" {
		t.Fatalf("got (%q, %v), want (env-tok, nil)", got2, err)
	}
}

func TestPollOnceAndWaitForTokens(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != PollPath {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("uuid") != "uid-1" || r.URL.Query().Get("verifier") != "ver-1" {
			t.Fatalf("unexpected query: %s", r.URL.RawQuery)
		}
		if calls == 1 {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("pending"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accessToken":"tok-ok","refreshToken":"ref-ok"}`))
	}))
	defer srv.Close()

	toks, err := WaitForTokens(context.Background(), "uid-1", "ver-1", 2*time.Second, 10*time.Millisecond, func(ctx context.Context, id, ver string) (*Tokens, error) {
		return PollOnce(ctx, srv.Client(), srv.URL, id, ver)
	})
	if err != nil {
		t.Fatalf("WaitForTokens: %v", err)
	}
	if toks.AccessToken != "tok-ok" || toks.RefreshToken != "ref-ok" {
		t.Fatalf("unexpected tokens: %+v", toks)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestAPIKeyExchange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != APIKeyExchangePath {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer dash-key" {
			t.Fatalf("unexpected auth header: %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accessToken":"exchanged-jwt"}`))
	}))
	defer srv.Close()

	strat, err := NewAPIKey("dash-key", srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	tok, err := strat.Token(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tok != "exchanged-jwt" {
		t.Fatalf("got %q, want exchanged-jwt", tok)
	}
}
