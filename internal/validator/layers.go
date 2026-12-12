package validator

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/layer"
	"github.com/dsdashun/wsctl/internal/model"
)

func layerID(cfg *config.Config, rel string) string {
	for _, mount := range cfg.Layers {
		if strings.HasPrefix(rel, mount.Path+"/") {
			return mount.ID
		}
	}
	return ""
}

func layerRole(cfg *config.Config, rel string) model.LayerRole {
	if plugin, ok := (layer.Registry{}).Lookup(layerID(cfg, rel)); ok {
		return plugin.Role()
	}
	return ""
}

func inside(root, abs string) (string, bool) {
	rel, err := filepath.Rel(root, abs)
	return filepath.ToSlash(rel), err == nil && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func collectLayerMarkdown(cfg *config.Config, col *diag.Collector) ([]string, error) {
	root, err := filepath.EvalSymlinks(cfg.Root)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var files []string
	add := func(rel string) bool {
		abs, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return false
		}
		if _, ok := inside(root, abs); !ok || seen[abs] {
			return false
		}
		info, err := os.Stat(abs)
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
		seen[abs] = true
		files = append(files, rel)
		return true
	}
	walk := func(dir string, visit func(string)) error {
		abs := filepath.Join(root, filepath.FromSlash(dir))
		if _, err := os.Lstat(abs); os.IsNotExist(err) {
			return nil
		}
		return filepath.WalkDir(abs, func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if file != abs && strings.HasPrefix(entry.Name(), ".") {
					return fs.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
				if rel, ok := inside(root, file); ok {
					visit(rel)
				}
			}
			return nil
		})
	}
	for _, mount := range cfg.Layers {
		if err := walk(mount.Path, func(rel string) { add(rel) }); err != nil {
			return nil, err
		}
	}
	for _, docs := range [][]string{cfg.Governance.RequiredDocs, cfg.Governance.ExtraDocs} {
		for _, rel := range docs {
			if strings.EqualFold(path.Ext(rel), ".md") {
				add(rel)
			}
		}
	}
	for _, module := range []struct {
		enabled bool
		dir     string
	}{{cfg.Modules.Issues, "issues"}, {cfg.Modules.Decisions, "decisions"}, {cfg.Modules.Archive, "archive"}, {cfg.Modules.Diagrams, "design/diagrams"}} {
		if module.enabled {
			if err := walk(module.dir, func(rel string) { add(rel) }); err != nil {
				return nil, err
			}
		}
	}
	if dir := cfg.DocsRoot(); dir != "" {
		if err := walk(dir, func(rel string) {
			if add(rel) && layerID(cfg, rel) == "" && !cfg.IsNoFrontmatter(rel) {
				col.Error("WS-SCHEMA-004", rel, 1, 1, "未归属于任何受控文档层")
			}
		}); err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func CheckBasedOnDAGAndDrift(cfg *config.Config, ws *model.Workspace, col *diag.Collector) {
	root, err := filepath.EvalSymlinks(cfg.Root)
	if err != nil {
		return
	}
	docs := make(map[string]model.LayerDoc)
	for _, doc := range ws.LayerDocs {
		docs[doc.Path] = doc
	}
	states := make(map[string]uint8)
	var stack []string
	ws.Drifts = nil
	var visit func(model.LayerDoc)
	visit = func(doc model.LayerDoc) {
		states[doc.Path] = 1
		stack = append(stack, doc.Path)
		for _, ref := range doc.BasedOn {
			target := path.Clean(ref.Path)
			abs, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(target)))
			canonical, contained := inside(root, abs)
			info, statErr := os.Stat(abs)
			if path.IsAbs(target) || err != nil || !contained || statErr != nil || !info.Mode().IsRegular() {
				col.Errorf("WS-LINK-004", doc.Path, ref.Line, ref.Col, "based_on 目标必须是仓内已有文件：%s", ref.Path)
				continue
			}
			if doc.Role != model.LayerHistorical && (layerRole(cfg, target) == model.LayerHistorical || layerRole(cfg, canonical) == model.LayerHistorical) && path.Base(target) != "README.md" {
				col.Errorf("WS-LINK-004", doc.Path, ref.Line, ref.Col, "based_on 不得指向归档内容：%s", ref.Path)
				continue
			}
			updated := ws.UpdatedMap[canonical]
			if doc.LayerID == "plans" && doc.Status == "active" && !doc.Updated.IsZero() && updated.After(doc.Updated) {
				ws.Drifts = append(ws.Drifts, model.DriftNotice{Plan: doc.Path, Upstream: canonical, Updated: updated})
				col.Warnf("WS-DRIFT-001", doc.Path, ref.Line, ref.Col, "上游 %s 更新于 %s，晚于计划更新时间", canonical, updated.Format("2006-01-02"))
			}
			switch states[canonical] {
			case 0:
				if next, ok := docs[canonical]; ok {
					visit(next)
				}
			case 1:
				for i, node := range stack {
					if node == canonical {
						col.Errorf("WS-LINK-004", doc.Path, ref.Line, ref.Col, "based_on 循环依赖：%s → %s", strings.Join(stack[i:], " → "), canonical)
						break
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		states[doc.Path] = 2
	}
	for _, doc := range ws.LayerDocs {
		if states[doc.Path] == 0 {
			visit(doc)
		}
	}
}
