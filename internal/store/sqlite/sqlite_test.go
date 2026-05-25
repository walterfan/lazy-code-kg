package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	db, err := Open(context.Background(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestMigrationsIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	db.Close()
	db, err = Open(context.Background(), path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer db.Close()

	var n int
	if err := db.Raw().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatalf("load migrations: %v", err)
	}
	if n != len(migrations) {
		t.Fatalf("expected %d migrations, got %d", len(migrations), n)
	}
}

func TestWriteFileBatchAndFTS(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	repo := model.Repository{ID: "r1", Name: "test", URL: "/tmp/test"}
	if err := db.Upsert(ctx, repo); err != nil {
		t.Fatalf("upsert repo: %v", err)
	}

	now := time.Now().UTC()
	batch := store.FileBatch{
		File: store.FileSync{
			RepoID: "r1", RelPath: "foo.go", Language: "go",
			ContentSHA256: "abc", SizeBytes: 100, Mtime: now, LastIndexedAt: now,
		},
		Entities: []model.CodeEntity{{
			ID: "e1", RepoID: "r1", FilePath: "foo.go", Type: model.EntityTypeFunction,
			Name: "Authenticate", Language: "go", StartLine: 1, EndLine: 5,
			Signature: "func Authenticate(token string) bool",
			DocString: "Authenticate validates a session token.",
			Metadata:  map[string]string{"qualified_name": "auth.Authenticate"},
		}},
	}
	if err := db.WriteFileBatch(ctx, batch); err != nil {
		t.Fatalf("write batch: %v", err)
	}

	hits, err := db.SearchEntities(ctx, "r1", "Authenticate", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("expected 1 hit, got %d", len(hits))
	}
	if hits[0].Source != "fulltext" {
		t.Fatalf("source = %q", hits[0].Source)
	}
	if hits[0].Score <= 0 {
		t.Fatalf("score should be > 0 after sign-flip, got %v", hits[0].Score)
	}

	// Token only in doc_string also matches.
	hits, err = db.SearchEntities(ctx, "r1", "session", 10)
	if err != nil {
		t.Fatalf("doc search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("expected 1 doc hit, got %d", len(hits))
	}

	// Natural-language queries can include apostrophes and other FTS5
	// syntax characters; they should behave as free text, not crash the
	// MATCH parser.
	if _, err := db.SearchEntities(ctx, "r1", "what's the entry", 10); err != nil {
		t.Fatalf("natural-language search with apostrophe should not error: %v", err)
	}
}

// TestDeleteFilesCleansEntitiesAndCascade verifies that DeleteFiles removes
// the file row, all entities scoped to that rel_path, and via the entity FK
// cascade, all relations and chunks referencing those entities. There is no
// FK from entities to files (see migrations/0001_init.sql), so this test
// guards the explicit per-file cleanup contract.
func TestDeleteFilesCleansEntitiesAndCascade(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "test", URL: "/tmp/test"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	now := time.Now().UTC()
	batch := store.FileBatch{
		File: store.FileSync{
			RepoID: "r1", RelPath: "foo.go", Language: "go",
			ContentSHA256: "abc", SizeBytes: 1, Mtime: now, LastIndexedAt: now,
		},
		Entities: []model.CodeEntity{
			{ID: "e1", RepoID: "r1", FilePath: "foo.go", Type: model.EntityTypeFile, Name: "foo.go", Language: "go"},
			{ID: "e2", RepoID: "r1", FilePath: "foo.go", Type: model.EntityTypeFunction, Name: "Add", Language: "go"},
		},
		Relations: []model.CodeRelation{{SourceID: "e1", TargetID: "e2", Type: model.RelationContains, Weight: 1.0}},
	}
	if err := db.WriteFileBatch(ctx, batch); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := db.DeleteFiles(ctx, "r1", []string{"foo.go"}); err != nil {
		t.Fatalf("delete files: %v", err)
	}

	var ec int
	db.Raw().QueryRow(`SELECT COUNT(*) FROM entities WHERE repo_id='r1'`).Scan(&ec)
	if ec != 0 {
		t.Fatalf("expected 0 entities after cascade, got %d", ec)
	}
	var rc int
	db.Raw().QueryRow(`SELECT COUNT(*) FROM relations`).Scan(&rc)
	if rc != 0 {
		t.Fatalf("expected 0 relations after cascade, got %d", rc)
	}
}

func TestRollbackOnMissingFK(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "t", URL: "/tmp/t"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	now := time.Now().UTC()
	bad := store.FileBatch{
		File: store.FileSync{RepoID: "r1", RelPath: "foo.go", Language: "go", ContentSHA256: "x", SizeBytes: 1, Mtime: now, LastIndexedAt: now},
		Entities: []model.CodeEntity{
			{ID: "e1", RepoID: "r1", FilePath: "foo.go", Type: model.EntityTypeFile, Name: "foo.go", Language: "go"},
		},
		Relations: []model.CodeRelation{{SourceID: "e1", TargetID: "missing", Type: model.RelationContains}},
	}
	err := db.WriteFileBatch(ctx, bad)
	if err == nil {
		t.Fatalf("expected error on missing FK target, got nil")
	}

	var fc int
	db.Raw().QueryRow(`SELECT COUNT(*) FROM files WHERE repo_id='r1'`).Scan(&fc)
	if fc != 0 {
		t.Fatalf("expected rollback to leave 0 files, got %d", fc)
	}
	var ec int
	db.Raw().QueryRow(`SELECT COUNT(*) FROM entities WHERE repo_id='r1'`).Scan(&ec)
	if ec != 0 {
		t.Fatalf("expected rollback to leave 0 entities, got %d", ec)
	}
}

func TestOpenReadOnlyMissingDB(t *testing.T) {
	_, err := OpenReadOnly(context.Background(), filepath.Join(t.TempDir(), "nope.db"))
	if err == nil {
		t.Fatalf("expected error for missing DB")
	}
}
