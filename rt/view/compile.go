// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"slices"
	"strings"
)

// Compilation reads every th: attribute into a processor, resolves
// every fragment reference and refuses recursion. After it, the set of
// elements a rendering can reach is fixed, and nothing is parsed at
// render time.

type procKind int

const (
	pReplace procKind = iota
	pInsert
	pSwitch
	pCase
	pIf
	pUnless
	pWith
	pSet      // th:X sets X
	pText     // th:text
	pStrip    // the attribute is only removed
	pRemove   // th:remove="all"
	precNever = 1 << 30
)

// processor is one th: attribute, with Thymeleaf's precedence for it:
// an element's processors apply in that order, not in source order.
type processor struct {
	kind procKind
	prec int
	attr string // the th: attribute
	to   string // pSet: the attribute written
	e    expr
	// removeEmpty is Thymeleaf's "removable attribute": an empty value
	// removes the attribute instead of writing it empty.
	removeEmpty bool
	anyCase     bool // th:case="*"
	with        []assign
}

type assign struct {
	name string
	e    expr
}

type fragSig struct {
	name   string
	params []string
}

// setters are the attribute modifiers this pack implements, and
// whether an empty value removes the attribute.
var setters = map[string]bool{
	"href": false, "src": false, "class": true, "title": true,
}

func (t *template) refuse(n *node, err error) {
	t.errs = append(t.errs, fmt.Errorf("%s:%d: <%s>: %w", t.name, n.line, n.name, err))
}

// compile reads the th: attributes of every element. What it cannot
// honour refuses the template. params are the parameters of the
// enclosing th:fragments, the only variables a fragment may come from.
func (t *template) compile(nodes []*node, params []string) {
	for _, n := range nodes {
		if n.kind != nElem {
			continue
		}
		inner := t.compileElem(n, params)
		t.compile(n.children, inner)
	}
}

func (t *template) compileElem(n *node, params []string) []string {
	lowerName := strings.ToLower(n.name)
	if strings.HasPrefix(lowerName, "th:") || strings.HasPrefix(lowerName, "th-") {
		if n.name == "th:block" {
			n.block = true
		} else {
			t.refuse(n, unsupported("element <%s>", n.name))
		}
	}
	// th:fragment first: the element's own parameters are in scope for
	// its other attributes.
	for _, a := range n.attrs {
		if a.name != "th:fragment" {
			continue
		}
		s, err := decodeAttr(a.value)
		if err != nil {
			t.refuse(n, err)
		}
		sig, err := parseSignature(s)
		if err != nil {
			t.refuse(n, err)
		}
		n.fragment = sig
		params = append(slices.Clip(params), sig.params...)
	}
	for _, a := range n.attrs {
		lower := strings.ToLower(a.name)
		if strings.HasPrefix(lower, "data-th-") {
			t.refuse(n, unsupported("attribute %s", a.name))
			continue
		}
		if lower == "xmlns:th" {
			if a.name != lower {
				t.refuse(n, unsupported("attribute %s, not written in lower case", a.name))
			}
			n.procs = append(n.procs, &processor{kind: pStrip, prec: 1000, attr: a.name})
			continue
		}
		if !strings.HasPrefix(lower, "th:") {
			continue
		}
		if a.name != lower {
			t.refuse(n, unsupported("attribute %s, not written in lower case", a.name))
			continue
		}
		if !a.hasValue {
			t.refuse(n, unsupported("attribute %s without a value", a.name))
			continue
		}
		src, err := decodeAttr(a.value)
		if err != nil {
			t.refuse(n, fmt.Errorf("%s: %w", a.name, err))
			continue
		}
		t.compileAttr(n, a.name, src, params)
	}
	if n.block {
		for _, a := range n.attrs {
			if !strings.HasPrefix(a.name, "th:") {
				t.refuse(n, unsupported("attribute %s on th:block", a.name))
			}
		}
	}
	slices.SortStableFunc(n.procs, func(a, b *processor) int { return a.prec - b.prec })
	body := map[procKind]bool{}
	for _, p := range n.procs {
		body[p.kind] = true
	}
	if (body[pText] || body[pInsert]) && (n.void || n.selfClose) && !n.block {
		t.refuse(n, unsupported("a body written into a void or minimized element"))
	}
	if body[pText] && body[pInsert] {
		t.refuse(n, unsupported("th:text with th:insert"))
	}
	return params
}

