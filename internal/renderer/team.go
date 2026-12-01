package renderer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

func RenderTeam(cfg *config.Config, ws *model.Workspace, fromSubdir bool) string {
	names := blockNamesMap(ws.Blocks)
	prefix := ""
	if fromSubdir {
		prefix = "../"
	}
	lines := []string{
		generatedHeader + "# 人员视图",
		"",
		fmt.Sprintf("由 `team/people/*.yaml` 生成。字段口径见 [docs/schema.md](%sdocs/schema.md)。", prefix),
		"",
	}

	var rootTeam []model.Person
	for _, p := range ws.People {
		if p.Scope == cfg.Workspace.RootScope {
			rootTeam = append(rootTeam, p)
		}
	}
	sort.SliceStable(rootTeam, func(i, j int) bool {
		return cfg.RoleRank(rootTeam[i].Role) < cfg.RoleRank(rootTeam[j].Role)
	})
	if len(rootTeam) > 0 {
		lines = append(lines, fmt.Sprintf("## %s", cfg.Workspace.RootScopeLabel), "", "| 姓名 | 角色 | 标签 | 接口职责 | 备注 |", "|---|---|---|---|---|")
		for _, p := range rootTeam {
			lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s |",
				p.Name, displayRole(cfg, p), orDash(strings.Join(p.Tags, "，")),
				orDash(strings.Join(p.Duties, "，")), orDash(p.Note)))
		}
		lines = append(lines, "")
	}

	if cfg.Modules.Portfolio {
		for _, blockID := range cfg.Portfolio.Blocks {
			members := peopleIn(cfg, ws.People, blockID)
			lines = append(lines, fmt.Sprintf("## %s（%d 人）", blockDisplayName(names, blockID), len(members)), "")
			if len(members) == 0 {
				lines = append(lines, "本块当前无人投入。", "")
				continue
			}
			lines = append(lines, "| 姓名 | 角色 | 标签 | 接口职责 | 备注 |", "|---|---|---|---|---|")
			for _, p := range members {
				note := orDash(p.Note)
				if len(p.Blocks) > 1 {
					var others []string
					for _, ob := range p.Blocks {
						if ob != blockID {
							others = append(others, blockDisplayName(names, ob))
						}
					}
					prefixNote := "兼" + strings.Join(others, "，")
					if note != "-" {
						note = prefixNote + "；" + note
					} else {
						note = prefixNote
					}
				}
				lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s |",
					p.Name, displayRole(cfg, p), orDash(strings.Join(p.Tags, "，")),
					orDash(strings.Join(p.Duties, "，")), note))
			}
			lines = append(lines, "")
		}

		var shared []model.Person
		for _, p := range ws.People {
			if len(p.Blocks) > 1 {
				shared = append(shared, p)
			}
		}
		sort.SliceStable(shared, func(i, j int) bool {
			return cfg.RoleRank(shared[i].Role) < cfg.RoleRank(shared[j].Role)
		})
		lines = append(lines, fmt.Sprintf("## 兼岗（%d 人）", len(shared)), "")
		if len(shared) > 0 {
			lines = append(lines, "| 姓名 | 角色 | 方向 |", "|---|---|---|")
			for _, p := range shared {
				lines = append(lines, fmt.Sprintf("| %s | %s | %s |",
					p.Name, displayRole(cfg, p), joinNames(p.Blocks, names)))
			}
		} else {
			lines = append(lines, "无。")
		}
		lines = append(lines, "")

		var moved []model.Person
		for _, p := range ws.People {
			if len(p.FormerBlocks) > 0 {
				moved = append(moved, p)
			}
		}
		sort.SliceStable(moved, func(i, j int) bool {
			return cfg.RoleRank(moved[i].Role) < cfg.RoleRank(moved[j].Role)
		})
		lines = append(lines, fmt.Sprintf("## 转出人员（%d 人）", len(moved)), "",
			"曾在其他方向投入，当前不在该方向。用于找回上下文，不算当前人力。", "")
		if len(moved) > 0 {
			lines = append(lines, "| 姓名 | 曾投入 | 当前投入 | 备注 |", "|---|---|---|---|")
			for _, p := range moved {
				lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s |",
					p.Name, joinNames(p.FormerBlocks, names), joinNames(p.Blocks, names), orDash(p.Note)))
			}
		} else {
			lines = append(lines, "无。")
		}
		lines = append(lines, "")
	}

	dutyPeople := map[string][]string{}
	for _, p := range ws.People {
		for _, d := range p.Duties {
			dutyPeople[d] = append(dutyPeople[d], p.Name)
		}
	}
	dutiesSorted := make([]string, len(cfg.Enums.Duties))
	copy(dutiesSorted, cfg.Enums.Duties)
	sort.Strings(dutiesSorted)
	lines = append(lines, "## 接口人", "", "| 职责 | 人员 |", "|---|---|")
	for _, duty := range dutiesSorted {
		holders := strings.Join(dutyPeople[duty], "，")
		if holders == "" {
			holders = "待定"
		}
		lines = append(lines, fmt.Sprintf("| %s | %s |", duty, holders))
	}
	lines = append(lines, "")

	var special []model.Person
	for _, p := range ws.People {
		if p.Status != "active" {
			special = append(special, p)
		}
	}
	if len(special) > 0 {
		lines = append(lines, "## 交接与离开", "", "| 姓名 | 状态 | 方向 | 备注 |", "|---|---|---|---|")
		for _, p := range special {
			lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s |",
				p.Name, model.PeopleStatusLabels[p.Status], joinNames(p.Blocks, names), orDash(p.Note)))
		}
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func RenderCSV(people []model.Person) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"id", "name", "role", "also", "scope", "blocks", "former_blocks",
		"tags", "duties", "status", "updated", "note"})
	for _, p := range people {
		upd := ""
		if p.HasUpdated {
			upd = fmtDate(p.Updated)
		}
		_ = w.Write([]string{
			p.ID, p.Name, p.Role,
			strings.Join(p.Also, "，"), p.Scope,
			strings.Join(p.Blocks, "，"), strings.Join(p.FormerBlocks, "，"),
			strings.Join(p.Tags, "，"), strings.Join(p.Duties, "，"),
			p.Status, upd, p.Note,
		})
	}
	w.Flush()
	return "\ufeff" + buf.String()
}
