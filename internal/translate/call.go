// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/packs"
	rtjava "github.com/marcelocantos/jago/rt/java"
)

// samInfo is the single abstract method of a modelled functional
// interface: the member whose template calls the receiver.
type samInfo struct {
	owner      string
	name, desc string
	member     packs.ModelMember
}

// samOf finds the functional method of a modelled type, on the type
// or its supers.
func (tr *translator) samOf(name string) *samInfo {
	if s, ok := tr.samCache[name]; ok {
		return s
	}
	tr.samCache[name] = nil
	var found *samInfo
	seen := map[string]bool{}
	var walk func(n string)
	walk = func(n string) {
		if found != nil || seen[n] {
			return
		}
		seen[n] = true
		if mt, ok := tr.packs.Types[n]; ok {
			var keys []string
			for k, mm := range mt.Members {
				if strings.HasPrefix(mm.Go, "$recv(") && strings.Contains(k, "(") {
					keys = append(keys, k)
				}
			}
			if len(keys) > 0 {
				// One functional method per interface; the smallest key
				// keeps the choice deterministic if a model lists more.
				k := keys[0]
				for _, o := range keys {
					if o < k {
						k = o
					}
				}
				i := strings.IndexByte(k, '(')
				found = &samInfo{owner: n, name: k[:i], desc: k[i:], member: mt.Members[k]}
				return
			}
			// A type that models instance methods of its own, none of
			// them a functional method, has more than one abstract
			// method (Spring Data's Page: getContent, getNumber, ...
			// beside the Supplier.get of its Streamable ancestor), so
			// what its supertypes make functional does not make it so.
			// An instance method is modelled as a bare Go method name;
			// a static one (UnaryOperator.identity) is a Go expression.
			for k, mm := range mt.Members {
				if strings.Contains(k, "(") && !strings.HasPrefix(k, "<") && isBareGoName(mm.Go) {
					return
				}
			}
		}
		// A type of a dependency jar that is a class, or an interface
		// that declares abstract methods of its own, is not functional
		// whatever its supertypes are: Spring Data's Sort and Slice
		// reach Supplier.get through Streamable, and have a use as a
		// lambda target in no program.
		if tr.m != nil && tr.m.App != nil && tr.classes[n] == nil {
			if e := tr.m.App.Classes[n]; e != nil && !interfaceMayBeFunctional(e.Class) {
				return
			}
		}
		for _, s := range tr.supersOf(n) {
			walk(s)
		}
	}
	walk(name)
	tr.samCache[name] = found
	return found
}

// interfaceMayBeFunctional reports whether a class file could be a
// functional interface that takes its one method from a supertype: an
// interface that declares no abstract method (static and default
// methods, and the public methods of Object, do not count).
func interfaceMayBeFunctional(c *classfile.Class) bool {
	if c.Access&classfile.AccInterface == 0 {
		return false
	}
	for _, m := range c.Methods {
		if m.Access&classfile.AccAbstract == 0 || m.Access&classfile.AccStatic != 0 {
			continue
		}
		switch m.Name + m.Descriptor {
		case "equals(Ljava/lang/Object;)Z", "hashCode()I", "toString()Ljava/lang/String;":
			continue
		}
		return false
	}
	return true
}

// isBareGoName reports whether a model member's Go text is only a method
// name, which is how the packs model a method called on the receiver.
func isBareGoName(s string) bool {
	if s == "" || strings.HasPrefix(s, "$") {
		return false
	}
	for i, r := range s {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

// lookupCovariant finds, on the owner or a modelled supertype, the
// entry of a method with the given name and parameters and another
// result type, and returns the descriptor it is modelled under.
func (tr *translator) lookupCovariant(owner, name, desc string) (packs.ModelMember, string, string, bool) {
	close := strings.IndexByte(desc, ')')
	if close < 0 || name == "<init>" {
		return packs.ModelMember{}, "", "", false
	}
	prefix := name + desc[:close+1]
	seen := map[string]bool{}
	queue := []string{owner}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		if seen[t] {
			continue
		}
		seen[t] = true
		if mt, ok := tr.packs.Types[t]; ok {
			var keys []string
			for k := range mt.Members {
				if strings.HasPrefix(k, prefix) {
					keys = append(keys, k)
				}
			}
			if len(keys) > 0 {
				sort.Strings(keys)
				tr.noteUse(t, keys[0])
				return mt.Members[keys[0]], t, keys[0][len(name):], true
			}
		}
		queue = append(queue, tr.supersOf(t)...)
	}
	return packs.ModelMember{}, "", "", false
}

// noteUse records that the method being translated resolved a model
// entry: Result.Uses, which the generators' coverage check reads.
func (tr *translator) noteUse(typ, key string) {
	tr.lastRef = typ + "." + key
	if tr.useSink == nil {
		return
	}
	tr.useSink[typ+"."+key] = true
}

// lookupMember finds the model entry for a member, on the owner or a
// modelled supertype. Constructors are looked up on the owner only.
func (tr *translator) lookupMember(owner, name, desc string) (packs.ModelMember, string, bool) {
	seen := map[string]bool{}
	queue := []string{owner}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		if seen[t] {
			continue
		}
		seen[t] = true
		if mt, ok := tr.packs.Types[t]; ok {
			if mm, ok := mt.Members[name+desc]; ok {
				tr.noteUse(t, name+desc)
				return mm, t, true
			}
			if mm, ok := mt.Members[name]; ok {
				tr.noteUse(t, name)
				return mm, t, true
			}
		}
		if name == "<init>" {
			break
		}
		queue = append(queue, tr.supersOf(t)...)
		if len(queue) == 0 && !seen["java/lang/Object"] {
			queue = append(queue, "java/lang/Object")
		}
	}
	return packs.ModelMember{}, "", false
}

// arg is one argument of a call: an expression node, or code that is
// already Go (the parameters of a method reference's closure).
type arg struct {
	node *frontend.Node
	code string
	typ  *jtype
}

func (f *fn) argAs(a arg, to *jtype) string {
	if a.node != nil {
		return f.exprAs(a.node, to)
	}
	return f.conv(a.code, a.typ, to, a.typ != nil && f.tr.repOf(a.typ) == rAny, nil)
}

func (f *fn) argStatic(a arg) *jtype {
	if a.node != nil {
		return f.nodeType(a.node)
	}
	return a.typ
}

func (f *fn) argEffectFree(a arg) bool {
	if a.node != nil {
		return f.effectFree(a.node)
	}
	return true
}

const (
	recvNone      = iota // a static call
	recvExpr             // an expression
	recvThis             // `this` or an enclosing instance, implicit or explicit
	recvSuper            // super.m()
	recvIfaceSupr        // I.super.m()
)

// rawArg is an argument in its own static Go type, with the function
// that converts it (or, for an array, one element of it) to an
// interface value: what a template's $Nraw and $Nconv expand to.
type rawArg struct {
	code string
	conv string
}

type call struct {
	raws    []rawArg
	rawOnly map[int]bool // arguments the template uses only as $Nraw
	n       *frontend.Node
	sym     *frontend.Symbol
	selType *jtype // the method type as instantiated at the call
	static  *jtype // the call expression's static type
	kind    int
	recv    arg    // for recvExpr
	iface   string // for recvIfaceSupr
	qual    string // the class a static member is named through
	args    []arg
	ref     string // the model entry the call resolved ("type.key"), for Args.Cover
}

// invocation translates a method call.
func (f *fn) invocation(n *frontend.Node) (string, *jtype) {
	sel := n.Child("methodSelect")
	sym := n.Sym
	if sym == nil && sel != nil {
		sym = sel.Sym
	}
	if sym == nil || sel == nil {
		f.unsupported(n, "call", "a call javac did not resolve")
		return "nil", f.nodeType(n)
	}
	c := &call{n: n, sym: sym, static: f.nodeType(n)}
	if sel.Type != "" {
		c.selType = parseType(sel.Type)
	}
	for _, a := range n.Children("arguments") {
		c.args = append(c.args, arg{node: a})
	}
	switch {
	case sym.Static:
		c.kind = recvNone
		if sel.Kind == "MEMBER_SELECT" {
			if q := sel.Child("expression"); q != nil && isTypeSym(q.Sym) && q.Type != "" {
				if qt := f.typ(q.Type); qt.k == 'L' {
					c.qual = qt.name
				}
			}
		}
	case sel.Kind == "IDENTIFIER":
		c.kind = recvThis
	case sel.Kind == "MEMBER_SELECT":
		qual := sel.Child("expression")
		switch {
		case isSuperName(qual):
			c.kind = recvSuper
		case qual.Kind == "MEMBER_SELECT" && qual.Str("identifier") == "super":
			c.kind = recvIfaceSupr
			c.iface = f.typ(qual.Child("expression").Type).name
			if k := f.tr.classes[c.iface]; k != nil && !k.isInterface {
				// Outer.super.m(): the enclosing instance's superclass.
				f.unsupported(n, "call", "a qualified super call on an enclosing class")
			}
		case isThisName(qual), qual.Kind == "MEMBER_SELECT" && qual.Str("identifier") == "this":
			c.kind = recvThis
			if !isThisName(qual) {
				c.recv = arg{node: qual}
				c.kind = recvExpr
			}
		default:
			c.kind = recvExpr
			c.recv = arg{node: qual}
		}
	default:
		f.unsupported(n, "call", "a call through "+sel.Kind)
		return "nil", c.static
	}
	if sym.Static && sel.Kind == "MEMBER_SELECT" {
		// A static method named through an expression: the expression is
		// evaluated and discarded before the arguments (JLS 15.12.4.1).
		if q, ok := f.staticQualifier(sel.Child("expression")); ok {
			code, t := f.emitCall(c)
			if f.tr.repOf(t) == rVoid {
				return "func() { _ = " + q + "; " + code + " }()", t
			}
			return "func() " + f.tr.goType(t) + " { _ = " + q + "; return " + code + " }()", t
		}
	}
	return f.emitCall(c)
}

