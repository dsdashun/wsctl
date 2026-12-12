package schema

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schemas/*.schema.json
var embeddedSchemas embed.FS

// EntityMeta describes a built-in workspace entity schema.
type EntityMeta struct {
	ID          string `json:"id"`
	FileName    string `json:"file_name"`
	PathPattern string `json:"path_pattern"`
	Summary     string `json:"summary"`
}

var registeredEntities = []EntityMeta{
	{
		ID:          "doc",
		FileName:    "doc.schema.json",
		PathPattern: "governance / portfolio/<block>/{overview,product/*,design/*}.md",
		Summary:     "治理文档与方向普通子文档（含复核周期与变更摘要）",
	},
	{
		ID:          "project",
		FileName:    "project.schema.json",
		PathPattern: "portfolio/<block>/projects/<proj>/README.md",
		Summary:     "客户项目主页（含项目类型、阶段、负责人与可空截止日）",
	},
	{
		ID:          "block-status",
		FileName:    "block-status.schema.json",
		PathPattern: "portfolio/<block>/status.md",
		Summary:     "方向现状页（含生命周期、健康度与嵌套里程碑列表）",
	},
	{
		ID:          "decision",
		FileName:    "decision.schema.json",
		PathPattern: "decisions/NNNN-*.md 或 portfolio/<block>/design/adr/NNNN-*.md",
		Summary:     "根级决策与方向级 ADR（含 4 位编号与双向取代链字段）",
	},
	{
		ID:          "archive",
		FileName:    "archive.schema.json",
		PathPattern: "archive/**/*.md",
		Summary:     "归档页（限 superseded/archived，superseded 时必填 superseded_by）",
	},
	{
		ID:          "reference",
		FileName:    "reference.schema.json",
		PathPattern: "references/<scope>/YYYY-MM-DD-*.md",
		Summary:     "参考原文快照（只读冻结，含 source_type 与 source_date）",
	},
	{
		ID:          "issue",
		FileName:    "issue.schema.json",
		PathPattern: "issues/ISS-NNNNN.md",
		Summary:     "本地重点事项（含内置状态机、优先级与可空截止/跟进日）",
	},
	{
		ID:          "person",
		FileName:    "person.schema.json",
		PathPattern: "team/people/<id>.yaml",
		Summary:     "团队成员条目 YAML（含角色、能力标签、职责与方向归属）",
	},
	{ID: "repo-doc", FileName: "repo-doc.schema.json", PathPattern: "specs / runbooks", Summary: "标准契约与手册"},
	{ID: "repo-adr", FileName: "repo-adr.schema.json", PathPattern: "adr", Summary: "代码仓架构决策"},
	{ID: "repo-plan", FileName: "repo-plan.schema.json", PathPattern: "plans", Summary: "施工计划"},
	{ID: "repo-archive", FileName: "repo-archive.schema.json", PathPattern: "archive", Summary: "代码仓归档"},
}

var knownEnumSources = map[string]bool{
	"enums.source_types":          true,
	"enums.roles":                 true,
	"enums.also_roles":            true,
	"enums.tags":                  true,
	"enums.duties":                true,
	"enums.health":                true,
	"enums.milestone_status":      true,
	"enums.project_types":         true,
	"enums.project_status":        true,
	"portfolio.blocks":            true,
	"portfolio.blocks_if_enabled": true,
	"valid_scopes":                true,
}

type deprecatedRule struct {
	Code    string
	Message string
}

type dateFieldSpec struct {
	Path      []string
	AllowNull bool
	Required  bool
}

type compiledEntity struct {
	meta          EntityMeta
	schema        *jsonschema.Schema
	deprecated    map[string]deprecatedRule
	dateFields    []dateFieldSpec
	fieldCodes    map[string]string
	requiredCodes map[string]string
}

// Set binds compiled entity schemas to a single workspace config without global state.
type Set struct {
	cfg      *config.Config
	mu       sync.Mutex
	compiled map[string]*compiledEntity
}

// NewSet creates a per-run schema validator set for cfg (cfg may be nil for raw defaults).
func NewSet(cfg *config.Config) *Set {
	return &Set{
		cfg:      cfg,
		compiled: make(map[string]*compiledEntity),
	}
}

// Entities returns registered entity schemas in canonical order.
func Entities() []EntityMeta {
	out := make([]EntityMeta, len(registeredEntities))
	copy(out, registeredEntities)
	return out
}

// HasEntity reports whether entityID is registered.
func HasEntity(entityID string) bool {
	_, ok := findEntityMeta(entityID)
	return ok
}

func findEntityMeta(entityID string) (EntityMeta, bool) {
	for _, em := range registeredEntities {
		if em.ID == entityID {
			return em, true
		}
	}
	return EntityMeta{}, false
}

