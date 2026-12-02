package loader

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/schema"
)

func loadPeople(cfg *config.Config, schemas *schema.Set, today time.Time, col *diag.Collector) []model.Person {
	folder := filepath.Join(cfg.Root, "team", "people")
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		col.Error("WS-SCHEMA-001", "team/people/", 1, 1, "team/people/ 目录不存在")
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(folder, "*.yaml"))
	if err != nil {
		return nil
	}
	sort.Strings(matches)

	var people []model.Person
	seenIDs := map[string]bool{}
	seenNames := map[string]bool{}

	for _, abs := range matches {
		rel := relPath(cfg.Root, abs)
		raw, err := os.ReadFile(abs)
		if err != nil {
			col.Errorf("WS-FM-002", rel, 1, 1, "读取文件失败：%v", err)
			continue
		}
		doc, err := frontmatter.ParseYAMLMapping(string(raw))
		if err != nil {
			col.Errorf("WS-FM-002", rel, 1, 1, "YAML 解析失败：%v", err)
			continue
		}
		if len(doc.ValueNodes) == 0 {
			col.Error("WS-FM-001", rel, 1, 1, "人员条目不能为空")
			continue
		}
		schemas.Validate("person", doc, rel, col)

		pid, _ := doc.String("id")
		stem := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		if pid != "" {
			if pid != stem {
				ln, cn := doc.FieldPos("id")
				col.Errorf("WS-SCHEMA-006", rel, ln, cn, "id 与文件名不一致，应改为 %s", stem)
			}
			if seenIDs[pid] {
				ln, cn := doc.FieldPos("id")
				col.Errorf("WS-SCHEMA-006", rel, ln, cn, "id 重复：%s", pid)
			}
			seenIDs[pid] = true
		}

		name, _ := doc.String("name")
		if name != "" {
			if seenNames[name] {
				ln, cn := doc.FieldPos("name")
				col.Errorf("WS-SCHEMA-006", rel, ln, cn, "姓名重复：%s", name)
			}
			seenNames[name] = true
		}

		role, _ := doc.String("role")
		also, _, _ := doc.StringSlice("also")
		tags, _, _ := doc.StringSlice("tags")
		duties, _, _ := doc.StringSlice("duties")
		status, _ := doc.String("status")

		updated, _, updatedOK := parseDocDateValue(doc, "updated", false)
		if updatedOK {
			stale := daysBetween(today, updated)
			if stale > cfg.Rules.PeopleStaleDays {
				ln, cn := doc.FieldPos("updated")
				col.Warnf("WS-LIMIT-005", rel, ln, cn, "人员条目已 %d 天未更新", stale)
			}
		}

		scope, _ := doc.String("scope")
		blocks, _, _ := doc.StringSlice("blocks")
		former, _, _ := doc.StringSlice("former_blocks")

		if cfg.Modules.Portfolio {
			if len(blocks) == 0 && scope != cfg.Workspace.RootScope && status != "inactive" {
				col.Errorf("WS-SCHEMA-006", rel, 1, 1, "在职人员既没有 blocks 也没有 scope: %s", cfg.Workspace.RootScope)
			}
			blockSet := map[string]bool{}
			for _, b := range blocks {
				if blockSet[b] {
					ln, cn := doc.FieldPos("blocks")
					col.Errorf("WS-SCHEMA-006", rel, ln, cn, "blocks 有重复项：%q", b)
				}
				blockSet[b] = true
			}
			for _, fb := range former {
				if blockSet[fb] {
					ln, cn := doc.FieldPos("former_blocks")
					col.Error("WS-SCHEMA-006", rel, ln, cn, "blocks 与 former_blocks 不能重叠")
				}
			}
		}

		profile, _ := doc.String("profile")
		if profile != "" {
			profAbs := filepath.Join(cfg.Root, "team", filepath.FromSlash(profile))
			if _, err := os.Stat(profAbs); err != nil {
				ln, cn := doc.FieldPos("profile")
				col.Errorf("WS-LINK-004", rel, ln, cn, "profile 文件不存在：%s", profile)
			}
		}

		note, _ := doc.String("note")
		people = append(people, model.Person{
			ID:           pid,
			Name:         name,
			Role:         role,
			Also:         blocksCopy(also),
			Scope:        scope,
			Blocks:       blocksCopy(blocks),
			FormerBlocks: blocksCopy(former),
			Tags:         blocksCopy(tags),
			Duties:       blocksCopy(duties),
			Status:       status,
			Updated:      updated,
			HasUpdated:   updatedOK,
			Note:         note,
			Profile:      profile,
			Path:         rel,
		})
	}
	return people
}

func blocksCopy(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	out := make([]string, len(s))
	copy(out, s)
	return out
}
