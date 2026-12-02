package schema

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"gopkg.in/yaml.v3"
)

// Validate runs deprecated-field, bare-date AST, and JSON Schema checks on doc.
// Returns true when zero errors were emitted for this validation pass.
func (s *Set) Validate(entityID string, doc *frontmatter.Document, rel string, col *diag.Collector) bool {
	if doc == nil {
		return false
	}
	ce, err := s.getCompiled(entityID)
	if err != nil {
		col.Errorf("WS-FM-002", rel, 1, 1, "加载实体校验规则 %s 失败：%v", entityID, err)
		return false
	}

	hasErr := false

	// 1. Deprecated fields check
	deprecatedHit := make(map[string]bool)
	depKeys := make([]string, 0, len(ce.deprecated))
	for k := range ce.deprecated {
		depKeys = append(depKeys, k)
	}
	sort.Strings(depKeys)
	for _, k := range depKeys {
		if doc.Has(k) {
			rule := ce.deprecated[k]
			ln, cn := doc.FieldPos(k)
			col.Error(rule.Code, rel, ln, cn, rule.Message)
			deprecatedHit[k] = true
			hasErr = true
		}
	}

	// 2. AST bare ISO date checks
	dateErrored := make(map[string]bool)
	rootNode := unwrapNode(doc.Root)
	for _, df := range ce.dateFields {
		if checkDateFieldAST(rootNode, nil, df.Path, df, rel, col, dateErrored) {
			hasErr = true
		}
	}

	// 3. Standard JSON Schema validation
	val := NodeToValue(doc.Root)
	if val == nil {
		val = map[string]any{}
	}
	vErr := ce.schema.Validate(val)
	if vErr == nil {
		return !hasErr
	}

	ve, ok := vErr.(*jsonschema.ValidationError)
	if !ok {
		col.Errorf("WS-SCHEMA-003", rel, 1, 1, "%v", vErr)
		return false
	}

	// 4. Map leaf ValidationErrors with exact yaml.Node positions and deduplication
	var leaves []*jsonschema.ValidationError
	collectLeafErrors(ve, &leaves)
	if len(leaves) == 0 {
		leaves = []*jsonschema.ValidationError{ve}
	}

	seenMsg := make(map[string]bool)
	for _, leaf := range leaves {
		switch k := leaf.ErrorKind.(type) {
		case *kind.AdditionalProperties:
			props := append([]string(nil), k.Properties...)
			sort.Strings(props)
			for _, prop := range props {
				if len(leaf.InstanceLocation) == 0 && deprecatedHit[prop] {
					continue
				}
				ln, cn := KeyPosByPath(doc.Root, leaf.InstanceLocation, prop)
				dedupKey := fmt.Sprintf("WS-SCHEMA-007:%d:%d:%s", ln, cn, prop)
				if seenMsg[dedupKey] {
					continue
				}
				seenMsg[dedupKey] = true
				col.Errorf("WS-SCHEMA-007", rel, ln, cn, "未声明的字段 %s", prop)
				hasErr = true
			}
		case *kind.Required:
			missing := append([]string(nil), k.Missing...)
			sort.Strings(missing)
			for _, reqKey := range missing {
				fullPath := append(append([]string(nil), leaf.InstanceLocation...), reqKey)
				pathStr := strings.Join(fullPath, "/")
				if dateErrored[pathStr] {
					continue
				}
				ln, cn := PosByPath(doc.Root, leaf.InstanceLocation)
				code := ce.requiredCodeForPath(fullPath, "WS-SCHEMA-001")
				dedupKey := fmt.Sprintf("%s:%d:%d:%s", code, ln, cn, pathStr)
				if seenMsg[dedupKey] {
					continue
				}
				seenMsg[dedupKey] = true
				col.Errorf(code, rel, ln, cn, "缺少字段 %s", formatFieldDisplay(fullPath))
				hasErr = true
			}
		default:
			pathStr := strings.Join(leaf.InstanceLocation, "/")
			if dateErrored[pathStr] {
				continue
			}
			ln, cn := PosByPath(doc.Root, leaf.InstanceLocation)
			code := ce.codeForPath(leaf.InstanceLocation, "WS-SCHEMA-003")
			msg := formatLeafMessage(leaf)
			dedupKey := fmt.Sprintf("%s:%d:%d:%s:%s", code, ln, cn, pathStr, msg)
			if seenMsg[dedupKey] {
				continue
			}
			seenMsg[dedupKey] = true
			col.Error(code, rel, ln, cn, msg)
			hasErr = true
		}
	}

	return !hasErr
}

