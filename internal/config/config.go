// Package config loads codekg's layered configuration: defaults < file <
// CODEKG_* env < CLI flags. The default DB path resolves to
// $XDG_CACHE_HOME/codekg/<repo-hash>.db (or $HOME/.cache/codekg/...) when
// no explicit --db is given.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/viper"
)

// Config holds all runtime knobs honored by codekg.
type Config struct {
	Database struct {
		Path string `mapstructure:"path"`
	} `mapstructure:"database"`

	Parser struct {
		Exclude       []string `mapstructure:"exclude"`
		MaxFileSizeKB int64    `mapstructure:"max_file_size_kb"`
		IncludeTests  bool     `mapstructure:"include_tests"`
		IncludeBody   bool     `mapstructure:"include_body"`
	} `mapstructure:"parser"`

	Enrichment EnrichmentConfig `mapstructure:"enrichment"`
}

// EnrichmentConfig groups external-API-backed features.
type EnrichmentConfig struct {
	LLM       LLMConfig       `mapstructure:"llm"`
	Embedding EmbeddingConfig `mapstructure:"embedding"`
	Privacy   PrivacyConfig   `mapstructure:"privacy"`
}

// LLMConfig drives the codekg-llm-enrichment path.
type LLMConfig struct {
	Provider           string  `mapstructure:"provider"`
	BaseURL            string  `mapstructure:"base_url"`
	Model              string  `mapstructure:"model"`
	APIKeyEnv          string  `mapstructure:"api_key_env"`
	Command            string  `mapstructure:"command"`
	MaxTokens          int     `mapstructure:"max_tokens"`
	Temperature        float64 `mapstructure:"temperature"`
	SystemPromptPath   string  `mapstructure:"system_prompt_path"`
	UserPromptTemplate string  `mapstructure:"user_prompt_template"`
	BatchSize          int     `mapstructure:"batch_size"`
	MaxRetries         int     `mapstructure:"max_retries"`
}

// EmbeddingConfig drives the codekg-vector-embeddings path.
//
// APIKeyEnv names an environment variable to read at runtime. Putting the
// secret directly in YAML is unsupported by design — this guarantees the
// key never lands in version control, logs, or shell history.
type EmbeddingConfig struct {
	Provider   string `mapstructure:"provider"`
	BaseURL    string `mapstructure:"base_url"`
	Model      string `mapstructure:"model"`
	APIKeyEnv  string `mapstructure:"api_key_env"`
	BatchSize  int    `mapstructure:"batch_size"`
	MaxRetries int    `mapstructure:"max_retries"`
}

// PrivacyConfig controls content that may be indexed locally but not sent to
// external enrichment providers.
type PrivacyConfig struct {
	DenyPaths []string `mapstructure:"deny_paths"`
}

// Load reads config in this order: defaults < ~/.config/codekg/config.yaml
// (or --config path) < .env file (if found) < CODEKG_* env vars <
// shorthand env vars (EMBEDDING_URL / EMBEDDING_MODEL / LLM_BASE_URL /
// etc., honored as a convenience for users with an existing .env). CLI
// flag overrides happen at the command layer after Load returns.
//
// .env loading: if envFile is set, that exact path is loaded; missing is
// an error. If envFile is empty, ./.env is auto-loaded when present and
// silently skipped otherwise. .env never overwrites a real env var.
func Load(configFile string) (*Config, error) {
	return LoadWithEnv(configFile, "")
}

// LoadWithEnv is Load with an explicit .env file path. Pass "" to use
// auto-discovery (./.env). Pass a path to require that specific file —
// missing is an error in that case.
func LoadWithEnv(configFile, envFile string) (*Config, error) {
	if err := loadEnvFile(envFile); err != nil {
		return nil, err
	}
	v := viper.New()
	v.SetEnvPrefix("CODEKG")
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Defaults.
	v.SetDefault("parser.exclude", []string{})
	v.SetDefault("parser.max_file_size_kb", int64(1024))
	v.SetDefault("parser.include_tests", false)
	v.SetDefault("parser.include_body", false)

	v.SetDefault("enrichment.embedding.provider", "openai-compatible")
	v.SetDefault("enrichment.embedding.api_key_env", "EMBEDDING_API_KEY")
	v.SetDefault("enrichment.embedding.batch_size", 64)
	v.SetDefault("enrichment.embedding.max_retries", 3)

	v.SetDefault("enrichment.llm.provider", "openai-compatible")
	v.SetDefault("enrichment.llm.api_key_env", "LLM_API_KEY")
	v.SetDefault("enrichment.llm.batch_size", 1)
	v.SetDefault("enrichment.llm.max_retries", 3)
	v.SetDefault("enrichment.privacy.deny_paths", []string{"**/secrets/**", "**/*.pem", "**/*.key", "**/.env*"})

	if err := bindEnvKeys(v); err != nil {
		return nil, err
	}

	if configFile != "" {
		v.SetConfigFile(configFile)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config %s: %w", configFile, err)
		}
	} else {
		// Try the default path; missing is not an error.
		home, err := os.UserConfigDir()
		if err == nil {
			defPath := filepath.Join(home, "codekg", "config.yaml")
			if _, err := os.Stat(defPath); err == nil {
				v.SetConfigFile(defPath)
				if err := v.ReadInConfig(); err != nil {
					return nil, fmt.Errorf("read default config %s: %w", defPath, err)
				}
			}
		}
	}

	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	applyShorthandEnv(cfg)
	return cfg, nil
}

