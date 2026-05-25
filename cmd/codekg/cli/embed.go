package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/enricher/embedding"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

func newEmbedCmd(rf *rootFlags) *cobra.Command {
	var (
		repoID   string
		dryRun   bool
		limit    int
		provider string
		model    string
	)
	cmd := &cobra.Command{
		Use:   "embed [path]",
		Short: "Generate vector embeddings for indexed chunks",
		Long: `embed walks chunks already in the local code knowledge base and
generates embeddings via the configured provider (default:
openai-compatible / EMBEDDING_URL / EMBEDDING_MODEL with the API key from
$EMBEDDING_API_KEY).

The optional [path] argument resolves the same default database that
` + "`codekg index <path>`" + ` writes to (so ` + "`codekg embed .`" + ` Just Works
right after ` + "`codekg index .`" + `). Pass --db PATH to override.

Embeddings are stored in a per-(provider, model, dimension) sqlite-vec
virtual table. Re-running embed against unchanged chunks is a no-op
because we dedupe on content_sha256.

--dry-run reports what would be sent and exits without making any
network call.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWithEnv(rf.configFile, rf.envFile)
			if err != nil {
				return err
			}

			// CLI flags override config.
			if provider == "" {
				provider = strings.TrimSpace(cfg.Enrichment.Embedding.Provider)
			}
			if provider == "" {
				provider = "openai-compatible"
			}
			if model == "" {
				model = strings.TrimSpace(cfg.Enrichment.Embedding.Model)
			}
			if model == "" {
				return fmt.Errorf("no embedding model configured. Set EMBEDDING_MODEL, enrichment.embedding.model in config, or pass --model")
			}
			baseURL := strings.TrimSpace(cfg.Enrichment.Embedding.BaseURL)
			if baseURL == "" {
				return fmt.Errorf("no embedding base_url configured. Set EMBEDDING_URL or enrichment.embedding.base_url")
			}

			repoPath := ""
			if len(args) == 1 {
				repoPath = args[0]
			}
			dbPath, err := resolveDBPath(rf, cfg, repoPath)
			if err != nil {
				return err
			}

			ctx := cmd.Context()
			db, err := sqlite.Open(ctx, dbPath)
			if err != nil {
				return err
			}
			defer db.Close()

			if _, err := db.VecCheck(ctx); err != nil {
				return err
			}

			pending, err := db.ListChunksWithoutEmbedding(ctx, repoID, provider, model, limit)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			err_ := cmd.ErrOrStderr()

			if dryRun {
				totalChars := 0
				for _, c := range pending {
					totalChars += len(c.Content)
				}
				fmt.Fprintf(out, "embed_dry_run provider=%s model=%s pending_chunks=%d total_chars=%d batch_size=%d est_requests=%d est_tokens~=%d\n",
					provider, model, len(pending), totalChars,
					embedBatchSize(cfg), estRequests(len(pending), embedBatchSize(cfg)), totalChars/4)
				return nil
			}

			if len(pending) == 0 {
				fmt.Fprintln(out, "embed_summary embedded=0 skipped=0 (nothing to do)")
				return nil
			}

			apiKey, err := cfg.ResolveEmbeddingAPIKey()
			if err != nil {
				return err
			}
			provCfg := embedding.Config{
				Provider:   provider,
				BaseURL:    baseURL,
				Model:      model,
				APIKey:     apiKey,
				BatchSize:  embedBatchSize(cfg),
				MaxRetries: cfg.Enrichment.Embedding.MaxRetries,
			}
			prov, err := embedding.New(provCfg)
			if err != nil {
				return err
			}

			start := time.Now()
			embedded, skipped, err := runEmbed(ctx, db, prov, pending, err_)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "embed_summary embedded=%d skipped=%d provider=%s model=%s elapsed=%s\n",
				embedded, skipped, prov.Name(), prov.Model(), time.Since(start).Round(time.Millisecond))
			return nil
		},
	}
	cmd.Flags().StringVar(&repoID, "repo", "", "restrict to a single repo ID (default: all repos in DB)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report what would be sent and exit without making any network call")
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum number of chunks to embed (0 = unlimited)")
	cmd.Flags().StringVar(&provider, "provider", "", "embedding provider name (default: from config / openai-compatible)")
	cmd.Flags().StringVar(&model, "model", "", "embedding model name (default: from config / EMBEDDING_MODEL)")
	return cmd
}

// runEmbed batches pending chunks, calls the provider, ensures the vec
// virtual table exists with the dimension the provider returned, and
// stores each vector. Returns (embedded, skipped, err).
func runEmbed(ctx context.Context, db *sqlite.DB, prov embedding.Provider, pending []store.ChunkRef, progress writer) (int, int, error) {
	if len(pending) == 0 {
		return 0, 0, nil
	}

	// We embed all chunks in one Embed call and let the provider chunk
	// internally. This keeps the dimension known after the first response,
	// which is when EnsureModelTable can be safely called.
	inputs := make([]string, len(pending))
	for i, c := range pending {
		inputs[i] = c.Content
	}
	vectors, err := prov.Embed(ctx, inputs)
	if err != nil {
		return 0, 0, err
	}
	if len(vectors) != len(pending) {
		return 0, 0, fmt.Errorf("embed: provider returned %d vectors for %d chunks", len(vectors), len(pending))
	}
	dim := len(vectors[0])
	if dim == 0 {
		return 0, 0, fmt.Errorf("embed: provider returned empty vector")
	}

	tableName, err := db.EnsureModelTable(ctx, prov.Name(), prov.Model(), dim)
	if err != nil {
		return 0, 0, err
	}

	embedded, skipped := 0, 0
	for i, ref := range pending {
		hit, err := db.InsertChunkVector(ctx, store.VectorInsert{
			ChunkID:       ref.ChunkID,
			VecTable:      tableName,
			Provider:      prov.Name(),
			Model:         prov.Model(),
			Dimension:     dim,
			Vector:        vectors[i],
			ContentSHA256: ref.ContentSHA256,
		})
		if err != nil {
			return embedded, skipped, fmt.Errorf("store chunk %s: %w", ref.ChunkID, err)
		}
		if hit {
			skipped++
		} else {
			embedded++
		}
		if progress != nil && (i+1)%100 == 0 {
			fmt.Fprintf(progress, "embedded %d/%d\n", i+1, len(pending))
		}
	}
	return embedded, skipped, nil
}

type writer interface {
	Write([]byte) (int, error)
}

func embedBatchSize(cfg *config.Config) int {
	if cfg.Enrichment.Embedding.BatchSize > 0 {
		return cfg.Enrichment.Embedding.BatchSize
	}
	return 64
}

func estRequests(n, batch int) int {
	if batch <= 0 {
		return n
	}
	r := n / batch
	if n%batch != 0 {
		r++
	}
	return r
}
