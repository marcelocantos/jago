// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"fmt"
	"strings"
)

// jtype is a Java type as javac wrote it in signature form
// ("Ljava/util/List<Ljava/lang/String;>;"), parsed.
type jtype struct {
	// k is the signature tag: a primitive letter, 'V', 'L' (class),
	// '[' (array), 'T' (type variable), 'N' (the null type), '(' (a
	// method type), '+' '-' '*' (wildcards), '&' (intersection), '|'
	// (union).
	k    byte
	name string   // class internal name, or type variable name
	args []*jtype // type arguments; parameters of a method type; members of & and |
	elem *jtype   // array element; wildcard bound; method result
}

var (
	tInt     = &jtype{k: 'I'}
	tLong    = &jtype{k: 'J'}
	tBool    = &jtype{k: 'Z'}
	tChar    = &jtype{k: 'C'}
	tByte    = &jtype{k: 'B'}
	tShort   = &jtype{k: 'S'}
	tFloat   = &jtype{k: 'F'}
	tDouble  = &jtype{k: 'D'}
	tVoid    = &jtype{k: 'V'}
	tNull    = &jtype{k: 'N'}
	tObject  = &jtype{k: 'L', name: "java/lang/Object"}
	tString  = &jtype{k: 'L', name: "java/lang/String"}
	tThrowab = &jtype{k: 'L', name: "java/lang/Throwable"}
	tClass   = &jtype{k: 'L', name: "java/lang/Class"}
)

func parseType(s string) *jtype {
	p := &typeParser{s: s}
	t := p.parse()
	if t == nil {
		return tObject
	}
	return t
}

type typeParser struct {
	s string
	i int
}

func (p *typeParser) parse() *jtype {
	if p.i >= len(p.s) {
		return nil
	}
	c := p.s[p.i]
	p.i++
	switch c {
	case 'Z', 'B', 'S', 'C', 'I', 'J', 'F', 'D', 'V', 'N':
		return &jtype{k: c}
	case 'P', '!':
		return &jtype{k: 'L', name: "java/lang/Object"}
	case '[':
		return &jtype{k: '[', elem: p.parse()}
	case 'T':
		j := strings.IndexByte(p.s[p.i:], ';')
		if j < 0 {
			return nil
		}
		t := &jtype{k: 'T', name: p.s[p.i : p.i+j]}
		p.i += j + 1
		return t
	case 'L':
		start := p.i
		for p.i < len(p.s) && p.s[p.i] != ';' && p.s[p.i] != '<' {
			p.i++
		}
		t := &jtype{k: 'L', name: p.s[start:p.i]}
		if p.i < len(p.s) && p.s[p.i] == '<' {
			p.i++
			for p.i < len(p.s) && p.s[p.i] != '>' {
				a := p.parse()
				if a == nil {
					return nil
				}
				t.args = append(t.args, a)
			}
			p.i++ // '>'
		}
		p.i++ // ';'
		return t
	case '+', '-':
		return &jtype{k: c, elem: p.parse()}
	case '*':
		return &jtype{k: '*'}
	case '&', '|':
		t := &jtype{k: c}
		for p.i < len(p.s) && p.s[p.i] != ';' {
			a := p.parse()
			if a == nil {
				return nil
			}
			t.args = append(t.args, a)
		}
		p.i++
		return t
	case '(':
		t := &jtype{k: '('}
		for p.i < len(p.s) && p.s[p.i] != ')' {
			a := p.parse()
			if a == nil {
				return nil
			}
			t.args = append(t.args, a)
		}
		p.i++
		t.elem = p.parse()
		return t
	case '?':
		j := strings.IndexByte(p.s[p.i:], ';')
		if j >= 0 {
			p.i += j + 1
		}
		return &jtype{k: 'L', name: "java/lang/Object"}
	}
	return nil
}

