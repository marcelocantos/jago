// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
	"unicode/utf8"
)

// emitClass returns the Go declarations of one class.
func (tr *translator) emitClass(c *classInfo) string {
	if c.isInterface {
		return tr.emitInterface(c)
	}
	var b strings.Builder
	b.WriteString(chunk("class " + c.name))
	b.WriteString("// " + c.javaDotted() + "\n\n")
	// The struct.
	embed := ""
	classDiag := func(msg string) {
		tr.diag(Diagnostic{File: c.javaPath(), Line: c.tree.Line, Class: c.name, Kind: "unsupported-construct", Message: msg})
		for _, m := range c.methods {
			if m.isCtor {
				tr.failed[m.key()] = true
			}
		}
	}
	switch {
	case c.super != nil:
		embed = c.super.goName
		if !tr.converted(c.super.name) {
			classDiag("superclass " + dotted(c.super.name) + " is not being converted")
		}
	default:
		embed = tr.rootEmbed(c)
		if embed == "" {
			classDiag("class extends " + dotted(c.superName) + ", which no pack models as extendable")
			embed = "java.Object"
		}
	}
	b.WriteString("type " + c.goName + " struct {\n" + embed + "\n")
	if c.hasOuter {
		b.WriteString("outer_ *" + c.outer.goName + "\n")
	}
	if c.capTh {
		b.WriteString("th_ *java.Thread\n")
	}
	for _, cp := range c.captures {
		b.WriteString(cp.goNm + " " + tr.goType(cp.typ) + "\n")
	}
	for _, f := range c.fields {
		if !f.static {
			b.WriteString(f.goName + " " + tr.goType(f.typ) + "\n")
		}
	}
	b.WriteString("}\n\n")

	// The class object, identity and casts.
	kind := "java.KindClass"
	switch {
	case c.isEnum:
		kind = "java.KindEnum"
	case c.isRecord:
		kind = "java.KindRecord"
	}
	b.WriteString("var " + c.goName + "_class *java.Class\n\n")
	// What Class.isInstance and getSuperclass need; a reflection
	// metadata table would be attached here too.
	super := "nil"
	switch {
	case c.super != nil && tr.emit[c.super.name]:
		super = "func() *java.Class { return " + c.super.goName + "_class }"
	case c.super == nil && c.superName != "" && c.superName != "java/lang/Object":
		super = "func() *java.Class { return java.JDKClass(" + lit(dotted(c.superName)) + ") }"
	}
	describe := ".Describe(func(x any) bool { _, ok := x.(interface{ As_" + c.goName + "() *" + c.goName + " }); return ok }, " + super + ")"
	// The interfaces the class declares, JDK and application ones, so
	// that Class.isAssignableFrom and instanceof of a JDK interface whose
	// Go type other classes share (Set, SequencedCollection) can answer
	// for an application class (D62).
	if len(c.interfaces) > 0 {
		var names []string
		for _, in := range c.interfaces {
			names = append(names, lit(dotted(in)))
		}
		describe += ".Interfaces(" + strings.Join(names, ", ") + ")"
	}
	// "class C implements Comparable<C>": what HashMap's tree bins order
	// such keys by (comparableClassFor, D63).
	for _, it := range c.tree.Children("implementsClause") {
		if it.Type == "Ljava/lang/Comparable<L"+c.name+";>;" {
			describe += ".ComparableSelf()"
			break
		}
	}
	switch {
	case c.isEnum:
		b.WriteString("func init() {\n" + c.goName + "_class = java.NewEnumClass(" + lit(c.javaDotted()) + ", " + lit(c.simpleName()) + ", func() []any {\n" +
			c.goName + "_clinit()\nout := make([]any, len(" + c.goName + "_values_))\nfor i, v := range " + c.goName + "_values_ {\nout[i] = java.Up(v)\n}\nreturn out\n})" + describe + "\n}\n\n")
	case c.enumBody != nil:
		b.WriteString("func init() {\n" + c.goName + "_class = java.NewEnumBodyClass(" + lit(c.javaDotted()) + ", " + c.enumBody.goName + "_class)" + describe + "\n}\n\n")
	default:
		b.WriteString("func init() {\n" + c.goName + "_class = java.NewClass(" + lit(c.javaDotted()) + ", " + lit(c.simpleName()) + ", " + kind + ")" + describe + "\n}\n\n")
	}
	b.WriteString("func (this *" + c.goName + ") Class_() *java.Class { return " + c.goName + "_class }\n\n")
	if tr.implements(c, "java/lang/Cloneable") && (c.super == nil || !tr.implements(c.super, "java/lang/Cloneable")) {
		// The marker Object.clone() and `instanceof Cloneable` test.
		b.WriteString("func (this *" + c.goName + ") Cloneable_() {}\n\n")
	}
	for k := c; k != nil; k = k.super {
		target := "this"
		if k != c {
			target = "&this." + k.goName
		}
		b.WriteString("func (this *" + c.goName + ") As_" + k.goName + "() *" + k.goName + " {\nif this == nil {\nreturn nil\n}\nreturn " + target + "\n}\n\n")
	}
	b.WriteString("func " + c.goName + "_cast(x any) *" + c.goName + " {\nif x == nil {\nreturn nil\n}\nif v, ok := x.(interface{ As_" + c.goName + "() *" + c.goName + " }); ok {\nreturn v.As_" + c.goName + "()\n}\npanic(java.CastFail(x, " + c.goName + "_class).Self())\n}\n\n")
	if c.needsZero {
		b.WriteString("func (this *" + c.goName + ") zero_" + c.goName + "() {\n")
		if c.super != nil && c.super.needsZero {
			b.WriteString("this." + c.super.goName + ".zero_" + c.super.goName + "()\n")
		}
		for _, f := range c.fields {
			if !f.static && f.typ.isString() {
				b.WriteString("this." + f.goName + " = java.NullString\n")
			}
		}
		b.WriteString("}\n\n")
	}
	b.WriteString(tr.emitStatics(c))
	for _, m := range c.methods {
		b.WriteString(chunk(m.key()) + tr.emitMethod(m))
	}
	return b.String()
}