// KnownEnumSources returns a copy of all supported x-ws-enum source keys.
func KnownEnumSources() map[string]bool {
	out := make(map[string]bool, len(knownEnumSources))
	for k, v := range knownEnumSources {
		out[k] = v
	}
	return out
}

// RawJSON returns the raw embedded JSON Schema bytes for entityID.
func RawJSON(entityID string) ([]byte, error) {
	meta, ok := findEntityMeta(entityID)
	if !ok {
		return nil, fmt.Errorf("未知实体 schema：%q", entityID)
	}
	return embeddedSchemas.ReadFile("schemas/" + meta.FileName)
}

// ResolvedJSON returns Draft 2020-12 JSON Schema bytes, optionally hydrated with cfg enums.
func ResolvedJSON(entityID string, cfg *config.Config, raw bool) ([]byte, error) {
	rawBytes, err := RawJSON(entityID)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawBytes))
	if err != nil {
		return nil, fmt.Errorf("解析内置 schema %s 失败：%w", entityID, err)
	}
	if !raw && cfg != nil {
		doc = hydrateSchemaTree(doc, cfg, true)
	}
	return marshalPrettyJSON(doc)
}

func marshalPrettyJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func resolveEnumValues(source string, cfg *config.Config) ([]string, bool) {
	if cfg == nil {
		return nil, false
	}
	var vals []string
	switch source {
	case "enums.source_types":
		for _, item := range cfg.Enums.SourceTypes {
			vals = append(vals, item.ID)
		}
	case "enums.roles":
		for _, item := range cfg.Enums.Roles {
			vals = append(vals, item.ID)
		}
	case "enums.also_roles":
		for _, item := range cfg.Enums.AlsoRoles {
			vals = append(vals, item.ID)
		}
	case "enums.tags":
		vals = append(vals, cfg.Enums.Tags...)
	case "enums.duties":
		vals = append(vals, cfg.Enums.Duties...)
	case "enums.health":
		vals = append(vals, cfg.Enums.Health...)
	case "enums.milestone_status":
		vals = append(vals, cfg.Enums.MilestoneStatus...)
	case "enums.project_types":
		vals = append(vals, cfg.Enums.ProjectTypes...)
	case "enums.project_status":
		vals = append(vals, cfg.Enums.ProjectStatus...)
	case "portfolio.blocks":
		vals = append(vals, cfg.Portfolio.Blocks...)
	case "portfolio.blocks_if_enabled":
		if !cfg.Modules.Portfolio {
			return nil, false
		}
		vals = append(vals, cfg.Portfolio.Blocks...)
	case "valid_scopes":
		scopes := cfg.ValidScopes()
		vals = make([]string, 0, len(scopes))
		for k := range scopes {
			vals = append(vals, k)
		}
		sort.Strings(vals)
	default:
		return nil, false
	}
	if len(vals) == 0 {
		return nil, false
	}
	return vals, true
}

func hydrateSchemaTree(node any, cfg *config.Config, stripExtensions bool) any {
	switch v := node.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		var enumSource string
		if src, ok := v["x-ws-enum"].(string); ok {
			enumSource = src
		}
		for k, ch := range v {
			if stripExtensions && strings.HasPrefix(k, "x-ws-") {
				continue
			}
			out[k] = hydrateSchemaTree(ch, cfg, stripExtensions)
		}
		if enumSource != "" {
			if vals, ok := resolveEnumValues(enumSource, cfg); ok {
				enumAny := make([]any, len(vals))
				for i, s := range vals {
					enumAny[i] = s
				}
				out["enum"] = enumAny
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, ch := range v {
			out[i] = hydrateSchemaTree(ch, cfg, stripExtensions)
		}
		return out
	default:
		return node
	}
}

func (s *Set) getCompiled(entityID string) (*compiledEntity, error) {
	s.mu.Lock()
	if ce, ok := s.compiled[entityID]; ok {
		s.mu.Unlock()
		return ce, nil
	}
	s.mu.Unlock()

	meta, ok := findEntityMeta(entityID)
	if !ok {
		return nil, fmt.Errorf("未知实体 schema：%q", entityID)
	}
	rawBytes, err := embeddedSchemas.ReadFile("schemas/" + meta.FileName)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawBytes))
	if err != nil {
		return nil, fmt.Errorf("解析内置 schema %s 失败：%w", entityID, err)
	}

	rootMap, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("内置 schema %s 根节点必须是对象", entityID)
	}

	deprecated := extractDeprecated(rootMap)
	fieldCodes := make(map[string]string)
	requiredCodes := make(map[string]string)
	var dateFields []dateFieldSpec
	extractSchemaMetadata(rootMap, nil, nil, &dateFields, fieldCodes, requiredCodes)

	hydrated := hydrateSchemaTree(doc, s.cfg, true)
	docURL := "https://wsctl.local/schemas/" + meta.FileName
	if m, ok := hydrated.(map[string]any); ok {
		if idStr, ok := m["$id"].(string); ok && idStr != "" {
			docURL = idStr
		}
	}

	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	if err := compiler.AddResource(docURL, hydrated); err != nil {
		return nil, fmt.Errorf("加载 schema %s 失败：%w", entityID, err)
	}
	compiledSch, err := compiler.Compile(docURL)
	if err != nil {
		return nil, fmt.Errorf("编译 schema %s 失败：%w", entityID, err)
	}

	ce := &compiledEntity{
		meta:          meta,
		schema:        compiledSch,
		deprecated:    deprecated,
		dateFields:    dateFields,
		fieldCodes:    fieldCodes,
		requiredCodes: requiredCodes,
	}

	s.mu.Lock()
	if existing, ok := s.compiled[entityID]; ok {
		s.mu.Unlock()
		return existing, nil
	}
	s.compiled[entityID] = ce
	s.mu.Unlock()
	return ce, nil
}

