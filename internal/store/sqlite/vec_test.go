package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

func openVecTestDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	db, err := Open(context.Background(), filepath.Join(dir, "vec.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestVecCheckExtensionLoaded(t *testing.T) {
	db := openVecTestDB(t)
	v, err := db.VecCheck(context.Background())
	if err != nil {
		t.Fatalf("vec_version: %v", err)
	}
	if !strings.HasPrefix(v, "v") {
		t.Errorf("unexpected version: %q", v)
	}
}

func TestEnsureModelTableIdempotentAndDimensionGuard(t *testing.T) {
	db := openVecTestDB(t)
	ctx := context.Background()

	name1, err := db.EnsureModelTable(ctx, "openai-compatible", "text-embedding-3-small", 4)
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	name2, err := db.EnsureModelTable(ctx, "openai-compatible", "text-embedding-3-small", 4)
	if err != nil {
		t.Fatalf("re-create same dim: %v", err)
	}
	if name1 != name2 {
		t.Fatalf("table name should be deterministic, got %s vs %s", name1, name2)
	}

	// Dimension mismatch must error with an actionable message.
	_, err = db.EnsureModelTable(ctx, "openai-compatible", "text-embedding-3-small", 8)
	if err == nil || !strings.Contains(err.Error(), "dimension") {
		t.Fatalf("expected dimension mismatch error, got %v", err)
	}
}

func TestInsertAndSearchVectorEndToEnd(t *testing.T) {
	db := openVecTestDB(t)
	ctx := context.Background()

	// Seed: one repo, one entity, one chunk.
	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "t", URL: "/tmp/t"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	batch := store.FileBatch{
		File: store.FileSync{RepoID: "r1", RelPath: "a.go", Language: "go", ContentSHA256: "x", SizeBytes: 1, Mtime: now, LastIndexedAt: now},
		Entities: []model.CodeEntity{
			{ID: "e1", RepoID: "r1", FilePath: "a.go", Type: model.EntityTypeFunction, Name: "Foo", Language: "go", StartLine: 1, EndLine: 2, Metadata: map[string]string{"qualified_name": "a.Foo"}},
		},
		Chunks: []model.CodeChunk{{ID: "c1", EntityID: "e1", ChunkIndex: 0, Content: "func Foo() {}"}},
	}
	if err := db.WriteFileBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}

	// Insert two vectors against an explicit (provider, model).
	tableName, err := db.EnsureModelTable(ctx, "openai-compatible", "text-embedding-3-small", 3)
	if err != nil {
		t.Fatal(err)
	}
	hit, err := db.InsertChunkVector(ctx, store.VectorInsert{
		ChunkID: "c1", VecTable: tableName, Provider: "openai-compatible", Model: "text-embedding-3-small",
		Dimension: 3, Vector: []float32{0.1, 0.2, 0.3}, ContentSHA256: "sha-c1",
	})
	if err != nil || hit {
		t.Fatalf("first insert: hit=%v err=%v", hit, err)
	}
	// Same content_sha256 -> hit=true (no-op).
	hit, err = db.InsertChunkVector(ctx, store.VectorInsert{
		ChunkID: "c1", VecTable: tableName, Provider: "openai-compatible", Model: "text-embedding-3-small",
		Dimension: 3, Vector: []float32{0.1, 0.2, 0.3}, ContentSHA256: "sha-c1",
	})
	if err != nil {
		t.Fatalf("dedupe insert: %v", err)
	}
	if !hit {
		t.Fatal("expected hit=true on idempotent re-insert")
	}

	// KNN should return our chunk's entity.
	hits, err := db.SearchVector(ctx, "r1", store.VectorQuery{
		VecTable: tableName, QueryVector: []float32{0.1, 0.2, 0.3}, Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Entity.ID != "e1" {
		t.Fatalf("unexpected hits: %+v", hits)
	}
	if hits[0].Source != "vector" {
		t.Errorf("source should be 'vector', got %q", hits[0].Source)
	}
}

func TestLookupVecTableMissingReturnsActionable(t *testing.T) {
	db := openVecTestDB(t)
	_, _, err := db.LookupVecTable(context.Background(), "openai-compatible", "nope")
	if err == nil || !strings.Contains(err.Error(), "no embeddings exist") {
		t.Fatalf("expected actionable error, got %v", err)
	}
	if !strings.Contains(err.Error(), "codekg embed") {
		t.Errorf("error should suggest `codekg embed`, got %v", err)
	}
}

func TestListChunksWithoutEmbeddingFiltersOnProviderModel(t *testing.T) {
	db := openVecTestDB(t)
	ctx := context.Background()

	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "t", URL: "/tmp/t"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	batch := store.FileBatch{
		File: store.FileSync{RepoID: "r1", RelPath: "a.go", Language: "go", ContentSHA256: "x", SizeBytes: 1, Mtime: now, LastIndexedAt: now},
		Entities: []model.CodeEntity{
			{ID: "e1", RepoID: "r1", FilePath: "a.go", Type: model.EntityTypeFunction, Name: "Foo", Language: "go", Metadata: map[string]string{}},
		},
		Chunks: []model.CodeChunk{
			{ID: "c1", EntityID: "e1", ChunkIndex: 0, Content: "first"},
			{ID: "c2", EntityID: "e1", ChunkIndex: 1, Content: "second"},
		},
	}
	if err := db.WriteFileBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}

	pending, err := db.ListChunksWithoutEmbedding(ctx, "r1", "openai-compatible", "text-embedding-3-small", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 {
		t.Fatalf("expected 2 pending, got %d", len(pending))
	}

	// After embedding c1, only c2 is pending.
	tableName, _ := db.EnsureModelTable(ctx, "openai-compatible", "text-embedding-3-small", 3)
	if _, err := db.InsertChunkVector(ctx, store.VectorInsert{
		ChunkID: "c1", VecTable: tableName, Provider: "openai-compatible", Model: "text-embedding-3-small",
		Dimension: 3, Vector: []float32{1, 2, 3}, ContentSHA256: pending[0].ContentSHA256,
	}); err != nil {
		t.Fatal(err)
	}
	pending2, err := db.ListChunksWithoutEmbedding(ctx, "r1", "openai-compatible", "text-embedding-3-small", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending2) != 1 || pending2[0].ChunkID != "c2" {
		t.Fatalf("expected only c2 pending, got %+v", pending2)
	}

	// Different model -> both still pending.
	pending3, err := db.ListChunksWithoutEmbedding(ctx, "r1", "openai-compatible", "other-model", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending3) != 2 {
		t.Fatalf("expected 2 pending for new model, got %d", len(pending3))
	}
}
