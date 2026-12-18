// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"slices"
	"strings"
)

// Rendering walks the compiled tree. It parses nothing.

type render struct {
	eng   *Engine
	rc    RequestContext
	out   strings.Builder
	depth int // fragments inside fragments
}

// maxDepth bounds fragment nesting. Compile refuses every recursion it
// can see; this stops one it cannot.
const maxDepth = 64

type scope struct {
	r      *render
	vars   map[string]any
	parent *scope
	sw     *switchState // the th:switch this scope opened
	sel    *selection   // the th:object this scope selected
	bound  *bound       // the field of the <select> this scope is in
}

type switchState struct {
	e    expr
	done bool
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
	return &scope{r: sc.r, vars: map[string]any{}, parent: sc}
}

// local reports whether name is a variable a template declared, not one
// of the model's.
func (sc *scope) local(name string) bool {
	for s := sc; s.parent != nil; s = s.parent {
		if _, ok := s.vars[name]; ok {
			return true
		}
	}
	return false
}

func (sc *scope) selectField() *bound {
	for s := sc; s != nil; s = s.parent {
		if s.bound != nil {
			return s.bound
		}
	}
	return nil
}

func (sc *scope) switching() *switchState {
	for s := sc; s != nil; s = s.parent {
		if s.sw != nil {
			return s.sw
		}
	}
	return nil
}

// link is Thymeleaf's StandardLinkBuilder: a context-relative URL gets
// the context path, a page-relative one does not, and both pass
// through encodeURL.
func (r *render) link(url string) (string, error) {
	switch {
	case url == "" || strings.HasPrefix(url, "//") || strings.HasPrefix(url, "~") || strings.Contains(url, ":"):
		return "", unsupported("link %q", url)
	case strings.HasPrefix(url, "/"):
		url = r.rc.ContextPath + url
	}
	if r.rc.EncodeURL != nil {
		url = r.rc.EncodeURL(url)
	}
	return url, nil
}

func (r *render) nodes(nodes []*node, sc *scope) error {
	var previous *node
	for _, n := range nodes {
		switch {
		case n.kind == nElem:
			if err := r.elem(n, previous, sc); err != nil {
				return err
			}
		case n.inline != nil:
			if err := r.inline(n, sc); err != nil {
				return err
			}
		default:
			r.out.WriteString(n.text)
		}
		previous = n
	}
	return nil
}

// inline writes text with [[...]] in it.
func (r *render) inline(n *node, sc *scope) error {
	for _, p := range n.inline {
		if p.e == nil {
			r.out.WriteString(p.text)
			continue
		}
		v, err := p.e.eval(sc)
		if err == nil && v != nil {
			var s string
			if s, err = toString(v); err == nil {
				r.out.WriteString(escapeHTML(s))
			}
		}
		if err != nil {
			return fmt.Errorf("%s:%d: inlined expression: %w", n.tpl.name, n.line, err)
		}
	}
	return nil
}

// iterationSpaced are the elements before whose second and later
// iterations Thymeleaf repeats the whitespace that precedes them
// (TemplateModelController's list).
var iterationSpaced = map[string]bool{
	"address": true, "article": true, "aside": true, "audio": true, "blockquote": true, "canvas": true,
	"dd": true, "div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"header": true, "hgroup": true, "hr": true, "li": true, "main": true, "nav": true, "noscript": true,
	"ol": true, "option": true, "output": true, "p": true, "pre": true, "section": true, "table": true,
	"tbody": true, "td": true, "tfoot": true, "th": true, "tr": true, "ul": true, "video": true,
}

// pending is an element as its processors have left it so far.
type pending struct {
	tag    tagBuf
	sc     *scope
	body   *string // a body that replaces the children
	insert *Fragment
}

