package cli

import (
	"time"

	"github.com/dsdashun/wsctl/internal/renderer"
	"github.com/spf13/cobra"
)

func newPlansCmd(app *appCtx) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "plans",
		Short: "输出施工计划与契约漂移",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			if err := cfg.RequireLayer("plans"); err != nil {
				return err
			}
			start := time.Now()
			out := renderer.RenderPlans(ws, all)
			app.printVerbose(cfg, ws, timings, "render", time.Since(start))
			if err := app.printView("plans", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "包含已收口计划")
	return cmd
}
