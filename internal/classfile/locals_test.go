// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package classfile

import (
	"encoding/binary"
	"slices"
	"testing"
)

func refTo(t *testing.T, c *Class, method, callee string) Ref {
	t.Helper()
	for _, m := range c.Methods {
		if m.Name != method || m.Code == nil {
			continue
		}
		for _, r := range m.Code.Refs {
			if r.IsInvoke() && r.Member.Name == callee {
				return r
			}
		}
	}
	t.Fatalf("no call to %s in %s", callee, method)
	return Ref{}
}

// A value stored in a local variable is the value read back, until a
// join: what Args and the return allocation know about it follows the
// variable, and what a branch may have changed is not known.
func TestLocalVariablesFollowStraightLineCode(t *testing.T) {
	c := compileOne(t, "L", `class L {
	static void sink(Object o) {}
	static void name(String s) {}
	static void classes(Class<?> c) {}
	static void strings(String[] a) {}
	static void viaLocal() { Object o = new StringBuilder(); sink(o); }
	static void text() { String k = "a.b"; name(k); }
	static void type() { Class<?> k = String.class; classes(k); }
	static void branched(boolean f) { Object o = new StringBuilder(); if (f) o = new StringBuffer(); sink(o); }
	static void laterStore(boolean f) { Object o = new StringBuilder(); sink(o); if (f) o = new StringBuffer(); }
	static Object retLocal() { Object o = new StringBuilder(); return o; }
	static Object retBranched(boolean f) { Object o = new StringBuilder(); if (f) o = new StringBuffer(); return o; }
	static Object retParam(Object p) { Object o = p; return o; }
	static void array() { String[] a = {"x", "y"}; strings(a); }
	static void arrayFilledLater(int i) { String[] a = new String[2]; a[i] = "x"; strings(a); }
}`)
	arg := func(method, callee string) any { return refTo(t, c, method, callee).Args[0] }
	if got, _ := arg("viaLocal", "sink").(NewObject); got.Class != "java/lang/StringBuilder" {
		t.Errorf("an object stored in a local: Args[0] = %v", arg("viaLocal", "sink"))
	}
	if got := arg("text", "name"); got != "a.b" {
		t.Errorf("a string stored in a local: Args[0] = %v", got)
	}
	if got, _ := arg("type", "classes").(ClassConst); got.Name != "java/lang/String" {
		t.Errorf("a class constant stored in a local: Args[0] = %v", arg("type", "classes"))
	}
	if got := arg("branched", "sink"); got != nil {
		t.Errorf("a local assigned on one branch is not known after the join: Args[0] = %v", got)
	}
	if got, _ := arg("laterStore", "sink").(NewObject); got.Class != "java/lang/StringBuilder" {
		t.Errorf("a store after the call does not change what the call saw: Args[0] = %v", arg("laterStore", "sink"))
	}
	alloc := func(method string) string {
		for _, m := range c.Methods {
			if m.Name == method {
				return m.Code.ReturnAllocation
			}
		}
		t.Fatalf("no method %s", method)
		return ""
	}
	if got := alloc("retLocal"); got != "java/lang/StringBuilder" {
		t.Errorf("return of a local: allocation %q", got)
	}
	if got := alloc("retBranched"); got != "" {
		t.Errorf("return of a local that a branch may have changed: allocation %q", got)
	}
	if got := alloc("retParam"); got != "" {
		t.Errorf("return of a parameter: allocation %q", got)
	}
	// Values carry the array as the call saw it.
	if got, _ := refTo(t, c, "array", "strings").Values[0].(Array); !slices.Equal(got.Elems, []any{"x", "y"}) {
		t.Errorf("an array built in place: Values[0] = %v", refTo(t, c, "array", "strings").Values[0])
	}
	if got := refTo(t, c, "arrayFilledLater", "strings").Values[0]; got != nil {
		t.Errorf("an array filled at an unknown index: Values[0] = %v", got)
	}
	if got := refTo(t, c, "array", "strings").Args[0]; got != nil {
		t.Errorf("Args keeps its narrow meaning: an array is not an Args constant, got %v", got)
	}
	if c.Methods[0].Code.Branches {
		t.Errorf("a method with no jump reports Branches")
	}
	for _, m := range c.Methods {
		if m.Name == "branched" && !m.Code.Branches {
			t.Errorf("a method with a jump does not report Branches")
		}
	}
}

