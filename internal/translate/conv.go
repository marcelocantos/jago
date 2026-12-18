// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

func isIntKind(k byte) bool {
	switch k {
	case 'B', 'S', 'C', 'I', 'J':
		return true
	}
	return false
}

func isFloatKind(k byte) bool { return k == 'F' || k == 'D' }

// primConv converts between primitive types with Java's semantics.
func primConv(code string, from, to byte) string {
	switch {
	case from == to, from == 'Z', to == 'Z':
		return code
	case isFloatKind(from) && isIntKind(to):
		d := code
		if from == 'F' {
			d = "float64(" + code + ")"
		}
		switch to {
		case 'J':
			return "java.D2L(" + d + ")"
		case 'I':
			return "java.D2I(" + d + ")"
		}
		return primGo[to] + "(java.D2I(" + d + "))"
	}
	return primGo[to] + "(" + code + ")"
}

// typedNil spells null for a Go type.
func typedNil(goType string) string {
	switch {
	case goType == "string":
		return "java.NullString"
	case strings.HasPrefix(goType, "*"), strings.HasPrefix(goType, "func"):
		return "(" + goType + ")(nil)"
	}
	return goType + "(nil)"
}

// dotted is a class's binary name as the JVM prints it.
func dotted(internal string) string { return strings.ReplaceAll(internal, "/", ".") }

// checkType is the Go type whose assertion is `instanceof t`, or ""
// with a predicate function, or both empty when t cannot be tested.
func (f *fn) instanceTest(t *jtype) (assert, pred string) {
	tr := f.tr
	switch tr.repOf(t) {
	case rStr:
		return "string", ""
	case rBox:
		return tr.goType(t), ""
	case rClass:
		c := tr.classes[t.name]
		return "interface{ As_" + c.goName + "() *" + c.goName + " }", ""
	case rIface:
		return tr.classes[t.name].goName, ""
	case rArr:
		if t.elem != nil && t.elem.isObject() {
			// Every array of references is an Object[].
			return "", "java.IsObjectArray"
		}
		return tr.goType(t), ""
	case rAny, rPtr, rNamed:
		if t.isObject() {
			return "any", ""
		}
		mt := tr.packs.Types[t.name]
		switch {
		case strings.HasPrefix(mt.Is, "fn:"):
			return "", strings.TrimPrefix(mt.Is, "fn:")
		case mt.Is != "":
			return mt.Is, ""
		case mt.Embed != "":
			base := mt.Embed[strings.LastIndexByte(mt.Embed, '.')+1:]
			return "interface{ As_" + base + "() *" + mt.Embed + " }", ""
		case tr.repOf(t) == rAny:
			return "", ""
		}
		return tr.goType(t), ""
	}
	return "", ""
}

// castFromAny is checkcast from an interface value to type to.
func (f *fn) castFromAny(code string, to *jtype, n *frontend.Node) string {
	tr := f.tr
	g := tr.goType(to)
	switch tr.repOf(to) {
	case rAny:
		if to.isObject() {
			return code
		}
		assert, pred := f.instanceTest(to)
		switch {
		case pred != "":
			return "java.CastIf(" + code + ", " + pred + ", " + strconv.Quote(dotted(to.name)) + ")"
		case assert != "" && assert != "any":
			return "java.Cast[any, " + assert + "](" + code + ", " + strconv.Quote(dotted(to.name)) + ")"
		}
		// A type the model spells as `any` with no test (a marker
		// interface): the cast cannot fail observably for values the
		// translated program can hold.
		return code
	case rStr:
		return "java.AStr(" + code + ")"
	case rClass:
		return tr.classes[to.name].goName + "_cast(" + code + ")"
	case rIface:
		return "java.CastTo[" + g + "](" + code + ", " + strconv.Quote(dotted(to.name)) + ")"
	case rBox:
		return "java.CastTo[" + g + "](" + code + ", " + strconv.Quote(dotted(to.name)) + ")"
	case rArr:
		if to.elem != nil && to.elem.isObject() {
			// An array of a narrower reference type read as Object[]:
			// the elements are copied (README, known differences).
			return "java.CastObjectArray(" + code + ")"
		}
		return "java.CastTo[" + g + "](" + code + ", " + strconv.Quote(arrayClassName(to)) + ")"
	case rPtr, rNamed, rFunc:
		assert, pred := f.instanceTest(to)
		if base, ok := tr.embedPtr(to); ok {
			// The object may be of a subclass: the embedded struct.
			return "java.AsPtr(java.CastTo[" + assert + "](" + code + ", " + strconv.Quote(dotted(to.name)) + "), " + assert + ".As_" + base + ")"
		}
		if pred != "" {
			return "java.CastTo[" + g + "](java.CastIf(" + code + ", " + pred + ", " + strconv.Quote(dotted(to.name)) + "), " + strconv.Quote(dotted(to.name)) + ")"
		}
		if assert != "" && assert != g {
			return "java.Cast[" + g + ", " + assert + "](" + code + ", " + strconv.Quote(dotted(to.name)) + ")"
		}
		if sam := tr.samOf(to.name); sam != nil && tr.repOf(to) == rFunc && !tr.spellsArgs(to) {
			// The value may be a func, or an object of a class that
			// implements the interface (it went through `any` as the
			// object): then the func is the method value of its
			// forwarder.
			params, result := descTypes(sam.desc)
			var types []string
			if sam.member.Thread {
				types = append(types, "*java.Thread")
			}
			for _, p := range params {
				types = append(types, tr.goType(p))
			}
			method := capitalize(sam.name)
			iface := "interface{ " + method + "(" + strings.Join(types, ", ") + ") " + tr.goType(result) + " }"
			o := f.temp("o")
			return "java.CastFn[" + g + "](" + code + ", " + strconv.Quote(dotted(to.name)) + ", func(" + o + " any) (" + g + ", bool) { if m, ok := " + o + ".(" + iface + "); ok { return m." + method + ", true }; return nil, false })"
		}
		return "java.CastTo[" + g + "](" + code + ", " + strconv.Quote(dotted(to.name)) + ")"
	}
	f.unsupported(n, "cast", "a cast to "+to.String())
	return code
}

