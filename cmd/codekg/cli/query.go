package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/enricher/embedding"
	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

var newEmbeddingProvider = buildEmbeddingProvider

func newQueryCmd(rf *rootFlags) *cobra.Command {
	var (
		limit      int
		asJSON     bool
		verbose    bool
		repoID     string
		repoPath   string
		useVector  bool
		noFulltext bool
		noVector   bool
		useGraph   bool
		maxHops    int
		relFilter  string
		direction  string
		provider   string
		model      string
	)
	cmd := &cobra.Command{
		Use:   "query <text>",
		Short: "Search the code knowledge base (FTS keyword + optional vector + RRF hybrid)",
		Long: `query runs an FTS5 keyword search by default. Pass --vector to add
vector retrieval; results from both sources are merged via Reciprocal
Rank Fusion (k=60). Vector retrieval requires a prior ` + "`codekg embed`" + `
against the same (provider, model) configured at query time.

Source tagging in output indicates which retriever(s) contributed each
hit ("fulltext", "vector", or "fulltext,vector").`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWithEnv(rf.configFile, rf.envFile)
			if err != nil {
				return err
			}
			text := strings.TrimSpace(strings.Join(args, " "))
			if text == "" {
				return fmt.Errorf("query text is required")
			}

			dbPath, err := resolveDBPath(rf, cfg, repoPath)
			if err != nil {
				return err
			}

			ctx := cmd.Context()
			db, err := sqlite.OpenReadOnly(ctx, dbPath)
			if err != nil {
				return err
			}
			defer db.Close()

			graphHops := maxHops
			if useGraph && graphHops <= 0 {
				graphHops = 2
			}
			if !useGraph && !cmd.Flags().Changed("max-hops") {
				graphHops = 2
			}

			result, err := runHybridQuery(ctx, db, cfg, hybridQueryOptions{
				Query:          text,
				Limit:          limit,
				RepoID:         repoID,
				UseFulltext:    !noFulltext,
				UseVector:      !noVector,
				ExplicitVector: useVector,
				GraphHops:      graphHops,
				RelationFilter: relFilter,
				Direction:      direction,
				Provider:       provider,
				Model:          model,
			})
			if err != nil {
				return err
			}

			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{
					"results":  result.Hits,
					"sources":  map[string]any{"keyword": result.KeywordHits, "vector": result.VectorHits, "graph": result.GraphHits},
					"warnings": result.Warnings,
				})
			}

			if verbose {
				printVerboseQueryResults(cmd.OutOrStdout(), limit, result.Hits, result.KeywordHits, result.VectorHits, result.GraphHits, result.Warnings)
				return nil
			}

			if len(result.Hits) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "(no matches)")
				return nil
			}
			for _, h := range result.Hits {
				qname := h.Entity.Metadata["qualified_name"]
				if qname == "" {
					qname = h.Entity.Name
				}
				fmt.Fprintf(cmd.OutOrStdout(),
					"%-8s %-50s %s:%d-%d  [%s score=%.3f]\n",
					string(h.Entity.Type), qname, h.Entity.FilePath,
					h.Entity.StartLine, h.Entity.EndLine, h.Source, h.Score,
				)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "maximum number of results")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of a table")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "show final RRF results plus per-source keyword/vector/graph details")
	cmd.Flags().StringVar(&repoID, "repo", "", "restrict to a single repo ID (default: all repos)")
	cmd.Flags().StringVar(&repoPath, "repo-path", "", "repo path used to resolve the default DB (mirrors `codekg index <path>`); ignored when --db is set")
	cmd.Flags().BoolVar(&useVector, "vector", false, "require vector retrieval when keyword is disabled; vector is attempted by default when configured")
	cmd.Flags().BoolVar(&noFulltext, "no-fulltext", false, "disable FTS5 keyword search")
	cmd.Flags().BoolVar(&noVector, "no-vector", false, "disable vector retrieval (overrides --vector)")
	cmd.Flags().BoolVar(&useGraph, "graph", false, "expand top FTS/vector hits through the relation graph (default: on with 2 hops)")
	cmd.Flags().IntVar(&maxHops, "max-hops", 0, "maximum graph hops; default 2, pass --max-hops 0 to disable graph")
	cmd.Flags().StringVar(&relFilter, "rel", "", "comma-separated relation type filter for --graph")
	cmd.Flags().StringVar(&direction, "direction", "both", "graph expansion direction: outgoing|incoming|both")
	cmd.Flags().StringVar(&provider, "provider", "", "embedding provider for --vector (default: from config)")
	cmd.Flags().StringVar(&model, "model", "", "embedding model for --vector (default: from config)")
	return cmd
}

