// Package embedding hosts the EmbeddingProvider interface and concrete
// implementations used by `codekg embed` and the vector retriever. Today
// it ships an OpenAI-compatible HTTP client; other providers can be added
// behind the same interface without changing callers.
package embedding

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Provider abstracts the network embedding service. Implementations must
// be safe for concurrent use by a single embed run; we don't share a
// provider across goroutines today, but the contract leaves the door open.
type Provider interface {
	// Name returns a stable identifier used to key the (provider, model)
	// pair in storage, e.g. "openai-compatible".
	Name() string
	// Model returns the model identifier the provider was configured with.
	Model() string
	// Dimension returns the dimension of vectors this provider produces.
	// Implementations may return 0 before the first successful Embed call
	// — callers MUST treat 0 as "unknown, ask after first batch".
	Dimension() int
	// Embed returns one vector per input string in the same order. A
	// non-nil error means no batch progress was made.
	Embed(ctx context.Context, batch []string) ([][]float32, error)
}

// Config bundles the user-facing knobs. APIKey is read from os.Getenv
// at the call site, never stored on disk or in logs.
type Config struct {
	Provider   string // "openai-compatible"
	BaseURL    string // e.g. https://llm-gateway.example/v1
	Model      string // e.g. text-embedding-3-small
	APIKey     string // resolved from env var
	BatchSize  int    // default 64
	MaxRetries int    // default 3
}

// Validate returns an actionable error if Config is unusable.
func (c Config) Validate() error {
	var problems []string
	if strings.TrimSpace(c.Provider) == "" {
		problems = append(problems, "provider is required")
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		problems = append(problems, "base_url is required")
	}
	if strings.TrimSpace(c.Model) == "" {
		problems = append(problems, "model is required")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		problems = append(problems, "API key is empty (check your api_key_env value points at a non-empty env var)")
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("embedding config invalid: %s", strings.Join(problems, "; "))
}

// New constructs a provider from Config. Today only the OpenAI-compatible
// provider is supported; future providers register here.
func New(cfg Config) (Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "", "openai-compatible", "openai":
		return NewOpenAICompatible(cfg), nil
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q (supported: openai-compatible)", cfg.Provider)
	}
}

// ErrEmptyBatch is returned when Embed is called with no inputs.
var ErrEmptyBatch = errors.New("embedding: empty batch")
