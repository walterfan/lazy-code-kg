package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeEnv(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDotEnvBasicLines(t *testing.T) {
	path := writeEnv(t, `
# leading comment
KEY1=value1
KEY2="quoted value"
KEY3='single quoted'
export KEY4=exported

# blank lines and surrounding whitespace are fine
   KEY5=   spaced   
`)
	for _, k := range []string{"KEY1", "KEY2", "KEY3", "KEY4", "KEY5"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	var warn bytes.Buffer
	n, err := LoadDotEnv(path, &warn)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if n != 5 {
		t.Fatalf("loaded=%d, want 5", n)
	}
	checks := map[string]string{
		"KEY1": "value1",
		"KEY2": "quoted value",
		"KEY3": "single quoted",
		"KEY4": "exported",
		"KEY5": "spaced",
	}
	for k, want := range checks {
		if got := os.Getenv(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if warn.Len() != 0 {
		t.Errorf("expected no warnings, got %q", warn.String())
	}
}

func TestLoadDotEnvDoesNotOverwriteRealEnv(t *testing.T) {
	path := writeEnv(t, "EXISTS=from_dotenv\n")
	t.Setenv("EXISTS", "from_real_env")
	if _, err := LoadDotEnv(path, nil); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("EXISTS"); got != "from_real_env" {
		t.Fatalf("real env should win, got %q", got)
	}
}

func TestLoadDotEnvMissingFileIsNoOp(t *testing.T) {
	n, err := LoadDotEnv(filepath.Join(t.TempDir(), "nope"), nil)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if n != 0 {
		t.Fatalf("loaded=%d, want 0", n)
	}
}

func TestLoadDotEnvSkipsMalformedAndContinues(t *testing.T) {
	// Mirrors the user's actual .env line 10:
	//   SEARCH_BASE_URL="https://...   <-- unterminated quote
	path := writeEnv(t, `GOOD=ok
=missing_key
just_a_word_no_equals
SEARCH_BASE_URL="https://example.com/v1
ALSO_GOOD=fine
`)
	for _, k := range []string{"GOOD", "ALSO_GOOD", "SEARCH_BASE_URL"} {
		os.Unsetenv(k)
	}
	var warn bytes.Buffer
	n, err := LoadDotEnv(path, &warn)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// GOOD, SEARCH_BASE_URL (kept verbatim with the leading quote),
	// ALSO_GOOD load. The other two warn.
	if n != 3 {
		t.Fatalf("loaded=%d, want 3", n)
	}
	if os.Getenv("GOOD") != "ok" || os.Getenv("ALSO_GOOD") != "fine" {
		t.Errorf("good vars: GOOD=%q ALSO_GOOD=%q", os.Getenv("GOOD"), os.Getenv("ALSO_GOOD"))
	}
	if v := os.Getenv("SEARCH_BASE_URL"); v != `"https://example.com/v1` {
		t.Errorf("unterminated-quote value should be kept verbatim, got %q", v)
	}
	if !strings.Contains(warn.String(), "malformed") {
		t.Errorf("expected malformed warnings, got %q", warn.String())
	}
}

func TestParseDotEnvLineEdgeCases(t *testing.T) {
	cases := []struct {
		in       string
		ok       bool
		key, val string
	}{
		{"", false, "", ""},
		{"# comment", false, "", ""},
		{"   ", false, "", ""},
		{"KEY=", true, "KEY", ""},
		{"KEY=value", true, "KEY", "value"},
		{"KEY=val # trailing", true, "KEY", "val"},
		{`KEY="val # not a comment"`, true, "KEY", "val # not a comment"},
		{"export FOO=bar", true, "FOO", "bar"},
		{"=nothing", true, "", ""}, // ok=true with empty key signals warn
		{"123=numeric_key_invalid", true, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			k, v, ok := parseDotEnvLine(tc.in)
			if ok != tc.ok {
				t.Fatalf("ok=%v want %v", ok, tc.ok)
			}
			if k != tc.key {
				t.Errorf("key=%q want %q", k, tc.key)
			}
			if v != tc.val {
				t.Errorf("val=%q want %q", v, tc.val)
			}
		})
	}
}

func TestLoadWithEnvAutoDiscovery(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// t.Setenv with "" registers a cleanup that restores the prior value,
	// preventing the LoadDotEnv side-effect from leaking into other tests.
	t.Setenv("EMBEDDING_MODEL", "")
	t.Setenv("EMBEDDING_URL", "")
	t.Setenv("CODEKG_ENRICHMENT_EMBEDDING_MODEL", "")
	t.Setenv("CODEKG_ENRICHMENT_EMBEDDING_BASE_URL", "")
	os.Unsetenv("EMBEDDING_MODEL")
	os.Unsetenv("EMBEDDING_URL")
	os.Unsetenv("CODEKG_ENRICHMENT_EMBEDDING_MODEL")
	os.Unsetenv("CODEKG_ENRICHMENT_EMBEDDING_BASE_URL")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("EMBEDDING_MODEL=text-embedding-3-small\nEMBEDDING_URL=https://gw.example/v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Run from `dir` so auto-discovery picks up its .env.
	cwd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadWithEnv("", "")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Enrichment.Embedding.Model != "text-embedding-3-small" {
		t.Errorf("model = %q", cfg.Enrichment.Embedding.Model)
	}
	if cfg.Enrichment.Embedding.BaseURL != "https://gw.example/v1" {
		t.Errorf("base_url = %q", cfg.Enrichment.Embedding.BaseURL)
	}
}

func TestLoadWithEnvExplicitFileMustExist(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	_, err := LoadWithEnv("", filepath.Join(t.TempDir(), "absent.env"))
	if err == nil {
		t.Fatal("expected error when explicit env-file is missing")
	}
	if !strings.Contains(err.Error(), "env-file") {
		t.Errorf("error should mention env-file, got %v", err)
	}
}
