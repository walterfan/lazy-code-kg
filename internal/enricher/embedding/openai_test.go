package embedding

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *OpenAICompatible) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := NewOpenAICompatible(Config{
		Provider:   "openai-compatible",
		BaseURL:    srv.URL,
		Model:      "text-embedding-3-small",
		APIKey:     "test-key",
		BatchSize:  2,
		MaxRetries: 3,
	})
	return srv, p
}

func TestEmbedHappyPath(t *testing.T) {
	_, p := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing/incorrect Authorization header: %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		var req embeddingsRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("bad request: %v", err)
		}
		values := map[string]float32{"a": 0.1, "b": 0.2, "c": 0.3}
		resp := embeddingsResponse{Model: req.Model}
		for i, input := range req.Input {
			value, ok := values[input]
			if !ok {
				t.Fatalf("unexpected input %q", input)
			}
			resp.Data = append(resp.Data, struct {
				Embedding []float32 `json:"embedding"`
				Index     int       `json:"index"`
			}{Embedding: []float32{value, 0.2, 0.3}, Index: i})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	out, err := p.Embed(context.Background(), []string{"a", "b", "c"})
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("got %d vectors, want 3", len(out))
	}
	if p.Dimension() != 3 {
		t.Errorf("dim = %d, want 3", p.Dimension())
	}
	if out[0][0] != 0.1 || out[1][0] != 0.2 || out[2][0] != 0.3 {
		t.Errorf("vector order wrong: %v", out)
	}
}

func TestEmbedRetryOn429(t *testing.T) {
	var calls atomic.Int32
	_, p := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(embeddingsResponse{
			Data: []struct {
				Embedding []float32 `json:"embedding"`
				Index     int       `json:"index"`
			}{{Embedding: []float32{1, 2}, Index: 0}},
		})
	})

	out, err := p.Embed(context.Background(), []string{"only"})
	if err != nil {
		t.Fatalf("expected eventual success, got %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("want 1 vector, got %d", len(out))
	}
	if calls.Load() != 3 {
		t.Errorf("expected 3 calls (2 retries + 1 success), got %d", calls.Load())
	}
}

func TestEmbedFailsFastOn4xx(t *testing.T) {
	var calls atomic.Int32
	_, p := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad input"}}`))
	})

	_, err := p.Embed(context.Background(), []string{"x"})
	if err == nil {
		t.Fatal("expected error on 400")
	}
	if calls.Load() != 1 {
		t.Errorf("expected 1 call (no retries on 4xx), got %d", calls.Load())
	}
}

func TestEmbedRespectsContextCancel(t *testing.T) {
	_, p := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	_, err := p.Embed(ctx, []string{"x"})
	if err == nil {
		t.Fatal("expected error on cancel")
	}
}

func TestEmbedBatching(t *testing.T) {
	var batchSizes []int
	var mu = make(chan struct{}, 1)
	mu <- struct{}{}
	_, p := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req embeddingsRequest
		_ = json.Unmarshal(body, &req)
		<-mu
		batchSizes = append(batchSizes, len(req.Input))
		mu <- struct{}{}
		resp := embeddingsResponse{}
		for i := range req.Input {
			resp.Data = append(resp.Data, struct {
				Embedding []float32 `json:"embedding"`
				Index     int       `json:"index"`
			}{Embedding: []float32{float32(i)}, Index: i})
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	out, err := p.Embed(context.Background(), []string{"a", "b", "c", "d", "e"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 5 {
		t.Fatalf("got %d, want 5", len(out))
	}
	// BatchSize=2 in test config -> [2,2,1].
	if len(batchSizes) != 3 || batchSizes[0] != 2 || batchSizes[1] != 2 || batchSizes[2] != 1 {
		t.Errorf("unexpected batching: %v", batchSizes)
	}
}

func TestConfigValidate(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want string
	}{
		{"missing all", Config{}, "provider is required"},
		{"missing key", Config{Provider: "p", BaseURL: "u", Model: "m"}, "API key is empty"},
		{"happy", Config{Provider: "p", BaseURL: "u", Model: "m", APIKey: "k"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.want == "" {
				if err != nil {
					t.Errorf("expected ok, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}