// packArgs applies the varargs rule: when the call is in variable
// arity form, the trailing arguments become one array.
func (f *fn) packArgs(c *call, params []*jtype) (fixed []arg, rest []arg, packed bool) {
	if !c.sym.Varargs || len(params) == 0 {
		return c.args, nil, false
	}
	last := params[len(params)-1]
	if len(c.args) == len(params) {
		at := f.argStatic(c.args[len(c.args)-1])
		switch {
		case at == nil || at.k == 'N':
			return c.args, nil, false
		case at.k == '[':
			// The argument is the varargs array itself when its type
			// is assignable to the parameter's array type; otherwise
			// it is one element (an Object[] for an Object[]...).
			if arrayAssignable(at, last) {
				return c.args, nil, false
			}
		}
	}
	if len(c.args) < len(params)-1 {
		return c.args, nil, false
	}
	return c.args[:len(params)-1], c.args[len(params)-1:], true
}

// instParams are the parameter types of a call as javac instantiated
// them, erased in the caller's scope. javac coerces each argument to
// these (TransTypes.visitApply and visitNewClass), not to the erased
// declaration: passing a List<String>'s element to `<T> T id(T)` casts
// it to String even though the parameter is an Object. nil when the
// instantiation is not known.
func (f *fn) instParams(c *call) []*jtype {
	declared, _ := descTypes(c.sym.Desc)
	var inst []*jtype
	switch {
	case c.selType != nil && c.selType.k == '(':
		inst = c.selType.args
	case c.sym.Name == "<init>" && c.sym.Generic != "" && c.static != nil:
		// A constructor has no instantiated type on the node: the
		// class's own type variables are bound to the type arguments
		// of the class type the expression has.
		owner := f.tr.classes[c.sym.Owner]
		if owner == nil || owner.mc == nil || owner.mc.Decl == nil || len(c.static.args) == 0 {
			return nil
		}
		names := formalNames(owner.mc.Decl.Signature)
		if len(names) != len(c.static.args) {
			return nil
		}
		bind := map[string]*jtype{}
		for i, name := range names {
			bind[name] = c.static.args[i]
		}
		decl := parseType(c.sym.Generic)
		if decl.k != '(' {
			return nil
		}
		for _, p := range decl.args {
			inst = append(inst, substVars(p, bind))
		}
	}
	if len(inst) != len(declared) {
		return nil
	}
	out := make([]*jtype, len(inst))
	for i, t := range inst {
		out[i] = f.tr.erase(t, f.env)
	}
	return out
}

// substVars replaces the type variables of t that bind names.
func substVars(t *jtype, bind map[string]*jtype) *jtype {
	if t == nil {
		return nil
	}
	switch t.k {
	case 'T':
		if b, ok := bind[t.name]; ok {
			return b
		}
		return t
	case '[', '+', '-':
		return &jtype{k: t.k, name: t.name, elem: substVars(t.elem, bind)}
	case 'L', '&', '|':
		if len(t.args) == 0 {
			return t
		}
		out := &jtype{k: t.k, name: t.name}
		for _, a := range t.args {
			out.args = append(out.args, substVars(a, bind))
		}
		return out
	}
	return t
}

// coerceTo is the type javac coerces an argument to when it is a
// reference type narrower than, or unrelated to, the erased parameter
// type `to` the Go signature has; nil when `to` already says it.
func (f *fn) coerceTo(inst []*jtype, i int, to *jtype) *jtype {
	if i >= len(inst) || inst[i] == nil {
		return nil
	}
	pt := inst[i]
	tr := f.tr
	if pt.k != 'L' || to.k != 'L' || tr.goType(pt) == tr.goType(to) && tr.subtype(to, pt) {
		return nil
	}
	if tr.subtype(to, pt) {
		return nil
	}
	return pt
}

// argAsVia converts an argument to the parameter type `to` by way of
// javac's coercion type pt: a checkcast to pt, then the representation
// change.
func (f *fn) argAsVia(a arg, pt, to *jtype) string {
	code := f.argAs(a, pt)
	return f.conv(code, pt, to, false, a.node)
}

// packedElem converts one argument packed into a varargs array whose
// erased parameter type is last: javac coerces it to the element type
// of the instantiated array type first (`Arrays.asList(a, b)` with a
// String a makes a String[]).
func (f *fn) packedElem(a arg, inst []*jtype, last *jtype) string {
	if len(inst) > 0 {
		if lt := inst[len(inst)-1]; lt != nil && lt.k == '[' {
			if pt := f.coerceTo([]*jtype{lt.elem}, 0, last.elem); pt != nil {
				return f.argAsVia(a, pt, last.elem)
			}
		}
	}
	return f.argAs(a, last.elem)
}

// convertArgs converts a call's arguments to the parameter types,
// packing varargs.
func (f *fn) convertArgs(c *call, params []*jtype) (codes []string, pure bool) {
	fixed, rest, packed := f.packArgs(c, params)
	inst := f.instParams(c)
	pure = true
	for i, a := range fixed {
		if i >= len(params) {
			f.errf(c.n, "more arguments than parameters in a call to %s", c.sym.Name)
			break
		}
		if c.rawOnly[i] {
			// The template takes this argument in its own Go type.
			codes = append(codes, "nil")
			if !f.argEffectFree(a) {
				pure = false
			}
			continue
		}
		to := params[i]
		saved := f.allowArrayCopy
		// A JDK member that only reads its varargs array can be given a
		// copy of a narrower array; an application method could write to
		// it, or keep it, and see the difference (D2).
		f.allowArrayCopy = c.sym.Varargs && i == len(params)-1 && f.tr.classes[c.sym.Owner] == nil
		if pt := f.coerceTo(inst, i, to); pt != nil && !(c.sym.Varargs && i == len(params)-1) {
			codes = append(codes, f.argAsVia(a, pt, to))
		} else {
			codes = append(codes, f.argAs(a, to))
		}
		f.allowArrayCopy = saved
		if !f.argEffectFree(a) {
			pure = false
		}
	}
	if packed {
		last := params[len(params)-1]
		var elems []string
		for _, a := range rest {
			if !f.argEffectFree(a) {
				pure = false
			}
			if c.rawOnly[len(params)-1] {
				continue
			}
			elems = append(elems, f.packedElem(a, inst, last))
		}
		codes = append(codes, f.tr.goType(last)+"{"+strings.Join(elems, ", ")+"}")
	}
	return codes, pure
}

// invokeMessage is the start of the JVM's NullPointerException
// message for a call on null.
func (f *fn) invokeMessage(qual *jtype, sym *frontend.Symbol) string {
	params, _ := descTypes(sym.Desc)
	names := make([]string, len(params))
	for i, p := range params {
		names[i] = javaName(p)
	}
	cls := "Object"
	if qual != nil && sym.Owner != "java/lang/Object" {
		cls = javaName(qual)
	}
	return `Cannot invoke "` + cls + "." + sym.Name + "(" + strings.Join(names, ", ") + `)"`
}

// withTemps builds a call whose receiver is null-checked after the
// arguments are evaluated, as the JVM does: when an argument has an
// effect, the receiver and arguments are evaluated into temporaries
// first.
func (f *fn) withTemps(recv string, check func(string) string, args []string, pure bool, result *jtype, build func(recv string, args []string) string) string {
	if check == nil {
		return build(recv, args)
	}
	if pure {
		checked := check(recv)
		body := build(checked, args)
		if strings.Contains(body, checked) {
			return body
		}
		// The template does not use the receiver; Java still fails on
		// a null one.
		if f.tr.repOf(result) == rVoid {
			return "func() { _ = " + checked + "; " + body + " }()"
		}
		return "func() " + f.tr.goType(result) + " { _ = " + checked + "; return " + body + " }()"
	}
	r := f.temp("r")
	pre := r + " := " + recv + "; "
	names := make([]string, len(args))
	for i, a := range args {
		if a == "nil" {
			// A placeholder for an argument the template does not take.
			names[i] = a
			continue
		}
		names[i] = f.temp("a")
		pre += names[i] + " := " + a + "; "
	}
	checked := check(r)
	body := build(checked, names)
	if !strings.Contains(body, checked) {
		// The template does not use the receiver: it is still
		// null-checked, after the arguments.
		pre += "_ = " + checked + "; "
	}
	if f.tr.repOf(result) == rVoid {
		return "func() { " + pre + body + " }()"
	}
	return "func() " + f.tr.goType(result) + " { " + pre + "return " + body + " }()"
}

func (f *fn) emitCall(c *call) (string, *jtype) {
	tr := f.tr
	if owner := tr.classes[c.sym.Owner]; owner != nil {
		return f.appCall(c, owner)
	}
	return f.modelCall(c)
}

// findMethod finds a method by owner, name and descriptor.
func (tr *translator) findMethod(owner *classInfo, name, desc string) *methodInfo {
	for _, m := range owner.methods {
		if m.name == name && m.desc == desc && m.defaultOf == nil {
			return m
		}
	}
	for _, m := range owner.methods {
		if m.name == name && m.desc == desc {
			return m
		}
	}
	return nil
}

