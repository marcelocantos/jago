// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

// Helpful NullPointerException messages (JEP 358). The JVM builds the
// message from the bytecode that produced the null:
//
//	Cannot invoke "C.m(P)" because "name" is null
//	Cannot invoke "C.m(P)" because the return value of "D.n()" is null
//
// The translator computes the same text from the expression: a local
// is named (application builds carry local variable tables), a field
// is "this.f" or "x.f" or "C.f", an array element "a[i]", a call "the
// return value of". An expression the JVM cannot describe (a
// conditional, a new object) gives no cause.

// nullCause describes the source of a null value, or "".
func (f *fn) nullCause(n *frontend.Node) string {
	if n == nil {
		return ""
	}
	for n.Kind == "PARENTHESIZED" || n.Kind == "TYPE_CAST" {
		n = n.Child("expression")
	}
	if n.Kind == "METHOD_INVOCATION" {
		if d := f.describeCall(n); d != "" {
			return `the return value of "` + d + `"`
		}
		return ""
	}
	if d, ok := f.describe(n, 5); ok {
		return `"` + d + `"`
	}
	return ""
}

func (f *fn) describe(n *frontend.Node, depth int) (string, bool) {
	if n == nil || depth <= 0 {
		return "", false
	}
	switch n.Kind {
	case "PARENTHESIZED", "TYPE_CAST":
		return f.describe(n.Child("expression"), depth)
	case "NULL_LITERAL":
		return "null", true
	case "IDENTIFIER":
		s := n.Sym
		if s == nil {
			return "", false
		}
		switch {
		case isLocalSym(s):
			if f.locals[s.ID] != nil {
				return s.Name, true
			}
			// A local captured by a local class is the field val$name.
			if path := f.outerDesc(func(c *classInfo) bool {
				for _, cp := range c.captures {
					if cp.id == s.ID {
						return true
					}
				}
				return false
			}); path != "" {
				return path + ".val$" + s.Name, true
			}
			return s.Name, true
		case n.Str("name") == "this":
			return "this", true
		case s.Kind == "FIELD" || s.Kind == "ENUM_CONSTANT":
			if s.Static {
				return dotted(s.Owner) + "." + s.Name, true
			}
			path := f.outerDesc(func(c *classInfo) bool {
				return c.name == s.Owner || f.tr.subtype(&jtype{k: 'L', name: c.name}, &jtype{k: 'L', name: s.Owner})
			})
			if path == "" {
				path = "this"
			}
			return path + "." + s.Name, true
		}
	case "MEMBER_SELECT":
		s := n.Sym
		if s == nil || (s.Kind != "FIELD" && s.Kind != "ENUM_CONSTANT") {
			return "", false
		}
		if s.Static {
			return dotted(s.Owner) + "." + s.Name, true
		}
		if q, ok := f.describe(n.Child("expression"), depth-1); ok {
			return q + "." + s.Name, true
		}
		return s.Name, true
	case "METHOD_INVOCATION":
		if d := f.describeCall(n); d != "" {
			return d, true
		}
	case "ARRAY_ACCESS":
		arr, ok := f.describe(n.Child("expression"), depth-1)
		if !ok {
			arr = "<array>"
		}
		idx := "..."
		i := n.Child("index")
		for i != nil && i.Kind == "PARENTHESIZED" {
			i = i.Child("expression")
		}
		if i != nil {
			if v, ok := f.constOf(i); ok && v.isInt() && !f.isLocalConst(i) {
				idx = strconv.FormatInt(v.i, 10)
			} else if i.Kind == "IDENTIFIER" && isLocalSym(i.Sym) {
				idx = i.Sym.Name
			}
		}
		return arr + "[" + idx + "]", true
	}
	return "", false
}

// outerDesc is the JVM's name for the enclosing instance that
// satisfies want: "this", "this.this$0", ...
func (f *fn) outerDesc(want func(*classInfo) bool) string {
	path := "this"
	for c := f.cls; c != nil; c = c.outer {
		if want(c) {
			return path
		}
		if !c.hasOuter {
			return ""
		}
		depth := 0
		for o := c.outer; o != nil && o.outer != nil; o = o.outer {
			depth++
		}
		path += ".this$" + strconv.Itoa(depth)
	}
	return ""
}

// describeCall is "C.m(P, Q)" as the JVM prints a method in a
// message: the qualifying class of the call, the method name and the
// erased parameter types.
func (f *fn) describeCall(n *frontend.Node) string {
	s := n.Sym
	sel := n.Child("methodSelect")
	if s == nil || sel == nil {
		return ""
	}
	qual := &jtype{k: 'L', name: s.Owner}
	if sel.Kind == "MEMBER_SELECT" && !s.Static {
		q := sel.Child("expression")
		if q != nil && q.Type != "" && !isSuperName(q) {
			qt := f.nodeType(q)
			if qt.k == 'L' {
				qual = qt
			}
		}
	} else if sel.Kind == "IDENTIFIER" && !s.Static && f.tr.classes[s.Owner] != nil {
		// An unqualified call: the innermost enclosing class that has
		// the member.
		for c := f.cls; c != nil; c = c.outer {
			if c.name == s.Owner || f.tr.subtype(&jtype{k: 'L', name: c.name}, &jtype{k: 'L', name: s.Owner}) {
				qual = &jtype{k: 'L', name: c.name}
				break
			}
		}
	}
	if s.Owner == "java/lang/Object" {
		qual = tObject
	}
	params, _ := descTypes(s.Desc)
	names := make([]string, len(params))
	for i, p := range params {
		names[i] = javaName(p)
	}
	return javaName(qual) + "." + s.Name + "(" + strings.Join(names, ", ") + ")"
}
