package validator

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
)

func CheckLineLimits(cfg *config.Config, allMD []string, col *diag.Collector) {
	limit := cfg.LineLimit()
	if limit <= 0 {
		return
	}
	for _, rel := range allMD {
		if strings.HasPrefix(rel, "archive/") || isExemptRefOrIssue(rel) {
			continue
		}
		abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		count := len(splitPythonLines(string(raw)))
		if count > limit {
			col.Warnf("WS-LIMIT-001", rel, 1, 1, "共 %d 行，超过 %d 行上限，检查是否需拆文档或移出执行细节", count, limit)
		}
	}
}