func (t *jtype) String() string {
	if t == nil {
		return "?"
	}
	switch t.k {
	case 'L':
		s := "L" + t.name
		if len(t.args) > 0 {
			s += "<"
			for _, a := range t.args {
				s += a.String()
			}
			s += ">"
		}
		return s + ";"
	case '[':
		return "[" + t.elem.String()
	case 'T':
		return "T" + t.name + ";"
	case '+', '-':
		return string(t.k) + t.elem.String()
	case '&', '|':
		s := string(t.k)
		for _, a := range t.args {
			s += a.String()
		}
		return s + ";"
	case '(':
		s := "("
		for _, a := range t.args {
			s += a.String()
		}
		return s + ")" + t.elem.String()
	}
	return string(t.k)
}

func (t *jtype) isPrim() bool {
	switch t.k {
	case 'Z', 'B', 'S', 'C', 'I', 'J', 'F', 'D':
		return true
	}
	return false
}

func (t *jtype) isNumericPrim() bool { return t.isPrim() && t.k != 'Z' }

func (t *jtype) isIntegral() bool {
	switch t.k {
	case 'B', 'S', 'C', 'I', 'J':
		return true
	}
	return false
}

func (t *jtype) isClass(name string) bool { return t.k == 'L' && t.name == name }

func (t *jtype) isString() bool { return t.isClass("java/lang/String") }

func (t *jtype) isObject() bool { return t.isClass("java/lang/Object") }

// boxes maps a box class to its primitive tag.
var boxes = map[string]byte{
	"java/lang/Integer":   'I',
	"java/lang/Long":      'J',
	"java/lang/Boolean":   'Z',
	"java/lang/Character": 'C',
	"java/lang/Byte":      'B',
	"java/lang/Short":     'S',
	"java/lang/Double":    'D',
	"java/lang/Float":     'F',
}

var boxOf = map[byte]string{
	'I': "java/lang/Integer",
	'J': "java/lang/Long",
	'Z': "java/lang/Boolean",
	'C': "java/lang/Character",
	'B': "java/lang/Byte",
	'S': "java/lang/Short",
	'D': "java/lang/Double",
	'F': "java/lang/Float",
}

var primGo = map[byte]string{
	'Z': "bool", 'B': "int8", 'S': "int16", 'C': "uint16",
	'I': "int32", 'J': "int64", 'F': "float32", 'D': "float64",
}

var primJava = map[byte]string{
	'Z': "boolean", 'B': "byte", 'S': "short", 'C': "char",
	'I': "int", 'J': "long", 'F': "float", 'D': "double", 'V': "void",
}

var boxFn = map[byte]string{
	'I': "java.BoxInt", 'J': "java.BoxLong", 'Z': "java.BoxBool", 'C': "java.BoxChar",
	'B': "java.BoxByte", 'S': "java.BoxShort", 'D': "java.BoxDouble", 'F': "java.BoxFloat",
}

// unboxed returns the primitive a box class holds, or nil.
func (t *jtype) unboxed() *jtype {
	if t.k == 'L' {
		if p, ok := boxes[t.name]; ok {
			return &jtype{k: p}
		}
	}
	return nil
}

func prim(k byte) *jtype { return &jtype{k: k} }

func boxType(k byte) *jtype { return &jtype{k: 'L', name: boxOf[k]} }

// rep is how a Java type is represented in Go.
type rep int

const (
	rInvalid rep = iota
	rPrim
	rStr
	rBox
	rAny    // an interface value under the representation rules (Object, Comparable, ...)
	rClass  // *C for an application class
	rIface  // the Go interface of an application interface
	rArr    // []T
	rPtr    // a pack type that is a Go pointer
	rNamed  // a pack type that is a Go interface
	rFunc   // a pack functional interface: a Go func type
	rNull   // the null type
	rVoid   // no value
	rValue  // a pack type that is a plain Go value (cannot be null)
	rUnknow // an unmodelled type: uses are diagnosed
)

