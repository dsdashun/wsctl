package renderer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/layer"
	"github.com/dsdashun/wsctl/internal/model"
)

type LayerListFilter struct {
	Statuses  []string
	HasStatus bool
	All       bool
	Query     string
}

type LayerListItem struct {
	ID           string   `json:"id,omitempty"`
	Path         string   `json:"path"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	Summary      string   `json:"summary"`
	Date         string   `json:"date,omitempty"`
	Created      string   `json:"created,omitempty"`
	Updated      string   `json:"updated,omitempty"`
	Supersedes   []string `json:"supersedes,omitempty"`
	SupersededBy string   `json:"superseded_by,omitempty"`
}

type LayerListPayload struct {
	Layer  string              `json:"layer"`
	Path   string              `json:"path"`
	Title  string              `json:"title"`
	Count  int                 `json:"count"`
	Items  []LayerListItem     `json:"items"`
	Drifts []model.DriftNotice `json:"drifts,omitempty"`
}

type LayerShowPayload struct {
	Layer        string              `json:"layer"`
	Role         model.LayerRole     `json:"role"`
	ID           string              `json:"id,omitempty"`
	Path         string              `json:"path"`
	Title        string              `json:"title"`
	Status       string              `json:"status"`
	Summary      string              `json:"summary"`
	Date         string              `json:"date,omitempty"`
	Created      string              `json:"created,omitempty"`
	Updated      string              `json:"updated,omitempty"`
	BasedOn      []string            `json:"based_on"`
	ReferencedBy []string            `json:"referenced_by"`
	Supersedes   []string            `json:"supersedes,omitempty"`
	SupersededBy string              `json:"superseded_by,omitempty"`
	Drifts       []model.DriftNotice `json:"drifts,omitempty"`
	Body         *string             `json:"body,omitempty"`
}

var (
	adrDigitsRe  = regexp.MustCompile(`^\d{1,4}$`)
	planDateRe   = regexp.MustCompile(`^\d{8}$`)
	tableCellEsc = strings.NewReplacer("|", `\|`)
)

func FilterLayerDocs(spec layer.CommandSpec, docs []model.LayerDoc, filter LayerListFilter) ([]model.LayerDoc, error) {
	allowed := make(map[string]bool, len(spec.AllowedStatuses))
	for _, s := range spec.AllowedStatuses {
		allowed[s] = true
	}

	var statusSet map[string]bool
	if filter.HasStatus {
		statusSet = make(map[string]bool)
		for _, raw := range filter.Statuses {
			for _, part := range strings.Split(raw, ",") {
				s := strings.TrimSpace(part)
				if s == "" {
					continue
				}
				if !allowed[s] {
					return nil, fmt.Errorf("非法状态 %q（%s 合法状态：%s）", s, spec.Use, strings.Join(spec.AllowedStatuses, ", "))
				}
				statusSet[s] = true
			}
		}
		if len(statusSet) == 0 {
			return nil, fmt.Errorf("--status 不能为空（%s 合法状态：%s）", spec.Use, strings.Join(spec.AllowedStatuses, ", "))
		}
	} else if !filter.All {
		statusSet = make(map[string]bool, len(spec.DefaultStatuses))
		for _, s := range spec.DefaultStatuses {
			statusSet[s] = true
		}
	}

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	out := make([]model.LayerDoc, 0, len(docs))
	for _, doc := range docs {
		if statusSet != nil && !statusSet[doc.Status] {
			continue
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(doc.Title), q) &&
				!strings.Contains(strings.ToLower(doc.Path), q) &&
				!strings.Contains(strings.ToLower(doc.Summary), q) &&
				!strings.Contains(strings.ToLower(doc.ID), q) {
				continue
			}
		}
		out = append(out, doc)
	}
	return out, nil
}

func ResolveLayerDoc(mount config.LayerMount, spec layer.CommandSpec, docs []model.LayerDoc, target string) (model.LayerDoc, error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return model.LayerDoc{}, fmt.Errorf("目标不能为空")
	}
	cleanTarget := path.Clean(strings.ReplaceAll(trimmed, `\`, "/"))
	layerPrefix := strings.TrimSuffix(mount.Path, "/") + "/"

	matchTier := func(pred func(model.LayerDoc) bool) (model.LayerDoc, bool, error) {
		var matches []model.LayerDoc
		for _, doc := range docs {
			if pred(doc) {
				matches = append(matches, doc)
			}
		}
		if len(matches) == 1 {
			return matches[0], true, nil
		}
		if len(matches) > 1 {
			paths := make([]string, 0, len(matches))
			for _, m := range matches {
				paths = append(paths, m.Path)
			}
			slices.Sort(paths)
			return model.LayerDoc{}, true, fmt.Errorf("目标 %q 在 %s 中匹配到多篇文档，请精确指定路径：\n- %s", target, mount.ID, strings.Join(paths, "\n- "))
		}
		return model.LayerDoc{}, false, nil
	}

	// 1. Exact repo-relative path or layer-relative path
	if doc, ok, err := matchTier(func(doc model.LayerDoc) bool {
		relToLayer := strings.TrimPrefix(doc.Path, layerPrefix)
		return doc.Path == cleanTarget || relToLayer == cleanTarget
	}); ok {
		return doc, err
	}

	// 2. Exact slug / base filename without .md
	targetSlug := strings.TrimSuffix(cleanTarget, ".md")
	if !strings.Contains(cleanTarget, "/") {
		if doc, ok, err := matchTier(func(doc model.LayerDoc) bool {
			slug := strings.TrimSuffix(path.Base(doc.Path), ".md")
			return slug == targetSlug
		}); ok {
			return doc, err
		}
	}

	// 3. ADR short ID normalization (e.g. 2, 02, 0002, ADR-0002, adr-2)
	if spec.HasIDPrefix {
		if normID, ok := normalizeADRShortID(trimmed); ok {
			if doc, matched, err := matchTier(func(doc model.LayerDoc) bool {
				return doc.ID == normID || strings.HasPrefix(path.Base(doc.Path), normID+"-")
			}); matched {
				return doc, err
			}
		}
	}

	// 4. Plan date prefix & unique basename prefix/substring
	lowerTarget := strings.ToLower(targetSlug)
	if spec.HasDatePrefix && planDateRe.MatchString(trimmed) {
		if doc, ok, err := matchTier(func(doc model.LayerDoc) bool {
			return strings.HasPrefix(path.Base(doc.Path), trimmed+"-")
		}); ok {
			return doc, err
		}
	}

	if doc, ok, err := matchTier(func(doc model.LayerDoc) bool {
		slug := strings.ToLower(strings.TrimSuffix(path.Base(doc.Path), ".md"))
		return strings.HasPrefix(slug, lowerTarget)
	}); ok {
		return doc, err
	}

	if spec.HasDatePrefix {
		if doc, ok, err := matchTier(func(doc model.LayerDoc) bool {
			slug := strings.ToLower(strings.TrimSuffix(path.Base(doc.Path), ".md"))
			return strings.Contains(slug, lowerTarget)
		}); ok {
			return doc, err
		}
	}

	return model.LayerDoc{}, fmt.Errorf("在 %s 中未找到匹配 %q 的文档", mount.ID, target)
}

func normalizeADRShortID(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "adr-")
	if !adrDigitsRe.MatchString(s) {
		return "", false
	}
	for len(s) < 4 {
		s = "0" + s
	}
	return s, true
}

func ComputeReferencedBy(ws *model.Workspace, targetPath string) []string {
	cleanTarget := path.Clean(targetPath)
	seen := make(map[string]bool)
	for _, doc := range ws.LayerDocs {
		for _, ref := range doc.BasedOn {
			if path.Clean(ref.Path) == cleanTarget {
				seen[doc.Path] = true
				break
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func fmtDateOrEmpty(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

func encodeJSONString(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func filterDriftsForDocs(drifts []model.DriftNotice, docs []model.LayerDoc) []model.DriftNotice {
	if len(drifts) == 0 || len(docs) == 0 {
		return nil
	}
	matched := make(map[string]bool, len(docs))
	for _, doc := range docs {
		matched[doc.Path] = true
	}
	var out []model.DriftNotice
	for _, notice := range drifts {
		if matched[notice.Plan] {
			out = append(out, notice)
		}
	}
	return out
}

func RenderLayerList(mount config.LayerMount, spec layer.CommandSpec, ws *model.Workspace, filter LayerListFilter, format string) (string, error) {
	docs, err := FilterLayerDocs(spec, layerDocs(ws, mount.ID), filter)
	if err != nil {
		return "", err
	}
	var matchedDrifts []model.DriftNotice
	if mount.ID == "plans" {
		matchedDrifts = filterDriftsForDocs(ws.Drifts, docs)
	}
	switch format {
	case "", "md", "text":
		var out strings.Builder
		fmt.Fprintf(&out, "# %s\n\n", mount.Title)
		switch mount.ID {
		case "adr":
			if len(docs) == 0 {
				out.WriteString("暂无文档。\n\n")
				return out.String(), nil
			}
			out.WriteString("| 编号 | 文档 | 状态 | 日期 | 取代关系 | 摘要 |\n|---|---|---|---|---|---|\n")
			for _, doc := range docs {
				id := doc.ID
				if id == "" {
					id, _, _ = strings.Cut(path.Base(doc.Path), "-")
				}
				var relations []string
				if doc.SupersededBy != "" {
					relations = append(relations, fmt.Sprintf("被 %s 取代", doc.SupersededBy))
				}
				if len(doc.Supersedes) > 0 {
					relations = append(relations, "取代 "+strings.Join(doc.Supersedes, ", "))
				}
				fmt.Fprintf(&out, "| %s | [%s](%s) | %s | %s | %s | %s |\n",
					id, tableCellEsc.Replace(doc.Title), doc.Path, doc.Status, fmtDateOrEmpty(doc.Updated),
					tableCellEsc.Replace(orDash(strings.Join(relations, "，"))), tableCellEsc.Replace(doc.Summary))
			}
			out.WriteByte('\n')
		case "plans":
			if len(docs) == 0 {
				out.WriteString("暂无施工计划。\n")
			} else {
				out.WriteString("| 计划 | 状态 | 创建 | 更新 | 摘要 |\n|---|---|---|---|---|\n")
				for _, doc := range docs {
					fmt.Fprintf(&out, "| [%s](%s) | %s | %s | %s | %s |\n",
						tableCellEsc.Replace(doc.Title), doc.Path, doc.Status,
						fmtDateOrEmpty(doc.Created), fmtDateOrEmpty(doc.Updated),
						tableCellEsc.Replace(doc.Summary))
				}
			}
			out.WriteByte('\n')
			writeDrifts(&out, matchedDrifts)
		default:
			if len(docs) == 0 {
				out.WriteString("暂无文档。\n\n")
				return out.String(), nil
			}
			out.WriteString("| 文档 | 状态 | 更新 | 摘要 |\n|---|---|---|---|\n")
			for _, doc := range docs {
				fmt.Fprintf(&out, "| [%s](%s) | %s | %s | %s |\n",
					tableCellEsc.Replace(doc.Title), doc.Path, doc.Status,
					fmtDateOrEmpty(doc.Updated), tableCellEsc.Replace(doc.Summary))
			}
			out.WriteByte('\n')
		}
		return out.String(), nil

	case "json":
		items := make([]LayerListItem, 0, len(docs))
		for _, doc := range docs {
			item := LayerListItem{
				Path:    doc.Path,
				Title:   doc.Title,
				Status:  doc.Status,
				Summary: doc.Summary,
			}
			switch mount.ID {
			case "adr":
				item.ID = doc.ID
				item.Date = fmtDateOrEmpty(doc.Updated)
				item.Supersedes = doc.Supersedes
				item.SupersededBy = doc.SupersededBy
			case "plans":
				item.Created = fmtDateOrEmpty(doc.Created)
				item.Updated = fmtDateOrEmpty(doc.Updated)
			default:
				item.Updated = fmtDateOrEmpty(doc.Updated)
			}
			items = append(items, item)
		}
		payload := LayerListPayload{
			Layer: mount.ID,
			Path:  mount.Path,
			Title: mount.Title,
			Count: len(items),
			Items: items,
		}
		if mount.ID == "plans" && len(matchedDrifts) > 0 {
			payload.Drifts = matchedDrifts
		}
		return encodeJSONString(payload)

	default:
		return "", fmt.Errorf("不支持的输出格式：%q（支持 md 或 json）", format)
	}
}

func RenderLayerShow(mount config.LayerMount, spec layer.CommandSpec, ws *model.Workspace, target string, metaOnly bool, format string) (string, error) {
	doc, err := ResolveLayerDoc(mount, spec, layerDocs(ws, mount.ID), target)
	if err != nil {
		return "", err
	}
	basedOn := make([]string, 0, len(doc.BasedOn))
	for _, ref := range doc.BasedOn {
		basedOn = append(basedOn, path.Clean(ref.Path))
	}
	refBy := ComputeReferencedBy(ws, doc.Path)

	var docDrifts []model.DriftNotice
	if mount.ID == "plans" {
		for _, notice := range ws.Drifts {
			if notice.Plan == doc.Path {
				docDrifts = append(docDrifts, notice)
			}
		}
	}

	switch format {
	case "", "md", "text":
		var out strings.Builder
		heading := doc.Title
		if heading == "" {
			heading = doc.Path
		}
		fmt.Fprintf(&out, "# %s\n\n", heading)
		fmt.Fprintf(&out, "- 路径：`%s`\n", doc.Path)
		fmt.Fprintf(&out, "- Layer：`%s`（role: `%s`）\n", mount.ID, doc.Role)
		if doc.ID != "" {
			fmt.Fprintf(&out, "- 编号：`%s`\n", doc.ID)
		}
		fmt.Fprintf(&out, "- 状态：`%s`\n", doc.Status)
		switch mount.ID {
		case "adr":
			fmt.Fprintf(&out, "- 日期：`%s`\n", fmtDateOrEmpty(doc.Updated))
		case "plans":
			fmt.Fprintf(&out, "- 创建：`%s`\n", fmtDateOrEmpty(doc.Created))
			fmt.Fprintf(&out, "- 更新：`%s`\n", fmtDateOrEmpty(doc.Updated))
		default:
			fmt.Fprintf(&out, "- 更新：`%s`\n", fmtDateOrEmpty(doc.Updated))
		}
		fmt.Fprintf(&out, "- 摘要：%s\n", doc.Summary)
		if mount.ID == "adr" {
			if len(doc.Supersedes) > 0 {
				fmt.Fprintf(&out, "- supersedes：%s\n", strings.Join(doc.Supersedes, ", "))
			} else {
				out.WriteString("- supersedes：无\n")
			}
			if doc.SupersededBy != "" {
				fmt.Fprintf(&out, "- superseded_by：%s\n", doc.SupersededBy)
			} else {
				out.WriteString("- superseded_by：无\n")
			}
		}
		if len(basedOn) > 0 {
			fmt.Fprintf(&out, "- based_on：%s\n", strings.Join(basedOn, ", "))
		} else {
			out.WriteString("- based_on：无\n")
		}
		if len(refBy) > 0 {
			fmt.Fprintf(&out, "- referenced_by：%s\n", strings.Join(refBy, ", "))
		} else {
			out.WriteString("- referenced_by：无\n")
		}
		if len(docDrifts) > 0 {
			out.WriteString("\n")
			writeDrifts(&out, docDrifts)
		}
		if !metaOnly {
			body := strings.TrimLeft(doc.Body, "\n")
			out.WriteString("\n---\n\n")
			out.WriteString(body)
			if len(body) > 0 && !strings.HasSuffix(body, "\n") {
				out.WriteByte('\n')
			}
		}
		return out.String(), nil

	case "json":
		payload := LayerShowPayload{
			Layer:        mount.ID,
			Role:         doc.Role,
			ID:           doc.ID,
			Path:         doc.Path,
			Title:        doc.Title,
			Status:       doc.Status,
			Summary:      doc.Summary,
			BasedOn:      basedOn,
			ReferencedBy: refBy,
			Supersedes:   doc.Supersedes,
			SupersededBy: doc.SupersededBy,
			Drifts:       docDrifts,
		}
		switch mount.ID {
		case "adr":
			payload.Date = fmtDateOrEmpty(doc.Updated)
		case "plans":
			payload.Created = fmtDateOrEmpty(doc.Created)
			payload.Updated = fmtDateOrEmpty(doc.Updated)
		default:
			payload.Updated = fmtDateOrEmpty(doc.Updated)
		}
		if !metaOnly {
			body := doc.Body
			payload.Body = &body
		}
		return encodeJSONString(payload)

	default:
		return "", fmt.Errorf("不支持的输出格式：%q（支持 md 或 json）", format)
	}
}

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
