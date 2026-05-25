package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultDBPathUsesRepoHash(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/tmp/xdg")
	a, err := DefaultDBPath("/tmp/repo-A")
	if err != nil {
		t.Fatal(err)
	}
	b, err := DefaultDBPath("/tmp/repo-B")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a, "/tmp/xdg/codekg/") {
		t.Fatalf("a = %s", a)
	}
	if a == b {
		t.Fatalf("hashes should differ: %s == %s", a, b)
	}
}

func TestDefaultDBPathFallsBackToHomeCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "/tmp/fakehome")
	p, err := DefaultDBPath("/tmp/r")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p, "/tmp/fakehome/.cache/codekg/") {
		t.Fatalf("got %s", p)
	}
}

func TestLoadMissingConfigOK(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("missing config should not error: %v", err)
	}
	if cfg.Parser.MaxFileSizeKB == 0 {
		t.Fatalf("default max_file_size_kb not set")
	}
}

func TestLoadFromExplicitFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(path, []byte("database:\n  path: /tmp/x.db\nparser:\n  include_tests: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Path != "/tmp/x.db" {
		t.Fatalf("got %q", cfg.Database.Path)
	}
	if !cfg.Parser.IncludeTests {
		t.Fatalf("include_tests not loaded")
	}
}

func TestLoadEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(path, []byte("database:\n  path: /tmp/file.db\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEKG_DATABASE_PATH", "/tmp/env.db")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Path != "/tmp/env.db" {
		t.Fatalf("env should override file, got %q", cfg.Database.Path)
	}
}

func TestEmbeddingDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// Ensure no leakage from the host shell.
	t.Setenv("EMBEDDING_URL", "")
	t.Setenv("EMBEDDING_MODEL", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enrichment.Embedding.Provider != "openai-compatible" {
		t.Errorf("default provider = %q", cfg.Enrichment.Embedding.Provider)
	}
	if cfg.Enrichment.Embedding.APIKeyEnv != "EMBEDDING_API_KEY" {
		t.Errorf("default api_key_env = %q", cfg.Enrichment.Embedding.APIKeyEnv)
	}
	if cfg.Enrichment.Embedding.BatchSize != 64 {
		t.Errorf("default batch_size = %d", cfg.Enrichment.Embedding.BatchSize)
	}
}

func TestShorthandEnvFillsBlanks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// Clear any CODEKG_* leakage so the shorthand path is exercised.
	t.Setenv("CODEKG_ENRICHMENT_EMBEDDING_BASE_URL", "")
	t.Setenv("CODEKG_ENRICHMENT_EMBEDDING_MODEL", "")
	t.Setenv("CODEKG_ENRICHMENT_LLM_BASE_URL", "")
	t.Setenv("CODEKG_ENRICHMENT_LLM_MODEL", "")
	t.Setenv("CODEKG_ENRICHMENT_LLM_MAX_TOKENS", "")
	t.Setenv("CODEKG_ENRICHMENT_LLM_TEMPERATURE", "")
	t.Setenv("EMBEDDING_URL", "https://gateway.example/v1")
	t.Setenv("EMBEDDING_MODEL", "text-embedding-3-small")
	t.Setenv("LLM_BASE_URL", "https://gateway.example/v1")
	t.Setenv("LLM_MODEL", "claude-opus-4-6")
	t.Setenv("LLM_MAX_TOKEN", "200000")
	t.Setenv("LLM_TEMPERATURE", "0.9")

	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enrichment.Embedding.BaseURL != "https://gateway.example/v1" {
		t.Errorf("EMBEDDING_URL not honored: %q", cfg.Enrichment.Embedding.BaseURL)
	}
	if cfg.Enrichment.Embedding.Model != "text-embedding-3-small" {
		t.Errorf("EMBEDDING_MODEL not honored: %q", cfg.Enrichment.Embedding.Model)
	}
	if cfg.Enrichment.LLM.MaxTokens != 200000 {
		t.Errorf("LLM_MAX_TOKEN not honored: %d", cfg.Enrichment.LLM.MaxTokens)
	}
	if cfg.Enrichment.LLM.Temperature != 0.9 {
		t.Errorf("LLM_TEMPERATURE not honored: %v", cfg.Enrichment.LLM.Temperature)
	}
}

func TestCodekgEnvWinsOverShorthand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("EMBEDDING_URL", "https://shorthand.example/v1")
	t.Setenv("CODEKG_ENRICHMENT_EMBEDDING_BASE_URL", "https://codekg.example/v1")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enrichment.Embedding.BaseURL != "https://codekg.example/v1" {
		t.Errorf("CODEKG_* should win, got %q", cfg.Enrichment.Embedding.BaseURL)
	}
}

func TestResolveEmbeddingAPIKey(t *testing.T) {
	cfg := &Config{}
	cfg.Enrichment.Embedding.APIKeyEnv = "TEST_EMBEDDING_KEY_X1"
	t.Setenv("TEST_EMBEDDING_KEY_X1", "")
	if _, err := cfg.ResolveEmbeddingAPIKey(); err == nil {
		t.Fatal("expected error when env empty")
	}
	t.Setenv("TEST_EMBEDDING_KEY_X1", "sk-test")
	got, err := cfg.ResolveEmbeddingAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if got != "sk-test" {
		t.Fatalf("got %q", got)
	}
}
