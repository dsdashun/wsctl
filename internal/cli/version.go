package cli

import (
	"fmt"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/spf13/cobra"
)

func newVersionCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "输出 wsctl 版本与支持的 schema_version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if app.format == "json" {
				fmt.Fprintf(app.stdout, "{\"version\":%q,\"commit\":%q,\"schema_version\":%d}\n",
					Version, Commit, config.SupportedSchemaVersion)
				return nil
			}
			fmt.Fprintf(app.stdout, "wsctl %s (commit: %s, schema_version: %d)\n",
				Version, Commit, config.SupportedSchemaVersion)
			return nil
		},
	}
}
