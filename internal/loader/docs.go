package loader

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

func loadGovernancePages(cfg *config.Config, today time.Time, col *diag.Collector) []model.DocPage {
	var candidates []string
	seen := map[string]bool{}
	addCandidate := func(rel string) {
		norm := filepath.ToSlash(filepath.Clean(rel))
		if !seen[norm] {
			seen[norm] = true
			candidates = append(candidates, norm)
		}
	}

	requiredSet := map[string]bool{}
	for _, r := range cfg.Governance.RequiredDocs {
		norm := filepath.ToSlash(filepath.Clean(r))
		requiredSet[norm] = true
		addCandidate(norm)
	}
	for _, dir := range cfg.Governance.ScanDirs {
		absDir := filepath.Join(cfg.Root, filepath.FromSlash(dir))
		info, err := os.Stat(absDir)
		if err != nil || !info.IsDir() {
			continue
		}
		var found []string
		_ = filepath.WalkDir(absDir, func(p string, d fs.DirEntry, walkErr error) error {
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
				rel := relPath(cfg.Root, p)
				if !cfg.IsNoFrontmatter(rel) {
					found = append(found, rel)
				}
			}
			return nil
		})
		sort.Strings(found)
		for _, f := range found {
			addCandidate(f)
		}
	}

	var pages []model.DocPage
	for _, rel := range candidates {
		abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
		if _, err := os.Stat(abs); err != nil {
			if requiredSet[rel] {
				col.Errorf("WS-SCHEMA-001", rel, 1, 1, "%s 文件不存在", rel)
			}
			continue
		}
		doc, ok := readFM(abs, rel, col)
		if !ok {
			continue
		}
		if doc.Has("review_by") {
			ln, cn := doc.FieldPos("review_by")
			col.Error("WS-SCHEMA-002", rel, ln, cn, "请使用 next_review 替代已更名的 review_by")
		}
		for _, k := range []string{"title", "summary", "updated", "next_review", "change_note"} {
			if val, ok := doc.String(k); !ok || strings.TrimSpace(val) == "" {
				ln, cn := doc.FieldPos(k)
				col.Errorf("WS-SCHEMA-001", rel, ln, cn, "缺少字段 %s", k)
			}
		}
		ds := checkActiveDocStatus(doc, rel, col)
		updated, _, updatedOK := checkDocDate(doc, "updated", rel, false, true, col)
		review, _, reviewOK := checkDocDate(doc, "next_review", rel, false, true, col)
		if updatedOK && reviewOK && review.Before(updated) {
			ln, cn := doc.FieldPos("next_review")
			col.Error("WS-DATE-004", rel, ln, cn, "next_review 早于 updated")
		}
		if reviewOK && review.Before(today) {
			ln, cn := doc.FieldPos("next_review")
			col.Warnf("WS-LIMIT-002", rel, ln, cn, "已过复核期 %s", formatDate(review))
		}
		title, _ := doc.String("title")
		summary, _ := doc.String("summary")
		changeNote, _ := doc.String("change_note")
		name := title
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		}
		pages = append(pages, model.DocPage{
			Path:          rel,
			Title:         title,
			Summary:       summary,
			DocStatus:     ds,
			Updated:       updated,
			HasUpdated:    updatedOK,
			NextReview:    review,
			HasNextReview: reviewOK,
			ChangeNote:    changeNote,
			Name:          name,
			Body:          doc.Body,
		})
	}
	return pages
}

