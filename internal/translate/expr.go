// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
	"unicode/utf8"
)

// expr translates an expression. It returns Go code and the Java type
// whose Go representation the code has. That type is the erasure
// javac's bytecode would see, which for a generic member differs from
// the node's static type: exprAs applies the cast javac inserts.
func (f *fn) expr(n *frontend.Node) (string, *jtype) {
	if n == nil {
		return "nil", tNull
	}
	switch n.Kind {
	case "INT_LITERAL", "LONG_LITERAL", "CHAR_LITERAL", "FLOAT_LITERAL", "DOUBLE_LITERAL", "BOOLEAN_LITERAL", "STRING_LITERAL":
		v, _ := f.constOf(n)
		return f.constLit(v, n), v.jtype()
	case "NULL_LITERAL":
		return "nil", tNull
	case "PARENTHESIZED":
		code, t := f.expr(n.Child("expression"))
		return "(" + code + ")", t
	}
	// A constant expression is folded here, with Java's arithmetic.
	switch n.Kind {
	case "IDENTIFIER", "MEMBER_SELECT":
		if n.Sym != nil && len(n.Sym.Const) > 0 && (n.Sym.Kind == "FIELD" || isLocalSym(n.Sym)) {
			if isLocalSym(n.Sym) {
				// A constant local is still a variable in Go: keep the
				// name so the declaration is used.
				break
			}
			if v, ok := f.constOf(n); ok {
				return f.constLit(v, n), v.jtype()
			}
			if n.Kind == "MEMBER_SELECT" && n.Sym.Kind == "FIELD" {
				// A constant variable named through an expression
				// (`q().K`): the expression is evaluated and discarded,
				// and reading a constant initialises no class (JLS
				// 12.4.1).
				if v, ok := symConst(n.Sym.Const, parseType(n.Type)); ok {
					qual := n.Child("expression")
					if !n.Sym.Static && !isThisName(qual) && !isSuperName(qual) && !(qual.Kind == "MEMBER_SELECT" && qual.Str("identifier") == "this") {
						// An instance constant: javac null-checks the
						// qualifier with Objects.requireNonNull, whose
						// NullPointerException has no message.
						code, qt := f.exprTyped(qual)
						check := "java.NN(" + code + ", java.NullString)"
						switch f.tr.repOf(qt) {
						case rStr:
							check = "java.NNS(" + code + ", java.NullString)"
						case rArr:
							check = "java.NNA(" + code + ", java.NullString)"
						}
						return "func() " + f.tr.goType(v.jtype()) + " { _ = " + check + "; return " + f.constLit(v, n) + " }()", v.jtype()
					}
					if q, ok := f.staticQualifier(qual); ok {
						return "func() " + f.tr.goType(v.jtype()) + " { _ = " + q + "; return " + f.constLit(v, n) + " }()", v.jtype()
					}
					return f.constLit(v, n), v.jtype()
				}
			}
		}
	default:
		if _, isBin := binaryOps[n.Kind]; isBin || n.Kind == "TYPE_CAST" || n.Kind == "CONDITIONAL_EXPRESSION" ||
			n.Kind == "UNARY_MINUS" || n.Kind == "UNARY_PLUS" || n.Kind == "BITWISE_COMPLEMENT" || n.Kind == "LOGICAL_COMPLEMENT" {
			if v, ok := f.constOf(n); ok && !f.usesLocal(n) {
				return f.constLit(v, n), v.jtype()
			}
		}
	}
	switch n.Kind {
	case "IDENTIFIER":
		return f.identifier(n)
	case "MEMBER_SELECT":
		return f.memberSelect(n)
	case "METHOD_INVOCATION":
		return f.invocation(n)
	case "NEW_CLASS":
		return f.newClass(n)
	case "NEW_ARRAY":
		return f.newArray(n)
	case "ARRAY_ACCESS":
		code := f.arrayElem(n, "load from")
		return "(*" + code + ")", f.nodeType(n)
	case "ASSIGNMENT":
		return f.assignExpr(n), f.nodeType(n.Child("variable"))
	case "CONDITIONAL_EXPRESSION":
		return f.conditional(n)
	case "INSTANCE_OF":
		return f.instanceOf(n), tBool
	case "TYPE_CAST":
		to := f.typ(n.Child("type").Type)
		inner := n.Child("expression")
		code, from := f.expr(inner)
		// An intersection cast ((Runnable & Serializable) lambda) erases
		// to its first member.
		if inner.Kind == "LAMBDA_EXPRESSION" || inner.Kind == "MEMBER_REFERENCE" {
			return code, from
		}
		st := f.nodeType(inner)
		if f.tr.goType(from) != f.tr.goType(st) && f.tr.goType(from) != f.tr.goType(to) {
			code = f.conv(code, from, st, true, inner)
			from = st
		}
		return f.conv(code, from, to, true, inner), to
	case "LAMBDA_EXPRESSION":
		return f.lambda(n)
	case "MEMBER_REFERENCE":
		return f.memberRef(n)
	case "SWITCH_EXPRESSION":
		return f.switchExpr(n)
	case "UNARY_MINUS", "UNARY_PLUS", "BITWISE_COMPLEMENT":
		t := f.nodeType(n)
		x := f.exprAs(n.Child("expression"), t)
		switch n.Kind {
		case "UNARY_MINUS":
			return "(-" + x + ")", t
		case "BITWISE_COMPLEMENT":
			return "(^" + x + ")", t
		}
		return x, t
	case "LOGICAL_COMPLEMENT":
		return "!(" + f.exprAs(n.Child("expression"), tBool) + ")", tBool
	case "PREFIX_INCREMENT", "PREFIX_DECREMENT", "POSTFIX_INCREMENT", "POSTFIX_DECREMENT":
		return f.incDec(n, true), f.nodeType(n.Child("expression"))
	}
	if _, ok := binaryOps[n.Kind]; ok {
		return f.binary(n)
	}
	if strings.HasSuffix(n.Kind, "_ASSIGNMENT") {
		return f.compoundAssign(n, true), f.nodeType(n.Child("variable"))
	}
	f.unsupported(n, "expression", n.Kind)
	return "nil", f.nodeType(n)
}

// usesLocal reports whether a constant expression mentions a local
// variable: folding it away would leave the Go variable unused, which
// the emitted `_ = x` already covers, so folding is still safe; this
// exists so a constant local keeps one textual use.
func (f *fn) usesLocal(n *frontend.Node) bool { return false }

// constLit is the Go literal of a constant the front end gave, refused
// when it may not be the constant javac compiled: the export decodes a
// string with encoding/json, which turns each lone surrogate into U+FFFD
// (round 3, service_literal), so a string constant holding U+FFFD cannot
// be told from one that held a lone surrogate, and the translator refuses
// it rather than guess (D76).
func (f *fn) constLit(v cval, n *frontend.Node) string {
	if v.k == 's' && strings.ContainsRune(v.s, utf8.RuneError) {
		f.unsupported(n, "string-constant", "a string constant holding U+FFFD: the front end gives a lone surrogate (\\uD800 to \\uDFFF) as U+FFFD, so the constant javac compiled cannot be known")
	}
	return v.goLit()
}

