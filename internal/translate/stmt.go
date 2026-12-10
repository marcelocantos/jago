// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

// blockBody translates the statements of a block, in a new scope.
func (f *fn) blockBody(n *frontend.Node) string {
	f.pushScope()
	defer f.popScope()
	return f.stmts(n.Children("statements"))
}

func (f *fn) stmts(list []*frontend.Node) string {
	var b strings.Builder
	for _, s := range list {
		b.WriteString(f.stmt(s))
	}
	return b.String()
}

// scoped translates a statement as the body of a control structure.
func (f *fn) scoped(n *frontend.Node) string {
	if n == nil {
		return ""
	}
	if n.Kind == "BLOCK" {
		return f.blockBody(n)
	}
	f.pushScope()
	defer f.popScope()
	return f.stmt(n)
}

// bindings lists the pattern variables bound in expressions.
func bindings(exprs ...*frontend.Node) []*frontend.Node {
	var out []*frontend.Node
	for _, e := range exprs {
		if e == nil {
			continue
		}
		e.Walk(func(x *frontend.Node) bool {
			switch x.Kind {
			case "LAMBDA_EXPRESSION", "CLASS", "SWITCH_EXPRESSION", "BLOCK":
				return false
			case "BINDING_PATTERN":
				if v := x.Child("variable"); v != nil && v.Sym != nil {
					out = append(out, v)
				}
			}
			return true
		})
	}
	return out
}

// hoist declares the pattern variables an expression binds, before
// the statement that contains it: a binding's scope is decided by
// flow and can extend past the statement.
func (f *fn) hoist(exprs ...*frontend.Node) string {
	var b strings.Builder
	for _, v := range bindings(exprs...) {
		if f.locals[v.Sym.ID] != nil {
			continue
		}
		t := f.typ(v.Type)
		l := f.declare(v.Sym, t)
		b.WriteString("var " + l.goName + " " + f.goT(t, v) + "\n_ = " + l.goName + "\n")
	}
	return b.String()
}

// exprStmt translates an expression used as a statement.
func (f *fn) exprStmt(n *frontend.Node) string {
	for n.Kind == "PARENTHESIZED" {
		n = n.Child("expression")
	}
	switch {
	case n.Kind == "ASSIGNMENT":
		return f.assignStmt(n)
	case strings.HasSuffix(n.Kind, "_ASSIGNMENT"):
		return f.compoundAssign(n, false)
	case strings.HasSuffix(n.Kind, "INCREMENT"), strings.HasSuffix(n.Kind, "DECREMENT"):
		return f.incDec(n, false)
	}
	code, t := f.expr(n)
	if f.tr.repOf(t) == rVoid {
		return code
	}
	return "_ = " + code
}

func (f *fn) stmt(n *frontend.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case "BLOCK":
		return "{\n" + f.blockBody(n) + "}\n"
	case "EMPTY_STATEMENT", "CLASS", "INTERFACE", "ENUM", "RECORD":
		return ""
	case "VARIABLE":
		return f.localVar(n)
	case "EXPRESSION_STATEMENT":
		e := n.Child("expression")
		return f.hoist(e) + f.exprStmt(e) + "\n"
	case "IF":
		cond := n.Child("condition")
		pre := f.hoist(cond)
		out := pre + "if " + f.exprAs(cond, tBool) + " {\n" + f.scoped(n.Child("thenStatement")) + "}"
		if els := n.Child("elseStatement"); els != nil {
			out += " else {\n" + f.scoped(els) + "}"
		}
		return out + "\n"
	case "WHILE_LOOP":
		cond := n.Child("condition")
		pre := f.hoist(cond)
		t := f.pushTarget("loop")
		c := f.exprAs(cond, tBool)
		body := f.scoped(n.Child("statement"))
		f.popTarget()
		return pre + t.labelDecl() + "for " + c + " {\n" + body + "}\n"
	case "DO_WHILE_LOOP":
		cond := n.Child("condition")
		pre := f.hoist(cond)
		t := f.pushTarget("loop")
		body := f.scoped(n.Child("statement"))
		c := f.exprAs(cond, tBool)
		f.popTarget()
		first := f.temp("first")
		return pre + t.labelDecl() + "for " + first + " := true; " + first + " || " + c + "; " + first + " = false {\n" + body + "}\n"
	case "FOR_LOOP":
		return f.forLoop(n)
	case "ENHANCED_FOR_LOOP":
		return f.forEach(n)
	case "LABELED_STATEMENT":
		return f.labeled(n)
	case "SWITCH":
		return f.switchStmt(n)
	case "BREAK":
		return f.breakOrContinue(n, "break")
	case "CONTINUE":
		return f.breakOrContinue(n, "continue")
	case "RETURN":
		e := n.Child("expression")
		fr := f.frame()
		if e == nil || fr.result == nil || fr.result.k == 'V' {
			pre := ""
			if e != nil {
				pre = f.hoist(e) + f.exprStmt(e) + "\n"
			}
			return pre + f.jump("return", nil, "")
		}
		return f.hoist(e) + f.jump("return", nil, f.returned(e, fr))
	case "YIELD":
		e := n.Child("value")
		return f.hoist(e) + f.jump("return", nil, f.exprAs(e, f.frame().result))
	case "THROW":
		e := n.Child("expression")
		code := f.exprAs(e, tThrowab)
		msg := "Cannot throw exception"
		if cause := f.nullCause(e); cause != "" {
			msg += " because " + cause + " is null"
		}
		if f.neverNull(e) {
			return f.hoist(e) + "panic(" + code + ".Self())\n"
		}
		return f.hoist(e) + "panic(java.Throw(" + code + ", " + lit(msg) + "))\n"
	case "TRY":
		return f.try(n)
	case "ASSERT":
		// Assertions are disabled on a JVM started without -ea: neither
		// the condition nor the detail is evaluated.
		return ""
	case "SYNCHRONIZED":
		return f.synchronized(n)
	}
	f.unsupported(n, "statement", n.Kind)
	return ""
}

