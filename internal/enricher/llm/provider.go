// Package llm contains LLM provider interfaces and implementations for
// opt-in code summary enrichment.
package llm

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Provider is the minimal chat-completion surface needed by codekg enrich.
type Provider interface {
	Name() string
	Model() string
	Complete(ctx context.Context, req Request) (string, error)
}

// Request is one summarization request.
type Request struct {
	SystemPrompt string
	UserPrompt   string
	MaxTokens    int
	Temperature  float64
}

// Config constructs an LLM provider without embedding secrets into persisted
// config files. APIKey is resolved from Config.ResolveLLMAPIKey at runtime.
type Config struct {
	Provider    string
	BaseURL     string
	Model       string
	APIKey      string
	Command     string
	MaxTokens   int
	Temperature float64
	MaxRetries  int
	Timeout     time.Duration
}

// Validate returns a normalized copy of cfg or an actionable error.
func (c Config) Validate() (Config, error) {
	c.Provider = strings.TrimSpace(c.Provider)
	if c.Provider == "" {
		c.Provider = "openai-compatible"
	}
	if c.Provider == "codex-cli" {
		if strings.TrimSpace(c.Command) == "" {
			c.Command = "codex"
		}
		if c.Timeout <= 0 {
			c.Timeout = 60 * time.Second
		}
		return c, nil
	}
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.BaseURL == "" {
		return c, fmt.Errorf("llm: base_url is required")
	}
	c.Model = strings.TrimSpace(c.Model)
	if c.Model == "" {
		return c, fmt.Errorf("llm: model is required")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return c, fmt.Errorf("llm: API key is required")
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = 256
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = 3
	}
	if c.Timeout <= 0 {
		c.Timeout = 60 * time.Second
	}
	return c, nil
}

// New returns the configured provider implementation.
func New(cfg Config) (Provider, error) {
	normalized, err := cfg.Validate()
	if err != nil {
		return nil, err
	}
	switch normalized.Provider {
	case "openai-compatible":
		return NewOpenAICompatible(normalized), nil
	case "codex-cli":
		return NewCodexCLI(normalized), nil
	default:
		return nil, fmt.Errorf("llm: unsupported provider %q", normalized.Provider)
	}
}
