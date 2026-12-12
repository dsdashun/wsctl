package renderer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

var pyDocstringRe = regexp.MustCompile(`(?s)"""(.*?)"""`)

func docKindRank(kind string) int {
	switch kind {
	case "综述":
		return 0
	case "产品":
		return 1
	case "研发结论":
		return 2
	case "客户项目":
		return 3
	case "项目跟进":
		return 4
	default:
		return 9
	}
}

func firstDocstringLine(pyPath string) string {
	raw, err := os.ReadFile(pyPath)
	if err != nil {
		return "-"
	}
	m := pyDocstringRe.FindStringSubmatch(string(raw))
	if m == nil {
		return "-"
	}
	for _, ln := range strings.Split(m[1], "\n") {
		s := strings.TrimSpace(ln)
		if s != "" {
			return s
		}
	}
	return "-"
}

func RenderCatalog(cfg *config.Config, ws *model.Workspace, targetBlock string) string {
	if cfg.HasLayers() {
		return renderLayerCatalog(cfg, ws, targetBlock)
	}
	nameMap := peopleNameMap(ws.People)
	names := blockNamesMap(ws.Blocks)

	if targetBlock != "" && targetBlock != "ALL" {
		var matched *model.Block
		for i := range ws.Blocks {
			if ws.Blocks[i].Block == targetBlock {
				matched = &ws.Blocks[i]
				break
			}
		}
		if matched == nil {
			return ""
		}
		b := *matched
		var bDocs []model.DocPage
		for _, d := range ws.DocPages {
			if d.Block == b.Block {
				bDocs = append(bDocs, d)
			}
		}
		sort.SliceStable(bDocs, func(i, j int) bool {
			ri, rj := docKindRank(bDocs[i].Kind), docKindRank(bDocs[j].Kind)
			if ri != rj {
				return ri < rj
			}
			return bDocs[i].Path < bDocs[j].Path
		})

		var bADRs []model.Decision
		for _, d := range ws.Decisions {
			if d.Scope == b.Block {
				bADRs = append(bADRs, d)
			}
		}
		var bRefs []model.Reference
		for _, r := range ws.References {
			if r.Scope == b.Block {
				bRefs = append(bRefs, r)
			}
		}
		sort.SliceStable(bRefs, func(i, j int) bool {
			return bRefs[i].SourceDate.After(bRefs[j].SourceDate)
		})
		var bDiags []model.Diagram
		for _, g := range ws.Diagrams {
			if g.Block == b.Block {
				bDiags = append(bDiags, g)
			}
		}
		var bIssues []model.Issue
		for _, it := range ws.Issues {
			if it.Scope == b.Block && !model.IssueClosed[it.IssueStatus] {
				bIssues = append(bIssues, it)
			}
		}
		sortActiveIssues(bIssues, ws.Today)

		lines := []string{
			fmt.Sprintf("# 方向文件地图：%s（%s）", b.Name, b.Block),
			"",
			fmt.Sprintf("> 生命周期：%s｜阶段：%s｜健康：%s｜负责人：%s",
				model.LifecycleLabels[b.Lifecycle], b.Stage, b.Health, nameOrID(nameMap, b.Owner)),
			"",
			"| 类别 | 路径 | 标题 | 用途说明 | 状态 / 更新 |",
			"|---|---|---|---|---|",
			fmt.Sprintf("| 现状 | `portfolio/%s/status.md` | 现状 | %s；焦点：%s | %s |",
				b.Block, b.Stage, b.Focus, fmtDate(b.Updated)),
		}
		for _, d := range bDocs {
			tag := ""
			if d.DocStatus == "draft" {
				tag = " [草稿]"
			}
			desc := orDash(d.Summary)
			if d.Kind == "客户项目" && d.Summary == "" {
				dueS := ""
				if d.Due != nil {
					dueS = "，截止 " + fmtDate(*d.Due)
				}
				desc = fmt.Sprintf("%s｜%s｜%s%s", d.Type, d.ProjectStatus, d.DueNote, dueS)
			}
			lines = append(lines, fmt.Sprintf("| %s | `%s` | %s%s | %s | %s |",
				d.Kind, d.Path, d.Title, tag, desc, fmtDate(d.Updated)))
		}
		for _, adr := range bADRs {
			lines = append(lines, fmt.Sprintf("| 方向 ADR | `%s` | %s %s | %s | %s / %s |",
				adr.Path, adr.ID, adr.Title, adr.Summary, model.DecisionStatusLabels[adr.DecisionStatus], fmtDate(adr.Date)))
		}
		for _, it := range bIssues {
			lines = append(lines, fmt.Sprintf("| 重点事项 | `%s` | %s %s | %s | %s · %s / %s |",
				it.Path, it.ID, it.Title, it.DoneWhen, it.Priority, model.IssueStatusLabels[it.IssueStatus], fmtDate(it.Updated)))
		}
		for _, g := range bDiags {
			lines = append(lines, fmt.Sprintf("| 架构图源 | `%s` | %s | %s | %s · %d KB |",
				g.Path, g.Name, g.Desc, g.Updated, g.SizeKB))
		}
		for _, ref := range bRefs {
			lines = append(lines, fmt.Sprintf("| 参考原文 | `%s` | %s [只读快照] | %s | %s / %s |",
				ref.Path, ref.Title, ref.Summary, cfg.SourceTypeLabel(ref.SourceType), fmtDate(ref.SourceDate)))
		}
		lines = append(lines, "")
		return strings.Join(lines, "\n")
	}

	lines := []string{
		"# 全仓文件地图（Workspace Index）",
		"",
		"> 实时生成自全仓源文档（`wsctl index`）；按单个方向过滤：`wsctl index <方向ID>`。",
		"",
		"## 一 入口、总纲与治理规范",
		"",
		"| 路径 | 标题 | 用途说明 | 更新 |",
		"|---|---|---|---|",
	}
	if _, err := os.Stat(filepath.Join(cfg.Root, "README.md")); err == nil {
		lines = append(lines, "| `README.md` | 工作区入口 | 人类一屏导航、CLI 命令速查与目录结构 | - |")
	}
	if _, err := os.Stat(filepath.Join(cfg.Root, "AGENTS.md")); err == nil {
		lines = append(lines, "| `AGENTS.md` | Agent 入口契约 | Coding Agent 读序、当前事实判据与写入硬门禁 | - |")
	}

	govOrder := map[string]int{}
	for idx, p := range cfg.Governance.IndexOrder {
		govOrder[p] = idx
	}
	govSorted := make([]model.DocPage, len(ws.GovPages))
	copy(govSorted, ws.GovPages)
	sort.SliceStable(govSorted, func(i, j int) bool {
		oi, okI := govOrder[govSorted[i].Path]
		if !okI {
			oi = 99
		}
		oj, okJ := govOrder[govSorted[j].Path]
		if !okJ {
			oj = 99
		}
		if oi != oj {
			return oi < oj
		}
		return govSorted[i].Path < govSorted[j].Path
	})
	for _, p := range govSorted {
		tag := ""
		if p.DocStatus == "draft" {
			tag = " [草稿]"
		}
		lines = append(lines, fmt.Sprintf("| `%s` | %s%s | %s | %s |",
			p.Path, p.Title, tag, p.Summary, fmtDate(p.Updated)))
	}
	lines = append(lines, "")

	secNo := 2
	cnNum := func(n int) string {
		nums := []string{"零", "一", "二", "三", "四", "五", "六", "七"}
		if n >= 0 && n < len(nums) {
			return nums[n]
		}
		return fmt.Sprintf("%d", n)
	}

	if cfg.Modules.Portfolio {
		lines = append(lines, fmt.Sprintf("## %s 投入方向（%d 个，`portfolio/`）", cnNum(secNo), len(ws.Blocks)), "")
		secNo++
		for _, b := range sortedBlocks(cfg, ws.Blocks) {
			if cfg.Modules.Team {
				members := peopleIn(cfg, ws.People, b.Block)
				lines = append(lines, fmt.Sprintf("### %s（`%s`｜%s｜健康：%s｜当前 %d 人）",
					b.Name, b.Block, model.LifecycleLabels[b.Lifecycle], b.Health, len(members)))
			} else {
				lines = append(lines, fmt.Sprintf("### %s（`%s`｜%s｜健康：%s）",
					b.Name, b.Block, model.LifecycleLabels[b.Lifecycle], b.Health))
			}
			lines = append(lines, "", "| 类别 | 路径 | 标题 | 用途说明 | 状态 / 更新 |", "|---|---|---|---|---|")
			lines = append(lines, fmt.Sprintf("| 现状 | `portfolio/%s/status.md` | 现状 | %s；焦点：%s | %s |",
				b.Block, b.Stage, b.Focus, fmtDate(b.Updated)))

			var bDocs []model.DocPage
			for _, d := range ws.DocPages {
				if d.Block == b.Block {
					bDocs = append(bDocs, d)
				}
			}
			sort.SliceStable(bDocs, func(i, j int) bool {
				ri, rj := docKindRank(bDocs[i].Kind), docKindRank(bDocs[j].Kind)
				if ri != rj {
					return ri < rj
				}
				return bDocs[i].Path < bDocs[j].Path
			})
			for _, d := range bDocs {
				tag := ""
				if d.DocStatus == "draft" {
					tag = " [草稿]"
				}
				desc := orDash(d.Summary)
				if d.Kind == "客户项目" && d.Summary == "" {
					dueS := ""
					if d.Due != nil {
						dueS = "，截止 " + fmtDate(*d.Due)
					}
					desc = fmt.Sprintf("%s｜%s｜%s%s", d.Type, d.ProjectStatus, d.DueNote, dueS)
				}
				lines = append(lines, fmt.Sprintf("| %s | `%s` | %s%s | %s | %s |",
					d.Kind, d.Path, d.Title, tag, desc, fmtDate(d.Updated)))
			}
			for _, adr := range ws.Decisions {
				if adr.Scope == b.Block {
					lines = append(lines, fmt.Sprintf("| 方向 ADR | `%s` | %s %s | %s | %s / %s |",
						adr.Path, adr.ID, adr.Title, adr.Summary, model.DecisionStatusLabels[adr.DecisionStatus], fmtDate(adr.Date)))
				}
			}
			for _, g := range ws.Diagrams {
				if g.Block == b.Block {
					lines = append(lines, fmt.Sprintf("| 架构图源 | `%s` | %s | %s | %s · %d KB |",
						g.Path, g.Name, g.Desc, g.Updated, g.SizeKB))
				}
			}
			lines = append(lines, "")
		}
	}

	if cfg.Modules.Decisions {
		var rootDecs []model.Decision
		for _, d := range ws.Decisions {
			if d.Scope == cfg.Workspace.RootScope {
				rootDecs = append(rootDecs, d)
			}
		}
		lines = append(lines, fmt.Sprintf("## %s %s决策（`decisions/`）", cnNum(secNo), cfg.Workspace.RootScopeLabel), "",
			"| 路径 | 编号与标题 | 核心结论 | 状态 / 日期 |", "|---|---|---|---|")
		secNo++
		for _, d := range rootDecs {
			lines = append(lines, fmt.Sprintf("| `%s` | %s %s | %s | %s / %s |",
				d.Path, d.ID, d.Title, d.Summary, model.DecisionStatusLabels[d.DecisionStatus], fmtDate(d.Date)))
		}
		lines = append(lines, "")
	}

	if cfg.Modules.Issues {
		var activeIssues []model.Issue
		for _, it := range ws.Issues {
			if !model.IssueClosed[it.IssueStatus] {
				activeIssues = append(activeIssues, it)
			}
		}
		sortActiveIssues(activeIssues, ws.Today)
		closedCnt := len(ws.Issues) - len(activeIssues)
		lines = append(lines, fmt.Sprintf("## %s 重点事项追踪（`issues/`，活跃 %d / 已收口 %d）", cnNum(secNo), len(activeIssues), closedCnt), "")
		secNo++
		if len(activeIssues) > 0 {
			lines = append(lines, "| 路径 | 编号与标题 | 范围 | 跟进人 | 状态 / 跟进 |", "|---|---|---|---|---|")
			for _, it := range activeIssues {
				lines = append(lines, fmt.Sprintf("| `%s` | %s %s | %s | %s | %s · %s / %s |",
					it.Path, it.ID, it.Title, scopeLabel(cfg, names, it.Scope), formatIssueAssignees(it, nameMap),
					it.Priority, model.IssueStatusLabels[it.IssueStatus], formatIssueSchedule(it, ws.Today)))
			}
		} else {
			lines = append(lines, "暂无活跃重点事项，规则见 `issues/README.md`（运行 `wsctl issue list` 或 `wsctl issue new` 管理）。")
		}
		lines = append(lines, "")
	}

	if cfg.Modules.References {
		lines = append(lines, fmt.Sprintf("## %s 参考原文（`references/`，只读快照，冲突时以活动层为准）", cnNum(secNo)), "")
		secNo++
		if len(ws.References) > 0 {
			refs := make([]model.Reference, len(ws.References))
			copy(refs, ws.References)
			sort.SliceStable(refs, func(i, j int) bool {
				si, sj := 0, 0
				if refs[i].Scope != cfg.Workspace.RootScope {
					si = cfg.BlockIndex(refs[i].Scope) + 1
				}
				if refs[j].Scope != cfg.Workspace.RootScope {
					sj = cfg.BlockIndex(refs[j].Scope) + 1
				}
				if si != sj {
					return si < sj
				}
				return refs[i].SourceDate.Before(refs[j].SourceDate)
			})
			lines = append(lines, "| 范围 | 路径 | 标题 | 用途说明 | 类型 / 原文日期 |", "|---|---|---|---|---|")
			for _, ref := range refs {
				lines = append(lines, fmt.Sprintf("| %s | `%s` | %s | %s | %s / %s |",
					scopeLabel(cfg, names, ref.Scope), ref.Path, ref.Title, ref.Summary,
					cfg.SourceTypeLabel(ref.SourceType), fmtDate(ref.SourceDate)))
			}
		} else {
			lines = append(lines, "暂无参考原文快照，规则见 `references/README.md`。")
		}
		lines = append(lines, "")
	}

	if !cfg.Modules.Portfolio && cfg.Modules.Diagrams && len(ws.Diagrams) > 0 {
		lines = append(lines, fmt.Sprintf("## %s 架构图源（`design/diagrams/`）", cnNum(secNo)), "",
			"| 路径 | 文件名 | 说明 | 更新与体积 |", "|---|---|---|---|")
		secNo++
		for _, g := range ws.Diagrams {
			lines = append(lines, fmt.Sprintf("| `%s` | %s | %s | %s · %d KB |",
				g.Path, g.Name, g.Desc, g.Updated, g.SizeKB))
		}
		lines = append(lines, "")
	}

	lines = append(lines, fmt.Sprintf("## %s 人员、归档与工作区工具", cnNum(secNo)), "", "| 路径 | 说明 |", "|---|---|")
	if cfg.Modules.Team {
		lines = append(lines, fmt.Sprintf("| `team/people/*.yaml` | 共 %d 份人员唯一事实源（运行 `wsctl team` 查看按方向、兼岗、转出与接口人视图） |", len(ws.People)))
	}
	if cfg.Modules.Issues {
		lines = append(lines, "| `issues/README.md` | 重点事项追踪边界、编号规则与 CLI 用法（运行 `wsctl issue list` 查看） |")
	}
	if cfg.Modules.Archive {
		lines = append(lines, "| `archive/README.md` | 归档与墓碑规则（以下归档页仅作历史，严禁当作现状引用） |")
		for _, item := range ws.Archive {
			lines = append(lines, fmt.Sprintf("| `%s` | [%s · %s] %s：%s |",
				item.Path, model.ArchiveStatusLabels[item.DocStatus], fmtDate(item.ArchivedOn), item.Title, item.Reason))
		}
	}
	if pyFiles, err := filepath.Glob(filepath.Join(cfg.Root, "tools", "*.py")); err == nil && len(pyFiles) > 0 {
		sort.Strings(pyFiles)
		for _, py := range pyFiles {
			relPy := "tools/" + filepath.Base(py)
			lines = append(lines, fmt.Sprintf("| `%s` | %s |", relPy, firstDocstringLine(py)))
		}
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func RenderDirectionIndex(cfg *config.Config, block model.Block, docs []model.DocPage, decisions []model.Decision, nameMap map[string]string) string {
	lines := []string{
		generatedHeader + fmt.Sprintf("# %s 文档索引", block.Name),
		"",
		"由 `wsctl` 扫描本目录生成。目录规则见 [README.md](README.md)。",
		"",
		"## 综述",
		"",
		"| 文档 | 更新 | 复核期 |",
		"|---|---|---|",
		fmt.Sprintf("| [现状](status.md) | %s | %s |", fmtDate(block.Updated), fmtDate(block.NextReview)),
	}
	var overviews []model.DocPage
	for _, d := range docs {
		if d.Kind == "综述" {
			overviews = append(overviews, d)
		}
	}
	sort.SliceStable(overviews, func(i, j int) bool { return overviews[i].Rel < overviews[j].Rel })
	for _, d := range overviews {
		lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s |", d.Title, d.Rel, fmtDate(d.Updated), fmtDate(d.NextReview)))
	}
	lines = append(lines, "", "## 产品", "")
	var product []model.DocPage
	for _, d := range docs {
		if d.Kind == "产品" {
			product = append(product, d)
		}
	}
	if len(product) > 0 {
		sort.SliceStable(product, func(i, j int) bool { return product[i].Rel < product[j].Rel })
		lines = append(lines, "| 文档 | 状态 | 更新 | 复核期 |", "|---|---|---|---|")
		for _, d := range product {
			lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s |",
				d.Title, d.Rel, model.DocStatusLabels[d.DocStatus], fmtDate(d.Updated), fmtDate(d.NextReview)))
		}
	} else {
		lines = append(lines, "暂无产品文档。")
	}

	lines = append(lines, "", "## 研发结论", "")
	var design []model.DocPage
	for _, d := range docs {
		if d.Kind == "研发结论" {
			design = append(design, d)
		}
	}
	if len(design) > 0 {
		sort.SliceStable(design, func(i, j int) bool { return design[i].Rel < design[j].Rel })
		lines = append(lines, "| 文档 | 状态 | 更新 | 复核期 |", "|---|---|---|---|")
		for _, d := range design {
			lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s |",
				d.Title, d.Rel, model.DocStatusLabels[d.DocStatus], fmtDate(d.Updated), fmtDate(d.NextReview)))
		}
	} else {
		lines = append(lines, "暂无独立结论，见 [design/README.md](design/README.md)。")
	}

	var dirADRs []model.Decision
	for _, d := range decisions {
		if d.Scope == block.Block {
			dirADRs = append(dirADRs, d)
		}
	}
	if len(dirADRs) > 0 {
		lines = append(lines, "", "## 方向级 ADR", "", "| 编号 | 标题 | 状态 | 日期 |", "|---|---|---|---|")
		prefix := "portfolio/" + block.Block + "/"
		for _, d := range dirADRs {
			adrRel := strings.TrimPrefix(d.Path, prefix)
			lines = append(lines, fmt.Sprintf("| %s | [%s](%s) | %s | %s |",
				d.ID, d.Title, adrRel, model.DecisionStatusLabels[d.DecisionStatus], fmtDate(d.Date)))
		}
	}

	lines = append(lines, "", "## 客户项目", "")
	var projects []model.DocPage
	for _, d := range docs {
		if d.Kind == "客户项目" {
			projects = append(projects, d)
		}
	}
	if len(projects) > 0 {
		sort.SliceStable(projects, func(i, j int) bool { return projects[i].Rel < projects[j].Rel })
		lines = append(lines, "| 项目 | 类型 | 状态 | 关键日期 | 负责人 | 更新 |", "|---|---|---|---|---|---|")
		for _, d := range projects {
			dueStr := d.DueNote
			if d.Due != nil {
				dueStr = fmtDate(*d.Due) + " " + d.DueNote
			}
			lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s | %s | %s | %s |",
				d.Project, d.Rel, d.Type, d.ProjectStatus, dueStr, formatOwners(d.Owners, nameMap), fmtDate(d.Updated)))
		}
	} else {
		lines = append(lines, "暂无客户项目。")
	}

	var updates []model.DocPage
	for _, d := range docs {
		if d.Kind == "项目跟进" {
			updates = append(updates, d)
		}
	}
	if len(updates) > 0 {
		sort.SliceStable(updates, func(i, j int) bool { return updates[i].Rel < updates[j].Rel })
		lines = append(lines, "", "## 项目跟进", "", "| 文档 | 更新 | 复核期 |", "|---|---|---|")
		for _, d := range updates {
			lines = append(lines, fmt.Sprintf("| [%s](%s) | %s | %s |", d.Title, d.Rel, fmtDate(d.Updated), fmtDate(d.NextReview)))
		}
	}

	lines = append(lines, "", "跨方向总表：`wsctl engagements`。", "")
	return strings.Join(lines, "\n")
}
