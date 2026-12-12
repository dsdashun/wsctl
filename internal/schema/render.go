package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// RenderList renders the registered entity schema table in text, md, or json format.
func RenderList(format string) (string, error) {
	entities := Entities()
	switch format {
	case "", "md":
		var b strings.Builder
		b.WriteString("# 内置实体 Schema 清单\n\n")
		b.WriteString("| 实体 ID | 工作区形态 | 适用路径 | 说明 |\n")
		b.WriteString("|---|---|---|---|\n")
		for _, em := range entities {
			fmt.Fprintf(&b, "| `%s` | %s | `%s` | %s |\n", em.ID, entityMode(em.ID), em.PathPattern, em.Summary)
		}
		return b.String(), nil
	case "text":
		var b strings.Builder
		for _, em := range entities {
			fmt.Fprintf(&b, "%-14s %s %-42s %s\n", em.ID, entityMode(em.ID), em.PathPattern, em.Summary)
		}
		return b.String(), nil
	case "json":
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(map[string]any{"entities": entities}); err != nil {
			return "", err
		}
		return buf.String(), nil
	default:
		return "", fmt.Errorf("不支持的输出格式：%q", format)
	}
}

func entityMode(id string) string {
	if strings.HasPrefix(id, "repo-") {
		return "标准 Layer"
	}
	return "知识工作区"
}

// RenderMarkdown renders a human-readable Markdown field table for entityID.
func RenderMarkdown(entityID string, cfg *config.Config, raw bool) (string, error) {
	meta, ok := findEntityMeta(entityID)
	if !ok {
		return "", fmt.Errorf("未知实体 schema：%q", entityID)
	}
	rawBytes, err := RawJSON(entityID)
	if err != nil {
		return "", err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawBytes))
	if err != nil {
		return "", err
	}
	rootMap, ok := doc.(map[string]any)
	if !ok {
		return "", fmt.Errorf("schema %s 格式错误", entityID)
	}

	reqSet := extractRequiredSet(rootMap)
	props, _ := rootMap["properties"].(map[string]any)
	propNames := make([]string, 0, len(props))
	for k := range props {
		propNames = append(propNames, k)
	}
	sort.Strings(propNames)

	var b strings.Builder
	fmt.Fprintf(&b, "# `%s` Schema 字段说明\n\n", meta.ID)
	fmt.Fprintf(&b, "- 适用路径：`%s`\n", meta.PathPattern)
	if title, _ := rootMap["title"].(string); title != "" {
		fmt.Fprintf(&b, "- 名称：%s\n", title)
	}
	if desc, _ := rootMap["description"].(string); desc != "" {
		fmt.Fprintf(&b, "- 说明：%s\n", desc)
	}
	if !raw && cfg != nil {
		fmt.Fprintf(&b, "- 工作区枚举：已结合 `%s` 注入动态枚举\n", cfg.Workspace.Name)
	} else {
		b.WriteString("- 工作区枚举：未注入（`--raw` 或未命中 `.ws.yaml`）\n")
	}
	b.WriteString("\n| 字段 | 类型 | 必填 | 约束 / 枚举 | 说明 |\n")
	b.WriteString("|---|---|---|---|---|\n")

	for _, name := range propNames {
		pMap, ok := props[name].(map[string]any)
		if !ok {
			continue
		}
		reqStr := "否"
		if reqSet[name] {
			reqStr = "是"
		}
		typeStr := formatSchemaType(pMap)
		constraintStr := formatSchemaConstraint(pMap, cfg, raw)
		descStr, _ := pMap["description"].(string)
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s | %s |\n", name, typeStr, reqStr, constraintStr, descStr)
	}

	dep := extractDeprecated(rootMap)
	if len(dep) > 0 {
		b.WriteString("\n## 废弃与禁用字段\n\n")
		b.WriteString("| 字段 | 规则码 | 提示 |\n")
		b.WriteString("|---|---|---|\n")
		depKeys := make([]string, 0, len(dep))
		for k := range dep {
			depKeys = append(depKeys, k)
		}
		sort.Strings(depKeys)
		for _, k := range depKeys {
			r := dep[k]
			fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", k, r.Code, r.Message)
		}
	}

	return b.String(), nil
}

func formatSchemaType(p map[string]any) string {
	switch t := p["type"].(type) {
	case string:
		if f, _ := p["format"].(string); f != "" {
			return t + " (" + f + ")"
		}
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				parts = append(parts, s)
			}
		}
		base := strings.Join(parts, " \\| ")
		if f, _ := p["format"].(string); f != "" {
			return base + " (" + f + ")"
		}
		return base
	default:
		return "any"
	}
}

func formatSchemaConstraint(p map[string]any, cfg *config.Config, raw bool) string {
	var notes []string
	if enumArr, ok := p["enum"].([]any); ok && len(enumArr) > 0 {
		vals := make([]string, 0, len(enumArr))
		for _, item := range enumArr {
			vals = append(vals, fmt.Sprintf("`%v`", item))
		}
		notes = append(notes, strings.Join(vals, ", "))
	}
	if src, ok := p["x-ws-enum"].(string); ok && src != "" {
		if !raw && cfg != nil {
			if vals, ok := resolveEnumValues(src, cfg); ok {
				quoted := make([]string, len(vals))
				for i, v := range vals {
					quoted[i] = fmt.Sprintf("`%s`", v)
				}
				notes = append(notes, strings.Join(quoted, ", "))
			} else {
				notes = append(notes, fmt.Sprintf("动态 `%s`", src))
			}
		} else {
			notes = append(notes, fmt.Sprintf("动态 `%s`", src))
		}
	}
	if pat, ok := p["pattern"].(string); ok && pat != "" && pat != `\S` {
		notes = append(notes, fmt.Sprintf("正则 `%s`", pat))
	}
	if len(notes) == 0 {
		return "—"
	}
	return strings.Join(notes, "；")
}