// typeEnv resolves type variables to their erasure. Scopes nest:
// method inside class inside outer class.
type typeEnv struct {
	vars   map[string]*jtype
	parent *typeEnv
}

func (e *typeEnv) lookup(name string) *jtype {
	for s := e; s != nil; s = s.parent {
		if t, ok := s.vars[name]; ok {
			return t
		}
	}
	return tObject
}

// erase normalises a type for representation: a type variable becomes
// its bound's erasure, a wildcard its bound, an intersection its first
// member. Type arguments are kept (pack types may spell them); they
// are normalised too.
func (tr *translator) erase(t *jtype, env *typeEnv) *jtype {
	if t == nil {
		return tObject
	}
	switch t.k {
	case 'T':
		return tr.erase(env.lookup(t.name), nil)
	case '+':
		return tr.erase(t.elem, env)
	case '-', '*':
		return tObject
	case '&':
		if len(t.args) > 0 {
			return tr.erase(t.args[0], env)
		}
		return tObject
	case '|':
		return tr.unionType(t, env)
	case '[':
		return &jtype{k: '[', elem: tr.erase(t.elem, env)}
	case 'L':
		if len(t.args) == 0 {
			return t
		}
		out := &jtype{k: 'L', name: t.name}
		for _, a := range t.args {
			out.args = append(out.args, tr.erase(a, env))
		}
		return out
	}
	return t
}

// unionType is the type of a multi-catch parameter: the alternatives'
// nearest common application superclass, or Throwable.
func (tr *translator) unionType(t *jtype, env *typeEnv) *jtype {
	var common []string
	for i, a := range t.args {
		a = tr.erase(a, env)
		var chain []string
		for c := tr.classes[a.name]; c != nil; c = c.super {
			chain = append(chain, c.name)
		}
		if i == 0 {
			common = chain
			continue
		}
		var keep []string
		for _, n := range common {
			for _, m := range chain {
				if n == m {
					keep = append(keep, n)
				}
			}
		}
		common = keep
	}
	if len(common) > 0 {
		return &jtype{k: 'L', name: common[0]}
	}
	return tThrowab
}

// repOf classifies an erased type.
func (tr *translator) repOf(t *jtype) rep {
	switch t.k {
	case 'V':
		return rVoid
	case 'N':
		return rNull
	case '[':
		return rArr
	case 'L':
	default:
		if t.isPrim() {
			return rPrim
		}
		return rAny
	}
	if t.isString() {
		return rStr
	}
	if _, ok := boxes[t.name]; ok {
		return rBox
	}
	if c := tr.classes[t.name]; c != nil {
		if c.isInterface {
			return rIface
		}
		return rClass
	}
	mt, ok := tr.packs.Types[t.name]
	if !ok || mt.Go == "" {
		return rUnknow
	}
	return goRep(mt.Go, tr.samOf(t.name) != nil)
}

// goRep classifies a pack type's Go spelling.
func goRep(g string, functional bool) rep {
	switch {
	case g == "any":
		return rAny
	case g == "string":
		return rStr
	case strings.HasPrefix(g, "*"):
		return rPtr
	case strings.HasPrefix(g, "[]"):
		return rArr
	case strings.HasPrefix(g, "func("), functional:
		return rFunc
	}
	switch g {
	case "bool", "int8", "int16", "int32", "int64", "uint16", "float32", "float64", "int":
		return rValue
	}
	return rNamed
}

// goType spells an erased type in Go. An unmodelled type spells as
// `any` and is reported by the caller through checkType.
func (tr *translator) goType(t *jtype) string {
	switch t.k {
	case 'V':
		return ""
	case 'N':
		return "any"
	case '[':
		return "[]" + tr.goType(t.elem)
	case 'L':
	default:
		if g, ok := primGo[t.k]; ok {
			return g
		}
		return "any"
	}
	if t.isString() {
		return "string"
	}
	if p, ok := boxes[t.name]; ok {
		return "*" + primGo[p]
	}
	if c := tr.classes[t.name]; c != nil {
		if c.isInterface {
			return c.goName
		}
		return "*" + c.goName
	}
	mt, ok := tr.packs.Types[t.name]
	if !ok || mt.Go == "" {
		return "any"
	}
	return tr.useImports(tr.substTypeArgs(mt.Go, t.args))
}

