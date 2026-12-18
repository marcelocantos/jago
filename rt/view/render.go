// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"strings"
	"sync"
)

// processing is what an element's th: attributes ask for, in the order
// the standard dialect applies them.
type processing struct {
	block    bool // th:block: the tag is not written
	replace  *lazyExpr
	insert   *lazyExpr
	conds    []cond
	switchOn *lazyExpr
	caseOf   *lazyExpr
	caseAny  bool // th:case="*"
	with     []assign
	sets     []attrSet
	text     *lazyExpr
	fragment *fragSig
	remove   bool     // th:remove="all"
	strip    []string // attributes that are only removed
}

type cond struct {
	e      *lazyExpr
	unless bool
}

type assign struct {
	name string
	e    *lazyExpr
}

type attrSet struct {
	from, to string
	e        *lazyExpr
}

type fragSig struct {
	name   string
	params []string
}

// lazyExpr is an attribute's expression. One with preprocessing
// (__...__) is parsed at render time, after its inner expressions are
// evaluated and spliced in.
type lazyExpr struct {
	tpl   *template
	e     expr
	parts []prePart // preprocessing: literal text and inner expressions
}

type prePart struct {
	text string
	e    expr
}

var preCache sync.Map // "template\x00source" → expr or error

func (l *lazyExpr) eval(sc *scope) (any, error) {
	if l.parts == nil {
		return l.e.eval(sc)
	}
	var b strings.Builder
	for _, p := range l.parts {
		if p.e == nil {
			b.WriteString(p.text)
			continue
		}
		v, err := p.e.eval(sc)
		if err != nil {
			return nil, err
		}
		if v != nil {
			b.WriteString(toString(v))
		}
	}
	key := l.tpl.name + "\x00" + b.String()
	cached, ok := preCache.Load(key)
	if !ok {
		e, err := parseExpr(l.tpl, b.String())
		if err != nil {
			cached = err
		} else {
			cached = e
		}
		preCache.Store(key, cached)
	}
	if err, ok := cached.(error); ok {
		return nil, fmt.Errorf("after preprocessing: %w", err)
	}
	return cached.(expr).eval(sc)
}

func (t *template) lazy(src string) (*lazyExpr, error) {
	if !strings.Contains(src, "__") {
		e, err := parseExpr(t, src)
		if err != nil {
			return nil, err
		}
		return &lazyExpr{tpl: t, e: e}, nil
	}
	l := &lazyExpr{tpl: t}
	for rest := src; rest != ""; {
		i := strings.Index(rest, "__")
		if i < 0 {
			l.parts = append(l.parts, prePart{text: rest})
			break
		}
		j := strings.Index(rest[i+2:], "__")
		if j < 0 {
			return nil, unsupported("unterminated preprocessing in %q", src)
		}
		if i > 0 {
			l.parts = append(l.parts, prePart{text: rest[:i]})
		}
		e, err := parseExpr(t, rest[i+2:i+2+j])
		if err != nil {
			return nil, err
		}
		l.parts = append(l.parts, prePart{e: e})
		rest = rest[i+2+j+2:]
	}
	return l, nil
}

// setters are the attribute modifiers this pack implements: th:X sets
// X to the expression's value.
var setters = map[string]bool{
	"href": true, "src": true, "class": true, "title": true,
}

func (t *template) refuse(n *node, err error) {
	t.errs = append(t.errs, fmt.Errorf("%s:%d: <%s>: %w", t.name, n.line, n.name, err))
}

// compile reads the th: attributes of every element. What it cannot
// honour refuses the template.
func (t *template) compile(nodes []*node) {
	for _, n := range nodes {
		if n.kind != nElem {
			continue
		}
		t.compileElem(n)
		t.compile(n.children)
	}
}

