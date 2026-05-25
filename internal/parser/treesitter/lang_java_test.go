//go:build !codekg_no_java

package treesitter

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

func loadJavaFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "java", "Service.java"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return b
}

func TestJavaParserExtractsEntitiesAndRelations(t *testing.T) {
	p := NewJavaParser()
	src := loadJavaFixture(t)
	ents, rels, err := p.ParseSource(context.Background(), testRepoID, "Service.java", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	wantPairs := []struct {
		name string
		kind model.EntityType
	}{
		{"Service.java", model.EntityTypeFile},
		{"Service", model.EntityTypeClass},
		{"Service", model.EntityTypeFunction}, // constructor
		{"Inner", model.EntityTypeClass},
		{"start", model.EntityTypeFunction},
		{"list", model.EntityTypeFunction},
		{"name", model.EntityTypeVariable},
	}
	have := map[string]bool{}
	for _, e := range ents {
		have[string(e.Type)+":"+e.Name] = true
	}
	for _, w := range wantPairs {
		if !have[string(w.kind)+":"+w.name] {
			t.Errorf("missing entity %s/%s", w.name, w.kind)
		}
	}

	var ext, impl, imp int
	for _, r := range rels {
		switch r.Type {
		case model.RelationExtends:
			ext++
		case model.RelationImplements:
			impl++
		case model.RelationImports:
			imp++
		}
	}
	if ext < 1 {
		t.Errorf("expected EXTENDS relation to BaseService, got %d", ext)
	}
	if impl < 2 {
		t.Errorf("expected at least 2 IMPLEMENTS (Endpoint, Runnable), got %d", impl)
	}
	if imp < 2 {
		t.Errorf("expected 2+ IMPORTS, got %d", imp)
	}
}

func TestJavaParserIDStability(t *testing.T) {
	p := NewJavaParser()
	src := loadJavaFixture(t)
	a, _, _ := p.ParseSource(context.Background(), testRepoID, "Service.java", src, parser.ParseOptions{})
	b, _, _ := p.ParseSource(context.Background(), testRepoID, "Service.java", src, parser.ParseOptions{})
	if len(a) != len(b) {
		t.Fatalf("entity counts differ %d vs %d", len(a), len(b))
	}
	ids := map[string]bool{}
	for _, e := range a {
		ids[e.ID] = true
	}
	for _, e := range b {
		if !ids[e.ID] {
			t.Errorf("ID %s for %s not stable", e.ID, e.Name)
		}
	}
}
