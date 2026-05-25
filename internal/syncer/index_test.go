package syncer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

func TestIndexEndToEndIncremental(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc Foo() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "extra.go"), []byte("package main\nfunc Bar() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	svc := &IndexService{
		Discoverer: WalkDiscoverer{},
		Store:      db,
		Reporter:   NoopReporter{},
	}
	req := IndexRequest{RepoAbsPath: repo, Discover: DiscoverOptions{Languages: []string{"go"}}}

	first, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if first.Files != 2 || first.Added != 2 || first.Changed != 0 || first.Removed != 0 {
		t.Fatalf("first run summary unexpected: %+v", first)
	}
	if first.Entities < 4 { // 2 files + 2 funcs minimum
		t.Fatalf("expected >=4 entities, got %d", first.Entities)
	}

	// Re-run with no changes → all unchanged.
	second, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if second.Added != 0 || second.Changed != 0 || second.Removed != 0 {
		t.Fatalf("incremental no-op failed: %+v", second)
	}
	if second.Unchanged != 2 {
		t.Fatalf("expected 2 unchanged, got %d", second.Unchanged)
	}

	// Modify one file, remove the other.
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc Foo() { println(\"hi\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "extra.go")); err != nil {
		t.Fatal(err)
	}

	third, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if third.Changed != 1 {
		t.Fatalf("expected changed=1, got %+v", third)
	}
	if third.Removed != 1 {
		t.Fatalf("expected removed=1, got %+v", third)
	}
}

func TestIndexRejectsMissingPath(t *testing.T) {
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := &IndexService{Discoverer: WalkDiscoverer{}, Store: db}
	_, err = svc.Run(context.Background(), IndexRequest{RepoAbsPath: "/no/such/path/codekg-test"})
	if err == nil {
		t.Fatalf("expected error for missing path")
	}
}

func TestIndexRejectsFile(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "f.go")
	if err := os.WriteFile(tmp, []byte("package x"), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := &IndexService{Discoverer: WalkDiscoverer{}, Store: db}
	_, err = svc.Run(context.Background(), IndexRequest{RepoAbsPath: tmp})
	if err == nil {
		t.Fatalf("expected error for non-directory")
	}
}

func TestFormatSummaryStable(t *testing.T) {
	got := FormatSummary(Summary{Files: 3, Added: 1, Changed: 1, Removed: 0, Unchanged: 1, Entities: 12, Relations: 5, Chunks: 0, ParseErrors: 0})
	want := "index_summary files=3 added=1 changed=1 removed=0 unchanged=1 entities=12 relations=5 chunks=0 parse_errors=0 unsupported=0"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