// localVar translates a local variable declaration.
func (f *fn) localVar(n *frontend.Node) string {
	t := f.typ(n.Type)
	init := n.Child("initializer")
	pre := f.hoist(init)
	g := f.goT(t, n)
	var rhs string
	if init != nil {
		if init.Kind == "NEW_ARRAY" && init.Type == "" {
			init.Type = n.Type
		}
		rhs = f.exprAs(init, t)
	}
	if init != nil && n.Sym != nil {
		f.tr.localInit[n.Sym.ID] = init
	}
	l := f.declare(n.Sym, t)
	if init == nil {
		return pre + "var " + l.goName + " " + g + "\n_ = " + l.goName + "\n"
	}
	return pre + "var " + l.goName + " " + g + " = " + rhs + "\n_ = " + l.goName + "\n"
}

// Jump targets.

func (f *fn) pushTarget(kind string) *target {
	t := &target{kind: kind}
	if n := len(f.pendingLabels); n > 0 && kind != "try" {
		t.label = f.pendingLabels[n-1]
		f.pendingLabels = f.pendingLabels[:n-1]
	}
	f.targets = append(f.targets, t)
	return t
}

func (f *fn) popTarget() { f.targets = f.targets[:len(f.targets)-1] }

// goLabel returns the target's Go label, creating it on first use.
func (f *fn) goLabel(t *target) string {
	if t.goLbl == "" {
		f.tmp++
		t.goLbl = "L" + strconv.Itoa(f.tmp)
		if t.label != "" {
			t.goLbl = goIdent(t.label) + "_" + strconv.Itoa(f.tmp)
		}
	}
	t.used = true
	return t.goLbl
}

// labelDecl is the label prefix of the Go statement. It is called
// after the body is translated, when it is known whether the label is
// used; the label text has to be decided before, so a target that is
// never jumped to gets no label at all.
func (t *target) labelDecl() string {
	if !t.used {
		return ""
	}
	return t.goLbl + ":\n"
}

func (f *fn) labeled(n *frontend.Node) string {
	label := n.Str("label")
	inner := n.Child("statement")
	f.pendingLabels = append(f.pendingLabels, label)
	switch inner.Kind {
	case "WHILE_LOOP", "DO_WHILE_LOOP", "FOR_LOOP", "ENHANCED_FOR_LOOP", "SWITCH":
		return f.stmt(inner)
	}
	// A labelled statement that is not a loop: `break label` leaves it.
	t := f.pushTarget("block")
	body := f.scoped(inner)
	f.popTarget()
	if !t.used {
		return "{\n" + body + "}\n"
	}
	return t.goLbl + ":\nswitch {\ndefault:\n" + body + "}\n"
}