// appCall translates a call to an application method.
func (f *fn) appCall(c *call, owner *classInfo) (string, *jtype) {
	tr := f.tr
	m := tr.findMethod(owner, c.sym.Name, c.sym.Desc)
	if m == nil {
		f.unsupported(c.n, "call", "method "+dotted(owner.name)+"."+c.sym.Name+c.sym.Desc+" has no declaration in the model")
		return "nil", c.static
	}
	if !tr.converted(owner.name) {
		f.diagAt(c.n, "outside-closure", "call to "+dotted(owner.name)+"."+m.name+m.desc+", whose class is not being converted")
	}
	for _, p := range append(append([]*jtype{}, m.params...), m.result) {
		if bad := tr.checkType(p); bad != "" {
			f.diagAt(c.n, "unmodelled-type", "method "+dotted(owner.name)+"."+m.name+m.desc+" mentions "+dotted(bad)+", which has no pack model entry with a Go type")
			break
		}
	}
	f.noteCall(m)
	args, pure := f.convertArgs(c, m.params)
	if m.thread() {
		args = append([]string{f.thArg(c.n)}, args...)
	}
	list := func(a []string) string { return strings.Join(a, ", ") }
	if m.static {
		return owner.goName + "_" + m.goName + "(" + list(args) + ")", m.result
	}
	ownerT := &jtype{k: 'L', name: owner.name}
	id := m.name + m.desc
	if owner.isInterface && m.private {
		// A private interface method is a function of the interface
		// value, not a member of the Go interface.
		var recv string
		if c.kind == recvThis {
			recv, _ = f.thisFor(owner.name, c.n)
		} else if c.recv.node != nil {
			code, st := f.exprTyped(c.recv.node)
			recv = f.nonNull(f.conv(code, st, ownerT, false, c.recv.node), ownerT, c.recv.node, f.invokeMessage(ownerT, c.sym))
		} else {
			recv = f.conv(c.recv.code, c.recv.typ, ownerT, false, c.n)
		}
		return owner.goName + "_" + m.goName + "__default(" + list(append([]string{recv}, args...)) + ")", m.result
	}
	switch c.kind {
	case recvSuper:
		sup := f.cls.super
		if sup == nil {
			f.unsupported(c.n, "call", "a super call with no application superclass")
			return "nil", m.result
		}
		d := sup.classDeclares(id)
		if d == nil {
			d = m
		}
		return "this." + sup.goName + "." + d.implName() + "(" + list(args) + ")", m.result
	case recvIfaceSupr:
		if !m.isDefault {
			f.unsupported(c.n, "call", "an interface super call to a method that is not a default")
			return "nil", m.result
		}
		// In an interface's own default method `this` already has the
		// interface's Go type, which embeds the super-interface's; a
		// class's `this` is a struct pointer and goes up by the object.
		recv := "java.UpTo[" + owner.goName + "](this)"
		if f.cls.isInterface {
			recv = owner.goName + "(this)"
		}
		return owner.goName + "_" + m.goName + "__default(" + list(append([]string{recv}, args...)) + ")", m.result
	case recvThis:
		path, k := f.thisFor(owner.name, c.n)
		if owner.isInterface && k != nil && !k.isInterface && k.classDeclares(id) == nil {
			path = "java.UpTo[" + owner.goName + "](" + path + ")"
		}
		return path + "." + m.callName() + "(" + list(args) + ")", m.result
	}
	// A call through an expression.
	var recv string
	var st *jtype
	var qualNode *frontend.Node
	if c.recv.node != nil {
		qualNode = c.recv.node
		recv, st = f.exprTyped(qualNode)
	} else {
		recv, st = c.recv.code, c.recv.typ
	}
	qualT := st
	switch tr.repOf(st) {
	case rClass:
		k := tr.classes[st.name]
		if m.private || !owner.isInterface || k.classDeclares(id) != nil {
			if !k.isSubclassOf(owner) && !owner.isInterface {
				recv = f.conv(recv, st, ownerT, true, qualNode)
			}
		} else {
			// The class inherits the method from an interface without
			// a Go method of its own: dispatch on the object.
			x := recv
			recv = "java.UpTo[" + owner.goName + "](" + x + ")"
		}
	case rIface:
		if !tr.subtype(st, ownerT) {
			recv = f.conv(recv, st, ownerT, true, qualNode)
		}
	default:
		recv = f.conv(recv, st, ownerT, true, qualNode)
		qualT = ownerT
	}
	name := m.callName()
	proxied := m.slot != nil && m.slot.advised
	var check func(string) string
	if c.recv.node == nil || !f.neverNull(qualNode) {
		msg := f.invokeMessage(qualT, c.sym)
		if qualNode != nil {
			if cause := f.nullCause(qualNode); cause != "" {
				msg += " because " + cause + " is null"
			}
		} else if c.recv.code != "" {
			msg = ""
		}
		upTo := strings.HasPrefix(recv, "java.UpTo[")
		check = func(r string) string {
			if upTo {
				return r
			}
			if msg == "" {
				return "java.NN(" + r + ", java.NullString)"
			}
			return "java.NN(" + r + ", " + lit(msg) + ")"
		}
		if upTo {
			// UpTo yields a nil interface for a nil pointer; check the
			// result.
			inner := recv
			recv = inner
			check = func(r string) string {
				if msg == "" {
					return "java.NN(" + r + ", java.NullString)"
				}
				return "java.NN(" + r + ", " + lit(msg) + ")"
			}
		}
	}
	build := func(r string, a []string) string {
		if proxied {
			if tr.repOf(st) == rClass {
				sig := f.proxySig(m)
				return r + ".Self().(interface{ " + sig + " })." + name + "__proxy(" + list(a) + ")"
			}
			return r + "." + name + "__proxy(" + list(a) + ")"
		}
		return r + "." + name + "(" + list(a) + ")"
	}
	return f.withTemps(recv, check, args, pure, m.result, build), m.result
}

// proxySig is the Go method signature of m's proxy.
func (f *fn) proxySig(m *methodInfo) string {
	tr := f.tr
	var ps []string
	if m.thread() {
		ps = append(ps, "*java.Thread")
	}
	for _, p := range m.params {
		ps = append(ps, tr.goType(p))
	}
	return m.goName + "__proxy(" + strings.Join(ps, ", ") + ") " + tr.goType(m.result)
}

func (f *fn) noteCall(m *methodInfo) {
	if m.slot != nil {
		for _, o := range m.slot.methods {
			f.callees[o.key()] = true
		}
		return
	}
	f.callees[m.key()] = true
}

var bareName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// unify binds the type variables of a declared generic type to the
// types they have in an instantiation of it.
func unify(decl, inst *jtype, out map[string]*jtype) {
	if decl == nil || inst == nil {
		return
	}
	for inst.k == '+' || inst.k == '-' {
		inst = inst.elem
		if inst == nil {
			return
		}
	}
	switch decl.k {
	case 'T':
		if _, ok := out[decl.name]; !ok {
			out[decl.name] = inst
		}
	case '+', '-':
		unify(decl.elem, inst, out)
	case '[':
		if inst.k == '[' {
			unify(decl.elem, inst.elem, out)
		}
	case 'L':
		if inst.k == 'L' && len(decl.args) == len(inst.args) {
			for i := range decl.args {
				unify(decl.args[i], inst.args[i], out)
			}
		}
	case '(':
		if inst.k == '(' {
			for i := range decl.args {
				if i < len(inst.args) {
					unify(decl.args[i], inst.args[i], out)
				}
			}
			unify(decl.elem, inst.elem, out)
		}
	}
}

// isTypeVarish reports whether a declared type is a type variable or
// an array of one: its erasure is what a runtime method sees.
func isTypeVarish(t *jtype) bool {
	for t != nil && t.k == '[' {
		t = t.elem
	}
	return t != nil && t.k == 'T'
}

// spellsArgs reports whether a type's Go spelling uses its type
// arguments ($T0..).
func (tr *translator) spellsArgs(t *jtype) bool {
	for t.k == '[' {
		t = t.elem
	}
	if t.k != 'L' {
		return false
	}
	mt, ok := tr.packs.Types[t.name]
	return ok && strings.Contains(mt.Go, "$T")
}

// modelSig works out the Go-side parameter and result types of a
// modelled member at a call: the erased types, except where a pack
// type spells its type arguments, which are taken from the call.
func (f *fn) modelSig(c *call, tmpl string) (params []*jtype, result *jtype) {
	tr := f.tr
	eparams, eresult := descTypes(c.sym.Desc)
	var decl *jtype
	if c.sym.Generic != "" {
		decl = parseType(c.sym.Generic)
	}
	params = make([]*jtype, len(eparams))
	for i, e := range eparams {
		params[i] = e
		if !tr.spellsArgs(e) || decl == nil || c.selType == nil || i >= len(decl.args) || i >= len(c.selType.args) {
			continue
		}
		if !isTypeVarish(decl.args[i]) {
			params[i] = tr.erase(c.selType.args[i], f.env)
		}
	}
	result = eresult
	if strings.Contains(tmpl, "$T") || strings.Contains(tmpl, "$R") || tr.spellsArgs(eresult) {
		if c.static != nil && c.static.k != 'V' {
			result = c.static
		}
	}
	return params, result
}