// zeroValue is the Go zero literal of a static field's default value.
func (tr *translator) staticDecl(c *classInfo, f *fieldInfo) string {
	g := tr.goType(f.typ)
	name := c.goName + "_" + f.goName
	if f.konst {
		if v, ok := symConst(f.tree.Sym.Const, f.typ); ok {
			if v.k == 's' && strings.ContainsRune(v.s, utf8.RuneError) {
				tr.diag(Diagnostic{File: c.javaPath(), Line: f.tree.Line, Class: c.name, Kind: "unsupported-construct", Message: "string-constant: the constant field " + f.name + " holds U+FFFD: the front end gives a lone surrogate (\\uD800 to \\uDFFF) as U+FFFD, so the constant javac compiled cannot be known"})
			}
			return "var " + name + " " + g + " = " + v.goLit() + "\n"
		}
	}
	if f.typ.isString() {
		return "var " + name + " " + g + " = java.NullString\n"
	}
	return "var " + name + " " + g + "\n"
}

// emitStatics emits a class's static fields and its initialiser.
func (tr *translator) emitStatics(c *classInfo) string {
	var b strings.Builder
	for _, f := range c.fields {
		if f.static {
			b.WriteString(tr.staticDecl(c, f))
		}
	}
	if c.isEnum {
		b.WriteString("var " + c.goName + "_values_ []*" + c.goName + "\n")
	}
	b.WriteString("\n")
	if !c.hasClinit {
		return b.String()
	}
	for _, f := range c.fields {
		if f.static {
			name := c.goName + "_" + f.goName
			b.WriteString("func " + name + "_ref() *" + tr.goType(f.typ) + " {\n" + c.goName + "_clinit()\nreturn &" + name + "\n}\n\n")
		}
	}
	key := methodKey(c.name, "<clinit>", "()V")
	f := tr.newFn(c, &methodInfo{class: c, name: "<clinit>", desc: "()V", static: true, env: c.env}, true, c.env)
	fr := &frame{result: tVoid}
	f.frames = []*frame{fr}
	f.mutated = mutatedLocals(c.statics...)
	var body strings.Builder
	var values []string
	ordinal := 0
	for _, mem := range c.statics {
		if mem.Kind == "BLOCK" {
			body.WriteString("{\n" + f.blockBody(mem) + "}\n")
			continue
		}
		fi := c.fieldOf(mem)
		init := mem.Child("initializer")
		if mem.Sym != nil && mem.Sym.Kind == "ENUM_CONSTANT" {
			body.WriteString(f.enumConstant(c, fi, init, ordinal))
			values = append(values, c.goName+"_"+fi.goName)
			ordinal++
			continue
		}
		if init.Kind == "NEW_ARRAY" && init.Type == "" {
			init.Type = mem.Type
		}
		body.WriteString(f.hoist(init) + c.goName + "_" + fi.goName + " = " + f.exprAs(init, fi.typ) + "\n")
	}
	text := body.String()
	if c.isEnum {
		// $VALUES is assigned right after the constants, before the
		// enum's other static initialisers.
		text = tr.enumValuesAt(c, c.statics, f, values)
	}
	if len(f.diags) > 0 {
		tr.failed[key] = true
		tr.diags = append(tr.diags, f.diags...)
		text = "panic(&java.NotTranslated{What: " + lit(dotted(c.name)+".<clinit>: "+f.diags[0].Message) + "})\n"
	}
	if why := tr.forced[key]; why != "" {
		text = "panic(&java.NotTranslated{What: " + lit(dotted(c.name)+".<clinit>: internal: generated Go does not "+why) + "})\n"
	}
	tr.calls[key] = f.callees
	b.WriteString(chunk(key))
	b.WriteString("var " + c.goName + "_init_ java.ClassInit\n\n")
	b.WriteString("func " + c.goName + "_clinit() {\nif " + c.goName + "_init_.Done() {\nreturn\n}\n" + c.goName + "_init_.Run(" + lit(c.javaDotted()) + ", func() {\n")
	for k := c.super; k != nil; k = k.super {
		if k.hasClinit {
			b.WriteString(k.goName + "_clinit()\n")
			break
		}
	}
	// Then the superinterfaces that declare default methods (JLS
	// 12.4.2 step 7).
	for _, ic := range tr.initInterfaces(c) {
		b.WriteString(ic.goName + "_clinit()\n")
		if tr.calls[key] == nil {
			tr.calls[key] = map[string]bool{}
		}
		tr.calls[key][methodKey(ic.name, "<clinit>", "()V")] = true
	}
	b.WriteString(f.frameDecls(fr) + text + "})\n}\n\n")
	return b.String()
}