// substTypeArgs replaces $T0.. in a pack type's Go spelling with the
// Go types of the type arguments (any when absent).
func (tr *translator) substTypeArgs(g string, args []*jtype) string {
	if !strings.Contains(g, "$T") {
		return g
	}
	for i := 9; i >= 0; i-- {
		key := fmt.Sprintf("$T%d", i)
		if !strings.Contains(g, key) {
			continue
		}
		a := "any"
		if i < len(args) {
			a = tr.goType(args[i])
		}
		g = strings.ReplaceAll(g, key, a)
	}
	return g
}

// checkType reports the first unmodelled class a type mentions, or "".
func (tr *translator) checkType(t *jtype) string {
	switch t.k {
	case '[':
		return tr.checkType(t.elem)
	case 'L':
		if t.isString() || t.isObject() {
			return ""
		}
		if _, ok := boxes[t.name]; ok {
			return ""
		}
		if tr.classes[t.name] != nil {
			return ""
		}
		mt, ok := tr.packs.Types[t.name]
		if !ok || mt.Go == "" {
			return t.name
		}
		if strings.Contains(mt.Go, "$T") {
			for _, a := range t.args {
				if bad := tr.checkType(a); bad != "" {
					return bad
				}
			}
		}
	}
	return ""
}

// javaName is a type's external name as the JVM prints it in a
// NullPointerException message: java.lang.Object and java.lang.String
// are shortened.
func javaName(t *jtype) string {
	switch t.k {
	case '[':
		return javaName(t.elem) + "[]"
	case 'L':
		return shortClassName(t.name)
	}
	if n, ok := primJava[t.k]; ok {
		return n
	}
	return "Object"
}

func shortClassName(internal string) string {
	switch internal {
	case "java/lang/Object":
		return "Object"
	case "java/lang/String":
		return "String"
	}
	return strings.ReplaceAll(internal, "/", ".")
}

// descParams splits an erased descriptor into parameter types and the
// result type.
func descTypes(desc string) (params []*jtype, result *jtype) {
	t := parseType(desc)
	if t.k != '(' {
		return nil, tVoid
	}
	return t.args, t.elem
}

// binaryPromote is binary numeric promotion (JLS 5.6.2) on two
// primitive tags.
func binaryPromote(a, b byte) byte {
	switch {
	case a == 'D' || b == 'D':
		return 'D'
	case a == 'F' || b == 'F':
		return 'F'
	case a == 'J' || b == 'J':
		return 'J'
	}
	return 'I'
}

// unaryPromote is unary numeric promotion (JLS 5.6.1).
func unaryPromote(a byte) byte {
	switch a {
	case 'B', 'S', 'C':
		return 'I'
	}
	return a
}

// primOf returns the primitive tag a type has after unboxing, or 0.
func primOf(t *jtype) byte {
	if t.isPrim() {
		return t.k
	}
	if u := t.unboxed(); u != nil {
		return u.k
	}
	return 0
}

// descriptor is the type in JVM descriptor form ("I", "Ljava/lang/String;",
// "[J"). A type variable, wildcard or other generic form is its erasure's
// ("Ljava/lang/Object;").
func (t *jtype) descriptor() string {
	switch t.k {
	case 'L':
		return "L" + t.name + ";"
	case '[':
		if t.elem == nil {
			return "[Ljava/lang/Object;"
		}
		return "[" + t.elem.descriptor()
	case 'Z', 'B', 'S', 'C', 'I', 'J', 'F', 'D', 'V':
		return string(t.k)
	}
	return "Ljava/lang/Object;"
}
