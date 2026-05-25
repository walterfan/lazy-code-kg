// Command codekg is the CLI entry point for the codekg knowledge base.
//
// The CLI ships local indexing, listing, query, graph, enrichment, and agent
// commands. Deferred commands still return a clear "not yet implemented;
// tracked by <change-id>" error so users (and agent clients reading help) know
// which OpenSpec change will land them.
package main

import (
	"fmt"
	"os"

	"github.com/walterfan/lazy-rabbit-coder/cmd/codekg/cli"
)

func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
