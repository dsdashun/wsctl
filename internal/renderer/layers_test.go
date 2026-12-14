package renderer

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/layer"
	"github.com/dsdashun/wsctl/internal/model"
)

func sampleLayerWorkspace() (*config.Config, *model.Workspace) {
	d1 := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

	cfg := &config.Config{
		Root: "/tmp/wsctl-test",
		Layers: []config.LayerMount{
			{ID: "specs", Path: "docs/specs", Title: "规范"},
			{ID: "adr", Path: "docs/adr", Title: "架构决策"},
			{ID: "runbooks", Path: "docs/runbooks", Title: "运行手册"},
			{ID: "plans", Path: "docs/plans", Title: "施工计划"},
			{ID: "archive", Path: "docs/archive", Title: "归档"},
		},
	}

	ws := &model.Workspace{
		LayerDocs: []model.LayerDoc{
			{
				Path: "docs/specs/01-architecture.md", LayerID: "specs", Role: model.LayerActive,
				Title: "架构规范", Summary: "核心契约与边界", Status: "active", Updated: d2,
				Body: "# 架构规范\n\n正文内容。\n",
			},
			{
				Path: "docs/specs/02-draft-spec.md", LayerID: "specs", Role: model.LayerActive,
				Title: "草稿规范", Summary: "待定设计", Status: "draft", Updated: d1,
				BasedOn: []model.DocumentRef{{Path: "docs/specs/01-architecture.md"}},
				Body:    "# 草稿规范\n",
			},
			{
				Path: "docs/specs/03-legacy.md", LayerID: "specs", Role: model.LayerActive,
				Title: "旧版规范", Summary: "已归档旧规范", Status: "archived", Updated: d1,
				Body: "# 旧版规范\n",
			},
			{
				Path: "docs/specs/nested/01-architecture.md", LayerID: "specs", Role: model.LayerActive,
				Title: "嵌套架构", Summary: "同名 slug 测试", Status: "active", Updated: d2,
				Body: "# 嵌套架构\n",
			},
			{
				Path: "docs/adr/0001-initial.md", LayerID: "adr", Role: model.LayerRecord,
				ID: "0001", Title: "初始决策", Summary: "早期方案", Status: "superseded", Updated: d1,
				SupersededBy: "0002-plugin-arch.md",
				Body:         "# ADR-0001\n",
			},
			{
				Path: "docs/adr/0002-plugin-arch.md", LayerID: "adr", Role: model.LayerRecord,
				ID: "0002", Title: "内置插件架构", Summary: "标准 Layer 解耦", Status: "accepted", Updated: d2,
				Supersedes: []string{"0001-initial.md"},
				BasedOn:    []model.DocumentRef{{Path: "docs/specs/01-architecture.md"}},
				Body:       "# ADR-0002\n\n详细结论。\n",
			},
			{
				Path: "docs/runbooks/deploy.md", LayerID: "runbooks", Role: model.LayerActive,
				Title: "发布手册", Summary: "静态二进制发布流程", Status: "active", Updated: d2,
				Body: "# 发布手册\n",
			},
			{
				Path: "docs/runbooks/old-deploy.md", LayerID: "runbooks", Role: model.LayerActive,
				Title: "旧发布手册", Summary: "已停用", Status: "archived", Updated: d1,
				Body: "# 旧发布手册\n",
			},
			{
				Path: "docs/plans/20261210-v1.md", LayerID: "plans", Role: model.LayerRecord,
				Title: "v1 迁移计划", Summary: "已完成", Status: "completed", Created: d1, Updated: d2,
				BasedOn: []model.DocumentRef{{Path: "docs/specs/01-architecture.md"}},
				Body:    "# v1\n",
			},
			{
				Path: "docs/plans/20261214-v3-cli.md", LayerID: "plans", Role: model.LayerRecord,
				Title: "v3 CLI 重构", Summary: "上下文菜单", Status: "active", Created: d2, Updated: d3,
				BasedOn: []model.DocumentRef{{Path: "docs/specs/01-architecture.md"}, {Path: "docs/adr/0002-plugin-arch.md"}},
				Body:    "# v3\n\n施工步骤。\n",
			},
			{
				Path: "docs/archive/2026-notes.md", LayerID: "archive", Role: model.LayerHistorical,
				Title: "历史笔记", Summary: "仅作留痕", Status: "archived", Updated: d1,
				Body: "# 历史笔记\n",
			},
		},
		Drifts: []model.DriftNotice{
			{Plan: "docs/plans/20261214-v3-cli.md", Upstream: "docs/specs/01-architecture.md", Updated: d3},
		},
	}
	return cfg, ws
}

