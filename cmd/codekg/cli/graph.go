package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/retriever"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

func newGraphCmd(rf *rootFlags) *cobra.Command {
	var (
		entityRef string
		hops      int
		relFilter string
		direction string
		format    string
		asJSON    bool
		repoID    string
		repoPath  string
	)
	cmd := &cobra.Command{
		Use:   "graph --entity <id-or-name>",
		Short: "Inspect the code knowledge graph",
		Long:  "graph renders the subgraph reachable from an entity within a bounded hop count.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWithEnv(rf.configFile, rf.envFile)
			if err != nil {
				return err
			}
			if strings.TrimSpace(entityRef) == "" {
				return fmt.Errorf("--entity is required")
			}
			if asJSON {
				format = "json"
			}
			dbPath, err := resolveDBPath(rf, cfg, repoPath)
			if err != nil {
				return err
			}
			db, err := sqlite.OpenReadOnly(cmd.Context(), dbPath)
			if err != nil {
				return err
			}
			defer db.Close()

			seeds, err := db.FindEntities(cmd.Context(), repoID, entityRef)
			if err != nil {
				return err
			}
			if len(seeds) == 0 {
				return fmt.Errorf("entity %q not found", entityRef)
			}
			if len(seeds) > 1 {
				printCandidates(cmd.ErrOrStderr(), seeds)
				return fmt.Errorf("ambiguous entity %q; pass an exact ID or qualified name", entityRef)
			}
			relTypes, err := parseRelationTypes(relFilter)
			if err != nil {
				return err
			}
			dir, err := parseGraphDirection(direction)
			if err != nil {
				return err
			}
			res, err := (&retriever.GraphRetriever{Store: db}).Expand(cmd.Context(), seeds, retriever.GraphOptions{
				MaxHops:       hops,
				RelationTypes: relTypes,
				Direction:     dir,
			})
			if err != nil {
				return err
			}
			return renderGraph(cmd.OutOrStdout(), res.SubGraph, format)
		},
	}
	cmd.Flags().StringVar(&entityRef, "entity", "", "entity ID, qualified name, or unique name to expand from")
	cmd.Flags().IntVar(&hops, "hops", 2, "maximum graph hops to traverse")
	cmd.Flags().StringVar(&relFilter, "rel", "", "comma-separated relation type filter")
	cmd.Flags().StringVar(&direction, "direction", "both", "expansion direction: outgoing|incoming|both")
	cmd.Flags().StringVar(&format, "format", "table", "output format: table|json|mermaid|dot")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON output (alias for --format json)")
	cmd.Flags().StringVar(&repoID, "repo", "", "restrict entity lookup to a repo ID")
	cmd.Flags().StringVar(&repoPath, "repo-path", "", "repo path used to resolve the default DB; ignored when --db is set")
	return cmd
}

func parseRelationTypes(raw string) ([]model.RelationType, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var out []model.RelationType
	for _, part := range strings.Split(raw, ",") {
		part = strings.ToUpper(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		out = append(out, model.RelationType(part))
	}
	return out, nil
}

func parseGraphDirection(raw string) (store.GraphDirection, error) {
	switch store.GraphDirection(strings.ToLower(strings.TrimSpace(raw))) {
	case "", store.GraphBoth:
		return store.GraphBoth, nil
	case store.GraphOutgoing:
		return store.GraphOutgoing, nil
	case store.GraphIncoming:
		return store.GraphIncoming, nil
	default:
		return "", fmt.Errorf("invalid direction %q (want outgoing, incoming, both)", raw)
	}
}

func printCandidates(w interface{ Write([]byte) (int, error) }, candidates []model.CodeEntity) {
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	_, _ = fmt.Fprintln(w, "ambiguous entity; candidates:")
	for _, c := range candidates {
		_, _ = fmt.Fprintf(w, "  %s\t%s\t%s:%d-%d\n", c.ID, displayEntity(c), c.FilePath, c.StartLine, c.EndLine)
	}
}

func renderGraph(w interface{ Write([]byte) (int, error) }, g model.SubGraph, format string) error {
	switch strings.ToLower(format) {
	case "", "table":
		fmt.Fprintln(w, "NODES")
		for _, n := range g.Nodes {
			fmt.Fprintf(w, "%s\t%s\t%s:%d-%d\n", n.ID, displayEntity(n), n.FilePath, n.StartLine, n.EndLine)
		}
		fmt.Fprintln(w, "EDGES")
		for _, e := range g.Edges {
			fmt.Fprintf(w, "%s\t%s\t%s\tweight=%.3f\t%s\n", e.SourceID, e.Type, e.TargetID, e.Weight, e.Context)
		}
		return nil
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(g)
	case "mermaid":
		fmt.Fprintln(w, "graph TD")
		for _, e := range g.Edges {
			fmt.Fprintf(w, "  %q -->|%s| %q\n", e.SourceID, e.Type, e.TargetID)
		}
		return nil
	case "dot":
		fmt.Fprintln(w, "digraph codekg {")
		for _, e := range g.Edges {
			fmt.Fprintf(w, "  %q -> %q [label=%q];\n", e.SourceID, e.TargetID, string(e.Type))
		}
		fmt.Fprintln(w, "}")
		return nil
	default:
		return fmt.Errorf("invalid format %q (want table, json, mermaid, dot)", format)
	}
}

func displayEntity(e model.CodeEntity) string {
	if q := e.Metadata["qualified_name"]; q != "" {
		return q
	}
	if e.Name != "" {
		return e.Name
	}
	return e.ID
}