// typeArgs are the Go types of a call's type arguments, in the
// declared order of the method's type parameters; for a constructor,
// the class's type arguments.
func (f *fn) typeArgs(c *call) []string {
	tr := f.tr
	if c.sym.Name == "<init>" {
		var out []string
		if c.static != nil {
			for _, a := range c.static.args {
				out = append(out, tr.goType(a))
			}
		}
		return out
	}
	bind := map[string]*jtype{}
	if c.sym.Generic != "" && c.selType != nil {
		unify(parseType(c.sym.Generic), c.selType, bind)
	}
	var out []string
	for _, name := range c.sym.TypeParams {
		if t, ok := bind[name]; ok {
			out = append(out, tr.goType(tr.erase(t, f.env)))
		} else {
			out = append(out, "any")
		}
	}
	return out
}

var templateVar = regexp.MustCompile(`\$(recv|th|args|R|T[0-9]|[0-9]+(?:raw|conv)?)`)

// expand fills a pack template.
func (f *fn) expand(tmpl string, thread bool, recv string, args []string, c *call, result *jtype) string {
	if bareName.MatchString(tmpl) {
		all := args
		if thread {
			all = append([]string{f.thArg(c.n)}, args...)
		}
		return recv + "." + tmpl + "(" + strings.Join(all, ", ") + ")"
	}
	var targs []string
	return templateVar.ReplaceAllStringFunc(tmpl, func(v string) string {
		switch name := v[1:]; {
		case name == "recv":
			return recv
		case name == "th":
			return f.thArg(c.n)
		case name == "args":
			return strings.Join(args, ", ")
		case name == "R":
			return f.tr.goType(result)
		case name[0] == 'T':
			if targs == nil {
				targs = f.typeArgs(c)
				if targs == nil {
					targs = []string{}
				}
			}
			i := int(name[1] - '0')
			if i < len(targs) {
				return targs[i]
			}
			return "any"
		case strings.HasSuffix(name, "raw"), strings.HasSuffix(name, "conv"):
			conv := strings.HasSuffix(name, "conv")
			i, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(name, "raw"), "conv"))
			if i < len(c.raws) {
				if conv {
					return c.raws[i].conv
				}
				return c.raws[i].code
			}
			f.diagAt(c.n, "pack-template", "template "+strconv.Quote(tmpl)+" uses argument "+name+", which the call does not have")
			return "nil"
		default:
			i, _ := strconv.Atoi(name)
			if i < len(args) {
				return args[i]
			}
			f.diagAt(c.n, "pack-template", "template "+strconv.Quote(tmpl)+" uses argument "+name+", which the call does not have")
			return "nil"
		}
	})
}

// linear reports whether a template uses the receiver and each
// argument exactly once, in order: only then can they be written
// inline without changing evaluation.
func linear(tmpl string, nargs int) bool {
	if bareName.MatchString(tmpl) {
		return true
	}
	next := -1 // -1 expects recv or arg 0
	seenArgs := false
	count := 0
	for _, m := range templateVar.FindAllStringSubmatch(tmpl, -1) {
		switch name := m[1]; {
		case name == "recv":
			if next != -1 || count > 0 {
				return false
			}
		case name == "args":
			if seenArgs || count > 0 {
				return false
			}
			seenArgs = true
			count = nargs
		case strings.HasSuffix(name, "conv"):
			continue
		case name[0] >= '0' && name[0] <= '9':
			i, _ := strconv.Atoi(strings.TrimSuffix(name, "raw"))
			if seenArgs || i != count {
				return false
			}
			count++
		}
		next = 0
	}
	return count == nargs
}

// qualifier is the class a call names in the bytecode: the erased
// static type of the receiver, or the declaring class.
func (f *fn) qualifier(c *call) string {
	sym := c.sym
	if c.kind == recvExpr {
		var st *jtype
		if c.recv.node != nil {
			st = f.nodeType(c.recv.node)
		} else {
			st = c.recv.typ
		}
		if st != nil && st.k == 'L' && f.tr.classes[st.name] == nil && !st.isObject() {
			return st.name
		}
	}
	if c.qual != "" {
		return c.qual
	}
	return sym.Owner
}

// findMember looks a member up by the call's qualifying class first
// (what the bytecode names), then by the class that declares it.
func (f *fn) findMember(c *call) (packs.ModelMember, string, bool) {
	f.tr.lastRef = ""
	defer func() { c.ref = f.tr.lastRef }()
	mm, found, ok := f.findMember0(c)
	// A method javac resolved to a JDK type's own declaration of an
	// Object method (URI.toString, Charset.equals) is that type's
	// override: it is modelled only by that type's own entry, never by
	// java.lang.Object's, so that removing the override from the model
	// refuses it on every route the translator can see (D83; round 3's
	// five toString overrides that still translated through Object).
	if ok && found == "java/lang/Object" && c.sym.Owner != "java/lang/Object" && c.sym.Kind == "METHOD" {
		if _, modelled := f.tr.packs.Types[c.sym.Owner]; modelled && f.tr.classes[c.sym.Owner] == nil {
			return packs.ModelMember{}, "", false
		}
	}
	return mm, found, ok
}

func (f *fn) findMember0(c *call) (packs.ModelMember, string, bool) {
	sym := c.sym
	desc := sym.Desc
	if sym.Kind == "FIELD" || sym.Kind == "ENUM_CONSTANT" {
		desc = ""
	}
	q := f.qualifier(c)
	if mm, found, ok := f.tr.lookupMember(q, sym.Name, desc); ok {
		return mm, found, true
	}
	if q != sym.Owner {
		if mm, found, ok := f.tr.lookupMember(sym.Owner, sym.Name, desc); ok {
			return mm, found, true
		}
	}
	// A library class that narrows the result of a method it inherits
	// (a covariant override, or the implementation of a generic
	// interface's method): the model entry is the inherited one, and
	// the call is typed by it.
	if mm, found, as, ok := f.tr.lookupCovariant(q, sym.Name, desc); ok {
		narrowed := *sym
		narrowed.Desc = as
		c.sym = &narrowed
		return mm, found, true
	}
	return packs.ModelMember{}, "", false
}

// rawArgs builds the $Nraw / $Nconv forms of a call's arguments.
func (f *fn) rawArgs(c *call, params []*jtype) []rawArg {
	tr := f.tr
	fixed, rest, packed := f.packArgs(c, params)
	var out []rawArg
	one := func(a arg) rawArg {
		var code string
		var t *jtype
		if a.node != nil {
			code, t = f.exprTyped(a.node)
		} else {
			code, t = a.code, a.typ
		}
		x := f.temp("x")
		if t.k == '[' {
			return rawArg{code: code, conv: "func(" + x + " " + tr.goType(t.elem) + ") any { return " + f.toAnyExpr(x, t.elem) + " }"}
		}
		return rawArg{code: code, conv: "func(" + x + " " + tr.goType(t) + ") any { return " + f.toAnyExpr(x, t) + " }"}
	}
	for _, a := range fixed {
		out = append(out, one(a))
	}
	if packed {
		last := params[len(params)-1]
		var elems []string
		inst := f.instParams(c)
		// The array javac creates for the arguments has the erasure of
		// the parameter's instantiated type, not of its declaration:
		// Arrays.asList("p", "q") makes a String[], whose stores of
		// another type throw ArrayStoreException (round 2,
		// r2_col_aslist_mut). A template that takes the array raw sees
		// that type.
		arr := last
		if len(inst) > 0 {
			if lt := inst[len(inst)-1]; lt != nil && lt.k == '[' && lt.elem != nil && lt.elem.k == 'L' {
				arr = lt
			}
		}
		for _, a := range rest {
			if arr != last {
				elems = append(elems, f.argAs(a, arr.elem))
			} else {
				elems = append(elems, f.packedElem(a, inst, last))
			}
		}
		x := f.temp("x")
		out = append(out, rawArg{
			code: tr.goType(arr) + "{" + strings.Join(elems, ", ") + "}",
			conv: "func(" + x + " " + tr.goType(arr.elem) + ") any { return " + f.toAnyExpr(x, arr.elem) + " }",
		})
	}
	return out
}