func TestFilterLayerDocs(t *testing.T) {
	_, ws := sampleLayerWorkspace()
	reg := layer.Registry{}

	// 1. Default status filtering per layer
	cases := []struct {
		layerID   string
		filter    LayerListFilter
		wantPaths []string
	}{
		{"specs", LayerListFilter{}, []string{"docs/specs/01-architecture.md", "docs/specs/02-draft-spec.md", "docs/specs/nested/01-architecture.md"}},
		{"specs", LayerListFilter{All: true}, []string{"docs/specs/01-architecture.md", "docs/specs/02-draft-spec.md", "docs/specs/03-legacy.md", "docs/specs/nested/01-architecture.md"}},
		{"specs", LayerListFilter{Statuses: []string{"archived"}, HasStatus: true, All: true}, []string{"docs/specs/03-legacy.md"}},
		{"specs", LayerListFilter{Statuses: []string{"draft", "archived"}, HasStatus: true}, []string{"docs/specs/02-draft-spec.md", "docs/specs/03-legacy.md"}},
		{"specs", LayerListFilter{Query: "嵌套"}, []string{"docs/specs/nested/01-architecture.md"}},
		{"adr", LayerListFilter{}, []string{"docs/adr/0001-initial.md", "docs/adr/0002-plugin-arch.md"}},
		{"adr", LayerListFilter{Query: "0002"}, []string{"docs/adr/0002-plugin-arch.md"}},
		{"runbooks", LayerListFilter{}, []string{"docs/runbooks/deploy.md"}},
		{"plans", LayerListFilter{}, []string{"docs/plans/20261214-v3-cli.md"}},
		{"plans", LayerListFilter{All: true}, []string{"docs/plans/20261210-v1.md", "docs/plans/20261214-v3-cli.md"}},
		{"archive", LayerListFilter{}, []string{"docs/archive/2026-notes.md"}},
	}

	for _, tc := range cases {
		plugin, _ := reg.Lookup(tc.layerID)
		got, err := FilterLayerDocs(plugin.CommandSpec(), layerDocs(ws, tc.layerID), tc.filter)
		if err != nil {
			t.Fatalf("%s filter %+v unexpected err: %v", tc.layerID, tc.filter, err)
		}
		var gotPaths []string
		for _, d := range got {
			gotPaths = append(gotPaths, d.Path)
		}
		if !reflect.DeepEqual(gotPaths, tc.wantPaths) {
			t.Errorf("%s filter %+v = %v, want %v", tc.layerID, tc.filter, gotPaths, tc.wantPaths)
		}
	}

	// 2. Invalid status returns error listing allowed statuses
	specsPlugin, _ := reg.Lookup("specs")
	_, err := FilterLayerDocs(specsPlugin.CommandSpec(), layerDocs(ws, "specs"), LayerListFilter{Statuses: []string{"proposed"}, HasStatus: true})
	if err == nil || !strings.Contains(err.Error(), "active") || !strings.Contains(err.Error(), "draft") || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("expected invalid status error listing allowed statuses, got %v", err)
	}
}

