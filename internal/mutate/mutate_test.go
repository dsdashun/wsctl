package mutate

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/dsdashun/wsctl/internal/loader"
	"github.com/dsdashun/wsctl/internal/model"
)

func setupMutateRepo(t *testing.T) (*config.Config, *model.Workspace, time.Time) {
	t.Helper()
	root := t.TempDir()
	cfgYAML := `schema_version: 1
min_cli_version: "0.1.0"
workspace:
  name: 测试
  root_scope: team
  root_scope_label: 团队级
modules:
  issues: true
  team: true
  portfolio: true
  projects: true
rules:
  no_frontmatter_globs:
    - "portfolio/*/README.md"
portfolio:
  blocks: [b1]
enums:
  roles:
    - { id: leader, label: 负责人 }
    - { id: dev, label: 研发 }
  health: [正常]
  milestone_status: [未开始]
  milestone_closed: []
  project_types: [交付]
  project_status: [推进中]
  project_closed: []
`
	writeF := func(rel, content string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeF(".ws.yaml", cfgYAML)
	writeF("00-charter.md", "---\ntitle: 章程\nsummary: 职责\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\n---\n\n## 变更记录\n\n| 日期 | 变更 | 依据 |\n|---|---|---|\n| 2026-12-01 | init | init |\n")
	writeF("team/people/zhang-san.yaml", "id: zhang-san\nname: 张三\nrole: leader\nblocks: [b1]\nstatus: active\nupdated: 2026-12-01\n")
	writeF("team/people/li-si.yaml", "id: li-si\nname: 李四\nrole: dev\nblocks: [b1]\nstatus: active\nupdated: 2026-12-01\n")
	writeF("portfolio/b1/README.md", "# b1\n")
	writeF("portfolio/b1/overview.md", "---\ntitle: 综述\nsummary: 综述\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\n---\n")
	writeF("portfolio/b1/status.md", "---\nblock: b1\nname: 方向一\nowner: zhang-san\nlifecycle: active\nstage: 推进\nhealth: 正常\nfocus: 交付\nupdated: 2026-12-01\nnext_review: 2027-01-01\nchange_note: init\nmilestones: []\n---\n")

	today := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	cfg, err := config.Load(root, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	col := diag.NewCollector()
	ws, err := loader.LoadWorkspace(cfg, today, col)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, ws, today
}

func TestNormalizeAndPrependLog(t *testing.T) {
	if id, ok := NormalizeIssueID("1"); !ok || id != "ISS-00001" {
		t.Fatalf("NormalizeIssueID(1) = %q %v", id, ok)
	}
	if id, ok := NormalizeIssueID("iss-12"); !ok || id != "ISS-00012" {
		t.Fatalf("NormalizeIssueID(iss-12) = %q %v", id, ok)
	}
	if _, ok := NormalizeIssueID("bad"); ok {
		t.Fatal("expected NormalizeIssueID(bad) false")
	}

	d1 := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	body := "\n# ISS-00001 标题\n\n## 背景与目标\n\nbg\n\n## 进展日志\n\n### 2026-12-02\n\n- first\n"
	sameDay := PrependIssueLog(body, d1, "second")
	idxSecond := strings.Index(sameDay, "- second")
	idxFirst := strings.Index(sameDay, "- first")
	if idxSecond < 0 || idxFirst < 0 || idxSecond > idxFirst {
		t.Fatalf("expected second before first on same day:\n%s", sameDay)
	}
	nextDay := PrependIssueLog(sameDay, d2, "third")
	if strings.Index(nextDay, "### 2026-12-03") > strings.Index(nextDay, "### 2026-12-02") {
		t.Fatalf("expected newer date block on top:\n%s", nextDay)
	}
}

func TestIssueNewAndLogLifecycle(t *testing.T) {
	cfg, ws, today := setupMutateRepo(t)
	res, err := IssueNew(cfg, ws, today, NewIssueOpts{
		Title:        "测试事项",
		Scope:        "b1",
		Owner:        "张三",
		Participants: []string{"张三", "李四", "li-si"},
		DoneWhen:     "完成验收",
		Priority:     "P0",
		Status:       "open",
		Related:      []string{"00-charter.md"},
	})
	if err != nil {
		t.Fatalf("IssueNew failed: %v", err)
	}
	if res.ID != "ISS-00001" {
		t.Fatalf("expected ISS-00001, got %s", res.ID)
	}
	issPath := filepath.Join(cfg.Root, "issues", "ISS-00001.md")
	raw, err := os.ReadFile(issPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, hasFM, err := frontmatter.Split(string(raw))
	if err != nil || !hasFM {
		t.Fatal("written issue invalid frontmatter")
	}
	ncNode, _ := doc.Node("next_check")
	if nc, isNull, kind := frontmatter.ParseBareDate(ncNode, true); kind != frontmatter.DateOK || isNull || nc.Format("2006-01-02") != "2026-12-09" {
		t.Fatalf("expected default next_check 2026-12-09 bare date, got %v %v %v", nc, isNull, kind)
	}
	parts, _, _ := doc.StringSlice("participants")
	if len(parts) != 1 || parts[0] != "li-si" {
		t.Fatalf("expected deduped participants [li-si], got %v", parts)
	}

	// Reload workspace & run IssueLog state transitions
	col := diag.NewCollector()
	ws, _ = loader.LoadWorkspace(cfg, today, col)
	if col.HasErrors() {
		t.Fatalf("reloaded workspace has errors: %v", col.Errors())
	}

	// Atomic rejection on bad owner
	beforeHash := sha256.Sum256(raw)
	if _, err := IssueLog(cfg, ws, today, LogIssueOpts{IssueID: "1", Message: "bad", HasOwner: true, Owner: "nobody"}); err == nil {
		t.Fatal("expected error for unknown owner")
	}
	afterRaw, _ := os.ReadFile(issPath)
	if sha256.Sum256(afterRaw) != beforeHash {
		t.Fatal("file modified on failed IssueLog")
	}

	// Transition to done -> clears next_check & waiting_on
	if _, err := IssueLog(cfg, ws, today, LogIssueOpts{
		IssueID: "1", Message: "已完成", HasStatus: true, Status: "done",
	}); err != nil {
		t.Fatalf("IssueLog done failed: %v", err)
	}
	rawDone, _ := os.ReadFile(issPath)
	if !strings.Contains(string(rawDone), "[状态：待开始 → 已完成] 已完成") {
		t.Fatalf("missing status prefix:\n%s", string(rawDone))
	}
	docDone, _, _ := frontmatter.Split(string(rawDone))
	ncDone, _ := docDone.Node("next_check")
	if _, isNull, _ := frontmatter.ParseBareDate(ncDone, true); !isNull {
		t.Fatalf("expected null next_check after done")
	}

	// Promote participant to owner -> removes from participants; reopen -> restores next_check
	ws, _ = loader.LoadWorkspace(cfg, today, diag.NewCollector())
	if _, err := IssueLog(cfg, ws, today.AddDate(0, 0, 1), LogIssueOpts{
		IssueID: "ISS-1", Message: "重启", HasStatus: true, Status: "in_progress", HasOwner: true, Owner: "李四",
	}); err != nil {
		t.Fatalf("IssueLog reopen failed: %v", err)
	}
	rawReopen, _ := os.ReadFile(issPath)
	docReopen, _, _ := frontmatter.Split(string(rawReopen))
	if ownerVal, _ := docReopen.String("owner"); ownerVal != "li-si" {
		t.Fatalf("expected owner li-si, got %q", ownerVal)
	}
	if p, exists, _ := docReopen.StringSlice("participants"); exists && len(p) > 0 {
		t.Fatalf("expected promoted owner removed from participants, got %v", p)
	}
	ncReopen, _ := docReopen.Node("next_check")
	if nc, isNull, _ := frontmatter.ParseBareDate(ncReopen, true); isNull || nc.Format("2006-01-02") != "2026-12-10" {
		t.Fatalf("expected next_check 2026-12-10 on reopen, got %v %v", nc, isNull)
	}
}

func TestIssueCommaSeparatedParticipants(t *testing.T) {
	cfg, ws, today := setupMutateRepo(t)
	res, err := IssueNew(cfg, ws, today, NewIssueOpts{
		Title:        "逗号协同人",
		Scope:        "b1",
		Owner:        "张三",
		Participants: []string{"张三, 李四，li-si"},
		DoneWhen:     "完成",
	})
	if err != nil {
		t.Fatalf("IssueNew with comma-separated participants failed: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(cfg.Root, res.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	doc, _, _ := frontmatter.Split(string(raw))
	parts, _, _ := doc.StringSlice("participants")
	if len(parts) != 1 || parts[0] != "li-si" {
		t.Fatalf("expected [li-si], got %v", parts)
	}

	ws, _ = loader.LoadWorkspace(cfg, today, diag.NewCollector())
	if _, err := IssueLog(cfg, ws, today, LogIssueOpts{
		IssueID:            res.ID,
		Message:            "移除协同人",
		RemoveParticipants: []string{"张三，李四"},
	}); err != nil {
		t.Fatalf("IssueLog with comma-separated remove-participants failed: %v", err)
	}
	raw2, _ := os.ReadFile(filepath.Join(cfg.Root, res.RelPath))
	doc2, _, _ := frontmatter.Split(string(raw2))
	if p2, exists, _ := doc2.StringSlice("participants"); exists && len(p2) > 0 {
		t.Fatalf("expected participants cleared, got %v", p2)
	}
}