// enumValuesAt re-emits an enum's static initialiser with the $VALUES
// assignment placed after the last constant.
func (tr *translator) enumValuesAt(c *classInfo, statics []*frontend.Node, f *fn, values []string) string {
	// The body was already translated once into f; translate again
	// would duplicate diagnostics, so rebuild from the pieces: the
	// constants come first in source order by the language's rule.
	f2 := tr.newFn(c, f.m, true, c.env)
	f2.frames = f.frames
	f2.mutated = f.mutated
	var b strings.Builder
	ordinal := 0
	done := false
	emitValues := func() {
		if !done {
			b.WriteString(c.goName + "_values_ = []*" + c.goName + "{" + strings.Join(values, ", ") + "}\n")
			done = true
		}
	}
	for _, mem := range statics {
		if mem.Kind == "BLOCK" {
			emitValues()
			b.WriteString("{\n" + f2.blockBody(mem) + "}\n")
			continue
		}
		fi := c.fieldOf(mem)
		init := mem.Child("initializer")
		if mem.Sym != nil && mem.Sym.Kind == "ENUM_CONSTANT" {
			b.WriteString(f2.enumConstant(c, fi, init, ordinal))
			ordinal++
			continue
		}
		emitValues()
		b.WriteString(f2.hoist(init) + c.goName + "_" + fi.goName + " = " + f2.exprAs(init, fi.typ) + "\n")
	}
	emitValues()
	for k := range f2.callees {
		f.callees[k] = true
	}
	return b.String()
}

func (c *classInfo) fieldOf(mem *frontend.Node) *fieldInfo {
	for _, f := range c.fields {
		if f.tree == mem {
			return f
		}
	}
	return nil
}

// enumConstant emits the creation of one enum constant.
func (f *fn) enumConstant(c *classInfo, fi *fieldInfo, init *frontend.Node, ordinal int) string {
	tr := f.tr
	s := init.Sym
	owner := tr.classes[s.Owner]
	if owner == nil {
		f.unsupported(init, "enum", "an enum constant javac did not resolve")
		return ""
	}
	m := tr.findMethod(owner, "<init>", s.Desc)
	if m == nil {
		f.unsupported(init, "enum", "an enum constant with no constructor in the model")
		return ""
	}
	call := &call{n: init, sym: s, static: &jtype{k: 'L', name: owner.name}}
	for _, a := range init.Children("arguments") {
		call.args = append(call.args, arg{node: a})
	}
	args, _ := f.convertArgs(call, m.params)
	hidden := []string{lit(fi.name), "int32(" + strconv.Itoa(ordinal) + ")"}
	if m.thread() {
		hidden = append([]string{f.thArg(init)}, hidden...)
	}
	f.noteCall(m)
	code := "New_" + owner.goName + m.suffix + "(" + strings.Join(append(hidden, args...), ", ") + ")"
	if owner != c {
		code += ".As_" + c.goName + "()"
	}
	return c.goName + "_" + fi.goName + " = " + code + "\n"
}

// mutatedLocals finds the locals assigned after their declaration.
func mutatedLocals(roots ...*frontend.Node) map[int]bool {
	out := map[int]bool{}
	mark := func(v *frontend.Node) {
		for v != nil && v.Kind == "PARENTHESIZED" {
			v = v.Child("expression")
		}
		if v != nil && v.Kind == "IDENTIFIER" && isLocalSym(v.Sym) {
			out[v.Sym.ID] = true
		}
	}
	for _, r := range roots {
		if r == nil {
			continue
		}
		r.Walk(func(n *frontend.Node) bool {
			switch {
			case n.Kind == "ASSIGNMENT" || strings.HasSuffix(n.Kind, "_ASSIGNMENT"):
				mark(n.Child("variable"))
			case strings.HasSuffix(n.Kind, "INCREMENT") || strings.HasSuffix(n.Kind, "DECREMENT"):
				mark(n.Child("expression"))
			case n.Kind == "VARIABLE" && isLocalSym(n.Sym) && n.Child("initializer") == nil:
				// Declared without a value and assigned later.
				out[n.Sym.ID] = true
			}
			return true
		})
	}
	return out
}

// signature builds a method's Go parameter list and declares the
// parameters in f.
func (tr *translator) params(f *fn, m *methodInfo, hidden bool) (decl []string, names []string) {
	c := m.class
	if m.thread() || (m.isCtor && c.capTh) {
		decl = append(decl, "th *java.Thread")
		names = append(names, "th")
	}
	if m.isCtor && hidden {
		if c.hasOuter {
			decl = append(decl, "outer_ *"+c.outer.goName)
			names = append(names, "outer_")
		}
		for _, cp := range c.captures {
			decl = append(decl, cp.goNm+" "+tr.goType(cp.typ))
			names = append(names, cp.goNm)
		}
		if c.isEnum || c.enumBody != nil {
			decl = append(decl, "name_ string", "ordinal_ int32")
			names = append(names, "name_", "ordinal_")
		}
	}
	var ptrees []*frontend.Node
	if m.tree != nil {
		ptrees = m.tree.Children("parameters")
	}
	for i, p := range m.params {
		name := "a" + strconv.Itoa(i)
		if i < len(ptrees) && ptrees[i].Sym != nil && f != nil {
			name = f.declare(ptrees[i].Sym, p).goName
		}
		decl = append(decl, name+" "+tr.goType(p))
		names = append(names, name)
	}
	return decl, names
}

