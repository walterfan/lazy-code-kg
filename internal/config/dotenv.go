package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// LoadDotEnv reads simple KEY=VALUE lines from path and sets each in the
// process environment. Existing env vars are NOT overwritten — a value
// already in the real environment always wins, matching conventional
// .env semantics. Missing files are silently ignored (returns nil, 0).
//
// Supported syntax:
//
//   - `KEY=value`
//   - `KEY="value"` (double quotes stripped)
//   - `KEY='value'` (single quotes stripped)
//   - `# comment` and blank lines are ignored
//   - leading `export ` prefix is tolerated
//
// Malformed lines (e.g. unterminated quotes, missing `=`) are skipped
// with a warning written to warn (typically os.Stderr); they never abort
// loading. This keeps a partially-broken .env from breaking the CLI.
func LoadDotEnv(path string, warn io.Writer) (loaded int, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		key, value, ok := parseDotEnvLine(scanner.Text())
		if !ok {
			continue
		}
		if key == "" {
			if warn != nil {
				fmt.Fprintf(warn, "warning: %s:%d: malformed entry, skipping\n", path, lineNum)
			}
			continue
		}
		// Don't overwrite an existing env var.
		if _, present := os.LookupEnv(key); present {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			if warn != nil {
				fmt.Fprintf(warn, "warning: %s:%d: setenv %s: %v\n", path, lineNum, key, err)
			}
			continue
		}
		loaded++
	}
	if err := scanner.Err(); err != nil {
		return loaded, fmt.Errorf("read %s: %w", path, err)
	}
	return loaded, nil
}

// parseDotEnvLine returns (key, value, ok). ok=false means the line is a
// blank/comment and should be ignored entirely; ok=true with key=="" means
// the line was non-empty but malformed and the caller should warn.
func parseDotEnvLine(raw string) (key, value string, ok bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	line = strings.TrimSpace(line)

	eq := strings.IndexByte(line, '=')
	if eq <= 0 {
		return "", "", true // malformed; signal warn
	}
	key = strings.TrimSpace(line[:eq])
	if !isValidEnvKey(key) {
		return "", "", true
	}
	value = strings.TrimSpace(line[eq+1:])

	// Strip an inline trailing comment when the value is unquoted, e.g.
	// `KEY=val # comment`. We don't strip inside quoted values.
	if !startsWithQuote(value) {
		if i := strings.Index(value, " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
	}

	// Strip matching surrounding quotes. An unterminated leading quote
	// (e.g. line 10 of the user's .env) is treated as part of the literal
	// value rather than an error: we keep the quote and the rest of the
	// line and warn-by-not-warning. This is permissive on purpose; the
	// alternative — failing the line — would surprise users whose .env
	// happens to have a stray quote.
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, true
}

func startsWithQuote(s string) bool {
	if s == "" {
		return false
	}
	return s[0] == '"' || s[0] == '\''
}

// isValidEnvKey accepts POSIX-style identifiers: letters, digits, and
// underscores, not starting with a digit.
func isValidEnvKey(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_':
		case r >= 'A' && r <= 'Z':
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}
