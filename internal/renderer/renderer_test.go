package renderer

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/validator"
)

func TestADRRelationshipsAndCustomMountExport(t *testing.T) {
	const mountPath = "handbook/decisions-adr"
	cfg := &config.Config{Root: t.TempDir(), Layers: []config.LayerMount{{ID: "adr", Path: mountPath, Title: "架构决策"}}}
	date := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	ws := &model.Workspace{Decisions: []model.Decision{
		{ID: "0001", Title: "Old", Summary: "First", DecisionStatus: "superseded", HasDate: true, Date: date, Path: mountPath + "/0001-old.md", SupersededBy: "0002-new.md"},
		{ID: "0002", Title: "New", Summary: "Second | summary", DecisionStatus: "accepted", HasDate: true, Date: date, Path: mountPath + "/0002-new.md", Supersedes: []string{"0001-old.md", "0003-other.md"}},
		{ID: "0003", Title: "Other", Summary: "Third", DecisionStatus: "accepted", HasDate: true, Date: date, Path: mountPath + "/0003-other.md"},
	}}
	if err := os.MkdirAll(filepath.Join(cfg.Root, mountPath), 0755); err != nil {
		t.Fatal(err)
	}
	for _, d := range ws.Decisions {
		if err := os.WriteFile(filepath.Join(cfg.Root, d.Path), []byte("# "+d.Title+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	view := RenderDecisions(cfg, ws, false)
	for _, want := range []string{
		"| 编号 | 文档 | 状态 | 日期 | 取代关系 | 摘要 |",
		"| 0001 | [Old](" + mountPath + "/0001-old.md) | superseded | 2026-12-12 | 被 0002-new.md 取代 | First |",
		`| 取代 0001-old.md, 0003-other.md | Second \| summary |`,
		"| - | Third |",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("ADR view missing %q:\n%s", want, view)
		}
	}
	const index = mountPath + "/INDEX.md"
	if paths := validator.GeneratedPaths(cfg, nil); !paths[index] || paths["docs/adr/INDEX.md"] {
		t.Errorf("generated paths do not use the configured ADR mount: %v", paths)
	}
	out := t.TempDir()
	if err := ExportAll(cfg, ws, out, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, index))
	if err != nil {
		t.Fatal(err)
	}
	uri := (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(cfg.Root, ws.Decisions[0].Path))}).String()
	if !strings.Contains(string(data), "[Old]("+uri+")") || !strings.Contains(string(data), "被 0002-new.md 取代") {
		t.Errorf("unexpected export:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(out, "docs/adr/INDEX.md")); !os.IsNotExist(err) {
		t.Errorf("unexpected default ADR export path: %v", err)
	}
	if err := ExportAll(cfg, ws, out, true); err != nil {
		t.Fatal(err)
	}
}

