package renderer

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

func nextMilestone(block model.Block, cfg *config.Config) *model.Milestone {
	var best *model.Milestone
	for i := range block.Milestones {
		m := &block.Milestones[i]
		if cfg.IsMilestoneClosed(m.Status) || !m.HasDue {
			continue
		}
		if best == nil || m.Due.Before(best.Due) {
			best = m
		}
	}
	return best
}

func RenderOverview(cfg *config.Config, ws *model.Workspace, fromOut bool) string {
	lines := []string{
		generatedHeader + "# 投入方向总览",
		"",
		fmt.Sprintf("%d 个投入方向的生命周期，阶段，焦点与下一个里程碑。", len(ws.Blocks)),
		"",
		"| 方向 | 生命周期 | 阶段 | 健康 | 本季焦点 | 下一里程碑 | 当前人力 | 复核期 | 更新 |",
		"|---|---|---|---|---|---|---|---|---|",
	}
	for _, b := range sortedBlocks(cfg, ws.Blocks) {
		nxt := nextMilestone(b, cfg)
		milestone := "未设"
		if nxt != nil {
			if nxt.Status == "延期" {
				milestone = fmt.Sprintf("%s（已延期，原定 %s）", nxt.Name, fmtDate(nxt.Due))
			} else {
				days := daysBetween(nxt.Due, ws.Today)
				left := fmt.Sprintf("剩 %d 天", days)
				if days < 0 {
					left = fmt.Sprintf("逾期 %d 天", -days)
				}
				milestone = fmt.Sprintf("%s（%s，%s）", nxt.Name, fmtDate(nxt.Due), left)
			}
		}
		members := peopleIn(cfg, ws.People, b.Block)
		link := b.Path
		if fromOut {
			link = b.Page
		}
		lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s | %s | %s | %d 人 | %s | %s |",
			b.Name, link, model.LifecycleLabels[b.Lifecycle], b.Stage, b.Health, b.Focus, milestone,
			len(members), fmtDate(b.NextReview), fmtDate(b.Updated)))
	}
	var rootTeam []string
	for _, p := range ws.People {
		if p.Scope == cfg.Workspace.RootScope {
			rootTeam = append(rootTeam, p.Name)
		}
	}
	lines = append(lines, "",
		fmt.Sprintf("%s %d 人（%s）不计入方向人力。", cfg.Workspace.RootScopeLabel, len(rootTeam), strings.Join(rootTeam, "，")),
		"",
		"实时查询：`wsctl engagements`（客户总表），`wsctl milestones`（里程碑日历），`wsctl status`（内容状态）。",
		"",
	)
	return strings.Join(lines, "\n")
}

func RenderMilestones(cfg *config.Config, ws *model.Workspace) string {
	names := blockNamesMap(ws.Blocks)
	type mRow struct {
		due       *time.Time
		kind      string
		blockName string
		title     string
		status    string
		note      string
	}
	var rows []mRow
	for _, b := range ws.Blocks {
		for i := range b.Milestones {
			m := b.Milestones[i]
			var dPtr *time.Time
			if m.HasDue {
				dc := m.Due
				dPtr = &dc
			}
			rows = append(rows, mRow{
				due:       dPtr,
				kind:      "方向里程碑",
				blockName: b.Name,
				title:     m.Name,
				status:    m.Status,
				note:      m.DoneWhen,
			})
		}
	}
	for _, d := range ws.DocPages {
		if d.Kind == "客户项目" && d.Due != nil {
			rows = append(rows, mRow{
				due:       d.Due,
				kind:      "客户节点",
				blockName: blockDisplayName(names, d.Block),
				title:     d.Project,
				status:    d.ProjectStatus,
				note:      d.DueNote,
			})
		}
	}
	maxDate := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	sort.SliceStable(rows, func(i, j int) bool {
		di, dj := maxDate, maxDate
		if rows[i].due != nil {
			di = *rows[i].due
		}
		if rows[j].due != nil {
			dj = *rows[j].due
		}
		return di.Before(dj)
	})

	lines := []string{
		generatedHeader + "# 里程碑与关键节点日历",
		"",
		"按截止日期排序，合并方向级里程碑与带截止日的客户项目节点。任务级节点在任务系统里。",
		"",
		"| 截止 | 剩余 | 类别 | 方向 | 节点 | 状态 | 完成判据 / 节点说明 |",
		"|---|---|---|---|---|---|---|",
	}
	for _, r := range rows {
		closed := cfg.IsMilestoneClosed(r.status) || cfg.IsProjectClosed(r.status)
		left := "未定"
		switch {
		case r.status == "延期":
			left = "已延期"
		case closed:
			left = "已收口"
		case r.due != nil && r.due.Before(ws.Today):
			left = fmt.Sprintf("逾期 %d 天", daysBetween(ws.Today, *r.due))
		case r.due != nil:
			left = fmt.Sprintf("%d 天", daysBetween(*r.due, ws.Today))
		}
		dueStr := "未定"
		if r.due != nil {
			dueStr = fmtDate(*r.due)
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s | %s | %s |",
			dueStr, left, r.kind, r.blockName, r.title, r.status, r.note))
	}
	if len(rows) == 0 {
		lines = append(lines, "| 未设 | | | | | | |")
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func RenderEngagements(cfg *config.Config, ws *model.Workspace) string {
	names := blockNamesMap(ws.Blocks)
	nameMap := peopleNameMap(ws.People)

	var projects []model.DocPage
	for _, d := range ws.DocPages {
		if d.Kind == "客户项目" {
			projects = append(projects, d)
		}
	}
	lines := []string{
		"# 客户项目总表",
		"",
		"> 实时投影，不写入仓库。命令：`wsctl engagements`",
		"",
	}
	if len(projects) == 0 {
		lines = append(lines, "暂无客户项目。", "")
		return strings.Join(lines, "\n")
	}
	sort.SliceStable(projects, func(i, j int) bool {
		bi, bj := cfg.BlockIndex(projects[i].Block), cfg.BlockIndex(projects[j].Block)
		if bi != bj {
			return bi < bj
		}
		return projects[i].Rel < projects[j].Rel
	})
	lines = append(lines, "| 客户 / 项目 | 依托方向 | 类型 | 截止日 | 节点说明 | 负责人 | 状态 | 最近更新 |", "|---|---|---|---|---|---|---|---|")
	for _, doc := range projects {
		dueStr := "-"
		if doc.Due != nil {
			dueStr = fmtDate(*doc.Due)
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s | %s | %s | %s |",
			doc.Project, blockDisplayName(names, doc.Block), doc.Type, dueStr, doc.DueNote,
			formatOwners(doc.Owners, nameMap), doc.ProjectStatus, fmtDate(doc.Updated)))
	}
	lines = append(lines, "", "由各投入方向 `projects/<项目>/README.md` 的 front matter 生成。", "")
	return strings.Join(lines, "\n")
}
