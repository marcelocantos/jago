// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

// Patterns: type patterns, record deconstruction patterns nested to
// any depth, and the unnamed pattern `_` (JEP 456).
//
// A pattern is matched by a Go function literal that returns false
// at the first component that does not match and otherwise assigns
// the pattern's variables (declared before the statement that holds
// the pattern, by hoist) and returns true. The order is javac's for a
// single pattern: the record's type is tested, then each component is
// read through its accessor, left to right, and matched before the
// next is read. An accessor that throws is wrapped in a
// MatchException whose message is the throwable's toString and whose
// cause it is (java.MatchAccess), as javac's translation does.
//
// A component pattern that is unconditional for the component's type
// (a type pattern whose type is a supertype of the component's
// instantiated type, `var`, `_`) matches null too; every other pattern
// does not. The instantiated type comes from the record pattern's
// type arguments, so `Box<String>(String s)` is unconditional and
// `Box<Object>(String s)` is not.

// patternVars lists the binding variables a pattern declares.
func patternVars(p *frontend.Node) []*frontend.Node {
	var out []*frontend.Node
	p.Walk(func(x *frontend.Node) bool {
		if x.Kind == "BINDING_PATTERN" {
			if v := x.Child("variable"); v != nil && v.Sym != nil {
				out = append(out, v)
			}
		}
		return true
	})
	return out
}

// typeCond is the Go condition "x is an instance of to" for an `any`
// value x, or false when the type cannot be tested.
func (f *fn) typeCond(to *jtype, x string, n *frontend.Node, what string) (string, bool) {
	assert, pred := f.instanceTest(to)
	switch {
	case pred != "":
		return pred + "(" + x + ")", true
	case assert == "any":
		return x + " != nil", true
	case assert != "":
		return "java.Is[" + assert + "](" + x + ")", true
	}
	f.unsupported(n, what, "a test for "+to.String())
	return "false", false
}

// recordInfo is the record class a deconstruction pattern names.
func (f *fn) recordOf(p *frontend.Node) *classInfo {
	rt := f.typ(p.Type)
	c := f.tr.classes[rt.name]
	if c == nil || !c.isRecord {
		f.unsupported(p, "pattern", "a record pattern for "+rt.String()+", which is not a record the translator has a declaration of")
		return nil
	}
	return c
}

// components are a record's instance fields in declaration order.
func (c *classInfo) components() []*fieldInfo {
	var out []*fieldInfo
	for _, fi := range c.fields {
		if !fi.static {
			out = append(out, fi)
		}
	}
	return out
}

// accessorOf finds the accessor method of a record component.
func (tr *translator) accessorOf(c *classInfo, fi *fieldInfo) *methodInfo {
	for _, m := range c.methods {
		if m.name == fi.name && len(m.params) == 0 && !m.static && !m.isCtor && m.defaultOf == nil && !m.bridge {
			return m
		}
	}
	return nil
}

// classTypeParams are the names of a class's type parameters.
func classTypeParams(c *classInfo) []string {
	var out []string
	for _, tp := range c.tree.Children("typeParameters") {
		out = append(out, tp.Str("name"))
	}
	return out
}

// componentInst is the type of a record component as instantiated by
// the type arguments of the record pattern that names the record.
func (f *fn) componentInst(rc *classInfo, fi *fieldInfo, p *frontend.Node) *jtype {
	tr := f.tr
	if fi.tree == nil || fi.tree.Type == "" {
		return fi.typ
	}
	declared := parseType(fi.tree.Type)
	pt := parseType(p.Type)
	names := classTypeParams(rc)
	bind := map[string]*jtype{}
	for i, nm := range names {
		if i < len(pt.args) {
			bind[nm] = pt.args[i]
		} else {
			bind[nm] = tr.erase(&jtype{k: 'T', name: nm}, rc.env)
		}
	}
	return tr.erase(substVars(declared, bind), f.env)
}

// unconditional reports whether a pattern of type pt matches every
// value of the static type inst (null included).
func (f *fn) unconditional(inst, pt *jtype) bool {
	if inst == nil {
		return false
	}
	if inst.isPrim() || pt.isPrim() {
		return inst.k == pt.k
	}
	if pt.isObject() {
		return true
	}
	if inst.String() == pt.String() {
		return true
	}
	return f.tr.subtype(inst, pt)
}

