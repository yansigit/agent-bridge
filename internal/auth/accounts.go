package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	DefaultMainAccountName   = "main"
	DefaultSecondAccountName = "grok2"
	AccountsFileName         = "accounts.json"
	MainAuthFileName         = "cursor-auth.json"
	SecondAuthFileName       = "cursor-auth-grok2.json"
)

// AccountEntry describes a named account in the registry and its local auth file status.
type AccountEntry struct {
	Name     string `json:"name"`
	AuthFile string `json:"auth_file"`
	Exists   bool   `json:"exists"`
	UserID   string `json:"user_id,omitempty"`
}

// ConfigDir returns ~/.config/grokbot-go.
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "grokbot-go"), nil
}

// DefaultAccountsPath returns ~/.config/grokbot-go/accounts.json.
func DefaultAccountsPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, AccountsFileName), nil
}

// ValidateAccountName verifies that an account name is safe for registry keys and filenames.
func ValidateAccountName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed != name {
		return errors.New("account name must be non-empty without leading/trailing whitespace")
	}
	if len(name) > 64 {
		return errors.New("account name must be at most 64 characters")
	}
	if strings.Contains(name, "..") {
		return fmt.Errorf("invalid account name %q", name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha && !isDigit {
			return fmt.Errorf("invalid account name %q: must start with a letter or digit", name)
		}
		if !isAlpha && !isDigit && c != '-' && c != '_' && c != '.' {
			return fmt.Errorf("invalid account name %q: allowed characters are letters, digits, '.', '-', '_'", name)
		}
	}
	return nil
}

func expandUserPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func predefinedAccountsForDir(dir string) map[string]string {
	return map[string]string{
		DefaultMainAccountName:   filepath.Join(dir, MainAuthFileName),
		DefaultSecondAccountName: filepath.Join(dir, SecondAuthFileName),
	}
}

// LoadAccountRegistry reads accounts.json (name -> auth_file path).
// Missing or empty files return an empty map.
func LoadAccountRegistry(accountsPath string) (map[string]string, error) {
	raw, err := os.ReadFile(accountsPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return make(map[string]string), nil
		}
		return nil, fmt.Errorf("read account registry %s: %w", accountsPath, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return make(map[string]string), nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse account registry %s: %w", accountsPath, err)
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		name := strings.TrimSpace(k)
		path := expandUserPath(v)
		if name != "" && path != "" {
			out[name] = path
		}
	}
	return out, nil
}

// SaveAccountRegistry atomically writes accounts.json with mode 0600.
func SaveAccountRegistry(accountsPath string, reg map[string]string) error {
	if reg == nil {
		reg = make(map[string]string)
	}
	return WriteAtomicJSON0600(accountsPath, reg)
}

// KnownAccountsMap returns predefined accounts merged with entries from accountsPath.
// Registry entries take precedence over predefined defaults for the same name.
func KnownAccountsMap(accountsPath string) (map[string]string, error) {
	if strings.TrimSpace(accountsPath) == "" {
		var err error
		accountsPath, err = DefaultAccountsPath()
		if err != nil {
			return nil, err
		}
	}
	known := predefinedAccountsForDir(filepath.Dir(accountsPath))
	reg, err := LoadAccountRegistry(accountsPath)
	if err != nil {
		return nil, err
	}
	for name, p := range reg {
		known[name] = p
	}
	return known, nil
}

