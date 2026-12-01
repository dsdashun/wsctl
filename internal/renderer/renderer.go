package renderer

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
)

const generatedHeader = "<!-- 本文件由 wsctl 生成，请勿手工修改。 -->\n\n"

type IssueFilter struct {
	IncludeClosed bool
	Scope         string
	Owner         string
	Member        string
	Status        string
	FromSubdir    bool
}

func ResolvePersonID(raw string, people []model.Person) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	for _, p := range people {
		if p.ID == s || p.Name == s {
			return p.ID, true
		}
	}
	return "", false
}

func peopleIn(cfg *config.Config, people []model.Person, blockID string) []model.Person {
	var list []model.Person
	for _, p := range people {
		for _, b := range p.Blocks {
			if b == blockID {
				list = append(list, p)
				break
			}
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		return cfg.RoleRank(list[i].Role) < cfg.RoleRank(list[j].Role)
	})
	return list
}

func peopleNameMap(people []model.Person) map[string]string {
	m := make(map[string]string, len(people))
	for _, p := range people {
		if p.ID != "" && p.Name != "" {
			m[p.ID] = p.Name
		}
	}
	return m
}

func nameOrID(nameMap map[string]string, id string) string {
	if n, ok := nameMap[id]; ok && n != "" {
		return n
	}
	return id
}

func formatIssueAssignees(it model.Issue, nameMap map[string]string) string {
	ownerName := nameOrID(nameMap, it.Owner)
	if len(it.Participants) == 0 {
		return ownerName
	}
	parts := make([]string, 0, len(it.Participants))
	for _, pid := range it.Participants {
		parts = append(parts, nameOrID(nameMap, pid))
	}
	return fmt.Sprintf("%s（+%s）", ownerName, strings.Join(parts, "，"))
}

func formatOwners(ownerIDs []string, nameMap map[string]string) string {
	out := make([]string, 0, len(ownerIDs))
	for _, oid := range ownerIDs {
		out = append(out, nameOrID(nameMap, oid))
	}
	return strings.Join(out, "，")
}

func displayRole(cfg *config.Config, p model.Person) string {
	role := cfg.RoleLabel(p.Role)
	if len(p.Also) > 0 {
		extras := make([]string, 0, len(p.Also))
		for _, e := range p.Also {
			extras = append(extras, cfg.AlsoRoleLabel(e))
		}
		role += "（兼" + strings.Join(extras, "，") + "）"
	}
	return role
}

func blockNamesMap(blocks []model.Block) map[string]string {
	m := make(map[string]string, len(blocks))
	for _, b := range blocks {
		m[b.Block] = b.Name
	}
	return m
}

func blockDisplayName(names map[string]string, id string) string {
	if n, ok := names[id]; ok && n != "" {
		return n
	}
	return id
}

func scopeLabel(cfg *config.Config, names map[string]string, scope string) string {
	if scope == cfg.Workspace.RootScope {
		return cfg.Workspace.RootScopeLabel
	}
	return blockDisplayName(names, scope)
}

func fmtDate(t time.Time) string {
	return t.Format("2006-01-02")
}

func daysBetween(a, b time.Time) int {
	aUTC := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	bUTC := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(aUTC.Sub(bUTC).Hours() / 24)
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func joinNames(ids []string, names map[string]string) string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, blockDisplayName(names, id))
	}
	return strings.Join(out, "，")
}

func sortedBlocks(cfg *config.Config, blocks []model.Block) []model.Block {
	out := make([]model.Block, len(blocks))
	copy(out, blocks)
	sort.SliceStable(out, func(i, j int) bool {
		return cfg.BlockIndex(out[i].Block) < cfg.BlockIndex(out[j].Block)
	})
	return out
}
