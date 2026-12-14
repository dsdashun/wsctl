package layer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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

func TestInvalidADRRetainsValidFields(t *testing.T) {
	cfg := &config.Config{Root: t.TempDir()}
	mount, _ := config.StandardLayer("adr")
	dir := filepath.Join(cfg.Root, mount.Path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	const start = "---\ntitle: Example\nsummary: Example\ndoc_type: adr\n"
	for file, fields := range map[string]string{
		"0001-old.md": "id: '0001'\ndecision_status: superseded\ndate: 2026-12-01\nsupersedes: []\nsuperseded_by: 0002-new.md\nstatuz: typo\nbased_on: [docs/specs/contract.md]\n",
		"0002-new.md": "id: '0002'\ndecision_status: accepted\ndate: 2026-12-12\nsupersedes: [0001-old.md]\nsuperseded_by: ''\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(start+fields+"---\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plugin, _ := (Registry{}).Lookup("adr")
	col := diag.NewCollector()
	docs, decisions := plugin.Load(cfg, mount, schema.NewSet(cfg), col)
	got := col.All()
	if len(got) != 1 || got[0].Code != "WS-SCHEMA-007" || got[0].File != "docs/adr/0001-old.md" || got[0].Line != 10 || got[0].Col != 1 {
		t.Errorf("expected only the misspelled-field diagnostic, got %v", got)
	}
	if len(decisions) != 2 || !decisions[0].HasDate || len(docs) != 2 || len(docs[0].BasedOn) != 1 || docs[0].BasedOn[0].Path != "docs/specs/contract.md" {
		t.Errorf("valid metadata was dropped: docs=%+v decisions=%+v", docs, decisions)
	}
}

func TestInvalidLayerFieldsDoNotInventDatesOrReferences(t *testing.T) {
	for _, tc := range []struct {
		layer, file, body, want string
	}{
		{"adr", "0001-example.md", "doc_type: adr\ndecision_status: accepted\nsupersedes: []\nsuperseded_by: ''\ndate: '2026-12-12'\n", "WS-DATE-002"},
		{"plans", "20261212-example.md", "doc_type: plan\nplan_status: active\ncreated: 2026-12-12\nupdated: '2026-12-12'\nbased_on: [valid.md, {bad: value}]\n", "WS-DATE-002"},
	} {
		t.Run(tc.layer, func(t *testing.T) {
			cfg := &config.Config{Root: t.TempDir()}
			mount, _ := config.StandardLayer(tc.layer)
			dir := filepath.Join(cfg.Root, mount.Path)
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, tc.file), []byte("---\ntitle: Example\nsummary: Example\n"+tc.body+"---\n"), 0600); err != nil {
				t.Fatal(err)
			}
			plugin, _ := (Registry{}).Lookup(tc.layer)
			col := diag.NewCollector()
			docs, decisions := plugin.Load(cfg, mount, schema.NewSet(cfg), col)
			if len(docs) != 1 || !docs[0].Updated.IsZero() {
				t.Fatalf("expected a document with no valid update date, got %+v", docs)
			}
			if tc.layer == "adr" && (len(decisions) != 1 || decisions[0].HasDate) {
				t.Errorf("unexpected decision dates: %+v", decisions)
			}
			if tc.layer == "plans" && (len(docs[0].BasedOn) != 1 || docs[0].BasedOn[0].Path != "valid.md") {
				t.Errorf("expected to retain only valid based_on references, got %+v", docs[0].BasedOn)
			}
			found := false
			for _, item := range col.All() {
				found = found || item.Code == tc.want
				if item.Code == "WS-DATE-004" {
					t.Errorf("logical date check used an invalid date: %+v", item)
				}
			}
			if !found {
				t.Errorf("expected %s, got %v", tc.want, col.All())
			}
		})
	}
}

func TestLayerCommandSpecContract(t *testing.T) {
	plugins := (Registry{}).All()
	wantIDs := []string{"specs", "adr", "runbooks", "plans", "archive"}
	if len(plugins) != len(wantIDs) {
		t.Fatalf("expected %d standard layers, got %d", len(wantIDs), len(plugins))
	}
	wantDefaults := map[string][]string{
		"specs":    {"active", "draft"},
		"runbooks": {"active", "draft"},
		"adr":      {"proposed", "accepted", "superseded", "rejected"},
		"plans":    {"active", "proposed"},
		"archive":  {"archived"},
	}
	statusField := map[string]string{
		"specs":    "status",
		"runbooks": "status",
		"adr":      "decision_status",
		"plans":    "plan_status",
		"archive":  "status",
	}

	for i, plugin := range plugins {
		id := plugin.ID()
		if id != wantIDs[i] {
			t.Errorf("All()[%d].ID() = %q, want %q", i, id, wantIDs[i])
		}
		spec := plugin.CommandSpec()
		if spec.Use != id {
			t.Errorf("%s: CommandSpec.Use = %q, want %q", id, spec.Use, id)
		}
		if spec.Short == "" {
			t.Errorf("%s: CommandSpec.Short must not be empty", id)
		}
		if spec.HasIDPrefix != (id == "adr") {
			t.Errorf("%s: HasIDPrefix = %v, want %v", id, spec.HasIDPrefix, id == "adr")
		}
		if spec.HasDatePrefix != (id == "plans") {
			t.Errorf("%s: HasDatePrefix = %v, want %v", id, spec.HasDatePrefix, id == "plans")
		}

		// Extract allowed statuses directly from embedded JSON Schema to prevent drift.
		raw, err := schema.RawJSON(plugin.SchemaID())
		if err != nil {
			t.Fatalf("%s: RawJSON(%q): %v", id, plugin.SchemaID(), err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s: unmarshal schema: %v", id, err)
		}
		props := doc["properties"].(map[string]any)
		prop := props[statusField[id]].(map[string]any)
		var schemaStatuses []string
		if enumRaw, ok := prop["enum"].([]any); ok {
			for _, item := range enumRaw {
				schemaStatuses = append(schemaStatuses, item.(string))
			}
		} else if c, ok := prop["const"].(string); ok {
			schemaStatuses = []string{c}
		}
		if !reflect.DeepEqual(spec.AllowedStatuses, schemaStatuses) {
			t.Errorf("%s: AllowedStatuses = %v, schema has %v", id, spec.AllowedStatuses, schemaStatuses)
		}
		if !reflect.DeepEqual(spec.DefaultStatuses, wantDefaults[id]) {
			t.Errorf("%s: DefaultStatuses = %v, want %v", id, spec.DefaultStatuses, wantDefaults[id])
		}
		for _, def := range spec.DefaultStatuses {
			if !slices.Contains(spec.AllowedStatuses, def) {
				t.Errorf("%s: default status %q not in AllowedStatuses %v", id, def, spec.AllowedStatuses)
			}
		}
	}
}