func (tr *translator) resultGo(m *methodInfo) string {
	if m.result == nil || m.result.k == 'V' {
		return ""
	}
	return " " + tr.goType(m.result)
}

// stubBody is the body of a method that is not translated.
func stubBody(m *methodInfo, why string) string {
	return "panic(&java.NotTranslated{What: " + lit(dotted(m.class.name)+"."+m.name+m.desc+": "+why) + "})\n"
}

// methodFn creates the translation state for a method body.
func (tr *translator) methodFn(m *methodInfo) *fn {
	c := m.class
	f := tr.newFn(c, m, m.static, m.env)
	switch {
	case m.thread() || (m.isCtor && c.capTh):
		f.th = "th"
	case c.capTh && !m.static:
		// The token the object was created with, or the running
		// thread's when the object has been handed to another.
		f.th = "java.Cur(this.th_)"
	}
	return f
}

// emitMethod emits one method, constructor or synthesised member.
func (tr *translator) emitMethod(m *methodInfo) string {
	c := m.class
	if m.isCtor {
		return tr.emitCtor(m)
	}
	key := m.key()
	f := tr.methodFn(m)
	decl, names := tr.params(f, m, false)
	sig := "(" + strings.Join(decl, ", ") + ")" + tr.resultGo(m)
	call := "(" + strings.Join(names, ", ") + ")"
	ret := ""
	if m.result.k != 'V' {
		ret = "return "
	}
	var b strings.Builder
	// The body.
	var body string
	switch {
	case tr.forced[key] != "":
		body = stubBody(m, "internal: generated Go does not "+tr.forced[key])
		tr.failed[key] = true
	case m.implicit != "":
		body = tr.implicitBody(f, m)
	case m.bridge:
		body = tr.bridgeBody(f, m, names)
	case m.defaultOf != nil:
		d := m.defaultOf
		args := append([]string{"java.UpTo[" + d.class.goName + "](this)"}, names...)
		body = ret + d.class.goName + "_" + d.goName + "__default(" + strings.Join(args, ", ") + ")\n"
	case m.abstract:
		body = ""
	case m.tree == nil || m.tree.Child("body") == nil:
		body = stubBody(m, "the method has no body in the source (native)")
		tr.failed[key] = true
		line := c.tree.Line
		if m.tree != nil {
			line = m.tree.Line
		}
		tr.diag(Diagnostic{File: c.javaPath(), Line: line, Class: c.name, Method: key, Kind: "unsupported-construct", Message: "native method"})
	case !tr.wanted(m):
		body = stubBody(m, "outside the converted closure")
		tr.failed[key] = true
	default:
		body = tr.translateBody(f, m)
	}
	if c.isInterface {
		switch {
		case m.static:
			b.WriteString("func " + c.goName + "_" + m.goName + sig + " {\n" + tr.clinitCall(c) + body + "}\n\n")
		case m.isDefault || m.private:
			// A default method, or a private instance method (which is
			// not in the Go interface: it is called directly).
			self := append([]string{"this " + c.goName}, decl...)
			b.WriteString("func " + c.goName + "_" + m.goName + "__default(" + strings.Join(self, ", ") + ")" + tr.resultGo(m) + " {\n" + body + "}\n\n")
		}
		return b.String()
	}
	if m.static {
		b.WriteString("func " + c.goName + "_" + m.goName + sig + " {\n" + tr.clinitCall(c) + body + "}\n\n")
		return b.String()
	}
	recv := "func (this *" + c.goName + ") "
	if !m.abstract {
		b.WriteString(recv + m.implName() + sig + " {\n" + body + "}\n\n")
	}
	if m.virtual && m.root {
		// The dispatcher: the call goes to the most-derived class's
		// implementation.
		var types []string
		if m.thread() {
			types = append(types, "*java.Thread")
		}
		for _, p := range m.params {
			types = append(types, tr.goType(p))
		}
		iface := "interface{ " + m.implName() + "(" + strings.Join(types, ", ") + ")" + tr.resultGo(m) + " }"
		b.WriteString(recv + m.goName + sig + " {\n" + ret + "this.Self().(" + iface + ")." + m.implName() + call + "\n}\n\n")
	} else if m.abstract && !m.virtual {
		b.WriteString(recv + m.goName + sig + " {\n" + stubBody(m, "an abstract method with no implementation in the converted classes") + "}\n\n")
	}
	if m.forward != "" && (!m.virtual || m.root) {
		fret := ret
		if tr.args.Cover && m.forwardRef != "" {
			// The runtime's call of the override is a use of the member
			// it overrides (D82); a mutation withholds it.
			skip := "return"
			if m.result.k != 'V' {
				skip = "return *new(" + tr.goType(m.result) + ")"
			}
			fret = "if java.CoverOverride(" + lit(m.forwardRef) + ") { " + skip + " }\n" + ret
		}
		if m.thread() && !m.forwardTh {
			// The runtime calls this without a token: the method runs
			// with the one bound to the goroutine.
			b.WriteString(recv + m.forward + "(" + strings.Join(decl[1:], ", ") + ")" + tr.resultGo(m) + " {\n" + fret + "this." + m.goName + "(" + strings.Join(append([]string{"java.CurrentThread()"}, names[1:]...), ", ") + ")\n}\n\n")
		} else {
			b.WriteString(recv + m.forward + sig + " {\n" + fret + "this." + m.goName + call + "\n}\n\n")
		}
	}
	if m.slot != nil && m.slot.advised && !tr.advised[key] && (!m.virtual || m.root) {
		// Another implementation of this method is advised; this one is
		// not, so its proxy is the method itself.
		b.WriteString(recv + m.goName + "__proxy" + sig + " {\n" + ret + "this." + m.goName + call + "\n}\n\n")
	}
	return b.String()
}

