package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/enricher/llm"
	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

const agentSystemPrompt = `You answer questions about a code repository using only the provided retrieved context.
Be concise. Cite file paths and line ranges for factual claims.
If the context is insufficient, say what is missing instead of guessing.`

func newAgentCmd(rf *rootFlags) *cobra.Command {
	var (
		limit       int
		repoID      string
		repoPath    string
		maxHops     int
		relFilter   string
		direction   string
		showContext bool
		verbose     bool
		asJSON      bool
	)
	cmd := &cobra.Command{
		Use:   "agent <question>",
		Short: "Answer code questions using retrieved context and a configured LLM",
		Long:  "agent retrieves code context with the same keyword+vector+graph pipeline as query, then sends selected context to the configured LLM provider to produce a cited answer.",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWithEnv(rf.configFile, rf.envFile)
			if err != nil {
				return err
			}
			question := strings.TrimSpace(strings.Join(args, " "))
			if question == "" {
				return fmt.Errorf("question is required")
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

			result, err := runHybridQuery(ctx, db, cfg, hybridQueryOptions{
				Query:          question,
				Limit:          limit,
				RepoID:         repoID,
				UseFulltext:    true,
				UseVector:      true,
				GraphHops:      maxHops,
				Direction:      direction,
				RelationFilter: relFilter,
			})
			if err != nil {
				return err
			}
			contexts := buildAgentContexts(result.Hits, limit)
			if len(contexts) == 0 {
				if asJSON {
					enc := json.NewEncoder(cmd.OutOrStdout())
					enc.SetIndent("", "  ")
					return enc.Encode(agentResponse{
						Answer:   "I couldn't find relevant code context to answer that question.",
						Context:  contexts,
						Warnings: result.Warnings,
					})
				}
				fmt.Fprintln(cmd.OutOrStdout(), "I couldn't find relevant code context to answer that question.")
				return nil
			}

			provider, err := newLLMProvider(cfg)
			if err != nil {
				return fmt.Errorf("LLM provider: %w", err)
			}
			llmReq := llm.Request{
				SystemPrompt: agentSystemPrompt,
				UserPrompt:   renderAgentPrompt(question, contexts),
				MaxTokens:    cfg.Enrichment.LLM.MaxTokens,
				Temperature:  cfg.Enrichment.LLM.Temperature,
			}
			answer, err := provider.Complete(ctx, llmReq)
			if err != nil {
				return err
			}
			answer = strings.TrimSpace(answer)
			if answer == "" {
				answer = "The configured LLM returned an empty answer."
			}
			response := agentResponse{
				Answer:    answer,
				Citations: agentCitations(contexts),
				Context:   contexts,
				Warnings:  result.Warnings,
			}
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(response)
			}
			if verbose {
				for _, warning := range response.Warnings {
					fmt.Fprintf(cmd.OutOrStdout(), "warning: %s\n", warning)
				}
				printLLMExchange(cmd.OutOrStdout(), llmReq, answer)
				if showContext {
					fmt.Fprintln(cmd.OutOrStdout())
					fmt.Fprintln(cmd.OutOrStdout(), "CONTEXT")
					printAgentContexts(cmd.OutOrStdout(), response.Context)
				}
				return nil
			}
			printAgentAnswer(cmd.OutOrStdout(), response, showContext)
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 5, "maximum number of retrieved entities to send as context")
	cmd.Flags().StringVar(&repoID, "repo", "", "restrict retrieval to a single repo ID (default: all repos)")
	cmd.Flags().StringVar(&repoPath, "repo-path", "", "repo path used to resolve the default DB (mirrors `codekg index <path>`); ignored when --db is set")
	cmd.Flags().IntVar(&maxHops, "max-hops", 2, "maximum graph hops; pass 0 to disable graph")
	cmd.Flags().StringVar(&relFilter, "rel", "", "comma-separated relation type filter for graph expansion")
	cmd.Flags().StringVar(&direction, "direction", "both", "graph expansion direction: outgoing|incoming|both")
	cmd.Flags().BoolVar(&showContext, "show-context", false, "append retrieved context below the answer")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "print the LLM request and response")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON with answer, citations, and context")
	return cmd
}

type agentResponse struct {
	Answer    string         `json:"answer"`
	Citations []string       `json:"citations,omitempty"`
	Context   []agentContext `json:"context,omitempty"`
	Warnings  []string       `json:"warnings,omitempty"`
}

