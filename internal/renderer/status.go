package renderer

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

func RenderStatus(cfg *config.Config, ws *model.Workspace) string {
	if cfg.HasLayers() {
		return renderLayerStatus(cfg, ws)
	}
	nameMap := peopleNameMap(ws.People)
	names := blockNamesMap(ws.Blocks)

	lines := []string{
		generatedHeader + "# 内容状态",
		"",
		fmt.Sprintf("生成日期 %s。Agent 进入本仓先运行 `wsctl index` 与 `wsctl status` 了解全局与新鲜度。", fmtDate(ws.Today)),
		"",
	}

	if cfg.Modules.Issues {
		var activeIssues []model.Issue
		for _, it := range ws.Issues {
			if !model.IssueClosed[it.IssueStatus] {
				activeIssues = append(activeIssues, it)
			}
		}
		sortActiveIssues(activeIssues, ws.Today)
		if len(activeIssues) > 0 {
			lines = append(lines, fmt.Sprintf("## 活跃重点事项（%d 条）", len(activeIssues)), "",
				"| 编号 | 优先级 | 状态 | 范围 | 标题 | 跟进人 | 跟进 / 截止 |",
				"|---|---|---|---|---|---|---|")
			for _, it := range activeIssues {
				lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s | %s | %s | %s |",
					it.ID, it.Path, it.Priority, model.IssueStatusLabels[it.IssueStatus],
					scopeLabel(cfg, names, it.Scope), it.Title, formatIssueAssignees(it, nameMap),
					formatIssueSchedule(it, ws.Today)))
			}
			lines = append(lines, "")
		}
	}

	pages := make([]model.DocPage, 0, len(ws.GovPages)+len(ws.DocPages))
	pages = append(pages, ws.GovPages...)
	pages = append(pages, ws.DocPages...)

	type reviewRow struct {
		review  time.Time
		name    string
		path    string
		updated time.Time
	}
	var rows []reviewRow
	for _, b := range ws.Blocks {
		rows = append(rows, reviewRow{b.NextReview, b.Name + " · 现状", b.Path, b.Updated})
	}
	for _, p := range pages {
		rows = append(rows, reviewRow{p.NextReview, p.Name, p.Path, p.Updated})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].review.Before(rows[j].review)
	})

	type changeRow struct {
		updated time.Time
		name    string
		path    string
		note    string
	}
	var changes []changeRow
	for _, b := range ws.Blocks {
		changes = append(changes, changeRow{b.Updated, b.Name + " · 现状", b.Path, b.ChangeNote})
	}
	for _, p := range pages {
		changes = append(changes, changeRow{p.Updated, p.Name, p.Path, p.ChangeNote})
	}
	sort.SliceStable(changes, func(i, j int) bool {
		return changes[i].updated.After(changes[j].updated)
	})
	if len(changes) > 8 {
		changes = changes[:8]
	}
	lines = append(lines, "## 最近变更", "", "| 页面 | 变更说明 | 日期 |", "|---|---|---|")
	for _, c := range changes {
		lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s |", c.name, c.path, c.note, fmtDate(c.updated)))
	}
	lines = append(lines, "")

	var drafts []model.DocPage
	for _, p := range pages {
		if p.DocStatus == "draft" {
			drafts = append(drafts, p)
		}
	}
	if len(drafts) > 0 {
		lines = append(lines, "## 草稿文档（未定稿，不可直接当既成事实引用）", "", "| 页面 | 更新 | 说明 |", "|---|---|---|")
		for _, d := range drafts {
			lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s |", d.Name, d.Path, fmtDate(d.Updated), d.ChangeNote))
		}
		lines = append(lines, "")
	}

	lines = append(lines, "## 复核排期", "", "| 页面 | 最后确认 | 复核期 | 状态 |", "|---|---|---|---|")
	for _, r := range rows {
		state := "正常"
		if r.review.Before(ws.Today) {
			state = fmt.Sprintf("已逾期 %d 天", daysBetween(ws.Today, r.review))
		} else if left := daysBetween(r.review, ws.Today); left <= 30 {
			state = fmt.Sprintf("剩 %d 天", left)
		}
		lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s |",
			r.name, r.path, fmtDate(r.updated), fmtDate(r.review), state))
	}
	lines = append(lines, "")

	if cfg.Modules.Portfolio {
		var paused []model.Block
		for _, b := range ws.Blocks {
			if b.Lifecycle != "active" {
				paused = append(paused, b)
			}
		}
		if len(paused) > 0 {
			lines = append(lines, "## 暂停或退休", "", "| 方向 | 生命周期 | 当前阶段与焦点 |", "|---|---|---|")
			for _, b := range paused {
				lines = append(lines, fmt.Sprintf("| %s | %s | %s；%s |",
					b.Name, model.LifecycleLabels[b.Lifecycle], b.Stage, b.Focus))
			}
			lines = append(lines, "")
		}
	}

	if cfg.Modules.Archive && len(ws.Archive) > 0 {
		lines = append(lines, "## 已归档与被取代", "", "| 旧页 | 状态 | 取代者 | 归档日期 |", "|---|---|---|---|")
		for _, item := range ws.Archive {
			lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s |",
				item.Path, model.ArchiveStatusLabels[item.DocStatus], orDash(item.SupersededBy), fmtDate(item.ArchivedOn)))
		}
		lines = append(lines, "")
	}

	if cfg.Modules.Team {
		counts := map[string]int{}
		for _, p := range ws.People {
			counts[p.Status]++
		}
		var countParts []string
		for _, k := range model.PeopleStatusOrder {
			if counts[k] > 0 {
				countParts = append(countParts, fmt.Sprintf("%s %d 人", model.PeopleStatusLabels[k], counts[k]))
			}
		}
		lines = append(lines, "## 人员", "", fmt.Sprintf("共 %d 人：%s。", len(ws.People), strings.Join(countParts, "，")), "")

		dutyPeople := map[string][]string{}
		for _, p := range ws.People {
			for _, d := range p.Duties {
				dutyPeople[d] = append(dutyPeople[d], p.Name)
			}
		}
		dutiesSorted := make([]string, len(cfg.Enums.Duties))
		copy(dutiesSorted, cfg.Enums.Duties)
		sort.Strings(dutiesSorted)
		lines = append(lines, "### 接口人", "", "| 职责 | 人员 |", "|---|---|")
		for _, duty := range dutiesSorted {
			holders := strings.Join(dutyPeople[duty], "，")
			if holders == "" {
				holders = "待定"
			}
			lines = append(lines, fmt.Sprintf("| %s | %s |", duty, holders))
		}
		lines = append(lines, "")

		var moved []model.Person
		for _, p := range ws.People {
			if len(p.FormerBlocks) > 0 {
				moved = append(moved, p)
			}
		}
		if len(moved) > 0 {
			lines = append(lines, fmt.Sprintf("### 转出人员（%d 人）", len(moved)), "",
				"| 姓名 | 曾投入 | 当前投入 | 备注 |", "|---|---|---|---|")
			for _, p := range moved {
				lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s |",
					p.Name, joinNames(p.FormerBlocks, names), joinNames(p.Blocks, names), orDash(p.Note)))
			}
			lines = append(lines, "")
		}
	}

	lines = append(lines,
		"## 判定规则",
		"",
		"- 复核期已过：结论不能直接当当前事实，先确认再引用。",
		"- 草稿文档：标明未定稿，不能当已拍板结论。",
		"- 生命周期暂停：方向本身还在，但当前没有推进，不按进行中解读。",
		"- 已归档 / 被取代：只作历史，活动页不得链接。",
		"",
	)
	return strings.Join(lines, "\n")
}
