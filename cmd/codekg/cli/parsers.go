package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/walterfan/lazy-rabbit-coder/internal/parser/treesitter"
)

func newParsersCmd(_ *rootFlags) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "parsers",
		Short: "List registered language parsers and their relation guarantees",
		RunE: func(cmd *cobra.Command, _ []string) error {
			infos := treesitter.NewDefaultRegistry().Languages()
			if jsonOut {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(infos)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "LANGUAGE\tEXTENSIONS\tRELATIONS")
			for _, p := range infos {
				fmt.Fprintf(tw, "%s\t%s\t%s\n",
					p.Language,
					strings.Join(p.Extensions, ","),
					strings.Join(p.Relations, ","),
				)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	return cmd
}
