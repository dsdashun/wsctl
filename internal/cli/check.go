package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func newCheckCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "全仓源数据与跨文件门禁校验（只读）",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadAndValidate(true)
			if err != nil {
				return err
			}
			tRenderStart := time.Now()

			format := app.format
			if format == "" {
				format = "text"
			}
			switch format {
			case "json":
				if err := col.FormatJSON(app.stdout, cfg.SchemaVersion, cfg.Root, ws.Summary); err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 输出 JSON 失败：%v", err)}
				}
				app.printVerbose(cfg, ws, timings, "format", time.Since(tRenderStart))
				if col.HasErrors() || (app.strict && col.HasWarnings()) {
					return &ExitError{Code: 1}
				}
				return nil

			case "text":
				if col.HasErrors() {
					for _, d := range col.Errors() {
						fmt.Fprintln(app.stderr, d.String())
					}
					fmt.Fprintf(app.stderr, "\n%d 个错误。\n", len(col.Errors()))
					app.printVerbose(cfg, ws, timings, "format", time.Since(tRenderStart))
					return &ExitError{Code: 1}
				}
				for _, d := range col.Warnings() {
					fmt.Fprintln(app.stdout, d.String())
				}
				s := ws.Summary
				fmt.Fprintf(app.stdout,
					"人员 %d，方向 %d，里程碑 %d，客户项目 %d，决策与 ADR %d，重点事项 %d 活跃 / %d 总计，图源 %d，参考原文 %d，归档 %d。\n",
					s.People, s.Blocks, s.Milestones, s.Projects, s.Decisions, s.IssuesActive, s.IssuesTotal, s.Diagrams, s.References, s.Archive)
				app.printVerbose(cfg, ws, timings, "format", time.Since(tRenderStart))
				if app.strict && col.HasWarnings() {
					fmt.Fprintf(app.stderr, "严格模式失败：存在 %d 条提醒。\n", len(col.Warnings()))
					return &ExitError{Code: 1}
				}
				if !col.HasWarnings() {
					fmt.Fprintln(app.stdout, "校验通过。")
				} else {
					fmt.Fprintf(app.stdout, "校验通过，%d 条提醒。\n", len(col.Warnings()))
				}
				return nil

			default:
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 不支持的输出格式：%q（支持 text 或 json）", format)}
			}
		},
	}
}
