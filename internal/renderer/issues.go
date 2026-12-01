package renderer

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

func formatIssueSchedule(it model.Issue, today time.Time) string {
	if model.IssueClosed[it.IssueStatus] {
		return fmt.Sprintf("已收口（%s）", fmtDate(it.Updated))
	}
	var parts []string
	if it.NextCheck != nil {
		nc := *it.NextCheck
		switch {
		case nc.Before(today):
			parts = append(parts, fmt.Sprintf("跟进逾期 %d 天（%s）", daysBetween(today, nc), fmtDate(nc)))
		case nc.Equal(today):
			parts = append(parts, fmt.Sprintf("今日跟进（%s）", fmtDate(nc)))
		default:
			parts = append(parts, fmt.Sprintf("跟进 %s", fmtDate(nc)))
		}
	}
	if it.Due != nil {
		due := *it.Due
		if due.Before(today) {
			parts = append(parts, fmt.Sprintf("截止逾期 %d 天（%s）", daysBetween(today, due), fmtDate(due)))
		} else {
			parts = append(parts, fmt.Sprintf("截止 %s", fmtDate(due)))
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, "；")
}

func sortActiveIssues(list []model.Issue, today time.Time) {
	maxDate := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	nearest := func(it model.Issue) time.Time {
		best := maxDate
		if it.Due != nil && it.Due.Before(best) {
			best = *it.Due
		}
		if it.NextCheck != nil && it.NextCheck.Before(best) {
			best = *it.NextCheck
		}
		return best
	}
	isOverdue := func(it model.Issue) int {
		if (it.Due != nil && it.Due.Before(today)) || (it.NextCheck != nil && it.NextCheck.Before(today)) {
			return 0
		}
		return 1
	}
	prioRank := func(p string) int {
		if r, ok := model.IssuePriorityRank[p]; ok {
			return r
		}
		return 9
	}

	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		pa, pb := prioRank(a.Priority), prioRank(b.Priority)
		if pa != pb {
			return pa < pb
		}
		oa, ob := isOverdue(a), isOverdue(b)
		if oa != ob {
			return oa < ob
		}
		na, nb := nearest(a), nearest(b)
		if !na.Equal(nb) {
			return na.Before(nb)
		}
		return a.ID < b.ID
	})
}