// modelCall translates a call to a JDK or framework member through
// its pack model entry.
func (f *fn) modelCall(c *call) (string, *jtype) {
	tr := f.tr
	sym := c.sym
	// A constant region id the JDK has and the runtime does not accept
	// (its rules are not known to agree with the JDK's: D38, D40) is
	// refused where it is written; any other id is checked when it is
	// evaluated, with the JDK's own exceptions.
	if sym.Owner == "java/time/ZoneId" && sym.Name == "of" && len(c.args) == 1 && c.args[0].node != nil {
		if v, ok := f.constOf(c.args[0].node); ok && v.k == 's' && rtjava.ZoneIdNotSupported(v.s) {
			f.unsupported(c.n, "time-zone", "ZoneId.of("+strconv.Quote(v.s)+"): the JDK has this zone and the runtime's time-zone database does not agree with it or lacks it")
		}
	}
	f.checkConstArgs(c)
	// Array members are not in any class.
	if c.kind == recvExpr && c.recv.node != nil {
		if rt := f.nodeType(c.recv.node); rt.k == '[' && sym.Name == "clone" {
			code, t := f.exprTyped(c.recv.node)
			return "java.ArrayClone(" + f.nonNull(code, t, c.recv.node, f.invokeMessage(tObject, sym)) + ")", t
		}
	}
	mm, found, ok := f.findMember(c)
	if !ok {
		f.diagAt(c.n, "unmodelled-member", "method "+dotted(f.qualifier(c))+"."+sym.Name+sym.Desc+" has no pack model entry")
		return "nil", c.static
	}
	if mm.Go == "" {
		f.diagAt(c.n, "unmodelled-member", "method "+dotted(f.qualifier(c))+"."+sym.Name+sym.Desc+" is modelled without a Go template")
		return "nil", c.static
	}
	params, result := f.modelSig(c, mm.Go)
	// A raw IntFunction omits the component type that the generator
	// actually allocates. An Object[] result cannot promise the store
	// checks or identity of that array. Flag the operation before it
	// runs, leaving typed generators on the ordinary model path (D87).
	if (found == "java/util/Collection" || found == "java/util/stream/Stream") &&
		sym.Name == "toArray" && sym.Desc == "(Ljava/util/function/IntFunction;)[Ljava/lang/Object;" &&
		result.k == '[' && result.elem.isObject() && len(c.args) == 1 && c.args[0].node != nil {
		gen := parseType(c.args[0].node.Type)
		if gen.isClass("java/util/function/IntFunction") && len(gen.args) == 0 {
			f.unsupported(c.n, "array-generator", "raw IntFunction loses the component type of toArray (D87)")
		}
	}
	// An argument the template takes raw, or does not use at all, is
	// not converted to the parameter's Go type.
	var unused []string
	if !bareName.MatchString(mm.Go) {
		if strings.Contains(mm.Go, "raw") || strings.Contains(mm.Go, "conv") {
			c.raws = f.rawArgs(c, params)
		}
		c.rawOnly = map[int]bool{}
		plain := map[string]bool{}
		for _, m := range templateVar.FindAllStringSubmatch(mm.Go, -1) {
			plain[m[1]] = true
		}
		fixed, _, _ := f.packArgs(c, params)
		for i := range params {
			n := strconv.Itoa(i)
			if plain[n] || plain["args"] {
				continue
			}
			c.rawOnly[i] = true
			if !plain[n+"raw"] && i < len(fixed) && !f.argEffectFree(fixed[i]) {
				// Not used by the template, but its evaluation has an
				// effect: evaluate it for the effect.
				code, _ := f.exprTyped(fixed[i].node)
				unused = append(unused, code)
			}
		}
	}
	if len(unused) > 0 {
		code, rt := f.modelCallBody(c, mm, found, params, result)
		pre := ""
		for _, u := range unused {
			pre += "_ = " + u + "; "
		}
		if tr.repOf(rt) == rVoid {
			return "func() { " + pre + code + " }()", rt
		}
		return "func() " + tr.goType(rt) + " { " + pre + "return " + code + " }()", rt
	}
	return f.modelCallBody(c, mm, found, params, result)
}

// modelCallBody builds the call once the member and its Go-side
// signature are known.
func (f *fn) modelCallBody(c *call, mm packs.ModelMember, found string, params []*jtype, result *jtype) (string, *jtype) {
	tr := f.tr
	sym := c.sym
	args, pure := f.convertArgs(c, params)
	foundT := &jtype{k: 'L', name: found}
	if sym.Static {
		if (!linear(mm.Go, len(args)) && !pure) || tr.args.Cover {
			return f.tempCall("", nil, args, result, func(r string, a []string) string {
				return f.coverWrap(f.expand(mm.Go, mm.Thread, r, a, c, result), c.ref, result)
			}), result
		}
		return f.expand(mm.Go, mm.Thread, "", args, c, result), result
	}
	var recv string
	var check func(string) string
	switch c.kind {
	case recvSuper:
		return f.coverWrap(f.modelSuperCall(c, mm, args), c.ref, result), result
	case recvThis, recvIfaceSupr:
		path, k := f.thisFor(sym.Owner, c.n)
		st := &jtype{k: 'L', name: f.cls.name}
		if k != nil {
			st = &jtype{k: 'L', name: k.name}
		}
		recv = f.conv(path, st, foundT, false, c.n)
	default:
		var st *jtype
		var qualNode *frontend.Node
		if c.recv.node != nil {
			qualNode = c.recv.node
			recv, st = f.exprTyped(qualNode)
		} else {
			recv, st = c.recv.code, c.recv.typ
		}
		target := foundT
		if st.k == 'L' && st.name == found {
			target = st
		}
		rep := tr.repOf(st)
		if qualNode == nil || !f.neverNull(qualNode) {
			msg := f.invokeMessage(st, sym)
			if qualNode != nil {
				if cause := f.nullCause(qualNode); cause != "" {
					msg += " because " + cause + " is null"
				}
			}
			m := lit(msg)
			if qualNode == nil {
				// The receiver of a method reference: the JVM's message
				// names a frame the program has no source for.
				m = "java.NullString"
			}
			check = func(r string) string {
				switch rep {
				case rStr:
					return "java.NNS(" + r + ", " + m + ")"
				case rArr:
					return "java.NNA(" + r + ", " + m + ")"
				case rFunc:
					return "java.NNF(" + r + ", " + m + ")"
				case rPrim, rValue:
					return r
				}
				return "java.NN(" + r + ", " + m + ")"
			}
		}
		// The receiver is checked in its own representation and then
		// converted to the Go type the template expects.
		inner := check
		conv := func(r string) string { return f.conv(r, st, target, false, qualNode) }
		if inner != nil {
			check = func(r string) string { return conv(inner(r)) }
		} else {
			recv = conv(recv)
		}
	}
	build := func(r string, a []string) string {
		return f.coverWrap(f.expand(mm.Go, mm.Thread, r, a, c, result), c.ref, result)
	}
	if (!linear(mm.Go, len(args)) && !pure) || tr.args.Cover {
		return f.tempCall(recv, check, args, result, build), result
	}
	return f.withTemps(recv, check, args, pure, result, build), result
}

// tempCall evaluates the receiver and every argument into temporaries
// before a template that does not use them once and in order.
func (f *fn) tempCall(recv string, check func(string) string, args []string, result *jtype, build func(string, []string) string) string {
	pre := ""
	r := recv
	if recv != "" {
		r = f.temp("r")
		pre = r + " := " + recv + "; "
	}
	names := make([]string, len(args))
	for i, a := range args {
		if a == "nil" {
			names[i] = a
			continue
		}
		names[i] = f.temp("a")
		pre += names[i] + " := " + a + "; _ = " + names[i] + "; "
	}
	if check != nil {
		r = check(r)
	}
	body := build(r, names)
	if r != "" && !strings.Contains(body, r) {
		// The template does not use the receiver: it is still
		// evaluated, and null-checked after the arguments.
		pre += "_ = " + r + "; "
	}
	if f.tr.repOf(result) == rVoid {
		return "func() { " + pre + body + " }()"
	}
	return "func() " + f.tr.goType(result) + " { " + pre + "return " + body + " }()"
}

// modelSuperCall is super.m() where m belongs to a modelled
// superclass: the call goes to the embedded struct's own method.
func (f *fn) modelSuperCall(c *call, mm packs.ModelMember, args []string) string {
	sym := c.sym
	embed := f.embedField(f.cls)
	if embed == "" {
		f.unsupported(c.n, "call", "a super call to "+dotted(sym.Owner)+"."+sym.Name+" from a class that embeds no runtime struct")
		return "nil"
	}
	if mm.Thread {
		args = append([]string{f.thArg(c.n)}, args...)
	}
	switch {
	case bareName.MatchString(mm.Go):
		return "this." + embed + "." + mm.Go + "(" + strings.Join(args, ", ") + ")"
	case sym.Owner == "java/lang/Object" || strings.HasPrefix(mm.Go, "java."):
		// Object's methods are modelled as dispatching functions; the
		// non-virtual form is the method of the same exported name on
		// the embedded struct.
		return "this." + embed + "." + capitalize(sym.Name) + "(" + strings.Join(args, ", ") + ")"
	}
	f.unsupported(c.n, "call", "a super call to "+dotted(sym.Owner)+"."+sym.Name+", whose template is not a method name")
	return "nil"
}

// embedField is the name of the struct field through which a class
// reaches its modelled superclass: the embedded runtime struct, or
// Object.
func (f *fn) embedField(c *classInfo) string {
	return f.tr.embedOf(c)
}

// embedOf returns the base name of the runtime struct a class's
// hierarchy embeds at its root.
func (tr *translator) embedOf(c *classInfo) string {
	root := c
	for root.super != nil {
		root = root.super
	}
	e := tr.rootEmbed(root)
	if e == "" {
		return ""
	}
	return e[strings.LastIndexByte(e, '.')+1:]
}

// rootEmbed is the Go struct type a hierarchy's root class embeds.
func (tr *translator) rootEmbed(root *classInfo) string {
	switch {
	case root.isEnum:
		return "java.Enum"
	case root.superName == "" || root.superName == "java/lang/Object" || root.superName == "java/lang/Record":
		return "java.Object"
	}
	if mt, ok := tr.packs.Types[root.superName]; ok && mt.Embed != "" {
		return mt.Embed
	}
	return ""
}

