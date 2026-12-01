package loader

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var (
	issueIDRe      = regexp.MustCompile(`^ISS-(\d{5})$`)
	issueLogDateRe = regexp.MustCompile(`^### (\d{4}-\d{2}-\d{2})[ \t]*$`)
)

func ParseIssueLogs(body, rel string, bodyStartLine int, col *diag.Collector) []model.IssueLogEntry {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	headingIdx := -1
	for idx, ln := range lines {
		if strings.TrimRight(ln, " \t") == "## 进展日志" {
			headingIdx = idx
			break
		}
	}
	if headingIdx < 0 {
		if col != nil {
			col.Error("WS-ISSUE-002", rel, bodyStartLine, 1, "缺少 '## 进展日志' 章节")
		}
		return nil
	}

	endIdx := len(lines)
	for idx := headingIdx + 1; idx < len(lines); idx++ {
		if strings.HasPrefix(lines[idx], "## ") {
			endIdx = idx
			break
		}
	}

	var logs []model.IssueLogEntry
	var cur *model.IssueLogEntry
	prevDate := ""
	orderErrReported := false

	for idx := headingIdx + 1; idx < endIdx; idx++ {
		ln := lines[idx]
		if m := issueLogDateRe.FindStringSubmatch(ln); m != nil {
			if cur != nil {
				logs = append(logs, *cur)
				cur = nil
			}
			d, err := time.Parse("2006-01-02", m[1])
			if err != nil {
				if col != nil {
					col.Errorf("WS-DATE-003", rel, bodyStartLine+idx, 1, "进展日志日期格式错误：%s", m[1])
				}
				continue
			}
			if prevDate != "" && m[1] > prevDate && !orderErrReported {
				orderErrReported = true
				if col != nil {
					col.Error("WS-ISSUE-005", rel, bodyStartLine+idx, 1, "进展日志日期应按倒序排列（最新在上）")
				}
			}
			prevDate = m[1]
			cur = &model.IssueLogEntry{Date: d}
			continue
		}
		if cur != nil {
			trimmed := strings.TrimSpace(ln)
			if strings.HasPrefix(trimmed, "- ") {
				cur.Bullets = append(cur.Bullets, trimmed)
			}
		}
	}
	if cur != nil {
		logs = append(logs, *cur)
	}
	return logs
}