// exprAs translates n and converts it to type to (an assignment
// conversion), applying the cast javac inserts for a generic member.
func (f *fn) exprAs(n *frontend.Node, to *jtype) string {
	if n != nil && (n.Kind == "LAMBDA_EXPRESSION" || n.Kind == "MEMBER_REFERENCE") {
		code, from := f.expr(n)
		return f.conv(code, from, to, false, n)
	}
	// A constant is converted as a constant (byte b = 10).
	if v, ok := f.constOf(n); ok && to.isPrim() && v.k != 's' && v.k != 'Z' && to.k != 'Z' && !f.isLocalConst(n) {
		return v.convert(to.k).goLit()
	}
	code, from := f.expr(n)
	return f.adapt(code, from, n, to)
}

func (f *fn) isLocalConst(n *frontend.Node) bool {
	for n != nil && n.Kind == "PARENTHESIZED" {
		n = n.Child("expression")
	}
	return n != nil && n.Kind == "IDENTIFIER" && isLocalSym(n.Sym)
}

// adapt converts code, whose representation type is from and whose
// static Java type is n's, to type to.
func (f *fn) adapt(code string, from *jtype, n *frontend.Node, to *jtype) string {
	tr := f.tr
	if tr.repOf(to) == rVoid {
		return code
	}
	if from.k == 'N' {
		return f.conv(code, from, to, false, n)
	}
	gf, gt := tr.goType(from), tr.goType(to)
	if gf == gt && tr.repOf(from) == tr.repOf(to) {
		if tr.repOf(to) == rAny && !tr.subtype(from, to) {
			// Object, Comparable, CharSequence, Number ... share a Go
			// type, but javac's checkcast to a narrower one can fail.
			return f.conv(code, from, to, true, n)
		}
		return code
	}
	if n != nil && n.Type != "" && tr.repOf(to) == rPrim {
		st := f.nodeType(n)
		if st.k != 'N' && st.k != 'V' && tr.goType(st) != gf {
			// An unboxing context: javac casts to the expression's own
			// static type (Integer), then unboxes.
			code = f.conv(code, from, st, true, n)
			from = st
		}
	}
	// Anywhere else javac coerces to the type the context expects, and
	// only when the erased type of the expression is not already a
	// subtype of it: a checkcast to `to`, never to the static type.
	return f.conv(code, from, to, false, n)
}

// exprTyped translates n to its own static type.
func (f *fn) exprTyped(n *frontend.Node) (string, *jtype) {
	t := f.nodeType(n)
	if t.k == 'N' {
		return f.expr(n)
	}
	return f.exprAs(n, t), t
}

// effectFree reports whether evaluating n has no side effect and
// cannot throw, so its order relative to its siblings cannot be
// observed.
func (f *fn) effectFree(n *frontend.Node) bool {
	if n == nil {
		return true
	}
	switch n.Kind {
	case "INT_LITERAL", "LONG_LITERAL", "CHAR_LITERAL", "FLOAT_LITERAL", "DOUBLE_LITERAL", "BOOLEAN_LITERAL", "STRING_LITERAL", "NULL_LITERAL":
		return true
	case "PARENTHESIZED":
		return f.effectFree(n.Child("expression"))
	case "IDENTIFIER":
		if n.Sym == nil {
			return false
		}
		return isLocalSym(n.Sym) || n.Str("name") == "this" || len(n.Sym.Const) > 0
	case "MEMBER_SELECT":
		return n.Sym != nil && len(n.Sym.Const) > 0 && constQualified(n)
	case "LAMBDA_EXPRESSION":
		return true
	}
	if _, ok := f.constOf(n); ok {
		return true
	}
	return false
}

// stable reports whether n reads nothing a later sibling could change:
// a constant, `this`, or a local that is never reassigned.
func (f *fn) stable(n *frontend.Node) bool {
	if n == nil {
		return true
	}
	switch n.Kind {
	case "PARENTHESIZED":
		return f.stable(n.Child("expression"))
	case "IDENTIFIER":
		if n.Sym == nil {
			return false
		}
		if n.Str("name") == "this" || len(n.Sym.Const) > 0 {
			return true
		}
		if isLocalSym(n.Sym) {
			return !f.mutated[n.Sym.ID]
		}
		return n.Sym.Kind == "FIELD" && n.Sym.Final
	case "METHOD_INVOCATION", "NEW_CLASS", "NEW_ARRAY", "LAMBDA_EXPRESSION", "MEMBER_REFERENCE":
		// A call is ordered by Go itself.
		return true
	}
	if _, ok := f.constOf(n); ok {
		return true
	}
	return false
}

// hasEffects reports whether evaluating n can change state a sibling
// reads: it contains a call, an assignment or an increment.
func hasEffects(n *frontend.Node) bool {
	found := false
	n.Walk(func(x *frontend.Node) bool {
		if found {
			return false
		}
		switch x.Kind {
		case "METHOD_INVOCATION", "NEW_CLASS", "ASSIGNMENT", "PREFIX_INCREMENT", "PREFIX_DECREMENT", "POSTFIX_INCREMENT", "POSTFIX_DECREMENT":
			found = true
		case "LAMBDA_EXPRESSION", "CLASS":
			return false
		default:
			if strings.HasSuffix(x.Kind, "_ASSIGNMENT") {
				found = true
			}
		}
		return !found
	})
	return found
}

// ordered guards an operand against Go's unspecified order of
// evaluation: Go orders the calls in an expression left to right but
// not plain reads, and Java orders everything. An operand that a
// later sibling could change is wrapped in a call.
func (f *fn) ordered(code string, n *frontend.Node, later ...*frontend.Node) string {
	if f.stable(n) {
		return code
	}
	for _, l := range later {
		if l != nil && hasEffects(l) {
			return "java.Ev(" + code + ")"
		}
	}
	return code
}

func (f *fn) identifier(n *frontend.Node) (string, *jtype) {
	s := n.Sym
	name := n.Str("name")
	if s == nil {
		f.unsupported(n, "expression", "unresolved name "+name)
		return "nil", tObject
	}
	switch {
	case isLocalSym(s):
		return f.localRef(n)
	case name == "this":
		if f.static {
			f.unsupported(n, "expression", "`this` in a static context")
		}
		return "this", &jtype{k: 'L', name: f.cls.name}
	case s.Kind == "FIELD" || s.Kind == "ENUM_CONSTANT":
		return f.fieldRef(n, nil)
	}
	f.unsupported(n, "expression", "name "+name+" of kind "+s.Kind+" used as a value")
	return "nil", f.nodeType(n)
}

