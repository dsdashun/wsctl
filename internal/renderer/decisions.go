package renderer

import (
	"fmt"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

func RenderDecisions(cfg *config.Config, ws *model.Workspace, fromSubdir bool) string {
	if _, ok := cfg.LayerMount("adr"); ok {
		return renderLayerCatalog(cfg, ws, "adr")
	}
	names := blockNamesMap(ws.Blocks)
	prefix := ""
	if fromSubdir {
		prefix = "../"
	}
	lines := []string{
		generatedHeader + "# 决策与 ADR 总索引",
		"",
		"合并展示根级团队决策（`decisions/`）与方向级 ADR（`portfolio/*/design/adr/`）。",
		"",
		"| 范围 | 编号 | 标题 | 状态 | 日期 | 取代关系 |",
		"|---|---|---|---|---|---|",
	}
	for _, d := range ws.Decisions {
		relLbl := "-"
		if d.SupersededBy != "" {
			relLbl = fmt.Sprintf("被 %s 取代", d.SupersededBy)
		} else if len(d.Supersedes) > 0 {
			relLbl = fmt.Sprintf("取代 %s", strings.Join(d.Supersedes, ", "))
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | [%s](%s%s) | %s | %s | %s |",
			scopeLabel(cfg, names, d.Scope), d.ID, d.Title, prefix, d.Path,
			model.DecisionStatusLabels[d.DecisionStatus], fmtDate(d.Date), relLbl))
	}
	lines = append(lines, "",
		fmt.Sprintf("字段规范见 [docs/schema.md](%sdocs/schema.md)。被取代的决策保留原文，状态改为被取代。", prefix),
		"",
	)
	return strings.Join(lines, "\n")
}

func RenderArchive(ws *model.Workspace) string {
	lines := []string{
		generatedHeader + "# 归档索引",
		"",
		"已归档或被取代的页面。活动页面不得链接到这里，Agent 只把它们当历史。",
		"",
	}
	if len(ws.Archive) > 0 {
		lines = append(lines, "| 旧页 | 状态 | 取代者 | 归档日期 | 原因 |", "|---|---|---|---|---|")
		for _, item := range ws.Archive {
			lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s |",
				item.Path, model.ArchiveStatusLabels[item.DocStatus], orDash(item.SupersededBy),
				fmtDate(item.ArchivedOn), item.Reason))
		}
	} else {
		lines = append(lines, "暂无归档页面。")
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}
