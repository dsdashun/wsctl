package loader

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
)

func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasDiagCode(diags []diag.Diagnostic, sev diag.Severity, code, file string, line int) bool {
	for _, d := range diags {
		if d.Severity == sev && d.Code == code && d.File == file && (line == 0 || d.Line == line) {
			return true
		}
	}
	return false
}

func baseTeamConfigYAML() string {
	return `schema_version: 1
min_cli_version: "0.1.0"
workspace:
  name: 测试工作区
  root_scope: team
  root_scope_label: 团队级
modules:
  archive: true
  references: true
  decisions: true
  issues: true
  team: true
  portfolio: true
  projects: true
  diagrams: true
rules:
  line_limit: 150
  ref_max_kb: 500
  diagram_max_kb: 500
  people_stale_days: 180
  issue_active_warn_limit: 40
  changelog_heading: "## 变更记录"
  tombstone_prefix: "> 本页已"
  no_frontmatter_globs:
    - "README.md"
    - "AGENTS.md"
    - "portfolio/*/README.md"
governance:
  required_docs:
    - "00-charter.md"
  scan_dirs:
    - "docs"
portfolio:
  blocks: [b1]
enums:
  roles:
    - { id: leader, label: 负责人 }
    - { id: dev, label: 研发 }
  also_roles:
    - { id: tl, label: 技术负责人 }
  tags: [ai, db]
  duties: [安全接口人]
  health: [正常, 关注]
  milestone_status: [未开始, 进行中, 已达成, 取消]
  milestone_closed: [已达成, 取消]
  project_types: [交付, 调研]
  project_status: [待启动, 推进中, 已交付]
  project_closed: [已交付]
  source_types:
    - { id: meeting, label: 会议纪要 }
`
}

