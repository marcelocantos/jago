// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

// fn is the state of translating one method body or initialiser.
type fn struct {
	// hiddenFrame is set while a method reference's adapter is
	// emitted: the JVM runs it in a hidden class, whose frames get no
	// helpful NullPointerException message (an unboxing there throws
	// with a null message).
	hiddenFrame bool
	tr          *translator
	cls         *classInfo
	m           *methodInfo // nil for an initialiser translated on its own
	static      bool        // no `this`
	env         *typeEnv

	locals map[int]*local
	scopes []map[string]bool // Go names declared per block
	tmp    int

	// th is the Go expression of the thread token in scope, or "".
	th string

	// frames are the Go function boundaries the cursor is inside:
	// the method, lambdas and switch expressions.
	frames []*frame
	// targets are the enclosing jump targets and try closures.
	targets []*target

	pendingLabels []string

	diags          []Diagnostic
	callees        map[string]bool
	allowArrayCopy bool
	// rawField asks the next fieldRef for a Go lvalue (see fieldRef).
	rawField bool
	mutated  map[int]bool // locals assigned after their declaration
}

type local struct {
	goName string
	typ    *jtype
	javaNm string
}

// frame is one Go function being emitted: its result type and the
// bookkeeping for jumps that leave a try closure.
type frame struct {
	result *jtype // erased; nil or 'V' for none
	// retPT is the type javac coerces a returned value to when that is
	// narrower than result: a lambda whose instantiated return type is
	// String, for an erased Object. nil when result says it all.
	retPT   *jtype
	isYield bool // a switch expression: `yield` is the return
	// retVar is the Go variable that carries a returned value out of
	// a try closure; "" until one is needed.
	retVar   string
	flowVar  string
	nextFlow int
	depth    int // len(f.targets) at entry
}

// target is something a jump can leave: a loop, a switch, a labelled
// block, or the closure of a try statement.
type target struct {
	kind  string // "loop", "switch", "block", "try"
	label string // Java label, "" if none
	goLbl string // Go label (assigned on first use)
	used  bool
	// For a try closure: the flow codes that leave it, the closure's
	// named result, and whether the cursor is inside one of its
	// deferred functions (a catch clause or the finally block).
	flows     map[int]flowOut
	order     []int
	named     string
	deferred  int
	inFinally int
}

// flowOut is one way control leaves a try closure abruptly.
type flowOut struct {
	kind string  // "return", "break", "continue"
	to   *target // nil for return
}

func (tr *translator) newFn(cls *classInfo, m *methodInfo, static bool, env *typeEnv) *fn {
	f := &fn{tr: tr, cls: cls, m: m, static: static, env: env, locals: map[int]*local{}, callees: map[string]bool{}}
	key := methodKey(cls.name, m.name, m.desc)
	if tr.uses[key] == nil {
		tr.uses[key] = map[string]bool{}
	}
	tr.useSink = tr.uses[key]
	f.scopes = []map[string]bool{{}}
	return f
}

func (f *fn) frame() *frame { return f.frames[len(f.frames)-1] }

func (f *fn) pushScope() { f.scopes = append(f.scopes, map[string]bool{}) }
func (f *fn) popScope()  { f.scopes = f.scopes[:len(f.scopes)-1] }

func (f *fn) reservedLocal(name string) bool {
	return goKeywords[name] || goPredeclared[name] || f.tr.imports[name] != "" || f.tr.topNames[name] ||
		name == "this" || name == "th" || name == "math" || name == "strconv"
}

// declare gives a Java local its Go name in the current block.
//
// An unnamed variable (`_`, JEP 456) reaches here as a symbol whose
// name is empty: javac keeps the declaration and gives it no name.
// Nothing can refer to it, so it gets a fresh Go name; each one is
// its own variable, so several in one scope do not collide.
func (f *fn) declare(sym *frontend.Symbol, typ *jtype) *local {
	var name string
	if sym.Name == "" {
		name = f.temp("unnamed")
	} else {
		name = memberIdent(sym.Name)
	}
	if f.reservedLocal(name) {
		name += "_"
	}
	cur := f.scopes[len(f.scopes)-1]
	base := name
	for i := 2; cur[name]; i++ {
		name = base + "_" + strconv.Itoa(i)
	}
	cur[name] = true
	l := &local{goName: name, typ: typ, javaNm: sym.Name}
	f.locals[sym.ID] = l
	return l
}

