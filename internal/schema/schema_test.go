package schema

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
)

func testTeamConfig() *config.Config {
	return &config.Config{
		Workspace: config.WorkspaceMeta{
			Name:           "测试工作区",
			RootScope:      "team",
			RootScopeLabel: "团队级",
		},
		Modules: config.ModulesConfig{
			Archive:    true,
			References: true,
			Decisions:  true,
			Issues:     true,
			Team:       true,
			Portfolio:  true,
			Projects:   true,
			Diagrams:   true,
		},
		Portfolio: config.PortfolioConfig{
			Blocks: []string{"ai-workflow", "cloud-db"},
		},
		Enums: config.EnumsConfig{
			Roles: []config.IDLabel{
				{ID: "leader", Label: "负责人"},
				{ID: "dev", Label: "研发"},
			},
			AlsoRoles: []config.IDLabel{
				{ID: "tl", Label: "技术负责人"},
			},
			Tags:            []string{"ai", "db"},
			Duties:          []string{"安全接口人"},
			Health:          []string{"正常", "关注"},
			MilestoneStatus: []string{"未开始", "进行中", "已达成"},
			ProjectTypes:    []string{"交付", "调研"},
			ProjectStatus:   []string{"待启动", "推进中", "已交付"},
			SourceTypes: []config.IDLabel{
				{ID: "meeting", Label: "会议纪要"},
				{ID: "review", Label: "评审意见"},
			},
		},
	}
}

func hasDiag(diags []diag.Diagnostic, code string, line int) bool {
	for _, d := range diags {
		if d.Code == code && (line == 0 || d.Line == line) {
			return true
		}
	}
	return false
}

func TestRegistryAndResolution(t *testing.T) {
	entities := Entities()
	if len(entities) < 2 {
		t.Fatalf("expected at least 2 entities registered, got %d", len(entities))
	}
	if !HasEntity("reference") || !HasEntity("issue") || HasEntity("does-not-exist") {
		t.Fatalf("unexpected HasEntity behavior")
	}

	rawBytes, err := ResolvedJSON("reference", testTeamConfig(), true)
	if err != nil {
		t.Fatalf("ResolvedJSON raw failed: %v", err)
	}
	if !strings.Contains(string(rawBytes), "x-ws-enum") {
		t.Fatalf("expected raw schema to retain x-ws-enum, got:\n%s", string(rawBytes))
	}

	resolvedBytes, err := ResolvedJSON("reference", testTeamConfig(), false)
	if err != nil {
		t.Fatalf("ResolvedJSON hydrated failed: %v", err)
	}
	if strings.Contains(string(resolvedBytes), "x-ws-") {
		t.Fatalf("expected hydrated schema to strip internal x-ws-* keys, got:\n%s", string(resolvedBytes))
	}
	var parsed map[string]any
	if err := json.Unmarshal(resolvedBytes, &parsed); err != nil {
		t.Fatalf("hydrated schema is not valid JSON: %v", err)
	}
	props := parsed["properties"].(map[string]any)
	st := props["source_type"].(map[string]any)
	enumSlice, ok := st["enum"].([]any)
	if !ok || len(enumSlice) != 2 || enumSlice[0] != "meeting" {
		t.Fatalf("expected hydrated source_type enum [meeting review], got %v", st["enum"])
	}
}

func TestYAMLBridgeNodeToValueAndPositions(t *testing.T) {
	src := "---\nid: \"0001\"\ncount: 42\nflag: true\ndate: 2026-12-03\nitems:\n  - alpha\n  - beta\n---\n"
	doc, hasFM, err := frontmatter.Split(src)
	if err != nil || !hasFM {
		t.Fatalf("Split failed: hasFM=%v err=%v", hasFM, err)
	}
	val, ok := NodeToValue(doc.Root).(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %T", NodeToValue(doc.Root))
	}
	if _, isStr := val["id"].(string); !isStr {
		t.Fatalf("expected quoted id as string, got %T", val["id"])
	}
	if _, isInt := val["count"].(int64); !isInt {
		t.Fatalf("expected count as int64, got %T", val["count"])
	}
	if dStr, isStr := val["date"].(string); !isStr || dStr != "2026-12-03" {
		t.Fatalf("expected bare date as string 2026-12-03, got %T (%v)", val["date"], val["date"])
	}
	ln, cn := PosByPath(doc.Root, []string{"items", "1"})
	if ln != 8 || cn <= 0 {
		t.Fatalf("expected items[1] at line 8, got (%d, %d)", ln, cn)
	}
	kln, kcn := KeyPosByPath(doc.Root, nil, "date")
	if kln != 5 || kcn != 1 {
		t.Fatalf("expected key date at (5,1), got (%d,%d)", kln, kcn)
	}
}

