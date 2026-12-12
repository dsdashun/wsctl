package config

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const SupportedSchemaVersion = 1

type ConfigError struct {
	Code string
	Msg  string
	Err  error
}

func (e *ConfigError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Msg, e.Err)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Msg)
}

func (e *ConfigError) Unwrap() error { return e.Err }

type WorkspaceMeta struct {
	Name           string `yaml:"name"`
	RootScope      string `yaml:"root_scope"`
	RootScopeLabel string `yaml:"root_scope_label"`
}

type ModulesConfig struct {
	Archive    bool `yaml:"archive"`
	References bool `yaml:"references"`
	Decisions  bool `yaml:"decisions"`
	Issues     bool `yaml:"issues"`
	Team       bool `yaml:"team"`
	Portfolio  bool `yaml:"portfolio"`
	Projects   bool `yaml:"projects"`
	Diagrams   bool `yaml:"diagrams"`
}

type RulesConfig struct {
	RequireChangelog          *bool    `yaml:"require_changelog"`
	ForbidManualIndexHeadings []string `yaml:"forbid_manual_index_headings"`
	LineLimit                 *int     `yaml:"line_limit"`
	RefMaxKB                  int      `yaml:"ref_max_kb"`
	DiagramMaxKB              int      `yaml:"diagram_max_kb"`
	PeopleStaleDays           int      `yaml:"people_stale_days"`
	IssueActiveWarnLimit      int      `yaml:"issue_active_warn_limit"`
	ChangelogHeading          string   `yaml:"changelog_heading"`
	TombstonePrefix           string   `yaml:"tombstone_prefix"`
	NoFrontmatterGlobs        []string `yaml:"no_frontmatter_globs"`
	ForbidManualIndexGlobs    []string `yaml:"forbid_manual_index_globs"`
}

type GovernanceConfig struct {
	DocsRoot     *string  `yaml:"docs_root"`
	ExtraDocs    []string `yaml:"extra_docs"`
	RequiredDocs []string `yaml:"required_docs"`
	ScanDirs     []string `yaml:"scan_dirs"`
	IndexOrder   []string `yaml:"index_order"`
}

type PortfolioConfig struct {
	Blocks []string `yaml:"blocks"`
}

type WeeklyConfig struct {
	ProgressHeadingPattern string `yaml:"progress_heading_pattern"`
	HeaderNote             string `yaml:"header_note"`
}

type IDLabel struct {
	ID    string `yaml:"id"`
	Label string `yaml:"label"`
}

type EnumsConfig struct {
	Roles           []IDLabel `yaml:"roles"`
	AlsoRoles       []IDLabel `yaml:"also_roles"`
	Tags            []string  `yaml:"tags"`
	Duties          []string  `yaml:"duties"`
	Health          []string  `yaml:"health"`
	MilestoneStatus []string  `yaml:"milestone_status"`
	MilestoneClosed []string  `yaml:"milestone_closed"`
	ProjectTypes    []string  `yaml:"project_types"`
	ProjectStatus   []string  `yaml:"project_status"`
	ProjectClosed   []string  `yaml:"project_closed"`
	SourceTypes     []IDLabel `yaml:"source_types"`
}

type Config struct {
	Layers        []LayerMount     `yaml:"layers"`
	SchemaVersion int              `yaml:"schema_version"`
	MinCLIVersion string           `yaml:"min_cli_version"`
	Workspace     WorkspaceMeta    `yaml:"workspace"`
	Modules       ModulesConfig    `yaml:"modules"`
	Rules         RulesConfig      `yaml:"rules"`
	Governance    GovernanceConfig `yaml:"governance"`
	Portfolio     PortfolioConfig  `yaml:"portfolio"`
	Weekly        WeeklyConfig     `yaml:"weekly"`
	Enums         EnumsConfig      `yaml:"enums"`
	Root          string           `yaml:"-"`
	ConfigPath    string           `yaml:"-"`
}

