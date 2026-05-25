package treesitter

import "github.com/walterfan/lazy-rabbit-coder/internal/parser"

// registered returns the canonical set of parsers built into this binary.
// Build tag variants live in registered_*.go and may shrink this list.
func registered() []parser.LanguageParser {
	out := []parser.LanguageParser{NewGoParser()}
	out = append(out, javaParsers()...)
	out = append(out, pythonParsers()...)
	out = append(out, tsjsParsers()...)
	out = append(out, cppParsers()...)
	return out
}
