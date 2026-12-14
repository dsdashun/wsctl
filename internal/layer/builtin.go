package layer

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/schema"
	"gopkg.in/yaml.v3"
)

type builtin struct {
	mount           config.LayerMount
	role            model.LayerRole
	schema, docType string
}

var standardOrder = []string{"specs", "adr", "runbooks", "plans", "archive"}

func (r Registry) All() []Layer {
	out := make([]Layer, 0, len(standardOrder))
	for _, id := range standardOrder {
		if l, ok := r.Lookup(id); ok {
			out = append(out, l)
		}
	}
	return out
}

func (Registry) Lookup(id string) (Layer, bool) {
	mount, ok := config.StandardLayer(id)
	if !ok {
		return nil, false
	}
	p := builtin{mount: mount, role: model.LayerActive, schema: "repo-doc"}
	switch id {
	case "specs":
		p.docType = "spec"
	case "runbooks":
		p.docType = "runbook"
	case "adr":
		p.role, p.schema, p.docType = model.LayerRecord, "repo-adr", "adr"
	case "plans":
		p.role, p.schema, p.docType = model.LayerRecord, "repo-plan", "plan"
	case "archive":
		p.role, p.schema, p.docType = model.LayerHistorical, "repo-archive", "archive"
	}
	return p, true
}

func (p builtin) ID() string            { return p.mount.ID }
func (p builtin) DefaultPath() string   { return p.mount.Path }
func (p builtin) DefaultTitle() string  { return p.mount.Title }
func (p builtin) Role() model.LayerRole { return p.role }
func (p builtin) SchemaID() string      { return p.schema }

func (p builtin) CommandSpec() CommandSpec {
	var spec CommandSpec
	switch p.ID() {
	case "specs":
		spec = CommandSpec{
			Use:             "specs",
			Short:           "浏览、筛选规范文档或检视单篇元数据与依赖",
			AllowedStatuses: []string{"active", "draft", "archived"},
			DefaultStatuses: []string{"active", "draft"},
		}
	case "adr":
		spec = CommandSpec{
			Use:             "adr",
			Short:           "浏览 ADR 总索引与取代关系或按编号检视单篇 ADR",
			AllowedStatuses: []string{"proposed", "accepted", "superseded", "rejected"},
			DefaultStatuses: []string{"proposed", "accepted", "superseded", "rejected"},
			HasIDPrefix:     true,
		}
	case "runbooks":
		spec = CommandSpec{
			Use:             "runbooks",
			Short:           "浏览、筛选运行手册或检视单篇元数据与依赖",
			AllowedStatuses: []string{"active", "draft", "archived"},
			DefaultStatuses: []string{"active", "draft"},
		}
	case "plans":
		spec = CommandSpec{
			Use:             "plans",
			Short:           "列出施工计划与契约漂移或检视单篇计划",
			AllowedStatuses: []string{"proposed", "active", "completed", "superseded", "dropped"},
			DefaultStatuses: []string{"active", "proposed"},
			HasDatePrefix:   true,
		}
	case "archive":
		spec = CommandSpec{
			Use:             "archive",
			Short:           "浏览、筛选或检视归档历史文档",
			AllowedStatuses: []string{"archived"},
			DefaultStatuses: []string{"archived"},
		}
	}
	spec.AllowedStatuses = slices.Clone(spec.AllowedStatuses)
	spec.DefaultStatuses = slices.Clone(spec.DefaultStatuses)
	return spec
}