type agentContext struct {
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	QualifiedName string  `json:"qualified_name"`
	Location      string  `json:"location"`
	Signature     string  `json:"signature,omitempty"`
	DocString     string  `json:"doc_string,omitempty"`
	Summary       string  `json:"summary,omitempty"`
	Snippet       string  `json:"snippet,omitempty"`
	Source        string  `json:"source"`
	Score         float64 `json:"score"`
}

func buildAgentContexts(hits []store.ScoredEntity, limit int) []agentContext {
	if limit <= 0 {
		limit = 5
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]agentContext, 0, len(hits))
	for _, hit := range hits {
		entity := hit.Entity
		qname := entity.Metadata["qualified_name"]
		if qname == "" {
			qname = entity.Name
		}
		out = append(out, agentContext{
			Kind:          string(entity.Type),
			Name:          entity.Name,
			QualifiedName: qname,
			Location:      entityLocation(entity),
			Signature:     strings.TrimSpace(firstNonEmpty(entity.Signature, entity.Metadata["signature"])),
			DocString:     strings.TrimSpace(entity.DocString),
			Summary:       strings.TrimSpace(entity.Summary),
			Snippet:       boundedSnippet(entity.Body, 1200),
			Source:        hit.Source,
			Score:         hit.Score,
		})
	}
	return out
}

func renderAgentPrompt(question string, contexts []agentContext) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Question: %s\n\n", question)
	fmt.Fprintln(&b, "Retrieved context:")
	for i, ctx := range contexts {
		fmt.Fprintf(&b, "\n[%d] %s %s at %s\n", i+1, ctx.Kind, ctx.QualifiedName, ctx.Location)
		if ctx.Signature != "" {
			fmt.Fprintf(&b, "Signature: %s\n", ctx.Signature)
		}
		if ctx.DocString != "" {
			fmt.Fprintf(&b, "Doc: %s\n", ctx.DocString)
		}
		if ctx.Summary != "" {
			fmt.Fprintf(&b, "Summary: %s\n", ctx.Summary)
		}
		if ctx.Snippet != "" {
			fmt.Fprintf(&b, "Snippet:\n%s\n", ctx.Snippet)
		}
	}
	fmt.Fprintln(&b, "\nAnswer with citations like `path/to/file.go:10-20`.")
	return b.String()
}

func printAgentAnswer(w io.Writer, response agentResponse, showContext bool) {
	fmt.Fprintln(w, response.Answer)
	if !showContext {
		return
	}
	for _, warning := range response.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "CONTEXT")
	printAgentContexts(w, response.Context)
}

func printAgentContexts(w io.Writer, contexts []agentContext) {
	if len(contexts) == 0 {
		fmt.Fprintln(w, "  (no context)")
		return
	}
	for i, ctx := range contexts {
		fmt.Fprintf(w, "  %2d. %-8s %-50s %s  [%s score=%.3f]\n",
			i+1, ctx.Kind, ctx.QualifiedName, ctx.Location, ctx.Source, ctx.Score)
	}
}

func printLLMExchange(w io.Writer, req llm.Request, response string) {
	fmt.Fprintln(w, "LLM REQUEST")
	fmt.Fprintln(w, "system_prompt:")
	fmt.Fprintln(w, req.SystemPrompt)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "user_prompt:")
	fmt.Fprintln(w, req.UserPrompt)
	fmt.Fprintf(w, "max_tokens: %d\n", req.MaxTokens)
	fmt.Fprintf(w, "temperature: %.3f\n", req.Temperature)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "LLM RESPONSE")
	fmt.Fprintln(w, response)
}

func agentCitations(contexts []agentContext) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(contexts))
	for _, ctx := range contexts {
		if ctx.Location == "" || seen[ctx.Location] {
			continue
		}
		seen[ctx.Location] = true
		out = append(out, ctx.Location)
	}
	return out
}

func entityLocation(entity model.CodeEntity) string {
	if entity.StartLine > 0 && entity.EndLine > 0 {
		return fmt.Sprintf("%s:%d-%d", entity.FilePath, entity.StartLine, entity.EndLine)
	}
	if entity.StartLine > 0 {
		return fmt.Sprintf("%s:%d", entity.FilePath, entity.StartLine)
	}
	return entity.FilePath
}

func boundedSnippet(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	return strings.TrimSpace(s[:max]) + "\n..."
}
