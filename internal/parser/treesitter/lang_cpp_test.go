//go:build !codekg_no_cpp

package treesitter

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

func loadCPPFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "cpp", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return b
}

func TestCPPHeaderParsing(t *testing.T) {
	p := NewCPPParser()
	src := loadCPPFixture(t, "server.h")
	ents, rels, err := p.ParseSource(context.Background(), testRepoID, "include/server.h", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	wantClass := false
	for _, e := range ents {
		if e.Name == "Server" && e.Type == model.EntityTypeClass {
			wantClass = true
			if e.Metadata["qualified_name"] != "net::Server" {
				t.Errorf("Server qname = %q, want net::Server", e.Metadata["qualified_name"])
			}
		}
	}
	if !wantClass {
		t.Errorf("missing Server class")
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
		t.Errorf("expected EXTENDS Base, got %d", ext)
	}
	if imp < 1 {
		t.Errorf("expected #include IMPORTS, got %d", imp)
	}
}

func TestCPPSourceParsingDefinesQualifiedMethods(t *testing.T) {
	p := NewCPPParser()
	src := loadCPPFixture(t, "server.cpp")
	ents, _, err := p.ParseSource(context.Background(), testRepoID, "src/server.cpp", src, parser.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	foundStart := false
	foundStop := false
	for _, e := range ents {
		if e.Type != model.EntityTypeFunction {
			continue
		}
		qname := e.Metadata["qualified_name"]
		if qname == "net::Server::start" {
			foundStart = true
		}
		if qname == "net::Server::stop" {
			foundStop = true
		}
	}
	if !foundStart || !foundStop {
		t.Errorf("expected qualified methods net::Server::start and ::stop; entities=%v", names(ents))
	}
}