func loadDocPages(cfg *config.Config, today time.Time, blocks []model.Block, people []model.Person, col *diag.Collector) []model.DocPage {
	portfolioDir := filepath.Join(cfg.Root, "portfolio")
	if info, err := os.Stat(portfolioDir); err != nil || !info.IsDir() {
		return nil
	}
	blockNames := map[string]string{}
	for _, b := range blocks {
		blockNames[b.Block] = b.Name
	}
	personIDs := personIDSet(people)

	var mdPaths []string
	_ = filepath.WalkDir(portfolioDir, func(p string, d fs.DirEntry, walkErr error) error {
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
			mdPaths = append(mdPaths, p)
		}
		return nil
	})
	sort.Strings(mdPaths)

	var pages []model.DocPage
	for _, abs := range mdPaths {
		rel := relPath(cfg.Root, abs)
		base := filepath.Base(abs)
		if base == "INDEX.md" || cfg.IsNoFrontmatter(rel) || IsADRFile(cfg, rel) {
			continue
		}
		subRel := relPath(portfolioDir, abs)
		parts := strings.Split(subRel, "/")
		if len(parts) < 2 {
			continue
		}
		blockID := parts[0]
		if !cfg.HasBlock(blockID) {
			col.Errorf("WS-SCHEMA-006", rel, 1, 1, "方向目录不在 portfolio.blocks 内：%s", blockID)
			continue
		}
		if len(parts) == 2 && base == "status.md" {
			continue
		}

		doc, ok := readFM(abs, rel, col)
		if !ok {
			continue
		}
		if doc.Has("review_by") {
			ln, cn := doc.FieldPos("review_by")
			col.Error("WS-SCHEMA-002", rel, ln, cn, "请使用 next_review 替代已更名的 review_by")
		}
		for _, k := range []string{"title", "updated", "next_review", "change_note"} {
			if val, ok := doc.String(k); !ok || strings.TrimSpace(val) == "" {
				ln, cn := doc.FieldPos(k)
				col.Errorf("WS-SCHEMA-001", rel, ln, cn, "缺少字段 %s", k)
			}
		}
		isProjectReadme := len(parts) == 4 && parts[1] == "projects" && base == "README.md"
		if !isProjectReadme {
			if sum, ok := doc.String("summary"); !ok || strings.TrimSpace(sum) == "" {
				ln, cn := doc.FieldPos("summary")
				col.Error("WS-SCHEMA-001", rel, ln, cn, "缺少字段 summary（一句话说明本页用途，供 wsctl index 展示）")
			}
		}

		ds := checkActiveDocStatus(doc, rel, col)
		updated, _, updatedOK := checkDocDate(doc, "updated", rel, false, true, col)
		review, _, reviewOK := checkDocDate(doc, "next_review", rel, false, true, col)
		if updatedOK && reviewOK && review.Before(updated) {
			ln, cn := doc.FieldPos("next_review")
			col.Error("WS-DATE-004", rel, ln, cn, "next_review 早于 updated")
		}
		if reviewOK && review.Before(today) {
			ln, cn := doc.FieldPos("next_review")
			col.Warnf("WS-LIMIT-002", rel, ln, cn, "已过复核期 %s", formatDate(review))
		}

		kind := "其他"
		switch {
		case len(parts) == 2:
			kind = "综述"
		case parts[1] == "product":
			kind = "产品"
		case parts[1] == "design":
			kind = "研发结论"
		case parts[1] == "projects":
			if len(parts) == 4 && base == "README.md" {
				kind = "客户项目"
			} else if len(parts) == 4 && base == "updates.md" {
				kind = "项目跟进"
			} else {
				kind = "项目文档"
			}
		}

		title, _ := doc.String("title")
		summary, _ := doc.String("summary")
		changeNote, _ := doc.String("change_note")
		bName := blockNames[blockID]
		if bName == "" {
			bName = blockID
		}
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		displayTitle := title
		if displayTitle == "" {
			displayTitle = stem
		}

		page := model.DocPage{
			Path:          rel,
			Rel:           strings.Join(parts[1:], "/"),
			Block:         blockID,
			Kind:          kind,
			Title:         title,
			Summary:       summary,
			DocStatus:     ds,
			Updated:       updated,
			HasUpdated:    updatedOK,
			NextReview:    review,
			HasNextReview: reviewOK,
			ChangeNote:    changeNote,
			Name:          fmt.Sprintf("%s · %s", bName, displayTitle),
			Body:          doc.Body,
		}

		if kind == "客户项目" && cfg.Modules.Projects {
			for _, k := range []string{"project", "direction", "type", "project_status", "due_note"} {
				if val, ok := doc.String(k); !ok || strings.TrimSpace(val) == "" {
					ln, cn := doc.FieldPos(k)
					col.Errorf("WS-SCHEMA-001", rel, ln, cn, "客户项目缺少字段 %s", k)
				}
			}
			if !doc.Has("owners") {
				col.Error("WS-SCHEMA-001", rel, 1, 1, "客户项目缺少字段 owners")
			}
			if !doc.Has("due") {
				col.Error("WS-SCHEMA-001", rel, 1, 1, "客户项目缺少字段 due（无固定日期写 null）")
			}
			dirVal, _ := doc.String("direction")
			if dirVal != blockID {
				ln, cn := doc.FieldPos("direction")
				col.Errorf("WS-SCHEMA-006", rel, ln, cn, "direction 应为 %s，实际为 %q", blockID, dirVal)
			}
			pType, _ := doc.String("type")
			if !config.HasEnum(cfg.Enums.ProjectTypes, pType) {
				ln, cn := doc.FieldPos("type")
				col.Errorf("WS-SCHEMA-003", rel, ln, cn, "type 不在枚举内：%q", pType)
			}
			pStatus, _ := doc.String("project_status")
			if !config.HasEnum(cfg.Enums.ProjectStatus, pStatus) {
				ln, cn := doc.FieldPos("project_status")
				col.Errorf("WS-SCHEMA-003", rel, ln, cn, "project_status 不在枚举内：%q", pStatus)
			}
			owners, ownersExists, ownersIsList := doc.StringSlice("owners")
			if !ownersExists || !ownersIsList || len(owners) == 0 {
				ln, cn := doc.FieldPos("owners")
				col.Error("WS-SCHEMA-003", rel, ln, cn, "owners 必须是非空人员 ID 列表")
			} else {
				for _, oid := range owners {
					if cfg.Modules.Team {
						if !personIDs[oid] {
							ln, cn := doc.FieldPos("owners")
							col.Errorf("WS-SCHEMA-006", rel, ln, cn, "owners 包含不存在的人员 ID：%q", oid)
						}
					} else if strings.TrimSpace(oid) == "" {
						ln, cn := doc.FieldPos("owners")
						col.Error("WS-SCHEMA-001", rel, ln, cn, "owners 不能包含空字符串")
					}
				}
			}

			var duePtr *time.Time
			if doc.Has("due") {
				due, isNull, dueOK := checkDocDate(doc, "due", rel, true, true, col)
				if dueOK && !isNull {
					dCopy := due
					duePtr = &dCopy
					dueNote, _ := doc.String("due_note")
					if due.Before(today) && !cfg.IsProjectClosed(pStatus) {
						ln, cn := doc.FieldPos("due")
						col.Warnf("WS-LIMIT-004", rel, ln, cn, "客户项目截止日 %s 已过期，状态为 %s（%s）", formatDate(due), pStatus, dueNote)
					}
				}
			}
			page.Project, _ = doc.String("project")
			page.Direction = dirVal
			page.Type = pType
			page.ProjectStatus = pStatus
			page.Owners = owners
			page.Due = duePtr
			page.DueNote, _ = doc.String("due_note")
		}
		pages = append(pages, page)
	}
	return pages
}
