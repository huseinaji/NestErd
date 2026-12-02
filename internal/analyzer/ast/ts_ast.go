package ast

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/typescript/typescript"
)

// ParseResult wraps a parsed Tree-sitter syntax tree along with its source bytes.
type ParseResult struct {
	Tree   *sitter.Tree
	Source []byte
	IsTS   bool
}

// ParseSource parses TypeScript or JavaScript source bytes using Tree-sitter.
func ParseSource(filePath string, src []byte) (*ParseResult, error) {
	parser := sitter.NewParser()
	defer parser.Close()

	ext := strings.ToLower(filepath.Ext(filePath))
	isTS := ext == ".ts" || ext == ".tsx" || ext == ".mts" || ext == ".cts"
	if isTS {
		parser.SetLanguage(typescript.GetLanguage())
	} else {
		parser.SetLanguage(javascript.GetLanguage())
	}

	tree, err := parser.ParseCtx(context.Background(), nil, src)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filePath, err)
	}
	return &ParseResult{
		Tree:   tree,
		Source: src,
		IsTS:   isTS,
	}, nil
}

// Close releases underlying Tree-sitter memory.
func (p *ParseResult) Close() {
	if p != nil && p.Tree != nil {
		p.Tree.Close()
	}
}

// Text returns the exact source text for a CST/AST node.
func Text(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	return n.Content(src)
}

// Line returns the 1-based start line of a node.
func Line(n *sitter.Node) int {
	if n == nil {
		return 0
	}
	return int(n.StartPoint().Row) + 1
}

// Unquote strips surrounding single, double, or backtick quotes from a string literal.
func Unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '\'' && last == '\'') || (first == '"' && last == '"') || (first == '`' && last == '`') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// NamedChildren returns all named child nodes of parent.
func NamedChildren(n *sitter.Node) []*sitter.Node {
	if n == nil {
		return nil
	}
	count := int(n.NamedChildCount())
	out := make([]*sitter.Node, 0, count)
	for i := 0; i < count; i++ {
		if ch := n.NamedChild(i); ch != nil {
			out = append(out, ch)
		}
	}
	return out
}

// FindDescendants recursively collects all descendant nodes matching any of the given types.
func FindDescendants(root *sitter.Node, types ...string) []*sitter.Node {
	if root == nil {
		return nil
	}
	want := make(map[string]struct{}, len(types))
	for _, t := range types {
		want[t] = struct{}{}
	}
	var out []*sitter.Node
	var walk func(n *sitter.Node)
	walk = func(n *sitter.Node) {
		if _, ok := want[n.Type()]; ok {
			out = append(out, n)
		}
		for i := 0; i < int(n.NamedChildCount()); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(root)
	return out
}

// CallArgs returns the argument expression nodes of a call_expression.
func CallArgs(callNode *sitter.Node) []*sitter.Node {
	if callNode == nil {
		return nil
	}
	argsNode := callNode.ChildByFieldName("arguments")
	if argsNode == nil {
		for _, ch := range NamedChildren(callNode) {
			if ch.Type() == "arguments" {
				argsNode = ch
				break
			}
		}
	}
	if argsNode == nil {
		return nil
	}
	return NamedChildren(argsNode)
}

// ObjectProps parses an object literal AST node into a map of property key -> value node.
// Spread elements are ignored here and can be inspected via HasSpreadElements.
func ObjectProps(objNode *sitter.Node, src []byte) map[string]*sitter.Node {
	props := make(map[string]*sitter.Node)
	if objNode == nil || objNode.Type() != "object" {
		return props
	}
	for _, ch := range NamedChildren(objNode) {
		switch ch.Type() {
		case "pair":
			keyNode := ch.ChildByFieldName("key")
			valNode := ch.ChildByFieldName("value")
			if keyNode != nil && valNode != nil {
				key := Unquote(Text(keyNode, src))
				props[key] = valNode
			}
		case "shorthand_property_identifier":
			key := Text(ch, src)
			props[key] = ch
		}
	}
	return props
}

// HasSpreadElements reports whether an object or array literal contains spread syntax (...x).
func HasSpreadElements(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	for _, ch := range NamedChildren(n) {
		if ch.Type() == "spread_element" {
			return true
		}
	}
	return false
}

// ArrayItems returns named elements of an array literal node.
func ArrayItems(arrNode *sitter.Node) []*sitter.Node {
	if arrNode == nil || arrNode.Type() != "array" {
		return nil
	}
	return NamedChildren(arrNode)
}

// ExtractArrowTargetModel extracts the returned identifier from `() => ModelName` or `() => Models.User`.
func ExtractArrowTargetModel(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	if node.Type() == "identifier" {
		return Text(node, src)
	}
	if node.Type() == "arrow_function" {
		body := node.ChildByFieldName("body")
		if body == nil {
			children := NamedChildren(node)
			if len(children) > 0 {
				body = children[len(children)-1]
			}
		}
		return unwrapReturnExpr(body, src)
	}
	return ""
}

func unwrapReturnExpr(body *sitter.Node, src []byte) string {
	if body == nil {
		return ""
	}
	switch body.Type() {
	case "identifier":
		return Text(body, src)
	case "member_expression":
		prop := body.ChildByFieldName("property")
		if prop != nil {
			return Text(prop, src)
		}
		return Text(body, src)
	case "parenthesized_expression":
		for _, ch := range NamedChildren(body) {
			if res := unwrapReturnExpr(ch, src); res != "" {
				return res
			}
		}
	case "statement_block":
		for _, ch := range NamedChildren(body) {
			if ch.Type() == "return_statement" {
				for _, rch := range NamedChildren(ch) {
					if res := unwrapReturnExpr(rch, src); res != "" {
						return res
					}
				}
			}
		}
	}
	return ""
}

// ParseBoolLiteral parses true/false from an AST node.
func ParseBoolLiteral(n *sitter.Node, src []byte) (bool, bool) {
	if n == nil {
		return false, false
	}
	switch n.Type() {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	txt := strings.TrimSpace(Text(n, src))
	if txt == "true" {
		return true, true
	}
	if txt == "false" {
		return false, true
	}
	return false, false
}

// ParseStringLiteral returns the unquoted string if n is a string or simple template_string without substitutions.
func ParseStringLiteral(n *sitter.Node, src []byte) (string, bool) {
	if n == nil {
		return "", false
	}
	switch n.Type() {
	case "string":
		return Unquote(Text(n, src)), true
	case "template_string":
		if len(FindDescendants(n, "template_substitution")) > 0 {
			return "", false
		}
		return Unquote(Text(n, src)), true
	}
	return "", false
}