func loadIssues(cfg *config.Config, today time.Time, people []model.Person, validProjects map[string]bool, col *diag.Collector) []model.Issue {
	folder := filepath.Join(cfg.Root, "issues")
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return nil
	}
	personIDs := personIDSet(people)
	validScopes := cfg.ValidScopes()
	seenIDs := map[string]bool{}

	var paths []string
	_ = filepath.WalkDir(folder, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	sort.Strings(paths)

	var items []model.Issue
	for _, abs := range paths {
		rel := relPath(cfg.Root, abs)
		if rel == "issues/README.md" {
			continue
		}
		if strings.ToLower(filepath.Ext(abs)) != ".md" || !IsIssueFile(rel) {
			col.Error("WS-ISSUE-001", rel, 1, 1, "issues/ 下仅允许扁平存放 ISS-NNNNN.md（五位数字）与 README.md")
			continue
		}
		doc, ok := readFM(abs, rel, col)
		if !ok {
			continue
		}
		if doc.Has("status") {
			ln, cn := doc.FieldPos("status")
			col.Error("WS-SCHEMA-002", rel, ln, cn, "重点事项请使用 issue_status 替代 status")
		}
		if doc.Has("next_review") || doc.Has("review_by") {
			key := "next_review"
			if !doc.Has(key) {
				key = "review_by"
			}
			ln, cn := doc.FieldPos(key)
			col.Error("WS-SCHEMA-002", rel, ln, cn, "重点事项不使用 next_review，请使用 next_check")
		}

		expectedID := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		idNode, hasID := doc.Node("id")
		iid, _ := doc.String("id")
		if !hasID || idNode.Tag != "!!str" || iid != expectedID || !issueIDRe.MatchString(iid) {
			ln, cn := doc.FieldPos("id")
			col.Errorf("WS-ISSUE-001", rel, ln, cn, "id 应为 %q，实际为 %q", expectedID, iid)
		} else if seenIDs[iid] {
			ln, cn := doc.FieldPos("id")
			col.Errorf("WS-ISSUE-001", rel, ln, cn, "id 重复：%s", iid)
		} else {
			seenIDs[iid] = true
		}

		title := checkRequiredString(doc, "title", rel, col)
		doneWhen := checkRequiredString(doc, "done_when", rel, col)

		istatus, _ := doc.String("issue_status")
		if _, ok := model.IssueStatusLabels[istatus]; !ok {
			ln, cn := doc.FieldPos("issue_status")
			col.Errorf("WS-SCHEMA-003", rel, ln, cn, "issue_status 不在枚举内：%q", istatus)
		}
		prio, _ := doc.String("priority")
		if _, ok := model.IssuePriorityRank[prio]; !ok {
			ln, cn := doc.FieldPos("priority")
			col.Errorf("WS-SCHEMA-003", rel, ln, cn, "priority 不在枚举内：%q", prio)
		}
		scope, _ := doc.String("scope")
		if !validScopes[scope] {
			ln, cn := doc.FieldPos("scope")
			col.Errorf("WS-SCHEMA-006", rel, ln, cn, "scope 不在有效范围（%s 或方向 ID）：%q", cfg.Workspace.RootScope, scope)
		}

		owner, _ := doc.String("owner")
		if cfg.Modules.Team {
			if !personIDs[owner] {
				ln, cn := doc.FieldPos("owner")
				col.Errorf("WS-SCHEMA-006", rel, ln, cn, "owner 不在人员清单中：%q", owner)
			}
		} else if strings.TrimSpace(owner) == "" {
			ln, cn := doc.FieldPos("owner")
			col.Error("WS-SCHEMA-001", rel, ln, cn, "缺少字段 owner")
		}

		partsList, partsExists, partsIsList := doc.StringSlice("participants")
		if partsExists {
			if !partsIsList {
				ln, cn := doc.FieldPos("participants")
				col.Error("WS-SCHEMA-003", rel, ln, cn, "participants 必须是人员 ID 列表")
			} else {
				seenPart := map[string]bool{}
				for _, pid := range partsList {
					ln, cn := doc.FieldPos("participants")
					if cfg.Modules.Team && !personIDs[pid] {
						col.Errorf("WS-SCHEMA-006", rel, ln, cn, "participants 包含不存在的人员 ID：%q", pid)
					} else if !cfg.Modules.Team && strings.TrimSpace(pid) == "" {
						col.Error("WS-SCHEMA-001", rel, ln, cn, "participants 不能包含空字符串")
					} else if pid == owner {
						col.Errorf("WS-SCHEMA-006", rel, ln, cn, "participants 不应重复包含主责 owner (%s)", owner)
					} else if seenPart[pid] {
						col.Errorf("WS-SCHEMA-006", rel, ln, cn, "participants 有重复人员：%s", pid)
					} else {
						seenPart[pid] = true
					}
				}
			}
		}

		project, _ := doc.String("project")
		if project != "" && cfg.Modules.Projects && !validProjects[project] {
			ln, cn := doc.FieldPos("project")
			col.Errorf("WS-SCHEMA-006", rel, ln, cn, "project 引用不存在的客户项目：%q", project)
		}

		created, _, createdOK := checkDocDate(doc, "created", rel, false, true, col)
		updated, _, updatedOK := checkDocDate(doc, "updated", rel, false, true, col)
		if createdOK && updatedOK && updated.Before(created) {
			ln, cn := doc.FieldPos("updated")
			col.Error("WS-DATE-004", rel, ln, cn, "updated 早于 created")
		}

		var duePtr *time.Time
		if !doc.Has("due") {
			col.Error("WS-SCHEMA-001", rel, 1, 1, "缺少字段 due（无固定截止日写 null）")
		} else {
			d, isNull, dOK := checkDocDate(doc, "due", rel, true, true, col)
			if dOK && !isNull {
				dc := d
				duePtr = &dc
			}
		}

		var ncPtr *time.Time
		if !doc.Has("next_check") {
			col.Error("WS-SCHEMA-001", rel, 1, 1, "缺少字段 next_check（已收口可写 null）")
		} else {
			nc, isNull, ncOK := checkDocDate(doc, "next_check", rel, true, true, col)
			if ncOK && !isNull {
				ncc := nc
				ncPtr = &ncc
			}
		}

		_, validSt := model.IssueStatusLabels[istatus]
		isActive := validSt && !model.IssueClosed[istatus]
		if isActive && ncPtr == nil {
			ln, cn := doc.FieldPos("next_check")
			col.Error("WS-ISSUE-004", rel, ln, cn, "活跃事项必须填写 next_check 以便跟进提醒")
		}

		relList, relExists, relIsList := doc.StringSlice("related")
		if relExists {
			if !relIsList {
				ln, cn := doc.FieldPos("related")
				col.Error("WS-SCHEMA-003", rel, ln, cn, "related 必须是相对路径列表")
			} else {
				for _, refPath := range relList {
					ln, cn := doc.FieldPos("related")
					if strings.TrimSpace(refPath) == "" {
						col.Errorf("WS-LINK-004", rel, ln, cn, "related 包含无效路径：%q", refPath)
						continue
					}
					resolved := filepath.Clean(filepath.Join(cfg.Root, filepath.FromSlash(refPath)))
					relToRoot, err := filepath.Rel(cfg.Root, resolved)
					if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
						col.Errorf("WS-LINK-004", rel, ln, cn, "related 跳出仓库边界：%s", refPath)
						continue
					}
					rSlash := filepath.ToSlash(relToRoot)
					if _, err := os.Stat(resolved); err != nil {
						col.Errorf("WS-LINK-004", rel, ln, cn, "related 指向的文件不存在：%s", refPath)
					} else if strings.HasPrefix(rSlash, "archive/") {
						col.Errorf("WS-LINK-004", rel, ln, cn, "related 不得指向归档页：%s", refPath)
					}
				}
			}
		}

		logs := ParseIssueLogs(doc.Body, rel, doc.BodyStartLine, col)
		if len(logs) > 0 && updatedOK && logs[0].Date.After(updated) {
			ln, cn := doc.FieldPos("updated")
			col.Errorf("WS-ISSUE-006", rel, ln, cn, "进展日志最新日期 %s 晚于 frontmatter updated (%s)", formatDate(logs[0].Date), formatDate(updated))
		}

		waitingOn, _ := doc.String("waiting_on")
		if isActive {
			if duePtr != nil && duePtr.Before(today) {
				ln, cn := doc.FieldPos("due")
				col.Warnf("WS-ISSUE-007", rel, ln, cn, "重点事项 [%s] %s 已过截止日 %s（当前：%s）", iid, title, formatDate(*duePtr), model.IssueStatusLabels[istatus])
			}
			if ncPtr != nil && ncPtr.Before(today) {
				ln, cn := doc.FieldPos("next_check")
				col.Warnf("WS-ISSUE-007", rel, ln, cn, "重点事项 [%s] %s 已过下次跟进日 %s", iid, title, formatDate(*ncPtr))
			}
			if (istatus == "waiting" || istatus == "blocked") && strings.TrimSpace(waitingOn) == "" {
				col.Warnf("WS-ISSUE-007", rel, 1, 1, "重点事项 [%s] 状态为 %s，建议填写 waiting_on 标明卡点或等待对象", iid, model.IssueStatusLabels[istatus])
			}
		}

		items = append(items, model.Issue{
			ID:           iid,
			Title:        title,
			IssueStatus:  istatus,
			Priority:     prio,
			Scope:        scope,
			Project:      project,
			Owner:        owner,
			Participants: blocksCopy(partsList),
			WaitingOn:    waitingOn,
			Created:      created,
			HasCreated:   createdOK,
			Updated:      updated,
			HasUpdated:   updatedOK,
			Due:          duePtr,
			NextCheck:    ncPtr,
			DoneWhen:     doneWhen,
			Related:      blocksCopy(relList),
			Path:         rel,
			AbsPath:      abs,
			Body:         doc.Body,
			Logs:         logs,
		})
	}

	activeCount := 0
	for _, it := range items {
		if !model.IssueClosed[it.IssueStatus] {
			activeCount++
		}
	}
	if activeCount > cfg.Rules.IssueActiveWarnLimit {
		col.Warnf("WS-ISSUE-007", "issues/", 1, 1, "当前活跃重点事项达 %d 条，超过 %d 条警戒线，请排查是否混入研发细粒度任务", activeCount, cfg.Rules.IssueActiveWarnLimit)
	}
	return items
}
