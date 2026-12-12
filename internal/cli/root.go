package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/loader"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/validator"
	"github.com/spf13/cobra"
)

var (
	Version = "0.2.0"
	Commit  = "local"
)

type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

type appCtx struct {
	rootFlag string
	todayStr string
	format   string
	strict   bool
	verbose  bool
	stdout   io.Writer
	stderr   io.Writer
}

func Execute(args []string, stdout, stderr io.Writer) int {
	app := &appCtx{
		stdout: stdout,
		stderr: stderr,
	}
	rootCmd := newRootCmd(app)
	rootCmd.SetArgs(args)
	rootCmd.SetOut(stdout)
	rootCmd.SetErr(stderr)
	rootCmd.SilenceErrors = true
	rootCmd.SilenceUsage = true

	err := rootCmd.Execute()
	if err == nil {
		return 0
	}
	var ee *ExitError
	if errors.As(err, &ee) {
		if ee.Msg != "" {
			fmt.Fprintln(stderr, ee.Msg)
		}
		return ee.Code
	}
	var ce *config.ConfigError
	if errors.As(err, &ce) {
		fmt.Fprintf(stderr, "ERROR %s\n", ce.Error())
		return 2
	}
	fmt.Fprintf(stderr, "ERROR %v\n", err)
	return 2
}

func newRootCmd(app *appCtx) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "wsctl",
		Short: "基于 Git 的 Markdown + YAML 结构化工作区管理 CLI",
	}
	cmd.PersistentFlags().StringVar(&app.rootFlag, "root", "", "显式指定工作区根目录")
	cmd.PersistentFlags().StringVar(&app.todayStr, "today", "", "指定基准日期 YYYY-MM-DD")
	cmd.PersistentFlags().StringVar(&app.format, "format", "", "输出格式（text | md | json）")
	cmd.PersistentFlags().BoolVar(&app.strict, "strict", false, "严格模式：存在提醒（WARN）时也返回非零退出码")
	cmd.PersistentFlags().BoolVar(&app.verbose, "verbose", false, "打印配置命中、启用模块与阶段耗时")

	cmd.AddCommand(
		newVersionCmd(app),
		newCheckCmd(app),
		newIndexCmd(app),
		newStatusCmd(app),
		newOverviewCmd(app),
		newMilestonesCmd(app),
		newEngagementsCmd(app),
		newTeamCmd(app),
		newDecisionsCmd(app),
		newPlansCmd(app),
		newWeeklyDraftCmd(app),
		newExportCmd(app),
		newIssueCmd(app),
		newInitCmd(app),
		newSchemaCmd(app),
	)
	return cmd
}

func (a *appCtx) parseToday() (time.Time, error) {
	if strings.TrimSpace(a.todayStr) == "" {
		now := time.Now()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(a.todayStr))
	if err != nil {
		return time.Time{}, &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR --today 日期格式应为 YYYY-MM-DD：%q", a.todayStr)}
	}
	return t, nil
}

type runTimings struct {
	cfgDur      time.Duration
	loadDur     time.Duration
	validateDur time.Duration
	totalStart  time.Time
}

func (a *appCtx) loadAndValidate(validateAll bool, configChecks ...func(*config.Config) error) (*config.Config, *model.Workspace, *diag.Collector, time.Time, *runTimings, error) {
	t0 := time.Now()
	today, err := a.parseToday()
	if err != nil {
		return nil, nil, nil, time.Time{}, nil, err
	}

	rootDir := a.rootFlag
	if rootDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, nil, nil, time.Time{}, nil, &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 无法获取当前目录：%v", err)}
		}
		found, err := config.FindRoot(wd)
		if err != nil {
			return nil, nil, nil, time.Time{}, nil, err
		}
		rootDir = found
	}

	cfg, err := config.Load(rootDir, Version)
	if err != nil {
		return nil, nil, nil, time.Time{}, nil, err
	}
	for _, check := range configChecks {
		if err := check(cfg); err != nil {
			return nil, nil, nil, time.Time{}, nil, err
		}
	}
	tCfg := time.Since(t0)

	col := diag.NewCollector()
	tLoadStart := time.Now()
	ws, err := loader.LoadWorkspace(cfg, today, col)
	if err != nil {
		return nil, nil, nil, time.Time{}, nil, &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 加载工作区失败：%v", err)}
	}
	tLoad := time.Since(tLoadStart)

	var tVal time.Duration
	if validateAll {
		tValStart := time.Now()
		if err := validator.ValidateWorkspace(cfg, ws, col); err != nil {
			return nil, nil, nil, time.Time{}, nil, &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 校验工作区失败：%v", err)}
		}
		tVal = time.Since(tValStart)
	}

	ws.Summary.Errors = len(col.Errors())
	ws.Summary.Warnings = len(col.Warnings())

	timings := &runTimings{
		cfgDur:      tCfg,
		loadDur:     tLoad,
		validateDur: tVal,
		totalStart:  t0,
	}
	return cfg, ws, col, today, timings, nil
}

func (a *appCtx) loadChecked(validateAll bool, configChecks ...func(*config.Config) error) (*config.Config, *model.Workspace, *diag.Collector, time.Time, *runTimings, error) {
	cfg, ws, col, today, timings, err := a.loadAndValidate(validateAll, configChecks...)
	if err != nil {
		return nil, nil, nil, time.Time{}, nil, err
	}
	if col.HasErrors() {
		for _, d := range col.Errors() {
			fmt.Fprintln(a.stderr, d.String())
		}
		fmt.Fprintf(a.stderr, "\n%d 个错误。\n", len(col.Errors()))
		return nil, nil, nil, time.Time{}, nil, &ExitError{Code: 1}
	}
	return cfg, ws, col, today, timings, nil
}

func (a *appCtx) strictCheck(col *diag.Collector) error {
	if a.strict && col.HasWarnings() {
		return &ExitError{Code: 1, Msg: fmt.Sprintf("严格模式失败：存在 %d 条提醒。", len(col.Warnings()))}
	}
	return nil
}

func (a *appCtx) printVerbose(cfg *config.Config, ws *model.Workspace, timings *runTimings, stageName string, extraDur time.Duration) {
	if !a.verbose {
		return
	}
	total := time.Since(timings.totalStart)
	if cfg.HasLayers() {
		mounts := make([]string, 0, len(cfg.Layers))
		for _, mount := range cfg.Layers {
			mounts = append(mounts, mount.ID+"="+mount.Path)
		}
		fmt.Fprintf(a.stderr, "[verbose] layers=%s\n", strings.Join(mounts, ","))
	}
	fmt.Fprintf(
		a.stderr,
		"[verbose] config=%s modules=%s md_files=%d cfg=%s load=%s validate=%s %s=%s total=%s\n",
		cfg.ConfigPath,
		strings.Join(cfg.EnabledModules(), ","),
		len(ws.AllMarkdown),
		timings.cfgDur.Round(time.Microsecond),
		timings.loadDur.Round(time.Microsecond),
		timings.validateDur.Round(time.Microsecond),
		stageName,
		extraDur.Round(time.Microsecond),
		total.Round(time.Microsecond),
	)
}
