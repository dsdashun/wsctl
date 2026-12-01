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
)

func loadPeople(cfg *config.Config, today time.Time, col *diag.Collector) []model.Person {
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

		pid, _ := doc.String("id")
		stem := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		if pid == "" {
			col.Error("WS-SCHEMA-001", rel, 1, 1, "缺少 id")
			continue
		}
		if pid != stem {
			ln, cn := doc.FieldPos("id")
			col.Errorf("WS-SCHEMA-006", rel, ln, cn, "id 与文件名不一致，应改为 %s", stem)
		}
		name, _ := doc.String("name")
		if name == "" {
			col.Error("WS-SCHEMA-001", rel, 1, 1, "缺少 name")
		}
		if seenIDs[pid] {
			ln, cn := doc.FieldPos("id")
			col.Errorf("WS-SCHEMA-006", rel, ln, cn, "id 重复：%s", pid)
		}
		if name != "" && seenNames[name] {
			ln, cn := doc.FieldPos("name")
			col.Errorf("WS-SCHEMA-006", rel, ln, cn, "姓名重复：%s", name)
		}
		seenIDs[pid] = true
		if name != "" {
			seenNames[name] = true
		}

		role, _ := doc.String("role")
		if !config.HasIDLabel(cfg.Enums.Roles, role) {
			ln, cn := doc.FieldPos("role")
			col.Errorf("WS-SCHEMA-003", rel, ln, cn, "role 不在枚举内：%q", role)
		}

		also, alsoExists, alsoIsList := doc.StringSlice("also")
		if alsoExists && !alsoIsList {
			ln, cn := doc.FieldPos("also")
			col.Error("WS-SCHEMA-003", rel, ln, cn, "also 必须是列表")
		}
		for _, extra := range also {
			if !config.HasIDLabel(cfg.Enums.AlsoRoles, extra) {
				ln, cn := doc.FieldPos("also")
				col.Errorf("WS-SCHEMA-003", rel, ln, cn, "also 不在枚举内：%q", extra)
			}
		}

		tags, tagsExists, tagsIsList := doc.StringSlice("tags")
		if tagsExists && !tagsIsList {
			ln, cn := doc.FieldPos("tags")
			col.Error("WS-SCHEMA-003", rel, ln, cn, "tags 必须是列表")
		}
		for _, tag := range tags {
			if !config.HasEnum(cfg.Enums.Tags, tag) {
				ln, cn := doc.FieldPos("tags")
				col.Errorf("WS-SCHEMA-003", rel, ln, cn, "tags 不在枚举内：%q", tag)
			}
		}

		duties, dutiesExists, dutiesIsList := doc.StringSlice("duties")
		if dutiesExists && !dutiesIsList {
			ln, cn := doc.FieldPos("duties")
			col.Error("WS-SCHEMA-003", rel, ln, cn, "duties 必须是列表")
		}
		for _, duty := range duties {
			if !config.HasEnum(cfg.Enums.Duties, duty) {
				ln, cn := doc.FieldPos("duties")
				col.Errorf("WS-SCHEMA-003", rel, ln, cn, "duties 不在枚举内：%q", duty)
			}
		}

		status, _ := doc.String("status")
		if _, ok := model.PeopleStatusLabels[status]; !ok {
			ln, cn := doc.FieldPos("status")
			col.Errorf("WS-SCHEMA-003", rel, ln, cn, "status 不在枚举内：%q", status)
		}

		updated, _, updatedOK := checkDocDate(doc, "updated", rel, false, true, col)
		if updatedOK {
			stale := daysBetween(today, updated)
			if stale > cfg.Rules.PeopleStaleDays {
				ln, cn := doc.FieldPos("updated")
				col.Warnf("WS-LIMIT-005", rel, ln, cn, "人员条目已 %d 天未更新", stale)
			}
		}

		scope, _ := doc.String("scope")
		blocks, blocksExists, blocksIsList := doc.StringSlice("blocks")
		if blocksExists && !blocksIsList {
			ln, cn := doc.FieldPos("blocks")
			col.Error("WS-SCHEMA-003", rel, ln, cn, "blocks 必须是列表")
		}
		former, formerExists, formerIsList := doc.StringSlice("former_blocks")
		if formerExists && !formerIsList {
			ln, cn := doc.FieldPos("former_blocks")
			col.Error("WS-SCHEMA-003", rel, ln, cn, "former_blocks 必须是列表")
		}

		if cfg.Modules.Portfolio {
			if len(blocks) == 0 && scope != cfg.Workspace.RootScope && status != "inactive" {
				col.Errorf("WS-SCHEMA-006", rel, 1, 1, "在职人员既没有 blocks 也没有 scope: %s", cfg.Workspace.RootScope)
			}
			blockSet := map[string]bool{}
			for _, b := range blocks {
				if !cfg.HasBlock(b) {
					ln, cn := doc.FieldPos("blocks")
					col.Errorf("WS-SCHEMA-006", rel, ln, cn, "引用不存在的方向：%q", b)
				}
				if blockSet[b] {
					ln, cn := doc.FieldPos("blocks")
					col.Errorf("WS-SCHEMA-006", rel, ln, cn, "blocks 有重复项：%q", b)
				}
				blockSet[b] = true
			}
			for _, fb := range former {
				if !cfg.HasBlock(fb) {
					ln, cn := doc.FieldPos("former_blocks")
					col.Errorf("WS-SCHEMA-006", rel, ln, cn, "引用不存在的方向：%q", fb)
				}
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