// SortedAccountNames returns account names in deterministic display order:
// main, grok2, then any additional names alphabetically.
func SortedAccountNames(known map[string]string) []string {
	var rest []string
	var hasMain, hasSecond bool
	for name := range known {
		switch name {
		case DefaultMainAccountName:
			hasMain = true
		case DefaultSecondAccountName:
			hasSecond = true
		default:
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	out := make([]string, 0, len(known))
	if hasMain {
		out = append(out, DefaultMainAccountName)
	}
	if hasSecond {
		out = append(out, DefaultSecondAccountName)
	}
	out = append(out, rest...)
	return out
}

// ResolveAccountAuthFile resolves an existing/predefined account name to its auth file path.
func ResolveAccountAuthFile(accountsPath, name string) (string, error) {
	if err := ValidateAccountName(name); err != nil {
		return "", err
	}
	known, err := KnownAccountsMap(accountsPath)
	if err != nil {
		return "", err
	}
	if p, ok := known[name]; ok {
		return p, nil
	}
	names := SortedAccountNames(known)
	return "", fmt.Errorf("unknown account %q (known accounts: %s)", name, strings.Join(names, ", "))
}

// ResolveOrAllocateAccountAuthFile returns the auth file path for an account name,
// allocating <configDir>/cursor-auth-<name>.json for a new account.
func ResolveOrAllocateAccountAuthFile(accountsPath, name string) (string, error) {
	if err := ValidateAccountName(name); err != nil {
		return "", err
	}
	if strings.TrimSpace(accountsPath) == "" {
		var err error
		accountsPath, err = DefaultAccountsPath()
		if err != nil {
			return "", err
		}
	}
	known, err := KnownAccountsMap(accountsPath)
	if err != nil {
		return "", err
	}
	if p, ok := known[name]; ok {
		return p, nil
	}
	return filepath.Join(filepath.Dir(accountsPath), "cursor-auth-"+name+".json"), nil
}

// RegisterAccount creates or updates name -> authPath in accounts.json (mode 0600).
func RegisterAccount(accountsPath, name, authPath string) error {
	if err := ValidateAccountName(name); err != nil {
		return err
	}
	if strings.TrimSpace(accountsPath) == "" {
		var err error
		accountsPath, err = DefaultAccountsPath()
		if err != nil {
			return err
		}
	}
	reg, err := LoadAccountRegistry(accountsPath)
	if err != nil {
		return err
	}
	reg[name] = authPath
	return SaveAccountRegistry(accountsPath, reg)
}

// StrategyForAccount resolves a named account's auth file and returns a HostFilesStrategy
// scoped exclusively to that file (no fallback to host files or $GROKBOT_TOKEN).
func StrategyForAccount(accountsPath, name string) (Strategy, string, error) {
	authPath, err := ResolveAccountAuthFile(accountsPath, name)
	if err != nil {
		return nil, "", err
	}
	return NewHostFiles([]string{authPath}), authPath, nil
}

// ListAccounts returns all known accounts with file existence and safe user IDs (no tokens).
func ListAccounts(accountsPath string) ([]AccountEntry, error) {
	known, err := KnownAccountsMap(accountsPath)
	if err != nil {
		return nil, err
	}
	names := SortedAccountNames(known)
	entries := make([]AccountEntry, 0, len(names))
	for _, name := range names {
		p := known[name]
		info, statErr := os.Stat(p)
		exists := statErr == nil && !info.IsDir()
		uid := ""
		if exists {
			uid = ReadUserID(p)
		}
		entries = append(entries, AccountEntry{
			Name:     name,
			AuthFile: p,
			Exists:   exists,
			UserID:   uid,
		})
	}
	return entries, nil
}

// ReadUserID reads a non-token user identifier from an auth JSON file, if available.
// It checks explicit user identity fields first, then falls back to JWT email/sub claims.
// It never returns raw token material.
func ReadUserID(authPath string) string {
	raw, err := os.ReadFile(authPath)
	if err != nil {
		return ""
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var data map[string]any
	if err := dec.Decode(&data); err != nil || data == nil {
		return ""
	}

	tok := tokenFromMapping(data)
	if uid := userIDFromMapping(data); uid != "" && uid != tok {
		return uid
	}
	if authInfo, ok := data["authInfo"].(map[string]any); ok {
		if uid := userIDFromMapping(authInfo); uid != "" && uid != tok {
			return uid
		}
	}
	if tok != "" {
		if sub := JWTSubject(tok); sub != "" && sub != tok {
			return sub
		}
	}
	return ""
}

func userIDFromMapping(data map[string]any) string {
	for _, key := range []string{"user_id", "userId", "sub", "email", "cachedEmail", "cursorAuth/cachedEmail"} {
		if v, ok := data[key]; ok {
			if s := stringifyUserID(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func stringifyUserID(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case json.Number:
		return strings.TrimSpace(val.String())
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	default:
		return ""
	}
}
