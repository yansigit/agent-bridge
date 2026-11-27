package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeJWTWithClaims(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	rawClaims, _ := json.Marshal(claims)
	payload := base64.RawURLEncoding.EncodeToString(rawClaims)
	return header + "." + payload + ".sig"
}

func TestPredefinedRegistryAndResolution(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")

	// Predefined main and grok2 resolve even without accounts.json.
	mainPath, err := ResolveAccountAuthFile(accPath, "main")
	if err != nil {
		t.Fatalf("resolve main: %v", err)
	}
	if mainPath != filepath.Join(dir, "cursor-auth.json") {
		t.Fatalf("main path = %q", mainPath)
	}

	grok2Path, err := ResolveAccountAuthFile(accPath, "grok2")
	if err != nil {
		t.Fatalf("resolve grok2: %v", err)
	}
	if grok2Path != filepath.Join(dir, "cursor-auth-grok2.json") {
		t.Fatalf("grok2 path = %q", grok2Path)
	}

	// Unknown account returns clear error listing known names.
	_, err = ResolveAccountAuthFile(accPath, "nope")
	if err == nil {
		t.Fatal("expected error for unknown account")
	}
	if !strings.Contains(err.Error(), "main") || !strings.Contains(err.Error(), "grok2") {
		t.Fatalf("error missing known accounts: %v", err)
	}

	// Registering a third account creates accounts.json with mode 0600.
	workPath, err := ResolveOrAllocateAccountAuthFile(accPath, "work")
	if err != nil {
		t.Fatalf("allocate work: %v", err)
	}
	if workPath != filepath.Join(dir, "cursor-auth-work.json") {
		t.Fatalf("work path = %q", workPath)
	}
	if err := RegisterAccount(accPath, "work", workPath); err != nil {
		t.Fatalf("RegisterAccount: %v", err)
	}
	info, err := os.Stat(accPath)
	if err != nil {
		t.Fatalf("stat accounts.json: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("accounts.json mode = %o, want 0600", info.Mode().Perm())
	}

	gotWork, err := ResolveAccountAuthFile(accPath, "work")
	if err != nil || gotWork != workPath {
		t.Fatalf("resolve work = (%q, %v), want %q", gotWork, err, workPath)
	}
}

func TestReadUserIDAndListAccountsNoTokenLeak(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")

	tokMain := makeJWTWithClaims(map[string]any{
		"exp": time.Now().Add(time.Hour).Unix(),
		"sub": "auth0|user_main_jwt",
	})
	tokGrok2 := makeJWTWithClaims(map[string]any{
		"exp":   time.Now().Add(time.Hour).Unix(),
		"email": "grok2@example.com",
	})

	// main has explicit user_id field; grok2 only has JWT claims.
	mainAuth := filepath.Join(dir, "cursor-auth.json")
	grok2Auth := filepath.Join(dir, "cursor-auth-grok2.json")
	if err := os.WriteFile(mainAuth, []byte(`{"accessToken":"`+tokMain+`","refreshToken":"secret-ref-1","user_id":"usr_123"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveTokens(grok2Auth, Tokens{AccessToken: tokGrok2, RefreshToken: "secret-ref-2"}); err != nil {
		t.Fatal(err)
	}

	// Register a third non-existent account in accounts.json using ~/ path expansion.
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	if err := SaveAccountRegistry(accPath, map[string]string{
		"third": "~/.config/grokbot-go/cursor-auth-third.json",
	}); err != nil {
		t.Fatal(err)
	}

	entries, err := ListAccounts(accPath)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("len(entries) = %d, want 3: %+v", len(entries), entries)
	}

	byName := make(map[string]AccountEntry)
	for _, e := range entries {
		byName[e.Name] = e
	}

	if e := byName["main"]; !e.Exists || e.UserID != "usr_123" {
		t.Fatalf("unexpected main entry: %+v", e)
	}
	if e := byName["grok2"]; !e.Exists || e.UserID != "grok2@example.com" {
		t.Fatalf("unexpected grok2 entry: %+v", e)
	}
	if e := byName["third"]; e.Exists || e.UserID != "" || e.AuthFile != filepath.Join(homeDir, ".config", "grokbot-go", "cursor-auth-third.json") {
		t.Fatalf("unexpected third entry: %+v", e)
	}

	rawJSON, _ := json.Marshal(entries)
	s := string(rawJSON)
	for _, forbidden := range []string{tokMain, tokGrok2, "secret-ref-1", "secret-ref-2"} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("ListAccounts leaked token material %q in %s", forbidden, s)
		}
	}
}

func TestStrategyForAccountIsolatedNoFallback(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")
	t.Setenv("GROKBOT_TOKEN", "env-fallback-token-should-not-be-used")

	// Missing grok2 file must fail rather than falling back to GROKBOT_TOKEN.
	strat, _, err := StrategyForAccount(accPath, "grok2")
	if err != nil {
		t.Fatalf("StrategyForAccount: %v", err)
	}
	if _, err := strat.Token(context.Background()); err == nil {
		t.Fatal("expected error when named account auth file is missing")
	}

	tok := makeJWTWithClaims(map[string]any{"exp": time.Now().Add(time.Hour).Unix(), "sub": "user-grok2"})
	if err := SaveTokens(filepath.Join(dir, "cursor-auth-grok2.json"), Tokens{AccessToken: tok}); err != nil {
		t.Fatal(err)
	}
	got, err := strat.Token(context.Background())
	if err != nil || got != tok {
		t.Fatalf("Token = (%q, %v), want %q", got, err, tok)
	}
}

func TestValidateAccountName(t *testing.T) {
	for _, good := range []string{"main", "grok2", "work-acct", "team_1.dev"} {
		if err := ValidateAccountName(good); err != nil {
			t.Fatalf("ValidateAccountName(%q) failed: %v", good, err)
		}
	}
	for _, bad := range []string{"", " ", "a/b", "../x", ".hidden", "has space", "a..b"} {
		if err := ValidateAccountName(bad); err == nil {
			t.Fatalf("ValidateAccountName(%q) succeeded, want error", bad)
		}
	}
}
