package validator

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

func GeneratedPaths(cfg *config.Config, blocks []model.Block) map[string]bool {
	paths := map[string]bool{
		"STATUS.md":               true,
		"portfolio/INDEX.md":      true,
		"portfolio/MILESTONES.md": true,
		"team/INDEX.md":           true,
		"team/roster.csv":         true,
		"decisions/INDEX.md":      true,
		"issues/INDEX.md":         true,
		"issues/BY_MEMBER.md":     true,
		"archive/INDEX.md":        true,
	}
	if cfg.HasLayers() {
		paths["INDEX.md"] = true
		if mount, ok := cfg.LayerMount("adr"); ok {
			paths[path.Join(mount.Path, "INDEX.md")] = true
		}
	}
	for _, b := range blocks {
		paths[fmt.Sprintf("portfolio/%s/INDEX.md", b.Block)] = true
	}
	for _, b := range cfg.Portfolio.Blocks {
		paths[fmt.Sprintf("portfolio/%s/INDEX.md", b)] = true
	}
	return paths
}

func CheckAllMarkdownClassified(cfg *config.Config, ws *model.Workspace, col *diag.Collector) ([]string, error) {
	if cfg.HasLayers() {
		return collectLayerMarkdown(cfg, col)
	}
	classified := map[string]bool{}
	for _, b := range ws.Blocks {
		classified[b.Path] = true
	}
	for _, p := range ws.GovPages {
		classified[p.Path] = true
	}
	for _, p := range ws.DocPages {
		classified[p.Path] = true
	}
	for _, d := range ws.Decisions {
		classified[d.Path] = true
	}
	for _, a := range ws.Archive {
		classified[a.Path] = true
	}
	for _, r := range ws.References {
		classified[r.Path] = true
	}
	for _, it := range ws.Issues {
		classified[it.Path] = true
	}

	gen := GeneratedPaths(cfg, ws.Blocks)
	var allMD []string

	err := filepath.WalkDir(cfg.Root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.ToLower(filepath.Ext(d.Name())) != ".md" {
			return nil
		}
		rel, err := filepath.Rel(cfg.Root, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if gen[relSlash] {
			return nil
		}
		allMD = append(allMD, relSlash)
		if !classified[relSlash] && !cfg.IsNoFrontmatter(relSlash) {
			col.Error("WS-SCHEMA-004", relSlash, 1, 1, "未纳入 Schema 分类体系的 Markdown 文件")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(allMD)
	return allMD, nil
}
