package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"
)

// OpenAICompatible posts to {base_url}/embeddings using the OpenAI-style
// payload `{"model": ..., "input": [..]}`. It works against OpenAI itself
// and any gateway that mirrors the schema (e.g. the Zoom LLM gateway used
// in this project's .env).
type OpenAICompatible struct {
	cfg    Config
	client *http.Client

	mu  sync.RWMutex
	dim int // 0 until the first successful response
}

// NewOpenAICompatible constructs a provider with sane defaults. The HTTP
// client uses a 60s per-request timeout; whole-batch budgeting is the
// caller's responsibility through ctx.
func NewOpenAICompatible(cfg Config) *OpenAICompatible {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 64
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 3
	}
	return &OpenAICompatible{
		cfg:    cfg,
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

// Name returns the provider key persisted to storage.
func (p *OpenAICompatible) Name() string { return "openai-compatible" }

// Model returns the configured model identifier.
func (p *OpenAICompatible) Model() string { return p.cfg.Model }

// Dimension returns the dimension last seen in a response, or 0 if the
// provider hasn't been called yet.
func (p *OpenAICompatible) Dimension() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.dim
}

type embeddingsRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embeddingsResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
	Model string `json:"model"`
	Usage struct {
		PromptTokens int `json:"prompt_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

// Embed sends `inputs` to the configured endpoint and returns vectors in
// the same order. It batches at p.cfg.BatchSize and retries with
// exponential backoff on 429 / 5xx / network errors.
func (p *OpenAICompatible) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, ErrEmptyBatch
	}
	out := make([][]float32, 0, len(inputs))
	for start := 0; start < len(inputs); start += p.cfg.BatchSize {
		end := start + p.cfg.BatchSize
		if end > len(inputs) {
			end = len(inputs)
		}
		batch := inputs[start:end]
		vectors, err := p.embedOnce(ctx, batch)
		if err != nil {
			return nil, err
		}
		if len(vectors) != len(batch) {
			return nil, fmt.Errorf("embedding: provider returned %d vectors for %d inputs", len(vectors), len(batch))
		}
		out = append(out, vectors...)
	}
	return out, nil
}

// embedOnce handles a single sub-batch with retries. Order in the response
// is restored using the `index` field of each datum.
func (p *OpenAICompatible) embedOnce(ctx context.Context, batch []string) ([][]float32, error) {
	body, err := json.Marshal(embeddingsRequest{Model: p.cfg.Model, Input: batch})
	if err != nil {
		return nil, fmt.Errorf("embedding: marshal request: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt <= p.cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			if err := sleepBackoff(ctx, attempt); err != nil {
				return nil, err
			}
		}
		vectors, retryable, err := p.do(ctx, body)
		if err == nil {
			return vectors, nil
		}
		if !retryable {
			return nil, err
		}
		lastErr = err
	}
	return nil, fmt.Errorf("embedding: all %d retries exhausted: %w", p.cfg.MaxRetries, lastErr)
}

func (p *OpenAICompatible) do(ctx context.Context, body []byte) (vectors [][]float32, retryable bool, err error) {
	url := strings.TrimRight(p.cfg.BaseURL, "/") + "/embeddings"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, false, fmt.Errorf("embedding: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("embedding: HTTP error: %w", err)
	}
	defer resp.Body.Close()

	respBody, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, true, fmt.Errorf("embedding: read response: %w", readErr)
	}

	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return nil, true, fmt.Errorf("embedding: %s: %s", resp.Status, truncate(string(respBody), 200))
	case resp.StatusCode >= 400:
		return nil, false, fmt.Errorf("embedding: %s: %s", resp.Status, truncate(string(respBody), 200))
	}

	var parsed embeddingsResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, false, fmt.Errorf("embedding: parse response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, false, fmt.Errorf("embedding: provider error: %s", parsed.Error.Message)
	}
	if len(parsed.Data) == 0 {
		return nil, false, errors.New("embedding: provider returned no vectors")
	}

	// Restore order by `index`. OpenAI guarantees indices match request
	// order, but we don't trust gateways to pass that through verbatim.
	out := make([][]float32, len(parsed.Data))
	for _, d := range parsed.Data {
		if d.Index < 0 || d.Index >= len(out) {
			return nil, false, fmt.Errorf("embedding: bad index %d in response", d.Index)
		}
		out[d.Index] = d.Embedding
	}
	for i, v := range out {
		if v == nil {
			return nil, false, fmt.Errorf("embedding: missing vector at index %d", i)
		}
	}

	if len(out) > 0 && len(out[0]) > 0 {
		p.mu.Lock()
		if p.dim == 0 {
			p.dim = len(out[0])
		} else if p.dim != len(out[0]) {
			p.mu.Unlock()
			return nil, false, fmt.Errorf("embedding: provider returned dim %d but earlier responses had dim %d", len(out[0]), p.dim)
		}
		p.mu.Unlock()
	}
	return out, false, nil
}

// sleepBackoff returns ctx.Err() if the context expires during the wait.
// Backoff is exponential with jitter: 250ms, 500ms, 1s, 2s, 4s.
func sleepBackoff(ctx context.Context, attempt int) error {
	base := time.Duration(250*(1<<(attempt-1))) * time.Millisecond
	jitter := time.Duration(rand.Int63n(int64(base / 2)))
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(base + jitter):
		return nil
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
