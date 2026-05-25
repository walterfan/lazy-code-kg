package parser

import "github.com/walterfan/lazy-rabbit-coder/internal/model"

// ParseOptions configures the parsing behavior
type ParseOptions struct {
	Languages    []string `json:"languages"`     // Filter by language
	ExcludePaths []string `json:"exclude_paths"` // Glob patterns to exclude
	MaxFileSize  int64    `json:"max_file_size"` // Skip files larger than this
	IncludeBody  bool     `json:"include_body"`  // Include function bodies
	IncludeTests bool     `json:"include_tests"` // Include test files
}

// CodeParser defines the interface for code parsing
type CodeParser interface {
	ParseFile(path string) ([]model.CodeEntity, []model.CodeRelation, error)
	ParseDirectory(dir string, opts ParseOptions) (*model.ParseResult, error)
	SupportedLanguages() []string
}
