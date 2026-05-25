//go:build !codekg_no_tsjs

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

func loadTSJSFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "tsjs", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return b
}

func parserForExt(ext string) parser.LanguageParser {
	for _, p := range tsjsParsers() {
		for _, e := range p.Extensions() {
			if e == ext {
				return p
			}
		}
	}
	return nil
}

func TestTSXParserClassExtendsAndImplements(t *testing.T) {
	p := parserForExt(".tsx")
	if p == nil {
		t.Fatal("no .tsx parser")
	}
	src := loadTSJSFixture(t, "button.tsx")
	ents, rels, err := p.ParseSource(context.Background(), testRepoID, "ui/button.tsx", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := map[string]model.EntityType{
		"button.tsx":  model.EntityTypeFile,
		"Button":      model.EntityTypeClass,
		"ButtonProps": model.EntityTypeInterface,
		"render":      model.EntityTypeFunction,
		"VERSION":     model.EntityTypeConstant,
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

	var ext, impl int
	for _, r := range rels {
		switch r.Type {
		case model.RelationExtends:
			ext++
		case model.RelationImplements:
			impl++
		}
	}
	if ext < 1 {
		t.Errorf("want at least 1 EXTENDS, got %d", ext)
	}
	if impl < 1 {
		t.Errorf("want at least 1 IMPLEMENTS (Disposable), got %d", impl)
	}

	for _, e := range ents {
		if e.Name == "render" {
			if !strings.Contains(e.Metadata["qualified_name"], "Button.render") {
				t.Errorf("render qname = %q", e.Metadata["qualified_name"])
			}
		}
	}
}

func TestTSImportsRelativeAndBare(t *testing.T) {
	p := parserForExt(".tsx")
	src := loadTSJSFixture(t, "button.tsx")
	_, rels, err := p.ParseSource(context.Background(), testRepoID, "ui/button.tsx", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	importTargets := map[string]bool{}
	for _, r := range rels {
		if r.Type == model.RelationImports {
			importTargets[r.Context] = true
		}
	}
	if !importTargets["react"] {
		t.Errorf("expected bare 'react' import; got %v", importTargets)
	}
	if !importTargets["ui/util"] {
		t.Errorf("expected resolved relative './util' to 'ui/util'; got %v", importTargets)
	}
}

func TestJSAndJSXBasic(t *testing.T) {
	jsP := parserForExt(".js")
	if jsP == nil {
		t.Fatal("no .js parser")
	}
	jsxP := parserForExt(".jsx")
	if jsxP == nil {
		t.Fatal("no .jsx parser")
	}
	jsSrc := loadTSJSFixture(t, "legacy.js")
	jsxSrc := loadTSJSFixture(t, "widget.jsx")

	jsEnts, _, err := jsP.ParseSource(context.Background(), testRepoID, "legacy.js", jsSrc, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse js: %v", err)
	}
	if !hasName(jsEnts, "Greeter", model.EntityTypeClass) {
		t.Errorf("JS class Greeter not found in %v", names(jsEnts))
	}
	if !hasName(jsEnts, "greet", model.EntityTypeConstant) {
		t.Errorf("JS const greet not found in %v", names(jsEnts))
	}

	jsxEnts, _, err := jsxP.ParseSource(context.Background(), testRepoID, "widget.jsx", jsxSrc, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse jsx: %v", err)
	}
	if !hasName(jsxEnts, "Widget", model.EntityTypeFunction) {
		t.Errorf("JSX function Widget not found in %v", names(jsxEnts))
	}
}

func hasName(ents []model.CodeEntity, name string, kind model.EntityType) bool {
	for _, e := range ents {
		if e.Name == name && e.Type == kind {
			return true
		}
	}
	return false
}

func names(ents []model.CodeEntity) []string {
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		out = append(out, e.Name)
	}
	return out
}
