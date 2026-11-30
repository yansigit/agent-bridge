package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"agent-bridge/internal/auth"
)

const configFileName = "config.json"

// AccountConfig holds local per-account CLI preferences.
type AccountConfig struct {
	MainAgent string `json:"main_agent,omitempty"`
}

// ConfigFile is the on-disk ~/.config/grokbot-go/config.json schema.
type ConfigFile struct {
	Accounts map[string]AccountConfig `json:"accounts,omitempty"`
}

// DefaultConfigPath returns ~/.config/grokbot-go/config.json.
func DefaultConfigPath() (string, error) {
	dir, err := auth.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configFileName), nil
}

func (o *Options) configPath() (string, error) {
	if p := strings.TrimSpace(o.ConfigPath); p != "" {
		return p, nil
	}
	return DefaultConfigPath()
}

func resolveAccountKey(opts Options) string {
	if acct := strings.TrimSpace(opts.Account); acct != "" {
		return acct
	}
	if env := strings.TrimSpace(os.Getenv("GROKBOT_AUTH_FILE")); env != "" {
		cleanEnv := filepath.Clean(env)
		if accPath, err := opts.accountsPath(); err == nil {
			if known, err := auth.KnownAccountsMap(accPath); err == nil {
				for _, name := range auth.SortedAccountNames(known) {
					if filepath.Clean(known[name]) == cleanEnv {
						return name
					}
				}
			}
		}
		sum := sha256.Sum256([]byte(cleanEnv))
		return "file:" + hex.EncodeToString(sum[:8])
	}
	return auth.DefaultMainAccountName
}

func loadConfigFile(path string) (ConfigFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ConfigFile{Accounts: make(map[string]AccountConfig)}, nil
		}
		return ConfigFile{}, fmt.Errorf("read config %s: %w", path, err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return ConfigFile{Accounts: make(map[string]AccountConfig)}, nil
	}
	var cfg ConfigFile
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ConfigFile{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Accounts == nil {
		cfg.Accounts = make(map[string]AccountConfig)
	}
	return cfg, nil
}

func saveConfigFile(path string, cfg ConfigFile) error {
	if cfg.Accounts == nil {
		cfg.Accounts = make(map[string]AccountConfig)
	}
	return writeAtomicJSON0600(path, cfg)
}

func getMainAgent(opts Options) (string, bool, error) {
	cfgPath, err := opts.configPath()
	if err != nil {
		return "", false, err
	}
	cfg, err := loadConfigFile(cfgPath)
	if err != nil {
		return "", false, err
	}
	acctKey := resolveAccountKey(opts)
	ac, ok := cfg.Accounts[acctKey]
	if !ok {
		return "", false, nil
	}
	name := strings.TrimSpace(ac.MainAgent)
	if name == "" {
		return "", false, nil
	}
	return name, true, nil
}

func setMainAgent(opts Options, agentName string) (accountKey, cfgPath string, err error) {
	trimmed := strings.TrimSpace(agentName)
	if trimmed == "" {
		return "", "", errors.New("agent name must not be empty")
	}
	cfgPath, err = opts.configPath()
	if err != nil {
		return "", "", err
	}
	cfg, err := loadConfigFile(cfgPath)
	if err != nil {
		return "", "", err
	}
	accountKey = resolveAccountKey(opts)
	ac := cfg.Accounts[accountKey]
	ac.MainAgent = trimmed
	cfg.Accounts[accountKey] = ac
	if err := saveConfigFile(cfgPath, cfg); err != nil {
		return "", "", err
	}
	return accountKey, cfgPath, nil
}

func resolveBotOrMain(opts Options, explicitBot string) (string, bool, error) {
	if b := strings.TrimSpace(explicitBot); b != "" {
		return b, true, nil
	}
	return getMainAgent(opts)
}

func sortedConfigAccountNames(accounts map[string]AccountConfig) []string {
	var rest []string
	var hasMain, hasSecond bool
	for name := range accounts {
		switch name {
		case auth.DefaultMainAccountName:
			hasMain = true
		case auth.DefaultSecondAccountName:
			hasSecond = true
		default:
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	out := make([]string, 0, len(accounts))
	if hasMain {
		out = append(out, auth.DefaultMainAccountName)
	}
	if hasSecond {
		out = append(out, auth.DefaultSecondAccountName)
	}
	out = append(out, rest...)
	return out
}
