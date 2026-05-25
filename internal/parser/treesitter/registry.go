package treesitter

import "github.com/walterfan/lazy-rabbit-coder/internal/parser"

// NewDefaultRegistry returns a registry pre-populated with every language
// parser this build supports. Build tags can omit individual parsers (see
// docs/codekg-build-tags.md); the registered() helpers in lang_*.go return
// the live parsers for the current build.
func NewDefaultRegistry() parser.ParserRegistry {
	r := parser.NewRegistry()
	for _, p := range registered() {
		_ = r.Register(p) // duplicate-extension is a programming error in default wiring; tests cover it
	}
	return r
}