func (f *fn) breakOrContinue(n *frontend.Node, kind string) string {
	label := n.Str("label")
	fr := f.frame()
	for i := len(f.targets) - 1; i >= fr.depth; i-- {
		t := f.targets[i]
		if t.kind == "try" {
			continue
		}
		if label != "" {
			if t.label == label {
				return f.jump(kind, t, "")
			}
			continue
		}
		if kind == "continue" && t.kind != "loop" {
			continue
		}
		if t.kind == "block" {
			continue
		}
		return f.jump(kind, t, "")
	}
	f.unsupported(n, "statement", kind+" with no target")
	return ""
}

// jump emits a return, break or continue. When try closures lie
// between the jump and its target, the jump leaves each closure with
// a flow code and is re-issued after it.
func (f *fn) jump(kind string, to *target, value string) string {
	fr := f.frame()
	// The innermost try closure between here and the target.
	var inner *target
	for i := len(f.targets) - 1; i >= fr.depth; i-- {
		t := f.targets[i]
		if t == to {
			break
		}
		if t.kind == "try" {
			inner = t
			break
		}
	}
	if inner == nil {
		switch kind {
		case "return":
			if value == "" {
				return "return\n"
			}
			return "return " + value + "\n"
		case "break":
			return "break " + f.goLabel(to) + "\n"
		}
		return "continue " + f.goLabel(to) + "\n"
	}
	// Leave the closure with a flow code.
	code := 0
	for c, fo := range inner.flows {
		if fo.kind == kind && fo.to == to {
			code = c
		}
	}
	if code == 0 {
		fr.nextFlow++
		code = fr.nextFlow
		if inner.flows == nil {
			inner.flows = map[int]flowOut{}
		}
		inner.flows[code] = flowOut{kind: kind, to: to}
		inner.order = append(inner.order, code)
	}
	if to != nil {
		f.goLabel(to)
	}
	out := ""
	if kind == "return" && value != "" {
		if fr.retVar == "" {
			fr.retVar = f.temp("ret")
		}
		out = fr.retVar + " = " + value + "\n"
	}
	if inner.deferred > 0 {
		// Inside a catch or finally: these run as deferred functions,
		// which set the closure's named result. A jump out of a finally
		// block discards the exception in flight.
		if inner.inFinally > 0 {
			out += "recover()\n"
		}
		return out + inner.named + " = " + strconv.Itoa(code) + "\nreturn\n"
	}
	return out + "return " + strconv.Itoa(code) + "\n"
}

// frameDecls are the declarations a Go function needs at its top for
// jumps that leave try closures.
func (f *fn) frameDecls(fr *frame) string {
	if fr.retVar == "" {
		return ""
	}
	return "var " + fr.retVar + " " + f.tr.goType(fr.result) + "\n_ = " + fr.retVar + "\n"
}

func (f *fn) forLoop(n *frontend.Node) string {
	f.pushScope()
	defer f.popScope()
	var pre strings.Builder
	for _, in := range n.Children("initializer") {
		pre.WriteString(f.stmt(in))
	}
	cond := n.Child("condition")
	pre.WriteString(f.hoist(cond))
	t := f.pushTarget("loop")
	c := ""
	if cond != nil {
		c = f.exprAs(cond, tBool)
	}
	body := f.scoped(n.Child("statement"))
	updates := n.Children("update")
	var ups []string
	simple := len(updates) <= 1
	for _, u := range updates {
		e := u.Child("expression")
		pre.WriteString(f.hoist(e))
		code := f.exprStmt(e)
		if strings.ContainsAny(code, "\n{") {
			simple = false
		}
		ups = append(ups, code)
	}
	f.popTarget()
	if simple {
		post := ""
		if len(ups) == 1 {
			post = ups[0]
		}
		return "{\n" + pre.String() + t.labelDecl() + "for ; " + c + "; " + post + " {\n" + body + "}\n}\n"
	}
	// Several updates, or one that is not a simple statement: run them
	// at the top of every iteration but the first, so `continue` still
	// reaches them.
	first := f.temp("first")
	out := "{\n" + pre.String() + t.labelDecl() + "for " + first + " := true; ; " + first + " = false {\nif !" + first + " {\n" + strings.Join(ups, "\n") + "\n}\n"
	if c != "" {
		out += "if !(" + c + ") {\nbreak\n}\n"
	}
	return out + body + "}\n}\n"
}

var tIterable = &jtype{k: 'L', name: "java/lang/Iterable"}