func TestValidateReferenceAndIssue(t *testing.T) {
	cfg := testTeamConfig()
	set := NewSet(cfg)

	t.Run("valid reference passes", func(t *testing.T) {
		src := "---\ntitle: 纪要\nsummary: 核心结论\nsource_type: meeting\nsource_date: 2026-12-01\nsource_origin: 内部会议\ncaptured_on: 2026-12-02\nscope: ai-workflow\n---\n"
		doc, _, err := frontmatter.Split(src)
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		if ok := set.Validate("reference", doc, "references/ai-workflow/2026-12-01-note.md", col); !ok || col.HasErrors() {
			t.Fatalf("expected valid reference, got errors: %v", col.Errors())
		}
	})

	t.Run("reference catches deprecated, quoted date, dynamic enum, unknown field without duplicates", func(t *testing.T) {
		src := "---\ntitle: 纪要\nsummary: 核心结论\nsource_type: unknown_type\nsource_date: \"2026-12-01\"\nsource_origin: 内部会议\ncaptured_on: 2026-12-02\nscope: bad-scope\nstatus: active\nextra_typo: foo\n---\n"
		doc, _, err := frontmatter.Split(src)
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		ok := set.Validate("reference", doc, "references/team/2026-12-01-note.md", col)
		if ok || !col.HasErrors() {
			t.Fatalf("expected validation errors")
		}
		errs := col.Errors()
		if !hasDiag(errs, "WS-SCHEMA-003", 4) {
			t.Errorf("expected WS-SCHEMA-003 on line 4 (source_type), got %v", errs)
		}
		if !hasDiag(errs, "WS-DATE-002", 5) {
			t.Errorf("expected WS-DATE-002 on line 5 (quoted source_date), got %v", errs)
		}
		if !hasDiag(errs, "WS-REF-002", 8) {
			t.Errorf("expected WS-REF-002 on line 8 (scope), got %v", errs)
		}
		if !hasDiag(errs, "WS-SCHEMA-002", 9) {
			t.Errorf("expected WS-SCHEMA-002 on line 9 (deprecated status), got %v", errs)
		}
		if !hasDiag(errs, "WS-SCHEMA-007", 10) {
			t.Errorf("expected WS-SCHEMA-007 on line 10 (unknown extra_typo), got %v", errs)
		}
		// Ensure deprecated field 'status' is NOT double-reported as WS-SCHEMA-007
		for _, d := range errs {
			if d.Code == "WS-SCHEMA-007" && d.Line == 9 {
				t.Errorf("deprecated field status was double-reported as WS-SCHEMA-007: %v", d)
			}
			if (d.Code == "WS-SCHEMA-003" || d.Code == "WS-SCHEMA-001") && d.Line == 5 {
				t.Errorf("quoted date was double-reported as %s on line 5: %v", d.Code, d)
			}
		}
	})

	t.Run("issue valid with nullable due and next_check", func(t *testing.T) {
		src := "---\nid: ISS-00001\ntitle: 事项\nissue_status: done\npriority: P1\nscope: team\nowner: alice\nparticipants: [bob]\ncreated: 2026-12-01\nupdated: 2026-12-02\ndue: null\nnext_check: null\ndone_when: 完成\nrelated: []\n---\n"
		doc, _, err := frontmatter.Split(src)
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		if ok := set.Validate("issue", doc, "issues/ISS-00001.md", col); !ok || col.HasErrors() {
			t.Fatalf("expected valid issue, got errors: %v", col.Errors())
		}
	})

	t.Run("issue catches missing required, invalid enum, quoted nullable date, unknown field", func(t *testing.T) {
		src := "---\nid: ISS-00001\ntitle: \"   \"\nissue_status: invalid\npriority: P1\nscope: team\nowner: alice\ncreated: 2026-12-01\nupdated: 2026-12-02\ndue: \"2026-12-10\"\nnext_check: null\nextra_field: 1\n---\n"
		doc, _, err := frontmatter.Split(src)
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		ok := set.Validate("issue", doc, "issues/ISS-00001.md", col)
		if ok {
			t.Fatalf("expected failure")
		}
		errs := col.Errors()
		if !hasDiag(errs, "WS-SCHEMA-001", 0) {
			t.Errorf("expected WS-SCHEMA-001 for missing done_when, got %v", errs)
		}
		if !hasDiag(errs, "WS-SCHEMA-003", 3) {
			t.Errorf("expected WS-SCHEMA-003 on line 3 (blank title), got %v", errs)
		}
		if !hasDiag(errs, "WS-SCHEMA-003", 4) {
			t.Errorf("expected WS-SCHEMA-003 on line 4 (invalid issue_status), got %v", errs)
		}
		if !hasDiag(errs, "WS-DATE-002", 10) {
			t.Errorf("expected WS-DATE-002 on line 10 (quoted due), got %v", errs)
		}
		if !hasDiag(errs, "WS-SCHEMA-007", 12) {
			t.Errorf("expected WS-SCHEMA-007 on line 12 (extra_field), got %v", errs)
		}
	})
}

