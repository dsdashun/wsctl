package validator

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var mdLinkRe = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)

func CheckLinks(cfg *config.Config, ws *model.Workspace, allMD []string, col *diag.Collector) {
	if cfg.HasLayers() {
		checkLayerLinks(cfg, allMD, col)
		return
	}
	archivePaths := map[string]bool{}
	for _, a := range ws.Archive {
		archivePaths[a.Path] = true
	}

	for _, rel := range allMD {
		abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		isArchivedPage := strings.HasPrefix(rel, "archive/")
		lines := stripFencedCodeLines(string(raw))
		pageDir := filepath.Dir(abs)

		for idx, ln := range lines {
			lineNo := idx + 1
			matches := mdLinkRe.FindAllStringSubmatchIndex(ln, -1)
			for _, m := range matches {
				rawTarget := ln[m[2]:m[3]]
				target := strings.TrimSpace(strings.SplitN(rawTarget, "#", 2)[0])
				if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				colNo := m[2] + 1
				resolved := filepath.Clean(filepath.Join(pageDir, filepath.FromSlash(target)))
				relToRoot, err := filepath.Rel(cfg.Root, resolved)
				if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
					col.Errorf("WS-LINK-002", rel, lineNo, colNo, "链接跳出仓库边界 %s", target)
					continue
				}
				if _, err := os.Stat(resolved); err != nil {
					col.Errorf("WS-LINK-001", rel, lineNo, colNo, "断链 %s", target)
					continue
				}
				resolvedRel := filepath.ToSlash(relToRoot)
				if !isArchivedPage {
					if archivePaths[resolvedRel] {
						col.Errorf("WS-LINK-003", rel, lineNo, colNo, "指向已归档页面 %s，应改链到 superseded_by 或移除", target)
					} else if strings.HasPrefix(resolvedRel, "archive/") && resolvedRel != "archive/INDEX.md" && resolvedRel != "archive/README.md" {
						col.Errorf("WS-LINK-003", rel, lineNo, colNo, "活动页面不得链接归档页 %s", target)
					}
				}
			}
		}
	}
}

func maskInlineCode(line string, spans *regexp.Regexp) string {
	return spans.ReplaceAllStringFunc(line, func(span string) string { return strings.Repeat(" ", len(span)) })
}

func linkTarget(raw string) string {
	target := strings.TrimSpace(raw)
	if strings.HasPrefix(target, "<") {
		if i := strings.Index(target, ">"); i >= 0 {
			target = target[1:i]
		}
	} else if i := strings.IndexAny(target, " \t"); i >= 0 {
		target = target[:i]
	}
	target = strings.SplitN(target, "#", 2)[0]
	if decoded, err := url.PathUnescape(target); err == nil {
		target = decoded
	}
	if urlValue, err := url.Parse(target); err == nil && (urlValue.Scheme != "" || urlValue.Host != "") {
		return ""
	}
	return target
}

func checkLayerLinks(cfg *config.Config, files []string, col *diag.Collector) {
	root, err := filepath.EvalSymlinks(cfg.Root)
	if err != nil {
		return
	}
	spans := regexp.MustCompile("`+[^`]*`+")
	layerLinkRe := regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		sourceRole := layerRole(cfg, rel)
		for i, line := range stripFencedCodeLines(string(raw)) {
			line = maskInlineCode(line, spans)
			for _, match := range layerLinkRe.FindAllStringSubmatchIndex(line, -1) {
				target := linkTarget(line[match[2]:match[3]])
				if target == "" {
					continue
				}
				column := match[2] + 1
				candidate := path.Join(path.Dir(rel), target)
				if path.IsAbs(target) || candidate == ".." || strings.HasPrefix(candidate, "../") {
					col.Errorf("WS-LINK-002", rel, i+1, column, "链接跳出仓库边界 %s", target)
					continue
				}
				abs, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(candidate)))
				if err != nil {
					col.Errorf("WS-LINK-001", rel, i+1, column, "断链 %s", target)
					continue
				}
				canonical, ok := inside(root, abs)
				if !ok {
					col.Errorf("WS-LINK-002", rel, i+1, column, "链接跳出仓库边界 %s", target)
					continue
				}
				if sourceRole == model.LayerActive && (layerRole(cfg, canonical) == model.LayerHistorical || layerRole(cfg, candidate) == model.LayerHistorical) {
					info, err := os.Stat(abs)
					if err == nil && !info.IsDir() && path.Base(canonical) != "README.md" {
						col.Errorf("WS-LINK-003", rel, i+1, column, "活动文档不得链接归档页 %s", target)
					}
				}
			}
		}
	}
}
