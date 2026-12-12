package renderer

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/layer"
	"github.com/dsdashun/wsctl/internal/model"
)

func renderLayerCatalog(cfg *config.Config, ws *model.Workspace, target string) string {
	var out strings.Builder
	if target == "" {
		out.WriteString("# 文档索引\n\n")
		if len(cfg.Governance.RequiredDocs) > 0 {
			out.WriteString("## 入口页\n\n")
			for _, rel := range cfg.Governance.RequiredDocs {
				fmt.Fprintf(&out, "- [%s](%s)\n", rel, rel)
			}
			out.WriteByte('\n')
		}
	}
	for _, mount := range cfg.Layers {
		if target != "" && target != mount.ID {
			continue
		}
		if target == "" {
			fmt.Fprintf(&out, "## %s\n\n", mount.Title)
		} else {
			fmt.Fprintf(&out, "# %s\n\n", mount.Title)
		}
		plugin, _ := (layer.Registry{}).Lookup(mount.ID)
		section := plugin.RenderIndexSection(layerDocs(ws, mount.ID), ws.Drifts)
		if section == "" {
			section = "暂无文档。\n"
		}
		out.WriteString(section)
		out.WriteByte('\n')
	}
	if target == "" && cfg.Modules.Issues {
		out.WriteString(RenderIssues(cfg, ws, IssueFilter{}))
	}
	if target == "" && cfg.Modules.Diagrams {
		out.WriteString("## 图源\n\n")
		for _, diagram := range ws.Diagrams {
			fmt.Fprintf(&out, "- [%s](%s)\n", diagram.Name, diagram.Path)
		}
	}
	return out.String()
}

func layerDocs(ws *model.Workspace, id string) []model.LayerDoc {
	var docs []model.LayerDoc
	for _, doc := range ws.LayerDocs {
		if doc.LayerID == id {
			docs = append(docs, doc)
		}
	}
	return docs
}

func renderLayerStatus(cfg *config.Config, ws *model.Workspace) string {
	var out strings.Builder
	out.WriteString("# 文档状态\n\n")
	for _, mount := range cfg.Layers {
		fmt.Fprintf(&out, "- %s %d\n", mount.Title, ws.Summary.Layers[mount.ID])
	}
	out.WriteByte('\n')
	for _, section := range []struct {
		title string
		match func(model.LayerDoc) bool
	}{
		{"活跃与提议计划", func(d model.LayerDoc) bool {
			return d.LayerID == "plans" && (d.Status == "active" || d.Status == "proposed")
		}},
		{"草稿文档", func(d model.LayerDoc) bool { return d.Status == "draft" }},
		{"提议中的 ADR", func(d model.LayerDoc) bool { return d.LayerID == "adr" && d.Status == "proposed" }},
	} {
		fmt.Fprintf(&out, "## %s\n\n", section.title)
		count := 0
		for _, doc := range ws.LayerDocs {
			if section.match(doc) {
				fmt.Fprintf(&out, "- [%s](%s) · %s\n", doc.Title, doc.Path, doc.Status)
				count++
			}
		}
		if count == 0 {
			out.WriteString("暂无。\n")
		}
		out.WriteByte('\n')
	}
	writeDrifts(&out, ws.Drifts)
	docs := slices.Clone(ws.LayerDocs)
	slices.SortStableFunc(docs, func(a, b model.LayerDoc) int { return b.Updated.Compare(a.Updated) })
	if len(docs) > 10 {
		docs = docs[:10]
	}
	if len(docs) > 0 {
		out.WriteString("## 最近更新\n\n")
		for _, doc := range docs {
			fmt.Fprintf(&out, "- %s [%s](%s)\n", doc.Updated.Format(time.DateOnly), doc.Title, doc.Path)
		}
	}
	return out.String()
}

func RenderPlans(ws *model.Workspace, all bool) string {
	var out strings.Builder
	out.WriteString("# 施工计划\n\n")
	rows := 0
	for _, doc := range layerDocs(ws, "plans") {
		if !all && doc.Status != "active" && doc.Status != "proposed" {
			continue
		}
		if rows == 0 {
			out.WriteString("| 计划 | 状态 | 创建 | 更新 | 摘要 |\n|---|---|---|---|---|\n")
		}
		fmt.Fprintf(&out, "| [%s](%s) | %s | %s | %s | %s |\n", doc.Title, doc.Path, doc.Status, doc.Created.Format(time.DateOnly), doc.Updated.Format(time.DateOnly), strings.ReplaceAll(doc.Summary, "|", `\|`))
		rows++
	}
	if rows == 0 {
		out.WriteString("暂无施工计划。\n")
	}
	out.WriteByte('\n')
	writeDrifts(&out, ws.Drifts)
	return out.String()
}

func writeDrifts(out *strings.Builder, drifts []model.DriftNotice) {
	if len(drifts) == 0 {
		return
	}
	out.WriteString("## 契约漂移\n\n")
	for _, notice := range drifts {
		fmt.Fprintf(out, "- WS-DRIFT-001 [%s](%s) 的上游 [%s](%s) 更新于 %s。\n", notice.Plan, notice.Plan, notice.Upstream, notice.Upstream, notice.Updated.Format(time.DateOnly))
	}
	out.WriteByte('\n')
}