func (t *template) compileElem(n *node) {
	p := &processing{block: n.name == "th:block"}
	used := p.block
	if strings.HasPrefix(n.name, "th:") && !p.block {
		t.refuse(n, unsupported("element <%s>", n.name))
	}
	for _, a := range n.attrs {
		if a.name == "xmlns:th" {
			p.strip = append(p.strip, a.name)
			used = true
			continue
		}
		if strings.HasPrefix(a.name, "data-th-") {
			t.refuse(n, unsupported("attribute %s", a.name))
			continue
		}
		if !strings.HasPrefix(a.name, "th:") {
			continue
		}
		used = true
		name := a.name[3:]
		parse := func() *lazyExpr {
			l, err := t.lazy(a.value)
			if err != nil {
				t.refuse(n, fmt.Errorf("%s=%q: %w", a.name, a.value, err))
				return nil
			}
			return l
		}
		switch {
		case name == "fragment":
			sig, err := parseSignature(a.value)
			if err != nil {
				t.refuse(n, err)
			}
			p.fragment = sig
			p.strip = append(p.strip, a.name)
		case name == "replace":
			p.replace = parse()
		case name == "insert":
			p.insert = parse()
			p.strip = append(p.strip, a.name)
		case name == "if", name == "unless":
			p.conds = append(p.conds, cond{parse(), name == "unless"})
			p.strip = append(p.strip, a.name)
		case name == "switch":
			p.switchOn = parse()
			p.strip = append(p.strip, a.name)
		case name == "case":
			if strings.TrimSpace(a.value) == "*" {
				p.caseAny = true
			} else {
				p.caseOf = parse()
			}
			p.strip = append(p.strip, a.name)
		case name == "with":
			parts, err := splitArgs(a.value)
			if err != nil {
				t.refuse(n, err)
			}
			for _, part := range parts {
				eq := strings.IndexByte(part, '=')
				if eq <= 0 {
					t.refuse(n, unsupported("th:with=%q", a.value))
					continue
				}
				l, err := t.lazy(strings.TrimSpace(part[eq+1:]))
				if err != nil {
					t.refuse(n, fmt.Errorf("%s=%q: %w", a.name, a.value, err))
					continue
				}
				p.with = append(p.with, assign{strings.TrimSpace(part[:eq]), l})
			}
			p.strip = append(p.strip, a.name)
		case name == "text":
			p.text = parse()
			p.strip = append(p.strip, a.name)
		case name == "remove":
			if strings.TrimSpace(a.value) != "all" {
				t.refuse(n, unsupported("th:remove=%q", a.value))
			}
			p.remove = true
		case setters[name]:
			p.sets = append(p.sets, attrSet{a.name, name, parse()})
		default:
			t.refuse(n, unsupported("attribute %s", a.name))
		}
	}
	if !used {
		return
	}
	if (p.text != nil || p.insert != nil) && (n.void || n.selfClose) && !p.block {
		t.refuse(n, unsupported("a body written into a void or minimized element"))
	}
	if p.text != nil && p.insert != nil {
		t.refuse(n, unsupported("th:text with th:insert"))
	}
	n.proc = p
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
			if p = strings.TrimSpace(p); p != "" {
				sig.params = append(sig.params, p)
			}
		}
	}
	if sig.name == "" || strings.ContainsAny(sig.name, " ${}'=") {
		return sig, unsupported("th:fragment=%q", s)
	}
	return sig, nil
}

// Rendering.

type render struct {
	eng *Engine
	rc  RequestContext
	out strings.Builder
}

type scope struct {
	r      *render
	vars   map[string]any
	parent *scope
	sw     *switchState
}

type switchState struct {
	value any
	done  bool
}

