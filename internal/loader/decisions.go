package loader

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
	"gopkg.in/yaml.v3"
)

func loadDecisions(cfg *config.Config, col *diag.Collector) []model.Decision {
	var paths []string
	decDir := filepath.Join(cfg.Root, "decisions")
	if matches, err := filepath.Glob(filepath.Join(decDir, "[0-9][0-9][0-9][0-9]-*.md")); err == nil {
		sort.Strings(matches)
		paths = append(paths, matches...)
	}
	if cfg.Modules.Portfolio {
		for _, blockID := range cfg.Portfolio.Blocks {
			adrDir := filepath.Join(cfg.Root, "portfolio", blockID, "design", "adr")
			if matches, err := filepath.Glob(filepath.Join(adrDir, "[0-9][0-9][0-9][0-9]-*.md")); err == nil {
				sort.Strings(matches)
				paths = append(paths, matches...)
			}
		}
	}

	var decisions []model.Decision
	byPath := map[string]*model.Decision{}

	for _, abs := range paths {
		rel := relPath(cfg.Root, abs)
		doc, ok := readFM(abs, rel, col)
		if !ok {
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		expectedID := strings.SplitN(stem, "-", 2)[0]
		parts := strings.Split(rel, "/")
		expectedScope := cfg.Workspace.RootScope
		if parts[0] != "decisions" && len(parts) > 1 {
			expectedScope = parts[1]
		}

		if doc.Has("next_review") || doc.Has("review_by") {
			key := "next_review"
			if !doc.Has(key) {
				key = "review_by"
			}
			ln, cn := doc.FieldPos(key)
			col.Error("WS-ADR-003", rel, ln, cn, "决策与 ADR 不设 next_review（决策不按时间过期）")
		}
		if doc.Has("status") {
			ln, cn := doc.FieldPos("status")
			col.Error("WS-SCHEMA-002", rel, ln, cn, "决策请使用 decision_status 替代 status")
		}

		idNode, hasID := doc.Node("id")
		if !hasID || idNode.Kind != yaml.ScalarNode || idNode.Tag != "!!str" || idNode.Value != expectedID {
			ln, cn := doc.FieldPos("id")
			actual := ""
			if idNode != nil {
				actual = idNode.Value
			}
			col.Errorf("WS-ADR-001", rel, ln, cn, "id 应为字符串 %q，实际为 %q", expectedID, actual)
		}

		title := checkRequiredString(doc, "title", rel, col)
		summary := checkRequiredString(doc, "summary", rel, col)

		ds, _ := doc.String("decision_status")
		if _, ok := model.DecisionStatusLabels[ds]; !ok {
			ln, cn := doc.FieldPos("decision_status")
			col.Errorf("WS-SCHEMA-003", rel, ln, cn, "decision_status 不在枚举内：%q", ds)
		}

		dt, _, dtOK := checkDocDate(doc, "date", rel, false, true, col)

		scope, _ := doc.String("scope")
		if scope != expectedScope {
			ln, cn := doc.FieldPos("scope")
			col.Errorf("WS-ADR-002", rel, ln, cn, "scope 应为 %q，实际为 %q", expectedScope, scope)
		}

		supersedes, supExists, supIsList := doc.StringSlice("supersedes")
		if !supExists || !supIsList {
			ln, cn := doc.FieldPos("supersedes")
			col.Error("WS-SCHEMA-001", rel, ln, cn, "缺少 supersedes 列表（可为空 []）")
		}

		supByNode, supByExists := doc.Node("superseded_by")
		if !supByExists || supByNode == nil || supByNode.Kind != yaml.ScalarNode || supByNode.Tag != "!!str" {
			ln, cn := doc.FieldPos("superseded_by")
			col.Error("WS-SCHEMA-001", rel, ln, cn, "缺少 superseded_by 字符串（可为空 \"\"）")
		}
		supBy, _ := doc.String("superseded_by")

		d := model.Decision{
			ID:             expectedID,
			Title:          title,
			Summary:        summary,
			DecisionStatus: ds,
			Date:           dt,
			HasDate:        dtOK,
			Scope:          expectedScope,
			Supersedes:     blocksCopy(supersedes),
			SupersededBy:   supBy,
			Path:           rel,
			AbsPath:        abs,
		}
		decisions = append(decisions, d)
		byPath[rel] = &decisions[len(decisions)-1]
	}

	// Bidirectional supersede chain validation
	for _, d := range decisions {
		if d.DecisionStatus == "superseded" {
			if d.SupersededBy == "" {
				col.Error("WS-ADR-004", d.Path, 1, 1, "被取代的决策必须写 superseded_by")
			} else {
				targetAbs := filepath.Clean(filepath.Join(filepath.Dir(d.AbsPath), filepath.FromSlash(d.SupersededBy)))
				if _, err := os.Stat(targetAbs); err != nil {
					col.Errorf("WS-ADR-004", d.Path, 1, 1, "superseded_by 指向的文件不存在：%s", d.SupersededBy)
				} else {
					tRel := relPath(cfg.Root, targetAbs)
					tDec, ok := byPath[tRel]
					if !ok {
						col.Errorf("WS-ADR-004", d.Path, 1, 1, "superseded_by 必须指向决策或 ADR 文件：%s", d.SupersededBy)
					} else {
						linkedBack := false
						for _, s := range tDec.Supersedes {
							sAbs := filepath.Clean(filepath.Join(filepath.Dir(tDec.AbsPath), filepath.FromSlash(s)))
							if _, err := os.Stat(sAbs); err == nil && relPath(cfg.Root, sAbs) == d.Path {
								linkedBack = true
								break
							}
						}
						if !linkedBack {
							col.Errorf("WS-ADR-004", d.Path, 1, 1, "双向链断裂，%s 的 supersedes 未指向本决策", tRel)
						}
					}
				}
			}
		} else if d.SupersededBy != "" {
			col.Error("WS-ADR-004", d.Path, 1, 1, "decision_status 非 superseded，不应填写 superseded_by")
		}

		for _, oldRef := range d.Supersedes {
			oldAbs := filepath.Clean(filepath.Join(filepath.Dir(d.AbsPath), filepath.FromSlash(oldRef)))
			if _, err := os.Stat(oldAbs); err != nil {
				col.Errorf("WS-ADR-004", d.Path, 1, 1, "supersedes 指向的文件不存在：%s", oldRef)
				continue
			}
			oRel := relPath(cfg.Root, oldAbs)
			oldDec, ok := byPath[oRel]
			if !ok {
				col.Errorf("WS-ADR-004", d.Path, 1, 1, "supersedes 必须指向决策或 ADR 文件：%s", oldRef)
				continue
			}
			if oldDec.DecisionStatus != "superseded" {
				col.Errorf("WS-ADR-004", d.Path, 1, 1, "supersedes 指向的 %s 状态不是 superseded", oRel)
			}
			if oldDec.SupersededBy == "" {
				col.Errorf("WS-ADR-004", d.Path, 1, 1, "双向链断裂，%s 的 superseded_by 未指回本决策", oRel)
			} else {
				backAbs := filepath.Clean(filepath.Join(filepath.Dir(oldDec.AbsPath), filepath.FromSlash(oldDec.SupersededBy)))
				if relPath(cfg.Root, backAbs) != d.Path {
					col.Errorf("WS-ADR-004", d.Path, 1, 1, "双向链断裂，%s 的 superseded_by 未指回本决策", oRel)
				}
			}
		}
	}
	return decisions
}