func TestLoaderRulesMatrix(t *testing.T) {
	today := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	t.Run("valid workspace with positive and negative checks", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, root, ".ws.yaml", baseTeamConfigYAML())
		writeTestFile(t, root, "00-charter.md", "---\ntitle: 章程\nsummary: 职责\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\n---\n正文\n")
		writeTestFile(t, root, "team/people/alice.yaml", "id: alice\nname: 张三\nrole: leader\nblocks: [b1]\nstatus: active\nupdated: 2026-12-01\n")
		writeTestFile(t, root, "team/people/bob.yaml", "id: bob\nname: 李四\nrole: dev\nblocks: [b1]\nformer_blocks: [b1]\nstatus: active\nupdated: 2026-01-01\n")
		writeTestFile(t, root, "portfolio/b1/README.md", "# b1\n")
		writeTestFile(t, root, "portfolio/b1/overview.md", "---\ntitle: 综述\nsummary: 综述\nupdated: \"2026-12-01\"\nnext_review: 2026-11-01\nchange_note: init\n---\n")
		writeTestFile(t, root, "portfolio/b1/status.md", "---\nblock: b1\nname: 方向一\nowner: alice\nlifecycle: active\nstage: 推进\nhealth: 正常\nfocus: 交付\nupdated: 2026-12-01\nnext_review: 2026-11-15\nchange_note: init\nmilestones:\n  - name: M1\n    due: 2026-11-20\n    done_when: ok\n    status: 未开始\n---\n")
		writeTestFile(t, root, "decisions/0001-a.md", "---\nid: \"0001\"\ntitle: 决策A\nsummary: A\ndecision_status: superseded\ndate: 2026-12-01\nscope: team\nsupersedes: []\nsuperseded_by: 0002-b.md\n---\n")
		writeTestFile(t, root, "decisions/0002-b.md", "---\nid: \"0002\"\ntitle: 决策B\nsummary: B\ndecision_status: accepted\ndate: 2026-12-02\nscope: team\nsupersedes: []\nsuperseded_by: \"\"\n---\n")
		writeTestFile(t, root, "archive/old.md", "---\ntitle: 旧页\ndoc_status: superseded\narchived_on: 2026-12-01\nreason: 过期\nsuperseded_by: ../00-charter.md\n---\n正文没有墓碑\n")
		writeTestFile(t, root, "references/team/bad.pdf", "binary")
		writeTestFile(t, root, "portfolio/b1/design/diagrams/arch_v2.drawio", "<mxfile><diagram>compressed</diagram></mxfile>")
		writeTestFile(t, root, "issues/ISS-00001.md", "---\nid: ISS-00001\ntitle: 事项1\nissue_status: open\npriority: P1\nscope: team\nowner: alice\nparticipants: [alice]\ncreated: 2026-12-01\nupdated: 2026-12-01\ndue: null\nnext_check: null\ndone_when: 完成\n---\n## 进展日志\n\n### 2026-12-01\n\n- init\n")

		cfg, err := config.Load(root, "0.1.0")
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		ws, err := LoadWorkspace(cfg, today, col)
		if err != nil {
			t.Fatal(err)
		}
		if len(ws.People) != 2 || len(ws.Blocks) != 1 || len(ws.Decisions) != 2 {
			t.Fatalf("unexpected counts: people=%d blocks=%d decisions=%d", len(ws.People), len(ws.Blocks), len(ws.Decisions))
		}
		diags := col.All()
		checks := []struct {
			sev  diag.Severity
			code string
			file string
			line int
		}{
			{diag.SeverityError, "WS-SCHEMA-006", "team/people/bob.yaml", 0},
			{diag.SeverityWarn, "WS-LIMIT-005", "team/people/bob.yaml", 0},
			{diag.SeverityError, "WS-DATE-002", "portfolio/b1/overview.md", 4},
			{diag.SeverityWarn, "WS-LIMIT-002", "portfolio/b1/status.md", 0},
			{diag.SeverityWarn, "WS-LIMIT-003", "portfolio/b1/status.md", 0},
			{diag.SeverityError, "WS-ADR-004", "decisions/0001-a.md", 0},
			{diag.SeverityError, "WS-ARCHIVE-003", "archive/old.md", 0},
			{diag.SeverityError, "WS-REF-001", "references/team/bad.pdf", 0},
			{diag.SeverityError, "WS-DIAG-002", "portfolio/b1/design/diagrams/arch_v2.drawio", 0},
			{diag.SeverityError, "WS-DIAG-003", "portfolio/b1/design/diagrams/arch_v2.drawio", 0},
			{diag.SeverityError, "WS-ISSUE-004", "issues/ISS-00001.md", 0},
			{diag.SeverityError, "WS-SCHEMA-006", "issues/ISS-00001.md", 0},
		}
		for _, chk := range checks {
			if !hasDiagCode(diags, chk.sev, chk.code, chk.file, chk.line) {
				t.Errorf("missing expected diagnostic (%s %s %s line=%d); got:\n%v", chk.sev, chk.code, chk.file, chk.line, diags)
			}
		}
	})

	t.Run("degraded mode without team or portfolio", func(t *testing.T) {
		root := t.TempDir()
		cfgYAML := `schema_version: 1
min_cli_version: "0.1.0"
workspace:
  name: 单项目
  root_scope: project
  root_scope_label: 项目级
modules:
  archive: true
  references: true
  decisions: true
  issues: true
  team: false
  portfolio: false
  projects: false
  diagrams: true
governance:
  required_docs: ["00-charter.md"]
  scan_dirs: ["docs"]
enums:
  source_types:
    - { id: meeting, label: 会议纪要 }
`
		writeTestFile(t, root, ".ws.yaml", cfgYAML)
		writeTestFile(t, root, "00-charter.md", "---\ntitle: 章程\nsummary: 职责\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\n---\n")
		writeTestFile(t, root, "issues/ISS-00001.md", "---\nid: ISS-00001\ntitle: 事项\nissue_status: open\npriority: P1\nscope: project\nowner: zhang-san\nparticipants: [li-si]\ncreated: 2026-12-01\nupdated: 2026-12-01\ndue: null\nnext_check: 2026-12-08\ndone_when: 完成\n---\n## 进展日志\n\n### 2026-12-01\n\n- init\n")
		writeTestFile(t, root, "decisions/0001-arch.md", "---\nid: \"0001\"\ntitle: 架构\nsummary: ok\ndecision_status: accepted\ndate: 2026-12-01\nscope: project\nsupersedes: []\nsuperseded_by: \"\"\n---\n")

		cfg, err := config.Load(root, "0.1.0")
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		ws, err := LoadWorkspace(cfg, today, col)
		if err != nil {
			t.Fatal(err)
		}
		if col.HasErrors() {
			t.Fatalf("expected 0 errors in degraded mode, got: %v", col.Errors())
		}
		if len(ws.Issues) != 1 || len(ws.Decisions) != 1 {
			t.Fatalf("unexpected degraded counts: issues=%d decisions=%d", len(ws.Issues), len(ws.Decisions))
		}
	})

	t.Run("unknown frontmatter field reports WS-SCHEMA-007 with line number", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, root, ".ws.yaml", baseTeamConfigYAML())
		writeTestFile(t, root, "00-charter.md", "---\ntitle: 章程\nsummary: 职责\nupdated: 2026-12-01\nnext_reivew: 2027-01-01\nnext_review: 2027-01-01\nchange_note: init\n---\n")
		writeTestFile(t, root, "team/people/alice.yaml", "id: alice\nname: 张三\nrole: leader\nblocks: [b1]\nstatus: active\nupdated: 2026-12-01\nextra_person_key: foo\n")
		writeTestFile(t, root, "portfolio/b1/README.md", "# b1\n")
		writeTestFile(t, root, "portfolio/b1/overview.md", "---\ntitle: 综述\nsummary: 综述\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\n---\n")
		writeTestFile(t, root, "portfolio/b1/status.md", "---\nblock: b1\nname: 方向一\nowner: alice\nlifecycle: active\nstage: 推进\nhealth: 正常\nfocus: 交付\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\nmilestones: []\n---\n")

		cfg, err := config.Load(root, "0.1.0")
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		if _, err := LoadWorkspace(cfg, today, col); err != nil {
			t.Fatal(err)
		}
		diags := col.Errors()
		if !hasDiagCode(diags, diag.SeverityError, "WS-SCHEMA-007", "00-charter.md", 5) {
			t.Errorf("expected WS-SCHEMA-007 on 00-charter.md line 5, got: %v", diags)
		}
		if !hasDiagCode(diags, diag.SeverityError, "WS-SCHEMA-007", "team/people/alice.yaml", 7) {
			t.Errorf("expected WS-SCHEMA-007 on team/people/alice.yaml line 7, got: %v", diags)
		}
	})
}
