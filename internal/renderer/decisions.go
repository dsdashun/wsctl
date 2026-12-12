package renderer

import (
	"fmt"
	"path"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

func RenderDecisions(cfg *config.Config, ws *model.Workspace, fromSubdir bool) string {
	if mount, ok := cfg.LayerMount("adr"); ok {
		return renderLayerDecisions(mount, ws.Decisions, fromSubdir)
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

func renderLayerDecisions(mount config.LayerMount, decisions []model.Decision, fromSubdir bool) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n", mount.Title)
	if len(decisions) == 0 {
		out.WriteString("暂无文档。\n\n")
		return out.String()
	}
	out.WriteString("| 编号 | 文档 | 状态 | 日期 | 取代关系 | 摘要 |\n|---|---|---|---|---|---|\n")
	escape := strings.NewReplacer("|", `\|`)
	for _, d := range decisions {
		target := d.Path
		if fromSubdir {
			target = path.Base(target)
		}
		var relations []string
		if d.SupersededBy != "" {
			relations = append(relations, fmt.Sprintf("被 %s 取代", d.SupersededBy))
		}
		if len(d.Supersedes) > 0 {
			relations = append(relations, "取代 "+strings.Join(d.Supersedes, ", "))
		}
		fmt.Fprintf(&out, "| %s | [%s](%s) | %s | %s | %s | %s |\n",
			d.ID, escape.Replace(d.Title), target, d.DecisionStatus, fmtDate(d.Date),
			escape.Replace(orDash(strings.Join(relations, "，"))), escape.Replace(d.Summary))
	}
	out.WriteByte('\n')
	return out.String()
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
