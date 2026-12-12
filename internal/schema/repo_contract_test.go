package schema

import (
	"slices"
	"testing"

	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
)

func TestContractRepoSchemaFields(t *testing.T) {
	for _, tc := range []struct {
		id     string
		fields []string
	}{
		{"repo-doc", []string{"based_on", "doc_type", "status", "summary", "title", "updated"}},
		{"repo-adr", []string{"based_on", "date", "decision_status", "doc_type", "id", "summary", "superseded_by", "supersedes", "title"}},
		{"repo-plan", []string{"based_on", "created", "doc_type", "plan_status", "summary", "title", "updated"}},
		{"repo-archive", []string{"based_on", "doc_type", "status", "summary", "title", "updated"}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			if got := schemaPropertyKeys(t, tc.id); !slices.Equal(got, tc.fields) {
				t.Fatalf("schema and Layer loading fields differ: got %v, want %v", got, tc.fields)
			}
		})
	}
}

func TestContractRepoSchemaDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, fields, code string
		line, col          int
	}{
		{"missing", "doc_type: spec\nupdated: 2026-12-12\n", "WS-SCHEMA-001", 2, 1},
		{"quoted date", "summary: Valid\ndoc_type: spec\nupdated: '2026-12-12'\n", "WS-DATE-002", 5, 10},
		{"unknown", "summary: Valid\ndoc_type: spec\nupdated: 2026-12-12\nstatuz: active\n", "WS-SCHEMA-007", 6, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const file = "docs/specs/example.md"
			fm, found, err := frontmatter.Split("---\ntitle: Example\n" + tc.fields + "---\n")
			if err != nil || !found {
				t.Fatalf("frontmatter: %v", err)
			}
			col := diag.NewCollector()
			valid := NewSet(nil).Validate("repo-doc", fm, file, col)
			got := col.All()
			if valid || len(got) != 1 || got[0].Code != tc.code || got[0].Severity != diag.SeverityError || got[0].File != file || got[0].Line != tc.line || got[0].Col != tc.col {
				t.Fatalf("unexpected diagnostics: %v", got)
			}
		})
	}
}
