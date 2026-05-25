package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser/treesitter"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
	"github.com/walterfan/lazy-rabbit-coder/internal/syncer"
)

type syncCmdOptions struct {
	excludes     []string
	maxFileKB    int64
	includeTests bool
	includeBody  bool
	quiet        bool
	resolve      bool
	verbPast     string
}

func newIndexCmd(rf *rootFlags) *cobra.Command {
	var (
		excludes     []string
		maxFileKB    int64
		includeTests bool
		includeBody  bool
		quiet        bool
		resolve      bool
	)
	cmd := &cobra.Command{
		Use:   "index <path>",
		Short: "Index a local repository into the code knowledge base",
		Long:  "index walks the repository, parses supported source files, and writes entities, relations, and chunks to SQLite. Reruns are incremental: only files whose content hash changed are re-parsed.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyncCommand(cmd, rf, syncCmdOptions{
				excludes:     excludes,
				maxFileKB:    maxFileKB,
				includeTests: includeTests,
				includeBody:  includeBody,
				quiet:        quiet,
				resolve:      resolve,
				verbPast:     "indexed",
			}, args[0])
		},
	}
	cmd.Hidden = true
	cmd.Deprecated = "use `codekg init` for first-time setup and `codekg update` for incremental refresh"
	cmd.Flags().StringSliceVar(&excludes, "exclude", nil, "additional doublestar exclude globs (repeatable)")
	cmd.Flags().Int64Var(&maxFileKB, "max-file-kb", 0, "skip files larger than N KB (overrides config)")
	cmd.Flags().BoolVar(&includeTests, "include-tests", false, "include test files (e.g. *_test.go, *.test.ts, test_*.py)")
	cmd.Flags().BoolVar(&includeBody, "include-body", false, "store function bodies in the entities table")
	cmd.Flags().BoolVar(&resolve, "resolve", false, "resolve staged CALLS/EXTENDS/IMPLEMENTS relations after indexing")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress per-file progress on stderr")
	return cmd
}

func newInitCmd(rf *rootFlags) *cobra.Command {
	var (
		excludes     []string
		maxFileKB    int64
		includeTests bool
		includeBody  bool
		quiet        bool
		resolve      bool
	)
	cmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Initialize the code knowledge base SQLite DB",
		Long:  "init creates or opens the code knowledge base SQLite DB and indexes the repository. Path defaults to current directory.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoPath := "."
			if len(args) == 1 {
				repoPath = args[0]
			}
			return runSyncCommand(cmd, rf, syncCmdOptions{
				excludes:     excludes,
				maxFileKB:    maxFileKB,
				includeTests: includeTests,
				includeBody:  includeBody,
				quiet:        quiet,
				resolve:      resolve,
				verbPast:     "initialized",
			}, repoPath)
		},
	}
	cmd.Flags().StringSliceVar(&excludes, "exclude", nil, "additional doublestar exclude globs (repeatable)")
	cmd.Flags().Int64Var(&maxFileKB, "max-file-kb", 0, "skip files larger than N KB (overrides config)")
	cmd.Flags().BoolVar(&includeTests, "include-tests", false, "include test files (e.g. *_test.go, *.test.ts, test_*.py)")
	cmd.Flags().BoolVar(&includeBody, "include-body", false, "store function bodies in the entities table")
	cmd.Flags().BoolVar(&resolve, "resolve", false, "resolve staged CALLS/EXTENDS/IMPLEMENTS relations after indexing")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress per-file progress on stderr")
	return cmd
}

func newUpdateCmd(rf *rootFlags) *cobra.Command {
	var (
		excludes     []string
		maxFileKB    int64
		includeTests bool
		includeBody  bool
		quiet        bool
		resolve      bool
	)
	cmd := &cobra.Command{
		Use:   "update [path]",
		Short: "Update the code knowledge base from code changes",
		Long:  "update incrementally refreshes the code knowledge base from repository changes. Path defaults to current directory.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoPath := "."
			if len(args) == 1 {
				repoPath = args[0]
			}
			return runSyncCommand(cmd, rf, syncCmdOptions{
				excludes:     excludes,
				maxFileKB:    maxFileKB,
				includeTests: includeTests,
				includeBody:  includeBody,
				quiet:        quiet,
				resolve:      resolve,
				verbPast:     "updated",
			}, repoPath)
		},
	}
	cmd.Flags().StringSliceVar(&excludes, "exclude", nil, "additional doublestar exclude globs (repeatable)")
	cmd.Flags().Int64Var(&maxFileKB, "max-file-kb", 0, "skip files larger than N KB (overrides config)")
	cmd.Flags().BoolVar(&includeTests, "include-tests", false, "include test files (e.g. *_test.go, *.test.ts, test_*.py)")
	cmd.Flags().BoolVar(&includeBody, "include-body", false, "store function bodies in the entities table")
	cmd.Flags().BoolVar(&resolve, "resolve", false, "resolve staged CALLS/EXTENDS/IMPLEMENTS relations after indexing")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress per-file progress on stderr")
	return cmd
}

