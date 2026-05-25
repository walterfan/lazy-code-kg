//go:build codekg_no_tsjs

package treesitter

import "github.com/walterfan/lazy-rabbit-coder/internal/parser"

func tsjsParsers() []parser.LanguageParser { return nil }
