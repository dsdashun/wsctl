package frontmatter

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type DateErrorKind int

const (
	DateOK DateErrorKind = iota
	DateMissing
	DateQuoted
	DateInvalidFormat
)

var isoDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type Document struct {
	Root           *yaml.Node
	Keys           map[string]*yaml.Node
	ValueNodes     map[string]*yaml.Node
	Body           string
	BodyStartLine  int
	RawFrontmatter string
}

type FieldKind int

const (
	FieldString FieldKind = iota
	FieldDate
	FieldNullDate
	FieldStringList
)

type OrderedField struct {
	Key     string
	Kind    FieldKind
	StrVal  string
	DateVal *time.Time
	ListVal []string
}

func shiftLines(n *yaml.Node, delta int) {
	if n == nil {
		return
	}
	if n.Line > 0 {
		n.Line += delta
	}
	for _, ch := range n.Content {
		shiftLines(ch, delta)
	}
}

func Split(content string) (*Document, bool, error) {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return nil, false, nil
	}
	rest := norm[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	var rawFM, body string
	var bodyStartLine int
	if idx >= 0 {
		rawFM = rest[:idx]
		body = rest[idx+len("\n---\n"):]
		bodyStartLine = 2 + strings.Count(rawFM, "\n") + 2
	} else if strings.HasSuffix(rest, "\n---") {
		rawFM = rest[:len(rest)-len("\n---")]
		body = ""
		bodyStartLine = 2 + strings.Count(rawFM, "\n") + 2
	} else {
		return nil, false, nil
	}

	var docNode yaml.Node
	if err := yaml.Unmarshal([]byte(rawFM), &docNode); err != nil {
		return nil, true, err
	}

	// Shift lines by +1 because line 1 is "---"
	shiftLines(&docNode, 1)

	doc := &Document{
		Root:           &docNode,
		Keys:           make(map[string]*yaml.Node),
		ValueNodes:     make(map[string]*yaml.Node),
		Body:           body,
		BodyStartLine:  bodyStartLine,
		RawFrontmatter: rawFM,
	}

	if docNode.Kind == 0 || len(docNode.Content) == 0 {
		return doc, true, nil
	}
	top := docNode.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, true, errors.New("frontmatter 必须是映射")
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		kNode := top.Content[i]
		vNode := top.Content[i+1]
		doc.Keys[kNode.Value] = kNode
		doc.ValueNodes[kNode.Value] = vNode
	}
	return doc, true, nil
}

func ParseYAMLMapping(content string) (*Document, error) {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	var docNode yaml.Node
	if err := yaml.Unmarshal([]byte(norm), &docNode); err != nil {
		return nil, err
	}
	doc := &Document{
		Root:       &docNode,
		Keys:       make(map[string]*yaml.Node),
		ValueNodes: make(map[string]*yaml.Node),
	}
	if docNode.Kind == 0 || len(docNode.Content) == 0 {
		return doc, nil
	}
	top := docNode.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, errors.New("条目必须是映射")
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		kNode := top.Content[i]
		vNode := top.Content[i+1]
		doc.Keys[kNode.Value] = kNode
		doc.ValueNodes[kNode.Value] = vNode
	}
	return doc, nil
}

func ParseBareDate(node *yaml.Node, allowNull bool) (time.Time, bool, DateErrorKind) {
	if node == nil {
		if allowNull {
			return time.Time{}, true, DateOK
		}
		return time.Time{}, false, DateMissing
	}
	if node.Kind != yaml.ScalarNode {
		return time.Time{}, false, DateInvalidFormat
	}
	if node.Tag == "!!null" && node.Style == 0 {
		if allowNull {
			return time.Time{}, true, DateOK
		}
		return time.Time{}, false, DateMissing
	}
	val := strings.TrimSpace(node.Value)
	if node.Style != 0 {
		if isoDateRe.MatchString(val) {
			if _, err := time.Parse("2006-01-02", val); err == nil {
				return time.Time{}, false, DateQuoted
			}
		}
		return time.Time{}, false, DateInvalidFormat
	}
	if !isoDateRe.MatchString(val) {
		return time.Time{}, false, DateInvalidFormat
	}
	parsed, err := time.Parse("2006-01-02", val)
	if err != nil {
		return time.Time{}, false, DateInvalidFormat
	}
	return parsed, false, DateOK
}

func (d *Document) Has(key string) bool {
	if d == nil {
		return false
	}
	_, ok := d.ValueNodes[key]
	return ok
}

func (d *Document) FieldPos(key string) (int, int) {
	if d == nil {
		return 1, 1
	}
	if v, ok := d.ValueNodes[key]; ok && v != nil && v.Line > 0 {
		return v.Line, v.Column
	}
	if k, ok := d.Keys[key]; ok && k != nil && k.Line > 0 {
		return k.Line, k.Column
	}
	return 1, 1
}

func (d *Document) Node(key string) (*yaml.Node, bool) {
	if d == nil {
		return nil, false
	}
	n, ok := d.ValueNodes[key]
	return n, ok
}

func (d *Document) String(key string) (string, bool) {
	n, ok := d.Node(key)
	if !ok || n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return "", false
	}
	return n.Value, true
}

func (d *Document) StringSlice(key string) ([]string, bool, bool) {
	n, ok := d.Node(key)
	if !ok || n == nil {
		return nil, false, false
	}
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil, true, true
	}
	if n.Kind != yaml.SequenceNode {
		return nil, true, false
	}
	out := make([]string, 0, len(n.Content))
	for _, item := range n.Content {
		if item.Kind != yaml.ScalarNode || item.Tag == "!!null" {
			return nil, true, false
		}
		out = append(out, item.Value)
	}
	return out, true, true
}

func MarshalOrderedFrontmatter(fields []OrderedField) (string, error) {
	mapping := &yaml.Node{Kind: yaml.MappingNode}
	for _, f := range fields {
		kNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: f.Key}
		var vNode *yaml.Node
		switch f.Kind {
		case FieldString:
			vNode = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: f.StrVal}
		case FieldDate:
			if f.DateVal == nil {
				vNode = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
			} else {
				vNode = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Style: 0, Value: f.DateVal.Format("2006-01-02")}
			}
		case FieldNullDate:
			vNode = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
		case FieldStringList:
			vNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			for _, item := range f.ListVal {
				vNode.Content = append(vNode.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: item})
			}
		default:
			return "", fmt.Errorf("unknown field kind: %d", f.Kind)
		}
		mapping.Content = append(mapping.Content, kNode, vNode)
	}

	docNode := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{mapping}}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(docNode); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	dumped := strings.TrimRight(buf.String(), "\n")
	return "---\n" + dumped + "\n---\n", nil
}
