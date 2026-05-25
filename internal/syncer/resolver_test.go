package syncer

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

func openResolverDB(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "resolver.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func seedResolverBatch(t *testing.T, db *sqlite.DB, unresolved []model.UnresolvedRelation, targets ...model.CodeEntity) {
	t.Helper()
	ctx := context.Background()
	if err := db.Upsert(ctx, model.Repository{ID: "r1", Name: "repo", URL: "/tmp/repo"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	entities := []model.CodeEntity{{
		ID: "src", RepoID: "r1", FilePath: "src.go", Type: model.EntityTypeFunction,
		Name: "Source", Language: "go", StartLine: 1, EndLine: 3,
		Metadata: map[string]string{"qualified_name": "pkg.Source"},
	}}
	entities = append(entities, targets...)
	if err := db.WriteFileBatch(ctx, store.FileBatch{
		File:                store.FileSync{RepoID: "r1", RelPath: "src.go", Language: "go", ContentSHA256: "abc", SizeBytes: 1, Mtime: now, LastIndexedAt: now},
		Entities:            entities,
		UnresolvedRelations: unresolved,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestResolverSingleMatch(t *testing.T) {
	db := openResolverDB(t)
	rel := model.UnresolvedRelation{SourceID: "src", TargetName: "Target", TargetQualified: "pkg.Target", Type: model.RelationCalls}
	seedResolverBatch(t, db, []model.UnresolvedRelation{rel},
		model.CodeEntity{ID: "target", RepoID: "r1", FilePath: "target.go", Type: model.EntityTypeFunction, Name: "Target", Language: "go", Metadata: map[string]string{"qualified_name": "pkg.Target"}},
	)

	sum, err := (&Resolver{Store: db}).Resolve(context.Background(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	if sum.ResolvedEdges != 1 || sum.UnresolvedRelations != 0 {
		t.Fatalf("summary = %+v", sum)
	}
	var weight float64
	if err := db.Raw().QueryRow(`SELECT weight FROM relations WHERE source_id='src' AND target_id='target' AND type='CALLS'`).Scan(&weight); err != nil {
		t.Fatal(err)
	}
	if weight != 1.0 {
		t.Fatalf("weight = %v, want 1", weight)
	}
}

func TestResolverMultipleMatchesSplitWeight(t *testing.T) {
	db := openResolverDB(t)
	rel := model.UnresolvedRelation{SourceID: "src", TargetName: "Target", Type: model.RelationCalls}
	seedResolverBatch(t, db, []model.UnresolvedRelation{rel},
		model.CodeEntity{ID: "target1", RepoID: "r1", FilePath: "a.go", Type: model.EntityTypeFunction, Name: "Target", Language: "go", Metadata: map[string]string{"qualified_name": "a.Target"}},
		model.CodeEntity{ID: "target2", RepoID: "r1", FilePath: "b.go", Type: model.EntityTypeFunction, Name: "Target", Language: "go", Metadata: map[string]string{"qualified_name": "b.Target"}},
	)

	sum, err := (&Resolver{Store: db}).Resolve(context.Background(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	if sum.ResolvedEdges != 2 || sum.UnresolvedRelations != 0 {
		t.Fatalf("summary = %+v", sum)
	}
	rows, err := db.Raw().Query(`SELECT weight FROM relations WHERE source_id='src' AND type='CALLS' ORDER BY target_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var weight float64
		if err := rows.Scan(&weight); err != nil {
			t.Fatal(err)
		}
		if weight != 0.5 {
			t.Fatalf("weight = %v, want .5", weight)
		}
	}
}

func TestResolverNoMatchPreservesRow(t *testing.T) {
	db := openResolverDB(t)
	rel := model.UnresolvedRelation{SourceID: "src", TargetName: "Missing", Type: model.RelationCalls}
	seedResolverBatch(t, db, []model.UnresolvedRelation{rel})

	sum, err := (&Resolver{Store: db}).Resolve(context.Background(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	if sum.ResolvedEdges != 0 || sum.UnresolvedRelations != 1 {
		t.Fatalf("summary = %+v", sum)
	}
}

func TestResolverIdempotentReResolve(t *testing.T) {
	db := openResolverDB(t)
	rel := model.UnresolvedRelation{SourceID: "src", TargetName: "Target", TargetQualified: "pkg.Target", Type: model.RelationCalls}
	seedResolverBatch(t, db, []model.UnresolvedRelation{rel},
		model.CodeEntity{ID: "target", RepoID: "r1", FilePath: "target.go", Type: model.EntityTypeFunction, Name: "Target", Language: "go", Metadata: map[string]string{"qualified_name": "pkg.Target"}},
	)
	resolver := &Resolver{Store: db}
	if _, err := resolver.Resolve(context.Background(), "r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := resolver.Resolve(context.Background(), "r1"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.Raw().QueryRow(`SELECT COUNT(*) FROM relations WHERE source_id='src' AND target_id='target' AND type='CALLS'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected one resolved edge after re-resolve, got %d", count)
	}
}
