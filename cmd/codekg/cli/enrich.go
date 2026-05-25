package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/enricher/llm"
	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser/treesitter"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

var newLLMProvider = buildLLMProvider

func newEnrichCmd(rf *rootFlags) *cobra.Command {
	var (
		repoPath string
		kindCSV  string
		limit    int
		dryRun   bool
		force    bool
	)
	cmd := &cobra.Command{
		Use:   "enrich",
		Short: "Generate opt-in LLM summaries for indexed code entities",
		Long:  "enrich selects indexed entities, applies privacy deny filters, and optionally calls a configured LLM provider to populate entities.summary. Use --dry-run first to inspect what would be sent.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWithEnv(rf.configFile, rf.envFile)
			if err != nil {
				return err
			}
			dbPath, err := resolveDBPath(rf, cfg, repoPath)
			if err != nil {
				return err
			}
			db, err := sqlite.Open(cmd.Context(), dbPath)
			if err != nil {
				return err
			}
			defer db.Close()

			repoID := ""
			if strings.TrimSpace(repoPath) != "" {
				abs, err := filepath.Abs(repoPath)
				if err != nil {
					return fmt.Errorf("resolve repo path: %w", err)
				}
				repoID = treesitter.RepoID(abs)
			}
			kinds, err := parseEntityKinds(kindCSV)
			if err != nil {
				return err
			}
			entities, err := db.ListEntitiesForEnrichment(cmd.Context(), repoID, kinds, limit)
			if err != nil {
				return err
			}
			selected, denied := filterDeniedEntities(entities, append(cfg.Parser.Exclude, cfg.Enrichment.Privacy.DenyPaths...))
			report := enrichReport{
				Provider:                 firstNonEmpty(cfg.Enrichment.LLM.Provider, "openai-compatible"),
				Model:                    cfg.Enrichment.LLM.Model,
				SelectedEntities:         len(selected),
				DeniedByPrivacyFilter:    denied,
				Characters:               totalPromptChars(selected),
				EstimatedRequests:        estimateRequests(len(selected), cfg.Enrichment.LLM.BatchSize),
				DatabasePath:             dbPath,
				DryRun:                   dryRun,
				SelectedEntityReferences: selectedEntityNames(selected, 10),
			}
			if dryRun {
				printEnrichReport(cmd.OutOrStdout(), report)
				return nil
			}
			provider, err := newLLMProvider(cfg)
			if err != nil {
				return err
			}
			renderer, err := llm.NewPromptRenderer(cfg.Enrichment.LLM)
			if err != nil {
				return err
			}
			result := runEnrichment(cmd.Context(), db, provider, renderer, selected, force, cfg.Enrichment.LLM)
			report.Provider = provider.Name()
			report.Model = provider.Model()
			report.Completed = result.Completed
			report.Skipped = result.Skipped
			report.Errors = result.Errors
			printEnrichReport(cmd.OutOrStdout(), report)
			return nil
		},
	}
	cmd.Flags().StringVar(&repoPath, "repo", "", "repo path to enrich (default: current directory/default DB scope)")
	cmd.Flags().StringVar(&kindCSV, "kind", "", "comma-separated entity kinds to enrich (e.g. function,class,struct)")
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum number of candidate entities before privacy filtering")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report what would be enriched without making network calls")
	cmd.Flags().BoolVar(&force, "force", false, "re-summarize even when prompt+content hash already exists")
	return cmd
}

type enrichRunResult struct {
	Completed int
	Skipped   int
	Errors    int
}

type enrichReport struct {
	Provider                 string
	Model                    string
	SelectedEntities         int
	DeniedByPrivacyFilter    int
	Characters               int
	EstimatedRequests        int
	DatabasePath             string
	DryRun                   bool
	Completed                int
	Skipped                  int
	Errors                   int
	SelectedEntityReferences []string
}