// modelField translates a use of a JDK or framework field.
func (f *fn) modelField(n *frontend.Node, qual *frontend.Node) (string, *jtype) {
	s := n.Sym
	t := parseType(s.Desc)
	c := &call{n: n, sym: s, static: f.nodeType(n)}
	if qual != nil && s.Static && isTypeSym(qual.Sym) && qual.Type != "" {
		if qt := f.typ(qual.Type); qt.k == 'L' {
			c.qual = qt.name
		}
	}
	mm, _, ok := f.findMember(c)
	if !ok || mm.Go == "" {
		f.diagAt(n, "unmodelled-member", "field "+dotted(s.Owner)+"."+s.Name+" has no pack model entry")
		return "nil", t
	}
	if s.Static {
		code := f.coverWrap(f.expand(mm.Go, mm.Thread, "", nil, c, t), c.ref, t)
		if q, ok := f.staticQualifier(qual); ok {
			// JLS 15.11.1: the qualifier is evaluated and discarded first.
			code = "func() " + f.tr.goType(t) + " { _ = " + q + "; return " + code + " }()"
		}
		return code, t
	}
	ownerT := &jtype{k: 'L', name: s.Owner}
	var recv string
	if qual == nil {
		path, k := f.thisFor(s.Owner, n)
		recv = f.conv(path, &jtype{k: 'L', name: k.name}, ownerT, false, n)
	} else {
		code, st := f.exprTyped(qual)
		recv = f.conv(f.nonNull(code, st, qual, `Cannot read field "`+s.Name+`"`), st, ownerT, false, qual)
	}
	return f.coverWrap(f.expand(mm.Go, mm.Thread, recv, nil, c, t), c.ref, t), t
}

// newClass translates `new C(...)`.
func (f *fn) newClass(n *frontend.Node) (string, *jtype) {
	tr := f.tr
	s := n.Sym
	t := f.nodeType(n)
	if s == nil {
		f.unsupported(n, "new", "a constructor javac did not resolve")
		return "nil", t
	}
	c := &call{n: n, sym: s, static: t}
	for _, a := range n.Children("arguments") {
		c.args = append(c.args, arg{node: a})
	}
	if id := n.Child("identifier"); id != nil && c.selType == nil {
		// The constructor's instantiated type is not on the node; the
		// class's static type carries the type arguments.
		_ = id
	}
	if owner := tr.classes[s.Owner]; owner != nil {
		return f.newApp(c, owner, n.Child("enclosingExpression"))
	}
	return f.newModel(c)
}

// newApp builds a call to an application class's constructor.
func (f *fn) newApp(c *call, owner *classInfo, enclosing *frontend.Node) (string, *jtype) {
	tr := f.tr
	t := &jtype{k: 'L', name: owner.name}
	m := tr.findMethod(owner, "<init>", c.sym.Desc)
	if m == nil {
		f.unsupported(c.n, "new", "constructor "+dotted(owner.name)+c.sym.Desc+" has no declaration in the model")
		return "nil", t
	}
	if !tr.converted(owner.name) {
		f.diagAt(c.n, "outside-closure", "construction of "+dotted(owner.name)+", which is not being converted")
	}
	f.noteCall(m)
	f.callees[methodKey(owner.name, "<clinit>", "()V")] = true
	args, _ := f.convertArgs(c, m.params)
	args = append(f.hiddenArgs(owner, m, enclosing, c.n), args...)
	code := "New_" + owner.goName + m.suffix + "(" + strings.Join(args, ", ") + ")"
	// The new instruction initialises the class before the arguments
	// (and the outer instance) are evaluated (JLS 12.4.1, 15.9.4); New_
	// initialises it on entry, after Go has evaluated them.
	if init := tr.clinitCall(owner); init != "" && owner != f.cls {
		pure := f.effectFree(enclosing)
		for _, a := range c.args {
			pure = pure && f.effectFree(a.node)
		}
		if !pure {
			code = "func() *" + owner.goName + " { " + strings.TrimSpace(init) + "; return " + code + " }()"
		}
	}
	return code, t
}

// hiddenArgs are the leading arguments every constructor of a class
// takes before its Java parameters: the thread token, the enclosing
// instance, the captured locals.
func (f *fn) hiddenArgs(owner *classInfo, m *methodInfo, enclosing *frontend.Node, n *frontend.Node) []string {
	tr := f.tr
	var out []string
	if m.thread() || owner.capTh {
		out = append(out, f.thArg(n))
	}
	if owner.hasOuter {
		switch {
		case enclosing != nil:
			code, st := f.exprTyped(enclosing)
			out = append(out, f.conv(f.nonNull(code, st, enclosing, ""), st, &jtype{k: 'L', name: owner.outer.name}, false, enclosing))
		default:
			path, k := f.outerPath(func(k *classInfo) bool { return k == owner.outer || k.isSubclassOf(owner.outer) })
			if k == nil {
				f.unsupported(n, "new", "no enclosing instance of "+dotted(owner.outer.name)+" for "+dotted(owner.name))
				path = "nil"
			} else if k != owner.outer {
				path = f.conv(path, &jtype{k: 'L', name: k.name}, &jtype{k: 'L', name: owner.outer.name}, false, n)
			}
			out = append(out, path)
		}
	}
	for _, cp := range owner.captures {
		code, ct := f.localRef(&frontend.Node{Kind: "IDENTIFIER", Line: n.Line, Type: cp.typ.String(), Sym: &frontend.Symbol{Kind: "LOCAL_VARIABLE", Name: cp.name, ID: cp.id}})
		out = append(out, f.conv(code, ct, cp.typ, false, n))
	}
	_ = tr
	return out
}

// newModel builds the construction of a JDK or framework class.
func (f *fn) newModel(c *call) (string, *jtype) {
	tr := f.tr
	s := c.sym
	t := c.static
	f.checkConstArgs(c)
	tr.lastRef = ""
	mm, _, ok := tr.lookupMember(s.Owner, "<init>", s.Desc)
	c.ref = tr.lastRef
	if !ok || mm.Go == "" {
		f.diagAt(c.n, "unmodelled-member", "constructor "+dotted(s.Owner)+s.Desc+" has no pack model entry")
		return "nil", t
	}
	params, _ := f.modelSig(c, mm.Go)
	args, _ := f.convertArgs(c, params)
	mt := tr.packs.Types[s.Owner]
	if mt.Embed != "" && bareName.MatchString(mm.Go) {
		// The init method's parameter types are inferred from the
		// arguments: an argument for an Object parameter is spelt as
		// `any`.
		for i, p := range params {
			if i < len(args) && tr.repOf(p) == rAny {
				args[i] = "any(" + args[i] + ")"
			}
		}
		if mm.Thread {
			args = append([]string{f.thArg(c.n)}, args...)
		}
		if len(args) > 4 {
			f.unsupported(c.n, "new", "a constructor of an embeddable type with more than four arguments")
			return "nil", t
		}
		init := "(*" + mt.Embed + ")." + mm.Go
		ownerT := &jtype{k: 'L', name: s.Owner, args: t.args}
		build := func(a []string) string {
			code := "java.New" + strconv.Itoa(len(a)) + "(" + strings.Join(append([]string{init}, a...), ", ") + ")"
			if g := tr.goType(ownerT); g != "*"+mt.Embed {
				code = g + "(" + code + ")"
			}
			return code
		}
		if tr.args.Cover {
			return f.tempCall("", nil, args, ownerT, func(_ string, a []string) string {
				return f.coverWrap(build(a), c.ref, ownerT)
			}), ownerT
		}
		return build(args), ownerT
	}
	ownerT := &jtype{k: 'L', name: s.Owner, args: t.args}
	if tr.args.Cover {
		return f.tempCall("", nil, args, ownerT, func(_ string, a []string) string {
			return f.coverWrap(f.expand(mm.Go, mm.Thread, "", a, c, ownerT), c.ref, ownerT)
		}), ownerT
	}
	return f.expand(mm.Go, mm.Thread, "", args, c, ownerT), ownerT
}

// coverWrap is one use of a modelled member under Args.Cover (D82): it
// records the member and lets one member be mutated. The arguments are
// bound before it (the callers use tempCall), so a mutation withholds
// the member and nothing else.
func (f *fn) coverWrap(code, ref string, result *jtype) string {
	if !f.tr.args.Cover || ref == "" {
		return code
	}
	if f.tr.repOf(result) == rVoid {
		return "java.CoverUseV(" + lit(ref) + ", func() { " + code + " })"
	}
	return "java.CoverUse(" + lit(ref) + ", func() " + f.tr.goType(result) + " { return " + code + " })"
}

// coverFunc wraps a func value the runtime will call through the JDK
// functional interface whose method is ref (D82).
func (f *fn) coverFunc(code, ref string) string {
	if !f.tr.args.Cover || ref == "" {
		return code
	}
	return "java.CoverFunc(" + lit(ref) + ", " + code + ")"
}

// appSam is the single abstract method of an application interface,
// or nil when it is not functional.
func (tr *translator) appSam(c *classInfo) *methodInfo {
	var found *methodInfo
	count := 0
	seen := map[string]bool{}
	visit := func(ic *classInfo) {
		for _, m := range ic.methods {
			if m.static || m.private || m.slot == nil {
				continue
			}
			id := m.name + m.desc
			if seen[id] {
				continue
			}
			seen[id] = true
			if !m.abstract {
				continue
			}
			// An abstract redeclaration of an Object method does not
			// count.
			if tr.memberOn("java/lang/Object", m.name, m.desc) {
				continue
			}
			// A default in a more specific interface implements it.
			if d := tr.ifaceMethod(c, id); d != nil && !d.abstract {
				continue
			}
			found = m
			count++
		}
	}
	visit(c)
	for _, ic := range tr.superInterfaces(c) {
		visit(ic)
	}
	if count != 1 {
		return nil
	}
	return found
}