// localRef is a use of a local variable: the variable itself, or the
// field a local class captured it in.
func (f *fn) localRef(n *frontend.Node) (string, *jtype) {
	s := n.Sym
	if l := f.locals[s.ID]; l != nil {
		return l.goName, l.typ
	}
	// Captured by this class or an enclosing local class.
	path := "this"
	for c := f.cls; c != nil; c = c.outer {
		for _, cp := range c.captures {
			if cp.id == s.ID {
				if f.static {
					break
				}
				return path + "." + cp.goNm, cp.typ
			}
		}
		if !c.hasOuter {
			break
		}
		path += ".outer_"
	}
	f.unsupported(n, "expression", "local variable "+s.Name+" is not in scope here")
	return "nil", f.nodeType(n)
}

// staticRef is the Go expression for a static field, going through
// the accessor that triggers class initialisation when the use is
// outside the class's own code.
func (f *fn) staticRef(fi *fieldInfo) string {
	c := fi.class
	v := c.goName + "_" + fi.goName
	if !c.hasClinit || c == f.cls {
		return v
	}
	return "(*" + v + "_ref())"
}

// fieldRef translates a field use. qual is the qualifying expression
// of a member select, or nil for a simple name.
func (f *fn) fieldRef(n *frontend.Node, qual *frontend.Node) (string, *jtype) {
	tr := f.tr
	s := n.Sym
	// An assignment target is wanted as a Go lvalue; any other use of
	// a volatile field is a read through java.VGet.
	raw := f.rawField
	f.rawField = false
	volatile := func(fi *fieldInfo, code string) string {
		if fi.volatile && !raw {
			return "java.VGet(&" + code + ")"
		}
		return code
	}
	owner := tr.classes[s.Owner]
	if owner == nil {
		return f.modelField(n, qual)
	}
	var fi *fieldInfo
	for _, x := range owner.fields {
		if x.name == s.Name {
			fi = x
		}
	}
	if fi == nil {
		f.unsupported(n, "field", "field "+dotted(s.Owner)+"."+s.Name+" has no declaration in the model")
		return "nil", f.nodeType(n)
	}
	if !tr.converted(owner.name) {
		f.diagAt(n, "outside-closure", "field "+dotted(s.Owner)+"."+s.Name+" belongs to a class that is not being converted")
	}
	if bad := tr.checkType(fi.typ); bad != "" {
		f.diagAt(n, "unmodelled-type", "field "+dotted(s.Owner)+"."+s.Name+" has type "+dotted(bad)+", which has no pack model entry with a Go type")
	}
	if fi.static {
		f.callees[methodKey(owner.name, "<clinit>", "()V")] = true
		ref := f.staticRef(fi)
		if q, ok := f.staticQualifier(qual); ok {
			// JLS 15.11.1: the qualifier is evaluated and discarded
			// before the static field is reached.
			ref = "(*java.After[any](" + q + ", &" + ref + "))"
		}
		return volatile(fi, ref), fi.typ
	}
	var recv string
	switch {
	case qual == nil:
		recv, _ = f.thisFor(s.Owner, n)
	case isSuperName(qual) || isThisName(qual):
		recv = "this"
	case qual.Kind == "MEMBER_SELECT" && qual.Str("identifier") == "this":
		recv, _ = f.thisFor(s.Owner, n)
	default:
		code, from := f.exprTyped(qual)
		ownerT := &jtype{k: 'L', name: s.Owner}
		if tr.repOf(from) != rClass {
			code = f.conv(code, from, ownerT, true, qual)
		}
		recv = f.nonNull(code, ownerT, qual, `Cannot read field "`+s.Name+`"`)
	}
	return volatile(fi, recv+"."+fi.goName), fi.typ
}

// staticQualifier is the Go code that evaluates the expression a static
// member is named through (`q().x`, `a[i].f()`, `(p).CONST`): JLS
// 15.11.1 and 15.12.4.1 evaluate it, with its side effects and
// exceptions, and discard its value, which is not null-checked. ok is
// false when there is nothing to evaluate: no qualifier, a type name,
// `this`, `super`, `Outer.this`, a local variable or a literal.
func (f *fn) staticQualifier(qual *frontend.Node) (string, bool) {
	if qual == nil || isTypeSym(qual.Sym) || isThisName(qual) || isSuperName(qual) {
		return "", false
	}
	if qual.Kind == "MEMBER_SELECT" && (qual.Str("identifier") == "this" || qual.Str("identifier") == "super") {
		return "", false
	}
	if f.effectFree(qual) {
		return "", false
	}
	code, _ := f.exprTyped(qual)
	if code == "nil" {
		return "", false
	}
	return code, true
}

func isSuperName(n *frontend.Node) bool {
	return n != nil && n.Kind == "IDENTIFIER" && n.Str("name") == "super"
}

func isThisName(n *frontend.Node) bool {
	return n != nil && n.Kind == "IDENTIFIER" && n.Str("name") == "this"
}

func isTypeSym(s *frontend.Symbol) bool {
	if s == nil {
		return false
	}
	switch s.Kind {
	case "CLASS", "INTERFACE", "ENUM", "RECORD", "ANNOTATION_TYPE", "TYPE_PARAMETER", "PACKAGE":
		return true
	}
	return false
}

func (f *fn) memberSelect(n *frontend.Node) (string, *jtype) {
	qual := n.Child("expression")
	id := n.Str("identifier")
	s := n.Sym
	switch {
	case id == "class":
		return f.classLiteral(f.typ(qual.Type), n), tClass
	case id == "this":
		// Outer.this
		t := f.nodeType(n)
		path, c := f.thisFor(t.name, n)
		if c == nil {
			return "this", t
		}
		return path, &jtype{k: 'L', name: c.name}
	case id == "length" && qual != nil && parseType(qual.Type).k == '[':
		code, t := f.exprTyped(qual)
		return "int32(len(" + f.nonNull(code, t, qual, "Cannot read the array length") + "))", tInt
	case s != nil && (s.Kind == "FIELD" || s.Kind == "ENUM_CONSTANT"):
		return f.fieldRef(n, qual)
	}
	f.unsupported(n, "expression", "member select "+id)
	return "nil", f.nodeType(n)
}

// classLiteral is `T.class`.
func (f *fn) classLiteral(t *jtype, n *frontend.Node) string {
	switch t.k {
	case 'L':
		if c := f.tr.classes[t.name]; c != nil {
			if !f.tr.converted(c.name) {
				f.diagAt(n, "outside-closure", "class literal of "+dotted(t.name)+", which is not being converted")
			}
			return c.goName + "_class"
		}
		return "java.JDKClass(" + lit(dotted(t.name)) + ")"
	case '[':
		return "java.JDKClass(" + lit(arrayClassName(t)) + ")"
	}
	return "java.JDKClass(" + lit(primJava[t.k]) + ")"
}

