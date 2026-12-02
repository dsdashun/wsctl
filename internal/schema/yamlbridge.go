package schema

import (
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func unwrapNode(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && depth < 16; depth++ {
		switch n.Kind {
		case yaml.DocumentNode:
			if len(n.Content) == 0 {
				return nil
			}
			n = n.Content[0]
		case yaml.AliasNode:
			n = n.Alias
		default:
			return n
		}
	}
	return n
}

// NodeToValue converts a yaml.Node AST into JSON-compatible Go values while preserving scalar types.
func NodeToValue(root *yaml.Node) any {
	return nodeToValueDepth(root, 0)
}

func nodeToValueDepth(n *yaml.Node, depth int) any {
	if depth > 64 {
		return nil
	}
	n = unwrapNode(n)
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			kNode := unwrapNode(n.Content[i])
			if kNode == nil {
				continue
			}
			out[kNode.Value] = nodeToValueDepth(n.Content[i+1], depth+1)
		}
		return out
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, ch := range n.Content {
			out = append(out, nodeToValueDepth(ch, depth+1))
		}
		return out
	case yaml.ScalarNode:
		switch n.Tag {
		case "!!null":
			return nil
		case "!!bool":
			if b, err := strconv.ParseBool(strings.TrimSpace(n.Value)); err == nil {
				return b
			}
			return n.Value
		case "!!int":
			if iv, err := strconv.ParseInt(strings.TrimSpace(n.Value), 10, 64); err == nil {
				return iv
			}
			if fv, err := strconv.ParseFloat(strings.TrimSpace(n.Value), 64); err == nil {
				return fv
			}
			return n.Value
		case "!!float":
			if fv, err := strconv.ParseFloat(strings.TrimSpace(n.Value), 64); err == nil {
				return fv
			}
			return n.Value
		default:
			// !!str, !!timestamp (bare ISO dates), etc.
			return n.Value
		}
	default:
		return nil
	}
}

// LookupNode resolves path tokens inside a yaml.Node mapping/sequence tree.
func LookupNode(root *yaml.Node, tokens []string) (*yaml.Node, bool) {
	cur := unwrapNode(root)
	if cur == nil {
		return nil, false
	}
	for _, tok := range tokens {
		cur = unwrapNode(cur)
		if cur == nil {
			return nil, false
		}
		switch cur.Kind {
		case yaml.MappingNode:
			var found *yaml.Node
			for i := 0; i+1 < len(cur.Content); i += 2 {
				kNode := unwrapNode(cur.Content[i])
				if kNode != nil && kNode.Value == tok {
					found = cur.Content[i+1]
					break
				}
			}
			if found == nil {
				return cur, false
			}
			cur = found
		case yaml.SequenceNode:
			idx, err := strconv.Atoi(tok)
			if err != nil || idx < 0 || idx >= len(cur.Content) {
				return cur, false
			}
			cur = cur.Content[idx]
		default:
			return cur, false
		}
	}
	return unwrapNode(cur), true
}

// PosByPath returns the 1-based (Line, Column) for the value node at tokens, with parent fallback.
func PosByPath(root *yaml.Node, tokens []string) (int, int) {
	cur := unwrapNode(root)
	if cur == nil {
		return 1, 1
	}
	lastLine, lastCol := 1, 1
	if cur.Line > 0 {
		lastLine, lastCol = cur.Line, cur.Column
	}
	for _, tok := range tokens {
		cur = unwrapNode(cur)
		if cur == nil {
			return lastLine, lastCol
		}
		if cur.Line > 0 {
			lastLine, lastCol = cur.Line, cur.Column
		}
		switch cur.Kind {
		case yaml.MappingNode:
			var next *yaml.Node
			var keyNode *yaml.Node
			for i := 0; i+1 < len(cur.Content); i += 2 {
				kNode := unwrapNode(cur.Content[i])
				if kNode != nil && kNode.Value == tok {
					keyNode = kNode
					next = cur.Content[i+1]
					break
				}
			}
			if next == nil {
				return lastLine, lastCol
			}
			if keyNode != nil && keyNode.Line > 0 {
				lastLine, lastCol = keyNode.Line, keyNode.Column
			}
			cur = next
		case yaml.SequenceNode:
			idx, err := strconv.Atoi(tok)
			if err != nil || idx < 0 || idx >= len(cur.Content) {
				return lastLine, lastCol
			}
			cur = cur.Content[idx]
		default:
			return lastLine, lastCol
		}
	}
	if cur != nil && cur.Line > 0 {
		return cur.Line, cur.Column
	}
	return lastLine, lastCol
}

// KeyPosByPath returns the 1-based (Line, Column) for a specific mapping key under parentTokens.
func KeyPosByPath(root *yaml.Node, parentTokens []string, key string) (int, int) {
	parent, ok := LookupNode(root, parentTokens)
	if ok && parent != nil && parent.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(parent.Content); i += 2 {
			kNode := unwrapNode(parent.Content[i])
			if kNode != nil && kNode.Value == key {
				if kNode.Line > 0 {
					return kNode.Line, kNode.Column
				}
				break
			}
		}
	}
	return PosByPath(root, parentTokens)
}