func (f *fn) forEach(n *frontend.Node) string {
	tr := f.tr
	v := n.Child("variable")
	e := n.Child("expression")
	pre := f.hoist(e)
	vt := f.typ(v.Type)
	code, et := f.exprTyped(e)
	f.pushScope()
	defer f.popScope()
	t := f.pushTarget("loop")
	defer func() {}()
	if et.k == '[' {
		raw := f.temp("e")
		l := f.declare(v.Sym, vt)
		decl := "var " + l.goName + " " + f.goT(vt, v) + " = " + f.conv(raw, et.elem, vt, false, e) + "\n_ = " + l.goName + "\n"
		body := f.scoped(n.Child("statement"))
		f.popTarget()
		arr := f.nonNullMsg(code, et, e, "Cannot read the array length")
		return pre + t.labelDecl() + "for _, " + raw + " := range " + arr + " {\n" + decl + body + "}\n"
	}
	// An Iterable: iterate through its iterator, as javac compiles it.
	it := f.temp("it")
	msg := f.invokeMessage(et, &frontend.Symbol{Name: "iterator", Desc: "()Ljava/util/Iterator;", Owner: et.name})
	if cause := f.nullCause(e); cause != "" {
		msg += " because " + cause + " is null"
	}
	recv := code
	if !f.neverNull(e) {
		switch tr.repOf(et) {
		case rStr, rArr, rFunc, rPrim:
		default:
			recv = "java.NN(" + code + ", " + lit(msg) + ")"
		}
	}
	recv = f.conv(recv, et, tIterable, false, e)
	l := f.declare(v.Sym, vt)
	decl := "var " + l.goName + " " + f.goT(vt, v) + " = " + f.conv(it+".Next()", tObject, vt, true, e) + "\n_ = " + l.goName + "\n"
	body := f.scoped(n.Child("statement"))
	f.popTarget()
	return pre + t.labelDecl() + "for " + it + " := " + recv + ".Iterator(); " + it + ".HasNext(); {\n" + decl + body + "}\n"
}

// nonNullMsg is nonNull for a dereference javac makes through a
// synthetic local: the JVM names that local by slot number, which the
// translator does not track, so the cause is the expression's own.
func (f *fn) nonNullMsg(code string, t *jtype, n *frontend.Node, action string) string {
	return f.nonNull(code, t, n, action)
}

// Switch.

type switchCase struct {
	node     *frontend.Node
	consts   []*frontend.Node
	patterns []*frontend.Node
	isDeflt  bool
	hasNull  bool
	guard    *frontend.Node
	rule     bool
}

func (f *fn) cases(n *frontend.Node) (out []*switchCase, patterned bool) {
	for _, c := range n.Children("cases") {
		sc := &switchCase{node: c, rule: c.Str("caseKind") == "RULE", guard: c.Child("guard")}
		labels := c.Children("labels")
		if len(labels) == 0 && len(c.Children("expressions")) == 0 {
			sc.isDeflt = true
		}
		for _, l := range labels {
			switch l.Kind {
			case "DEFAULT_CASE_LABEL":
				sc.isDeflt = true
			case "CONSTANT_CASE_LABEL":
				e := l.Child("constantExpression")
				if e.Kind == "NULL_LITERAL" {
					sc.hasNull = true
					patterned = true
				} else {
					sc.consts = append(sc.consts, e)
				}
			case "PATTERN_CASE_LABEL":
				sc.patterns = append(sc.patterns, l.Child("pattern"))
				patterned = true
			default:
				f.unsupported(l, "switch", "case label "+l.Kind)
			}
		}
		if sc.guard != nil {
			patterned = true
		}
		if sc.isDeflt && (len(sc.consts) > 0 || sc.hasNull) {
			patterned = true
		}
		out = append(out, sc)
	}
	return out, patterned
}

// completes reports whether a statement list can complete normally
// (conservatively true), so the next case is reached by falling
// through.
func completes(list []*frontend.Node) bool {
	if len(list) == 0 {
		return true
	}
	return stmtCompletes(list[len(list)-1])
}

func stmtCompletes(n *frontend.Node) bool {
	switch n.Kind {
	case "BREAK", "CONTINUE", "RETURN", "THROW", "YIELD":
		return false
	case "BLOCK":
		return completes(n.Children("statements"))
	case "IF":
		els := n.Child("elseStatement")
		if els == nil {
			return true
		}
		return stmtCompletes(n.Child("thenStatement")) || stmtCompletes(els)
	case "LABELED_STATEMENT":
		return true
	}
	return true
}

// isStatement reports whether a rule case's body is a statement (an
// expression statement or a throw), not a value.
func isStatement(n *frontend.Node) bool {
	switch n.Kind {
	case "EXPRESSION_STATEMENT", "THROW", "RETURN", "BLOCK", "IF", "FOR_LOOP", "WHILE_LOOP", "TRY", "SWITCH", "YIELD":
		return true
	}
	return false
}

