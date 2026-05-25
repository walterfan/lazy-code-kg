package parser

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
)

// LanguageParser is the per-language contract the indexer talks to via the
// registry. Implementations live under internal/parser/treesitter/<lang>/
// and register themselves at construction time with NewRegistry(...).
//
// The interface is deliberately narrow: ParseSource takes the file's bytes
// and a repo-relative path and returns entities + relations. The indexer
// owns file I/O, hashing, and persistence.
type LanguageParser interface {
	// Language returns a stable language identifier (e.g., "go", "java",
	// "python", "typescript", "tsx", "javascript", "jsx", "cpp").
	Language() string

	// Extensions returns lowercase file extensions including the dot.
	Extensions() []string

	// Relations returns the relation types this parser may emit. Used by
	// `codekg parsers` to render the per-language guarantee matrix.
	Relations() []model.RelationType

	// ParseSource parses src for a file at repoAbs+relPath.
	// repoID is the stable repo identifier used in entity IDs.
	ParseSource(ctx context.Context, repoID, relPath string, src []byte, opts ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error)
}

// ParserInfo is the JSON-friendly view of a registered parser, surfaced by
// `codekg parsers` and (in a later change) the codekg_parsers MCP tool.
type ParserInfo struct {
	Language   string   `json:"language"`
	Extensions []string `json:"extensions"`
	Relations  []string `json:"relations"`
}

// ParserRegistry is the indexer's lookup table from file extension to parser.
// It is goroutine-safe; Register may be called concurrently with For/Languages.
type ParserRegistry interface {
	// Register adds a parser. Returns an error if any of the parser's
	// extensions is already registered.
	Register(p LanguageParser) error

	// For returns the parser registered for the file's extension, or false
	// if none is registered.
	For(relPath string) (LanguageParser, bool)

	// Languages returns one ParserInfo per registered parser, sorted by
	// language id for deterministic output.
	Languages() []ParserInfo
}

// NewRegistry returns an empty registry.
func NewRegistry() ParserRegistry { return &registry{byExt: map[string]LanguageParser{}} }

type registry struct {
	mu     sync.RWMutex
	byExt  map[string]LanguageParser
	parsed []LanguageParser
}

func (r *registry) Register(p LanguageParser) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ext := range p.Extensions() {
		ext = strings.ToLower(ext)
		if _, dup := r.byExt[ext]; dup {
			return fmt.Errorf("parser registry: extension %q already registered", ext)
		}
	}
	for _, ext := range p.Extensions() {
		r.byExt[strings.ToLower(ext)] = p
	}
	r.parsed = append(r.parsed, p)
	return nil
}

func (r *registry) For(relPath string) (LanguageParser, bool) {
	ext := strings.ToLower(filepath.Ext(relPath))
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.byExt[ext]
	return p, ok
}

func (r *registry) Languages() []ParserInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ParserInfo, 0, len(r.parsed))
	for _, p := range r.parsed {
		rels := make([]string, 0, len(p.Relations()))
		for _, t := range p.Relations() {
			rels = append(rels, string(t))
		}
		sort.Strings(rels)
		exts := append([]string(nil), p.Extensions()...)
		sort.Strings(exts)
		out = append(out, ParserInfo{
			Language:   p.Language(),
			Extensions: exts,
			Relations:  rels,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Language < out[j].Language })
	return out
}
