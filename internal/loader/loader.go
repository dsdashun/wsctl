package loader

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/dsdashun/wsctl/internal/layer"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/schema"
)

var (
	adrFileRe   = regexp.MustCompile(`^\d{4}-.+\.md$`)
	issueFileRe = regexp.MustCompile(`^ISS-\d{5}\.md$`)
)

func LoadWorkspace(cfg *config.Config, today time.Time, col *diag.Collector) (*model.Workspace, error) {
	ws := &model.Workspace{
		Today:         today,
		ValidProjects: map[string]bool{},
		UpdatedMap:    map[string]time.Time{},
	}

	schemas := schema.NewSet(cfg)

	if cfg.Modules.Team {
		ws.People = loadPeople(cfg, schemas, today, col)
	}
	if cfg.Modules.Portfolio {
		ws.Blocks = loadBlocks(cfg, schemas, today, ws.People, col)
	}
	if cfg.HasLayers() {
		for _, rel := range cfg.Governance.RequiredDocs {
			abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
			if info, err := os.Stat(abs); err != nil || !info.Mode().IsRegular() {
				col.Error("WS-SCHEMA-001", rel, 1, 1, "缺少必备治理页")
			}
		}
		registry := layer.Registry{}
		for _, mount := range cfg.Layers {
			plugin, ok := registry.Lookup(mount.ID)
			if !ok {
				continue
			}
			docs, decisions := plugin.Load(cfg, mount, schemas, col)
			ws.LayerDocs = append(ws.LayerDocs, docs...)
			ws.Decisions = append(ws.Decisions, decisions...)
			for _, doc := range docs {
				if !doc.Updated.IsZero() {
					ws.UpdatedMap[doc.Path] = doc.Updated
				}
			}
		}
	} else {
		ws.GovPages = loadGovernancePages(cfg, schemas, today, col)
	}
	if cfg.Modules.Portfolio {
		ws.DocPages = loadDocPages(cfg, schemas, today, ws.Blocks, ws.People, col)
	}
	if cfg.Modules.Decisions {
		ws.Decisions = append(ws.Decisions, loadDecisions(cfg, schemas, col)...)
	}
	if cfg.Modules.Archive {
		ws.Archive = loadArchive(cfg, schemas, col)
	}
	if cfg.Modules.References {
		ws.References = loadReferences(cfg, schemas, col)
	}
	if cfg.Modules.Diagrams {
		ws.Diagrams = loadDiagrams(cfg, col)
	}
	if cfg.Modules.Portfolio && cfg.Modules.Projects {
		ws.ValidProjects = collectValidProjects(cfg)
	}
	if cfg.Modules.Issues {
		ws.Issues = loadIssues(cfg, schemas, today, ws.People, ws.ValidProjects, col)
	}

	for _, b := range ws.Blocks {
		if b.HasUpdated {
			ws.UpdatedMap[b.Path] = b.Updated
		}
	}
	for _, p := range ws.GovPages {
		if p.HasUpdated {
			ws.UpdatedMap[p.Path] = p.Updated
		}
	}
	for _, p := range ws.DocPages {
		if p.HasUpdated {
			ws.UpdatedMap[p.Path] = p.Updated
		}
	}

	var totalMS, projCount, activeIss int
	for _, b := range ws.Blocks {
		totalMS += len(b.Milestones)
	}
	for _, d := range ws.DocPages {
		if d.Kind == "客户项目" {
			projCount++
		}
	}
	for _, it := range ws.Issues {
		if !model.IssueClosed[it.IssueStatus] {
			activeIss++
		}
	}
	ws.Summary = model.SummaryCounts{
		People:       len(ws.People),
		Blocks:       len(ws.Blocks),
		Milestones:   totalMS,
		Projects:     projCount,
		Decisions:    len(ws.Decisions),
		IssuesActive: activeIss,
		IssuesTotal:  len(ws.Issues),
		Diagrams:     len(ws.Diagrams),
		References:   len(ws.References),
		Archive:      len(ws.Archive),
	}
	if cfg.HasLayers() {
		ws.Summary.Layers = make(map[string]int)
		for _, mount := range cfg.Layers {
			ws.Summary.Layers[mount.ID] = 0
		}
		for _, doc := range ws.LayerDocs {
			ws.Summary.Layers[doc.LayerID]++
			if doc.LayerID == "plans" && doc.Status == "active" {
				ws.Summary.PlansActive++
			}
		}
	}
	return ws, nil
}

func relPath(root, full string) string {
	r, err := filepath.Rel(root, full)
	if err != nil {
		return filepath.ToSlash(full)
	}
	return filepath.ToSlash(r)
}

func readFM(absPath, rel string, col *diag.Collector) (*frontmatter.Document, bool) {
	raw, err := os.ReadFile(absPath)
	if err != nil {
		col.Errorf("WS-FM-002", rel, 1, 1, "读取文件失败：%v", err)
		return nil, false
	}
	doc, hasFM, err := frontmatter.Split(string(raw))
	if err != nil {
		col.Errorf("WS-FM-002", rel, 1, 1, "frontmatter 解析失败：%v", err)
		return nil, false
	}
	if !hasFM {
		col.Error("WS-FM-001", rel, 1, 1, "缺少 YAML frontmatter")
		return nil, false
	}
	if len(doc.ValueNodes) == 0 {
		col.Error("WS-FM-001", rel, 1, 1, "frontmatter 不能为空")
		return nil, false
	}
	return doc, true
}

func parseDocDateValue(doc *frontmatter.Document, key string, allowNull bool) (time.Time, bool, bool) {
	node, exists := doc.Node(key)
	if !exists {
		if allowNull {
			return time.Time{}, true, false
		}
		return time.Time{}, false, false
	}
	dt, isNull, kind := frontmatter.ParseBareDate(node, allowNull)
	if kind != frontmatter.DateOK {
		return time.Time{}, false, false
	}
	return dt, isNull, true
}

func IsADRFile(cfg *config.Config, rel string) bool {
	parts := strings.Split(path.Clean(rel), "/")
	if len(parts) == 2 && parts[0] == "decisions" && adrFileRe.MatchString(parts[1]) {
		return true
	}
	if cfg.Modules.Portfolio && len(parts) == 5 && parts[0] == "portfolio" && cfg.HasBlock(parts[1]) &&
		parts[2] == "design" && parts[3] == "adr" && adrFileRe.MatchString(parts[4]) {
		return true
	}
	return false
}

func IsIssueFile(rel string) bool {
	parts := strings.Split(path.Clean(rel), "/")
	return len(parts) == 2 && parts[0] == "issues" && issueFileRe.MatchString(parts[1])
}

func personIDSet(people []model.Person) map[string]bool {
	m := make(map[string]bool, len(people))
	for _, p := range people {
		m[p.ID] = true
	}
	return m
}

func daysBetween(a, b time.Time) int {
	aUTC := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	bUTC := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(aUTC.Sub(bUTC).Hours() / 24)
}

func formatDate(t time.Time) string {
	return t.Format("2006-01-02")
}

func collectValidProjects(cfg *config.Config) map[string]bool {
	out := map[string]bool{}
	for _, blockID := range cfg.Portfolio.Blocks {
		pdir := filepath.Join(cfg.Root, "portfolio", blockID, "projects")
		entries, err := os.ReadDir(pdir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			readme := filepath.Join(pdir, ent.Name(), "README.md")
			if info, err := os.Stat(readme); err == nil && !info.IsDir() {
				out[ent.Name()] = true
			}
		}
	}
	return out
}