// patternStmts emits the statements that match pattern p against the
// Go value v of Java type vt (inst is its instantiated static type;
// top is set for the outermost pattern, which never matches null).
// They return false when the pattern does not match and fall through
// when it does, after assigning its variables.
func (f *fn) patternStmts(p *frontend.Node, v string, vt, inst *jtype, top bool) string {
	tr := f.tr
	switch p.Kind {
	case "ANY_PATTERN":
		return ""
	case "BINDING_PATTERN":
		pv := p.Child("variable")
		pt := f.typ(pv.Type)
		l := f.locals[pv.Sym.ID]
		if l == nil {
			f.errf(p, "pattern variable %s was not declared", pv.Sym.Name)
			return "return false\n"
		}
		if !top && f.unconditional(inst, pt) {
			return l.goName + " = " + f.conv(v, vt, pt, true, p) + "\n"
		}
		var b strings.Builder
		a := v
		if tr.repOf(vt) != rAny {
			a = f.temp("a")
			b.WriteString(a + " := " + f.toAnyExpr(v, vt) + "\n")
		}
		cond, ok := f.typeCond(pt, a, p, "pattern")
		if !ok {
			return "return false\n"
		}
		b.WriteString("if !(" + cond + ") {\nreturn false\n}\n")
		b.WriteString(l.goName + " = " + f.castFromAny(a, pt, p) + "\n")
		return b.String()
	case "DECONSTRUCTION_PATTERN":
		rc := f.recordOf(p)
		if rc == nil {
			return "return false\n"
		}
		rt := f.typ(p.Type)
		if !tr.converted(rc.name) {
			f.diagAt(p, "outside-closure", "a record pattern on "+dotted(rc.name)+", whose class is not being converted")
		}
		comps := rc.components()
		nested := p.Children("nestedPatterns")
		if len(comps) != len(nested) {
			f.unsupported(p, "pattern", "a record pattern with "+strconv.Itoa(len(nested))+" components for "+dotted(rc.name)+", which has "+strconv.Itoa(len(comps)))
			return "return false\n"
		}
		var b strings.Builder
		a := v
		if tr.repOf(vt) != rAny {
			a = f.temp("a")
			b.WriteString(a + " := " + f.toAnyExpr(v, vt) + "\n")
		}
		cond, ok := f.typeCond(rt, a, p, "pattern")
		if !ok {
			return "return false\n"
		}
		b.WriteString("if !(" + cond + ") {\nreturn false\n}\n")
		r := f.temp("r")
		b.WriteString(r + " := " + rc.goName + "_cast(" + a + ")\n")
		for i, np := range nested {
			fi := comps[i]
			acc := tr.accessorOf(rc, fi)
			if acc == nil {
				f.unsupported(p, "pattern", "the record component "+fi.name+" of "+dotted(rc.name)+" has no accessor in the model")
				return "return false\n"
			}
			f.noteCall(acc)
			args := ""
			if acc.thread() {
				args = f.thArg(p)
			}
			cv := f.temp("c")
			g := tr.goType(acc.result)
			b.WriteString(cv + " := java.MatchAccess(func() " + g + " { return " + r + "." + acc.callName() + "(" + args + ") })\n")
			if np.Kind == "ANY_PATTERN" {
				// Not even read: javac still calls the accessor.
				b.WriteString("_ = " + cv + "\n")
			}
			b.WriteString(f.patternStmts(np, cv, acc.result, f.componentInst(rc, fi, p), false))
		}
		return b.String()
	}
	f.unsupported(p, "pattern", p.Kind)
	return "return false\n"
}

// patternTest is a Go boolean expression that matches pattern p against
// the interface value v (a Go variable), assigning the pattern's
// variables when it matches.
func (f *fn) patternTest(p *frontend.Node, v string) string {
	return "func() bool {\n" + f.patternStmts(p, v, tObject, tObject, true) + "return true\n}()"
}

// recordPatternClasses lists, in order, the record classes a pattern
// deconstructs at any depth.
func (f *fn) recordPatternClasses(p *frontend.Node) []*classInfo {
	var out []*classInfo
	p.Walk(func(x *frontend.Node) bool {
		if x.Kind == "DECONSTRUCTION_PATTERN" {
			if c := f.tr.classes[f.typ(x.Type).name]; c != nil && c.isRecord {
				out = append(out, c)
			}
		}
		return true
	})
	return out
}

// plainAccessor reports whether a record accessor can be read any
// number of times: it is the compiler's own, or a single `return` of
// an expression that assigns nothing and calls no application method.
func (tr *translator) plainAccessor(m *methodInfo) bool {
	if m.implicit == "accessor" || m.tree == nil {
		return true
	}
	body := m.tree.Child("body")
	if body == nil {
		return true
	}
	list := body.Children("statements")
	if len(list) != 1 || list[0].Kind != "RETURN" {
		return false
	}
	plain := true
	list[0].Walk(func(n *frontend.Node) bool {
		switch n.Kind {
		case "ASSIGNMENT", "NEW_CLASS", "LAMBDA_EXPRESSION":
			plain = false
		case "METHOD_INVOCATION":
			s := n.Sym
			if s == nil {
				if sel := n.Child("methodSelect"); sel != nil {
					s = sel.Sym
				}
			}
			if s == nil || tr.classes[s.Owner] != nil {
				plain = false
			}
		default:
			if strings.HasSuffix(n.Kind, "_ASSIGNMENT") || strings.HasSuffix(n.Kind, "INCREMENT") || strings.HasSuffix(n.Kind, "DECREMENT") {
				plain = false
			}
		}
		return plain
	})
	return plain
}

// checkMergedAccessors refuses a switch in which two labels
// deconstruct the same record when one of its accessors is not plain.
// javac merges the labels that name the same record, and how it does
// is not the same in JDK 21 and JDK 25 (an accessor of
// `case P(int x, int y) when x > y` and `case P(int x, int y) when x <
// y` ran once each in one and the second one twice in the other,
// measured): the number of calls an accessor with a side effect sees is
// not something one translation can reproduce for both.
func (f *fn) checkMergedAccessors(n *frontend.Node, cases []*switchCase) {
	count := map[*classInfo]int{}
	var order []*classInfo
	for _, sc := range cases {
		for _, p := range sc.patterns {
			for _, c := range f.recordPatternClasses(p) {
				if count[c] == 0 {
					order = append(order, c)
				}
				count[c]++
			}
		}
	}
	for _, c := range order {
		if count[c] < 2 {
			continue
		}
		for _, fi := range c.components() {
			if acc := f.tr.accessorOf(c, fi); acc != nil && !f.tr.plainAccessor(acc) {
				f.unsupported(n, "pattern", "record patterns for "+dotted(c.name)+" in more than one case of a switch, whose accessor "+acc.name+"() is not a plain read: javac merges such cases, and how often it calls an accessor differs between compilers")
				return
			}
		}
	}
}