func lineOf(m *methodInfo) int {
	if m.tree != nil {
		return m.tree.Line
	}
	return m.class.tree.Line
}

// clinitCall is the class-initialisation trigger at the start of a
// static method.
func (tr *translator) clinitCall(c *classInfo) string {
	for k := c; k != nil; k = k.super {
		if k.hasClinit {
			return k.goName + "_clinit()\n"
		}
	}
	return ""
}

// translateBody translates a method's block. On any diagnostic the
// method becomes a stub.
func (tr *translator) translateBody(f *fn, m *methodInfo) string {
	key := m.key()
	body := m.tree.Child("body")
	fr := &frame{result: m.result}
	f.frames = []*frame{fr}
	f.mutated = mutatedLocals(body)
	var pre strings.Builder
	if flagsOf(m.tree)["synchronized"] {
		// The method holds the monitor of this, or of the class object
		// when it is static, for the whole body.
		lock := "this"
		if m.static {
			lock = m.class.goName + "_class"
		}
		th := f.thArg(m.tree)
		mon := f.temp("mon")
		pre.WriteString(mon + " := java.MonitorEnter(" + th + ", " + lock + ", \"\")\ndefer " + mon + ".Exit(" + th + ")\n")
	}
	for _, p := range m.tree.Children("parameters") {
		if l := f.locals[p.Sym.ID]; l != nil {
			f.goT(l.typ, p)
			pre.WriteString("_ = " + l.goName + "\n")
		}
	}
	if m.result.k != 'V' {
		f.goT(m.result, m.tree)
	}
	text := f.blockBody(body)
	tr.calls[key] = f.callees
	if len(f.diags) > 0 {
		tr.failed[key] = true
		tr.diags = append(tr.diags, f.diags...)
		return stubBody(m, f.diags[0].Kind+": "+f.diags[0].Message)
	}
	out := f.frameDecls(fr) + pre.String() + text
	if tr.args.Cover {
		out = "java.CoverMethod(" + lit(key) + ")\n" + out
	}
	if m.result.k != 'V' && !endsInJump(body) {
		out += "panic(\"unreachable\")\n"
	}
	return out
}

func endsInJump(block *frontend.Node) bool {
	list := block.Children("statements")
	if len(list) == 0 {
		return false
	}
	switch list[len(list)-1].Kind {
	case "RETURN", "THROW":
		return true
	}
	return false
}

// bridgeBody is a javac bridge: cast the arguments, call the real
// method, widen the result.
func (tr *translator) bridgeBody(f *fn, m *methodInfo, names []string) string {
	t := m.target
	var args []string
	i := 0
	if m.thread() {
		i = 1
	}
	if t.thread() {
		args = append(args, f.thArg(nil))
	}
	for j, p := range m.params {
		args = append(args, f.conv(names[i+j], p, t.params[j], true, nil))
	}
	call := "this." + t.callName() + "(" + strings.Join(args, ", ") + ")"
	tr.calls[m.key()] = map[string]bool{t.key(): true}
	if m.result.k == 'V' {
		return call + "\n"
	}
	return "return " + f.conv(call, t.result, m.result, false, nil) + "\n"
}