// The JDK factories that build the setters' arguments are evaluated
// when every element is known, and are not when one is not.
func TestPureCollectionFactories(t *testing.T) {
	c := compileOne(t, "F", `import java.util.*;
class F {
	enum E { A, B }
	static void take(Object o) {}
	static void list() { take(Arrays.asList("a", "b")); }
	static void of() { take(List.of("a", "b")); }
	static void set() { take(Set.of("a", "b")); }
	static void dup() { take(Set.of("a", "a")); }
	static void enums() { take(EnumSet.of(E.A, E.B, E.A)); }
	static void none() { take(EnumSet.noneOf(E.class)); }
	static void param(String p) { take(Arrays.asList("a", p)); }
	static void copy(Set<E> s) { take(EnumSet.copyOf(s)); }
	static void single() { take(Collections.singletonList("x")); }
}`)
	value := func(method string) any {
		for _, m := range c.Methods {
			if m.Name != method {
				continue
			}
			for _, r := range m.Code.Refs {
				if r.IsInvoke() && r.Member.Name == "take" {
					return r.Values[0]
				}
			}
		}
		t.Fatalf("no call in %s", method)
		return nil
	}
	cases := map[string]any{
		"list":   Collection{Kind: "list", Elems: []any{"a", "b"}},
		"of":     Collection{Kind: "list", Elems: []any{"a", "b"}},
		"set":    Collection{Kind: "set", Elems: []any{"a", "b"}},
		"dup":    nil, // Set.of rejects a duplicate: the call throws
		"enums":  Collection{Kind: "enumset", Elems: []any{StaticField{Owner: "F$E", Name: "A"}, StaticField{Owner: "F$E", Name: "B"}}},
		"none":   Collection{Kind: "enumset"},
		"param":  nil,
		"copy":   nil, // EnumSet.copyOf runs the argument's iterator
		"single": Collection{Kind: "list", Elems: []any{"x"}},
	}
	for method, want := range cases {
		got := value(method)
		if wc, ok := want.(Collection); ok {
			gc, _ := got.(Collection)
			if gc.Kind != wc.Kind || !slices.Equal(gc.Elems, wc.Elems) {
				t.Errorf("%s: %v, want %v", method, got, want)
			}
		} else if got != nil {
			t.Errorf("%s: %v, want unknown", method, got)
		}
	}
}

// classBuilder writes the smallest class file the reader accepts, to
// test bytecode javac never emits and the verifier would reject: the
// reader follows what it sees and must not trust the verifier.
type classBuilder struct {
	pool  [][]byte
	index map[string]int
	desc  string // m's descriptor; "" is ()V
}

func (b *classBuilder) add(key string, entry []byte) int {
	if i, ok := b.index[key]; ok {
		return i
	}
	b.pool = append(b.pool, entry)
	b.index[key] = len(b.pool)
	return len(b.pool)
}

func u2b(n int) []byte { return []byte{byte(n >> 8), byte(n)} }

func (b *classBuilder) utf8(s string) int {
	return b.add("u"+s, append(append([]byte{1}, u2b(len(s))...), s...))
}
func (b *classBuilder) class(name string) int {
	return b.add("c"+name, append([]byte{7}, u2b(b.utf8(name))...))
}
func (b *classBuilder) nameAndType(name, desc string) int {
	return b.add("n"+name+desc, append(append([]byte{12}, u2b(b.utf8(name))...), u2b(b.utf8(desc))...))
}
func (b *classBuilder) method(owner, name, desc string) int {
	return b.add("m"+owner+name+desc, append(append([]byte{10}, u2b(b.class(owner))...), u2b(b.nameAndType(name, desc))...))
}

// build makes class C with one static method m()V (or b.desc) whose
// code is given.
func (b *classBuilder) build(code []byte) []byte {
	mdesc := b.desc
	if mdesc == "" {
		mdesc = "()V"
	}
	this, super := b.class("C"), b.class("java/lang/Object")
	name, desc, codeAttr := b.utf8("m"), b.utf8(mdesc), b.utf8("Code")
	out := []byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 61}
	out = append(out, u2b(len(b.pool)+1)...)
	for _, e := range b.pool {
		out = append(out, e...)
	}
	out = append(out, u2b(0x20)...) // access
	out = append(out, u2b(this)...)
	out = append(out, u2b(super)...)
	out = append(out, 0, 0, 0, 0) // interfaces, fields
	out = append(out, 0, 1)       // one method
	body := append(u2b(4), u2b(8)...)
	body = binary.BigEndian.AppendUint32(body, uint32(len(code)))
	body = append(body, code...)
	body = append(body, 0, 0, 0, 0) // exception table, attributes
	out = append(out, u2b(0x9)...)
	out = append(out, u2b(name)...)
	out = append(out, u2b(desc)...)
	out = append(out, 0, 1)
	out = append(out, u2b(codeAttr)...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
	out = append(out, body...)
	out = append(out, 0, 0) // class attributes
	return out
}

