package validator

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
)

var absPathRe = regexp.MustCompile(`(/home/[A-Za-z0-9_.-]+|~/[A-Za-z0-9_.-]+|/tmp/[A-Za-z0-9_.-]+)`)

func CheckAbsolutePaths(cfg *config.Config, allMD []string, col *diag.Collector) {
	for _, rel := range allMD {
		if strings.HasPrefix(rel, "archive/") {
			continue
		}
		abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		norm := strings.ReplaceAll(string(raw), "\r\n", "\n")
		for idx, ln := range strings.Split(norm, "\n") {
			locs := absPathRe.FindAllStringIndex(ln, -1)
			for _, loc := range locs {
				col.Errorf("WS-PATH-001", rel, idx+1, loc[0]+1, "出现仓外或绝对路径 %s，应改为仓库相对路径或删除", ln[loc[0]:loc[1]])
			}
		}
	}
}

func CheckNoManualIndexes(cfg *config.Config, allMD []string, col *diag.Collector) {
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
		for idx, ln := range strings.Split(norm, "\n") {
			if strings.TrimRight(ln, " \t") == "## 当前文档" {
				col.Error("WS-PATH-002", rel, idx+1, 1, "禁止手写 '## 当前文档' 索引清单，目录索引由 wsctl index 实时投影")
			}
		}
	}
}