// implicitBody is the body of a method javac generates.
func (tr *translator) implicitBody(f *fn, m *methodInfo) string {
	c := m.class
	switch m.implicit {
	case "accessor":
		return "return this." + m.field.goName + "\n"
	case "values":
		return c.goName + "_clinit()\nreturn append([]*" + c.goName + "{}, " + c.goName + "_values_...)\n"
	case "valueOf":
		return c.goName + "_clinit()\nreturn " + c.goName + "_cast(java.EnumValueOf(" + c.goName + "_class, a0))\n"
	case "equals":
		var b strings.Builder
		b.WriteString("o, ok := a0.(interface{ As_" + c.goName + "() *" + c.goName + " })\nif !ok {\nreturn false\n}\nother := o.As_" + c.goName + "()\n_ = other\n")
		for _, fi := range c.fields {
			if fi.static {
				continue
			}
			b.WriteString("if !java.ObjectsEquals(" + f.toAnyExpr("this."+fi.goName, fi.typ) + ", " + f.toAnyExpr("other."+fi.goName, fi.typ) + ") {\nreturn false\n}\n")
		}
		b.WriteString("return true\n")
		return b.String()
	case "hashCode":
		var b strings.Builder
		b.WriteString("h := int32(0)\n")
		for _, fi := range c.fields {
			if fi.static {
				continue
			}
			b.WriteString("h = h*31 + java.ObjectsHashCode(" + f.toAnyExpr("this."+fi.goName, fi.typ) + ")\n")
		}
		b.WriteString("return h\n")
		return b.String()
	case "toString":
		parts := []string{lit(c.simpleName() + "[")}
		first := true
		for _, fi := range c.fields {
			if fi.static {
				continue
			}
			label := fi.name + "="
			if !first {
				label = ", " + label
			}
			first = false
			parts = append(parts, lit(label), f.strConv("this."+fi.goName, fi.typ))
		}
		parts = append(parts, lit("]"))
		return "return java.Concat(" + strings.Join(parts, ", ") + ")\n"
	}
	return stubBody(m, "an implicit member the translator does not generate")
}

// ctorParts splits a constructor body at its explicit constructor
// call, this(...) or super(...): the statements before it (the
// prologue of a flexible constructor body, JEP 513, Java 25), the call
// itself (nil when the body has none) and the statements after it. The
// call is a statement of the body's own block, never nested.
func ctorParts(body *frontend.Node) (prologue []*frontend.Node, call *frontend.Node, rest []*frontend.Node) {
	list := body.Children("statements")
	for i, st := range list {
		if st.Kind != "EXPRESSION_STATEMENT" {
			continue
		}
		e := st.Child("expression")
		if e.Kind != "METHOD_INVOCATION" {
			continue
		}
		sel := e.Child("methodSelect")
		if sel == nil {
			continue
		}
		if (sel.Kind == "IDENTIFIER" && (sel.Str("name") == "super" || sel.Str("name") == "this")) ||
			(sel.Kind == "MEMBER_SELECT" && sel.Str("identifier") == "super") {
			return list[:i], e, list[i+1:]
		}
	}
	return nil, nil, list
}

// emitCtor emits New_C and init_C for one constructor.
func (tr *translator) emitCtor(m *methodInfo) string {
	c := m.class
	key := m.key()
	f := tr.methodFn(m)
	decl, names := tr.params(f, m, true)
	sig := "(" + strings.Join(decl, ", ") + ")"
	call := "(" + strings.Join(names, ", ") + ")"
	var b strings.Builder
	if !c.isAbstract {
		b.WriteString("func New_" + c.goName + m.suffix + sig + " *" + c.goName + " {\n" + tr.clinitCall(c) +
			"this := &" + c.goName + "{}\nthis.SetSelf(this)\n")
		if c.needsZero {
			b.WriteString("this.zero_" + c.goName + "()\n")
		}
		b.WriteString("this." + m.goName + call + "\nreturn this\n}\n\n")
	}
	var body string
	switch {
	case tr.failed[key]:
		body = stubBody(m, "the class cannot be constructed (see the class's diagnostic)")
	case !tr.wanted(m):
		body = stubBody(m, "outside the converted closure")
		tr.failed[key] = true
	default:
		body = tr.ctorBody(f, m)
	}
	b.WriteString("func (this *" + c.goName + ") " + m.goName + sig + " {\n" + body + "}\n\n")
	return b.String()
}

func (tr *translator) ctorBody(f *fn, m *methodInfo) string {
	c := m.class
	key := m.key()
	body := m.tree.Child("body")
	fr := &frame{result: tVoid}
	f.frames = []*frame{fr}
	f.mutated = mutatedLocals(append([]*frontend.Node{body}, c.inits...)...)
	var b strings.Builder
	if c.hasOuter {
		b.WriteString("this.outer_ = outer_\n")
	}
	if c.capTh {
		b.WriteString("this.th_ = th\n")
	}
	for _, cp := range c.captures {
		b.WriteString("this." + cp.goNm + " = " + cp.goNm + "\n")
	}
	for _, p := range m.tree.Children("parameters") {
		if l := f.locals[p.Sym.ID]; l != nil {
			f.goT(l.typ, p)
			b.WriteString("_ = " + l.goName + "\n")
		}
	}
	prologue, explicit, rest := ctorParts(body)
	// The prologue's locals stay in scope for the rest of the body. Its
	// statements run before the superclass constructor (or the one this
	// delegates to): the fields it assigns hold their values when the
	// superclass constructor calls an override, and the field
	// initialisers of this class, which follow super(...), have not run.
	f.pushScope()
	b.WriteString(f.stmts(prologue))
	delegates := false
	if explicit != nil {
		sel := explicit.Child("methodSelect")
		delegates = sel.Kind == "IDENTIFIER" && sel.Str("name") == "this"
		b.WriteString(f.hoist(explicit) + f.ctorCall(m, explicit, delegates) + "\n")
	}
	if !delegates {
		// Field initialisers and instance initialiser blocks run after
		// the superclass constructor, in source order.
		for _, mem := range c.inits {
			if mem.Kind == "BLOCK" {
				b.WriteString("{\n" + f.blockBody(mem) + "}\n")
				continue
			}
			fi := c.fieldOf(mem)
			init := mem.Child("initializer")
			if init.Kind == "NEW_ARRAY" && init.Type == "" {
				init.Type = mem.Type
			}
			if bad := tr.checkType(fi.typ); bad != "" {
				f.diagAt(mem, "unmodelled-type", "field "+fi.name+" has type "+dotted(bad)+", which has no pack model entry with a Go type")
			}
			b.WriteString(f.hoist(init) + "this." + fi.goName + " = " + f.exprAs(init, fi.typ) + "\n")
		}
	}
	b.WriteString(f.stmts(rest))
	f.popScope()
	if c.isRecord && tr.isCanonical(m) && !assignsField(body) {
		// A compact or implicit canonical constructor: the fields are
		// assigned from the (possibly reassigned) parameters at the end.
		ptrees := m.tree.Children("parameters")
		i := 0
		for _, fi := range c.fields {
			if fi.static {
				continue
			}
			if i < len(ptrees) {
				if l := f.locals[ptrees[i].Sym.ID]; l != nil {
					b.WriteString("this." + fi.goName + " = " + l.goName + "\n")
				}
			}
			i++
		}
	}
	tr.calls[key] = f.callees
	if len(f.diags) > 0 {
		tr.failed[key] = true
		tr.diags = append(tr.diags, f.diags...)
		return stubBody(m, f.diags[0].Kind+": "+f.diags[0].Message)
	}
	return f.frameDecls(fr) + b.String()
}