// funcSig describes the Go func a functional interface is.
type funcSig struct {
	params []*jtype
	result *jtype
	thread bool
	// wrap turns the func literal into the interface's value.
	wrap func(lit string) string
}

// samInstantiated substitutes a pack functional interface's type
// arguments into its functional method's generic signature, when the
// interface's class file is on the class path.
func (tr *translator) samInstantiated(t *jtype, sam *samInfo, env *typeEnv) ([]*jtype, *jtype, bool) {
	if tr.m.App == nil {
		return nil, nil, false
	}
	e := tr.m.App.Classes[sam.owner]
	if e == nil || e.Class.Signature == "" {
		return nil, nil, false
	}
	names := formalNames(e.Class.Signature)
	if sam.owner != t.name || len(names) != len(t.args) {
		return nil, nil, false
	}
	bind := map[string]*jtype{}
	for i, n := range names {
		bind[n] = t.args[i]
	}
	for _, m := range e.Class.Methods {
		if m.Name != sam.name || m.Descriptor != sam.desc || m.Signature == "" {
			continue
		}
		sig := m.Signature
		if strings.HasPrefix(sig, "<") {
			return nil, nil, false
		}
		g := parseType(sig)
		if g.k != '(' {
			return nil, nil, false
		}
		local := &typeEnv{vars: bind, parent: env}
		var ps []*jtype
		for _, p := range g.args {
			ps = append(ps, tr.erase(p, local))
		}
		return ps, tr.erase(g.elem, local), true
	}
	return nil, nil, false
}

// formalNames lists the type parameter names of a class signature
// ("<T:Ljava/lang/Object;U:...>...").
func formalNames(sig string) []string {
	if !strings.HasPrefix(sig, "<") {
		return nil
	}
	var names []string
	i := 1
	for i < len(sig) && sig[i] != '>' {
		j := strings.IndexByte(sig[i:], ':')
		if j < 0 {
			return names
		}
		names = append(names, sig[i:i+j])
		i += j
		// Skip the bounds: ':' [class bound] (':' interface bound)*.
		for i < len(sig) && sig[i] == ':' {
			i++
			if i < len(sig) && sig[i] != ':' {
				p := &typeParser{s: sig, i: i}
				p.parse()
				i = p.i
			}
		}
	}
	return names
}

// funcSigOf describes the Go func for a functional interface type.
func (f *fn) funcSigOf(t *jtype, n *frontend.Node) *funcSig {
	tr := f.tr
	switch tr.repOf(t) {
	case rFunc:
		sam := tr.samOf(t.name)
		if sam == nil {
			break
		}
		tr.noteUse(sam.owner, sam.name+sam.desc)
		samRef := sam.owner + "." + sam.name + sam.desc
		sig := &funcSig{thread: sam.member.Thread, wrap: func(l string) string { return f.coverFunc(l, samRef) }}
		sig.params, sig.result = descTypes(sam.desc)
		if tr.spellsArgs(t) {
			if ps, r, ok := tr.samInstantiated(t, sam, f.env); ok {
				sig.params, sig.result = ps, r
			} else {
				f.diagAt(n, "pack-template", "functional type "+dotted(t.name)+" spells its type arguments but its class file is not on the class path")
			}
			g := tr.goType(t)
			sig.wrap = func(l string) string { return g + "(" + f.coverFunc(l, samRef) + ")" }
		}
		return sig
	case rIface:
		c := tr.classes[t.name]
		m := tr.appSam(c)
		if m == nil {
			break
		}
		if !tr.converted(c.name) {
			f.diagAt(n, "outside-closure", "a lambda for "+dotted(c.name)+", which is not being converted")
		}
		f.noteCall(m)
		return &funcSig{params: m.params, result: m.result, thread: m.thread(), wrap: func(l string) string {
			return "New_" + c.goName + "__fn(" + l + ")"
		}}
	}
	// A modelled interface whose Go type is not a func, with a model
	// entry "lambda:<name><descriptor>" that wraps a Go func as it.
	if mt, ok := tr.packs.Types[t.name]; ok && t.k == 'L' {
		key := ""
		for k := range mt.Members {
			if strings.HasPrefix(k, "lambda:") && strings.Contains(k, "(") && (key == "" || k < key) {
				key = k
			}
		}
		if key != "" {
			mm := mt.Members[key]
			tr.noteUse(t.name, key)
			lref := t.name + "." + key
			sig := &funcSig{thread: mm.Thread, wrap: func(l string) string { return strings.ReplaceAll(mm.Go, "$0", f.coverFunc(l, lref)) }}
			sig.params, sig.result = descTypes(key[strings.IndexByte(key, '('):])
			return sig
		}
	}
	f.unsupported(n, "lambda", "a lambda or method reference whose target "+t.String()+" is not a functional interface the translator knows")
	return nil
}

// samGeneric is the generic signature of a functional interface's
// functional method: the interface's type parameters, and the method's
// parameter and result types where they are type variables ("" for
// one that is a primitive).
type samGeneric struct {
	formals []string
	params  []string
	result  string
}

// samGenerics are the JDK functional interfaces a lambda or method
// reference most often targets. javac gives such a lambda the
// interface's type arguments as its parameter and result types, and
// the generated class casts to them: a method reference
// `list.forEach(Main::takesObject)` on a List<String> still casts each
// element to String.
var samGenerics = map[string]samGeneric{
	"java/util/function/Supplier":         {[]string{"T"}, nil, "TT;"},
	"java/util/function/Consumer":         {[]string{"T"}, []string{"TT;"}, ""},
	"java/util/function/BiConsumer":       {[]string{"T", "U"}, []string{"TT;", "TU;"}, ""},
	"java/util/function/Function":         {[]string{"T", "R"}, []string{"TT;"}, "TR;"},
	"java/util/function/BiFunction":       {[]string{"T", "U", "R"}, []string{"TT;", "TU;"}, "TR;"},
	"java/util/function/UnaryOperator":    {[]string{"T"}, []string{"TT;"}, "TT;"},
	"java/util/function/BinaryOperator":   {[]string{"T"}, []string{"TT;", "TT;"}, "TT;"},
	"java/util/function/Predicate":        {[]string{"T"}, []string{"TT;"}, ""},
	"java/util/function/BiPredicate":      {[]string{"T", "U"}, []string{"TT;", "TU;"}, ""},
	"java/util/function/IntFunction":      {[]string{"R"}, []string{""}, "TR;"},
	"java/util/function/LongFunction":     {[]string{"R"}, []string{""}, "TR;"},
	"java/util/function/DoubleFunction":   {[]string{"R"}, []string{""}, "TR;"},
	"java/util/function/ToIntFunction":    {[]string{"T"}, []string{"TT;"}, ""},
	"java/util/function/ToLongFunction":   {[]string{"T"}, []string{"TT;"}, ""},
	"java/util/function/ToDoubleFunction": {[]string{"T"}, []string{"TT;"}, ""},
	"java/util/function/ToIntBiFunction":  {[]string{"T", "U"}, []string{"TT;", "TU;"}, ""},
	"java/util/function/ObjIntConsumer":   {[]string{"T"}, []string{"TT;", ""}, ""},
	"java/util/Comparator":                {[]string{"T"}, []string{"TT;", "TT;"}, ""},
	"java/util/concurrent/Callable":       {[]string{"V"}, nil, "TV;"},
}

// samBinding resolves the generic signature of the functional method of
// the interface type t, as instantiated by t's type arguments: the
// erased parameter types ("" slots are nil) and result, or ok false
// when it is not known. A wildcard argument gives the function type
// its bound (JLS 9.9).
func (f *fn) samBinding(t *jtype) (params []*jtype, result *jtype, ok bool) {
	tr := f.tr
	var g samGeneric
	switch tr.repOf(t) {
	case rFunc, rNamed, rAny:
		var found bool
		if g, found = samGenerics[t.name]; !found {
			return nil, nil, false
		}
	case rIface:
		c := tr.classes[t.name]
		if c == nil || c.mc == nil || c.mc.Decl == nil {
			return nil, nil, false
		}
		m := tr.appSam(c)
		if m == nil || m.class != c || m.sym == nil || m.sym.Generic == "" {
			return nil, nil, false
		}
		decl := parseType(m.sym.Generic)
		if decl.k != '(' {
			return nil, nil, false
		}
		g.formals = formalNames(c.mc.Decl.Signature)
		for _, p := range decl.args {
			g.params = append(g.params, p.String())
		}
		if decl.elem != nil && decl.elem.k != 'V' {
			g.result = decl.elem.String()
		}
	default:
		return nil, nil, false
	}
	if len(g.formals) != len(t.args) {
		return nil, nil, false
	}
	bind := map[string]*jtype{}
	for i, name := range g.formals {
		a := t.args[i]
		switch a.k {
		case '+', '-':
			a = a.elem
		case '*':
			a = tObject
		}
		bind[name] = a
	}
	inst := func(sig string) *jtype {
		if sig == "" {
			return nil
		}
		r := tr.erase(substVars(parseType(sig), bind), f.env)
		if r.k != 'L' {
			return nil
		}
		return r
	}
	for _, p := range g.params {
		params = append(params, inst(p))
	}
	return params, inst(g.result), true
}

// lambdaResult is the erased return type javac gives a lambda of
// functional interface type t, when it is a reference type; nil when
// it is not known.
func (f *fn) lambdaResult(t *jtype) *jtype {
	_, r, ok := f.samBinding(t)
	if !ok {
		return nil
	}
	return r
}

