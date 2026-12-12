package renderer

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/filewrite"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/validator"
)

var exportLinkRe = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)

func EnsureOutsideRepo(repoRoot, pathStr, flagName string) (string, error) {
	p := strings.TrimSpace(pathStr)
	if p == "" {
		return "", &config.ConfigError{Code: "WS-EXPORT-001", Msg: fmt.Sprintf("%s 不能为空", flagName)}
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", &config.ConfigError{Code: "WS-EXPORT-001", Msg: "无法解析用户主目录", Err: err}
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	targetAbs, err := filepath.Abs(p)
	if err != nil {
		return "", &config.ConfigError{Code: "WS-EXPORT-001", Msg: "无法解析目标路径", Err: err}
	}
	rootAbs, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", &config.ConfigError{Code: "WS-EXPORT-001", Msg: "无法解析仓库根目录", Err: err}
	}
	if realRoot, err := filepath.EvalSymlinks(rootAbs); err == nil {
		rootAbs = realRoot
	}
	checkAbs := targetAbs
	for candidate := targetAbs; ; candidate = filepath.Dir(candidate) {
		resolved, err := filepath.EvalSymlinks(candidate)
		if err == nil {
			suffix, _ := filepath.Rel(candidate, targetAbs)
			checkAbs = filepath.Join(resolved, suffix)
			break
		}
		if !os.IsNotExist(err) || candidate == filepath.Dir(candidate) {
			return "", &config.ConfigError{Code: "WS-EXPORT-001", Msg: "无法解析导出目标", Err: err}
		}
	}

	rel, err := filepath.Rel(rootAbs, checkAbs)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", &config.ConfigError{
			Code: "WS-EXPORT-001",
			Msg:  fmt.Sprintf("%s 必须在仓库外，不能写入仓库内部：%s", flagName, targetAbs),
		}
	}
	return targetAbs, nil
}

func absolutizeLinks(repoRoot, content, viewRel string, generated map[string]bool) string {
	viewDir := filepath.Dir(filepath.Join(repoRoot, filepath.FromSlash(viewRel)))
	return exportLinkRe.ReplaceAllStringFunc(content, func(full string) string {
		m := exportLinkRe.FindStringSubmatch(full)
		if m == nil {
			return full
		}
		label, target := m[1], m[2]
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
			return full
		}
		pathPart := target
		anchor := ""
		hasAnchor := false
		if idx := strings.Index(target, "#"); idx >= 0 {
			pathPart = target[:idx]
			anchor = target[idx+1:]
			hasAnchor = true
		}
		if pathPart == "" {
			return full
		}
		resolved := filepath.Clean(filepath.Join(viewDir, filepath.FromSlash(pathPart)))
		if _, err := os.Stat(resolved); err != nil {
			return full
		}
		relToRepo, err := filepath.Rel(repoRoot, resolved)
		if err != nil || relToRepo == ".." || strings.HasPrefix(relToRepo, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRepo) {
			return full
		}
		relSlash := filepath.ToSlash(relToRepo)
		if generated[relSlash] {
			return full
		}
		fileURI := (&url.URL{Scheme: "file", Path: filepath.ToSlash(resolved)}).String()
		if hasAnchor {
			return fmt.Sprintf("[%s](%s#%s)", label, fileURI, anchor)
		}
		return fmt.Sprintf("[%s](%s)", label, fileURI)
	})
}

func ExportAll(cfg *config.Config, ws *model.Workspace, outDir string, checkOnly bool) error {
	generated := validator.GeneratedPaths(cfg, ws.Blocks)
	nameMap := peopleNameMap(ws.People)

	type viewEntry struct {
		rel      string
		content  string
		markdown bool
	}
	var entries []viewEntry
	if cfg.HasLayers() {
		entries = append(entries, viewEntry{"INDEX.md", RenderCatalog(cfg, ws, ""), true})
		if _, ok := cfg.LayerMount("adr"); ok {
			body := absolutizeLinks(cfg.Root, RenderDecisions(cfg, ws, false), "INDEX.md", generated)
			entries = append(entries, viewEntry{"docs/adr/INDEX.md", body, false})
		}
	}

	if cfg.Modules.Portfolio {
		entries = append(entries,
			viewEntry{"portfolio/INDEX.md", RenderOverview(cfg, ws, true), true},
			viewEntry{"portfolio/MILESTONES.md", RenderMilestones(cfg, ws), true},
		)
		for _, b := range ws.Blocks {
			var bDocs []model.DocPage
			for _, d := range ws.DocPages {
				if d.Block == b.Block {
					bDocs = append(bDocs, d)
				}
			}
			entries = append(entries, viewEntry{
				fmt.Sprintf("portfolio/%s/INDEX.md", b.Block),
				RenderDirectionIndex(cfg, b, bDocs, ws.Decisions, nameMap),
				true,
			})
		}
	}
	if cfg.Modules.Team {
		entries = append(entries,
			viewEntry{"team/INDEX.md", RenderTeam(cfg, ws, true), true},
			viewEntry{"team/roster.csv", RenderCSV(ws.People), false},
		)
	}
	if cfg.Modules.Decisions {
		entries = append(entries, viewEntry{"decisions/INDEX.md", RenderDecisions(cfg, ws, true), true})
	}
	if cfg.Modules.Issues {
		entries = append(entries,
			viewEntry{"issues/INDEX.md", RenderIssues(cfg, ws, IssueFilter{IncludeClosed: true, FromSubdir: true}), true},
			viewEntry{"issues/BY_MEMBER.md", RenderIssuesByMember(cfg, ws, false, true), true},
		)
	}
	if cfg.Modules.Archive {
		entries = append(entries, viewEntry{"archive/INDEX.md", RenderArchive(ws), true})
	}
	entries = append(entries, viewEntry{"STATUS.md", RenderStatus(cfg, ws), true})

	var outRoot *os.Root
	if !checkOnly {
		if err := os.MkdirAll(outDir, 0755); err != nil {
			return err
		}
		var err error
		outRoot, err = os.OpenRoot(outDir)
		if err != nil {
			return err
		}
		defer outRoot.Close()
	}
	var mismatches []string
	for _, ent := range entries {
		body := ent.content
		if ent.markdown {
			body = absolutizeLinks(cfg.Root, body, ent.rel, generated)
		}
		target := filepath.Join(outDir, filepath.FromSlash(ent.rel))
		if checkOnly {
			existing, err := os.ReadFile(target)
			if err != nil || string(existing) != body {
				mismatches = append(mismatches, fmt.Sprintf("%s：生成结果与 %s 不一致，运行 wsctl export --out %s", ent.rel, outDir, outDir))
			}
			continue
		}
		if err := outRoot.MkdirAll(filepath.Dir(ent.rel), 0o755); err != nil {
			return err
		}
		if err := filewrite.Atomic(outRoot, filepath.FromSlash(ent.rel), []byte(body)); err != nil {
			return err
		}
	}
	if checkOnly && len(mismatches) > 0 {
		return &config.ConfigError{Code: "WS-EXPORT-002", Msg: strings.Join(mismatches, "\n")}
	}
	return nil
}
