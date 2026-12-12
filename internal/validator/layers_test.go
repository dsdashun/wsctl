package validator

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/loader"
)

func TestLayerValidation(t *testing.T) {
	root := t.TempDir()
	for file, content := range map[string]string{
		".ws.yaml":                    "schema_version: 1\nmin_cli_version: 0.2.0\nlayers: [{id: specs}, {id: plans}, {id: archive}]\nrules: {forbid_manual_index_globs: [docs/README.md]}\ngovernance: {required_docs: [docs/README.md]}\n",
		"docs/README.md":              "| [Spec](specs/contract.md) |\n| [Specs](specs/) |\n",
		"docs/specs/contract.md":      "---\ntitle: Contract\nsummary: Contract\ndoc_type: spec\nupdated: 2026-12-12\nbased_on: [docs/plans/20261201-work.md]\n---\n[old](../archive/old.md)\n/Users/example /home/<user>\n",
		"docs/plans/20261201-work.md": "---\ntitle: Work\nsummary: Work\ndoc_type: plan\nplan_status: active\ncreated: 2026-12-01\nupdated: 2026-12-01\nbased_on: [docs/specs/contract.md]\n---\n[old](../archive/old.md)\n",
		"docs/archive/old.md":         "---\ntitle: Old\nsummary: Old\ndoc_type: archive\nstatus: archived\nupdated: 2026-12-12\n---\n",
		"docs/orphan.md":              "# Orphan\n",
		"demo/readme.md":              "[broken](nowhere.md)\n",
	} {
		abs := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(root, "dev")
	if err != nil {
		t.Fatal(err)
	}
	col := diag.NewCollector()
	ws, err := loader.LoadWorkspace(cfg, time.Now(), col)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateWorkspace(cfg, ws, col); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"WS-LINK-003": 1, "WS-LINK-004": 1, "WS-PATH-001": 1, "WS-PATH-002": 1, "WS-DRIFT-001": 1, "WS-SCHEMA-004": 1}
	for _, d := range col.All() {
		want[d.Code]--
	}
	for code, remaining := range want {
		if remaining != 0 {
			t.Errorf("unexpected count for %s (%d remaining): %v", code, remaining, col.All())
		}
	}
}

func TestLayerWalkSkipsHiddenSubdirectories(t *testing.T) {
	root := t.TempDir()
	for file, content := range map[string]string{
		".ws.yaml":                             "schema_version: 1\nmin_cli_version: 0.2.0\nlayers: [{id: specs, path: docs/.contracts}]\n",
		"docs/.contracts/contract.md":          "---\ntitle: Contract\nsummary: Contract\ndoc_type: spec\nupdated: 2026-12-12\n---\n",
		"docs/.contracts/.obsidian/ignored.md": "[broken](missing.md)\n",
		"docs/.obsidian/ignored.md":            "[broken](missing.md)\n",
	} {
		abs := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(root, "dev")
	if err != nil {
		t.Fatal(err)
	}
	col := diag.NewCollector()
	ws, err := loader.LoadWorkspace(cfg, time.Now(), col)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateWorkspace(cfg, ws, col); err != nil {
		t.Fatal(err)
	}
	if len(col.All()) != 0 || ws.Summary.Layers["specs"] != 1 || !slices.Equal(ws.AllMarkdown, []string{"docs/.contracts/contract.md"}) {
		t.Fatalf("unexpected scan result: count=%d files=%v diagnostics=%v", ws.Summary.Layers["specs"], ws.AllMarkdown, col.All())
	}
}

func TestDriftRequiresValidPlanDate(t *testing.T) {
	root := t.TempDir()
	for file, content := range map[string]string{
		".ws.yaml":                    "schema_version: 1\nmin_cli_version: 0.2.0\nlayers: [{id: specs}, {id: plans}]\n",
		"docs/specs/contract.md":      "---\ntitle: Contract\nsummary: Contract\ndoc_type: spec\nupdated: 2026-12-12\n---\n",
		"docs/plans/20261201-work.md": "---\ntitle: Work\nsummary: Work\ndoc_type: plan\nplan_status: active\ncreated: 2026-12-01\nupdated: '2026-12-01'\nbased_on: [docs/specs/contract.md]\n---\n",
	} {
		abs := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(root, "dev")
	if err != nil {
		t.Fatal(err)
	}
	col := diag.NewCollector()
	ws, err := loader.LoadWorkspace(cfg, time.Now(), col)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateWorkspace(cfg, ws, col); err != nil {
		t.Fatal(err)
	}
	if got := col.All(); len(got) != 1 || got[0].Code != "WS-DATE-002" || len(ws.Drifts) != 0 || ws.Summary.Layers["plans"] != 1 {
		t.Fatalf("expected a counted plan with only an invalid date diagnostic, got count=%d drifts=%v diagnostics=%v", ws.Summary.Layers["plans"], ws.Drifts, got)
	}
}