// returned translates a value returned from a frame: coerced to the
// frame's coercion type first when javac would, then to its erased
// result type.
func (f *fn) returned(e *frontend.Node, fr *frame) string {
	if pt := fr.retPT; pt != nil && fr.result != nil {
		if pt := f.coerceTo([]*jtype{pt}, 0, fr.result); pt != nil {
			return f.conv(f.exprAs(e, pt), pt, fr.result, false, e)
		}
	}
	return f.exprAs(e, fr.result)
}

// lambda translates a lambda expression to a Go func literal.
func (f *fn) lambda(n *frontend.Node) (string, *jtype) {
	t := f.nodeType(n)
	sig := f.funcSigOf(t, n)
	if sig == nil {
		return "nil", t
	}
	tr := f.tr
	savedTh := f.th
	f.pushScope()
	defer f.popScope()
	var ps []string
	// A lambda whose functional interface does not pass the token runs
	// with the token of whichever thread calls it: the one bound to
	// the goroutine, or failing that its creator's.
	curTh := ""
	switch {
	case sig.thread:
		ps = append(ps, "th *java.Thread")
		f.th = "th"
	case f.th != "":
		curTh = f.temp("th")
		f.th = curTh
	}
	var prologue strings.Builder
	params := n.Children("parameters")
	for i, p := range params {
		if i >= len(sig.params) {
			break
		}
		declT := f.typ(p.Type)
		l := f.declare(p.Sym, declT)
		if tr.goType(declT) == tr.goType(sig.params[i]) {
			ps = append(ps, l.goName+" "+f.goT(declT, p))
			prologue.WriteString("_ = " + l.goName + "\n")
			continue
		}
		raw := f.temp("p")
		ps = append(ps, raw+" "+f.goT(sig.params[i], p))
		prologue.WriteString("var " + l.goName + " " + f.goT(declT, p) + " = " + f.conv(raw, sig.params[i], declT, true, p) + "\n_ = " + l.goName + "\n")
	}
	fr := &frame{result: sig.result, depth: len(f.targets)}
	if tr.repOf(sig.result) == rAny {
		fr.retPT = f.lambdaResult(t)
	}
	f.frames = append(f.frames, fr)
	var body string
	b := n.Child("body")
	if n.Str("bodyKind") == "EXPRESSION" {
		// The pattern variables of the expression are the lambda's own.
		pre := f.hoist(b)
		if tr.repOf(sig.result) == rVoid {
			body = pre + f.exprStmt(b) + "\n"
		} else {
			body = pre + "return " + f.returned(b, fr) + "\n"
		}
	} else {
		body = f.blockBody(b)
		if tr.repOf(sig.result) != rVoid && !endsInJump(b) {
			// Java knows the block cannot complete normally (it ends in
			// a try whose every path returns); Go does not.
			body += "panic(\"unreachable\")\n"
		}
	}
	f.frames = f.frames[:len(f.frames)-1]
	f.th = savedTh
	if curTh != "" && usesName(body, curTh) {
		prologue.WriteString(curTh + " := java.Cur(" + savedTh + ")\n")
	}
	head := "func(" + strings.Join(ps, ", ") + ") " + tr.goType(sig.result) + " {\n"
	return sig.wrap(head + f.frameDecls(fr) + prologue.String() + body + "}"), t
}

// memberRef translates a method reference to a Go func literal that
// makes the call.
func (f *fn) memberRef(n *frontend.Node) (string, *jtype) {
	tr := f.tr
	savedHidden := f.hiddenFrame
	f.hiddenFrame = true
	defer func() { f.hiddenFrame = savedHidden }()
	t := f.nodeType(n)
	sig := f.funcSigOf(t, n)
	s := n.Sym
	if sig == nil || s == nil {
		if s == nil {
			f.unsupported(n, "method-reference", "a method reference javac did not resolve")
		}
		return "nil", t
	}
	qual := n.Child("qualifierExpression")
	var ps []string
	savedTh := f.th
	if sig.thread {
		ps = append(ps, "th *java.Thread")
		f.th = "th"
	} else if f.th != "" {
		// As for a lambda: the running thread's token.
		f.th = "java.Cur(" + savedTh + ")"
	}
	args := make([]arg, len(sig.params))
	samPT, _, _ := f.samBinding(t)
	for i, p := range sig.params {
		name := f.temp("a")
		ps = append(ps, name+" "+f.goT(p, n))
		args[i] = arg{code: name, typ: p}
		// The generated class casts each argument to the interface's
		// instantiated parameter type before the method sees it.
		if pt := f.coerceTo(samPT, i, p); pt != nil {
			args[i] = arg{code: f.conv(name, p, pt, true, n), typ: pt}
		}
	}
	c := &call{n: n, sym: s}
	pre := ""
	var code string
	var rt *jtype
	switch {
	case n.Str("mode") == "NEW":
		ct := f.typ(qual.Type)
		c.static = ct
		c.args = args
		if ct.k == '[' {
			if len(args) != 1 {
				f.unsupported(n, "method-reference", "an array constructor reference with "+strconv.Itoa(len(args))+" parameters")
				return "nil", t
			}
			size := f.conv(args[0].code, args[0].typ, tInt, true, n)
			if ct.elem.isString() {
				code, rt = "java.NewStringArray("+size+")", ct
			} else {
				code, rt = "java.NewArray["+tr.goType(ct.elem)+"]("+size+")", ct
			}
			break
		}
		if owner := tr.classes[s.Owner]; owner != nil {
			code, rt = f.newApp(c, owner, nil)
		} else {
			code, rt = f.newModel(c)
		}
	case s.Static:
		c.kind = recvNone
		c.args = args
		c.static = f.resultStatic(s)
		code, rt = f.emitCall(c)
	case isSuperName(qual):
		c.kind = recvSuper
		c.args = args
		c.static = f.resultStatic(s)
		code, rt = f.emitCall(c)
	case isThisName(qual):
		c.kind = recvThis
		c.args = args
		c.static = f.resultStatic(s)
		code, rt = f.emitCall(c)
	case isTypeSym(qual.Sym) && qual.Kind != "METHOD_INVOCATION" && !isLocalSym(qual.Sym) && (qual.Sym.Kind != "FIELD"):
		// An unbound receiver: the first parameter is the object.
		if len(args) == 0 {
			f.unsupported(n, "method-reference", "an unbound method reference with no parameters")
			return "nil", t
		}
		recvT := f.typ(qual.Type)
		c.kind = recvExpr
		c.recv = arg{code: f.conv(args[0].code, args[0].typ, recvT, true, n), typ: recvT}
		c.args = args[1:]
		c.static = f.resultStatic(s)
		code, rt = f.emitCall(c)
	default:
		// A bound receiver: evaluated, and checked for null, once,
		// when the reference is created.
		rcode, rtyp := f.exprTyped(qual)
		r := f.temp("r")
		check := rcode
		if !f.neverNull(qual) {
			switch tr.repOf(rtyp) {
			case rStr:
				check = "java.NNS(" + rcode + ", java.NullString)"
			case rArr:
				check = "java.NNA(" + rcode + ", java.NullString)"
			case rFunc:
				check = "java.NNF(" + rcode + ", java.NullString)"
			case rPrim, rValue:
			default:
				check = "java.NN(" + rcode + ", java.NullString)"
			}
		}
		pre = r + " := " + check + "; "
		c.kind = recvExpr
		c.recv = arg{code: r, typ: rtyp}
		c.args = args
		c.static = f.resultStatic(s)
		code, rt = f.emitCall(c)
		// The receiver was checked at creation.
		code = strings.Replace(code, "java.NN("+r+", java.NullString)", r, 1)
	}
	f.th = savedTh
	var body string
	if tr.repOf(sig.result) == rVoid {
		if rt != nil && tr.repOf(rt) != rVoid {
			body = "_ = " + code
		} else {
			body = code
		}
	} else {
		body = "return " + f.conv(code, rt, sig.result, false, n)
	}
	fnLit := sig.wrap("func(" + strings.Join(ps, ", ") + ") " + tr.goType(sig.result) + " { " + body + " }")
	if pre != "" {
		return "func() " + f.goT(t, n) + " { " + pre + "return " + fnLit + " }()", t
	}
	return fnLit, t
}

// resultStatic is the erased result type of a method symbol.
func (f *fn) resultStatic(s *frontend.Symbol) *jtype {
	_, r := descTypes(s.Desc)
	return r
}

// usesName reports whether code mentions the identifier name.
func usesName(code, name string) bool {
	for i := 0; ; {
		j := strings.Index(code[i:], name)
		if j < 0 {
			return false
		}
		end := i + j + len(name)
		if end >= len(code) || !(code[end] == '_' || code[end] >= '0' && code[end] <= '9' || code[end] >= 'a' && code[end] <= 'z' || code[end] >= 'A' && code[end] <= 'Z') {
			return true
		}
		i = end
	}
}

// arrayAssignable reports whether array type a can be passed where
// array type b is expected, by Java's array subtyping.
func arrayAssignable(a, b *jtype) bool {
	switch {
	case a.k != '[' || b.k != '[':
		return false
	case b.elem.isPrim():
		return a.elem.k == b.elem.k
	case a.elem.isPrim():
		return false
	case b.elem.k == '[':
		return a.elem.k == '[' && arrayAssignable(a.elem, b.elem)
	}
	return true
}