func (p builtin) Load(cfg *config.Config, mount config.LayerMount, schemas *schema.Set, col *diag.Collector) ([]model.LayerDoc, []model.Decision) {
	var docs []model.LayerDoc
	var decisions []model.Decision
	positions := make(map[string]*frontmatter.Document)
	root, err := os.OpenRoot(cfg.Root)
	if err != nil {
		col.Errorf("WS-FM-002", mount.Path, 1, 1, "无法打开仓库：%v", err)
		return nil, nil
	}
	defer root.Close()
	if _, err := root.Lstat(filepath.FromSlash(mount.Path)); os.IsNotExist(err) {
		return nil, nil
	}
	flat := p.role == model.LayerRecord
	namePattern := regexp.MustCompile(`^([0-9]{4})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	nameCode := "WS-ADR-001"
	if p.docType == "plan" {
		namePattern = regexp.MustCompile(`^([0-9]{8})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
		nameCode = "WS-PLAN-001"
	}
	err = fs.WalkDir(root.FS(), mount.Path, func(rel string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if rel != mount.Path && strings.HasPrefix(entry.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") || entry.Name() == "README.md" {
			return nil
		}
		var number string
		if flat {
			parts := namePattern.FindStringSubmatch(entry.Name())
			if parts == nil || path.Dir(rel) != mount.Path {
				col.Error(nameCode, rel, 1, 1, "文件名不符合 "+p.docType+" Layer 命名规范")
				return nil
			}
			number = parts[1]
			if p.docType == "plan" {
				if _, err := time.Parse("20060102", number); err != nil {
					col.Error(nameCode, rel, 1, 1, "文件名前缀必须为有效日期")
					return nil
				}
			}
		}
		raw, err := root.ReadFile(filepath.FromSlash(rel))
		if err != nil {
			return err
		}
		fm, found, err := frontmatter.Split(string(raw))
		if err != nil {
			col.Errorf("WS-FM-002", rel, 1, 1, "无法解析 frontmatter：%v", err)
			return nil
		}
		if !found {
			if !cfg.IsNoFrontmatter(rel) {
				col.Error("WS-FM-001", rel, 1, 1, "缺少 frontmatter")
			}
			return nil
		}
		schemas.Validate(p.schema, fm, rel, col)
		docType, _ := fm.String("doc_type")
		// The shared repo-doc schema accepts either type. The mount selects one.
		if p.schema == "repo-doc" && (docType == "spec" || docType == "runbook") && docType != p.docType {
			line, column := fm.FieldPos("doc_type")
			col.Errorf("WS-SCHEMA-003", rel, line, column, "doc_type 应为 %s", p.docType)
		}
		doc := model.LayerDoc{Path: rel, LayerID: p.ID(), Role: p.role, Body: fm.Body}
		doc.Title, _ = fm.String("title")
		doc.Summary, _ = fm.String("summary")
		doc.Updated = fieldDate(fm, "updated")
		doc.Status, _ = fm.String("status")
		if doc.Status == "" {
			doc.Status = "active"
		}
		doc.BasedOn = references(fm, "based_on")
		switch p.docType {
		case "plan":
			doc.Created = fieldDate(fm, "created")
			doc.Status, _ = fm.String("plan_status")
			if !doc.Updated.IsZero() && !doc.Created.IsZero() && doc.Updated.Before(doc.Created) {
				line, column := fm.FieldPos("updated")
				col.Error("WS-DATE-004", rel, line, column, "updated 不能早于 created")
			}
		case "adr":
			doc.Updated = fieldDate(fm, "date")
			doc.Status, _ = fm.String("decision_status")
			id, _ := fm.String("id")
			node, _ := fm.Node("id")
			if node != nil && node.Kind == yaml.ScalarNode && node.Tag == "!!str" &&
				(id != number || node.Style != yaml.SingleQuotedStyle && node.Style != yaml.DoubleQuotedStyle) {
				line, column := fm.FieldPos("id")
				col.Errorf("WS-ADR-001", rel, line, column, "id 必须是与文件名前缀一致的带引号字符串 %q", number)
			}
			var old []string
			for _, ref := range references(fm, "supersedes") {
				old = append(old, ref.Path)
			}
			next, _ := fm.String("superseded_by")
			doc.ID = id
			doc.Supersedes = old
			doc.SupersededBy = next
			decisions = append(decisions, model.Decision{ID: id, Title: doc.Title, Summary: doc.Summary, DecisionStatus: doc.Status, Date: doc.Updated, HasDate: !doc.Updated.IsZero(), Supersedes: old, SupersededBy: next, Path: rel, AbsPath: filepath.Join(cfg.Root, filepath.FromSlash(rel))})
			positions[rel] = fm
		}
		docs = append(docs, doc)
		return nil
	})
	if err != nil {
		col.Errorf("WS-SCHEMA-001", mount.Path, 1, 1, "无法读取 Layer：%v", err)
	}
	checkSupersession(decisions, positions, col)
	return docs, decisions
}

