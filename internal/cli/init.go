package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/dsdashun/wsctl/internal/scaffold"
	"github.com/spf13/cobra"
)

func newInitCmd(app *appCtx) *cobra.Command {
	var preset string
	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "在目标目录生成 .ws.yaml 与最小合法工作区目录骨架",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			today, err := app.parseToday()
			if err != nil {
				return err
			}
			targetDir := app.rootFlag
			if len(args) == 1 {
				targetDir = args[0]
			}
			if targetDir == "" {
				wd, err := os.Getwd()
				if err != nil {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 无法获取当前目录：%v", err)}
				}
				targetDir = wd
			}
			t0 := time.Now()
			if err := scaffold.Init(targetDir, preset, today); err != nil {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 初始化失败：%v", err)}
			}
			if app.verbose {
				fmt.Fprintf(app.stderr, "[verbose] init preset=%s dir=%s elapsed=%s\n", preset, targetDir, time.Since(t0).Round(time.Microsecond))
			}
			fmt.Fprintf(app.stdout, "已初始化 %s 工作区骨架：%s\n", preset, targetDir)
			return nil
		},
	}
	cmd.Flags().StringVar(&preset, "preset", "project", "工作区预设模板（team | project | repo）")
	return cmd
}
