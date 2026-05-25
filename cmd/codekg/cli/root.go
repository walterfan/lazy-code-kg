// Package cli builds the codekg cobra command tree. It is split out from
// `main` so that command-level tests can exec the tree in-process.
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Version is overridden at build time via -ldflags "-X .../cli.Version=...".
var Version = "0.1.0-dev"

// rootFlags holds CLI-wide knobs resolved before any subcommand runs.
type rootFlags struct {
	configFile string
	dbPath     string
	envFile    string
}

// NewRootCmd constructs the codekg root command and registers all
// subcommands. It is exported so tests can build a fresh tree per run.
func NewRootCmd() *cobra.Command {
	rf := &rootFlags{}
	cmd := &cobra.Command{
		Use:           "codekg",
		Short:         "Local code knowledge base for AI agents",
		Long:          "codekg parses repositories with tree-sitter, persists entities and relations in SQLite, and answers questions through CLI and (in a later change) MCP.",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
	}
	cmd.PersistentFlags().StringVar(&rf.configFile, "config", "", "path to config YAML (default: $XDG_CONFIG_HOME/codekg/config.yaml)")
	cmd.PersistentFlags().StringVar(&rf.dbPath, "db", "", "SQLite database path (default: $XDG_CACHE_HOME/codekg/<repo-hash>.db)")
	cmd.PersistentFlags().StringVar(&rf.envFile, "env-file", "", "path to .env file (default: ./.env if present). Real env vars always win over .env.")

	cmd.AddCommand(newInitCmd(rf))
	cmd.AddCommand(newUpdateCmd(rf))
	cmd.AddCommand(newIndexCmd(rf))
	cmd.AddCommand(newListCmd(rf))
	cmd.AddCommand(newQueryCmd(rf))
	cmd.AddCommand(newParsersCmd(rf))
	cmd.AddCommand(newEmbedCmd(rf))
	cmd.AddCommand(newEnrichCmd(rf))
	cmd.AddCommand(newAgentCmd(rf))
	cmd.AddCommand(newResolveCmd(rf))
	cmd.AddCommand(newGraphCmd(rf))
	cmd.AddCommand(newRepoCmd(rf))
	cmd.AddCommand(newMCPCmd(rf))

	return cmd
}

// notImplemented returns a uniform error pointing to the change ID that
// will deliver this command.
func notImplemented(changeID string) error {
	return fmt.Errorf("not yet implemented; tracked by %s", changeID)
}