// elem writes an element; previous is the node before it.
func (r *render) elem(n *node, previous *node, sc *scope) error {
	option := sc.selectField() != nil && strings.EqualFold(n.name, "option")
	if n.procs == nil && !n.block && !option {
		r.out.WriteString(n.rawOpen)
		if err := r.nodes(n.children, sc); err != nil {
			return err
		}
		r.out.WriteString(n.closeRaw)
		return nil
	}
	space := ""
	if previous != nil && previous.kind == nText && previous.inline == nil &&
		strings.TrimLeft(previous.text, " \t\r\n\f") == "" && iterationSpaced[strings.ToLower(n.name)] {
		space = previous.text
	}
	return r.apply(n, pending{tag: tagBuf(slices.Clone(n.attrs)), sc: sc}, n.procs, space)
}

// apply runs an element's processors, in precedence order, and writes
// what they leave.
func (r *render) apply(n *node, el pending, procs []*processor, space string) error {
	sc := el.sc
	for i, p := range procs {
		var v any
		var err error
		switch p.kind {
		case pSwitch, pField, pErrors, pEach:
			// Evaluated below, or (the switch) by each case.
		default:
			if p.e != nil {
				if v, err = p.e.eval(sc); err != nil {
					return r.fail(n, p.attr, err)
				}
			}
		}
		switch p.kind {
		case pReplace:
			return r.fragment(n, p.attr, v, sc)
		case pInsert:
			f, ok := v.(*Fragment)
			if !ok {
				return r.fail(n, p.attr, fmt.Errorf("value is not a fragment"))
			}
			el.insert = f
		case pEach:
			items, err := p.e.eval(sc)
			if err != nil {
				return r.fail(n, p.attr, err)
			}
			var list []any
			switch items := items.(type) {
			case nil:
			case []any:
				list = items
			default:
				return r.fail(n, p.attr, unsupported("iteration over %s", kind(items)))
			}
			el.tag.remove(p.attr)
			for j, item := range list {
				if j > 0 {
					r.out.WriteString(space)
				}
				item, err := value(item)
				if err != nil {
					return r.fail(n, p.attr, err)
				}
				next := el
				next.tag = slices.Clone(el.tag)
				next.sc = sc.child()
				next.sc.vars[p.to] = item
				if err := r.apply(n, next, procs[i+1:], ""); err != nil {
					return err
				}
			}
			return nil
		case pSwitch:
			sc = sc.child()
			sc.sw = &switchState{e: p.e}
		case pCase:
			sw := sc.switching()
			if sw == nil {
				return r.fail(n, p.attr, fmt.Errorf("no enclosing th:switch"))
			}
			if sw.done {
				return nil
			}
			if !p.anyCase {
				on, err := sw.e.eval(sc)
				if err != nil {
					return r.fail(n, "th:switch", err)
				}
				same, err := thymeleafEquals(on, v)
				if err != nil {
					return r.fail(n, p.attr, err)
				}
				if !same {
					return nil
				}
			}
			sw.done = true
		case pIf, pUnless:
			if toBool(v) == (p.kind == pUnless) {
				return nil
			}
		case pObject:
			if v == nil {
				return r.fail(n, p.attr, unsupported("selecting null"))
			}
			local := sc.local(p.to)
			sc = sc.child()
			sc.sel = &selection{name: p.to, value: v, local: local}
		case pWith:
			sc = sc.child()
			for _, a := range p.with {
				v, err := a.e.eval(sc)
				if err != nil {
					return r.fail(n, p.attr, err)
				}
				sc.vars[a.name] = v
			}
		case pSet:
			s := ""
			if v != nil {
				if s, err = toString(v); err != nil {
					return r.fail(n, p.attr, err)
				}
			}
			if s == "" && p.removeEmpty {
				el.tag.remove(p.to)
				break
			}
			el.tag.replace(p.attr, p.to, escapeHTML(s))
			continue
		case pText:
			s := ""
			if v != nil {
				if s, err = toString(v); err != nil {
					return r.fail(n, p.attr, err)
				}
			}
			s = escapeHTML(s)
			el.body = &s
		case pField:
			field, err := p.e.(fieldExpr).field(sc)
			if err != nil {
				return r.fail(n, p.attr, err)
			}
			el.tag.remove(p.attr)
			if p.to == "select" {
				b, err := sc.bind(field)
				if err != nil {
					return r.fail(n, p.attr, err)
				}
				el.tag.identify(field)
				el.tag.set("name", field)
				sc = sc.child()
				sc.bound = b
			} else if err := r.inputField(&el.tag, field, sc); err != nil {
				return r.fail(n, p.attr, err)
			}
			continue
		case pErrors:
			field, err := p.e.(fieldExpr).field(sc)
			if err != nil {
				return r.fail(n, p.attr, err)
			}
			body, some, err := r.fieldErrors(field, sc)
			if err != nil {
				return r.fail(n, p.attr, err)
			}
			if !some {
				return nil
			}
			el.body = &body
		case pRemove:
			return nil
		}
		el.tag.remove(p.attr)
	}
	if b := sc.selectField(); b != nil && strings.EqualFold(n.name, "option") {
		if err := r.option(&el.tag, b); err != nil {
			return r.fail(n, "th:field", err)
		}
	}
	// A minimized element given a body becomes a pair of tags.
	opened := n.selfClose && el.body != nil
	if !n.block {
		r.out.WriteString("<" + n.name)
		for _, a := range el.tag {
			r.out.WriteString(a.pre + a.String())
		}
		r.out.WriteString(n.trail)
		if n.selfClose && !opened {
			r.out.WriteString("/>")
		} else {
			r.out.WriteString(">")
		}
	}
	switch {
	case el.body != nil:
		r.out.WriteString(*el.body)
	case el.insert != nil:
		if err := r.fragment(n, "th:insert", el.insert, sc); err != nil {
			return err
		}
	default:
		if err := r.nodes(n.children, sc); err != nil {
			return err
		}
	}
	switch {
	case n.block:
	case opened:
		r.out.WriteString("</" + n.name + ">")
	default:
		r.out.WriteString(n.closeRaw)
	}
	return nil
}

