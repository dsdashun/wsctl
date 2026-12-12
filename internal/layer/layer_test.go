package layer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/schema"
)

func TestStandardLayersLoad(t *testing.T) {
	for _, tc := range []struct{ id, name, fields string }{
		{"specs", "contract.md", "doc_type: spec\nupdated: 2026-12-12\n"},
		{"runbooks", "release.md", "doc_type: runbook\nupdated: 2026-12-12\n"},
		{"adr", "0001-example.md", "doc_type: adr\nid: \"0001\"\ndecision_status: accepted\ndate: 2026-12-12\nsupersedes: []\nsuperseded_by: ''\n"},
		{"plans", "20261212-example.md", "doc_type: plan\nplan_status: active\ncreated: 2026-12-11\nupdated: 2026-12-12\n"},
		{"archive", "nested/example.md", "doc_type: archive\nstatus: archived\nupdated: 2026-12-12\n"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			plugin, ok := (Registry{}).Lookup(tc.id)
			if !ok {
				t.Fatalf("missing plugin %q", tc.id)
			}
			cfg := &config.Config{Root: t.TempDir()}
			mount, _ := config.StandardLayer(tc.id)
			file := filepath.Join(cfg.Root, mount.Path, tc.name)
			if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("---\ntitle: Example\nsummary: Example summary\n"+tc.fields+"---\n"), 0600); err != nil {
				t.Fatal(err)
			}
			col := &diag.Collector{}
			docs, decisions := plugin.Load(cfg, mount, schema.NewSet(cfg), col)
			if len(docs) != 1 || docs[0].Role != plugin.Role() || docs[0].Updated.IsZero() || (tc.id == "adr") != (len(decisions) == 1) {
				t.Fatalf("unexpected results: %+v %+v %+v", docs, decisions, col)
			}
		})
	}
}

func TestLayerInvariantDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		layer, file, fields, code string
		line, col                 int
	}{
		{"adr", "invalid.md", "", "WS-ADR-001", 1, 1},
		{"adr", "0001-example.md", "doc_type: adr\nid: \"0002\"\ndecision_status: accepted\ndate: 2026-12-12\nsupersedes: []\nsuperseded_by: ''\n", "WS-ADR-001", 5, 5},
		{"adr", "0001-example.md", "doc_type: adr\nid: \"0001\"\ndecision_status: accepted\ndate: 2026-12-12\nsupersedes: [0002-old.md]\nsuperseded_by: ''\n", "WS-ADR-004", 8, 14},
		{"plans", "20261301-example.md", "", "WS-PLAN-001", 1, 1},
		{"plans", "20261212-example.md", "doc_type: plan\nplan_status: active\ncreated: 2026-12-12\nupdated: 2026-12-11\n", "WS-DATE-004", 7, 10},
		{"specs", "example.md", "doc_type: runbook\nupdated: 2026-12-12\n", "WS-SCHEMA-003", 4, 11},
	} {
		t.Run(tc.code+"/"+tc.file, func(t *testing.T) {
			cfg := &config.Config{Root: t.TempDir()}
			mount, _ := config.StandardLayer(tc.layer)
			file := filepath.Join(cfg.Root, mount.Path, tc.file)
			if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("---\ntitle: Example\nsummary: Example summary\n"+tc.fields+"---\n"), 0600); err != nil {
				t.Fatal(err)
			}
			plugin, _ := (Registry{}).Lookup(tc.layer)
			col := diag.NewCollector()
			plugin.Load(cfg, mount, schema.NewSet(cfg), col)
			got := col.All()
			if len(got) != 1 || got[0].Severity != diag.SeverityError || got[0].Code != tc.code ||
				got[0].File != mount.Path+"/"+tc.file || got[0].Line != tc.line || got[0].Col != tc.col {
				t.Fatalf("unexpected diagnostics: %v", got)
			}
		})
	}
}
