package cli

import (
	"fmt"
	"time"

	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/mutate"
	"github.com/dsdashun/wsctl/internal/renderer"
	"github.com/spf13/cobra"
)

func newIssueCmd(app *appCtx) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "issue",
		Short: "管理本地重点事项（issues/ISS-NNNNN.md）",
	}
	cmd.AddCommand(
		newIssueListCmd(app),
		newIssueByMemberCmd(app),
		newIssueShowCmd(app),
		newIssueNewCmd(app),
		newIssueLogCmd(app),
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
			iid, ok := mutate.NormalizeIssueID(args[0])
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

func newIssueNewCmd(app *appCtx) *cobra.Command {
	var opts mutate.NewIssueOpts
	cmd := &cobra.Command{
		Use:   "new",
		Short: "新建一条重点事项并自动分配编号（ISS-NNNNN.md）",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, _, today, timings, err := app.loadChecked(false)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("issues"); err != nil {
				return err
			}
			opts.HasDue = cmd.Flags().Changed("due")
			opts.HasNextCheck = cmd.Flags().Changed("next-check")
			t0 := time.Now()
			res, err := mutate.IssueNew(cfg, ws, today, opts)
			if err != nil {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
			}
			app.printVerbose(cfg, ws, timings, "mutate", time.Since(t0))
			fmt.Fprintf(app.stdout, "已创建 %s：%s（跟进人：%s）\n", res.ID, res.RelPath, res.AssigneesSummary)
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Title, "title", "", "事项标题（必填）")
	cmd.Flags().StringVar(&opts.Scope, "scope", "", "归属范围（必填）")
	cmd.Flags().StringVar(&opts.Owner, "owner", "", "主责人 ID 或中文姓名（必填）")
	cmd.Flags().StringArrayVar(&opts.Participants, "participants", nil, "协同跟进人 ID 或中文姓名（可重复传入或逗号分隔）")
	cmd.Flags().StringVar(&opts.DoneWhen, "done-when", "", "一句话收口标准（必填）")
	cmd.Flags().StringVar(&opts.Priority, "priority", "P1", "优先级（P0 | P1 | P2）")
	cmd.Flags().StringVar(&opts.Status, "status", "open", "初始状态")
	cmd.Flags().StringVar(&opts.Project, "project", "", "关联客户项目目录名")
	cmd.Flags().StringVar(&opts.WaitingOn, "waiting-on", "", "当前等待对象或外部卡点")
	cmd.Flags().StringVar(&opts.DueRaw, "due", "", "截止日期 YYYY-MM-DD")
	cmd.Flags().StringVar(&opts.NextCheckRaw, "next-check", "", "下次跟进日期 YYYY-MM-DD")
	cmd.Flags().StringArrayVar(&opts.Related, "related", nil, "关联的仓内文档相对路径（可重复传入）")
	cmd.Flags().StringVar(&opts.Bg, "bg", "待补充背景与约束。", "背景与目标正文")
	cmd.Flags().StringVar(&opts.Log, "log", "创建事项，开始跟踪。", "首条进展日志")
	_ = cmd.MarkFlagRequired("title")
	_ = cmd.MarkFlagRequired("scope")
	_ = cmd.MarkFlagRequired("owner")
	_ = cmd.MarkFlagRequired("done-when")
	return cmd
}

func newIssueLogCmd(app *appCtx) *cobra.Command {
	var opts mutate.LogIssueOpts
	cmd := &cobra.Command{
		Use:   "log <id> <message>",
		Short: "为事项追加进展日志，并可选同步更新状态、人员与元数据",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, ws, _, today, timings, err := app.loadChecked(false)
			if err != nil {
				return err
			}
			if err := cfg.RequireModule("issues"); err != nil {
				return err
			}
			opts.IssueID = args[0]
			opts.Message = args[1]
			opts.HasStatus = cmd.Flags().Changed("status")
			opts.HasPriority = cmd.Flags().Changed("priority")
			opts.HasScope = cmd.Flags().Changed("scope")
			opts.HasOwner = cmd.Flags().Changed("owner")
			opts.HasProject = cmd.Flags().Changed("project")
			opts.HasWaitingOn = cmd.Flags().Changed("waiting-on")
			opts.HasDue = cmd.Flags().Changed("due")
			opts.HasNextCheck = cmd.Flags().Changed("next-check")
			opts.HasDoneWhen = cmd.Flags().Changed("done-when")

			t0 := time.Now()
			res, err := mutate.IssueLog(cfg, ws, today, opts)
			if err != nil {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("ERROR %v", err)}
			}
			app.printVerbose(cfg, ws, timings, "mutate", time.Since(t0))
			fmt.Fprintf(app.stdout, "已更新 %s：%s（状态：%s，下次跟进：%s）\n",
				res.ID, res.RelPath, res.StatusLabel, res.NextCheckText)
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Status, "status", "", "更新 issue_status")
	cmd.Flags().StringVar(&opts.Priority, "priority", "", "更新优先级")
	cmd.Flags().StringVar(&opts.Scope, "scope", "", "更新归属范围")
	cmd.Flags().StringVar(&opts.Owner, "owner", "", "更新主责人 ID 或中文姓名")
	cmd.Flags().StringArrayVar(&opts.AddParticipants, "add-participants", nil, "新增协同跟进人（可重复传入或逗号分隔）")
	cmd.Flags().StringArrayVar(&opts.RemoveParticipants, "remove-participants", nil, "移除协同跟进人（可重复传入或逗号分隔）")
	cmd.Flags().StringVar(&opts.Project, "project", "", "更新客户项目（传 none 清空）")
	cmd.Flags().StringVar(&opts.WaitingOn, "waiting-on", "", "更新等待对象/卡点（传 none 清空）")
	cmd.Flags().StringVar(&opts.DueRaw, "due", "", "更新截止日期 YYYY-MM-DD（传 none 清空）")
	cmd.Flags().StringVar(&opts.NextCheckRaw, "next-check", "", "更新下次跟进日期 YYYY-MM-DD（传 none 清空）")
	cmd.Flags().StringVar(&opts.DoneWhen, "done-when", "", "更新收口标准")
	cmd.Flags().StringArrayVar(&opts.AddRelated, "add-related", nil, "追加关联的仓内文档相对路径")
	return cmd
}
