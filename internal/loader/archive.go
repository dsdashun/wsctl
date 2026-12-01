package loader

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

func loadArchive(cfg *config.Config, col *diag.Collector) []model.ArchivePage {
	folder := filepath.Join(cfg.Root, "archive")
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return nil
	}
	var paths []string
	_ = filepath.WalkDir(folder, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			paths = append(paths, p)
		}
		return nil
	})
	sort.Strings(paths)

	var items []model.ArchivePage
	for _, abs := range paths {
		base := filepath.Base(abs)
		if base == "README.md" || base == "INDEX.md" || strings.HasPrefix(base, "_") {
			continue
		}
		rel := relPath(cfg.Root, abs)
		doc, ok := readFM(abs, rel, col)
		if !ok {
			continue
		}
		if doc.Has("status") {
			ln, cn := doc.FieldPos("status")
			col.Error("WS-SCHEMA-002", rel, ln, cn, "归档页请使用 doc_status 替代 status")
		}
		ds, _ := doc.String("doc_status")
		if _, ok := model.ArchiveStatusLabels[ds]; !ok {
			ln, cn := doc.FieldPos("doc_status")
			col.Errorf("WS-ARCHIVE-001", rel, ln, cn, "归档页 doc_status 应为 superseded 或 archived，实际为 %q", ds)
		}
		title := checkRequiredString(doc, "title", rel, col)
		reason := checkRequiredString(doc, "reason", rel, col)
		archivedOn, _, archivedOK := checkDocDate(doc, "archived_on", rel, false, true, col)

		target, _ := doc.String("superseded_by")
		if ds == "superseded" {
			if target == "" {
				col.Error("WS-ARCHIVE-002", rel, 1, 1, "doc_status 为 superseded 时必须写 superseded_by")
			} else {
				resolved := filepath.Clean(filepath.Join(filepath.Dir(abs), filepath.FromSlash(target)))
				if _, err := os.Stat(resolved); err != nil {
					ln, cn := doc.FieldPos("superseded_by")
					col.Errorf("WS-ARCHIVE-002", rel, ln, cn, "superseded_by 指向的文件不存在：%s", target)
				} else if strings.HasPrefix(relPath(cfg.Root, resolved), "archive/") {
					ln, cn := doc.FieldPos("superseded_by")
					col.Errorf("WS-ARCHIVE-002", rel, ln, cn, "superseded_by 必须指向活动页，不能指向归档页：%s", target)
				}
			}
		} else if target != "" {
			resolved := filepath.Clean(filepath.Join(filepath.Dir(abs), filepath.FromSlash(target)))
			if _, err := os.Stat(resolved); err != nil {
				ln, cn := doc.FieldPos("superseded_by")
				col.Errorf("WS-ARCHIVE-002", rel, ln, cn, "superseded_by 指向的文件不存在：%s", target)
			}
		}

		firstLine := ""
		firstLineNo := doc.BodyStartLine
		for idx, ln := range strings.Split(doc.Body, "\n") {
			trimmed := strings.TrimSpace(ln)
			if trimmed != "" {
				firstLine = trimmed
				firstLineNo = doc.BodyStartLine + idx
				break
			}
		}
		if !strings.HasPrefix(firstLine, cfg.Rules.TombstonePrefix) {
			col.Errorf("WS-ARCHIVE-003", rel, firstLineNo, 1, "归档页正文首行必须放墓碑引用块（以 %q 开头）", cfg.Rules.TombstonePrefix)
		}

		items = append(items, model.ArchivePage{
			Path:         rel,
			Dir:          filepath.Dir(abs),
			Title:        title,
			DocStatus:    ds,
			ArchivedOn:   archivedOn,
			HasArchived:  archivedOK,
			Reason:       reason,
			SupersededBy: target,
		})
	}
	return items
}
