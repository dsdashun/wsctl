package validator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
)

func writeValFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasCode(diags []diag.Diagnostic, sev diag.Severity, code, file string) bool {
	for _, d := range diags {
		if d.Severity == sev && d.Code == code && d.File == file {
			return true
		}
	}
	return false
}

func TestValidateWorkspaceRules(t *testing.T) {
	root := t.TempDir()
	cfgYAML := `schema_version: 1
min_cli_version: "0.1.0"
workspace:
  name: 校验测试
  root_scope: team
rules:
  line_limit: 5
  changelog_heading: "## 变更记录"
  no_frontmatter_globs:
    - "README.md"
    - "portfolio/*/design/README.md"
  forbid_manual_index_globs:
    - "portfolio/*/design/README.md"
modules:
  archive: true
  references: true
  issues: true
  portfolio: true
portfolio:
  blocks: [b1]
`
	writeValFile(t, root, ".ws.yaml", cfgYAML)
	writeValFile(t, root, "README.md", "# 入口\n\n[章程](00-charter.md)\n\n```md\n[假链接](not-exist.md)\n```\n\n## 变更记录\n\n| 日期 | 变更 | 依据 |\n|---|---|---|\n| 2026-12-01 | init | init |\n")
	writeValFile(t, root, "00-charter.md", "---\ntitle: 章程\nupdated: 2026-12-02\n---\n\n[断链](missing.md)\n[指向归档](archive/old.md)\n参考 /home/someone/secret.txt\n\n## 变更记录\n\n| 日期 | 变更 | 依据 |\n|---|---|---|\n| 2026-12-01 | old | old |\n")
	writeValFile(t, root, "orphan.md", "# 未分类\n")
	writeValFile(t, root, "portfolio/b1/design/README.md", "## 当前文档\n\n## 变更记录\n\n| 日期 | 变更 | 依据 |\n|---|---|---|\n| 2026-12-01 | init | init |\n")
	writeValFile(t, root, "archive/old.md", "---\ntitle: 旧\ndoc_status: archived\narchived_on: 2026-12-01\nreason: 旧\n---\n> 本页已归档\n\n## 变更记录\n\n| 日期 | 变更 | 依据 |\n|---|---|---|\n| 2026-12-01 | init | init |\n")
	writeValFile(t, root, "references/team/2026-12-01-ref.md", strings.Repeat("行内容\n", 10))
	writeValFile(t, root, "issues/ISS-00001.md", strings.Repeat("行内容\n", 10))

	cfg, err := config.Load(root, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	ws := &model.Workspace{
		Today: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		GovPages: []model.DocPage{
			{Path: "00-charter.md", Updated: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), HasUpdated: true},
		},
		Archive:    []model.ArchivePage{{Path: "archive/old.md"}},
		References: []model.Reference{{Path: "references/team/2026-12-01-ref.md"}},
		Issues:     []model.Issue{{Path: "issues/ISS-00001.md"}},
		UpdatedMap: map[string]time.Time{
			"00-charter.md": time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		},
	}

	col := diag.NewCollector()
	if err := ValidateWorkspace(cfg, ws, col); err != nil {
		t.Fatal(err)
	}
	diags := col.All()

	// Should NOT report fake link inside fenced code block in README.md
	if hasCode(diags, diag.SeverityError, "WS-LINK-001", "README.md") {
		t.Errorf("should ignore links inside fenced code block: %v", diags)
	}
	// Should NOT warn line limit on references/ or issues/
	if hasCode(diags, diag.SeverityWarn, "WS-LIMIT-001", "references/team/2026-12-01-ref.md") ||
		hasCode(diags, diag.SeverityWarn, "WS-LIMIT-001", "issues/ISS-00001.md") {
		t.Errorf("references/ and issues/ should be exempt from line limit")
	}

	expected := []struct {
		sev  diag.Severity
		code string
		file string
	}{
		{diag.SeverityError, "WS-SCHEMA-004", "orphan.md"},
		{diag.SeverityError, "WS-LINK-001", "00-charter.md"},
		{diag.SeverityError, "WS-LINK-003", "00-charter.md"},
		{diag.SeverityError, "WS-PATH-001", "00-charter.md"},
		{diag.SeverityError, "WS-CHANGELOG-004", "00-charter.md"},
		{diag.SeverityWarn, "WS-LIMIT-001", "00-charter.md"},
		{diag.SeverityError, "WS-PATH-002", "portfolio/b1/design/README.md"},
	}
	for _, exp := range expected {
		if !hasCode(diags, exp.sev, exp.code, exp.file) {
			t.Errorf("missing expected diagnostic (%s %s %s); got:\n%v", exp.sev, exp.code, exp.file, diags)
		}
	}
}