// switchSelector translates the selector of a constant switch and
// returns the type its cases are compared at.
func (f *fn) switchSelector(n *frontend.Node) (code string, t *jtype, enum *classInfo) {
	e := n.Child("expression")
	st := f.nodeType(e)
	switch {
	case st.isString():
		code, _ := f.exprTyped(e)
		return f.nonNull(code, st, e, `Cannot invoke "String.hashCode()"`), st, nil
	case primOf(st) != 0:
		p := prim(primOf(st))
		return f.exprAs(e, p), p, nil
	}
	if c := f.tr.classes[st.name]; c != nil && c.isEnum {
		code, _ := f.exprTyped(e)
		return f.nonNull(code, st, e, `Cannot invoke "`+dotted(c.name)+`.ordinal()"`), st, c
	}
	f.unsupported(n, "switch", "a switch on "+st.String())
	return "nil", st, nil
}

func (f *fn) caseLabel(e *frontend.Node, t *jtype, enum *classInfo) string {
	if enum != nil {
		if !f.tr.converted(enum.name) {
			f.diagAt(e, "outside-closure", "enum constant "+dotted(enum.name)+"."+e.Str("name")+" of an enum that is not being converted")
		}
		if e.Sym != nil {
			for _, fi := range enum.fields {
				if fi.name == e.Sym.Name {
					return enum.goName + "_" + fi.goName
				}
			}
		}
		f.unsupported(e, "switch", "an enum case label that is not a constant name")
		return "nil"
	}
	if v, ok := f.constOf(e); ok {
		if t.isPrim() && v.k != 's' {
			return v.convert(t.k).goLit()
		}
		return f.constLit(v, e)
	}
	f.unsupported(e, "switch", "a case label that is not a constant")
	return "nil"
}

// switchBody emits the Go switch for a constant switch. rule bodies
// that are expressions are emitted by exprBody (a statement for a
// switch statement, a return for a switch expression).
func (f *fn) switchBody(n *frontend.Node, cases []*switchCase, exprBody func(*frontend.Node) string) string {
	sel, t, enum := f.switchSelector(n)
	tg := f.pushTarget("switch")
	// Java's switch block is one scope: a variable declared in one
	// case group is in scope in the later ones. Go's clauses are
	// separate scopes, so such a variable is declared before the
	// switch.
	f.pushScope()
	var hoisted strings.Builder
	shared := sharedCaseVars(cases)
	for _, v := range shared {
		vt := f.typ(v.Type)
		l := f.declare(v.Sym, vt)
		hoisted.WriteString("var " + l.goName + " " + f.goT(vt, v) + "\n_ = " + l.goName + "\n")
	}
	var b strings.Builder
	for i, sc := range cases {
		if sc.isDeflt {
			b.WriteString("default:\n")
		} else {
			labels := make([]string, len(sc.consts))
			for j, e := range sc.consts {
				labels[j] = f.caseLabel(e, t, enum)
			}
			b.WriteString("case " + strings.Join(labels, ", ") + ":\n")
		}
		f.pushScope()
		if sc.rule {
			body := sc.node.Child("body")
			switch {
			case body == nil:
			case body.Kind == "BLOCK":
				b.WriteString(f.blockBody(body))
			case isStatement(body):
				b.WriteString(f.stmt(body))
			default:
				b.WriteString(f.hoist(body) + exprBody(body) + "\n")
			}
		} else {
			list := sc.node.Children("statements")
			for _, s := range list {
				if s.Kind == "VARIABLE" && f.locals[s.Sym.ID] != nil {
					// Declared before the switch: assign here.
					if init := s.Child("initializer"); init != nil {
						l := f.locals[s.Sym.ID]
						b.WriteString(f.hoist(init) + l.goName + " = " + f.exprAs(init, l.typ) + "\n")
					}
					continue
				}
				b.WriteString(f.stmt(s))
			}
			if i < len(cases)-1 && completes(list) {
				b.WriteString("fallthrough\n")
			}
		}
		f.popScope()
	}
	f.popScope()
	f.popTarget()
	return hoisted.String() + tg.labelDecl() + "switch " + sel + " {\n" + b.String() + "}\n"
}

