package syncer

import (
	"strings"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

func TestBuildChunksOnePerRealEntity(t *testing.T) {
	ents := []model.CodeEntity{
		{ID: "e1", Name: "Authenticate", FilePath: "auth.go", Language: "go",
			Type: model.EntityTypeFunction, StartLine: 10, EndLine: 20,
			Signature: "func Authenticate(token string) bool",
			DocString: "Authenticate validates a session token.",
			Metadata:  map[string]string{"qualified_name": "auth.Authenticate"}},
		// Synthetic import entity — must be skipped.
		{ID: "e2", Name: "fmt", FilePath: "@imports/fmt", Language: "go",
			Type: model.EntityTypePackage},
	}
	chunks := buildChunks(ents)
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk (synthetic skipped), got %d", len(chunks))
	}
	c := chunks[0]
	if c.ID != "e1:0" {
		t.Errorf("chunk ID should be deterministic, got %q", c.ID)
	}
	if c.EntityID != "e1" {
		t.Errorf("entity_id = %q", c.EntityID)
	}
	if !strings.Contains(c.Content, "auth.Authenticate") {
		t.Errorf("chunk content should contain qualified name, got %q", c.Content)
	}
	if !strings.Contains(c.Content, "validates a session token") {
		t.Errorf("chunk content should contain doc string, got %q", c.Content)
	}
	if !strings.Contains(c.Content, "func Authenticate(token string)") {
		t.Errorf("chunk content should contain signature, got %q", c.Content)
	}
	if c.Metadata["file_path"] != "auth.go" {
		t.Errorf("metadata.file_path = %q", c.Metadata["file_path"])
	}
	if c.Metadata["start_line"] != "10" || c.Metadata["end_line"] != "20" {
		t.Errorf("line metadata: %+v", c.Metadata)
	}
}

func TestBuildChunksIncludesBodyWhenPresent(t *testing.T) {
	// Body is populated by the parser only when ParseOptions.IncludeBody
	// is true; the chunker just embeds whatever the entity carries.
	ents := []model.CodeEntity{
		{ID: "e1", Name: "Add", FilePath: "math.go", Language: "go",
			Type: model.EntityTypeFunction, StartLine: 1, EndLine: 3,
			Signature: "func Add(a, b int) int",
			Body:      "return a + b"},
	}
	chunks := buildChunks(ents)
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks", len(chunks))
	}
	if !strings.Contains(chunks[0].Content, "return a + b") {
		t.Errorf("body missing: %q", chunks[0].Content)
	}
}

func TestBuildChunksSkipsEmptyContent(t *testing.T) {
	// An entity with no name, signature, doc, or body has nothing to
	// embed — chunker must drop it rather than emit an empty chunk.
	ents := []model.CodeEntity{
		{ID: "e1", FilePath: "noisy.go", Type: model.EntityTypeFile},
	}
	if got := buildChunks(ents); len(got) != 0 {
		t.Fatalf("expected 0 chunks for empty entity, got %d (%q)", len(got), got[0].Content)
	}
}

func TestBuildChunksSkipsSyntheticEntities(t *testing.T) {
	for _, fp := range []string{"@imports/foo", "@types/bar"} {
		ents := []model.CodeEntity{{
			ID: "x", Name: "foo", FilePath: fp, Type: model.EntityTypePackage,
		}}
		if got := buildChunks(ents); len(got) != 0 {
			t.Errorf("expected synthetic entity %q to be skipped, got %d chunks", fp, len(got))
		}
	}
}

func TestBuildChunksDeterministicID(t *testing.T) {
	ents := []model.CodeEntity{
		{ID: "stable", Name: "X", FilePath: "x.go", Type: model.EntityTypeFunction, Signature: "func X()"},
	}
	c1 := buildChunks(ents)
	c2 := buildChunks(ents)
	if c1[0].ID != c2[0].ID {
		t.Fatalf("chunk ID should be deterministic: %q vs %q", c1[0].ID, c2[0].ID)
	}
}
