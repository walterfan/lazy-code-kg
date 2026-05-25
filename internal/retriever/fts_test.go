package retriever

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

func newTestDB(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func seed(t *testing.T, db *sqlite.DB) {
	ctx := context.Background()
	if err := db.Upsert(ctx, model.Repository{ID: "r", Name: "r", URL: "/tmp/r"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	bs := []store.FileBatch{
		{
			File: store.FileSync{RepoID: "r", RelPath: "a.go", Language: "go", ContentSHA256: "1", SizeBytes: 1, Mtime: now, LastIndexedAt: now},
			Entities: []model.CodeEntity{
				{ID: "e1", RepoID: "r", FilePath: "a.go", Type: model.EntityTypeFunction, Name: "Login", Language: "go", Signature: "func Login(token string) bool", DocString: "Login authenticates a user.",
					Metadata: map[string]string{"qualified_name": "auth.Login"}},
			},
		},
		{
			File: store.FileSync{RepoID: "r", RelPath: "b.go", Language: "go", ContentSHA256: "2", SizeBytes: 1, Mtime: now, LastIndexedAt: now},
			Entities: []model.CodeEntity{
				{ID: "e2", RepoID: "r", FilePath: "b.go", Type: model.EntityTypeFunction, Name: "Logout", Language: "go", Signature: "func Logout() error", DocString: "ends a session",
					Metadata: map[string]string{"qualified_name": "auth.Logout"}},
				{ID: "e3", RepoID: "r", FilePath: "b.go", Type: model.EntityTypeStruct, Name: "Session", Language: "go", Signature: "type Session struct{}", DocString: "in-memory session record",
					Metadata: map[string]string{"qualified_name": "auth.Session"}},
			},
		},
	}
	for _, b := range bs {
		if err := db.WriteFileBatch(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFTSMatchesSignature(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	r := &FTSRetriever{Store: db}
	hits, err := r.Search(context.Background(), "r", "token", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Entity.Name != "Login" {
		t.Fatalf("got %+v", hits)
	}
	if hits[0].Source != "fulltext" {
		t.Fatalf("source = %q", hits[0].Source)
	}
}

func TestFTSMatchesDocString(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	r := &FTSRetriever{Store: db}
	hits, err := r.Search(context.Background(), "r", "session", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) < 2 {
		t.Fatalf("expected matches in Logout doc + Session doc/sig, got %d", len(hits))
	}
}

func TestFTSNoMatches(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	r := &FTSRetriever{Store: db}
	hits, err := r.Search(context.Background(), "r", "nonexistentword", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("expected 0, got %d", len(hits))
	}
}

func TestFTSLimitEnforced(t *testing.T) {
	db := newTestDB(t)
	seed(t, db)
	r := &FTSRetriever{Store: db}
	hits, err := r.Search(context.Background(), "r", "auth*", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 1 {
		t.Fatalf("limit not enforced, got %d", len(hits))
	}
}

func TestFTSEmptyQueryRejected(t *testing.T) {
	db := newTestDB(t)
	r := &FTSRetriever{Store: db}
	_, err := r.Search(context.Background(), "r", "   ", 10)
	if err == nil {
		t.Fatalf("expected error for empty query")
	}
}