// sharedCaseVars lists the variables declared at the top level of one
// case group and used in another.
func sharedCaseVars(cases []*switchCase) []*frontend.Node {
	var out []*frontend.Node
	for i, sc := range cases {
		if sc.rule {
			continue
		}
		for _, s := range sc.node.Children("statements") {
			if s.Kind != "VARIABLE" || s.Sym == nil {
				continue
			}
			used := false
			for j, other := range cases {
				if j == i || used {
					continue
				}
				other.node.Walk(func(x *frontend.Node) bool {
					if x.Kind == "IDENTIFIER" && x.Sym != nil && isLocalSym(x.Sym) && x.Sym.ID == s.Sym.ID {
						used = true
					}
					return !used
				})
			}
			if used {
				out = append(out, s)
			}
		}
	}
	return out
}

func (f *fn) switchStmt(n *frontend.Node) string {
	e := n.Child("expression")
	pre := f.hoist(e)
	cases, patterned := f.cases(n)
	if patterned {
		return pre + f.patternSwitch(n, cases, false)
	}
	return pre + f.switchBody(n, cases, func(body *frontend.Node) string { return f.exprStmt(body) })
}

// switchExpr translates a switch expression to a function literal
// that returns the value.
func (f *fn) switchExpr(n *frontend.Node) (string, *jtype) {
	t := f.nodeType(n)
	g := f.goT(t, n)
	cases, patterned := f.cases(n)
	fr := &frame{result: t, isYield: true, depth: len(f.targets)}
	f.frames = append(f.frames, fr)
	f.pushScope()
	pre := f.hoist(n.Child("expression"))
	var body string
	if patterned {
		body = f.patternSwitch(n, cases, true)
	} else {
		body = f.switchBody(n, cases, func(b *frontend.Node) string { return "return " + f.exprAs(b, t) })
	}
	f.popScope()
	f.frames = f.frames[:len(f.frames)-1]
	return "func() " + g + " {\n" + f.frameDecls(fr) + pre + body + "panic(java.New0((*java.MatchException).Init0).Self())\n}()", t
}

