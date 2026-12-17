// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

// TestModelledInterfaceWithOwnMembersIsNotFunctional: Spring Data's Page
// extends Streamable, which extends java.util.function.Supplier, whose
// get() is a pack functional method. Page declares getContent, getNumber
// and more of its own, so it is not a functional interface. Treating it
// as one made every conversion of a PageImpl to a Page fail ("a
// conversion from PageImpl to Page"), which kept GET /api/v2/owners and
// /api/v2/pets from generating.
func TestModelledInterfaceWithOwnMembersIsNotFunctional(t *testing.T) {
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	const page = "org/springframework/data/domain/Page"
	tr := &translator{
		packs:    pm,
		samCache: map[string]*samInfo{},
		supCache: map[string][]string{
			// The class files' own supertypes, as supersOf reads them
			// for a type in a dependency jar.
			page: {"org/springframework/data/util/Streamable"},
			"org/springframework/data/util/Streamable": {"java/lang/Iterable", "java/util/function/Supplier"},
			"java/lang/Iterable":                       nil,
			"java/util/function/Supplier":              nil,
			"java/util/function/UnaryOperator":         {"java/util/function/Function"},
			"java/util/function/BinaryOperator":        {"java/util/function/BiFunction"},
			"java/util/function/Function":              nil,
			"java/util/function/BiFunction":            nil,
		},
	}
	if tr.samOf(page) != nil {
		t.Fatalf("Page is treated as functional through %s", tr.samOf(page).owner)
	}
	if got := tr.repOf(&jtype{k: 'L', name: page}); got != rNamed {
		t.Fatalf("Page is represented as %d, want rNamed (%d)", got, rNamed)
	}
	// The Go func types the packs model as functional interfaces stay so,
	// those that only add statics to an inherited functional method too
	// (UnaryOperator.identity, BinaryOperator.minBy).
	for _, n := range []string{"java/util/function/Supplier", "java/util/function/UnaryOperator", "java/util/function/BinaryOperator"} {
		if tr.samOf(n) == nil {
			t.Fatalf("%s is no longer functional", n)
		}
	}
}

// TestInnerClassConstructorIsWantedByItsClassFileKey: the closure names
// a member inner class's constructor by its class-file descriptor, which
// begins with the enclosing instance; the translator's own key does not.
// A mismatch left the constructor outside the converted closure, so every
// method that built the inner class (DELETE /api/visits/{id} through
// JdbcVisitRepositoryImpl.findById) reached a stub.
func TestInnerClassConstructorIsWantedByItsClassFileKey(t *testing.T) {
	outer := &classInfo{name: "a/Outer"}
	inner := &classInfo{name: "a/Outer$Inner", outer: outer, hasOuter: true}
	ctor := &methodInfo{class: inner, name: "<init>", desc: "()V", isCtor: true}
	tr := &translator{want: map[string]bool{"a/Outer$Inner.<init>(La/Outer;)V": true}}
	if !tr.wanted(ctor) {
		t.Fatal("the inner class's constructor is outside the closure that names it")
	}
	other := &methodInfo{class: inner, name: "<init>", desc: "(I)V", isCtor: true}
	if tr.wanted(other) {
		t.Fatal("a constructor the closure does not name is wanted")
	}
	static := &classInfo{name: "a/Outer$Nested", outer: outer}
	if tr.wanted(&methodInfo{class: static, name: "<init>", desc: "()V", isCtor: true}) {
		t.Fatal("a static nested class's constructor was matched by the inner-class key")
	}
}

// TestStreamableDescendantsAreNotFunctional: Spring Data's Streamable
// extends Supplier, and Sort (a class), Slice and Page (interfaces with
// abstract methods of their own) extend it, so the Supplier's get() must
// not make any of them a functional interface. Streamable itself, which
// declares nothing abstract, stays one, as in Java. The class files are
// what decide this, so the test gives them.
func TestStreamableDescendantsAreNotFunctional(t *testing.T) {
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	const (
		sort      = "org/springframework/data/domain/Sort"
		slice     = "org/springframework/data/domain/Slice"
		page      = "org/springframework/data/domain/Page"
		streamabl = "org/springframework/data/util/Streamable"
	)
	iface := uint16(classfile.AccInterface | classfile.AccAbstract | 0x0001)
	abstract := func(name, desc string) *classfile.Member {
		return &classfile.Member{Access: 0x0001 | classfile.AccAbstract, Name: name, Descriptor: desc}
	}
	def := func(name, desc string) *classfile.Member {
		return &classfile.Member{Access: 0x0001, Name: name, Descriptor: desc}
	}
	static := func(name, desc string) *classfile.Member {
		return &classfile.Member{Access: 0x0001 | classfile.AccStatic, Name: name, Descriptor: desc}
	}
	app := &appjar.App{Classes: map[string]*appjar.Entry{
		sort: {Class: &classfile.Class{Name: sort, Access: 0x0001, Super: "java/lang/Object", Interfaces: []string{streamabl}}},
		slice: {Class: &classfile.Class{Name: slice, Access: iface, Super: "java/lang/Object", Interfaces: []string{streamabl},
			Methods: []*classfile.Member{abstract("getNumber", "()I"), abstract("hasNext", "()Z"), static("x", "()V")}}},
		page: {Class: &classfile.Class{Name: page, Access: iface, Super: "java/lang/Object", Interfaces: []string{slice},
			Methods: []*classfile.Member{abstract("getTotalPages", "()I"), def("map", "()V")}}},
		streamabl: {Class: &classfile.Class{Name: streamabl, Access: iface, Super: "java/lang/Object", Interfaces: []string{"java/lang/Iterable", "java/util/function/Supplier"},
			Methods: []*classfile.Member{def("stream", "()Ljava/util/stream/Stream;"), static("of", "()V")}}},
	}}
	tr := &translator{packs: pm, m: &model.Model{App: app}, samCache: map[string]*samInfo{}, supCache: map[string][]string{}}
	for _, n := range []string{sort, slice, page} {
		if s := tr.samOf(n); s != nil {
			t.Errorf("%s is treated as functional through %s", n, s.owner)
		}
	}
	if tr.samOf(streamabl) == nil {
		t.Error("Streamable, which adds nothing abstract to Supplier, is no longer functional")
	}
}