func seedEntities(limit int, sources ...[]store.ScoredEntity) []model.CodeEntity {
	if limit <= 0 {
		limit = 10
	}
	seen := map[string]bool{}
	var out []model.CodeEntity
	for _, src := range sources {
		for _, hit := range src {
			if hit.Entity.ID == "" || seen[hit.Entity.ID] {
				continue
			}
			seen[hit.Entity.ID] = true
			out = append(out, hit.Entity)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func printVerboseQueryResults(w io.Writer, limit int, hits, ftsHits, vecHits, graphHits []store.ScoredEntity, warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
	printQuerySection(w, "RRF RESULTS", hits, limit)
	printQuerySection(w, "KEYWORD RESULTS", ftsHits, limit)
	printQuerySection(w, "VECTOR RESULTS", vecHits, limit)
	printQuerySection(w, "GRAPH RESULTS", graphHits, limit)
}

func printQuerySection(w io.Writer, title string, hits []store.ScoredEntity, limit int) {
	fmt.Fprintln(w, title)
	if len(hits) == 0 {
		fmt.Fprintln(w, "  (no matches)")
		return
	}
	shown := hits
	if limit > 0 && len(shown) > limit {
		shown = shown[:limit]
	}
	for i, h := range shown {
		qname := h.Entity.Metadata["qualified_name"]
		if qname == "" {
			qname = h.Entity.Name
		}
		explain := h.Entity.Metadata["rrf_explain"]
		if explain == "" {
			explain = h.Entity.Metadata["graph_explain"]
		}
		if explain != "" {
			explain = " " + explain
		}
		fmt.Fprintf(w, "  %2d. %-8s %-50s %s:%d-%d  [%s score=%.3f]%s\n",
			i+1, string(h.Entity.Type), qname, h.Entity.FilePath,
			h.Entity.StartLine, h.Entity.EndLine, h.Source, h.Score, explain,
		)
	}
	if len(shown) < len(hits) {
		fmt.Fprintf(w, "  ... %d more\n", len(hits)-len(shown))
	}
}

// buildEmbeddingProvider materializes a provider from config for query-time
// embedding. Mirrors embed.go but returns an embedding.Provider directly.
func buildEmbeddingProvider(cfg *config.Config, providerOverride, modelOverride string) (embedding.Provider, error) {
	provider := strings.TrimSpace(providerOverride)
	if provider == "" {
		provider = strings.TrimSpace(cfg.Enrichment.Embedding.Provider)
	}
	if provider == "" {
		provider = "openai-compatible"
	}
	model := strings.TrimSpace(modelOverride)
	if model == "" {
		model = strings.TrimSpace(cfg.Enrichment.Embedding.Model)
	}
	if model == "" {
		return nil, fmt.Errorf("no embedding model configured. Set EMBEDDING_MODEL, enrichment.embedding.model in config, or pass --model")
	}
	baseURL := strings.TrimSpace(cfg.Enrichment.Embedding.BaseURL)
	if baseURL == "" {
		return nil, fmt.Errorf("no embedding base_url configured. Set EMBEDDING_URL or enrichment.embedding.base_url")
	}
	apiKey, err := cfg.ResolveEmbeddingAPIKey()
	if err != nil {
		return nil, err
	}
	return embedding.New(embedding.Config{
		Provider:   provider,
		BaseURL:    baseURL,
		Model:      model,
		APIKey:     apiKey,
		BatchSize:  cfg.Enrichment.Embedding.BatchSize,
		MaxRetries: cfg.Enrichment.Embedding.MaxRetries,
	})
}