func FindRoot(startDir string) (string, error) {
	if startDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", &ConfigError{Code: "WS-CFG-000", Msg: "无法获取当前工作目录", Err: err}
		}
		startDir = wd
	}
	abs, err := filepath.Abs(startDir)
	if err != nil {
		return "", &ConfigError{Code: "WS-CFG-000", Msg: "无法解析工作目录路径", Err: err}
	}
	cur := abs
	for {
		candidate := filepath.Join(cur, ".ws.yaml")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", &ConfigError{
				Code: "WS-CFG-000",
				Msg:  fmt.Sprintf("从 %s 向上未找到 .ws.yaml，请使用 --root 指定工作区或先运行 wsctl init", abs),
			}
		}
		cur = parent
	}
}

func Load(root string, cliVersion string) (*Config, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, &ConfigError{Code: "WS-CFG-000", Msg: "工作区根目录路径无效", Err: err}
	}
	cfgPath := filepath.Join(absRoot, ".ws.yaml")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, &ConfigError{Code: "WS-CFG-000", Msg: fmt.Sprintf("读取 %s 失败", cfgPath), Err: err}
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, &ConfigError{Code: "WS-CFG-000", Msg: ".ws.yaml 解析失败", Err: err}
	}
	if cfg.SchemaVersion != SupportedSchemaVersion {
		return nil, &ConfigError{
			Code: "WS-CFG-001",
			Msg:  fmt.Sprintf("不支持的 schema_version: %d（当前支持 %d）", cfg.SchemaVersion, SupportedSchemaVersion),
		}
	}
	if cfg.MinCLIVersion != "" && cliVersion != "dev" && cliVersion != "" {
		cmp, err := CompareSemver(cliVersion, cfg.MinCLIVersion)
		if err != nil {
			return nil, &ConfigError{Code: "WS-CFG-002", Msg: "min_cli_version 格式错误", Err: err}
		}
		if cmp < 0 {
			return nil, &ConfigError{
				Code: "WS-CFG-002",
				Msg:  fmt.Sprintf("当前 wsctl 版本 (%s) 低于工作区要求的 min_cli_version (%s)，请先升级 wsctl", cliVersion, cfg.MinCLIVersion),
			}
		}
	}
	if err := cfg.resolveLayers(); err != nil {
		return nil, err
	}
	if cfg.Modules.Projects && !cfg.Modules.Portfolio {
		return nil, &ConfigError{
			Code: "WS-CFG-003",
			Msg:  "模块依赖冲突：modules.projects 为 true 时，modules.portfolio 必须为 true",
		}
	}

	applyDefaults(&cfg)
	cfg.Root = absRoot
	cfg.ConfigPath = cfgPath
	return &cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Workspace.RootScope == "" {
		cfg.Workspace.RootScope = "team"
	}
	if cfg.Workspace.RootScopeLabel == "" {
		if cfg.Workspace.RootScope == "team" {
			cfg.Workspace.RootScopeLabel = "团队级"
		} else {
			cfg.Workspace.RootScopeLabel = cfg.Workspace.RootScope
		}
	}
	if cfg.Rules.RefMaxKB <= 0 {
		cfg.Rules.RefMaxKB = 500
	}
	if cfg.Rules.DiagramMaxKB <= 0 {
		cfg.Rules.DiagramMaxKB = 500
	}
	if cfg.Rules.PeopleStaleDays <= 0 {
		cfg.Rules.PeopleStaleDays = 180
	}
	if cfg.Rules.IssueActiveWarnLimit <= 0 {
		cfg.Rules.IssueActiveWarnLimit = 40
	}
	if !cfg.HasLayers() && cfg.Rules.ForbidManualIndexHeadings == nil {
		cfg.Rules.ForbidManualIndexHeadings = []string{"## 当前文档"}
	}
	if cfg.Rules.ChangelogHeading == "" {
		cfg.Rules.ChangelogHeading = "## 变更记录"
	}
	if cfg.Rules.TombstonePrefix == "" {
		cfg.Rules.TombstonePrefix = "> 本页已"
	}
	if cfg.Weekly.ProgressHeadingPattern == "" {
		cfg.Weekly.ProgressHeadingPattern = "^## 一 当前进展"
	}
}

func parseSemver(v string) ([3]int, error) {
	var out [3]int
	clean := strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(clean, "-+"); idx >= 0 {
		clean = clean[:idx]
	}
	parts := strings.Split(clean, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, fmt.Errorf("无效语义化版本: %q", v)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, fmt.Errorf("无效语义化版本: %q", v)
		}
		out[i] = n
	}
	return out, nil
}

