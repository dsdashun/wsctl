package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFindRoot(t *testing.T) {
	tmp := t.TempDir()
	nested := filepath.Join(tmp, "a", "b", "c")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".ws.yaml"), []byte("schema_version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := FindRoot(nested)
	if err != nil {
		t.Fatalf("FindRoot failed: %v", err)
	}
	if got != tmp {
		t.Fatalf("expected root %q, got %q", tmp, got)
	}

	empty := t.TempDir()
	_, err = FindRoot(empty)
	var ce *ConfigError
	if !errors.As(err, &ce) || ce.Code != "WS-CFG-000" {
		t.Fatalf("expected WS-CFG-000 error, got %v", err)
	}
}

func TestLoadValidationAndDependencies(t *testing.T) {
	cases := []struct {
		name       string
		yamlBody   string
		cliVersion string
		wantCode   string
	}{
		{
			name:       "valid minimal",
			yamlBody:   "schema_version: 1\nmin_cli_version: \"0.1.0\"\nworkspace:\n  name: test\n",
			cliVersion: "0.1.0",
			wantCode:   "",
		},
		{
			name:       "bad schema_version",
			yamlBody:   "schema_version: 99\nmin_cli_version: \"0.1.0\"\n",
			cliVersion: "0.1.0",
			wantCode:   "WS-CFG-001",
		},
		{
			name:       "cli version too low",
			yamlBody:   "schema_version: 1\nmin_cli_version: \"9.9.9\"\n",
			cliVersion: "0.1.0",
			wantCode:   "WS-CFG-002",
		},
		{
			name:       "projects requires portfolio",
			yamlBody:   "schema_version: 1\nmin_cli_version: \"0.1.0\"\nmodules:\n  projects: true\n  portfolio: false\n",
			cliVersion: "0.1.0",
			wantCode:   "WS-CFG-003",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".ws.yaml"), []byte(tc.yamlBody), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(dir, tc.cliVersion)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				if cfg.LineLimit() != 150 || cfg.Workspace.RootScope != "team" {
					t.Fatalf("expected defaults populated, got %+v", cfg)
				}
				return
			}
			var ce *ConfigError
			if !errors.As(err, &ce) || ce.Code != tc.wantCode {
				t.Fatalf("expected code %s, got %v", tc.wantCode, err)
			}
		})
	}
}

func TestHelpersAndRequireModule(t *testing.T) {
	dir := t.TempDir()
	body := `schema_version: 1
min_cli_version: "0.1.0"
modules:
  team: false
  portfolio: true
  projects: true
rules:
  no_frontmatter_globs:
    - "README.md"
    - "portfolio/*/README.md"
    - "portfolio/*/design/adr/README.md"
  forbid_manual_index_globs:
    - "portfolio/*/design/README.md"
portfolio:
  blocks: [b1, b2]
enums:
  roles:
    - { id: leader, label: 负责人 }
    - { id: dev, label: 研发 }
`
	if err := os.WriteFile(filepath.Join(dir, ".ws.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir, "0.1.0")
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if !cfg.IsNoFrontmatter("portfolio/b1/README.md") || cfg.IsNoFrontmatter("portfolio/b1/overview.md") {
		t.Fatal("IsNoFrontmatter mismatch")
	}
	if !cfg.IsForbidManualIndex("portfolio/b1/design/README.md") {
		t.Fatal("IsForbidManualIndex mismatch")
	}
	if cfg.RoleRank("leader") != 0 || cfg.RoleRank("dev") != 1 || cfg.RoleLabel("leader") != "负责人" {
		t.Fatal("role helpers mismatch")
	}
	var ce *ConfigError
	if err := cfg.RequireModule("team"); !errors.As(err, &ce) || ce.Code != "WS-CFG-004" {
		t.Fatalf("expected WS-CFG-004 for disabled team module, got %v", err)
	}
	if err := cfg.RequireModule("portfolio"); err != nil {
		t.Fatalf("expected enabled portfolio module, got %v", err)
	}
}

func TestLayerConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, body, code string
	}{
		{"defaults", "layers: [{id: specs}, {id: plans, path: planning, title: Work}]\n", ""},
		{"unknown", "layers: [{id: unknown}]\n", "WS-CFG-005"},
		{"duplicate", "layers: [{id: adr}, {id: adr, path: other}]\n", "WS-CFG-005"},
		{"overlap", "layers: [{id: specs}, {id: adr, path: docs/specs/nested}]\n", "WS-CFG-005"},
		{"same", "layers: [{id: specs}, {id: adr, path: docs/./specs}]\n", "WS-CFG-005"},
		{"escape", "layers: [{id: specs, path: ../outside}]\n", "WS-CFG-005"},
		{"decisions", "layers: [{id: adr}]\nmodules: {decisions: true}\n", "WS-CFG-005"},
		{"archive", "layers: [{id: archive}]\nmodules: {archive: true}\n", "WS-CFG-005"},
		{"portfolio", "layers: [{id: specs}]\nmodules: {portfolio: true}\n", "WS-CFG-005"},
		{"projects", "layers: [{id: specs}]\nmodules: {projects: true}\n", "WS-CFG-005"},
		{"team", "layers: [{id: specs}]\nmodules: {team: true}\n", "WS-CFG-005"},
		{"references", "layers: [{id: specs}]\nmodules: {references: true}\n", "WS-CFG-005"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			body := "schema_version: 1\nmin_cli_version: 0.2.0\n" + tc.body
			if err := os.WriteFile(filepath.Join(dir, ".ws.yaml"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(dir, "0.2.0")
			var configErr *ConfigError
			if tc.code != "" {
				if !errors.As(err, &configErr) || configErr.Code != tc.code {
					t.Fatalf("want %s, got %v", tc.code, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			specs, ok := cfg.LayerMount("specs")
			if !ok || specs.Path != "docs/specs" || specs.Title == "" || !cfg.HasLayers() ||
				cfg.RequireChangelog() || cfg.LineLimit() != 0 || cfg.Governance.DocsRoot == nil || *cfg.Governance.DocsRoot != "docs" {
				t.Fatalf("unexpected layer defaults: %+v, %+v", cfg, specs)
			}
			plans, ok := cfg.LayerMount("plans")
			if !ok || plans.Path != "planning" || plans.Title != "Work" {
				t.Fatalf("unexpected mount override: %+v", plans)
			}
			if err := cfg.RequireLayer("archive"); !errors.As(err, &configErr) || configErr.Code != "WS-CFG-004" {
				t.Fatalf("want WS-CFG-004, got %v", err)
			}
		})
	}
}

func TestExplicitLayerRuleOverrides(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		limit      int
		changelog  bool
	}{
		{"knowledge defaults", "", 150, true},
		{"knowledge overrides", "rules: {line_limit: 0, require_changelog: false}\n", 0, false},
		{"repo overrides", "layers: [{id: specs}]\nrules: {line_limit: 25, require_changelog: true}\n", 25, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, ".ws.yaml"), []byte("schema_version: 1\nmin_cli_version: 0.2.0\ngovernance: {docs_root: ''}\n"+tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(root, "0.2.0")
			if err != nil {
				t.Fatal(err)
			}
			if cfg.LineLimit() != tc.limit || cfg.RequireChangelog() != tc.changelog || cfg.DocsRoot() != "" {
				t.Fatalf("unexpected overrides: %+v", cfg)
			}
		})
	}
}
