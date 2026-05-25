//go:build codekg_no_cpp

package treesitter

import "github.com/walterfan/lazy-rabbit-coder/internal/parser"

func cppParsers() []parser.LanguageParser { return nil }