func sampleConfigAndWorkspace(t *testing.T) (*config.Config, *model.Workspace) {
	t.Helper()
	root := t.TempDir()
	cfgYAML := `schema_version: 1
min_cli_version: "0.1.0"
workspace:
  name: 示例工作区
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
portfolio:
  blocks: [b1]
weekly:
  progress_heading_pattern: "^## 一 当前进展"
  header_note: "示例提示。"
enums:
  roles:
    - { id: leader, label: 负责人 }
    - { id: dev, label: 研发 }
  also_roles:
    - { id: tl, label: 技术负责人 }
  duties: [安全接口人]
  health: [正常]
  milestone_status: [未开始, 进行中, 已达成]
  milestone_closed: [已达成]
  project_types: [交付]
  project_status: [推进中, 已交付]
  project_closed: [已交付]
  source_types:
    - { id: meeting, label: 会议纪要 }
`
	if err := os.WriteFile(filepath.Join(root, ".ws.yaml"), []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "00-charter.md"), []byte("# charter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(root, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	today := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	dFuture := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	dReview := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

	ws := &model.Workspace{
		Today: today,
		People: []model.Person{
			{ID: "zhang-san", Name: "张三", Role: "leader", Blocks: []string{"b1"}, Duties: []string{"安全接口人"}, Status: "active", Updated: d1, HasUpdated: true},
			{ID: "li-si", Name: "李四", Role: "dev", Scope: "team", Status: "active", Updated: d1, HasUpdated: true},
		},
		Blocks: []model.Block{
			{
				Block: "b1", Name: "方向一", Owner: "zhang-san", Lifecycle: "active", Stage: "交付", Health: "正常", Focus: "上线",
				Updated: d1, HasUpdated: true, NextReview: dReview, HasNextReview: true, ChangeNote: "ok", Path: "portfolio/b1/status.md", Page: "b1/INDEX.md",
				Body: "\n## 一 当前进展\n\n- 完成联调\n",
				Milestones: []model.Milestone{
					{Name: "M1", Due: dFuture, HasDue: true, DoneWhen: "验收", Status: "进行中"},
				},
			},
		},
		GovPages: []model.DocPage{
			{Path: "00-charter.md", Title: "章程", Summary: "定位", DocStatus: "active", Updated: d1, HasUpdated: true, NextReview: dReview, HasNextReview: true, ChangeNote: "init", Name: "章程"},
		},
		DocPages: []model.DocPage{
			{
				Path: "portfolio/b1/projects/p1/README.md", Rel: "projects/p1/README.md", Block: "b1", Kind: "客户项目",
				Title: "项目P1", DocStatus: "active", Updated: d1, HasUpdated: true, NextReview: dReview, HasNextReview: true, ChangeNote: "ok",
				Project: "客户甲", Direction: "b1", Type: "交付", ProjectStatus: "推进中", Owners: []string{"zhang-san"}, Due: &dFuture, DueNote: "验收",
			},
		},
		Decisions: []model.Decision{
			{ID: "0001", Title: "结构", Summary: "采用分层", DecisionStatus: "accepted", Date: d1, HasDate: true, Scope: "team", Path: "decisions/0001-arch.md"},
		},
		Issues: []model.Issue{
			{
				ID: "ISS-00001", Title: "跟进接入", IssueStatus: "open", Priority: "P1", Scope: "team",
				Owner: "zhang-san", Participants: []string{"li-si"}, Created: d1, HasCreated: true, Updated: d1, HasUpdated: true,
				NextCheck: &dFuture, DoneWhen: "完成", Path: "issues/ISS-00001.md",
				Body: "# ISS-00001 跟进接入\n",
				Logs: []model.IssueLogEntry{{Date: d1, Bullets: []string{"- 启动"}}},
			},
		},
	}
	return cfg, ws
}

func TestRenderViewsAndExport(t *testing.T) {
	cfg, ws := sampleConfigAndWorkspace(t)

	if pid, ok := ResolvePersonID("张三", ws.People); !ok || pid != "zhang-san" {
		t.Fatalf("ResolvePersonID failed: %q %v", pid, ok)
	}
	if idx := RenderCatalog(cfg, ws, ""); !strings.Contains(idx, "方向一") || !strings.Contains(idx, "ISS-00001") {
		t.Fatalf("RenderCatalog missing content:\n%s", idx)
	}
	if ov := RenderOverview(cfg, ws, false); !strings.Contains(ov, "方向一") || !strings.Contains(ov, "1 人") {
		t.Fatalf("RenderOverview missing content:\n%s", ov)
	}
	if ms := RenderMilestones(cfg, ws); !strings.Contains(ms, "M1") || !strings.Contains(ms, "客户甲") {
		t.Fatalf("RenderMilestones missing content:\n%s", ms)
	}
	if eng := RenderEngagements(cfg, ws); !strings.Contains(eng, "客户甲") {
		t.Fatalf("RenderEngagements missing content:\n%s", eng)
	}
	if tm := RenderTeam(cfg, ws, false); !strings.Contains(tm, "张三") || !strings.Contains(tm, "安全接口人") {
		t.Fatalf("RenderTeam missing content:\n%s", tm)
	}
	csvOut := RenderCSV(ws.People)
	if !strings.HasPrefix(csvOut, "\ufeffid,name,role") || !strings.Contains(csvOut, "zhang-san,张三") {
		t.Fatalf("RenderCSV mismatch:\n%q", csvOut)
	}
	if dec := RenderDecisions(cfg, ws, false); !strings.Contains(dec, "0001") {
		t.Fatalf("RenderDecisions missing content:\n%s", dec)
	}
	if st := RenderStatus(cfg, ws); !strings.Contains(st, "活跃重点事项") || !strings.Contains(st, "复核排期") {
		t.Fatalf("RenderStatus missing content:\n%s", st)
	}
	if iss := RenderIssues(cfg, ws, IssueFilter{Member: "li-si"}); !strings.Contains(iss, "参与") || !strings.Contains(iss, "ISS-00001") {
		t.Fatalf("RenderIssues member filter mismatch:\n%s", iss)
	}
	if bm := RenderIssuesByMember(cfg, ws, false, false); !strings.Contains(bm, "张三") || !strings.Contains(bm, "李四") {
		t.Fatalf("RenderIssuesByMember mismatch:\n%s", bm)
	}
	wd := RenderWeeklyDraft(cfg, ws, []diag.Diagnostic{{Severity: diag.SeverityWarn, Code: "WS-LIMIT-001", File: "x.md", Message: "test warn"}}, ws.Today)
	if !strings.Contains(wd, "示例提示。") || !strings.Contains(wd, "完成联调") || !strings.Contains(wd, "启动") {
		t.Fatalf("RenderWeeklyDraft mismatch:\n%s", wd)
	}

	// Ensure outside-repo rejects inside path
	inside := filepath.Join(cfg.Root, "out")
	if _, err := EnsureOutsideRepo(cfg.Root, inside, "--out"); err == nil {
		t.Fatal("expected EnsureOutsideRepo to reject in-repo path")
	}
	outDir := t.TempDir()
	if err := ExportAll(cfg, ws, outDir, false); err != nil {
		t.Fatalf("ExportAll write failed: %v", err)
	}
	if err := ExportAll(cfg, ws, outDir, true); err != nil {
		t.Fatalf("ExportAll check failed: %v", err)
	}
	// Check STATUS.md has file:// link to 00-charter.md
	statusBytes, err := os.ReadFile(filepath.Join(outDir, "STATUS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(statusBytes), "file://") {
		t.Fatalf("expected file:// absolutized link in exported STATUS.md:\n%s", string(statusBytes))
	}
}
