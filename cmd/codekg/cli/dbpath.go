package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
)

// resolveDBPath applies the standard precedence used by every codekg
// subcommand:
//
//  1. --db FLAG  (explicit, from rootFlags)
//  2. database.path from config.yaml / CODEKG_DATABASE_PATH
//  3. config.DefaultDBPath(repoPath)  — the same XDG-keyed-by-repo-hash
//     default that `codekg index <path>` writes to
//  4. config.DefaultDBPath(current working directory)
//
// repoPath may be "" for commands that do not take a repo path; in that
// case the current working directory is treated as the repo path. When
// repoPath is "." or a relative path, it is resolved to an absolute path
// so the hash matches across cwd changes.
//
// Returns an actionable error when no DB path can be derived.
func resolveDBPath(rf *rootFlags, cfg *config.Config, repoPath string) (string, error) {
	if rf.dbPath != "" {
		return rf.dbPath, nil
	}
	if cfg.Database.Path != "" {
		return cfg.Database.Path, nil
	}
	if repoPath == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("no database configured and cannot resolve current directory: %w. Pass --db PATH, set database.path in config, or pass a repo path", err)
		}
		repoPath = wd
	}
	abs, err := filepath.Abs(repoPath)
	if err != nil {
		return "", fmt.Errorf("resolve repo path: %w", err)
	}
	if info, err := os.Stat(abs); err != nil {
		return "", fmt.Errorf("repo path: %w", err)
	} else if !info.IsDir() {
		return "", fmt.Errorf("not a directory: %s", abs)
	}
	return config.DefaultDBPath(abs)
}