func (r *render) fail(n *node, attr string, err error) error {
	return fmt.Errorf("%s:%d: <%s> %s: %w", n.tpl.name, n.line, n.name, attr, err)
}

// fragment writes the fragment v in the place of, or inside, n.
func (r *render) fragment(n *node, attr string, v any, sc *scope) error {
	f, ok := v.(*Fragment)
	if !ok {
		return r.fail(n, attr, fmt.Errorf("value is not a fragment"))
	}
	if r.depth >= maxDepth {
		return r.fail(n, attr, fmt.Errorf("fragments nested more than %d deep", maxDepth))
	}
	r.depth++
	defer func() { r.depth-- }()
	for _, root := range f.nodes {
		fsc := sc
		sig := root.fragment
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
		if err := r.elem(root, nil, fsc); err != nil {
			return err
		}
	}
	return nil
}

// tagBuf is an open tag's attributes while processors change them, as
// Thymeleaf's Attributes does. Names match whatever their case. An
// attribute that is removed takes the whitespace after it, and the
// last attribute the whitespace before; a changed one keeps its "="
// and quotes.
type tagBuf []attr

func (t tagBuf) index(name string) int {
	for i, a := range t {
		if strings.EqualFold(a.name, name) {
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
	if i+1 < len(*t) {
		(*t)[i+1].pre = (*t)[i].pre
	}
	*t = slices.Delete(*t, i, i+1)
}

// set writes an attribute a processor adds or overwrites: in place,
// or after the others.
func (t *tagBuf) set(name, value string) {
	if i := t.index(name); i >= 0 {
		(*t)[i].assign(name, value)
		return
	}
	*t = append(*t, attr{pre: " ", name: name, hasValue: true, op: "=", quote: `"`, value: value})
}

func (a *attr) assign(name, value string) {
	a.name, a.value = name, value
	if !a.hasValue {
		a.hasValue, a.op, a.quote = true, "=", `"`
	}
	if a.quote == "" && value == "" {
		a.quote = `"`
	}
}

// replace gives attribute to the (already escaped) value: an existing
// attribute keeps its place, otherwise the new one takes the place of
// from, which goes either way.
func (t *tagBuf) replace(from, to, value string) {
	if j := t.index(to); j >= 0 {
		t.remove(from)
		(*t)[t.index(to)].assign(to, value)
		return
	}
	i := t.index(from)
	(*t)[i].assign(to, value)
}