func (t *template) compileAttr(n *node, attrName, src string, params []string) {
	name := attrName[len("th:"):]
	p := &processor{attr: attrName}
	parse := func(src string) expr {
		e, frags, err := expression(t, src)
		if err != nil {
			t.refuse(n, fmt.Errorf("%s=%q: %w", attrName, src, err))
			return nil
		}
		for _, f := range frags {
			t.frags = append(t.frags, &fragUse{node: n, frag: f})
		}
		return e
	}
	switch {
	case name == "fragment":
		p.kind, p.prec = pStrip, 1500
	case name == "replace", name == "insert":
		p.kind, p.prec = pReplace, 100
		if name == "insert" {
			p.kind = pInsert
		}
		p.e = parse(src)
		switch e := p.e.(type) {
		case nil, *fragExpr:
		case varExpr:
			if !slices.Contains(params, e.name) {
				t.refuse(n, unsupported("%s=%q: a fragment from a variable that no enclosing th:fragment declares", attrName, src))
			}
		default:
			t.refuse(n, unsupported("%s=%q: not a fragment expression", attrName, src))
		}
	case name == "switch":
		p.kind, p.prec, p.e = pSwitch, 250, parse(src)
	case name == "case":
		p.kind, p.prec = pCase, 275
		if strings.TrimSpace(src) == "*" {
			p.anyCase = true
		} else {
			p.e = parse(src)
		}
	case name == "if", name == "unless":
		p.kind, p.prec = pIf, 300
		if name == "unless" {
			p.kind, p.prec = pUnless, 400
		}
		p.e = parse(src)
	case name == "with":
		p.kind, p.prec = pWith, 600
		parts, err := splitArgs(src)
		if err != nil || len(parts) == 0 {
			t.refuse(n, unsupported("th:with=%q", src))
		}
		for _, part := range parts {
			eq := strings.IndexByte(part, '=')
			if eq <= 0 || !spelName.MatchString(part) || spelName.FindString(part) != strings.TrimSpace(part[:max(eq, 0)]) {
				t.refuse(n, unsupported("th:with=%q", src))
				continue
			}
			p.with = append(p.with, assign{strings.TrimSpace(part[:eq]), parse(strings.TrimSpace(part[eq+1:]))})
		}
	case name == "text":
		p.kind, p.prec, p.e = pText, 1300, parse(src)
	case name == "remove":
		p.kind, p.prec = pRemove, 1600
		if strings.TrimSpace(src) != "all" {
			t.refuse(n, unsupported("th:remove=%q", src))
		}
	default:
		removeEmpty, ok := setters[name]
		if !ok {
			t.refuse(n, unsupported("attribute %s", attrName))
			return
		}
		p.kind, p.prec, p.to, p.removeEmpty, p.e = pSet, 1000, name, removeEmpty, parse(src)
	}
	n.procs = append(n.procs, p)
}

// parseSignature parses th:fragment: "name" or "name (p1, p2)".
func parseSignature(s string) (*fragSig, error) {
	s = strings.TrimSpace(s)
	sig := &fragSig{name: s}
	if open := strings.IndexByte(s, '('); open >= 0 {
		if !strings.HasSuffix(s, ")") {
			return sig, unsupported("th:fragment=%q", s)
		}
		sig.name = strings.TrimSpace(s[:open])
		for _, p := range strings.Split(s[open+1:len(s)-1], ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if !plainToken.MatchString(p) {
				return sig, unsupported("th:fragment=%q", s)
			}
			sig.params = append(sig.params, p)
		}
	}
	if !fragSelector.MatchString(sig.name) {
		return sig, unsupported("th:fragment=%q", s)
	}
	return sig, nil
}

// fragUse is one fragment expression and the element it is written on.
type fragUse struct {
	node *node
	frag *fragExpr
}

// selectFragment finds the elements a selector names: a th:fragment of
// that name or an element of that name, outermost matches only.
func (t *template) selectFragment(sel string) []*node {
	var out []*node
	var walk func(nodes []*node)
	walk = func(nodes []*node) {
		for _, n := range nodes {
			if n.kind != nElem {
				continue
			}
			if strings.EqualFold(n.name, sel) || n.fragment != nil && n.fragment.name == sel {
				out = append(out, n)
				continue
			}
			walk(n.children)
		}
	}
	walk(t.nodes)
	return out
}

// resolve binds every fragment expression to its elements, then
// refuses a fragment that can reach itself.
func (e *Engine) resolve() {
	uses := map[*node][]*fragExpr{}
	for _, name := range e.Templates() {
		t := e.templates[name]
		for _, u := range t.frags {
			target := t
			if u.frag.template != "" {
				t.refs = append(t.refs, u.frag.template)
				target = e.templates[u.frag.template]
				if target == nil {
					t.refuse(u.node, fmt.Errorf("unsupported: template %q is not found", u.frag.template))
					continue
				}
			}
			u.frag.nodes = target.selectFragment(u.frag.selector)
			if len(u.frag.nodes) == 0 {
				t.refuse(u.node, fmt.Errorf("unsupported: fragment %q is not found in template %q", u.frag.selector, target.name))
			}
			uses[u.node] = append(uses[u.node], u.frag)
		}
	}
	// Depth-first over the selected elements: each reaches what the
	// fragment expressions inside it select.
	state := map[*node]int{} // 1 on the path, 2 done
	var visit func(root *node)
	var within func(n *node)
	within = func(n *node) {
		for _, f := range uses[n] {
			for _, target := range f.nodes {
				if state[target] == 1 {
					n.tpl.refuse(n, unsupported("fragment %q reaches itself", f.selector))
					continue
				}
				visit(target)
			}
		}
		for _, c := range n.children {
			if c.kind == nElem {
				within(c)
			}
		}
	}
	visit = func(root *node) {
		if state[root] != 0 {
			return
		}
		state[root] = 1
		within(root)
		state[root] = 2
	}
	for _, name := range e.Templates() {
		for _, n := range e.templates[name].nodes {
			if n.kind == nElem {
				visit(n)
			}
		}
	}
}