// patternSwitch lowers a switch with type patterns, guards or a null
// case to a chain of tests.
func (f *fn) patternSwitch(n *frontend.Node, cases []*switchCase, isExpr bool) string {
	e := n.Child("expression")
	code, st := f.exprTyped(e)
	v := f.temp("sel")
	var b strings.Builder
	b.WriteString(v + " := " + f.toAnyExpr(code, st) + "\n_ = " + v + "\n")
	hasNull := false
	for _, sc := range cases {
		if sc.hasNull {
			hasNull = true
		}
	}
	if !hasNull {
		b.WriteString("if " + v + " == nil {\npanic(java.NewNullPointerException(java.NullString).Self())\n}\n")
	}
	tg := f.pushTarget("switch")
	result := f.frame().result
	emitBody := func(sc *switchCase) string {
		f.pushScope()
		defer f.popScope()
		var out string
		if sc.rule {
			body := sc.node.Child("body")
			switch {
			case body == nil:
			case body.Kind == "BLOCK":
				out = f.blockBody(body)
			case isStatement(body):
				out = f.stmt(body)
			case isExpr:
				out = f.hoist(body) + "return " + f.exprAs(body, result) + "\n"
			default:
				out = f.hoist(body) + f.exprStmt(body) + "\n"
			}
		} else {
			out = f.stmts(sc.node.Children("statements"))
		}
		if !isExpr {
			out += "break " + f.goLabel(tg) + "\n"
		}
		return out
	}
	var deflt *switchCase
	f.checkMergedAccessors(n, cases)
	for _, sc := range cases {
		if sc.isDeflt && !sc.hasNull && len(sc.consts) == 0 && len(sc.patterns) == 0 {
			deflt = sc
			continue
		}
		var tests []string
		var bind string
		f.pushScope()
		// The variables of a record pattern are assigned while it is
		// tested, so they are declared before the test, in a block of
		// their own: two cases may name a variable alike.
		var predecl strings.Builder
		for _, p := range sc.patterns {
			if p.Kind != "BINDING_PATTERN" {
				predecl.WriteString(f.hoist(p))
			}
		}
		if sc.hasNull {
			tests = append(tests, v+" == nil")
		}
		for _, c := range sc.consts {
			ct := f.nodeType(c)
			if k := f.tr.classes[st.name]; k != nil && k.isEnum {
				tests = append(tests, "java.Same("+v+", java.Up("+f.caseLabel(c, st, k)+"))")
				continue
			}
			if k := f.tr.classes[ct.name]; ct.k == 'L' && k != nil && k.isEnum && c.Sym != nil && c.Sym.Kind == "ENUM_CONSTANT" {
				// A qualified enum constant as a label of a switch whose
				// selector is not the enum (a sealed interface the enum
				// implements): the same object.
				tests = append(tests, "java.Same("+v+", java.Up("+f.caseLabel(c, ct, k)+"))")
				continue
			}
			cc, _ := f.exprTyped(c)
			tests = append(tests, "java.ObjectsEquals("+v+", "+f.toAnyExpr(cc, ct)+")")
		}
		for _, p := range sc.patterns {
			if p.Kind == "DECONSTRUCTION_PATTERN" {
				tests = append(tests, f.patternTest(p, v))
				continue
			}
			if p.Kind != "BINDING_PATTERN" {
				f.unsupported(p, "pattern", p.Kind+" in a switch")
				continue
			}
			pv := p.Child("variable")
			pt := f.typ(pv.Type)
			assert, pred := f.instanceTest(pt)
			switch {
			case pred != "":
				tests = append(tests, pred+"("+v+")")
			case assert == "any":
				tests = append(tests, v+" != nil")
			case assert != "":
				tests = append(tests, "java.Is["+assert+"]("+v+")")
			default:
				f.unsupported(p, "pattern", "a type pattern for "+pt.String())
			}
			if pv.Sym.Name == "" {
				// An unnamed pattern variable: nothing can read it, and
				// a label may list several (`case Circle _, Square _`).
				continue
			}
			l := f.declare(pv.Sym, pt)
			bind += "var " + l.goName + " " + f.goT(pt, pv) + " = " + f.castFromAny(v, pt, p) + "\n_ = " + l.goName + "\n"
		}
		if sc.isDeflt {
			tests = append(tests, "true")
		}
		cond := strings.Join(tests, " || ")
		if cond == "" {
			cond = "false"
		}
		block := predecl.Len() > 0
		if block {
			b.WriteString("{\n" + predecl.String())
		}
		b.WriteString("if " + cond + " {\n" + bind)
		if sc.guard != nil {
			b.WriteString(f.hoist(sc.guard) + "if " + f.exprAs(sc.guard, tBool) + " {\n" + emitBody(sc) + "}\n")
		} else {
			b.WriteString(emitBody(sc))
		}
		b.WriteString("}\n")
		if block {
			b.WriteString("}\n")
		}
		f.popScope()
	}
	if deflt != nil {
		b.WriteString(emitBody(deflt))
	} else if !isExpr {
		// A switch with patterns is exhaustive (javac insists), so no
		// case matching means a type the compiler did not see: the JVM
		// throws MatchException.
		b.WriteString("panic(java.New0((*java.MatchException).Init0).Self())\n")
	}
	f.popTarget()
	if isExpr {
		return b.String()
	}
	if !tg.used {
		return "{\n" + b.String() + "}\n"
	}
	return tg.goLbl + ":\nswitch {\ndefault:\n" + b.String() + "}\n"
}

// toAnyExpr converts a typed value to an interface value.
func (f *fn) toAnyExpr(code string, t *jtype) string {
	switch f.tr.repOf(t) {
	case rIface, rNamed, rAny:
		return "any(" + code + ")"
	}
	return f.toAny(code, t)
}

// Try.