// A reference held in a local variable is forgotten when anything
// overwrites the slot, however: a verifier would reject a read of such a
// slot, but the reader does not run one.
func TestLocalVariableIsForgottenWhenOverwritten(t *testing.T) {
	const (
		newOp, invokestatic, ret = 0xbb, 0xb8, 0xb1
		astore1, astore2         = 0x4c, 0x4d
		aload1, aload2           = 0x2b, 0x2c
		iconst1, istore1         = 0x04, 0x3c
		istore2, aconstNull      = 0x3d, 0x01
		lconst0, lstore1         = 0x09, 0x40
		jsr                      = 0xa8
	)
	cases := []struct {
		name  string
		code  func(class, sink int) []byte
		known bool
	}{
		{"kept", func(class, sink int) []byte {
			return append([]byte{newOp, byte(class >> 8), byte(class), astore1, aload1, invokestatic, byte(sink >> 8), byte(sink)}, ret)
		}, true},
		{"overwritten by an int", func(class, sink int) []byte {
			return append([]byte{newOp, byte(class >> 8), byte(class), astore1, iconst1, istore1, aload1, invokestatic, byte(sink >> 8), byte(sink)}, ret)
		}, false},
		{"kept past an int stored in the slot before", func(class, sink int) []byte {
			// istore_1 takes slot 1 only.
			return append([]byte{newOp, byte(class >> 8), byte(class), astore2, iconst1, istore1, aload2, invokestatic, byte(sink >> 8), byte(sink)}, ret)
		}, true},
		{"kept past a reference stored in the slot before", func(class, sink int) []byte {
			return append([]byte{newOp, byte(class >> 8), byte(class), astore2, aconstNull, astore1, aload2, invokestatic, byte(sink >> 8), byte(sink)}, ret)
		}, true},
		{"kept past an int stored in the slot after", func(class, sink int) []byte {
			return append([]byte{newOp, byte(class >> 8), byte(class), astore1, iconst1, istore2, aload1, invokestatic, byte(sink >> 8), byte(sink)}, ret)
		}, true},
		{"covered by a long stored in the slot before", func(class, sink int) []byte {
			// lstore_1 takes slots 1 and 2.
			return append([]byte{newOp, byte(class >> 8), byte(class), astore2, lconst0, lstore1, aload2, invokestatic, byte(sink >> 8), byte(sink)}, ret)
		}, false},
		{"after a subroutine call", func(class, sink int) []byte {
			// The subroutine at pc 12 stores null in slot 1 and returns to
			// the instruction after the jsr, which no jump targets.
			return []byte{newOp, byte(class >> 8), byte(class), astore1, jsr, 0, 8, aload1, invokestatic, byte(sink >> 8), byte(sink), ret,
				astore2, 0x01, astore1, 0xa9, 2}
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := &classBuilder{index: map[string]int{}}
			sink := b.method("C", "sink", "(Ljava/lang/Object;)V")
			class := b.class("java/lang/StringBuilder")
			c, err := Parse(b.build(tc.code(class, sink)))
			if err != nil {
				t.Fatal(err)
			}
			code := c.Methods[0].Code
			if code.Err != nil {
				t.Fatal(code.Err)
			}
			var got any
			for _, r := range code.Refs {
				if r.IsInvoke() {
					got = r.Args[0]
				}
			}
			if _, known := got.(NewObject); known != tc.known {
				t.Errorf("Args[0] = %v, known should be %v", got, tc.known)
			}
		})
	}
}

