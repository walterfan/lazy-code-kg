package parser

import (
	"context"
	"strings"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

type fakeParser struct {
	lang string
	exts []string
	rels []model.RelationType
}

func (f fakeParser) Language() string                { return f.lang }
func (f fakeParser) Extensions() []string            { return f.exts }
func (f fakeParser) Relations() []model.RelationType { return f.rels }
func (f fakeParser) ParseSource(_ context.Context, _, _ string, _ []byte, _ ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error) {
	return nil, nil, nil
}

func TestRegistryLookupByExtension(t *testing.T) {
	r := NewRegistry()
	go1 := fakeParser{lang: "go", exts: []string{".go"}, rels: []model.RelationType{model.RelationContains, model.RelationImports}}
	if err := r.Register(go1); err != nil {
		t.Fatal(err)
	}
	if p, ok := r.For("foo/bar.go"); !ok || p.Language() != "go" {
		t.Fatalf("got %v ok=%v", p, ok)
	}
	if _, ok := r.For("foo/bar.txt"); ok {
		t.Fatalf("unknown ext should miss")
	}
	if _, ok := r.For("foo/bar.GO"); !ok {
		t.Fatalf("extension lookup must be case-insensitive")
	}
}

func TestRegistryRejectsDoubleRegistration(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(fakeParser{lang: "go", exts: []string{".go"}}); err != nil {
		t.Fatal(err)
	}
	err := r.Register(fakeParser{lang: "other", exts: []string{".go"}})
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("expected duplicate-extension error, got %v", err)
	}
}

func TestRegistryLanguagesIsSortedAndDeterministic(t *testing.T) {
	r := NewRegistry()
	_ = r.Register(fakeParser{lang: "python", exts: []string{".py"}, rels: []model.RelationType{model.RelationContains}})
	_ = r.Register(fakeParser{lang: "go", exts: []string{".go"}, rels: []model.RelationType{model.RelationContains, model.RelationImports}})
	_ = r.Register(fakeParser{lang: "java", exts: []string{".java"}, rels: []model.RelationType{model.RelationContains, model.RelationImports, model.RelationImplements}})
	infos := r.Languages()
	if len(infos) != 3 {
		t.Fatalf("got %d", len(infos))
	}
	if infos[0].Language != "go" || infos[1].Language != "java" || infos[2].Language != "python" {
		t.Fatalf("not sorted: %+v", infos)
	}
	if infos[1].Relations[0] != "CONTAINS" {
		t.Fatalf("relations should be sorted strings: %+v", infos[1].Relations)
	}
}
