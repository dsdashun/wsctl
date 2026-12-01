package loader

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var refDatePrefixRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-.+\.md$`)

func loadReferences(cfg *config.Config, col *diag.Collector) []model.Reference {
	folder := filepath.Join(cfg.Root, "references")
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return nil
	}
	validScopes := cfg.ValidScopes()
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
		paths = append(paths, p)
		return nil
	})
	sort.Strings(paths)

	var items []model.Reference
	for _, abs := range paths {
		rel := relPath(cfg.Root, abs)
		if strings.ToLower(filepath.Ext(abs)) != ".md" {
			col.Error("WS-REF-001", rel, 1, 1, "references/ 仅允许存放纯 Markdown (.md) 原文快照，禁止存放二进制或其他格式")
			continue
		}
		if rel == "references/README.md" {
			continue
		}
		parts := strings.Split(rel, "/")
		if len(parts) != 3 || !validScopes[parts[1]] {
			col.Errorf("WS-REF-002", rel, 1, 1, "参考原文须放在 references/<scope>/YYYY-MM-DD-<slug>.md（scope 为 %s 或方向 ID）", cfg.Workspace.RootScope)
			continue
		}
		expectedScope := parts[1]
		mPrefix := refDatePrefixRe.FindStringSubmatch(parts[2])
		if mPrefix == nil {
			col.Error("WS-REF-003", rel, 1, 1, "参考原文文件名须以日期前缀 YYYY-MM-DD- 开头")
		}
		doc, ok := readFM(abs, rel, col)
		if !ok {
			continue
		}
		if doc.Has("next_review") || doc.Has("review_by") {
			col.Error("WS-REF-004", rel, 1, 1, "参考原文为冻结只读快照，不设 next_review")
		}
		if doc.Has("status") {
			ln, cn := doc.FieldPos("status")
			col.Error("WS-SCHEMA-002", rel, ln, cn, "参考原文不使用 status 字段")
		}
		title := checkRequiredString(doc, "title", rel, col)
		summary := checkRequiredString(doc, "summary", rel, col)
		origin := checkRequiredString(doc, "source_origin", rel, col)

		st, _ := doc.String("source_type")
		if !config.HasIDLabel(cfg.Enums.SourceTypes, st) {
			ln, cn := doc.FieldPos("source_type")
			col.Errorf("WS-SCHEMA-003", rel, ln, cn, "source_type 不在枚举内：%q", st)
		}
		sDate, _, sOK := checkDocDate(doc, "source_date", rel, false, true, col)
		cDate, _, cOK := checkDocDate(doc, "captured_on", rel, false, true, col)
		if sOK && mPrefix != nil && mPrefix[1] != formatDate(sDate) {
			ln, cn := doc.FieldPos("source_date")
			col.Errorf("WS-REF-003", rel, ln, cn, "文件名日期前缀 %s 与 source_date (%s) 不一致", mPrefix[1], formatDate(sDate))
		}
		scope, _ := doc.String("scope")
		if scope != expectedScope {
			ln, cn := doc.FieldPos("scope")
			col.Errorf("WS-REF-002", rel, ln, cn, "scope 应为 %q，实际为 %q", expectedScope, scope)
		}

		if fi, err := os.Stat(abs); err == nil {
			maxBytes := int64(cfg.Rules.RefMaxKB) * 1024
			if fi.Size() > maxBytes {
				col.Warnf("WS-REF-005", rel, 1, 1, "参考原文体积 %d KB 超过 %d KB，确认未误塞巨型转储", fi.Size()/1024, cfg.Rules.RefMaxKB)
			}
		}
		proj, _ := doc.String("project")
		items = append(items, model.Reference{
			Path:         rel,
			Scope:        expectedScope,
			Title:        title,
			Summary:      summary,
			SourceType:   st,
			SourceDate:   sDate,
			HasSource:    sOK,
			SourceOrigin: origin,
			CapturedOn:   cDate,
			HasCaptured:  cOK,
			Project:      proj,
		})
	}
	return items
}