// ArgTypes: an argument's class as far as the method shows it, through
// parameters (wherever their slot is never stored to), array elements,
// casts and locals; an exact class (an allocation, a string constant)
// is not replaced by a cast's.
func TestArgTypes(t *testing.T) {
	c := compileOne(t, "A", `class A {
	static void sink(Object o) {}
	static void probe(Object o) {}
	static void param(java.util.Date d) { probe(d); }
	static void wideFirst(long x, double y, java.util.Date d) { probe(d); }
	static void paramAfterJoin(java.util.Date d, boolean f) { if (f) sink(null); probe(d); }
	static void reassigned(java.util.Date d, boolean f) { if (f) d = new java.sql.Date(0); probe(d); }
	void self() { probe(this); }
	static void element(java.util.Date[] a) { probe(a[0]); }
	static void elementOfNew() { java.util.Date[] a = new java.util.Date[1]; probe(a[0]); }
	static void cast(Comparable<?> c) { probe((java.util.Date) c); }
	static void exactNotWidened() { Object o = "s"; probe((CharSequence) o); }
	static void erased(java.util.List<java.util.Date> l) { probe(l.get(0)); }
	static void intAfter(java.util.Date d) { int n = 0; probe(d); }
	static void nullAfter(java.util.Date d) { Object o = null; probe(d); }
	static void longAfter(java.util.Date d) { long n = 0; probe(d); }
	static void inHandler(java.util.Date d) { try { Integer.parseInt("1"); } catch (RuntimeException e) { probe(d); } }
}`)
	cases := map[string]string{
		"param":           "java/util/Date",
		"wideFirst":       "java/util/Date",
		"paramAfterJoin":  "java/util/Date",
		"reassigned":      "", // the slot is stored to: not known after the join
		"self":            "A",
		"element":         "java/util/Date",
		"elementOfNew":    "java/util/Date",
		"cast":            "java/util/Date",
		"exactNotWidened": "java/lang/String",
		"erased":          "", // List.get is declared Object
		// A store to the slot after a parameter keeps it.
		"intAfter":  "java/util/Date",
		"nullAfter": "java/util/Date",
		"longAfter": "java/util/Date",
		"inHandler": "java/util/Date",
	}
	for method, want := range cases {
		r := refTo(t, c, method, "probe")
		if len(r.ArgTypes) != 1 || r.ArgTypes[0] != want {
			t.Errorf("%s: ArgTypes = %q, want %q", method, r.ArgTypes, want)
		}
	}
}

// A parameter's class is known only while its slot holds it: a store to
// the slot, or a long or double stored in the slot before (which spans
// it), ends that, though javac never emits either.
func TestParameterClassEndsWithAStoreToItsSlot(t *testing.T) {
	const (
		invokestatic, ret = 0xb8, 0xb1
		aload2            = 0x2c
		lconst0, lstore1  = 0x09, 0x40
		iconst1, istore2  = 0x04, 0x3d
		gotoOp            = 0xa7
	)
	cases := []struct {
		name string
		code func(sink int) []byte
		want string
	}{
		{"held", func(sink int) []byte { return []byte{aload2, invokestatic, byte(sink >> 8), byte(sink), ret} }, "java/util/Date"},
		{"overwritten by an int", func(sink int) []byte {
			return []byte{iconst1, istore2, aload2, invokestatic, byte(sink >> 8), byte(sink), ret}
		}, ""},
		{"covered by a long stored in the slot before", func(sink int) []byte {
			return []byte{lconst0, lstore1, aload2, invokestatic, byte(sink >> 8), byte(sink), ret}
		}, ""},
		// After a join only the prescan of stores knows the slot changed.
		{"overwritten before a join", func(sink int) []byte {
			return []byte{iconst1, istore2, gotoOp, 0, 3, aload2, invokestatic, byte(sink >> 8), byte(sink), ret}
		}, ""},
		{"covered by a long before a join", func(sink int) []byte {
			return []byte{lconst0, lstore1, gotoOp, 0, 3, aload2, invokestatic, byte(sink >> 8), byte(sink), ret}
		}, ""},
		{"held across a join", func(sink int) []byte {
			return []byte{gotoOp, 0, 3, aload2, invokestatic, byte(sink >> 8), byte(sink), ret}
		}, "java/util/Date"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// m(JLjava/util/Date;)V: the long takes slots 0 and 1, the Date 2.
			b := &classBuilder{index: map[string]int{}, desc: "(JLjava/util/Date;)V"}
			sink := b.method("C", "sink", "(Ljava/lang/Object;)V")
			c, err := Parse(b.build(tc.code(sink)))
			if err != nil {
				t.Fatal(err)
			}
			code := c.Methods[0].Code
			if code.Err != nil {
				t.Fatal(code.Err)
			}
			for _, r := range code.Refs {
				if r.IsInvoke() && (len(r.ArgTypes) != 1 || r.ArgTypes[0] != tc.want) {
					t.Errorf("ArgTypes = %q, want %q", r.ArgTypes, tc.want)
				}
			}
		})
	}
}
