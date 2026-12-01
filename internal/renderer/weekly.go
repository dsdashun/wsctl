package renderer

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var updateDateHeadingRe = regexp.MustCompile(`^## (\d{4}-\d{2}-\d{2})\s*$`)

func extractProgressBullets(body, headingPattern string) []string {
	pat, err := regexp.Compile(headingPattern)
	if err != nil {
		pat = regexp.MustCompile(`^## 一 当前进展`)
	}
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	start := -1
	for i, ln := range lines {
		if pat.MatchString(ln) {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil
	}
	var bullets []string
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		tr := strings.TrimSpace(lines[i])
		if strings.HasPrefix(tr, "- ") {
			bullets = append(bullets, tr)
		}
	}
	return bullets
}

func extractLatestUpdateBlock(body string) (string, []string) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	dateStr := ""
	start := -1
	for i, ln := range lines {
		if m := updateDateHeadingRe.FindStringSubmatch(ln); m != nil {
			dateStr = m[1]
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", nil
	}
	var bullets []string
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		tr := strings.TrimSpace(lines[i])
		if strings.HasPrefix(tr, "- ") {
			bullets = append(bullets, tr)
		}
	}
	return dateStr, bullets
}

type issueUpdateMatch struct {
	issue model.Issue
	logs  []model.IssueLogEntry
}

func recentIssueUpdates(issues []model.Issue, today time.Time, scope string) []issueUpdateMatch {
	cutoff := today.AddDate(0, 0, -6)
	sorted := make([]model.Issue, len(issues))
	copy(sorted, issues)
	sortActiveIssues(sorted, today)

	var matched []issueUpdateMatch
	for _, it := range sorted {
		if it.Scope != scope {
			continue
		}
		var rec []model.IssueLogEntry
		for _, lg := range it.Logs {
			if !lg.Date.Before(cutoff) && !lg.Date.After(today) && len(lg.Bullets) > 0 {
				rec = append(rec, lg)
			}
		}
		if len(rec) > 0 {
			matched = append(matched, issueUpdateMatch{issue: it, logs: rec})
		}
	}
	return matched
}

func RenderWeeklyDraft(cfg *config.Config, ws *model.Workspace, warnings []diag.Diagnostic, today time.Time) string {
	note := ""
	if strings.TrimSpace(cfg.Weekly.HeaderNote) != "" {
		note = strings.TrimSpace(cfg.Weekly.HeaderNote)
	}
	headerLine := "> 由 `wsctl weekly-draft` 从各方向 `status.md`、项目 `updates.md` 与近 7 天重点事项日志生成。"
	if note != "" {
		headerLine += note
	}

	lines := []string{
		fmt.Sprintf("# 周报底稿（%s）", fmtDate(today)),
		"",
		headerLine,
		"",
	}
	if len(warnings) > 0 {
		lines = append(lines, "## 本周需先处置的提醒", "")
		for _, w := range warnings {
			loc := w.FormatLocation()
			if loc != "" {
				lines = append(lines, fmt.Sprintf("- %s [%s] %s", loc, w.Code, w.Message))
			} else {
				lines = append(lines, fmt.Sprintf("- [%s] %s", w.Code, w.Message))
			}
		}
		lines = append(lines, "")
	}

	if cfg.Modules.Portfolio {
		for _, b := range sortedBlocks(cfg, ws.Blocks) {
			lines = append(lines,
				fmt.Sprintf("## %s（%s｜健康：%s｜更新：%s）", b.Name, model.LifecycleLabels[b.Lifecycle], b.Health, fmtDate(b.Updated)),
				"",
				fmt.Sprintf("- 本季焦点：%s", b.Focus),
			)
			for _, bul := range extractProgressBullets(b.Body, cfg.Weekly.ProgressHeadingPattern) {
				lines = append(lines, bul)
			}
			for _, pu := range ws.DocPages {
				if pu.Block == b.Block && pu.Kind == "项目跟进" {
					dtStr, bullets := extractLatestUpdateBlock(pu.Body)
					if len(bullets) > 0 {
						lines = append(lines, fmt.Sprintf("- 【%s · %s】", pu.Title, dtStr))
						for _, bul := range bullets {
							lines = append(lines, "  "+bul)
						}
					}
				}
			}
			for _, m := range recentIssueUpdates(ws.Issues, today, b.Block) {
				lines = append(lines, fmt.Sprintf("- 【事项 %s｜%s】%s", m.issue.ID, model.IssueStatusLabels[m.issue.IssueStatus], m.issue.Title))
				for _, lg := range m.logs {
					for _, bul := range lg.Bullets {
						text := strings.TrimPrefix(bul, "- ")
						lines = append(lines, fmt.Sprintf("  - %s：%s", fmtDate(lg.Date), text))
					}
				}
			}
			lines = append(lines, "")
		}
	}

	if cfg.Modules.Issues {
		rootRecent := recentIssueUpdates(ws.Issues, today, cfg.Workspace.RootScope)
		if len(rootRecent) > 0 {
			lines = append(lines, fmt.Sprintf("## %s重点事项（近 7 天更新）", cfg.Workspace.RootScopeLabel), "")
			for _, m := range rootRecent {
				lines = append(lines, fmt.Sprintf("- 【事项 %s｜%s】%s", m.issue.ID, model.IssueStatusLabels[m.issue.IssueStatus], m.issue.Title))
				for _, lg := range m.logs {
					for _, bul := range lg.Bullets {
						text := strings.TrimPrefix(bul, "- ")
						lines = append(lines, fmt.Sprintf("  - %s：%s", fmtDate(lg.Date), text))
					}
				}
			}
			lines = append(lines, "")
		}
	}
	return strings.Join(lines, "\n")
}
