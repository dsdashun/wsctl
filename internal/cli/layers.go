package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/layer"
	"github.com/dsdashun/wsctl/internal/renderer"
	"github.com/spf13/cobra"
)

func newLayerCmd(app *appCtx, plugin layer.Layer) *cobra.Command {
	spec := plugin.CommandSpec()
	var statusRaw string
	var all bool
	var query string

	runList := func(hasStatus bool) error {
		switch app.format {
		case "", "md", "text", "json":
		default:
			return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 不支持的输出格式：%q（支持 md 或 json）", app.format)}
		}
		cfg, ws, col, _, timings, err := app.loadChecked(true)
		if err != nil {
			return err
		}
		mount, mounted := cfg.LayerMount(plugin.ID())
		if !mounted {
			if plugin.ID() == "adr" && !cfg.HasLayers() && cfg.Modules.Decisions && !hasStatus && strings.TrimSpace(query) == "" {
				t0 := time.Now()
				out := renderer.RenderDecisions(cfg, ws, false)
				app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
				if err := app.printView("decisions", out); err != nil {
					return err
				}
				return app.strictCheck(col)
			}
			return cfg.RequireLayer(plugin.ID())
		}
		filter := renderer.LayerListFilter{
			HasStatus: hasStatus,
			All:       all,
			Query:     query,
		}
		if hasStatus {
			filter.Statuses = []string{statusRaw}
		}
		t0 := time.Now()
		out, err := renderer.RenderLayerList(mount, spec, ws, filter, app.format)
		if err != nil {
			return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
		}
		app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
		fmt.Fprint(app.stdout, out)
		if len(out) > 0 && out[len(out)-1] != '\n' {
			fmt.Fprintln(app.stdout)
		}
		return app.strictCheck(col)
	}

	cmd := &cobra.Command{
		Use:   spec.Use,
		Short: spec.Short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd.Flags().Changed("status"))
		},
	}
	cmd.Flags().StringVar(&statusRaw, "status", "", fmt.Sprintf("按状态过滤（逗号分隔，可选：%s）", strings.Join(spec.AllowedStatuses, ", ")))
	cmd.Flags().BoolVar(&all, "all", false, "展示该层全部状态文档")
	cmd.Flags().StringVar(&query, "q", "", "按标题、路径、摘要或编号子串过滤")

	listCmd := &cobra.Command{
		Use:   "list",
		Short: fmt.Sprintf("列出并筛选 %s 文档", spec.Use),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd.Flags().Changed("status"))
		},
	}
	listCmd.Flags().StringVar(&statusRaw, "status", "", fmt.Sprintf("按状态过滤（逗号分隔，可选：%s）", strings.Join(spec.AllowedStatuses, ", ")))
	listCmd.Flags().BoolVar(&all, "all", false, "展示该层全部状态文档")
	listCmd.Flags().StringVar(&query, "q", "", "按标题、路径、摘要或编号子串过滤")

	var metaOnly bool
	showCmd := &cobra.Command{
		Use:   "show <target>",
		Short: fmt.Sprintf("检视单篇 %s 文档的元数据、依赖关系与正文", spec.Use),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch app.format {
			case "", "md", "text", "json":
			default:
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 不支持的输出格式：%q（支持 md 或 json）", app.format)}
			}
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			mount, mounted := cfg.LayerMount(plugin.ID())
			if !mounted {
				return cfg.RequireLayer(plugin.ID())
			}
			t0 := time.Now()
			out, err := renderer.RenderLayerShow(mount, spec, ws, args[0], metaOnly, app.format)
			if err != nil {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
			}
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			fmt.Fprint(app.stdout, out)
			if len(out) > 0 && out[len(out)-1] != '\n' {
				fmt.Fprintln(app.stdout)
			}
			return app.strictCheck(col)
		},
	}
	showCmd.Flags().BoolVar(&metaOnly, "meta-only", false, "仅输出元数据卡片与上下游依赖关系")

	cmd.AddCommand(listCmd, showCmd)
	return cmd
}
