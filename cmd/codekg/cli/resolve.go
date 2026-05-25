package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/config"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser/treesitter"
	"github.com/walterfan/lazy-rabbit-coder/internal/store/sqlite"
	"github.com/walterfan/lazy-rabbit-coder/internal/syncer"
)

func newResolveCmd(rf *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "resolve <path>",
		Short: "Resolve staged cross-file code relations for an indexed repo",
		Long:  "resolve walks relations_unresolved for a repo, binds textual CALLS/EXTENDS/IMPLEMENTS candidates to indexed entity IDs, and writes weighted relations rows.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWithEnv(rf.configFile, rf.envFile)
			if err != nil {
				return err
			}
			repoPath, err := filepath.Abs(args[0])
			if err != nil {
				return fmt.Errorf("resolve repo path: %w", err)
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
			sum, err := (&syncer.Resolver{Store: db}).Resolve(cmd.Context(), treesitter.RepoID(repoPath))
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "resolve_summary resolved_relations=%d unresolved_relations=%d db=%s\n",
				sum.ResolvedEdges, sum.UnresolvedRelations, dbPath)
			return nil
		},
	}
}
