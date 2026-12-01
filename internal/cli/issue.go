package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/renderer"
	"github.com/spf13/cobra"
)

var (
	digitsOnlyRe = regexp.MustCompile(`^\d{1,5}$`)
	issShortRe   = regexp.MustCompile(`^ISS-(\d{1,5})$`)
)

func normalizeIssueID(raw string) (string, bool) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if digitsOnlyRe.MatchString(s) {
		n, err := strconv.Atoi(s)
		if err != nil {
			return "", false
		}
		return fmt.Sprintf("ISS-%05d", n), true
	}
	if m := issShortRe.FindStringSubmatch(s); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return "", false
		}
		return fmt.Sprintf("ISS-%05d", n), true
	}
	return "", false
}

func newIssueCmd(app *appCtx) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "issue",
		Short: "管理本地重点事项（issues/ISS-NNNNN.md）",
	}
	cmd.AddCommand(
		newIssueListCmd(app),
		newIssueByMemberCmd(app),
		newIssueShowCmd(app),
	)
	return cmd
}

func newIssueListCmd(app *appCtx) *cobra.Command {
	var all bool
	var scope, owner, member, status string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "列出重点事项（默认只看活跃项）",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(false)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("issues"); err != nil {
				return err
			}
			if scope != "" && !cfg.ValidScopes()[scope] {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 未知 scope：%s", scope)}
			}
			if status != "" {
				if _, ok := model.IssueStatusLabels[status]; !ok {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 未知 issue_status：%s", status)}
				}
			}
			ownerID := owner
			if owner != "" && cfg.Modules.Team {
				id, ok := renderer.ResolvePersonID(owner, ws.People)
				if !ok {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 未知人员：%s", owner)}
				}
				ownerID = id
			}
			memberID := member
			if member != "" && cfg.Modules.Team {
				id, ok := renderer.ResolvePersonID(member, ws.People)
				if !ok {
					return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 未知人员：%s", member)}
				}
				memberID = id
			}
			t0 := time.Now()
			out := renderer.RenderIssues(cfg, ws, renderer.IssueFilter{
				IncludeClosed: all,
				Scope:         scope,
				Owner:         ownerID,
				Member:        memberID,
				Status:        status,
			})
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("issue list", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "包含已收口事项（done / dropped）")
	cmd.Flags().StringVar(&scope, "scope", "", "按范围过滤")
	cmd.Flags().StringVar(&owner, "owner", "", "按主责人 ID 或姓名过滤")
	cmd.Flags().StringVar(&member, "member", "", "按成员 ID 或姓名过滤（含主责与参与）")
	cmd.Flags().StringVar(&status, "status", "", "按状态过滤")
	return cmd
}

func newIssueByMemberCmd(app *appCtx) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "by-member",
		Short: "按成员汇总当前跟进的重点事项（含主责与参与）",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, col, _, timings, err := app.loadChecked(false)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("issues"); err != nil {
				return err
			}
			t0 := time.Now()
			out := renderer.RenderIssuesByMember(cfg, ws, all, false)
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			if err := app.printView("issue by-member", out); err != nil {
				return err
			}
			return app.strictCheck(col)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "包含已收口事项（done / dropped）")
	return cmd
}

func newIssueShowCmd(app *appCtx) *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "查看单条重点事项全文（顶部展示跟进人员摘要）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, _, _, timings, err := app.loadChecked(false)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("issues"); err != nil {
				return err
			}
			iid, ok := normalizeIssueID(args[0])
			if !ok {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR 无效事项编号：%s", args[0])}
			}
			t0 := time.Now()
			out, err := renderer.RenderIssueShow(cfg, ws, iid)
			if err != nil {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
			}
			app.printVerbose(cfg, ws, timings, "render", time.Since(t0))
			fmt.Fprint(app.stdout, out)
			return nil
		},
	}
}
