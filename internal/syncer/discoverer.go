// Package syncer discovers source files in a repository and orchestrates
// the index workflow that diffs file hashes, parses changes, and persists
// them through the store.
package syncer

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	gitignore "github.com/sabhiram/go-gitignore"
)

// DiscoverOptions configures file discovery for a single repo scan.
type DiscoverOptions struct {
	// Languages is the set of language identifiers (e.g., "go") whose
	// extensions should be returned. Empty means all known languages.
	Languages []string
	// ExcludePaths are doublestar globs evaluated against the repo-relative path.
	ExcludePaths []string
	// MaxFileSize, if > 0, drops files whose size exceeds this byte count.
	MaxFileSize int64
	// IncludeTests includes Go *_test.go (and equivalent) files when true.
	IncludeTests bool
}

// Discoverer returns a sorted, deduped list of repo-relative file paths.
type Discoverer interface {
	Name() string
	Discover(ctx context.Context, repoAbs string, opts DiscoverOptions) ([]string, error)
}

// languageExtensions is the central mapping of language → file extensions
// the discoverer treats as source files. The parser registry decides which
// of these can actually be parsed; the discoverer only filters file types.
var languageExtensions = map[string][]string{
	"go":         {".go"},
	"java":       {".java"},
	"python":     {".py"},
	"typescript": {".ts", ".tsx"},
	"javascript": {".js", ".jsx", ".mjs", ".cjs"},
	"cpp":        {".cpp", ".cc", ".cxx", ".hpp", ".hh", ".h"},
}

func extensionsFor(langs []string) []string {
	if len(langs) == 0 {
		// Default: everything we know about.
		var all []string
		for _, exts := range languageExtensions {
			all = append(all, exts...)
		}
		sort.Strings(all)
		return all
	}
	var out []string
	for _, l := range langs {
		out = append(out, languageExtensions[strings.ToLower(l)]...)
	}
	sort.Strings(out)
	return out
}

func languageFor(relPath string) string {
	ext := strings.ToLower(filepath.Ext(relPath))
	for lang, exts := range languageExtensions {
		for _, e := range exts {
			if e == ext {
				return lang
			}
		}
	}
	return ""
}

// LanguageFor exposes the file→language mapping for callers outside this package.
func LanguageFor(relPath string) string { return languageFor(relPath) }

// isTestPath reports whether a repo-relative path looks like a unit/integration
// test file. The rules cover the languages codekg-multi-language-parsers ships:
//
//   - Go:         *_test.go
//   - Java:       *Test.java, *Tests.java, src/test/...
//   - Python:     test_*.py, *_test.py, tests/...
//   - TS/JS:      *.test.{ts,tsx,js,jsx}, *.spec.{ts,tsx,js,jsx}, __tests__/...
//   - C++:        *_test.{cpp,cc,cxx}, test_*.{cpp,cc,cxx}, tests/...
//
// The list is intentionally heuristic rather than exhaustive; users who need
// finer control should pass --exclude globs.
func isTestPath(p string) bool {
	lower := strings.ToLower(p)
	base := filepath.Base(lower)
	if strings.HasSuffix(base, "_test.go") {
		return true
	}
	if strings.HasSuffix(base, "test.java") || strings.HasSuffix(base, "tests.java") {
		return true
	}
	if strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") {
		return true
	}
	if strings.HasSuffix(base, "_test.py") {
		return true
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx"} {
		if strings.HasSuffix(base, ".test"+ext) || strings.HasSuffix(base, ".spec"+ext) {
			return true
		}
	}
	for _, ext := range []string{".cpp", ".cc", ".cxx"} {
		if strings.HasSuffix(base, "_test"+ext) || strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ext) {
			return true
		}
	}
	for _, dir := range []string{"/test/", "/tests/", "/__tests__/", "src/test/"} {
		if strings.Contains("/"+lower, dir) {
			return true
		}
	}
	return false
}

