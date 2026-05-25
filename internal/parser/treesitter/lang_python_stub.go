//go:build codekg_no_python

package treesitter

import "github.com/walterfan/lazy-rabbit-coder/internal/parser"

func pythonParsers() []parser.LanguageParser { return nil }