func bindEnvKeys(v *viper.Viper) error {
	keys := []string{
		"database.path",
		"parser.exclude",
		"parser.max_file_size_kb",
		"parser.include_tests",
		"parser.include_body",
		"enrichment.llm.provider",
		"enrichment.llm.base_url",
		"enrichment.llm.model",
		"enrichment.llm.api_key_env",
		"enrichment.llm.command",
		"enrichment.llm.max_tokens",
		"enrichment.llm.temperature",
		"enrichment.llm.system_prompt_path",
		"enrichment.llm.user_prompt_template",
		"enrichment.llm.batch_size",
		"enrichment.llm.max_retries",
		"enrichment.privacy.deny_paths",
		"enrichment.embedding.provider",
		"enrichment.embedding.base_url",
		"enrichment.embedding.model",
		"enrichment.embedding.api_key_env",
		"enrichment.embedding.batch_size",
		"enrichment.embedding.max_retries",
	}
	for _, key := range keys {
		if err := v.BindEnv(key); err != nil {
			return fmt.Errorf("bind env %s: %w", key, err)
		}
	}
	return nil
}

// loadEnvFile drives .env loading per the policy documented on
// LoadWithEnv. Warnings about malformed lines go to stderr.
func loadEnvFile(envFile string) error {
	if envFile != "" {
		if _, err := os.Stat(envFile); err != nil {
			return fmt.Errorf("env-file %s: %w", envFile, err)
		}
		_, err := LoadDotEnv(envFile, os.Stderr)
		return err
	}
	// Auto-discovery: ./.env in the current working directory only.
	// We deliberately do NOT walk parent directories — surprising and
	// can pick up an unrelated team .env from a higher repo.
	if _, err := os.Stat(".env"); err != nil {
		return nil
	}
	_, err := LoadDotEnv(".env", os.Stderr)
	return err
}

// applyShorthandEnv lets users keep an existing .env that uses the
// EMBEDDING_URL / EMBEDDING_MODEL / LLM_BASE_URL convention instead of
// CODEKG_ENRICHMENT_EMBEDDING_BASE_URL. Values from CODEKG_* env / config
// file already loaded by viper still win — we only fill in fields that
// are still empty.
func applyShorthandEnv(cfg *Config) {
	if cfg.Enrichment.Embedding.BaseURL == "" {
		if v := os.Getenv("EMBEDDING_URL"); v != "" {
			cfg.Enrichment.Embedding.BaseURL = v
		}
	}
	if cfg.Enrichment.Embedding.Model == "" {
		if v := os.Getenv("EMBEDDING_MODEL"); v != "" {
			cfg.Enrichment.Embedding.Model = v
		}
	}
	if cfg.Enrichment.LLM.BaseURL == "" {
		if v := os.Getenv("LLM_BASE_URL"); v != "" {
			cfg.Enrichment.LLM.BaseURL = v
		}
	}
	if cfg.Enrichment.LLM.Model == "" {
		if v := os.Getenv("LLM_MODEL"); v != "" {
			cfg.Enrichment.LLM.Model = v
		}
	}
	if cfg.Enrichment.LLM.MaxTokens == 0 {
		if v := os.Getenv("LLM_MAX_TOKEN"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				cfg.Enrichment.LLM.MaxTokens = n
			}
		}
	}
	if cfg.Enrichment.LLM.Temperature == 0 {
		if v := os.Getenv("LLM_TEMPERATURE"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				cfg.Enrichment.LLM.Temperature = f
			}
		}
	}
	if cfg.Enrichment.LLM.MaxRetries == 0 {
		if v := os.Getenv("LLM_MAX_RETRIES"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				cfg.Enrichment.LLM.MaxRetries = n
			}
		}
	}
	if cfg.Enrichment.LLM.Command == "" {
		if v := os.Getenv("LLM_COMMAND"); v != "" {
			cfg.Enrichment.LLM.Command = v
		}
	}
}

// ResolveEmbeddingAPIKey looks up the API key from the env var named in
// cfg.Enrichment.Embedding.APIKeyEnv. Returns an actionable error when
// the env var is unset or empty. The key itself is never logged.
func (c *Config) ResolveEmbeddingAPIKey() (string, error) {
	envName := strings.TrimSpace(c.Enrichment.Embedding.APIKeyEnv)
	if envName == "" {
		envName = "EMBEDDING_API_KEY"
	}
	v := strings.TrimSpace(os.Getenv(envName))
	if v == "" {
		return "", fmt.Errorf("environment variable %s is empty; set it (or change enrichment.embedding.api_key_env in config) before running `codekg embed`", envName)
	}
	return v, nil
}

// ResolveLLMAPIKey looks up the API key from the env var named in
// cfg.Enrichment.LLM.APIKeyEnv. The key itself is never logged.
func (c *Config) ResolveLLMAPIKey() (string, error) {
	envName := strings.TrimSpace(c.Enrichment.LLM.APIKeyEnv)
	if envName == "" {
		envName = "LLM_API_KEY"
	}
	v := strings.TrimSpace(os.Getenv(envName))
	if v == "" {
		return "", fmt.Errorf("environment variable %s is empty; set it (or change enrichment.llm.api_key_env in config) before running `codekg enrich`", envName)
	}
	return v, nil
}

// DefaultDBPath returns $XDG_CACHE_HOME/codekg/<repo-hash>.db, falling back
// to $HOME/.cache/codekg/... when XDG_CACHE_HOME is unset. repoAbsPath is
// hashed so each indexed repository gets its own database.
func DefaultDBPath(repoAbsPath string) (string, error) {
	cleanRepo := filepath.Clean(repoAbsPath)
	sum := sha256.Sum256([]byte(cleanRepo))
	hash := hex.EncodeToString(sum[:])[:12]

	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		cache = filepath.Join(home, ".cache")
	}
	return filepath.Join(cache, "codekg", hash+".db"), nil
}
