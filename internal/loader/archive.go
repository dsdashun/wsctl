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
	"github.com/dsdashun/wsctl/internal/schema"
)

func loadArchive(cfg *config.Config, schemas *schema.Set, col *diag.Collector) []model.ArchivePage {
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
		schemas.Validate("archive", doc, rel, col)

		ds, _ := doc.String("doc_status")
		title, _ := doc.String("title")
		reason, _ := doc.String("reason")
		archivedOn, _, archivedOK := parseDocDateValue(doc, "archived_on", false)

		target, _ := doc.String("superseded_by")
		if target != "" {
			resolved := filepath.Clean(filepath.Join(filepath.Dir(abs), filepath.FromSlash(target)))
			if _, err := os.Stat(resolved); err != nil {
				ln, cn := doc.FieldPos("superseded_by")
				col.Errorf("WS-ARCHIVE-002", rel, ln, cn, "superseded_by 指向的文件不存在：%s", target)
			} else if ds == "superseded" && strings.HasPrefix(relPath(cfg.Root, resolved), "archive/") {
				ln, cn := doc.FieldPos("superseded_by")
				col.Errorf("WS-ARCHIVE-002", rel, ln, cn, "superseded_by 必须指向活动页，不能指向归档页：%s", target)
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