// nonNull wraps a dereferenced value in the null check that raises
// the JVM's NullPointerException. action is the start of the message
// ("Cannot invoke ..."); the cause is computed from the expression.
func (f *fn) nonNull(code string, t *jtype, n *frontend.Node, action string) string {
	if f.neverNull(n) {
		return code
	}
	msg := action
	if cause := f.nullCause(n); cause != "" {
		msg += " because " + cause + " is null"
	}
	switch f.tr.repOf(t) {
	case rStr:
		return "java.NNS(" + code + ", " + lit(msg) + ")"
	case rArr:
		return "java.NNA(" + code + ", " + lit(msg) + ")"
	case rFunc:
		return "java.NNF(" + code + ", " + lit(msg) + ")"
	case rPrim, rValue, rVoid:
		return code
	}
	return "java.NN(" + code + ", " + lit(msg) + ")"
}

// neverNull reports whether an expression cannot be null.
func (f *fn) neverNull(n *frontend.Node) bool {
	for n != nil && n.Kind == "PARENTHESIZED" {
		n = n.Child("expression")
	}
	if n == nil {
		return true
	}
	switch n.Kind {
	case "NEW_CLASS", "NEW_ARRAY", "STRING_LITERAL", "LAMBDA_EXPRESSION", "MEMBER_REFERENCE":
		return true
	case "IDENTIFIER":
		if n.Sym != nil && n.Sym.Kind == "EXCEPTION_PARAMETER" && !f.mutated[n.Sym.ID] {
			return true
		}
		return n.Str("name") == "this" || n.Str("name") == "super"
	case "PLUS":
		return parseType(n.Type).isString()
	}
	if v, ok := f.constOf(n); ok && v.k == 's' {
		return true
	}
	return false
}

func (f *fn) conditional(n *frontend.Node) (string, *jtype) {
	t := f.nodeType(n)
	if t.k == 'N' {
		return "nil", tNull
	}
	cond := f.exprAs(n.Child("condition"), tBool)
	a := f.exprAs(n.Child("trueExpression"), t)
	b := f.exprAs(n.Child("falseExpression"), t)
	g := f.goT(t, n)
	return "func() " + g + " { if " + cond + " { return " + a + " }; return " + b + " }()", t
}

func (f *fn) instanceOf(n *frontend.Node) string {
	tr := f.tr
	e := n.Child("expression")
	pat := n.Child("pattern")
	var to *jtype
	var bind *frontend.Node
	switch {
	case pat != nil && pat.Kind == "BINDING_PATTERN":
		bind = pat.Child("variable")
		to = f.typ(bind.Type)
	case pat != nil && pat.Kind == "DECONSTRUCTION_PATTERN":
		code, from := f.rawOperand(e)
		v := f.toAny(code, from)
		if tr.repOf(from) == rIface || tr.repOf(from) == rNamed {
			v = "any(" + code + ")"
		}
		x := f.temp("v")
		return "func() bool { " + x + " := " + v + "; return " + f.patternTest(pat, x) + " }()"
	case pat != nil:
		f.unsupported(n, "pattern", pat.Kind+" in instanceof")
		return "false"
	default:
		to = f.typ(n.Child("type").Type)
	}
	code, from := f.rawOperand(e)
	v := f.toAny(code, from)
	if tr.repOf(from) == rIface || tr.repOf(from) == rNamed {
		v = "any(" + code + ")"
	}
	assert, pred := f.instanceTest(to)
	var test func(x string) string
	switch {
	case pred != "":
		test = func(x string) string { return pred + "(" + x + ")" }
	case assert == "any":
		test = func(x string) string { return x + " != nil" }
	case assert != "":
		test = func(x string) string { return "java.Is[" + assert + "](" + x + ")" }
	default:
		f.unsupported(n, "instanceof", "a test for "+to.String())
		return "false"
	}
	if bind == nil {
		return test(v)
	}
	l := f.locals[bind.Sym.ID]
	if l == nil {
		f.errf(n, "binding variable %s was not hoisted", bind.Sym.Name)
		return "false"
	}
	x := f.temp("v")
	return "func() bool { " + x + " := " + v + "; if " + test(x) + " { " + l.goName + " = " + f.castFromAny(x, to, n) + "; return true }; return false }()"
}

// binary translates a binary operator.
func (f *fn) binary(n *frontend.Node) (string, *jtype) {
	op := binaryOps[n.Kind]
	l, r := n.Child("leftOperand"), n.Child("rightOperand")
	t := f.nodeType(n)
	lt, rt := f.nodeType(l), f.nodeType(r)
	switch op {
	case "&&", "||":
		return "(" + f.exprAs(l, tBool) + " " + op + " " + f.exprAs(r, tBool) + ")", tBool
	case "+":
		if t.isString() {
			return f.concat(n), tString
		}
	case "==", "!=":
		return f.equality(n, op == "!="), tBool
	case "<", ">", "<=", ">=":
		p := prim(binaryPromote(primOf(lt), primOf(rt)))
		a := f.ordered(f.exprAs(l, p), l, r)
		return "(" + a + " " + op + " " + f.exprAs(r, p) + ")", tBool
	case "<<", ">>", ">>>":
		a := f.ordered(f.exprAs(l, t), l, r)
		cnt := f.exprAs(r, prim(unaryPromote(primOf(rt))))
		mask := "31"
		if t.k == 'J' {
			mask = "63"
		}
		sh := "(uint32(" + cnt + ") & " + mask + ")"
		if v, ok := f.constOf(r); ok && v.isInt() {
			sh = strconv.FormatInt(v.i&int64(map[bool]int{true: 63, false: 31}[t.k == 'J']), 10)
		}
		switch op {
		case "<<":
			return "(" + a + " << " + sh + ")", t
		case ">>":
			return "(" + a + " >> " + sh + ")", t
		}
		// A constant left operand is written as its unsigned bit
		// pattern: Go rejects the conversion of a negative constant.
		if v, ok := f.constOf(l); ok && v.isInt() {
			if t.k == 'J' {
				return "int64(uint64(" + strconv.FormatUint(uint64(v.convert('J').i), 10) + ") >> " + sh + ")", t
			}
			return "int32(uint32(" + strconv.FormatUint(uint64(uint32(v.convert('I').i)), 10) + ") >> " + sh + ")", t
		}
		if t.k == 'J' {
			return "int64(uint64(" + a + ") >> " + sh + ")", t
		}
		return "int32(uint32(" + a + ") >> " + sh + ")", t
	case "&", "|", "^":
		if t.k == 'Z' {
			a, b := f.ordered(f.exprAs(l, tBool), l, r), f.exprAs(r, tBool)
			switch op {
			case "&":
				return "java.And(" + a + ", " + b + ")", tBool
			case "|":
				return "java.Or(" + a + ", " + b + ")", tBool
			}
			return "(" + a + " != " + b + ")", tBool
		}
	}
	// Arithmetic and bitwise on numbers, at the promoted type.
	if !t.isPrim() {
		f.unsupported(n, "expression", "operator "+op+" on "+t.String())
		return "nil", t
	}
	a := f.ordered(f.exprAs(l, t), l, r)
	b := f.exprAs(r, t)
	switch op {
	case "/", "%":
		if v, ok := f.constOf(r); ok && ((v.isInt() && v.i == 0) || (isFloatKind(v.k) && v.d == 0)) {
			// Go rejects a constant zero divisor at compile time.
			b = "java.Ev(" + b + ")"
		}
		if isFloatKind(t.k) && op == "%" {
			if t.k == 'F' {
				return "java.FloatRem(" + a + ", " + b + ")", t
			}
			return "java.DoubleRem(" + a + ", " + b + ")", t
		}
	case "*":
		if isFloatKind(t.k) {
			// The explicit conversion stops Go fusing a*b+c into one
			// operation, which rounds differently from Java.
			return primGo[t.k] + "(" + a + " * " + b + ")", t
		}
	}
	return "(" + a + " " + op + " " + b + ")", t
}