// Detect picks the best available discoverer for the host. It returns
// RipgrepDiscoverer when `rg --version` succeeds, otherwise WalkDiscoverer.
func Detect(ctx context.Context) Discoverer {
	if _, err := exec.LookPath("rg"); err == nil {
		// Probe once with a short timeout to make sure it actually runs.
		c := exec.CommandContext(ctx, "rg", "--version")
		c.Stdout = nil
		c.Stderr = nil
		if c.Run() == nil {
			return &RipgrepDiscoverer{}
		}
	}
	return &WalkDiscoverer{}
}

// --- Ripgrep discoverer ---

type RipgrepDiscoverer struct{}

func (RipgrepDiscoverer) Name() string { return "ripgrep" }

func (RipgrepDiscoverer) Discover(ctx context.Context, repoAbs string, opts DiscoverOptions) ([]string, error) {
	exts := extensionsFor(opts.Languages)
	args := []string{"--files", "--null", "--hidden", "--no-messages",
		"--glob", "!.git", "--glob", "!.git/**"}
	for _, e := range exts {
		args = append(args, "--glob", "*"+e)
	}
	cmd := exec.CommandContext(ctx, "rg", args...)
	cmd.Dir = repoAbs
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		// rg exits with status 1 when no matches; treat that as empty.
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 && out.Len() == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("rg: %w (%s)", err, errBuf.String())
	}
	return finalizeDiscovery(repoAbs, splitNull(out.Bytes()), opts)
}

func splitNull(b []byte) []string {
	var out []string
	scanner := bufio.NewScanner(bytes.NewReader(b))
	scanner.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	scanner.Split(splitByNul)
	for scanner.Scan() {
		t := strings.TrimSpace(scanner.Text())
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func splitByNul(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == 0 {
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// --- Walk discoverer ---

type WalkDiscoverer struct{}

func (WalkDiscoverer) Name() string { return "walk" }

func (WalkDiscoverer) Discover(ctx context.Context, repoAbs string, opts DiscoverOptions) ([]string, error) {
	exts := map[string]bool{}
	for _, e := range extensionsFor(opts.Languages) {
		exts[e] = true
	}

	var ig *gitignore.GitIgnore
	if data, err := os.ReadFile(filepath.Join(repoAbs, ".gitignore")); err == nil {
		ig = gitignore.CompileIgnoreLines(strings.Split(string(data), "\n")...)
	}

	var matched []string
	err := filepath.WalkDir(repoAbs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, fs.ErrPermission) {
				return nil
			}
			return walkErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Skip .git always.
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			rel, _ := filepath.Rel(repoAbs, path)
			if ig != nil && rel != "." && ig.MatchesPath(rel+"/") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if !exts[ext] {
			return nil
		}
		rel, err := filepath.Rel(repoAbs, path)
		if err != nil {
			return nil
		}
		if ig != nil && ig.MatchesPath(rel) {
			return nil
		}
		matched = append(matched, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return finalizeDiscovery(repoAbs, matched, opts)
}

// finalizeDiscovery applies exclude globs, max file size, and test-file rules
// to the raw discovered list. Both discoverers funnel through this function so
// behavior is identical regardless of backend.
func finalizeDiscovery(repoAbs string, raw []string, opts DiscoverOptions) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		p = filepath.ToSlash(p)
		if seen[p] {
			continue
		}
		seen[p] = true

		// Exclude globs.
		excluded := false
		for _, g := range opts.ExcludePaths {
			ok, _ := doublestar.PathMatch(g, p)
			if ok {
				excluded = true
				break
			}
		}
		if excluded {
			continue
		}
		if !opts.IncludeTests && isTestPath(p) {
			continue
		}
		// Max file size.
		if opts.MaxFileSize > 0 {
			info, err := os.Stat(filepath.Join(repoAbs, p))
			if err != nil {
				continue
			}
			if info.Size() > opts.MaxFileSize {
				continue
			}
		}
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}