func extractDeprecated(rootMap map[string]any) map[string]deprecatedRule {
	out := make(map[string]deprecatedRule)
	raw, ok := rootMap["x-ws-deprecated"].(map[string]any)
	if !ok {
		return out
	}
	for k, v := range raw {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		code, _ := m["code"].(string)
		if code == "" {
			code = "WS-SCHEMA-002"
		}
		msg, _ := m["message"].(string)
		if msg == "" {
			msg = fmt.Sprintf("字段 %s 已废弃", k)
		}
		out[k] = deprecatedRule{Code: code, Message: msg}
	}
	return out
}

func extractRequiredSet(obj map[string]any) map[string]bool {
	req := make(map[string]bool)
	if arr, ok := obj["required"].([]any); ok {
		for _, item := range arr {
			if s, ok := item.(string); ok {
				req[s] = true
			}
		}
	}
	return req
}

func schemaAllowsNull(prop map[string]any) bool {
	switch t := prop["type"].(type) {
	case string:
		return t == "null"
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && s == "null" {
				return true
			}
		}
	}
	return false
}

func extractSchemaMetadata(
	obj map[string]any,
	pathPattern []string,
	parentRequired map[string]bool,
	dateFields *[]dateFieldSpec,
	fieldCodes map[string]string,
	requiredCodes map[string]string,
) {
	if obj == nil {
		return
	}
	if code, ok := obj["x-ws-code"].(string); ok && code != "" && len(pathPattern) > 0 {
		fieldCodes[strings.Join(pathPattern, "/")] = code
	}
	if rc, ok := obj["x-ws-required-code"].(string); ok && rc != "" && len(pathPattern) > 0 {
		requiredCodes[strings.Join(pathPattern, "/")] = rc
	}
	if thenObj, ok := obj["then"].(map[string]any); ok {
		if rc, ok := thenObj["x-ws-required-code"].(string); ok && rc != "" {
			for reqKey := range extractRequiredSet(thenObj) {
				p := append(append([]string(nil), pathPattern...), reqKey)
				requiredCodes[strings.Join(p, "/")] = rc
			}
		}
		extractSchemaMetadata(thenObj, pathPattern, parentRequired, dateFields, fieldCodes, requiredCodes)
	}
	if elseObj, ok := obj["else"].(map[string]any); ok {
		extractSchemaMetadata(elseObj, pathPattern, parentRequired, dateFields, fieldCodes, requiredCodes)
	}

	if fmtStr, _ := obj["format"].(string); fmtStr == "date" && len(pathPattern) > 0 {
		lastKey := pathPattern[len(pathPattern)-1]
		*dateFields = append(*dateFields, dateFieldSpec{
			Path:      append([]string(nil), pathPattern...),
			AllowNull: schemaAllowsNull(obj),
			Required:  parentRequired[lastKey],
		})
	}

	reqSet := extractRequiredSet(obj)
	if props, ok := obj["properties"].(map[string]any); ok {
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sub, ok := props[k].(map[string]any)
			if !ok {
				continue
			}
			nextPath := append(append([]string(nil), pathPattern...), k)
			extractSchemaMetadata(sub, nextPath, reqSet, dateFields, fieldCodes, requiredCodes)
		}
	}

	if items, ok := obj["items"].(map[string]any); ok {
		nextPath := append(append([]string(nil), pathPattern...), "*")
		extractSchemaMetadata(items, nextPath, map[string]bool{}, dateFields, fieldCodes, requiredCodes)
	}
}
