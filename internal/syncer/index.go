package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser/treesitter"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
)

// Reporter receives indexing progress updates. The CLI writes to stderr;
// MCP and tests can use NoopReporter.
type Reporter interface {
	OnFile(rel string, idx, total int)
}

// NoopReporter discards all events.
type NoopReporter struct{}

func (NoopReporter) OnFile(string, int, int) {}

// IndexService coordinates discovery → diff → parse → persist for one repo.
//
// Parsers is the multi-language registry; one parser per file extension. If
// nil, Run will populate it with NewDefaultRegistry() (every parser tier-2
// ships compiled in). Files with no registered parser are counted as
// UnsupportedLanguage and skipped silently.
type IndexService struct {
	Discoverer Discoverer
	Store      indexStore
	Parsers    parser.ParserRegistry
	Reporter   Reporter
}

// indexStore is the minimal store surface needed by the indexer.
// Concrete impl: *sqlite.DB.
type indexStore interface {
	Upsert(ctx context.Context, r model.Repository) error
	UpdateLastSync(ctx context.Context, id string, last time.Time) error
	ListFiles(ctx context.Context, repoID string) ([]store.FileSync, error)
	DeleteFiles(ctx context.Context, repoID string, relPaths []string) error
	WriteFileBatch(ctx context.Context, batch store.FileBatch) error
}

// Summary is what the CLI prints at the end of an index run.
type Summary struct {
	Files               int
	Added               int
	Changed             int
	Removed             int
	Unchanged           int
	Entities            int
	Relations           int
	Chunks              int
	ParseErrors         int
	UnsupportedLanguage int
	ResolveRan          bool
	ResolvedRelations   int
	UnresolvedRelations int
}

// IndexRequest configures one indexing run.
type IndexRequest struct {
	RepoAbsPath string
	RepoName    string
	Discover    DiscoverOptions
	ParseOpts   parser.ParseOptions
}

// Run executes the index workflow against one repository.
func (s *IndexService) Run(ctx context.Context, req IndexRequest) (Summary, error) {
	var sum Summary

	abs, err := filepath.Abs(req.RepoAbsPath)
	if err != nil {
		return sum, fmt.Errorf("resolve repo path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return sum, fmt.Errorf("stat repo: %w", err)
	}
	if !info.IsDir() {
		return sum, fmt.Errorf("not a directory: %s", abs)
	}

	repoID := treesitter.RepoID(abs)
	repoName := req.RepoName
	if repoName == "" {
		repoName = filepath.Base(abs)
	}
	if err := s.Store.Upsert(ctx, model.Repository{
		ID: repoID, Name: repoName, URL: abs,
	}); err != nil {
		return sum, err
	}

	// 1. Discover candidates.
	rels, err := s.Discoverer.Discover(ctx, abs, req.Discover)
	if err != nil {
		return sum, fmt.Errorf("discover: %w", err)
	}
	sum.Files = len(rels)

	// 2. Diff against persisted state.
	prior, err := s.Store.ListFiles(ctx, repoID)
	if err != nil {
		return sum, err
	}
	priorByPath := map[string]store.FileSync{}
	for _, f := range prior {
		priorByPath[f.RelPath] = f
	}
	currentByPath := map[string]bool{}
	for _, p := range rels {
		currentByPath[p] = true
	}

	// 3. Removed files first (cascades clean entities/relations/chunks).
	var removed []string
	for path := range priorByPath {
		if !currentByPath[path] {
			removed = append(removed, path)
		}
	}
	if err := s.Store.DeleteFiles(ctx, repoID, removed); err != nil {
		return sum, err
	}
	sum.Removed = len(removed)

	// 4. Process each candidate.
	if s.Parsers == nil {
		s.Parsers = treesitter.NewDefaultRegistry()
	}
	if s.Reporter == nil {
		s.Reporter = NoopReporter{}
	}

	for i, rel := range rels {
		s.Reporter.OnFile(rel, i+1, len(rels))

		langParser, supported := s.Parsers.For(rel)
		if !supported {
			sum.UnsupportedLanguage++
			continue
		}

		full := filepath.Join(abs, rel)
		stat, err := os.Stat(full)
		if err != nil {
			sum.ParseErrors++
			continue
		}
		hash, err := hashFile(full)
		if err != nil {
			sum.ParseErrors++
			continue
		}

		prevFile, hadPrev := priorByPath[rel]
		if hadPrev && prevFile.ContentSHA256 == hash && prevFile.SizeBytes == stat.Size() {
			sum.Unchanged++
			continue
		}

		if hadPrev {
			if err := s.Store.DeleteFiles(ctx, repoID, []string{rel}); err != nil {
				return sum, err
			}
			sum.Changed++
		} else {
			sum.Added++
		}

		src, err := os.ReadFile(full)
		if err != nil {
			sum.ParseErrors++
			continue
		}
		ents, relsOut, perr := langParser.ParseSource(ctx, repoID, rel, src, req.ParseOpts)
		if perr != nil {
			sum.ParseErrors++
			continue
		}

		chunks := buildChunks(ents)
		unresolved := buildUnresolvedRelations(ents, relsOut, src)
		batch := store.FileBatch{
			File: store.FileSync{
				RepoID:        repoID,
				RelPath:       rel,
				Language:      langParser.Language(),
				ContentSHA256: hash,
				SizeBytes:     stat.Size(),
				Mtime:         stat.ModTime().UTC(),
				LastIndexedAt: time.Now().UTC(),
			},
			Entities:            ents,
			Relations:           relsOut,
			UnresolvedRelations: unresolved,
			Chunks:              chunks,
		}
		if err := s.Store.WriteFileBatch(ctx, batch); err != nil {
			return sum, fmt.Errorf("persist %s: %w", rel, err)
		}
		sum.Entities += len(ents)
		sum.Relations += len(relsOut)
		sum.Chunks += len(chunks)
	}

	if err := s.Store.UpdateLastSync(ctx, repoID, time.Now().UTC()); err != nil {
		return sum, err
	}
	return sum, nil
}

// FormatSummary renders the stable, machine-greppable summary line printed
// to stdout after an index run completes.
func FormatSummary(s Summary) string {
	base := fmt.Sprintf(
		"index_summary files=%d added=%d changed=%d removed=%d unchanged=%d entities=%d relations=%d chunks=%d parse_errors=%d unsupported=%d",
		s.Files, s.Added, s.Changed, s.Removed, s.Unchanged, s.Entities, s.Relations, s.Chunks, s.ParseErrors, s.UnsupportedLanguage,
	)
	if s.ResolveRan {
		base += fmt.Sprintf(" resolved_relations=%d unresolved_relations=%d", s.ResolvedRelations, s.UnresolvedRelations)
	}
	return base
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