// concat translates string concatenation: the whole left-associated
// chain becomes one call.
func (f *fn) concat(n *frontend.Node) string {
	var operands []*frontend.Node
	var collect func(x *frontend.Node)
	collect = func(x *frontend.Node) {
		if x.Kind == "PLUS" && parseType(x.Type).isString() {
			if _, ok := f.constOf(x); !ok {
				collect(x.Child("leftOperand"))
				operands = append(operands, x.Child("rightOperand"))
				return
			}
		}
		operands = append(operands, x)
	}
	collect(n)
	parts := make([]string, len(operands))
	for i, o := range operands {
		parts[i] = f.ordered(f.stringOf(o), o, operands[i+1:]...)
	}
	return "java.Concat(" + strings.Join(parts, ", ") + ")"
}

// stringOf is the string conversion of a concatenation operand.
func (f *fn) stringOf(n *frontend.Node) string {
	if v, ok := f.constOf(n); ok && !f.isLocalConst(n) {
		return lit(v.text())
	}
	// javac coerces a String operand to String and a primitive to
	// itself; any other reference is an Object to the concatenation, so
	// there is no checkcast to its static type.
	if st := f.nodeType(n); st.k == 'L' && !st.isString() {
		code, from := f.rawOperand(n)
		return f.strConv(code, from)
	}
	code, t := f.exprTyped(n)
	return f.strConv(code, t)
}

func (f *fn) strConv(code string, t *jtype) string {
	switch f.tr.repOf(t) {
	case rStr:
		return code
	case rNull:
		return `"null"`
	case rPrim:
		switch t.k {
		case 'Z':
			return "java.BooleanToString(" + code + ")"
		case 'C':
			return "java.CharToString(" + code + ")"
		case 'J':
			return "java.LongToString(" + code + ")"
		case 'F':
			return "java.FloatToString(" + code + ")"
		case 'D':
			return "java.DoubleToString(" + code + ")"
		case 'I':
			return "java.IntToString(" + code + ")"
		}
		return "java.IntToString(int32(" + code + "))"
	}
	return "java.Str(" + f.toAny(code, t) + ")"
}

// equality translates == and !=.
func (f *fn) equality(n *frontend.Node, negate bool) string {
	tr := f.tr
	l, r := n.Child("leftOperand"), n.Child("rightOperand")
	lt, rt := f.nodeType(l), f.nodeType(r)
	op := "=="
	if negate {
		op = "!="
	}
	not := func(s string) string {
		if negate {
			return "!" + s
		}
		return s
	}
	// Numeric and boolean comparison, with unboxing when one side is
	// primitive.
	if lt.isPrim() || rt.isPrim() {
		if lt.k == 'Z' || rt.k == 'Z' {
			return "(" + f.ordered(f.exprAs(l, tBool), l, r) + " " + op + " " + f.exprAs(r, tBool) + ")"
		}
		p := prim(binaryPromote(primOf(lt), primOf(rt)))
		return "(" + f.ordered(f.exprAs(l, p), l, r) + " " + op + " " + f.exprAs(r, p) + ")"
	}
	// Null tests.
	nullTest := func(x *frontend.Node, t *jtype) string {
		// The operand of == is an Object: javac inserts no checkcast.
		code, from := f.rawOperand(x)
		if tr.repOf(from) == rStr {
			return "(" + code + " " + op + " java.NullString)"
		}
		return "(" + code + " " + op + " nil)"
	}
	if rt.k == 'N' && lt.k == 'N' {
		return strconv.FormatBool(!negate)
	}
	if rt.k == 'N' {
		return nullTest(l, lt)
	}
	if lt.k == 'N' {
		return nullTest(r, rt)
	}
	var a, b string
	var at, bt *jtype
	if lt.isString() && rt.isString() {
		a, at = f.exprTyped(l)
		b, bt = f.exprTyped(r)
	} else {
		// Operands of == are Objects to javac: no checkcast.
		a, at = f.rawOperand(l)
		b, bt = f.rawOperand(r)
	}
	a = f.ordered(a, l, r)
	ra, rb := tr.repOf(at), tr.repOf(bt)
	switch {
	case ra == rStr && rb == rStr:
		// 🎯T47: convert only where the JVM's identity answer is fixed
		// by the program. Compile-time constants are interned globally
		// (JVMS 5.1; measured: the same literal in two classes is one
		// reference), so identity and value agree. A computed String
		// against a constant or another computed one is refused: Go
		// strings have no identity.
		if !f.stringIdentityAgrees(l, r) {
			f.unsupported(n, "string-identity", "== on two String values compares references, which Go strings do not have")
		}
		return "(" + a + " " + op + " " + b + ")"
	case f.mayHoldString(l, lt) && f.mayHoldString(r, rt):
		// D3: a String can arrive through Object, CharSequence,
		// Comparable, Serializable, a type variable or a ternary of
		// them, and a Go string has no identity.
		f.unsupported(n, "string-identity", "== on "+dotted(lt.name)+" and "+dotted(rt.name)+" values compares references, and either may be a String at run time, which Go strings do not have")
		return not("java.Same(" + f.toAnyValue(a, at) + ", " + f.toAnyValue(b, bt) + ")")
	case ra == rBox && rb == rBox, ra == rPtr && rb == rPtr:
		if tr.goType(at) == tr.goType(bt) {
			return "(" + a + " " + op + " " + b + ")"
		}
	case ra == rClass && rb == rClass:
		if at.name == bt.name {
			return "(" + a + " " + op + " " + b + ")"
		}
	}
	return not("java.Same(" + f.toAnyValue(a, at) + ", " + f.toAnyValue(b, bt) + ")")
}