func (tr *translator) isCanonical(m *methodInfo) bool {
	var comps []*jtype
	for _, f := range m.class.fields {
		if !f.static {
			comps = append(comps, f.typ)
		}
	}
	if len(comps) != len(m.params) {
		return false
	}
	for i := range comps {
		if comps[i].String() != m.params[i].String() {
			return false
		}
	}
	return true
}

func assignsField(body *frontend.Node) bool {
	found := false
	body.Walk(func(n *frontend.Node) bool {
		if n.Kind == "ASSIGNMENT" {
			v := n.Child("variable")
			if v != nil && v.Sym != nil && v.Sym.Kind == "FIELD" {
				found = true
			}
		}
		return !found
	})
	return found
}

// ctorCall translates this(...) or super(...).
func (f *fn) ctorCall(m *methodInfo, e *frontend.Node, delegates bool) string {
	tr := f.tr
	c := m.class
	s := e.Sym
	if s == nil {
		s = e.Child("methodSelect").Sym
	}
	call := &call{n: e, sym: s, static: tVoid}
	for _, a := range e.Children("arguments") {
		call.args = append(call.args, arg{node: a})
	}
	enumHidden := func() []string {
		if c.isEnum || c.enumBody != nil {
			return []string{"name_", "ordinal_"}
		}
		return nil
	}
	if delegates {
		t := tr.findMethod(c, "<init>", s.Desc)
		if t == nil {
			f.unsupported(e, "constructor", "this(...) to a constructor that is not in the model")
			return ""
		}
		f.noteCall(t)
		args, _ := f.convertArgs(call, t.params)
		var hidden []string
		if t.thread() || c.capTh {
			hidden = append(hidden, f.thArg(e))
		}
		if c.hasOuter {
			hidden = append(hidden, "outer_")
		}
		for _, cp := range c.captures {
			hidden = append(hidden, cp.goNm)
		}
		hidden = append(hidden, enumHidden()...)
		return "this." + t.goName + "(" + strings.Join(append(hidden, args...), ", ") + ")"
	}
	if sup := c.super; sup != nil {
		t := tr.findMethod(sup, "<init>", s.Desc)
		if t == nil {
			f.unsupported(e, "constructor", "super(...) to a constructor that is not in the model")
			return ""
		}
		f.noteCall(t)
		args, _ := f.convertArgs(call, t.params)
		var enclosing *frontend.Node
		if sel := e.Child("methodSelect"); sel.Kind == "MEMBER_SELECT" {
			enclosing = sel.Child("expression")
		}
		hidden := f.hiddenArgs(sup, t, enclosing, e)
		hidden = append(hidden, enumHidden()...)
		return "this." + sup.goName + "." + t.goName + "(" + strings.Join(append(hidden, args...), ", ") + ")"
	}
	// A modelled superclass.
	switch s.Owner {
	case "java/lang/Object", "java/lang/Record":
		return ""
	case "java/lang/Enum":
		return "this.Enum.InitEnum(name_, ordinal_)"
	}
	tr.lastRef = ""
	mm, _, ok := tr.lookupMember(s.Owner, "<init>", s.Desc)
	ref := tr.lastRef
	mt := tr.packs.Types[s.Owner]
	if !ok || mt.Embed == "" || !bareName.MatchString(mm.Go) {
		f.diagAt(e, "unmodelled-member", "constructor "+dotted(s.Owner)+s.Desc+" is not modelled as an init method of an embeddable type")
		return ""
	}
	params, _ := f.modelSig(call, mm.Go)
	args, _ := f.convertArgs(call, params)
	if mm.Thread {
		args = append([]string{f.thArg(e)}, args...)
	}
	base := mt.Embed[strings.LastIndexByte(mt.Embed, '.')+1:]
	if tr.args.Cover && ref != "" {
		// D82: the arguments are bound first, so a mutation withholds
		// the constructor alone.
		pre := ""
		for i, a := range args {
			v := f.temp("a")
			pre += v + " := " + a + "; "
			args[i] = v
		}
		return "{ " + pre + "java.CoverUseV(" + lit(ref) + ", func() { this." + base + "." + mm.Go + "(" + strings.Join(args, ", ") + ") }) }"
	}
	return "this." + base + "." + mm.Go + "(" + strings.Join(args, ", ") + ")"
}