func runSyncCommand(cmd *cobra.Command, rf *rootFlags, opts syncCmdOptions, repoArg string) error {
	cfg, err := config.LoadWithEnv(rf.configFile, rf.envFile)
	if err != nil {
		return err
	}

	repoPath, err := filepath.Abs(repoArg)
	if err != nil {
		return fmt.Errorf("resolve repo path: %w", err)
	}
	info, err := os.Stat(repoPath)
	if err != nil {
		return fmt.Errorf("repo path: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", repoPath)
	}

	// Resolve DB path: --db > config > XDG default keyed by repo hash.
	dbPath := rf.dbPath
	if dbPath == "" {
		dbPath = cfg.Database.Path
	}
	if dbPath == "" {
		dbPath, err = config.DefaultDBPath(repoPath)
		if err != nil {
			return err
		}
	}

	ctx := cmd.Context()
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	parserOpts := parser.ParseOptions{
		ExcludePaths: append([]string{}, cfg.Parser.Exclude...),
		MaxFileSize:  cfg.Parser.MaxFileSizeKB * 1024,
		IncludeBody:  cfg.Parser.IncludeBody || opts.includeBody,
		IncludeTests: cfg.Parser.IncludeTests || opts.includeTests,
	}
	discoverOpts := syncer.DiscoverOptions{
		// Empty Languages means "every language the discoverer knows
		// about"; the parser registry is then the source of truth for
		// which extensions actually get parsed (others are skipped as
		// unsupported).
		ExcludePaths: append(append([]string{}, cfg.Parser.Exclude...), opts.excludes...),
		MaxFileSize:  parserOpts.MaxFileSize,
		IncludeTests: parserOpts.IncludeTests,
	}
	if opts.maxFileKB > 0 {
		discoverOpts.MaxFileSize = opts.maxFileKB * 1024
		parserOpts.MaxFileSize = opts.maxFileKB * 1024
	}

	svc := &syncer.IndexService{
		Discoverer: syncer.Detect(ctx),
		Store:      db,
		Reporter:   newReporter(cmd.ErrOrStderr(), opts.quiet),
	}
	req := syncer.IndexRequest{
		RepoAbsPath: repoPath,
		Discover:    discoverOpts,
		ParseOpts:   parserOpts,
	}

	start := time.Now()
	sum, err := svc.Run(ctx, req)
	if err != nil {
		return err
	}
	if opts.resolve {
		rs, err := (&syncer.Resolver{Store: db}).Resolve(ctx, treesitter.RepoID(repoPath))
		if err != nil {
			return err
		}
		sum.ResolveRan = true
		sum.ResolvedRelations = rs.ResolvedEdges
		sum.UnresolvedRelations = rs.UnresolvedRelations
	}

	fmt.Fprintln(cmd.OutOrStdout(), syncer.FormatSummary(sum))
	if !opts.quiet {
		fmt.Fprintf(cmd.ErrOrStderr(), "%s %s in %s using discoverer=%s db=%s\n",
			opts.verbPast, repoPath, time.Since(start).Round(time.Millisecond), svc.Discoverer.Name(), dbPath)
	}
	return nil
}

// progressReporter writes one line per N files to the given writer. It is
// stable and grep-friendly so users can tail indexing on big repos.
type progressReporter struct {
	w     interface{ Write([]byte) (int, error) }
	every int
	quiet bool
}

func newReporter(w interface{ Write([]byte) (int, error) }, quiet bool) syncer.Reporter {
	return &progressReporter{w: w, every: 100, quiet: quiet}
}

func (p *progressReporter) OnFile(rel string, idx, total int) {
	if p.quiet {
		return
	}
	if idx == total || idx%p.every == 0 {
		_, _ = p.w.Write([]byte(strings.TrimSpace(fmt.Sprintf("indexing %d/%d %s", idx, total, rel)) + "\n"))
	}
}