func checkDateFieldAST(
	cur *yaml.Node,
	tokensSoFar []string,
	patternRest []string,
	df dateFieldSpec,
	rel string,
	col *diag.Collector,
	dateErrored map[string]bool,
) bool {
	if cur == nil || len(patternRest) == 0 {
		return false
	}
	cur = unwrapNode(cur)
	if cur == nil {
		return false
	}

	if len(patternRest) == 1 {
		key := patternRest[0]
		if cur.Kind != yaml.MappingNode {
			return false
		}
		var vNode *yaml.Node
		found := false
		for i := 0; i+1 < len(cur.Content); i += 2 {
			kNode := unwrapNode(cur.Content[i])
			if kNode != nil && kNode.Value == key {
				vNode = cur.Content[i+1]
				found = true
				break
			}
		}
		fullTokens := append(append([]string(nil), tokensSoFar...), key)
		fullKey := strings.Join(fullTokens, "/")
		displayField := formatFieldDisplay(fullTokens)

		if !found {
			if df.Required && !df.AllowNull {
				ln, cn := 1, 1
				if cur.Line > 0 {
					ln, cn = cur.Line, cur.Column
				}
				col.Errorf("WS-DATE-001", rel, ln, cn, "%s 缺少日期", displayField)
				dateErrored[fullKey] = true
				return true
			}
			return false
		}

		vUnwrapped := unwrapNode(vNode)
		ln, cn := 1, 1
		if vUnwrapped != nil && vUnwrapped.Line > 0 {
			ln, cn = vUnwrapped.Line, vUnwrapped.Column
		} else if cur.Line > 0 {
			ln, cn = cur.Line, cur.Column
		}
		_, _, kind := frontmatter.ParseBareDate(vUnwrapped, df.AllowNull)
		switch kind {
		case frontmatter.DateOK:
			return false
		case frontmatter.DateQuoted:
			valStr := ""
			if vUnwrapped != nil {
				valStr = vUnwrapped.Value
			}
			col.Errorf("WS-DATE-002", rel, ln, cn, "%s 日期不应加引号，须使用裸 ISO 格式 YYYY-MM-DD（当前为 %q）", displayField, valStr)
			dateErrored[fullKey] = true
			return true
		case frontmatter.DateMissing:
			col.Errorf("WS-DATE-001", rel, ln, cn, "%s 缺少日期", displayField)
			dateErrored[fullKey] = true
			return true
		default:
			valStr := ""
			if vUnwrapped != nil {
				valStr = vUnwrapped.Value
			}
			col.Errorf("WS-DATE-003", rel, ln, cn, "%s 日期格式应为 YYYY-MM-DD，实际为 %q", displayField, valStr)
			dateErrored[fullKey] = true
			return true
		}
	}

	seg := patternRest[0]
	if seg == "*" {
		if cur.Kind != yaml.SequenceNode {
			return false
		}
		anyErr := false
		for idx, item := range cur.Content {
			nextTokens := append(append([]string(nil), tokensSoFar...), strconv.Itoa(idx))
			if checkDateFieldAST(item, nextTokens, patternRest[1:], df, rel, col, dateErrored) {
				anyErr = true
			}
		}
		return anyErr
	}

	if cur.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(cur.Content); i += 2 {
		kNode := unwrapNode(cur.Content[i])
		if kNode != nil && kNode.Value == seg {
			nextTokens := append(append([]string(nil), tokensSoFar...), seg)
			return checkDateFieldAST(cur.Content[i+1], nextTokens, patternRest[1:], df, rel, col, dateErrored)
		}
	}
	return false
}

func normalizePatternKey(tokens []string) string {
	if len(tokens) == 0 {
		return ""
	}
	norm := make([]string, len(tokens))
	for i, t := range tokens {
		if _, err := strconv.Atoi(t); err == nil {
			norm[i] = "*"
		} else {
			norm[i] = t
		}
	}
	return strings.Join(norm, "/")
}

func (ce *compiledEntity) codeForPath(tokens []string, fallback string) string {
	key := normalizePatternKey(tokens)
	if c, ok := ce.fieldCodes[key]; ok {
		return c
	}
	return fallback
}

func (ce *compiledEntity) requiredCodeForPath(tokens []string, fallback string) string {
	key := normalizePatternKey(tokens)
	if c, ok := ce.requiredCodes[key]; ok {
		return c
	}
	return fallback
}

func collectLeafErrors(ve *jsonschema.ValidationError, out *[]*jsonschema.ValidationError) {
	if ve == nil {
		return
	}
	if len(ve.Causes) == 0 {
		*out = append(*out, ve)
		return
	}
	for _, c := range ve.Causes {
		collectLeafErrors(c, out)
	}
}

func formatFieldDisplay(tokens []string) string {
	if len(tokens) == 0 {
		return "frontmatter"
	}
	var b strings.Builder
	for i, t := range tokens {
		if idx, err := strconv.Atoi(t); err == nil {
			fmt.Fprintf(&b, "[%d]", idx)
			continue
		}
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(t)
	}
	return b.String()
}

func formatLeafMessage(ve *jsonschema.ValidationError) string {
	field := formatFieldDisplay(ve.InstanceLocation)
	switch k := ve.ErrorKind.(type) {
	case *kind.Enum:
		return fmt.Sprintf("%s 不在枚举内：%v", field, k.Got)
	case *kind.Type:
		return fmt.Sprintf("%s 类型应为 %s，实际为 %s", field, strings.Join(k.Want, " 或 "), k.Got)
	case *kind.MinLength:
		return fmt.Sprintf("%s 不能为空", field)
	case *kind.Pattern:
		if k.Want == `\S` {
			return fmt.Sprintf("%s 不能为空或仅含空白", field)
		}
		return fmt.Sprintf("%s 格式不符合约束（须匹配 %s）", field, k.Want)
	case *kind.MinItems:
		return fmt.Sprintf("%s 至少需要 %d 项", field, k.Want)
	case *kind.UniqueItems:
		return fmt.Sprintf("%s 不能包含重复项", field)
	case *kind.Format:
		return fmt.Sprintf("%s 格式不符合 %s：%v", field, k.Want, k.Got)
	case *kind.Const:
		return fmt.Sprintf("%s 必须为 %v", field, k.Want)
	default:
		return fmt.Sprintf("%s 校验失败：%v", field, ve.Error())
	}
}