// emitInterface emits an application interface: the Go interface, its
// constants, static and default methods, and the adapter lambdas use.
func (tr *translator) emitInterface(c *classInfo) string {
	var b strings.Builder
	b.WriteString(chunk("class " + c.name))
	b.WriteString("// " + c.javaDotted() + "\n\n")
	b.WriteString("type " + c.goName + " interface {\n")
	for _, in := range c.interfaces {
		if ic := tr.classes[in]; ic != nil {
			b.WriteString(ic.goName + "\n")
		}
	}
	sigOf := func(m *methodInfo, name string) string {
		var types []string
		if m.thread() {
			types = append(types, "*java.Thread")
		}
		for _, p := range m.params {
			types = append(types, tr.goType(p))
		}
		return name + "(" + strings.Join(types, ", ") + ")" + tr.resultGo(m)
	}
	for _, m := range c.methods {
		if m.static || m.private || m.slot == nil {
			continue
		}
		b.WriteString(sigOf(m, m.goName) + "\n")
		if m.slot.advised {
			b.WriteString(sigOf(m, m.goName+"__proxy") + "\n")
		}
	}
	b.WriteString("}\n\n")
	b.WriteString("var " + c.goName + "_class *java.Class\n\nfunc init() {\n" + c.goName + "_class = java.NewClass(" + lit(c.javaDotted()) + ", " + lit(c.simpleName()) + ", java.KindInterface).Describe(func(x any) bool { _, ok := x.(" + c.goName + "); return ok }, nil)\n}\n\n")
	b.WriteString(tr.emitStatics(c))
	for _, m := range c.methods {
		if m.static || m.isDefault || m.private {
			b.WriteString(chunk(m.key()) + tr.emitMethod(m))
		}
	}
	b.WriteString(chunk("class " + c.name))
	// The adapter a lambda for this interface becomes.
	if sam := tr.appSam(c); sam != nil {
		adapter := c.goName + "__fn"
		var ps, types, names []string
		if sam.thread() {
			ps = append(ps, "th *java.Thread")
			types = append(types, "*java.Thread")
			names = append(names, "th")
		}
		for i, p := range sam.params {
			n := "a" + strconv.Itoa(i)
			ps = append(ps, n+" "+tr.goType(p))
			types = append(types, tr.goType(p))
			names = append(names, n)
		}
		fnType := "func(" + strings.Join(types, ", ") + ")" + tr.resultGo(sam)
		ret := ""
		if sam.result.k != 'V' {
			ret = "return "
		}
		// The func field's name has a shape no Java member's Go name
		// takes (memberIdent).
		b.WriteString("type " + adapter + " struct {\njava.Object\n__f " + fnType + "\n}\n\n")
		b.WriteString("func New_" + adapter + "(f " + fnType + ") " + c.goName + " {\no := &" + adapter + "{__f: f}\no.SetSelf(o)\nreturn o\n}\n\n")
		b.WriteString("func (this *" + adapter + ") " + sam.goName + "(" + strings.Join(ps, ", ") + ")" + tr.resultGo(sam) + " {\n" + ret + "this.__f(" + strings.Join(names, ", ") + ")\n}\n\n")
		if sam.slot.advised {
			b.WriteString("func (this *" + adapter + ") " + sam.goName + "__proxy(" + strings.Join(ps, ", ") + ")" + tr.resultGo(sam) + " {\n" + ret + "this.__f(" + strings.Join(names, ", ") + ")\n}\n\n")
		}
		// Every other method of the interface is a default.
		seen := map[string]bool{sam.name + sam.desc: true}
		for _, ic := range append([]*classInfo{c}, tr.superInterfaces(c)...) {
			for _, m := range ic.methods {
				id := m.name + m.desc
				if m.static || m.private || m.slot == nil || seen[id] {
					continue
				}
				seen[id] = true
				d := tr.ifaceMethod(c, id)
				if d == nil || !d.isDefault {
					continue
				}
				var dps, dnames []string
				if d.thread() {
					dps = append(dps, "th *java.Thread")
					dnames = append(dnames, "th")
				}
				for i, p := range d.params {
					n := "a" + strconv.Itoa(i)
					dps = append(dps, n+" "+tr.goType(p))
					dnames = append(dnames, n)
				}
				dret := ""
				if d.result.k != 'V' {
					dret = "return "
				}
				args := append([]string{"this"}, dnames...)
				b.WriteString("func (this *" + adapter + ") " + d.goName + "(" + strings.Join(dps, ", ") + ")" + tr.resultGo(d) + " {\n" + dret + d.class.goName + "_" + d.goName + "__default(" + strings.Join(args, ", ") + ")\n}\n\n")
			}
		}
	}
	return b.String()
}