// stringIdentityAgrees reports whether == on two String operands has
// the JVM's answer fixed by the program: both compile-time constants
// (interned, including across classes) or, handled before this, one
// operand null.
func (f *fn) stringIdentityAgrees(l, r *frontend.Node) bool {
	_, c1 := f.constOf(l)
	_, c2 := f.constOf(r)
	return c1 && c2
}

// stringTypes are the reference types a String value can have at run
// time: its own and the supertypes JDK 21's String declares.
var stringTypes = map[string]bool{
	"java/lang/String":                true,
	"java/lang/Object":                true,
	"java/lang/CharSequence":          true,
	"java/lang/Comparable":            true,
	"java/io/Serializable":            true,
	"java/lang/constant/Constable":    true,
	"java/lang/constant/ConstantDesc": true,
}

// mayHoldString reports whether the value of operand n, whose erased
// static type is t, can be a String at run time. A type variable has
// been erased to its bound by now, so `T` is Object and `T extends Foo`
// is Foo. Parentheses, casts and the branches of a conditional are
// looked through: `(Object) 5` is a box whatever the cast says.
func (f *fn) mayHoldString(n *frontend.Node, t *jtype) bool {
	if t.k != 'L' || !stringTypes[t.name] {
		return false
	}
	switch n.Kind {
	case "IDENTIFIER":
		// A local that is assigned once, where it is declared, holds what
		// its initialiser can: `Object o = Integer.valueOf(1)` never
		// holds a String.
		if n.Sym != nil && isLocalSym(n.Sym) && !f.mutated[n.Sym.ID] {
			if init := f.tr.localInit[n.Sym.ID]; init != nil {
				return f.mayHoldString(init, f.nodeType(init))
			}
		}
	case "PARENTHESIZED":
		return f.mayHoldString(n.Child("expression"), t)
	case "TYPE_CAST":
		inner := n.Child("expression")
		return f.mayHoldString(inner, f.nodeType(inner))
	case "CONDITIONAL_EXPRESSION":
		a, b := n.Child("trueExpression"), n.Child("falseExpression")
		if a != nil && b != nil {
			return f.mayHoldString(a, f.nodeType(a)) || f.mayHoldString(b, f.nodeType(b))
		}
	}
	return true
}

// rawOperand translates n for a context where javac does not coerce
// it (an operand of ==, the operand of instanceof): in its own
// representation, with no checkcast to its static type. The type
// returned is the representation's.
func (f *fn) rawOperand(n *frontend.Node) (string, *jtype) {
	code, from := f.expr(n)
	st := f.nodeType(n)
	if st.k == 'N' || (f.tr.goType(from) == f.tr.goType(st) && f.tr.repOf(from) != rAny) {
		return f.exprTyped(n)
	}
	return code, from
}

// toAnyValue is toAny, with an interface value passed through.
func (f *fn) toAnyValue(code string, t *jtype) string { return f.toAny(code, t) }

// lvalue describes an assignable expression.
type lvalue struct {
	typ *jtype
	// simple is set when the Go expression can be written twice
	// without evaluating anything twice (a local, this.f, a static).
	simple bool
	code   string
	// For a field of an expression or an array element: parts
	// evaluated once, and how to build the Go lvalue from them.
	parts []lvPart
	build func(names []string) string
	// vol marks a volatile field: loads and stores go through
	// java.VGet and java.VSet.
	vol bool
	// late marks a static field whose class the store initialises
	// (putstatic, JLS 12.4.1): the right-hand side is evaluated first.
	late bool
}

// initsAtUse reports whether using the static field s from this code
// triggers its class's initialisation (staticRef's accessor).
func (f *fn) initsAtUse(s *frontend.Symbol) bool {
	if s == nil || !s.Static {
		return false
	}
	c := f.tr.classes[s.Owner]
	return c != nil && c.hasClinit && c != f.cls
}

// load reads the Go lvalue target of lv.
func (lv lvalue) load(target string) string {
	if lv.vol {
		return "java.VGet(&" + target + ")"
	}
	return target
}

// store writes value to the Go lvalue target of lv.
func (lv lvalue) store(target, value string) string {
	if lv.vol {
		return "java.VSet(&" + target + ", " + value + ")"
	}
	return target + " = " + value
}

// rawFieldRef is fieldRef for an assignment target.
func (f *fn) rawFieldRef(n, qual *frontend.Node) (string, *jtype, bool) {
	f.rawField = true
	code, t := f.fieldRef(n, qual)
	f.rawField = false
	vol := false
	if s := n.Sym; s != nil {
		if owner := f.tr.classes[s.Owner]; owner != nil {
			for _, x := range owner.fields {
				if x.name == s.Name && x.volatile {
					vol = true
				}
			}
		}
	}
	return code, t, vol
}

type lvPart struct {
	code string
	node *frontend.Node
}