func arrayClassName(t *jtype) string {
	if t.k != '[' {
		if t.k == 'L' {
			return "L" + dotted(t.name) + ";"
		}
		return string(t.k)
	}
	return "[" + arrayClassName(t.elem)
}

// toAny converts a value of type from to an interface value under the
// representation rules.
func (f *fn) toAny(code string, from *jtype) string {
	tr := f.tr
	switch tr.repOf(from) {
	case rPrim:
		return boxFn[from.k] + "(" + code + ")"
	case rBox, rPtr:
		return tr.ptrAny(code, from)
	case rStr:
		return "java.SAny(" + code + ")"
	case rClass:
		return "java.Up(" + code + ")"
	case rArr:
		return "java.ArrAny(" + code + ")"
	case rFunc:
		return "java.FnAny(" + code + ")"
	case rNull:
		return "any(nil)"
	case rValue:
		return "any(" + code + ")"
	}
	return code
}

// subtype reports whether Java type a is known to be a subtype of b,
// from the application's hierarchy and the model's supers.
func (tr *translator) subtype(a, b *jtype) bool {
	if a.k != 'L' || b.k != 'L' {
		return a.String() == b.String()
	}
	if a.name == b.name || b.isObject() {
		return true
	}
	if ca := tr.classes[a.name]; ca != nil {
		if cb := tr.classes[b.name]; cb != nil {
			if cb.isInterface {
				return tr.implements(ca, b.name)
			}
			return !ca.isInterface && ca.isSubclassOf(cb)
		}
		for _, s := range tr.modelSupertypes(ca) {
			if s == b.name {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	var walk func(n string) bool
	walk = func(n string) bool {
		if n == b.name {
			return true
		}
		if seen[n] {
			return false
		}
		seen[n] = true
		for _, s := range tr.supersOf(n) {
			if walk(s) {
				return true
			}
		}
		return false
	}
	return walk(a.name)
}

// conv converts Go expression code from Java type from to Java type
// to. cast is set for an explicit cast, which may narrow. n is the
// expression being converted, for diagnostics and null-check
// messages.
func (f *fn) conv(code string, from, to *jtype, cast bool, n *frontend.Node) string {
	tr := f.tr
	rf, rt := tr.repOf(from), tr.repOf(to)
	if rt == rVoid || rf == rVoid {
		return code
	}
	gf, gt := tr.goType(from), tr.goType(to)
	if rt == rUnknow {
		f.unmodelledType(n, to)
		return code
	}
	if rf == rUnknow {
		f.unmodelledType(n, from)
		return code
	}
	if rf == rNull {
		if rt == rPrim {
			// (int) null cannot compile in Java; an unboxing of the
			// null literal is written with a cast and arrives typed.
			return "java.Unbox((" + "*" + primGo[to.k] + ")(nil), " + strconv.Quote(unboxMessage(to.k, "")) + ")"
		}
		return typedNil(gt)
	}
	switch rf {
	case rPrim:
		switch rt {
		case rPrim:
			return primConv(code, from.k, to.k)
		case rBox:
			p := boxes[to.name]
			return boxFn[p] + "(" + primConv(code, from.k, p) + ")"
		case rAny:
			return boxFn[from.k] + "(" + code + ")"
		case rNamed:
			return f.castFromAny(boxFn[from.k]+"("+code+")", to, n)
		}
	case rBox:
		pf := boxes[from.name]
		switch rt {
		case rPrim:
			msg := strconv.Quote(unboxMessage(pf, f.nullCause(n)))
			if f.hiddenFrame {
				msg = "java.NullString"
			}
			return primConv("java.Unbox("+code+", "+msg+")", pf, to.k)
		case rBox:
			if gf == gt {
				return code
			}
		case rAny:
			return "java.Ref(" + code + ")"
		case rNamed:
			return "java.RefTo[" + gt + "](" + code + ")"
		}
	case rStr:
		switch rt {
		case rStr:
			return code
		case rAny:
			return "java.SAny(" + code + ")"
		case rNamed:
			return f.castFromAny("java.SAny("+code+")", to, n)
		}
	case rAny:
		switch rt {
		case rAny:
			if cast && !tr.subtype(from, to) {
				return f.castFromAny(code, to, n)
			}
			return code
		case rPrim:
			box := boxType(to.k)
			if u := from.unboxed(); u != nil {
				box = from
			}
			return f.conv(f.castFromAny(code, box, n), box, to, cast, n)
		}
		return f.castFromAny(code, to, n)
	case rClass:
		cf := tr.classes[from.name]
		switch rt {
		case rClass:
			ct := tr.classes[to.name]
			switch {
			case cf == ct:
				return code
			case cf.isSubclassOf(ct):
				return code + ".As_" + ct.goName + "()"
			}
			return ct.goName + "_cast(java.Up(" + code + "))"
		case rAny:
			if cast && !tr.subtype(from, to) {
				return f.castFromAny("java.Up("+code+")", to, n)
			}
			return "java.Up(" + code + ")"
		case rIface, rNamed:
			if tr.subtype(from, to) {
				return "java.UpTo[" + gt + "](" + code + ")"
			}
			return f.castFromAny("java.Up("+code+")", to, n)
		case rFunc:
			return f.samValue(code, from, to, n)
		case rPtr:
			// A subclass of an embeddable runtime class (Thread) seen
			// as that class: the embedded struct.
			if base, ok := tr.embedPtr(to); ok && tr.subtype(from, to) {
				return "java.AsPtr(" + code + ", (*" + cf.goName + ").As_" + base + ")"
			}
			return f.castFromAny("java.Up("+code+")", to, n)
		}
	case rIface:
		switch rt {
		case rIface:
			if tr.subtype(from, to) {
				return code
			}
			return f.castFromAny(code, to, n)
		case rAny:
			if cast && !tr.subtype(from, to) {
				return f.castFromAny(code, to, n)
			}
			return code
		case rClass, rNamed, rPtr, rStr, rBox, rArr:
			return f.castFromAny(code, to, n)
		case rFunc:
			return f.samValue(code, from, to, n)
		}
	case rNamed:
		switch rt {
		case rNamed:
			if gf == gt && (!cast || tr.subtype(from, to)) {
				return code
			}
			if !cast && tr.subtype(from, to) {
				return code
			}
			return f.castFromAny(code, to, n)
		case rAny:
			if cast && !tr.subtype(from, to) {
				return f.castFromAny(code, to, n)
			}
			return code
		case rClass, rIface, rPtr, rStr, rBox, rArr, rFunc:
			return f.castFromAny(code, to, n)
		}
	case rPtr:
		switch rt {
		case rPtr:
			if gf == gt {
				return code
			}
			if tmpl, ok := tr.packs.Types[from.name].Widen[to.name]; ok && from.k == 'L' {
				// Java widens it with no cast; the Go types differ.
				return strings.ReplaceAll(tmpl, "$x", code)
			}
			return f.castFromAny(tr.ptrAny(code, from), to, n)
		case rAny:
			if cast && !tr.subtype(from, to) {
				return f.castFromAny(tr.ptrAny(code, from), to, n)
			}
			return tr.ptrAny(code, from)
		case rNamed:
			if tr.subtype(from, to) {
				return "java.RefTo[" + gt + "](" + code + ")"
			}
			return f.castFromAny(tr.ptrAny(code, from), to, n)
		case rIface, rClass:
			return f.castFromAny(tr.ptrAny(code, from), to, n)
		}
	case rFunc:
		switch rt {
		case rFunc:
			return code
		case rAny:
			return "java.FnAny(" + code + ")"
		case rNamed, rIface, rClass:
			return f.castFromAny("java.FnAny("+code+")", to, n)
		}
	case rArr:
		switch rt {
		case rArr:
			if gf == gt {
				return code
			}
			widening := tr.repOf(from.elem) != rPrim && tr.repOf(to.elem) != rPrim && (!cast || to.elem.isObject() || tr.subtype(from.elem, to.elem))
			if widening && f.allowArrayCopy {
				// A narrower array read as a wider one (a varargs
				// call): Go slices are not covariant, so the elements
				// are copied.
				x := f.temp("e")
				return "java.ObjectArray(" + code + ", func(" + x + " " + tr.goType(from.elem) + ") " + tr.goType(to.elem) + " { return " + f.conv(x, from.elem, to.elem, false, n) + " })"
			}
			if cast && !widening {
				return f.castFromAny("java.ArrAny("+code+")", to, n)
			}
			f.unsupported(n, "array-covariance", "an array of "+javaName(from.elem)+" used as an array of "+javaName(to.elem))
			return code
		case rAny:
			return "java.ArrAny(" + code + ")"
		}
	case rValue:
		switch rt {
		case rValue:
			if gf == gt {
				return code
			}
		case rAny:
			return "any(" + code + ")"
		}
	}
	f.unsupported(n, "conversion", "a conversion from "+from.String()+" to "+to.String())
	return code
}

// unboxMessage is the JVM's NullPointerException message for
// unboxing null.
func unboxMessage(k byte, cause string) string {
	msg := `Cannot invoke "` + dotted(boxOf[k]) + "." + primJava[k] + `Value()"`
	if cause != "" {
		msg += " because " + cause + " is null"
	}
	return msg
}

// samValue turns an object that implements a functional interface
// into the Go func value of that interface: the method value of its
// implementation of the single abstract method.
func (f *fn) samValue(code string, from, to *jtype, n *frontend.Node) string {
	tr := f.tr
	sam := tr.samOf(to.name)
	if sam == nil {
		f.unsupported(n, "conversion", "a conversion from "+from.String()+" to "+to.String())
		return code
	}
	c := tr.classes[from.name]
	var m *methodInfo
	if c != nil {
		if c.isInterface {
			m = tr.ifaceMethod(c, sam.name+sam.desc)
		} else {
			m = c.classDeclares(sam.name + sam.desc)
		}
	}
	if m == nil {
		f.unsupported(n, "conversion", javaName(from)+" as "+javaName(to)+": no implementation of "+sam.name+sam.desc+" found")
		return code
	}
	g := tr.goType(to)
	v := f.temp("o")
	call := v + "." + m.callName()
	if m.thread() != sam.member.Thread {
		// The implementation takes the thread token and the func type
		// does not (or the reverse): adapt with a closure.
		params, result := descTypes(sam.desc)
		var ps, as []string
		if sam.member.Thread {
			ps = append(ps, "th *java.Thread")
		}
		if m.thread() {
			// The func may run on another thread than this one.
			as = append(as, "java.Cur("+f.thArg(n)+")")
		}
		for i, p := range params {
			ps = append(ps, "a"+strconv.Itoa(i)+" "+tr.goType(p))
			as = append(as, "a"+strconv.Itoa(i))
		}
		ret := ""
		if result.k != 'V' {
			ret = "return "
		}
		call = "func(" + strings.Join(ps, ", ") + ") " + tr.goType(result) + " { " + ret + v + "." + m.callName() + "(" + strings.Join(as, ", ") + ") }"
	}
	zero := "nil"
	cmp := v + " == nil"
	return "func() " + g + " { " + v + " := " + code + "; if " + cmp + " { return " + zero + " }; return " + f.coverFunc(call, sam.owner+"."+sam.name+sam.desc) + " }()"
}

// ifaceMethod finds a method by identity in an interface or the
// interfaces it extends.
func (tr *translator) ifaceMethod(c *classInfo, id string) *methodInfo {
	if m := c.declares[id]; m != nil {
		return m
	}
	for _, ic := range tr.superInterfaces(c) {
		if m := ic.declares[id]; m != nil {
			return m
		}
	}
	return nil
}

// embedPtr reports whether t is a runtime class that application
// classes can extend and whose Go type is the pointer to its struct
// (java.lang.Thread): base is the struct's name. A value of such a
// type may be the embedded part of an application object, so it goes
// to `any` as its self pointer and comes back through As_<base>.
func (tr *translator) embedPtr(t *jtype) (base string, ok bool) {
	if t == nil || t.k != 'L' {
		return "", false
	}
	mt, known := tr.packs.Types[t.name]
	if !known || mt.Embed == "" || mt.Go != "*"+mt.Embed {
		return "", false
	}
	return mt.Embed[strings.LastIndexByte(mt.Embed, '.')+1:], true
}

// ptrAny converts a runtime pointer to an interface value.
func (tr *translator) ptrAny(code string, from *jtype) string {
	if _, ok := tr.embedPtr(from); ok {
		return "java.Up(" + code + ")"
	}
	return "java.Ref(" + code + ")"
}