func fieldDate(fm *frontmatter.Document, key string) time.Time {
	node, _ := fm.Node(key)
	value, _, _ := frontmatter.ParseBareDate(node, false)
	return value
}

func references(fm *frontmatter.Document, key string) []model.DocumentRef {
	node, ok := fm.Node(key)
	if !ok || node == nil || node.Kind != yaml.SequenceNode {
		return nil
	}
	var refs []model.DocumentRef
	for _, item := range node.Content {
		if item != nil && item.Kind == yaml.ScalarNode && item.Tag == "!!str" && strings.TrimSpace(item.Value) != "" {
			refs = append(refs, model.DocumentRef{Path: item.Value, Line: item.Line, Col: item.Column})
		}
	}
	return refs
}

func checkSupersession(decisions []model.Decision, positions map[string]*frontmatter.Document, col *diag.Collector) {
	byPath := make(map[string]model.Decision)
	for _, decision := range decisions {
		byPath[decision.Path] = decision
	}
	resolve := func(file, ref string) string {
		return path.Join(path.Dir(file), ref)
	}
	for _, current := range decisions {
		fm := positions[current.Path]
		next := byPath[resolve(current.Path, current.SupersededBy)]
		linked := false
		for _, ref := range next.Supersedes {
			if resolve(next.Path, ref) == current.Path {
				linked = true
				break
			}
		}
		if (current.DecisionStatus == "superseded" && !linked) || (current.DecisionStatus != "superseded" && current.SupersededBy != "") {
			line, column := fm.FieldPos("superseded_by")
			col.Error("WS-ADR-004", current.Path, line, column, "superseded_by 与决策状态或双向取代链不一致")
		}
		for _, ref := range references(fm, "supersedes") {
			old := byPath[resolve(current.Path, ref.Path)]
			if old.DecisionStatus != "superseded" || resolve(old.Path, old.SupersededBy) != current.Path {
				col.Errorf("WS-ADR-004", current.Path, ref.Line, ref.Col, "supersedes 的双向取代链断裂：%s", ref.Path)
			}
		}
	}
}

func (p builtin) RenderIndexSection(docs []model.LayerDoc, drifts []model.DriftNotice) string {
	if len(docs) == 0 {
		return ""
	}
	var out strings.Builder
	if p.docType == "adr" {
		out.WriteString("| 编号 | 文档 | 状态 | 日期 | 摘要 |\n|---|---|---|---|---|\n")
	} else {
		out.WriteString("| 文档 | 状态 | 日期 | 摘要 |\n|---|---|---|---|\n")
	}
	for _, doc := range docs {
		status := doc.Status
		for _, drift := range drifts {
			if drift.Plan == doc.Path {
				status += "（契约漂移）"
				break
			}
		}
		if p.docType == "adr" {
			id, _, _ := strings.Cut(path.Base(doc.Path), "-")
			fmt.Fprintf(&out, "| %s ", id)
		}
		fmt.Fprintf(&out, "| [%s](%s) | %s | %s | %s |\n", doc.Title, doc.Path, status, doc.Updated.Format(time.DateOnly), strings.ReplaceAll(doc.Summary, "|", `\|`))
	}
	return out.String()
}