// lvalueOf analyses the target of an assignment. action is the
// NullPointerException message for a null target ("Cannot assign
// field ...", "Cannot store to int array").
func (f *fn) lvalueOf(n *frontend.Node, store bool) lvalue {
	tr := f.tr
	for n.Kind == "PARENTHESIZED" {
		n = n.Child("expression")
	}
	switch n.Kind {
	case "IDENTIFIER":
		if isLocalSym(n.Sym) {
			code, t := f.localRef(n)
			return lvalue{typ: t, simple: true, code: code}
		}
		code, t, vol := f.rawFieldRef(n, nil)
		return lvalue{typ: t, simple: true, code: code, vol: vol, late: f.initsAtUse(n.Sym)}
	case "MEMBER_SELECT":
		s := n.Sym
		qual := n.Child("expression")
		if s == nil || (s.Kind != "FIELD" && s.Kind != "ENUM_CONSTANT") {
			break
		}
		owner := tr.classes[s.Owner]
		if owner == nil {
			f.unsupported(n, "assignment", "assignment to field "+dotted(s.Owner)+"."+s.Name+" of a modelled type")
			return lvalue{typ: f.nodeType(n), simple: true, code: "_"}
		}
		if s.Static {
			// The qualifier of a static field is evaluated once, before
			// anything else in the assignment (JLS 15.26.1), and its value
			// discarded; rawFieldRef is asked for the plain field.
			q, ok := f.staticQualifier(qual)
			code, t, vol := f.rawFieldRef(n, nil)
			if !ok {
				return lvalue{typ: t, simple: true, code: code, vol: vol, late: f.initsAtUse(s)}
			}
			return lvalue{typ: t, vol: vol, parts: []lvPart{{q, qual}}, build: func(names []string) string {
				return "(*java.After[any](" + names[0] + ", &" + code + "))"
			}}
		}
		if isThisName(qual) || isSuperName(qual) || (qual.Kind == "MEMBER_SELECT" && qual.Str("identifier") == "this") {
			code, t, vol := f.rawFieldRef(n, qual)
			return lvalue{typ: t, simple: true, code: code, vol: vol}
		}
		var fi *fieldInfo
		for _, x := range owner.fields {
			if x.name == s.Name {
				fi = x
			}
		}
		if fi == nil {
			break
		}
		if !tr.converted(owner.name) {
			f.diagAt(n, "outside-closure", "field "+dotted(s.Owner)+"."+s.Name+" belongs to a class that is not being converted")
		}
		code, from := f.exprTyped(qual)
		ownerT := &jtype{k: 'L', name: s.Owner}
		if tr.repOf(from) != rClass {
			code = f.conv(code, from, ownerT, true, qual)
		}
		action := `Cannot read field "` + s.Name + `"`
		if store {
			action = `Cannot assign field "` + s.Name + `"`
		}
		msg := action
		if cause := f.nullCause(qual); cause != "" {
			msg += " because " + cause + " is null"
		}
		never := f.neverNull(qual)
		return lvalue{typ: fi.typ, vol: fi.volatile, parts: []lvPart{{code, qual}}, build: func(names []string) string {
			if never {
				return names[0] + "." + fi.goName
			}
			return "java.NN(" + names[0] + ", " + lit(msg) + ")." + fi.goName
		}}
	case "ARRAY_ACCESS":
		arr, idx := n.Child("expression"), n.Child("index")
		acode, at := f.exprTyped(arr)
		icode := f.exprAs(idx, tInt)
		action := "Cannot load from " + arrayKind(at.elem) + " array"
		if store {
			action = "Cannot store to " + arrayKind(at.elem) + " array"
		}
		msg := action
		if cause := f.nullCause(arr); cause != "" {
			msg += " because " + cause + " is null"
		}
		elem := at.elem
		if elem == nil {
			elem = tObject
		}
		return lvalue{typ: elem, parts: []lvPart{{acode, arr}, {icode, idx}}, build: func(names []string) string {
			return "(*java.Idx(java.NNA(" + names[0] + ", " + lit(msg) + "), " + names[1] + "))"
		}}
	}
	f.unsupported(n, "assignment", "assignment to "+n.Kind)
	return lvalue{typ: f.nodeType(n), simple: true, code: "_"}
}

// arrayKind is the element kind the JVM names in an array
// NullPointerException message.
func arrayKind(elem *jtype) string {
	if elem == nil {
		return "object"
	}
	switch elem.k {
	case 'Z', 'B':
		return "byte/boolean"
	case 'C':
		return "char"
	case 'S':
		return "short"
	case 'I':
		return "int"
	case 'J':
		return "long"
	case 'F':
		return "float"
	case 'D':
		return "double"
	}
	return "object"
}

// arrayElem is the address of an array element for a read.
func (f *fn) arrayElem(n *frontend.Node, verb string) string {
	arr, idx := n.Child("expression"), n.Child("index")
	acode, at := f.exprTyped(arr)
	icode := f.exprAs(idx, tInt)
	acode = f.ordered(acode, arr, idx)
	if !f.neverNull(arr) {
		// The index is evaluated before the null check (JLS 15.10.4).
		msg := "Cannot " + verb + " " + arrayKind(at.elem) + " array"
		if cause := f.nullCause(arr); cause != "" {
			msg += " because " + cause + " is null"
		}
		return "java.IdxNN(" + acode + ", " + icode + ", " + lit(msg) + ")"
	}
	return "java.Idx(" + acode + ", " + icode + ")"
}

// bind evaluates an lvalue's parts once into temporaries and returns
// the statements and the Go lvalue.
func (f *fn) bind(lv lvalue) (pre string, target string) {
	if lv.simple {
		return "", lv.code
	}
	names := make([]string, len(lv.parts))
	for i, p := range lv.parts {
		names[i] = f.temp("p")
		pre += names[i] + " := " + p.code + "; "
	}
	return pre, lv.build(names)
}

// direct builds the Go lvalue with its parts inline (each evaluated
// once, because the lvalue is written once).
func (lv lvalue) direct() string {
	if lv.simple {
		return lv.code
	}
	names := make([]string, len(lv.parts))
	for i, p := range lv.parts {
		names[i] = p.code
	}
	return lv.build(names)
}

// assignStmt is an assignment used as a statement.
func (f *fn) assignStmt(n *frontend.Node) string {
	v, e := n.Child("variable"), n.Child("expression")
	lv := f.lvalueOf(v, true)
	rhs := f.exprAs(e, lv.typ)
	if (lv.simple && !lv.late) || f.effectFree(e) {
		return lv.store(lv.direct(), rhs)
	}
	// The target's parts are evaluated before the right-hand side, and
	// the null and bounds checks happen after it.
	pre, target := f.bind(lv)
	x := f.temp("v")
	return "{ " + pre + x + " := " + rhs + "; " + lv.store(target, x) + " }"
}

// assignExpr is an assignment whose value is used.
func (f *fn) assignExpr(n *frontend.Node) string {
	v, e := n.Child("variable"), n.Child("expression")
	lv := f.lvalueOf(v, true)
	rhs := f.exprAs(e, lv.typ)
	g := f.goT(lv.typ, n)
	pre, target := f.bind(lv)
	x := f.temp("v")
	return "func() " + g + " { " + pre + x + " := " + rhs + "; " + lv.store(target, x) + "; return " + x + " }()"
}

var compoundOps = map[string]string{
	"PLUS_ASSIGNMENT": "PLUS", "MINUS_ASSIGNMENT": "MINUS", "MULTIPLY_ASSIGNMENT": "MULTIPLY",
	"DIVIDE_ASSIGNMENT": "DIVIDE", "REMAINDER_ASSIGNMENT": "REMAINDER",
	"LEFT_SHIFT_ASSIGNMENT": "LEFT_SHIFT", "RIGHT_SHIFT_ASSIGNMENT": "RIGHT_SHIFT",
	"UNSIGNED_RIGHT_SHIFT_ASSIGNMENT": "UNSIGNED_RIGHT_SHIFT",
	"AND_ASSIGNMENT":                  "AND", "XOR_ASSIGNMENT": "XOR", "OR_ASSIGNMENT": "OR",
}