func TestResolveLayerDocAndReferencedBy(t *testing.T) {
	cfg, ws := sampleLayerWorkspace()
	reg := layer.Registry{}

	specsMount, _ := cfg.LayerMount("specs")
	specsPlugin, _ := reg.Lookup("specs")
	specsDocs := layerDocs(ws, "specs")

	// Exact repo-relative path & layer-relative path resolve uniquely even when slug collides
	doc, err := ResolveLayerDoc(specsMount, specsPlugin.CommandSpec(), specsDocs, "docs/specs/01-architecture.md")
	if err != nil || doc.Path != "docs/specs/01-architecture.md" {
		t.Fatalf("exact repo path failed: doc=%+v err=%v", doc, err)
	}
	doc, err = ResolveLayerDoc(specsMount, specsPlugin.CommandSpec(), specsDocs, "nested/01-architecture.md")
	if err != nil || doc.Path != "docs/specs/nested/01-architecture.md" {
		t.Fatalf("layer-relative path failed: doc=%+v err=%v", doc, err)
	}
	// Slug collision triggers ambiguity error with both candidates
	if _, err := ResolveLayerDoc(specsMount, specsPlugin.CommandSpec(), specsDocs, "01-architecture"); err == nil ||
		!strings.Contains(err.Error(), "docs/specs/01-architecture.md") ||
		!strings.Contains(err.Error(), "docs/specs/nested/01-architecture.md") {
		t.Fatalf("expected ambiguity error with candidates, got %v", err)
	}
	// Unique slug & unique prefix
	if doc, err := ResolveLayerDoc(specsMount, specsPlugin.CommandSpec(), specsDocs, "02-draft-spec"); err != nil || doc.Path != "docs/specs/02-draft-spec.md" {
		t.Fatalf("unique slug failed: %+v %v", doc, err)
	}
	if doc, err := ResolveLayerDoc(specsMount, specsPlugin.CommandSpec(), specsDocs, "02-draft"); err != nil || doc.Path != "docs/specs/02-draft-spec.md" {
		t.Fatalf("unique prefix failed: %+v %v", doc, err)
	}
	// Missing target
	if _, err := ResolveLayerDoc(specsMount, specsPlugin.CommandSpec(), specsDocs, "does-not-exist"); err == nil {
		t.Fatal("expected error for missing target")
	}

	// ADR short IDs
	adrMount, _ := cfg.LayerMount("adr")
	adrPlugin, _ := reg.Lookup("adr")
	adrDocs := layerDocs(ws, "adr")
	for _, target := range []string{"2", "02", "0002", "ADR-0002", "adr-2"} {
		d, err := ResolveLayerDoc(adrMount, adrPlugin.CommandSpec(), adrDocs, target)
		if err != nil || d.Path != "docs/adr/0002-plugin-arch.md" {
			t.Fatalf("ADR target %q failed: %+v %v", target, d, err)
		}
	}

	// Plans date prefix
	plansMount, _ := cfg.LayerMount("plans")
	plansPlugin, _ := reg.Lookup("plans")
	plansDocs := layerDocs(ws, "plans")
	if d, err := ResolveLayerDoc(plansMount, plansPlugin.CommandSpec(), plansDocs, "20261214"); err != nil || d.Path != "docs/plans/20261214-v3-cli.md" {
		t.Fatalf("Plan date prefix failed: %+v %v", d, err)
	}

	// ComputeReferencedBy
	refs := ComputeReferencedBy(ws, "docs/specs/01-architecture.md")
	wantRefs := []string{
		"docs/adr/0002-plugin-arch.md",
		"docs/plans/20261210-v1.md",
		"docs/plans/20261214-v3-cli.md",
		"docs/specs/02-draft-spec.md",
	}
	if !reflect.DeepEqual(refs, wantRefs) {
		t.Errorf("ComputeReferencedBy = %v, want %v", refs, wantRefs)
	}
	if emptyRefs := ComputeReferencedBy(ws, "docs/archive/2026-notes.md"); len(emptyRefs) != 0 {
		t.Errorf("expected empty referenced_by, got %v", emptyRefs)
	}
}

