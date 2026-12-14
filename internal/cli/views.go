package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/layer"
	"github.com/dsdashun/wsctl/internal/renderer"
	"github.com/spf13/cobra"
)

func (a *appCtx) printView(viewName, content string) error {
	format := a.format
	if format == "" || format == "md" || format == "text" {
		fmt.Fprint(appStdout(a), content)
		if len(content) > 0 && content[len(content)-1] != '\n' {
			fmt.Fprintln(appStdout(a))
		}
		return nil
	}
	if format == "json" {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(map[string]any{
			"view":    viewName,
			"content": content,
		})
	}
	return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 不支持的输出格式：%q", format)}
}

func appStdout(a *appCtx) interface{ Write([]byte) (int, error) } {
	return a.stdout
}

func newIndexCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "index [block|layer]",
		Short: "实时投影全仓、指定方向或 Layer 的文件地图",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			target := ""
			if len(args) == 1 {
				target = args[0]
				if cfg.HasLayers() {
					if err := cfg.RequireLayer(target); err != nil {
						return err
					}
				} else {
					if err := cfg.RequireModule("portfolio"); err != nil {
						return err
					}
					if target != "ALL" && !cfg.HasBlock(target) {
						return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 未知方向 ID：%s", target)}
					}
				}
			}
			t0 := time.Now()
			out := renderer.RenderCatalog(cfg, ws, target)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("index", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
}

func newStatusCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "输出内容状态、草稿清单与复核排期",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			t0 := time.Now()
			out := renderer.RenderStatus(cfg, ws)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("status", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
}

func newOverviewCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "overview",
		Short: "输出投入方向总览",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("portfolio"); err != nil {
				return err
			}
			t0 := time.Now()
			out := renderer.RenderOverview(cfg, ws, false)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("overview", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
}

func newMilestonesCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "milestones",
		Short: "输出方向里程碑与客户节点日历",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("portfolio"); err != nil {
				return err
			}
			t0 := time.Now()
			out := renderer.RenderMilestones(cfg, ws)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("milestones", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
}

func newEngagementsCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "engagements",
		Short: "输出跨方向客户项目总表",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("projects"); err != nil {
				return err
			}
			t0 := time.Now()
			out := renderer.RenderEngagements(cfg, ws)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("engagements", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
}

func newTeamCmd(app *appCtx) *cobra.Command {
	var csvPath string
	cmd := &cobra.Command{
		Use:   "team",
		Short: "输出人员视图或导出 UTF-8 BOM CSV",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("team"); err != nil {
				return err
			}
			t0 := time.Now()
			if csvPath != "" {
				target, err := renderer.EnsureOutsideRepo(cfg.Root, csvPath, "--csv")
				if err != nil {
					return err
				}
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 创建导出目录失败：%v", err)}
				}
				if err := os.WriteFile(target, []byte(renderer.RenderCSV(ws.People)), 0o644); err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 写入 CSV 失败：%v", err)}
				}
				app.printVerbose(cfg, ws, timings, "csv", time.Since(t0))
				fmt.Fprintf(app.stdout, "人员 CSV 已导出：%s\n", target)
				return app.strictCheck(col)
			}
			out := renderer.RenderTeam(cfg, ws, false)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("team", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
	cmd.Flags().StringVar(&csvPath, "csv", "", "导出 UTF-8 BOM 人员 CSV 到仓库外路径")
	return cmd
}

func newDecisionsCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "decisions",
		Short: "输出根级决策与方向级 ADR 总索引",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			if mount, mounted := cfg.LayerMount("adr"); mounted {
				switch app.format {
				case "", "md", "text", "json":
				default:
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 不支持的输出格式：%q（支持 md 或 json）", app.format)}
				}
				plugin, _ := (layer.Registry{}).Lookup("adr")
				t0 := time.Now()
				out, err := renderer.RenderLayerList(mount, plugin.CommandSpec(), ws, renderer.LayerListFilter{}, app.format)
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
			if !cfg.Modules.Decisions {
				if cfg.HasLayers() {
					return cfg.RequireLayer("adr")
				}
				return cfg.RequireModule("decisions")
			}
			t0 := time.Now()
			out := renderer.RenderDecisions(cfg, ws, false)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("decisions", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
}

func newWeeklyDraftCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "weekly-draft",
		Short: "汇总近期进展与逾期提醒，输出周报底稿",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, today, timings, err := app.loadChecked(true, func(cfg *config.Config) error {
				if cfg.HasLayers() {
					return &config.ConfigError{Code: "WS-CFG-004", Msg: "weekly-draft 仅适用于知识工作区，不支持 layers 装配仓库"}
				}
				return nil
			})
			if err != nil {
				return err
			}
			t0 := time.Now()
			out := renderer.RenderWeeklyDraft(cfg, ws, col.Warnings(), today)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("weekly-draft", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
}

func newExportCmd(app *appCtx) *cobra.Command {
	var outDir string
	var checkOnly bool
	cmd := &cobra.Command{
		Use:   "export",
		Short: "导出全部静态视图与 CSV 到仓库外目录",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if outDir == "" {
				return &ExitError{Code: 2, Msg: "ERROR 必须指定 --out <仓外目录>"}
			}
			cfg, ws, col, _, timings, err := app.loadChecked(true)
			if err != nil {
				return err
			}
			targetDir, err := renderer.EnsureOutsideRepo(cfg.Root, outDir, "--out")
			if err != nil {
				return err
			}
			t0 := time.Now()
			if err := renderer.ExportAll(cfg, ws, targetDir, checkOnly); err != nil {
				var ce *config.ConfigError
				if errors.As(err, &ce) && ce.Code == "WS-EXPORT-002" {
					fmt.Fprintf(app.stderr, "ERROR %s\n", ce.Msg)
					return &ExitError{Code: 1}
				}
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 导出失败：%v", err)}
			}
			app.printVerbose(cfg, ws, timings, "export", time.Since(t0))
			if checkOnly {
				fmt.Fprintf(app.stdout, "视图校验通过：%s\n", targetDir)
			} else {
				fmt.Fprintf(app.stdout, "视图已生成：%s\n", targetDir)
			}
			return app.strictCheck(col)
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "导出目录（必须在仓库外）")
	cmd.Flags().BoolVar(&checkOnly, "check", false, "校验导出目录内容是否与生成结果一致，不写入文件")
	return cmd
}
