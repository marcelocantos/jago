// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Node is one node of javac's attributed tree, as exported. Kind is a
// com.sun.source.tree.Tree.Kind name.
type Node struct {
	Kind string
	Line int
	// Type is the node's resolved type in signature form
	// ("Ljava/util/List<Ljava/lang/String;>;", "I"); empty for nodes
	// that have none (statements).
	Type string
	Sym  *Symbol
	// Captured is set when Type contains a captured wildcard, which is
	// written as the capture's upper bound: javac's own type has no
	// name that could be written.
	Captured bool
	// Props holds the tree's properties by name: *Node, []*Node,
	// string, bool, float64 (small integers), *Literal, []string, or
	// []any for a list of lists.
	Props map[string]any
}

// Symbol is what a name resolved to.
type Symbol struct {
	Kind  string `json:"k"` // javax.lang.model.element.ElementKind
	Name  string `json:"n"`
	Owner string `json:"o"` // binary name with slashes; the class itself for types
	Desc  string `json:"d"` // erased descriptor, for fields and methods
	// Generic is the method's type as declared, with type variables.
	Generic string `json:"g"`
	// TypeParams are a method's own type parameter names, in declared
	// order.
	TypeParams []string        `json:"tp"`
	Varargs    bool            `json:"va"`
	Static     bool            `json:"st"`
	Private    bool            `json:"pv"`
	Abstract   bool            `json:"ab"`
	Final      bool            `json:"fi"`
	Default    bool            `json:"df"`
	ID         int             `json:"id"` // distinguishes local variables
	Const      json.RawMessage `json:"cv"`
}

// Literal is a long, float, double or char constant.
type Literal struct {
	Type  string // Long, Float, Double, Character
	Int   int64
	Float float64
}

// Unit is one exported top-level class.
type Unit struct {
	File  string
	Class string
	Tree  *Node
}

type rawNode struct {
	K string                     `json:"k"`
	L int                        `json:"l"`
	T string                     `json:"t"`
	S *Symbol                    `json:"s"`
	C bool                       `json:"cap"`
	P map[string]json.RawMessage `json:"p"`
}

func (n *Node) UnmarshalJSON(data []byte) error {
	var r rawNode
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	n.Kind, n.Line, n.Type, n.Sym, n.Captured = r.K, r.L, r.T, r.S, r.C
	n.Props = make(map[string]any, len(r.P))
	for k, v := range r.P {
		x, err := decodeValue(v)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", r.K, k, err)
		}
		n.Props[k] = x
	}
	return nil
}

func decodeValue(v json.RawMessage) (any, error) {
	s := strings.TrimSpace(string(v))
	switch {
	case strings.HasPrefix(s, `{"k"`):
		n := &Node{}
		return n, json.Unmarshal(v, n)
	case strings.HasPrefix(s, `{"lit"`):
		return DecodeLiteral(v)
	case strings.HasPrefix(s, "["):
		var items []json.RawMessage
		if err := json.Unmarshal(v, &items); err != nil {
			return nil, err
		}
		nodes := make([]*Node, 0, len(items))
		var strs []string
		var mixed []any
		plain := true
		for _, it := range items {
			x, err := decodeValue(it)
			if err != nil {
				return nil, err
			}
			mixed = append(mixed, x)
			switch x := x.(type) {
			case *Node:
				nodes = append(nodes, x)
			case string:
				strs = append(strs, x)
			default:
				plain = false
			}
		}
		// A list of lists (the annotations on each array dimension) or
		// of other values is kept as it is.
		if !plain || (len(nodes) > 0 && len(strs) > 0) {
			return mixed, nil
		}
		if strs != nil {
			return strs, nil
		}
		return nodes, nil
	default:
		var x any
		return x, json.Unmarshal(v, &x)
	}
}

// DecodeLiteral decodes a tagged long, float, double or char constant.
func DecodeLiteral(v json.RawMessage) (*Literal, error) {
	var raw struct {
		Lit string          `json:"lit"`
		V   json.RawMessage `json:"v"`
	}
	if err := json.Unmarshal(v, &raw); err != nil {
		return nil, err
	}
	lit := &Literal{Type: raw.Lit}
	text := strings.Trim(string(raw.V), `"`)
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil, err
	}
	switch raw.Lit {
	case "Double":
		lit.Float = math.Float64frombits(uint64(n))
	case "Float":
		lit.Float = float64(math.Float32frombits(uint32(n)))
	default:
		lit.Int = n
	}
	return lit, nil
}

// Constant returns a symbol's compile-time constant: nil when it has
// none, else a bool, a float64 holding a byte, short or int, a string,
// or a *Literal for long, float, double and char.
func (s *Symbol) Constant() (any, error) {
	if s == nil || len(s.Const) == 0 {
		return nil, nil
	}
	if strings.HasPrefix(strings.TrimSpace(string(s.Const)), `{"lit"`) {
		return DecodeLiteral(s.Const)
	}
	var v any
	err := json.Unmarshal(s.Const, &v)
	return v, err
}

// Child returns the node-valued property, or nil.
func (n *Node) Child(name string) *Node {
	if n == nil {
		return nil
	}
	c, _ := n.Props[name].(*Node)
	return c
}

// Children returns the node-list property, or nil.
func (n *Node) Children(name string) []*Node {
	if n == nil {
		return nil
	}
	c, _ := n.Props[name].([]*Node)
	return c
}

// Str returns the string property, or "".
func (n *Node) Str(name string) string {
	if n == nil {
		return ""
	}
	s, _ := n.Props[name].(string)
	return s
}

// Bool returns the boolean property.
func (n *Node) Bool(name string) bool {
	if n == nil {
		return false
	}
	b, _ := n.Props[name].(bool)
	return b
}

// Walk calls f for n and every node below it, parents first. When f
// returns false the node's children are skipped.
func (n *Node) Walk(f func(*Node) bool) {
	if n == nil || !f(n) {
		return
	}
	keys := make([]string, 0, len(n.Props))
	for k := range n.Props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch v := n.Props[k].(type) {
		case *Node:
			v.Walk(f)
		case []*Node:
			for _, c := range v {
				c.Walk(f)
			}
		case []any:
			walkAny(v, f)
		}
	}
}

// walkAny descends into a list of lists.
func walkAny(items []any, f func(*Node) bool) {
	for _, it := range items {
		switch v := it.(type) {
		case *Node:
			v.Walk(f)
		case []*Node:
			for _, c := range v {
				c.Walk(f)
			}
		case []any:
			walkAny(v, f)
		}
	}
}

// Load reads every unit that Export wrote to dir, sorted by class.
func Load(dir string) ([]*Unit, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var units []*Unit
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == "summary.json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		u := &Unit{}
		raw := struct {
			File  *string `json:"file"`
			Class *string `json:"class"`
			Tree  **Node  `json:"tree"`
		}{&u.File, &u.Class, &u.Tree}
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		units = append(units, u)
	}
	sort.Slice(units, func(i, j int) bool { return units[i].Class < units[j].Class })
	return units, nil
}
