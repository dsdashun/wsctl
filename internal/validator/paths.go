package validator

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

var absPathRe = regexp.MustCompile(`(/home/[A-Za-z0-9_.-]+|~/[A-Za-z0-9_.-]+|/tmp/[A-Za-z0-9_.-]+)`)

func CheckAbsolutePaths(cfg *config.Config, allMD []string, col *diag.Collector) {
	layerPattern := regexp.MustCompile(`/(?:Users|home)/[A-Za-z0-9_][A-Za-z0-9_.-]*|/mnt/[A-Za-z]/|[A-Za-z]:\\Users\\[A-Za-z0-9_][A-Za-z0-9_.-]*`)
	for _, rel := range allMD {
		if (!cfg.HasLayers() && strings.HasPrefix(rel, "archive/")) || layerRole(cfg, rel) == model.LayerHistorical {
			continue
		}
		abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		norm := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines := strings.Split(norm, "\n")
		pattern := absPathRe
		if cfg.HasLayers() {
			lines = stripFencedCodeLines(norm)
			pattern = layerPattern
		}
		for idx, ln := range lines {
			locs := pattern.FindAllStringIndex(ln, -1)
			if cfg.HasLayers() {
				locs = absoluteMatches(ln, locs)
			}
			for _, loc := range locs {
				col.Errorf("WS-PATH-001", rel, idx+1, loc[0]+1, "出现仓外或绝对路径 %s，应改为仓库相对路径或删除", ln[loc[0]:loc[1]])
			}
		}
	}
}

func CheckNoManualIndexes(cfg *config.Config, allMD []string, col *diag.Collector) {
	spans := regexp.MustCompile("`+[^`]*`+")
	for _, rel := range allMD {
		if !cfg.IsForbidManualIndex(rel) {
			continue
		}
		abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		norm := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines := strings.Split(norm, "\n")
		if cfg.HasLayers() {
			lines = stripFencedCodeLines(norm)
		}
		for idx, ln := range lines {
			heading := strings.TrimRight(ln, " \t")
			if config.HasEnum(cfg.Rules.ForbidManualIndexHeadings, heading) || (!cfg.HasLayers() && heading == "## 当前文档") {
				col.Errorf("WS-PATH-002", rel, idx+1, 1, "禁止手写 %q 索引清单，目录索引由 wsctl index 实时投影", heading)
				continue
			}
			if !cfg.HasLayers() || !strings.HasPrefix(strings.TrimSpace(ln), "|") {
				continue
			}
			ln = maskInlineCode(ln, spans)
			for _, match := range mdLinkRe.FindAllStringSubmatchIndex(ln, -1) {
				target := linkTarget(ln[match[2]:match[3]])
				if target == "" || path.IsAbs(target) {
					continue
				}
				resolved := path.Join(path.Dir(rel), target)
				if layerID(cfg, resolved) != "" && path.Ext(resolved) == ".md" && path.Base(resolved) != "README.md" {
					col.Errorf("WS-PATH-002", rel, idx+1, match[2]+1, "禁止手写文档索引表，请运行 wsctl index：%s", target)
					break
				}
			}
		}
	}
}

func absoluteMatches(line string, matches [][]int) [][]int {
	out := matches[:0]
	for _, match := range matches {
		if match[0] > 0 && strings.ContainsRune("/.abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-", rune(line[match[0]-1])) {
			continue
		}
		out = append(out, match)
	}
	return out
}
