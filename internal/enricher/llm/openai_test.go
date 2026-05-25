package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOpenAICompatibleCompleteSuccess(t *testing.T) {
	var gotPath string
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "summarized"}}},
		})
	}))
	defer srv.Close()

	p := NewOpenAICompatible(Config{
		BaseURL:    srv.URL + "/v1",
		Model:      "gpt-test",
		APIKey:     "secret",
		MaxRetries: 1,
		Timeout:    time.Second,
	})
	got, err := p.Complete(context.Background(), Request{SystemPrompt: "sys", UserPrompt: "user"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "summarized" {
		t.Fatalf("got %q", got)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer secret" {
		t.Fatalf("auth header not sent")
	}
}

func TestOpenAICompatibleRetries429(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "ok"}}},
		})
	}))
	defer srv.Close()

	p := NewOpenAICompatible(Config{BaseURL: srv.URL, Model: "m", APIKey: "k", MaxRetries: 1, Timeout: time.Second})
	got, err := p.Complete(context.Background(), Request{SystemPrompt: "s", UserPrompt: "u"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "ok" || attempts != 2 {
		t.Fatalf("got=%q attempts=%d", got, attempts)
	}
}

func TestOpenAICompatibleFailFast4xx(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		http.Error(w, "bad", http.StatusBadRequest)
	}))
	defer srv.Close()

	p := NewOpenAICompatible(Config{BaseURL: srv.URL, Model: "m", APIKey: "k", MaxRetries: 3, Timeout: time.Second})
	if _, err := p.Complete(context.Background(), Request{SystemPrompt: "s", UserPrompt: "u"}); err == nil {
		t.Fatal("expected error")
	}
	if attempts != 1 {
		t.Fatalf("attempts=%d, want 1", attempts)
	}
}

func TestRedactHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "Bearer secret")
	h.Set("X-API-Key", "key")
	redacted := RedactHeaders(h)
	if redacted.Get("Authorization") != "REDACTED" || redacted.Get("X-API-Key") != "REDACTED" {
		t.Fatalf("headers not redacted: %+v", redacted)
	}
	if h.Get("Authorization") != "Bearer secret" {
		t.Fatalf("original header mutated")
	}
}