func (sc *scope) lookup(name string) (any, bool) {
	for s := sc; s != nil; s = s.parent {
		if v, ok := s.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

func (sc *scope) child() *scope {
	return &scope{r: sc.r, vars: map[string]any{}, parent: sc, sw: nil}
}

// link is Thymeleaf's StandardLinkBuilder for a context-relative URL.
func (r *render) link(url string) (string, error) {
	if !strings.HasPrefix(url, "/") || strings.HasPrefix(url, "//") {
		return "", fmt.Errorf("link %q is not context-relative: not supported", url)
	}
	url = r.rc.ContextPath + url
	if r.rc.EncodeURL != nil {
		url = r.rc.EncodeURL(url)
	}
	return url, nil
}

func (r *render) nodes(nodes []*node, sc *scope) error {
	for _, n := range nodes {
		if n.kind == nText {
			r.out.WriteString(n.text)
			continue
		}
		if err := r.elem(n, sc); err != nil {
			return err
		}
	}
	return nil
}

func (r *render) fail(n *node, attr string, err error) error {
	return fmt.Errorf("%s:%d: <%s> %s: %w", n.tpl.name, n.line, n.name, attr, err)
}

func (r *render) fragment(n *node, attr string, l *lazyExpr, sc *scope) error {
	v, err := l.eval(sc)
	if err != nil {
		return r.fail(n, attr, err)
	}
	f, ok := v.(*Fragment)
	if !ok {
		return r.fail(n, attr, fmt.Errorf("value is not a fragment"))
	}
	for _, root := range f.nodes {
		fsc := sc
		var sig *fragSig
		if root.proc != nil {
			sig = root.proc.fragment
		}
		switch {
		case sig != nil && len(sig.params) != len(f.args):
			return r.fail(n, attr, fmt.Errorf("fragment %q takes %d arguments, given %d", sig.name, len(sig.params), len(f.args)))
		case sig == nil && len(f.args) > 0:
			return r.fail(n, attr, fmt.Errorf("arguments given to a fragment that declares none"))
		case sig != nil && len(sig.params) > 0:
			fsc = sc.child()
			for i, name := range sig.params {
				fsc.vars[name] = f.args[i]
			}
		}
		if err := r.elem(root, fsc); err != nil {
			return err
		}
	}
	return nil
}

func (r *render) elem(n *node, sc *scope) error {
	p := n.proc
	if p == nil {
		r.out.WriteString(n.rawOpen)
		if err := r.nodes(n.children, sc); err != nil {
			return err
		}
		r.out.WriteString(n.closeRaw)
		return nil
	}
	if p.replace != nil {
		return r.fragment(n, "th:replace", p.replace, sc)
	}
	for _, c := range p.conds {
		v, err := c.e.eval(sc)
		if err != nil {
			return r.fail(n, "th:if", err)
		}
		if toBool(v) == c.unless {
			return nil
		}
	}
	if p.caseAny || p.caseOf != nil {
		if sc.sw == nil {
			return r.fail(n, "th:case", fmt.Errorf("no enclosing th:switch"))
		}
		if sc.sw.done {
			return nil
		}
		if p.caseOf != nil {
			v, err := p.caseOf.eval(sc)
			if err != nil {
				return r.fail(n, "th:case", err)
			}
			if !valuesEqual(sc.sw.value, v) {
				return nil
			}
		}
		sc.sw.done = true
	}
	if p.remove {
		return nil
	}
	if len(p.with) > 0 {
		sc = sc.child()
		sc.sw = sc.parent.sw
		for _, a := range p.with {
			v, err := a.e.eval(sc)
			if err != nil {
				return r.fail(n, "th:with", err)
			}
			sc.vars[a.name] = v
		}
	}
	// The element's own th:case has been decided; a switch state
	// reaches direct children only.
	inner := sc
	if p.switchOn != nil {
		v, err := p.switchOn.eval(sc)
		if err != nil {
			return r.fail(n, "th:switch", err)
		}
		inner = sc.child()
		inner.sw = &switchState{value: v}
	} else if sc.sw != nil {
		inner = sc.child()
	}

	tag := tagBuf{attrs: append([]attr(nil), n.attrs...)}
	for _, name := range p.strip {
		tag.remove(name)
	}
	for _, s := range p.sets {
		v, err := s.e.eval(sc)
		if err != nil {
			return r.fail(n, s.from, err)
		}
		if v == nil || v == "" {
			return r.fail(n, s.from, fmt.Errorf("the value is empty: what Thymeleaf writes then is not recorded, so not supported"))
		}
		if err := tag.set(s.from, s.to, toString(v)); err != nil {
			return r.fail(n, s.from, err)
		}
	}
	if !p.block {
		r.out.WriteString("<" + n.name)
		for _, a := range tag.attrs {
			r.out.WriteString(a.pre + a.raw)
		}
		r.out.WriteString(n.trail)
		if n.selfClose {
			r.out.WriteString("/>")
		} else {
			r.out.WriteString(">")
		}
	}
	switch {
	case p.text != nil:
		v, err := p.text.eval(sc)
		if err != nil {
			return r.fail(n, "th:text", err)
		}
		if _, ok := v.(*Fragment); ok {
			return r.fail(n, "th:text", fmt.Errorf("a fragment as text is not supported"))
		}
		if v != nil {
			r.out.WriteString(escapeHTML(toString(v)))
		}
	case p.insert != nil:
		if err := r.fragment(n, "th:insert", p.insert, sc); err != nil {
			return err
		}
	default:
		if err := r.nodes(n.children, inner); err != nil {
			return err
		}
	}
	if !p.block {
		r.out.WriteString(n.closeRaw)
	}
	return nil
}

// tagBuf is an open tag's attributes while processors change them, as
// Thymeleaf's Attributes does: an attribute that is removed takes the
// whitespace after it, and the last attribute the whitespace before.
type tagBuf struct{ attrs []attr }

func (t *tagBuf) index(name string) int {
	for i, a := range t.attrs {
		if a.name == name {
			return i
		}
	}
	return -1
}

func (t *tagBuf) remove(name string) {
	i := t.index(name)
	if i < 0 {
		return
	}
	if i+1 < len(t.attrs) {
		t.attrs[i+1].pre = t.attrs[i].pre
	}
	t.attrs = append(t.attrs[:i], t.attrs[i+1:]...)
}

// set gives attribute to the value: an existing attribute keeps its
// place, otherwise the new one takes the place of from.
func (t *tagBuf) set(from, to, value string) error {
	written := to + `="` + escapeHTML(value) + `"`
	if j := t.index(to); j >= 0 {
		if t.attrs[j].quote != '"' {
			return fmt.Errorf("replacing %s written without double quotes is not recorded, so not supported", to)
		}
		t.attrs[j].raw, t.attrs[j].value = written, value
		t.remove(from)
		return nil
	}
	i := t.index(from)
	t.attrs[i] = attr{pre: t.attrs[i].pre, name: to, raw: written, value: value, quote: '"'}
	return nil
}
