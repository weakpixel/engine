package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/gen"
)

func newGenCmd() *cobra.Command {
	var scripts bool
	cmd := &cobra.Command{
		Use:   "gen [package patterns]",
		Short: "Generate Game Object code and the GOD file from +game:* markers, and script glue from +script:export",
		Long: "gen generates the Game Object code and the GOD file of the packages matching the patterns\n" +
			"(default: the current package), and zz__script.go for the functions marked +script:export.\n" +
			"Only the target packages' generated files are written or removed.\n" +
			"With --scripts it writes instead the GOD file of the components that the script libraries\n" +
			"under the asset root declare (<package>/lib/<name>/*.gs), scripts.god.json in the specs folder.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if scripts {
				if len(args) > 0 {
					return fmt.Errorf("gen --scripts takes no package patterns")
				}
				return gen.RunScripts(".")
			}
			return gen.Run(gen.Options{Patterns: args})
		},
	}
	cmd.Flags().BoolVar(&scripts, "scripts", false, "generate the GOD file of the script libraries' components")

	return cmd
}
