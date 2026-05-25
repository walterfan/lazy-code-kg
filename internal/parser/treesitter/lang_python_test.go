//go:build !codekg_no_python

package treesitter

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

func loadPythonFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "python", "sample.py"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return b
}

func TestPythonParserExtractsExpectedEntities(t *testing.T) {
	p := NewPythonParser()
	src := loadPythonFixture(t)
	ents, rels, err := p.ParseSource(context.Background(), testRepoID, "pkg/sample.py", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := map[string]model.EntityType{
		"sample.py": model.EntityTypeFile,
		"add":       model.EntityTypeFunction,
		"Animal":    model.EntityTypeClass,
		"Dog":       model.EntityTypeClass,
		"speak":     model.EntityTypeFunction,
	}
	got := map[string]model.EntityType{}
	for _, e := range ents {
		got[e.Name] = e.Type
	}
	for n, k := range want {
		if got[n] != k {
			t.Errorf("missing/wrong %s: got=%v want=%v", n, got[n], k)
		}
	}

	var ext, imp int
	for _, r := range rels {
		switch r.Type {
		case model.RelationExtends:
			ext++
		case model.RelationImports:
			imp++
		}
	}
	if ext < 1 {
		t.Errorf("expected at least 1 EXTENDS (Dog -> Animal), got %d", ext)
	}
	if imp < 2 {
		t.Errorf("expected 2 IMPORTS (os, typing), got %d", imp)
	}

	for _, e := range ents {
		if e.Name == "kind" && e.Metadata["decorators"] == "" {
			t.Errorf("kind should record @staticmethod decorator metadata, got %+v", e.Metadata)
		}
	}
}

func TestPythonModulePath(t *testing.T) {
	cases := map[string]string{
		"sample.py":           "sample",
		"pkg/sample.py":       "pkg.sample",
		"pkg/sub/__init__.py": "pkg.sub",
	}
	for in, want := range cases {
		if got := pythonModulePath(in); got != want {
			t.Errorf("pythonModulePath(%q) = %q, want %q", in, got, want)
		}
	}
}