// temp returns a fresh Go name for a generated variable.
func (f *fn) temp(prefix string) string {
	f.tmp++
	return prefix + "__" + strconv.Itoa(f.tmp)
}

func (f *fn) methodKey() string {
	if f.m != nil {
		return f.m.key()
	}
	return ""
}

func (f *fn) diagAt(n *frontend.Node, kind, msg string) {
	d := Diagnostic{File: f.cls.javaPath(), Class: f.cls.name, Method: f.methodKey(), Kind: kind, Message: msg}
	if n != nil {
		d.Line = n.Line
	}
	f.diags = append(f.diags, d)
}

// unsupported records a construct the translator does not encode.
func (f *fn) unsupported(n *frontend.Node, construct, detail string) {
	f.diagAt(n, "unsupported-construct", construct+": "+detail)
}

func (f *fn) unmodelledType(n *frontend.Node, t *jtype) {
	name := f.tr.checkType(t)
	if name == "" {
		name = t.String()
	}
	f.diagAt(n, "unmodelled-type", "type "+dotted(name)+" has no pack model entry with a Go type")
}

// typ parses and erases a javac type string in the current scope.
func (f *fn) typ(s string) *jtype { return f.tr.erase(parseType(s), f.env) }

// nodeType is the static type javac gave an expression.
func (f *fn) nodeType(n *frontend.Node) *jtype { return f.typ(n.Type) }

// goT spells a type, recording a diagnostic when it is unmodelled.
func (f *fn) goT(t *jtype, n *frontend.Node) string {
	if bad := f.tr.checkType(t); bad != "" {
		f.diagAt(n, "unmodelled-type", "type "+dotted(bad)+" has no pack model entry with a Go type")
	}
	return f.tr.goType(t)
}

// thArg returns the thread token for a call that needs it.
func (f *fn) thArg(n *frontend.Node) string {
	if f.th == "" {
		f.diagAt(n, "thread-token", "a call needs the thread token here, where none is in scope")
		return "nil"
	}
	return f.th
}

// outerPath returns the Go expression for the instance of class want
// (or a subclass of it) among `this` and its enclosing instances, and
// the class found.
func (f *fn) outerPath(want func(*classInfo) bool) (string, *classInfo) {
	if f.static {
		return "", nil
	}
	path := "this"
	for c := f.cls; c != nil; c = c.outer {
		if want(c) {
			return path, c
		}
		if !c.hasOuter {
			return "", nil
		}
		path += ".outer_"
	}
	return "", nil
}

// thisFor returns the receiver for an unqualified use of a member
// declared in owner.
func (f *fn) thisFor(owner string, n *frontend.Node) (string, *classInfo) {
	tr := f.tr
	path, c := f.outerPath(func(k *classInfo) bool {
		if k.name == owner {
			return true
		}
		return tr.subtype(&jtype{k: 'L', name: k.name}, &jtype{k: 'L', name: owner})
	})
	if c == nil {
		f.unsupported(n, "receiver", "no enclosing instance of "+dotted(owner)+" here")
		return "this", f.cls
	}
	return path, c
}

// lit formats a Go string literal.
func lit(s string) string { return strconv.Quote(s) }

func intLit(v int64, k byte) string {
	return primGo[k] + "(" + strconv.FormatInt(v, 10) + ")"
}

func floatLit(v float64, k byte) string {
	g := primGo[k]
	bits := 64
	if k == 'F' {
		bits = 32
	}
	switch {
	case v != v:
		// The JVM's canonical NaN (Double.NaN, Float.NaN), not Go's
		// math.NaN, whose payload differs (round 2, r2_math_sin_cos).
		if k == 'F' {
			return "math.Float32frombits(0x7fc00000)"
		}
		return g + "(math.Float64frombits(0x7ff8000000000000))"
	case math.IsInf(v, 1):
		return g + "(math.Inf(1))"
	case math.IsInf(v, -1):
		return g + "(math.Inf(-1))"
	case v == 0 && math.Signbit(v):
		return g + "(math.Copysign(0, -1))"
	}
	s := strconv.FormatFloat(v, 'g', -1, bits)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return g + "(" + s + ")"
}

func (f *fn) errf(n *frontend.Node, format string, a ...any) {
	f.diagAt(n, "internal", fmt.Sprintf(format, a...))
}
