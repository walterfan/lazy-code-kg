package treesitter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

const testRepoID = "test-repo"

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestGoParserExtractsExpectedEntities(t *testing.T) {
	p := NewGoParser()
	src := loadFixture(t, "sample.go.txt")
	ents, rels, err := p.ParseSource(context.Background(), testRepoID, "sample.go", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	wantNames := map[string]model.EntityType{
		"sample.go":   model.EntityTypeFile,
		"Greeter":     model.EntityTypeStruct,
		"Hello":       model.EntityTypeFunction,
		"Stringer":    model.EntityTypeInterface,
		"Add":         model.EntityTypeFunction,
		"Version":     model.EntityTypeConstant,
		"DefaultName": model.EntityTypeVariable,
	}
	got := map[string]model.EntityType{}
	for _, e := range ents {
		got[e.Name] = e.Type
	}
	for name, kind := range wantNames {
		gk, ok := got[name]
		if !ok {
			t.Errorf("missing entity %s", name)
			continue
		}
		if gk != kind {
			t.Errorf("%s: kind = %v, want %v", name, gk, kind)
		}
	}

	containsCount := 0
	importsCount := 0
	for _, r := range rels {
		switch r.Type {
		case model.RelationContains:
			containsCount++
		case model.RelationImports:
			importsCount++
		}
	}
	if containsCount < 6 {
		t.Errorf("expected >=6 CONTAINS relations, got %d", containsCount)
	}
	if importsCount != 2 {
		t.Errorf("expected 2 IMPORTS relations (fmt, strings), got %d", importsCount)
	}

	for _, e := range ents {
		if e.Name == "Hello" {
			if e.Metadata["is_method"] != "true" {
				t.Errorf("Hello should be flagged is_method")
			}
			if e.Metadata["receiver"] != "Greeter" {
				t.Errorf("Hello receiver = %q, want Greeter", e.Metadata["receiver"])
			}
			if !strings.Contains(e.Signature, "func (g *Greeter) Hello() string") {
				t.Errorf("Hello signature = %q", e.Signature)
			}
		}
	}
}

func TestGoParserLanguageMetadata(t *testing.T) {
	p := NewGoParser()
	if p.Language() != "go" {
		t.Errorf("Language()=%q", p.Language())
	}
	if exts := p.Extensions(); len(exts) != 1 || exts[0] != ".go" {
		t.Errorf("Extensions()=%v", exts)
	}
	rels := p.Relations()
	if len(rels) == 0 {
		t.Errorf("Relations() returned empty slice")
	}
}

func TestEntityIDStableAcrossRuns(t *testing.T) {
	p := NewGoParser()
	src := loadFixture(t, "sample.go.txt")
	ents1, _, err := p.ParseSource(context.Background(), testRepoID, "sample.go", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse 1: %v", err)
	}
	ents2, _, err := p.ParseSource(context.Background(), testRepoID, "sample.go", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse 2: %v", err)
	}
	if len(ents1) != len(ents2) {
		t.Fatalf("entity counts differ: %d vs %d", len(ents1), len(ents2))
	}
	ids1 := map[string]bool{}
	for _, e := range ents1 {
		ids1[e.ID] = true
	}
	for _, e := range ents2 {
		if !ids1[e.ID] {
			t.Errorf("entity %s (%s) ID not stable across runs", e.Name, e.ID)
		}
	}
}

func TestEntityIDChangesOnSignatureChange(t *testing.T) {
	p := NewGoParser()
	v1 := []byte("package x\nfunc Add(a, b int) int { return a + b }\n")
	v2 := []byte("package x\nfunc Add(a, b, c int) int { return a + b + c }\n")
	e1, _, err := p.ParseSource(context.Background(), testRepoID, "x.go", v1, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse v1: %v", err)
	}
	e2, _, err := p.ParseSource(context.Background(), testRepoID, "x.go", v2, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse v2: %v", err)
	}
	idV1 := findEntityID(e1, "Add")
	idV2 := findEntityID(e2, "Add")
	if idV1 == "" || idV2 == "" {
		t.Fatalf("Add not found in both parses (v1=%q v2=%q)", idV1, idV2)
	}
	if idV1 == idV2 {
		t.Errorf("expected different IDs after signature change, both = %s", idV1)
	}
}

func findEntityID(es []model.CodeEntity, name string) string {
	for _, e := range es {
		if e.Name == name && e.Type == model.EntityTypeFunction {
			return e.ID
		}
	}
	return ""
}
