package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/store"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
)

func newListCmd(rf *rootFlags) *cobra.Command {
	var (
		asJSON   bool
		repoID   string
		repoPath string
		kindRaw  string
		limit    int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List indexed entities and source paths",
		Long:  "list prints the indexed code entities in the selected knowledge base with their source paths and line ranges.",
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
			kinds, err := parseEntityKinds(kindRaw)
			if err != nil {
				return err
			}
			db, err := sqlite.OpenReadOnly(cmd.Context(), dbPath)
			if err != nil {
				return err
			}
			defer db.Close()

			entities, err := db.ListEntities(cmd.Context(), store.EntityListOptions{
				RepoID: repoID,
				Kinds:  kinds,
				Limit:  limit,
			})
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(entities)
			}
			if len(entities) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "(no entities)")
				return nil
			}
			for _, e := range entities {
				fmt.Fprintf(cmd.OutOrStdout(), "%-10s %-60s %s:%d-%d\n",
					string(e.Type), displayEntity(e), e.FilePath, e.StartLine, e.EndLine)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of a table")
	cmd.Flags().StringVar(&repoID, "repo", "", "restrict to a single repo ID (default: all repos)")
	cmd.Flags().StringVar(&repoPath, "repo-path", "", "repo path used to resolve the default DB; ignored when --db is set")
	cmd.Flags().StringVar(&kindRaw, "kind", "", "comma-separated entity kind filter (for example: function,class)")
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum number of entities to list (default: all)")
	return cmd
}
