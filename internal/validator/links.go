package validator

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var mdLinkRe = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)

func CheckLinks(cfg *config.Config, ws *model.Workspace, allMD []string, col *diag.Collector) {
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