func CompareSemver(current, min string) (int, error) {
	a, err := parseSemver(current)
	if err != nil {
		return 0, err
	}
	b, err := parseSemver(min)
	if err != nil {
		return 0, err
	}
	for i := 0; i < 3; i++ {
		if a[i] < b[i] {
			return -1, nil
		}
		if a[i] > b[i] {
			return 1, nil
		}
	}
	return 0, nil
}

func matchGlobs(globs []string, relPath string) bool {
	norm := filepath.ToSlash(relPath)
	for _, g := range globs {
		if ok, err := path.Match(g, norm); err == nil && ok {
			return true
		}
	}
	return false
}

func (c *Config) IsNoFrontmatter(relPath string) bool {
	norm := filepath.ToSlash(relPath)
	for _, mount := range c.Layers {
		if norm == path.Join(mount.Path, "README.md") {
			return true
		}
	}
	return matchGlobs(c.Rules.NoFrontmatterGlobs, norm)
}

func (c *Config) IsForbidManualIndex(relPath string) bool {
	return matchGlobs(c.Rules.ForbidManualIndexGlobs, relPath)
}

func (c *Config) ValidScopes() map[string]bool {
	out := map[string]bool{c.Workspace.RootScope: true}
	if c.Modules.Portfolio {
		for _, b := range c.Portfolio.Blocks {
			out[b] = true
		}
	}
	return out
}

func (c *Config) HasBlock(id string) bool {
	return c.BlockIndex(id) >= 0
}

func (c *Config) BlockIndex(id string) int {
	for i, b := range c.Portfolio.Blocks {
		if b == id {
			return i
		}
	}
	return -1
}

func (c *Config) RoleRank(id string) int {
	for i, r := range c.Enums.Roles {
		if r.ID == id {
			return i
		}
	}
	return 99
}

func (c *Config) RoleLabel(id string) string {
	for _, r := range c.Enums.Roles {
		if r.ID == id {
			return r.Label
		}
	}
	return id
}

func (c *Config) AlsoRoleLabel(id string) string {
	for _, r := range c.Enums.AlsoRoles {
		if r.ID == id {
			return r.Label
		}
	}
	return id
}

func (c *Config) SourceTypeLabel(id string) string {
	for _, s := range c.Enums.SourceTypes {
		if s.ID == id {
			return s.Label
		}
	}
	return id
}

func (c *Config) IsMilestoneClosed(st string) bool {
	return HasEnum(c.Enums.MilestoneClosed, st)
}

func (c *Config) IsProjectClosed(st string) bool {
	return HasEnum(c.Enums.ProjectClosed, st)
}

func (c *Config) RequireModule(name string) error {
	var enabled bool
	switch name {
	case "archive":
		enabled = c.Modules.Archive
	case "references":
		enabled = c.Modules.References
	case "decisions":
		enabled = c.Modules.Decisions
	case "issues":
		enabled = c.Modules.Issues
	case "team":
		enabled = c.Modules.Team
	case "portfolio":
		enabled = c.Modules.Portfolio
	case "projects":
		enabled = c.Modules.Projects
	case "diagrams":
		enabled = c.Modules.Diagrams
	default:
		enabled = true
	}
	if !enabled {
		return &ConfigError{
			Code: "WS-CFG-004",
			Msg:  fmt.Sprintf("当前工作区未启用 %s 模块，如需使用请在 .ws.yaml 的 modules.%s 中设为 true", name, name),
		}
	}
	return nil
}

func (c *Config) EnabledModules() []string {
	var list []string
	list = append(list, "docs")
	if c.Modules.Archive {
		list = append(list, "archive")
	}
	if c.Modules.References {
		list = append(list, "references")
	}
	if c.Modules.Decisions {
		list = append(list, "decisions")
	}
	if c.Modules.Issues {
		list = append(list, "issues")
	}
	if c.Modules.Team {
		list = append(list, "team")
	}
	if c.Modules.Portfolio {
		list = append(list, "portfolio")
	}
	if c.Modules.Projects {
		list = append(list, "projects")
	}
	if c.Modules.Diagrams {
		list = append(list, "diagrams")
	}
	return list
}

func HasEnum(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func HasIDLabel(list []IDLabel, id string) bool {
	for _, item := range list {
		if item.ID == id {
			return true
		}
	}
	return false
}
