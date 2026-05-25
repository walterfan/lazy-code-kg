package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

func TestInsertEnrichmentIdempotentAndUpdatesSummary(t *testing.T) {
	db := openSQLiteForEnrichment(t)
	seedEntityForEnrichment(t, db, "entity-1")

	record := store.EnrichmentRecord{
		OwnerKind: "entity", OwnerID: "entity-1",
		Provider: "openai-compatible", Model: "gpt", PromptHash: "p1",
		ContentSHA256: "c1", Summary: "first summary", CreatedAt: time.Now().UTC(),
	}
	if err := db.InsertEnrichment(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	record.Summary = "second summary"
	record.ContentSHA256 = "c2"
	record.CreatedAt = record.CreatedAt.Add(time.Second)
	if err := db.InsertEnrichment(context.Background(), record); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := db.Raw().QueryRow(`SELECT COUNT(*) FROM enrichments WHERE owner_id='entity-1'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count=%d, want 1", count)
	}
	latest, err := db.LatestSummary(context.Background(), store.EnrichmentOwner{Kind: "entity", ID: "entity-1"})
	if err != nil {
		t.Fatal(err)
	}
	if latest != "second summary" {
		t.Fatalf("latest=%q", latest)
	}
	var entitySummary string
	if err := db.Raw().QueryRow(`SELECT summary FROM entities WHERE id='entity-1'`).Scan(&entitySummary); err != nil {
		t.Fatal(err)
	}
	if entitySummary != "second summary" {
		t.Fatalf("entity summary=%q", entitySummary)
	}
}

func TestEnrichmentPreservesPromptHistory(t *testing.T) {
	db := openSQLiteForEnrichment(t)
	seedEntityForEnrichment(t, db, "entity-1")
	now := time.Now().UTC()
	for _, record := range []store.EnrichmentRecord{
		{OwnerKind: "entity", OwnerID: "entity-1", Provider: "p", Model: "m", PromptHash: "prompt-a", ContentSHA256: "c", Summary: "old", CreatedAt: now},
		{OwnerKind: "entity", OwnerID: "entity-1", Provider: "p", Model: "m", PromptHash: "prompt-b", ContentSHA256: "c", Summary: "new", CreatedAt: now.Add(time.Second)},
	} {
		if err := db.InsertEnrichment(context.Background(), record); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.Raw().QueryRow(`SELECT COUNT(*) FROM enrichments WHERE owner_id='entity-1'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("count=%d, want 2", count)
	}
	latest, err := db.LatestSummary(context.Background(), store.EnrichmentOwner{Kind: "entity", ID: "entity-1"})
	if err != nil {
		t.Fatal(err)
	}
	if latest != "new" {
		t.Fatalf("latest=%q", latest)
	}
}

func TestGetEnrichment(t *testing.T) {
	db := openSQLiteForEnrichment(t)
	seedEntityForEnrichment(t, db, "entity-1")
	record := store.EnrichmentRecord{
		OwnerKind: "entity", OwnerID: "entity-1",
		Provider: "p", Model: "m", PromptHash: "h", ContentSHA256: "c", Summary: "s",
	}
	if err := db.InsertEnrichment(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	got, ok, err := db.GetEnrichment(context.Background(), store.EnrichmentOwner{Kind: "entity", ID: "entity-1"}, "p", "m", "h")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got.ContentSHA256 != "c" || got.Summary != "s" {
		t.Fatalf("got=%+v ok=%v", got, ok)
	}
}

func TestEntitySummaryUpdateRefreshesFTS(t *testing.T) {
	db := openSQLiteForEnrichment(t)
	seedEntityForEnrichment(t, db, "entity-1")
	if err := db.InsertEnrichment(context.Background(), store.EnrichmentRecord{
		OwnerKind: "entity", OwnerID: "entity-1",
		Provider: "p", Model: "m", PromptHash: "h", ContentSHA256: "c",
		Summary: "contains uniquellmtoken",
	}); err != nil {
		t.Fatal(err)
	}
	hits, err := db.SearchEntities(context.Background(), "r1", "uniquellmtoken", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Entity.ID != "entity-1" {
		t.Fatalf("hits=%+v", hits)
	}
}

func openSQLiteForEnrichment(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "enrichment.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func seedEntityForEnrichment(t *testing.T, db *DB, id string) {
	t.Helper()
	ctx := context.Background()
	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "repo", URL: "/tmp/repo"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := db.WriteFileBatch(ctx, store.FileBatch{
		File: store.FileSync{RepoID: "r1", RelPath: "a.go", Language: "go", ContentSHA256: "abc", SizeBytes: 1, Mtime: now, LastIndexedAt: now},
		Entities: []model.CodeEntity{{
			ID: id, RepoID: "r1", Type: model.EntityTypeFunction, Name: "A", FilePath: "a.go",
			Language: "go", StartLine: 1, EndLine: 2, Metadata: map[string]string{"qualified_name": "pkg.A"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
}
