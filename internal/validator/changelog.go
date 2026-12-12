package validator

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var changelogDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func CheckAllChangelogs(cfg *config.Config, ws *model.Workspace, allMD []string, col *diag.Collector) {
	if !cfg.RequireChangelog() {
		return
	}
	for _, rel := range allMD {
		if isExemptRefOrIssue(rel) {
			continue
		}
		var updatedPtr *time.Time
		if dt, ok := ws.UpdatedMap[rel]; ok {
			dCopy := dt
			updatedPtr = &dCopy
		}
		checkChangelog(cfg, rel, updatedPtr, col)
	}
}

func checkChangelog(cfg *config.Config, rel string, updatedDate *time.Time, col *diag.Collector) {
	abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(abs)
	if err != nil {
		return
	}
	lines := stripFencedCodeLines(string(raw))
	headingIdx := -1
	for idx, ln := range lines {
		if strings.TrimRight(ln, " \t") == cfg.Rules.ChangelogHeading {
			headingIdx = idx
			break
		}
	}
	if headingIdx < 0 {
		col.Errorf("WS-CHANGELOG-001", rel, 1, 1, "缺少 %s", cfg.Rules.ChangelogHeading)
		return
	}

	endIdx := len(lines)
	for idx := headingIdx + 1; idx < len(lines); idx++ {
		if strings.HasPrefix(lines[idx], "## ") {
			endIdx = idx
			break
		}
	}

	type rowInfo struct {
		lineNo int
		text   string
	}
	var rows []rowInfo
	for idx := headingIdx + 1; idx < endIdx; idx++ {
		trimmed := strings.TrimSpace(lines[idx])
		if strings.HasPrefix(trimmed, "|") {
			rows = append(rows, rowInfo{lineNo: idx + 1, text: trimmed})
		}
	}
	if len(rows) < 3 {
		col.Error("WS-CHANGELOG-002", rel, headingIdx+1, 1, "变更记录至少要有一行")
		return
	}

	headerCells := splitTableRow(rows[0].text)
	if len(headerCells) < 3 || headerCells[0] != "日期" || headerCells[1] != "变更" || headerCells[2] != "依据" {
		col.Error("WS-CHANGELOG-002", rel, rows[0].lineNo, 1, "变更记录表头应为 | 日期 | 变更 | 依据 |")
		return
	}

	var dates []string
	var firstDateLine int
	orderErrReported := false
	prevDate := ""

	for _, r := range rows[2:] {
		cells := splitTableRow(r.text)
		if len(cells) < 3 {
			col.Errorf("WS-CHANGELOG-002", rel, r.lineNo, 1, "变更记录行格式错误：%s", r.text)
			continue
		}
		if !changelogDateRe.MatchString(cells[0]) {
			col.Errorf("WS-CHANGELOG-002", rel, r.lineNo, 1, "变更记录日期格式错误：%s", cells[0])
			continue
		}
		if len(dates) == 0 {
			firstDateLine = r.lineNo
		}
		if prevDate != "" && cells[0] > prevDate && !orderErrReported {
			orderErrReported = true
			col.Error("WS-CHANGELOG-003", rel, r.lineNo, 1, "变更记录应按日期倒序排列")
		}
		prevDate = cells[0]
		dates = append(dates, cells[0])
	}

	if updatedDate != nil && len(dates) > 0 {
		updStr := updatedDate.Format("2006-01-02")
		if dates[0] != updStr {
			col.Errorf("WS-CHANGELOG-004", rel, firstDateLine, 1, "变更记录最新日期 %s 与 frontmatter updated (%s) 不一致", dates[0], updStr)
		}
	}
}

func splitTableRow(row string) []string {
	trimmed := strings.Trim(row, "|")
	parts := strings.Split(trimmed, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}