func TestRenderListAndMarkdown(t *testing.T) {
	listOut, err := RenderList("md")
	if err != nil {
		t.Fatalf("RenderList md failed: %v", err)
	}
	if !strings.Contains(listOut, "reference") || !strings.Contains(listOut, "issue") {
		t.Fatalf("expected reference and issue in RenderList, got:\n%s", listOut)
	}
	mdOut, err := RenderMarkdown("issue", testTeamConfig(), false)
	if err != nil {
		t.Fatalf("RenderMarkdown issue failed: %v", err)
	}
	if !strings.Contains(mdOut, "issue_status") || !strings.Contains(mdOut, "ai-workflow") {
		t.Fatalf("expected hydrated issue fields in RenderMarkdown, got:\n%s", mdOut)
	}
}

func TestValidateRemainingSixEntities(t *testing.T) {
	cfg := testTeamConfig()
	set := NewSet(cfg)

	t.Run("doc valid and errors", func(t *testing.T) {
		okDoc, _, _ := frontmatter.Split("---\ntitle: 文档\nsummary: 说明\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\n---\n")
		col := diag.NewCollector()
		if !set.Validate("doc", okDoc, "docs/a.md", col) || col.HasErrors() {
			t.Fatalf("expected valid doc, got %v", col.Errors())
		}

		badDoc, _, _ := frontmatter.Split("---\ntitle: 文档\nsummary: 说明\nstatus: active\nupdated: \"2026-12-01\"\nnext_review: 2027-01-01\nchange_note: init\ntypo_key: x\n---\n")
		colBad := diag.NewCollector()
		if set.Validate("doc", badDoc, "docs/b.md", colBad) {
			t.Fatalf("expected errors on bad doc")
		}
		errs := colBad.Errors()
		if !hasDiag(errs, "WS-SCHEMA-002", 4) || !hasDiag(errs, "WS-DATE-002", 5) || !hasDiag(errs, "WS-SCHEMA-007", 8) {
			t.Fatalf("unexpected doc errors: %v", errs)
		}
	})

	t.Run("project valid and errors", func(t *testing.T) {
		okProj, _, _ := frontmatter.Split("---\ntitle: 客户项目\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\nproject: 示例客户\ndirection: ai-workflow\ntype: 交付\nproject_status: 推进中\nowners: [alice]\ndue: null\ndue_note: 待定\n---\n")
		col := diag.NewCollector()
		if !set.Validate("project", okProj, "portfolio/ai-workflow/projects/p1/README.md", col) || col.HasErrors() {
			t.Fatalf("expected valid project, got %v", col.Errors())
		}

		badProj, _, _ := frontmatter.Split("---\ntitle: 客户项目\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\nproject: 示例客户\ndirection: unknown-dir\ntype: 交付\nproject_status: bad\nowners: []\ndue: \"2026-12-10\"\ndue_note: 待定\n---\n")
		colBad := diag.NewCollector()
		set.Validate("project", badProj, "portfolio/ai-workflow/projects/p1/README.md", colBad)
		errs := colBad.Errors()
		if !hasDiag(errs, "WS-SCHEMA-006", 7) || !hasDiag(errs, "WS-SCHEMA-003", 9) || !hasDiag(errs, "WS-SCHEMA-003", 10) || !hasDiag(errs, "WS-DATE-002", 11) {
			t.Fatalf("unexpected project errors: %v", errs)
		}
	})

	t.Run("block-status nested milestone line numbers", func(t *testing.T) {
		src := "---\nblock: ai-workflow\nname: 智能体\nowner: alice\nlifecycle: active\nstage: 推进\nhealth: 正常\nfocus: 交付\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\nmilestones:\n  - name: M1\n    due: \"2026-12-20\"\n    done_when: ok\n    status: bad-ms\n    unknown_ms_key: 1\n---\n"
		doc, _, _ := frontmatter.Split(src)
		col := diag.NewCollector()
		set.Validate("block-status", doc, "portfolio/ai-workflow/status.md", col)
		errs := col.Errors()
		if !hasDiag(errs, "WS-DATE-002", 14) {
			t.Errorf("expected WS-DATE-002 on line 14 (nested milestone due), got %v", errs)
		}
		if !hasDiag(errs, "WS-SCHEMA-003", 16) {
			t.Errorf("expected WS-SCHEMA-003 on line 16 (nested milestone status), got %v", errs)
		}
		if !hasDiag(errs, "WS-SCHEMA-007", 17) {
			t.Errorf("expected WS-SCHEMA-007 on line 17 (nested milestone unknown key), got %v", errs)
		}
	})

	t.Run("decision unquoted id and deprecated next_review", func(t *testing.T) {
		src := "---\nid: 0001\ntitle: 决策\nsummary: 摘要\ndecision_status: accepted\ndate: 2026-12-01\nscope: bad-scope\nsupersedes: []\nsuperseded_by: \"\"\nnext_review: 2027-01-01\n---\n"
		doc, _, _ := frontmatter.Split(src)
		col := diag.NewCollector()
		set.Validate("decision", doc, "decisions/0001-a.md", col)
		errs := col.Errors()
		if !hasDiag(errs, "WS-ADR-001", 2) || !hasDiag(errs, "WS-ADR-002", 7) || !hasDiag(errs, "WS-ADR-003", 10) {
			t.Fatalf("unexpected decision errors: %v", errs)
		}
	})

	t.Run("archive if/then superseded_by and doc_status", func(t *testing.T) {
		src := "---\ntitle: 归档\ndoc_status: superseded\narchived_on: 2026-12-01\nreason: 过期\n---\n"
		doc, _, _ := frontmatter.Split(src)
		col := diag.NewCollector()
		set.Validate("archive", doc, "archive/old.md", col)
		if !hasDiag(col.Errors(), "WS-ARCHIVE-002", 0) {
			t.Fatalf("expected WS-ARCHIVE-002 when superseded lacks superseded_by, got %v", col.Errors())
		}

		src2 := "---\ntitle: 归档\ndoc_status: active\narchived_on: 2026-12-01\nreason: 过期\n---\n"
		doc2, _, _ := frontmatter.Split(src2)
		col2 := diag.NewCollector()
		set.Validate("archive", doc2, "archive/old2.md", col2)
		if !hasDiag(col2.Errors(), "WS-ARCHIVE-001", 3) {
			t.Fatalf("expected WS-ARCHIVE-001 on line 3, got %v", col2.Errors())
		}
	})

	t.Run("person degraded mode without portfolio allows arbitrary blocks", func(t *testing.T) {
		degradedCfg := testTeamConfig()
		degradedCfg.Modules.Portfolio = false
		degradedSet := NewSet(degradedCfg)
		doc, err := frontmatter.ParseYAMLMapping("id: alice\nname: 张三\nrole: leader\nblocks: [any-dir]\nstatus: active\nupdated: 2026-12-01\n")
		if err != nil {
			t.Fatal(err)
		}
		col := diag.NewCollector()
		if !degradedSet.Validate("person", doc, "team/people/alice.yaml", col) || col.HasErrors() {
			t.Fatalf("expected degraded person validation to pass, got %v", col.Errors())
		}
	})
}