// applyOp computes `cur op rhs` for a compound assignment and
// converts the result back to the target's type, as Java's implicit
// cast does.
func (f *fn) applyOp(n *frontend.Node, kind string, cur string, lt *jtype, e *frontend.Node) string {
	op := binaryOps[kind]
	rt := f.nodeType(e)
	if lt.isString() && op == "+" {
		return "java.Concat(" + cur + ", " + f.stringOf(e) + ")"
	}
	lp, rp := primOf(lt), primOf(rt)
	if lp == 0 || rp == 0 {
		f.unsupported(n, "assignment", "compound assignment on "+lt.String())
		return cur
	}
	curPrim := f.conv(cur, lt, prim(lp), false, n)
	var res string
	var resT byte
	switch op {
	case "<<", ">>", ">>>":
		resT = unaryPromote(lp)
		a := primConv(curPrim, lp, resT)
		cnt := f.exprAs(e, prim(unaryPromote(rp)))
		mask := "31"
		if resT == 'J' {
			mask = "63"
		}
		sh := "(uint32(" + cnt + ") & " + mask + ")"
		if v, ok := f.constOf(e); ok && v.isInt() {
			m := int64(31)
			if resT == 'J' {
				m = 63
			}
			sh = strconv.FormatInt(v.i&m, 10)
		}
		switch op {
		case "<<":
			res = "(" + a + " << " + sh + ")"
		case ">>":
			res = "(" + a + " >> " + sh + ")"
		default:
			if resT == 'J' {
				res = "int64(uint64(" + a + ") >> " + sh + ")"
			} else {
				res = "int32(uint32(" + a + ") >> " + sh + ")"
			}
		}
	default:
		if lp == 'Z' {
			b := f.exprAs(e, tBool)
			resT = 'Z'
			switch op {
			case "&":
				res = "java.And(" + curPrim + ", " + b + ")"
			case "|":
				res = "java.Or(" + curPrim + ", " + b + ")"
			default:
				res = "(" + curPrim + " != " + b + ")"
			}
			break
		}
		resT = binaryPromote(lp, rp)
		a := primConv(curPrim, lp, resT)
		b := f.exprAs(e, prim(resT))
		switch {
		case (op == "/" || op == "%"):
			if v, ok := f.constOf(e); ok && ((v.isInt() && v.i == 0) || (isFloatKind(v.k) && v.d == 0)) {
				b = "java.Ev(" + b + ")"
			}
			if isFloatKind(resT) && op == "%" {
				if resT == 'F' {
					res = "java.FloatRem(" + a + ", " + b + ")"
				} else {
					res = "java.DoubleRem(" + a + ", " + b + ")"
				}
			} else {
				res = "(" + a + " " + op + " " + b + ")"
			}
		case op == "*" && isFloatKind(resT):
			res = primGo[resT] + "(" + a + " * " + b + ")"
		default:
			res = "(" + a + " " + op + " " + b + ")"
		}
	}
	return f.conv(primConv(res, resT, lp), prim(lp), lt, false, n)
}

// compoundAssign translates `a op= b`. Java reads the target's old
// value before it evaluates the right-hand side.
func (f *fn) compoundAssign(n *frontend.Node, value bool) string {
	kind := compoundOps[n.Kind]
	v, e := n.Child("variable"), n.Child("expression")
	lv := f.lvalueOf(v, false)
	g := f.goT(lv.typ, n)
	if lv.simple && f.effectFree(e) && !value && !lv.vol {
		return lv.code + " = " + f.applyOp(n, kind, lv.code, lv.typ, e)
	}
	pre, target := f.bind(lv)
	old, res := f.temp("o"), f.temp("v")
	body := pre + old + " := " + lv.load(target) + "; " + res + " := " + f.applyOp(n, kind, old, lv.typ, e) + "; " + lv.store(target, res)
	if !value {
		return "{ " + body + " }"
	}
	return "func() " + g + " { " + body + "; return " + res + " }()"
}

// incDec translates ++ and --. value says whether the result is used.
func (f *fn) incDec(n *frontend.Node, value bool) string {
	e := n.Child("expression")
	lv := f.lvalueOf(e, false)
	prefix := strings.HasPrefix(n.Kind, "PREFIX")
	op := "+"
	if strings.HasSuffix(n.Kind, "DECREMENT") {
		op = "-"
	}
	p := primOf(lv.typ)
	if p == 0 || p == 'Z' {
		f.unsupported(n, "expression", "++/-- on "+lv.typ.String())
		return "nil"
	}
	if lv.typ.isPrim() && !value && !lv.vol {
		return lv.direct() + op + op
	}
	step := func(cur string) string {
		// byte/short/char wrap; Go's fixed-width arithmetic wraps too.
		one := primGo[p] + "(1)"
		return f.conv("("+f.conv(cur, lv.typ, prim(p), false, n)+" "+op+" "+one+")", prim(p), lv.typ, false, n)
	}
	pre, target := f.bind(lv)
	old, res := f.temp("o"), f.temp("v")
	body := pre + old + " := " + lv.load(target) + "; " + res + " := " + step(old) + "; " + lv.store(target, res)
	if !value {
		return "{ " + body + " }"
	}
	g := f.goT(lv.typ, n)
	if prefix {
		return "func() " + g + " { " + body + "; return " + res + " }()"
	}
	return "func() " + g + " { " + body + "; return " + old + " }()"
}

// newArray translates an array creation.
func (f *fn) newArray(n *frontend.Node) (string, *jtype) {
	t := f.nodeType(n)
	if t.k != '[' {
		f.unsupported(n, "expression", "array creation of type "+t.String())
		return "nil", t
	}
	g := f.goT(t, n)
	if inits, ok := n.Props["initializers"].([]*frontend.Node); ok || n.Props["initializers"] != nil {
		parts := make([]string, len(inits))
		for i, e := range inits {
			if e.Kind == "NEW_ARRAY" && e.Type == "" {
				e.Type = t.elem.String()
			}
			parts[i] = f.ordered(f.exprAs(e, t.elem), e, inits[i+1:]...)
		}
		if len(parts) == 0 {
			// An empty array has an identity of its own (D87).
			return "java.OwnArray(" + g + "{})", t
		}
		return g + "{" + strings.Join(parts, ", ") + "}", t
	}
	dims := n.Children("dimensions")
	if len(dims) == 0 {
		return "java.OwnArray(" + g + "{})", t
	}
	// Each dimension is evaluated once, left to right, and its value
	// kept; then all are checked for a negative length, then the arrays
	// are made (JLS 15.10.2, the multianewarray instruction).
	var pre string
	names := make([]string, len(dims))
	for i, d := range dims {
		code := f.exprAs(d, tInt)
		if len(dims) == 1 {
			names[i] = code
			continue
		}
		names[i] = f.temp("d")
		pre += "var " + names[i] + " int32 = " + code + "; "
	}
	if len(dims) > 1 {
		pre += "java.CheckDims(" + strings.Join(names, ", ") + "); "
	}
	var build func(t *jtype, i int) string
	build = func(t *jtype, i int) string {
		elem := t.elem
		if i == len(names)-1 {
			if elem.isString() {
				return "java.NewStringArray(" + names[i] + ")"
			}
			return "java.NewArray[" + f.tr.goType(elem) + "](" + names[i] + ")"
		}
		return "java.NewArray2(" + names[i] + ", func() " + f.tr.goType(elem) + " { return " + build(elem, i+1) + " })"
	}
	code := build(t, 0)
	if pre == "" {
		return code, t
	}
	return "func() " + g + " { " + pre + "return " + code + " }()", t
}
