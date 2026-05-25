package cli

import "github.com/spf13/cobra"

// graph, repo, and mcp are scaffolded with help text in tier-1 so users
// (and agent clients) see the full surface from day one. The runtime is
// delivered by later changes; each command points at the change ID that
// will implement it.

func newRepoCmd(_ *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "repo",
		Short: "Manage indexed repositories",
		Long:  "repo will list, show, and remove repositories registered in the local codekg database.",
	}
	cmd.AddCommand(
		&cobra.Command{
			Use: "list", Short: "List indexed repositories",
			RunE: func(cmd *cobra.Command, args []string) error {
				return notImplemented("codekg-cli-foundation (repo subcommands deferred)")
			},
		},
		&cobra.Command{
			Use: "show <id>", Short: "Show repository metadata",
			RunE: func(cmd *cobra.Command, args []string) error {
				return notImplemented("codekg-cli-foundation (repo subcommands deferred)")
			},
		},
		&cobra.Command{
			Use: "remove <id>", Short: "Remove a repository and its entities",
			RunE: func(cmd *cobra.Command, args []string) error {
				return notImplemented("codekg-cli-foundation (repo subcommands deferred)")
			},
		},
	)
	return cmd
}

func newMCPCmd(_ *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run the stdio MCP server for AI-agent clients (deferred to codekg-mcp-server)",
		Long:  "mcp will run a stdio MCP server that exposes index, query, graph, and entity-lookup tools to AI-agent clients. Implementation lands in the codekg-mcp-server change.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return notImplemented("codekg-mcp-server")
		},
	}
}
