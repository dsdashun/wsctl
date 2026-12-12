package schema

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func degradedProjectConfig() *config.Config {
	return &config.Config{
		Workspace: config.WorkspaceMeta{
			Name:           "单项目工作区",
			RootScope:      "project",
			RootScopeLabel: "项目级",
		},
		Modules: config.ModulesConfig{
			Archive:    true,
			References: true,
			Decisions:  true,
			Issues:     true,
			Team:       false,
			Portfolio:  false,
			Projects:   false,
			Diagrams:   true,
		},
		Enums: config.EnumsConfig{
			SourceTypes: []config.IDLabel{
				{ID: "meeting", Label: "会议纪要"},
			},
		},
	}
}

func collectEnumSources(node any, out map[string]bool) {
	switch v := node.(type) {
	case map[string]any:
		if src, ok := v["x-ws-enum"].(string); ok && src != "" {
			out[src] = true
		}
		for _, ch := range v {
			collectEnumSources(ch, out)
		}
	case []any:
		for _, ch := range v {
			collectEnumSources(ch, out)
		}
	}
}

func schemaPropertyKeys(t *testing.T, entityID string, nestedPath ...string) []string {
	t.Helper()
	raw, err := RawJSON(entityID)
	if err != nil {
		t.Fatalf("RawJSON(%s): %v", entityID, err)
	}
	var cur map[string]any
	if err := json.Unmarshal(raw, &cur); err != nil {
		t.Fatalf("Unmarshal(%s): %v", entityID, err)
	}
	for _, seg := range nestedPath {
		next, ok := cur[seg].(map[string]any)
		if !ok {
			t.Fatalf("%s missing nested object %q", entityID, seg)
		}
		cur = next
	}
	props, ok := cur["properties"].(map[string]any)
	if !ok {
		t.Fatalf("%s missing properties object at %v", entityID, nestedPath)
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestContractAllSchemasCompileAndKnownEnums(t *testing.T) {
	entities := Entities()
	if len(entities) != 12 {
		t.Fatalf("expected 12 registered entities, got %d", len(entities))
	}

	known := KnownEnumSources()
	configs := []struct {
		name string
		cfg  *config.Config
	}{
		{"raw_nil", nil},
		{"team_full", testTeamConfig()},
		{"project_degraded", degradedProjectConfig()},
	}

	for _, em := range entities {
		raw, err := RawJSON(em.ID)
		if err != nil {
			t.Fatalf("RawJSON(%s): %v", em.ID, err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("UnmarshalJSON(%s): %v", em.ID, err)
		}
		usedEnums := make(map[string]bool)
		collectEnumSources(doc, usedEnums)
		for src := range usedEnums {
			if !known[src] {
				t.Errorf("%s uses unregistered x-ws-enum source %q", em.ID, src)
			}
		}

		for _, mode := range configs {
			set := NewSet(mode.cfg)
			if _, err := set.getCompiled(em.ID); err != nil {
				t.Errorf("compile %s under %s failed: %v", em.ID, mode.name, err)
			}
			resolved, err := ResolvedJSON(em.ID, mode.cfg, mode.cfg == nil)
			if err != nil {
				t.Errorf("ResolvedJSON(%s, %s) failed: %v", em.ID, mode.name, err)
			}
			var parsed any
			if err := json.Unmarshal(resolved, &parsed); err != nil {
				t.Errorf("ResolvedJSON(%s, %s) invalid JSON: %v", em.ID, mode.name, err)
			}
		}
	}
}

func TestContractSchemaMatchesModelFields(t *testing.T) {
	checkAlignment := func(t *testing.T, entityID string, structVal any, fieldToYAML map[string]string, runtimeOnly map[string]bool, nestedPath ...string) {
		t.Helper()
		rt := reflect.TypeOf(structVal)
		expectedYAML := make(map[string]bool)
		for i := 0; i < rt.NumField(); i++ {
			fName := rt.Field(i).Name
			if runtimeOnly[fName] {
				continue
			}
			yName, ok := fieldToYAML[fName]
			if !ok {
				t.Errorf("%s: model.%s.%s is neither mapped to a schema property nor marked runtimeOnly", entityID, rt.Name(), fName)
				continue
			}
			expectedYAML[yName] = true
		}

		schemaKeys := schemaPropertyKeys(t, entityID, nestedPath...)
		schemaSet := make(map[string]bool, len(schemaKeys))
		for _, k := range schemaKeys {
			schemaSet[k] = true
			if !expectedYAML[k] {
				t.Errorf("%s: schema property %q has no corresponding mapped field in model.%s", entityID, k, rt.Name())
			}
		}
		for k := range expectedYAML {
			if !schemaSet[k] {
				t.Errorf("%s: model.%s maps to %q which is missing from schema properties", entityID, rt.Name(), k)
			}
		}
	}

	t.Run("doc", func(t *testing.T) {
		checkAlignment(t, "doc", model.DocPage{}, map[string]string{
			"Title":      "title",
			"Summary":    "summary",
			"DocStatus":  "doc_status",
			"Updated":    "updated",
			"NextReview": "next_review",
			"ChangeNote": "change_note",
		}, map[string]bool{
			"Path": true, "Rel": true, "Block": true, "Kind": true,
			"HasUpdated": true, "HasNextReview": true, "Name": true, "Body": true,
			"Project": true, "Direction": true, "Type": true, "ProjectStatus": true,
			"Owners": true, "Due": true, "DueNote": true,
		})
	})

	t.Run("project", func(t *testing.T) {
		checkAlignment(t, "project", model.DocPage{}, map[string]string{
			"Title":         "title",
			"Summary":       "summary",
			"DocStatus":     "doc_status",
			"Updated":       "updated",
			"NextReview":    "next_review",
			"ChangeNote":    "change_note",
			"Project":       "project",
			"Direction":     "direction",
			"Type":          "type",
			"ProjectStatus": "project_status",
			"Owners":        "owners",
			"Due":           "due",
			"DueNote":       "due_note",
		}, map[string]bool{
			"Path": true, "Rel": true, "Block": true, "Kind": true,
			"HasUpdated": true, "HasNextReview": true, "Name": true, "Body": true,
		})
	})

	t.Run("block-status", func(t *testing.T) {
		checkAlignment(t, "block-status", model.Block{}, map[string]string{
			"Block":      "block",
			"Name":       "name",
			"Owner":      "owner",
			"Lifecycle":  "lifecycle",
			"Stage":      "stage",
			"Health":     "health",
			"Focus":      "focus",
			"Updated":    "updated",
			"NextReview": "next_review",
			"ChangeNote": "change_note",
			"Milestones": "milestones",
		}, map[string]bool{
			"HasUpdated": true, "HasNextReview": true, "Path": true, "Page": true, "Body": true,
		})
	})

	t.Run("block-status.milestones[]", func(t *testing.T) {
		checkAlignment(t, "block-status", model.Milestone{}, map[string]string{
			"Name":     "name",
			"Due":      "due",
			"DoneWhen": "done_when",
			"Status":   "status",
		}, map[string]bool{
			"HasDue": true,
		}, "properties", "milestones", "items")
	})

	t.Run("decision", func(t *testing.T) {
		checkAlignment(t, "decision", model.Decision{}, map[string]string{
			"ID":             "id",
			"Title":          "title",
			"Summary":        "summary",
			"DecisionStatus": "decision_status",
			"Date":           "date",
			"Scope":          "scope",
			"Supersedes":     "supersedes",
			"SupersededBy":   "superseded_by",
		}, map[string]bool{
			"HasDate": true, "Path": true, "AbsPath": true,
		})
	})

	t.Run("archive", func(t *testing.T) {
		checkAlignment(t, "archive", model.ArchivePage{}, map[string]string{
			"Title":        "title",
			"DocStatus":    "doc_status",
			"ArchivedOn":   "archived_on",
			"Reason":       "reason",
			"SupersededBy": "superseded_by",
		}, map[string]bool{
			"Path": true, "Dir": true, "HasArchived": true,
		})
	})

	t.Run("reference", func(t *testing.T) {
		checkAlignment(t, "reference", model.Reference{}, map[string]string{
			"Scope":        "scope",
			"Title":        "title",
			"Summary":      "summary",
			"SourceType":   "source_type",
			"SourceDate":   "source_date",
			"SourceOrigin": "source_origin",
			"CapturedOn":   "captured_on",
			"Project":      "project",
		}, map[string]bool{
			"Path": true, "HasSource": true, "HasCaptured": true,
		})
	})

	t.Run("issue", func(t *testing.T) {
		checkAlignment(t, "issue", model.Issue{}, map[string]string{
			"ID":           "id",
			"Title":        "title",
			"IssueStatus":  "issue_status",
			"Priority":     "priority",
			"Scope":        "scope",
			"Project":      "project",
			"Owner":        "owner",
			"Participants": "participants",
			"WaitingOn":    "waiting_on",
			"Created":      "created",
			"Updated":      "updated",
			"Due":          "due",
			"NextCheck":    "next_check",
			"DoneWhen":     "done_when",
			"Related":      "related",
		}, map[string]bool{
			"HasCreated": true, "HasUpdated": true, "Path": true, "AbsPath": true, "Body": true, "Logs": true,
		})
	})

	t.Run("person", func(t *testing.T) {
		checkAlignment(t, "person", model.Person{}, map[string]string{
			"ID":           "id",
			"Name":         "name",
			"Role":         "role",
			"Also":         "also",
			"Scope":        "scope",
			"Blocks":       "blocks",
			"FormerBlocks": "former_blocks",
			"Tags":         "tags",
			"Duties":       "duties",
			"Status":       "status",
			"Updated":      "updated",
			"Note":         "note",
			"Profile":      "profile",
		}, map[string]bool{
			"HasUpdated": true, "Path": true,
		})
	})
}