func RenderIssues(cfg *config.Config, ws *model.Workspace, filter IssueFilter) string {
	names := blockNamesMap(ws.Blocks)
	nameMap := peopleNameMap(ws.People)
	prefix := ""
	if filter.FromSubdir {
		prefix = "../"
	}

	includeClosed := filter.IncludeClosed
	if filter.Status != "" {
		includeClosed = true
	}

	var filtered []model.Issue
	for _, it := range ws.Issues {
		if filter.Scope != "" && it.Scope != filter.Scope {
			continue
		}
		if filter.Owner != "" && it.Owner != filter.Owner {
			continue
		}
		if filter.Member != "" {
			matched := it.Owner == filter.Member
			if !matched {
				for _, pid := range it.Participants {
					if pid == filter.Member {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		if filter.Status != "" && it.IssueStatus != filter.Status {
			continue
		}
		filtered = append(filtered, it)
	}

	var active, closed []model.Issue
	for _, it := range filtered {
		if model.IssueClosed[it.IssueStatus] {
			closed = append(closed, it)
		} else {
			active = append(active, it)
		}
	}
	sortActiveIssues(active, ws.Today)
	sort.SliceStable(closed, func(i, j int) bool {
		if !closed[i].Updated.Equal(closed[j].Updated) {
			return closed[i].Updated.After(closed[j].Updated)
		}
		return closed[i].ID > closed[j].ID
	})

	var filterNotes []string
	if filter.Scope != "" {
		filterNotes = append(filterNotes, "范围="+filter.Scope)
	}
	if filter.Owner != "" {
		filterNotes = append(filterNotes, "主责="+nameOrID(nameMap, filter.Owner))
	}
	if filter.Member != "" {
		filterNotes = append(filterNotes, "成员="+nameOrID(nameMap, filter.Member)+"（含主责与参与）")
	}
	if filter.Status != "" {
		lbl := model.IssueStatusLabels[filter.Status]
		if lbl == "" {
			lbl = filter.Status
		}
		filterNotes = append(filterNotes, "状态="+lbl)
	}
	noteSuffix := ""
	if len(filterNotes) > 0 {
		noteSuffix = fmt.Sprintf("（筛选：%s）", strings.Join(filterNotes, "，"))
	}

	lines := []string{
		generatedHeader + "# 重点事项追踪（Issues）",
		"",
		fmt.Sprintf("活跃 %d 条，已收口 %d 条%s。新增与追加日志：`wsctl issue new / log`。", len(active), len(closed), noteSuffix),
		"",
	}

	if len(active) > 0 {
		if filter.Member != "" {
			lines = append(lines, "## 活跃事项", "",
				"| 编号 | 角色 | 优先级 | 状态 | 范围 | 标题 | 跟进人 | 等待 / 卡点 | 跟进 / 截止 |",
				"|---|---|---|---|---|---|---|---|---|")
		} else {
			lines = append(lines, "## 活跃事项", "",
				"| 编号 | 优先级 | 状态 | 范围 | 标题 | 跟进人 | 等待 / 卡点 | 跟进 / 截止 | 更新 |",
				"|---|---|---|---|---|---|---|---|---|")
		}
		for _, it := range active {
			sLbl := scopeLabel(cfg, names, it.Scope)
			if it.Project != "" {
				sLbl += " / " + it.Project
			}
			link := prefix + it.Path
			assignees := formatIssueAssignees(it, nameMap)
			if filter.Member != "" {
				roleLbl := "参与"
				if it.Owner == filter.Member {
					roleLbl = "主责"
				}
				lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s | %s | %s | %s | %s | %s |",
					it.ID, link, roleLbl, it.Priority, model.IssueStatusLabels[it.IssueStatus], sLbl,
					it.Title, assignees, orDash(it.WaitingOn), formatIssueSchedule(it, ws.Today)))
			} else {
				lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s | %s | %s | %s | %s | %s |",
					it.ID, link, it.Priority, model.IssueStatusLabels[it.IssueStatus], sLbl,
					it.Title, assignees, orDash(it.WaitingOn), formatIssueSchedule(it, ws.Today), fmtDate(it.Updated)))
			}
		}
	} else {
		lines = append(lines, "当前无活跃重点事项。")
	}
	lines = append(lines, "")

	if includeClosed && len(closed) > 0 {
		lines = append(lines, "## 已收口事项", "",
			"| 编号 | 优先级 | 状态 | 范围 | 标题 | 跟进人 | 收口日期 |",
			"|---|---|---|---|---|---|---|")
		for _, it := range closed {
			sLbl := scopeLabel(cfg, names, it.Scope)
			link := prefix + it.Path
			lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s | %s | %s | %s |",
				it.ID, link, it.Priority, model.IssueStatusLabels[it.IssueStatus], sLbl,
				it.Title, formatIssueAssignees(it, nameMap), fmtDate(it.Updated)))
		}
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func RenderIssuesByMember(cfg *config.Config, ws *model.Workspace, includeClosed, fromSubdir bool) string {
	nameMap := peopleNameMap(ws.People)
	prefix := ""
	if fromSubdir {
		prefix = "../"
	}
	var scoped []model.Issue
	for _, it := range ws.Issues {
		if includeClosed || !model.IssueClosed[it.IssueStatus] {
			scoped = append(scoped, it)
		}
	}
	sortActiveIssues(scoped, ws.Today)

	type buckets struct {
		owned  []model.Issue
		joined []model.Issue
	}
	byPerson := map[string]*buckets{}
	ensureBucket := func(pid string) *buckets {
		b, ok := byPerson[pid]
		if !ok {
			b = &buckets{}
			byPerson[pid] = b
		}
		return b
	}
	for _, it := range scoped {
		if it.Owner != "" {
			b := ensureBucket(it.Owner)
			b.owned = append(b.owned, it)
		}
		for _, pid := range it.Participants {
			b := ensureBucket(pid)
			b.joined = append(b.joined, it)
		}
	}

	scopeDesc := "活跃事项"
	if includeClosed {
		scopeDesc = "全部事项（含已收口）"
	}
	lines := []string{
		generatedHeader + "# 按成员汇总重点事项",
		"",
		fmt.Sprintf("统计范围：%s，涉及 %d 名成员。单人详情：`wsctl issue list --member <姓名或ID>`。", scopeDesc, len(byPerson)),
		"",
	}
	if len(byPerson) == 0 {
		lines = append(lines, "当前无成员挂接重点事项。", "")
		return strings.Join(lines, "\n")
	}

	sortedPeople := make([]model.Person, len(ws.People))
	copy(sortedPeople, ws.People)
	sort.SliceStable(sortedPeople, func(i, j int) bool {
		return cfg.RoleRank(sortedPeople[i].Role) < cfg.RoleRank(sortedPeople[j].Role)
	})
	pOrder := map[string]int{}
	for idx, p := range sortedPeople {
		pOrder[p.ID] = idx
	}
	orderedIDs := make([]string, 0, len(byPerson))
	for pid := range byPerson {
		orderedIDs = append(orderedIDs, pid)
	}
	sort.Slice(orderedIDs, func(i, j int) bool {
		a, b := orderedIDs[i], orderedIDs[j]
		ca := len(byPerson[a].owned) + len(byPerson[a].joined)
		cb := len(byPerson[b].owned) + len(byPerson[b].joined)
		if ca != cb {
			return ca > cb
		}
		oa, okA := pOrder[a]
		if !okA {
			oa = 999
		}
		ob, okB := pOrder[b]
		if !okB {
			ob = 999
		}
		if oa != ob {
			return oa < ob
		}
		return a < b
	})

	lines = append(lines, "| 成员 | 主责数 | 参与数 | 跟进事项清单 |", "|---|---|---|---|")
	for _, pid := range orderedIDs {
		b := byPerson[pid]
		var tags []string
		for _, it := range b.owned {
			tags = append(tags, fmt.Sprintf("[主责] [%s](%s%s) %s（%s·%s）",
				it.ID, prefix, it.Path, it.Title, it.Priority, model.IssueStatusLabels[it.IssueStatus]))
		}
		for _, it := range b.joined {
			tags = append(tags, fmt.Sprintf("[参与] [%s](%s%s) %s（%s·%s）",
				it.ID, prefix, it.Path, it.Title, it.Priority, model.IssueStatusLabels[it.IssueStatus]))
		}
		lines = append(lines, fmt.Sprintf("| %s | %d | %d | %s |",
			nameOrID(nameMap, pid), len(b.owned), len(b.joined), strings.Join(tags, "；")))
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func RenderIssueShow(cfg *config.Config, ws *model.Workspace, issueID string) (string, error) {
	nameMap := peopleNameMap(ws.People)
	var target *model.Issue
	for i := range ws.Issues {
		if ws.Issues[i].ID == issueID {
			target = &ws.Issues[i]
			break
		}
	}
	if target == nil {
		return "", fmt.Errorf("事项不存在：issues/%s.md", issueID)
	}
	raw, err := os.ReadFile(target.AbsPath)
	if err != nil {
		return "", err
	}
	ownerLbl := nameOrID(nameMap, target.Owner)
	var partLbls []string
	for _, pid := range target.Participants {
		partLbls = append(partLbls, nameOrID(nameMap, pid))
	}
	partStr := "无"
	if len(partLbls) > 0 {
		partStr = strings.Join(partLbls, "，")
	}
	stLbl := model.IssueStatusLabels[target.IssueStatus]
	if stLbl == "" {
		stLbl = target.IssueStatus
	}
	header := fmt.Sprintf("[%s] %s | 状态：%s | 主责：%s | 协同：%s\n\n",
		target.ID, target.Title, stLbl, ownerLbl, partStr)
	return header + string(raw), nil
}
