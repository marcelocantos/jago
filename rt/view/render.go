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
	for _, n := range nodes {
		if n.kind != nElem {
			r.out.WriteString(n.text)
			continue
		}
		if err := r.elem(n, sc); err != nil {
			return err
		}
	}
	return nil
}

func (r *render) elem(n *node, sc *scope) error {
	if n.procs == nil && !n.block {
		r.out.WriteString(n.rawOpen)
		if err := r.nodes(n.children, sc); err != nil {
			return err
		}
		r.out.WriteString(n.closeRaw)
		return nil
	}
	tag := tagBuf(slices.Clone(n.attrs))
	var text *string
	var insert *Fragment
	for _, p := range n.procs {
		var v any
		var err error
		if p.e != nil && p.kind != pSwitch {
			if v, err = p.e.eval(sc); err != nil {
				return r.fail(n, p.attr, err)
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
			insert = f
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
				tag.remove(p.to)
				break
			}
			tag.replace(p.attr, p.to, escapeHTML(s))
			continue
		case pText:
			s := ""
			if v != nil {
				if s, err = toString(v); err != nil {
					return r.fail(n, p.attr, err)
				}
			}
			s = escapeHTML(s)
			text = &s
		case pRemove:
			return nil
		}
		tag.remove(p.attr)
	}
	if !n.block {
		r.out.WriteString("<" + n.name)
		for _, a := range tag {
			r.out.WriteString(a.pre + a.String())
		}
		r.out.WriteString(n.trail)
		if n.selfClose {
			r.out.WriteString("/>")
		} else {
			r.out.WriteString(">")
		}
	}
	switch {
	case text != nil:
		r.out.WriteString(*text)
	case insert != nil:
		if err := r.fragment(n, "th:insert", insert, sc); err != nil {
			return err
		}
	default:
		if err := r.nodes(n.children, sc); err != nil {
			return err
		}
	}
	if !n.block {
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
		if err := r.elem(root, fsc); err != nil {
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