func TestRenderLayerListAndShow(t *testing.T) {
	cfg, ws := sampleLayerWorkspace()
	reg := layer.Registry{}

	// 1. Markdown list for adr (6-column with 取代关系) and plans (with drift block)
	adrMount, _ := cfg.LayerMount("adr")
	adrPlugin, _ := reg.Lookup("adr")
	adrMD, err := RenderLayerList(adrMount, adrPlugin.CommandSpec(), ws, LayerListFilter{}, "md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(adrMD, "| 编号 | 文档 | 状态 | 日期 | 取代关系 | 摘要 |") || !strings.Contains(adrMD, "被 0002-plugin-arch.md 取代") {
		t.Errorf("unexpected adr markdown:\n%s", adrMD)
	}

	plansMount, _ := cfg.LayerMount("plans")
	plansPlugin, _ := reg.Lookup("plans")
	plansMD, err := RenderLayerList(plansMount, plansPlugin.CommandSpec(), ws, LayerListFilter{}, "md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plansMD, "| 计划 | 状态 | 创建 | 更新 | 摘要 |") || !strings.Contains(plansMD, "WS-DRIFT-001") || strings.Contains(plansMD, "20261210-v1.md") {
		t.Errorf("unexpected plans markdown:\n%s", plansMD)
	}

	// 2. JSON list
	plansJSON, err := RenderLayerList(plansMount, plansPlugin.CommandSpec(), ws, LayerListFilter{All: true}, "json")
	if err != nil {
		t.Fatal(err)
	}
	var listPayload LayerListPayload
	if err := json.Unmarshal([]byte(plansJSON), &listPayload); err != nil {
		t.Fatalf("invalid list JSON: %v\n%s", err, plansJSON)
	}
	if listPayload.Layer != "plans" || listPayload.Count != 2 || len(listPayload.Items) != 2 || len(listPayload.Drifts) != 1 {
		t.Errorf("unexpected list JSON payload: %+v", listPayload)
	}

	// Filtered plans list (e.g. --status completed) must not leak unrelated active plan drifts
	completedMD, err := RenderLayerList(plansMount, plansPlugin.CommandSpec(), ws, LayerListFilter{Statuses: []string{"completed"}, HasStatus: true}, "md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(completedMD, "WS-DRIFT-001") {
		t.Errorf("filtered completed plans MD should not include unrelated drift:\n%s", completedMD)
	}
	completedJSON, err := RenderLayerList(plansMount, plansPlugin.CommandSpec(), ws, LayerListFilter{Statuses: []string{"completed"}, HasStatus: true}, "json")
	if err != nil {
		t.Fatal(err)
	}
	var completedPayload LayerListPayload
	if err := json.Unmarshal([]byte(completedJSON), &completedPayload); err != nil {
		t.Fatalf("invalid filtered plans JSON: %v", err)
	}
	if len(completedPayload.Drifts) != 0 {
		t.Errorf("filtered completed plans JSON should omit unrelated drifts, got %+v", completedPayload.Drifts)
	}

	// 3. Markdown & JSON show (with & without --meta-only)
	specsMount, _ := cfg.LayerMount("specs")
	specsPlugin, _ := reg.Lookup("specs")
	showMetaMD, err := RenderLayerShow(specsMount, specsPlugin.CommandSpec(), ws, "docs/specs/01-architecture.md", true, "md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(showMetaMD, "docs/adr/0002-plugin-arch.md") || strings.Contains(showMetaMD, "正文内容。") {
		t.Errorf("unexpected meta-only show MD:\n%s", showMetaMD)
	}

	showFullMD, err := RenderLayerShow(specsMount, specsPlugin.CommandSpec(), ws, "docs/specs/01-architecture.md", false, "md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(showFullMD, "正文内容。") {
		t.Errorf("expected body in full show MD:\n%s", showFullMD)
	}

	showMetaJSON, err := RenderLayerShow(specsMount, specsPlugin.CommandSpec(), ws, "docs/specs/01-architecture.md", true, "json")
	if err != nil {
		t.Fatal(err)
	}
	var showPayload map[string]any
	if err := json.Unmarshal([]byte(showMetaJSON), &showPayload); err != nil {
		t.Fatalf("invalid show JSON: %v", err)
	}
	if _, hasBody := showPayload["body"]; hasBody {
		t.Errorf("meta-only JSON must omit body: %s", showMetaJSON)
	}
	if refs, ok := showPayload["referenced_by"].([]any); !ok || len(refs) != 4 {
		t.Errorf("expected 4 referenced_by in JSON, got %v", showPayload["referenced_by"])
	}

	showFullJSON, err := RenderLayerShow(adrMount, adrPlugin.CommandSpec(), ws, "2", false, "json")
	if err != nil {
		t.Fatal(err)
	}
	var adrShow map[string]any
	if err := json.Unmarshal([]byte(showFullJSON), &adrShow); err != nil {
		t.Fatalf("invalid adr show JSON: %v", err)
	}
	if adrShow["body"] == nil || !strings.Contains(adrShow["body"].(string), "详细结论。") || adrShow["date"] != "2026-12-12" {
		t.Errorf("unexpected adr show JSON: %s", showFullJSON)
	}
}