func (f *fn) try(n *frontend.Node) string {
	tr := f.tr
	t := f.pushTarget("try")
	t.named = f.temp("fl")
	var b strings.Builder
	b.WriteString("func() (" + t.named + " int) {\n")
	// finally is registered first, so it runs last.
	if fin := n.Child("finallyBlock"); fin != nil {
		t.deferred++
		t.inFinally++
		body := f.blockBody(fin)
		t.inFinally--
		t.deferred--
		b.WriteString("defer func() {\n" + body + "}()\n")
	}
	if catches := n.Children("catches"); len(catches) > 0 {
		r, ex := f.temp("r"), f.temp("ex")
		b.WriteString("defer func() {\n" + r + " := recover()\nif " + r + " == nil {\nreturn\n}\n" + ex + " := java.Caught(" + r + ")\nif " + ex + " == nil {\npanic(" + r + ")\n}\n")
		t.deferred++
		for _, c := range catches {
			p := c.Child("parameter")
			pt := f.typ(p.Type)
			var alts []*jtype
			if raw := parseType(p.Type); raw.k == '|' {
				for _, a := range raw.args {
					alts = append(alts, tr.erase(a, f.env))
				}
			} else {
				alts = []*jtype{pt}
			}
			var tests []string
			for _, a := range alts {
				assert, _ := f.instanceTest(a)
				if assert == "" {
					f.unsupported(c, "catch", "a catch of "+a.String())
					continue
				}
				tests = append(tests, "java.Is["+assert+"]("+ex+".Self())")
			}
			f.pushScope()
			l := f.declare(p.Sym, pt)
			b.WriteString("if " + strings.Join(tests, " || ") + " {\n")
			b.WriteString("var " + l.goName + " " + f.goT(pt, p) + " = " + f.castFromAny(ex+".Self()", pt, p) + "\n_ = " + l.goName + "\n")
			b.WriteString(f.blockBody(c.Child("block")))
			b.WriteString("return\n}\n")
			f.popScope()
		}
		t.deferred--
		b.WriteString("panic(" + r + ")\n}()\n")
	}
	// Resources: each is closed by a deferred call registered right
	// after it is initialised, so they close in reverse order, before
	// the catch clauses and finally run.
	f.pushScope()
	for _, res := range n.Children("resources") {
		var name string
		var rt *jtype
		switch res.Kind {
		case "VARIABLE":
			b.WriteString(f.localVar(res))
			l := f.locals[res.Sym.ID]
			name, rt = l.goName, l.typ
		default:
			code, t := f.exprTyped(res)
			name = f.temp("res")
			rt = t
			b.WriteString(name + " := " + code + "\n")
		}
		closeCall := f.closeCall(name, rt, res)
		null := "nil"
		if tr.repOf(rt) == rStr {
			null = "java.NullString"
		}
		b.WriteString("defer java.Close(func() {\nif " + name + " != " + null + " {\n" + closeCall + "\n}\n})\n")
	}
	b.WriteString(f.blockBody(n.Child("block")))
	f.popScope()
	b.WriteString("return 0\n}()")
	f.popTarget()
	return f.reissue(t, b.String())
}

// synchronized translates a synchronized block: the monitor is
// entered before the block and left by a deferred call, so every way
// out of the block (a jump, an exception) releases it.
func (f *fn) synchronized(n *frontend.Node) string {
	e := n.Child("expression")
	for e.Kind == "PARENTHESIZED" {
		e = e.Child("expression")
	}
	lockCode, lockT := f.exprTyped(e)
	lock := f.toAnyExpr(lockCode, lockT)
	msg := "Cannot enter synchronized block"
	if cause := f.nullCause(e); cause != "" {
		msg += " because " + cause + " is null"
	}
	th := f.thArg(n)
	mon := f.temp("mon")
	t := f.pushTarget("try")
	t.named = f.temp("fl")
	var b strings.Builder
	b.WriteString("func() (" + t.named + " int) {\ndefer " + mon + ".Exit(" + th + ")\n")
	b.WriteString(f.blockBody(n.Child("block")))
	b.WriteString("return 0\n}()")
	f.popTarget()
	return f.hoist(e) + mon + " := java.MonitorEnter(" + th + ", " + lock + ", " + lit(msg) + ")\n" + f.reissue(t, b.String())
}

// reissue follows a closure that stands for a block (a try, a
// synchronized block) with the jumps that left it.
func (f *fn) reissue(t *target, closure string) string {
	if len(t.order) == 0 {
		return closure + "\n"
	}
	fl := f.temp("flow")
	out := fl + " := " + closure + "\n"
	for _, code := range t.order {
		fo := t.flows[code]
		value := ""
		if fo.kind == "return" {
			value = f.frame().retVar
		}
		out += "if " + fl + " == " + strconv.Itoa(code) + " {\n" + f.jump(fo.kind, fo.to, value) + "}\n"
	}
	return out
}

// closeCall is the implicit close() of a try-with-resources.
func (f *fn) closeCall(name string, rt *jtype, n *frontend.Node) string {
	tr := f.tr
	sym := &frontend.Symbol{Kind: "METHOD", Name: "close", Desc: "()V", Owner: rt.name}
	if c := tr.classes[rt.name]; c != nil {
		// The declaring class of close().
		var m *methodInfo
		if c.isInterface {
			m = tr.ifaceMethod(c, "close()V")
		} else {
			m = c.classDeclares("close()V")
		}
		if m != nil {
			sym.Owner = m.class.name
		} else {
			sym.Owner = "java/lang/AutoCloseable"
		}
	}
	code, _ := f.emitCall(&call{n: n, sym: sym, static: tVoid, kind: recvExpr, recv: arg{code: name, typ: rt}})
	return code
}