func runEnrichment(ctx context.Context, db store.EnrichmentStore, provider llm.Provider, renderer llm.PromptRenderer, entities []model.CodeEntity, force bool, cfg config.LLMConfig) enrichRunResult {
	var result enrichRunResult
	for _, entity := range entities {
		system, user, promptHash, err := renderer.RenderEntity(entity)
		if err != nil {
			result.Errors++
			continue
		}
		contentHash := entityContentHash(entity)
		owner := store.EnrichmentOwner{Kind: "entity", ID: entity.ID}
		if !force {
			prior, ok, err := db.GetEnrichment(ctx, owner, provider.Name(), provider.Model(), promptHash)
			if err != nil {
				result.Errors++
				continue
			}
			if ok && prior.ContentSHA256 == contentHash {
				result.Skipped++
				continue
			}
		}
		summary, err := provider.Complete(ctx, llm.Request{
			SystemPrompt: system,
			UserPrompt:   user,
			MaxTokens:    cfg.MaxTokens,
			Temperature:  cfg.Temperature,
		})
		if err != nil {
			result.Errors++
			continue
		}
		if err := db.InsertEnrichment(ctx, store.EnrichmentRecord{
			OwnerKind:     owner.Kind,
			OwnerID:       owner.ID,
			Provider:      provider.Name(),
			Model:         provider.Model(),
			PromptHash:    promptHash,
			ContentSHA256: contentHash,
			Summary:       summary,
			CreatedAt:     time.Now().UTC(),
		}); err != nil {
			result.Errors++
			continue
		}
		result.Completed++
	}
	return result
}

func buildLLMProvider(cfg *config.Config) (llm.Provider, error) {
	apiKey := ""
	if strings.TrimSpace(cfg.Enrichment.LLM.Provider) != "codex-cli" {
		var err error
		apiKey, err = cfg.ResolveLLMAPIKey()
		if err != nil {
			return nil, err
		}
	}
	return llm.New(llm.Config{
		Provider:    cfg.Enrichment.LLM.Provider,
		BaseURL:     cfg.Enrichment.LLM.BaseURL,
		Model:       cfg.Enrichment.LLM.Model,
		APIKey:      apiKey,
		Command:     cfg.Enrichment.LLM.Command,
		MaxTokens:   cfg.Enrichment.LLM.MaxTokens,
		Temperature: cfg.Enrichment.LLM.Temperature,
		MaxRetries:  cfg.Enrichment.LLM.MaxRetries,
	})
}

func parseEntityKinds(raw string) ([]model.EntityType, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var out []model.EntityType
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(strings.ToLower(part))
		if part == "" {
			continue
		}
		out = append(out, model.EntityType(part))
	}
	return out, nil
}

func filterDeniedEntities(entities []model.CodeEntity, patterns []string) ([]model.CodeEntity, int) {
	var selected []model.CodeEntity
	denied := 0
	for _, entity := range entities {
		if deniedByPattern(entity.FilePath, patterns) {
			denied++
			continue
		}
		selected = append(selected, entity)
	}
	return selected, denied
}

func deniedByPattern(path string, patterns []string) bool {
	path = filepath.ToSlash(path)
	for _, pattern := range patterns {
		pattern = filepath.ToSlash(strings.TrimSpace(pattern))
		if pattern == "" {
			continue
		}
		if ok, _ := doublestar.PathMatch(pattern, path); ok {
			return true
		}
	}
	return false
}

func entityContentHash(e model.CodeEntity) string {
	sum := sha256.Sum256([]byte(qualifiedNameCLI(e) + "\x00" + e.Signature + "\x00" + e.DocString + "\x00" + e.Body))
	return hex.EncodeToString(sum[:])
}

func totalPromptChars(entities []model.CodeEntity) int {
	total := 0
	for _, e := range entities {
		total += len(e.Signature) + len(e.DocString) + len(e.Body)
	}
	return total
}

func estimateRequests(count, batchSize int) int {
	if count == 0 {
		return 0
	}
	if batchSize <= 0 {
		batchSize = 1
	}
	return int(math.Ceil(float64(count) / float64(batchSize)))
}

func printEnrichReport(w interface{ Write([]byte) (int, error) }, r enrichReport) {
	fmt.Fprintf(w, "enrich_summary dry_run=%t provider=%s model=%s selected_entities=%d denied_by_privacy_filter=%d characters=%d estimated_requests=%d completed=%d skipped=%d errors=%d db=%s\n",
		r.DryRun, r.Provider, r.Model, r.SelectedEntities, r.DeniedByPrivacyFilter, r.Characters,
		r.EstimatedRequests, r.Completed, r.Skipped, r.Errors, r.DatabasePath)
	for _, ref := range r.SelectedEntityReferences {
		fmt.Fprintf(w, "  %s\n", ref)
	}
}

func selectedEntityNames(entities []model.CodeEntity, limit int) []string {
	var out []string
	for _, entity := range entities {
		out = append(out, qualifiedNameCLI(entity))
		if len(out) >= limit {
			return out
		}
	}
	return out
}

func qualifiedNameCLI(e model.CodeEntity) string {
	if e.Metadata != nil {
		if q := e.Metadata["qualified_name"]; q != "" {
			return q
		}
	}
	if e.Name != "" {
		return e.Name
	}
	return e.ID
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
