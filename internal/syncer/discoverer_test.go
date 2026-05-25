package syncer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWalkDiscovererBasics(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.go":        "package x",
		"b/c.go":      "package y",
		"b/c_test.go": "package y",
		"vendor/x.go": "package z",
		"README.md":   "ignored",
	})
	// Add a .gitignore that excludes vendor/.
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("vendor/\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	d := WalkDiscoverer{}
	got, err := d.Discover(context.Background(), dir, DiscoverOptions{Languages: []string{"go"}})
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	want := []string{"a.go", "b/c.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("walk got %v, want %v", got, want)
	}
}

func TestRipgrepWalkParity(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("rg not installed")
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.go":             "package x",
		"sub/b.go":         "package y",
		"sub/b_test.go":    "package y",
		"deep/nested/c.go": "package z",
	})

	opts := DiscoverOptions{Languages: []string{"go"}, IncludeTests: false}
	walk, err := WalkDiscoverer{}.Discover(context.Background(), dir, opts)
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	rg, err := RipgrepDiscoverer{}.Discover(context.Background(), dir, opts)
	if err != nil {
		t.Fatalf("rg: %v", err)
	}
	if !reflect.DeepEqual(walk, rg) {
		t.Fatalf("parity mismatch:\n walk=%v\n rg  =%v", walk, rg)
	}
}

func TestExcludeGlobs(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.go":             "package x",
		"generated/big.go": "package gen",
	})
	got, _ := WalkDiscoverer{}.Discover(context.Background(), dir, DiscoverOptions{
		Languages:    []string{"go"},
		ExcludePaths: []string{"generated/**"},
	})
	want := []string{"a.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMaxFileSize(t *testing.T) {
	dir := t.TempDir()
	big := make([]byte, 5000)
	for i := range big {
		big[i] = 'a'
	}
	writeFiles(t, dir, map[string]string{
		"small.go": "package x",
		"big.go":   "package y\n" + string(big),
	})
	got, _ := WalkDiscoverer{}.Discover(context.Background(), dir, DiscoverOptions{
		Languages:   []string{"go"},
		MaxFileSize: 1000,
	})
	want := []string{"small.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDetectFallsBackToWalkWhenNoRg(t *testing.T) {
	// Force PATH to not contain rg by setting an empty PATH.
	t.Setenv("PATH", "")
	d := Detect(context.Background())
	if d.Name() != "walk" {
		t.Fatalf("expected walk, got %s", d.Name())
	}
}
