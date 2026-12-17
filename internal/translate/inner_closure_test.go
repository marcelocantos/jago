// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/packs"
)

// TestInnerMemberConstructorsInRequest checks a request that names
// methods the way the closure analysis does, from bytecode: the
// constructor of a member (non-static) class carries the enclosing
// instance as its first parameter there, <init>(LMain;)V, where the
// source's is <init>(). Both are the same method. Before the fix the
// constructors counted as outside the request, so every caller of
// "new Doubler()" was tainted: three PetClinic REST operations
// (GET /api/visits, GET /api/visits/{visitId}, PUT /api/visits/{visitId})
// stayed on Java because JdbcVisitRepositoryImpl builds its row mapper
// from an inner class.
func TestInnerMemberConstructorsInRequest(t *testing.T) {
	const pkg = "cases/inner_member_closure/"
	work := t.TempDir()
	m := exportCorpus(t, work, []string{"inner_member_closure"})
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	requested := []string{
		"Main.<init>()V",
		"Main.run()I",
		"Main.main([Ljava/lang/String;)V",
		// What the closure analysis names, from the class files.
		"Main$Doubler.<init>(Lcases/inner_member_closure/Main;)V",
		"Main$Doubler.apply(I)I",
		"Main$Nested.<init>(Lcases/inner_member_closure/Main;)V",
		"Main$Nested$Deep.<init>(Lcases/inner_member_closure/Main$Nested;)V",
		"Main$Nested$Deep.apply(I)I",
	}
	var methods []string
	for _, k := range requested {
		methods = append(methods, pkg+k)
	}
	res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, "cases/inner_member_closure"), Methods: methods})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.NotEmitted) != 0 || len(res.Tainted) != 0 {
		t.Errorf("NotEmitted %v, Tainted %v: want none (a constructor of a member class named with its enclosing instance is a requested method)", short(res.NotEmitted, "cases/inner_member_closure"), short(res.Tainted, "cases/inner_member_closure"))
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic: %s", d.String())
	}
	for _, k := range []string{
		"Main$Doubler.<init>()V",
		"Main$Nested.<init>()V",
		"Main$Nested$Deep.<init>()V",
	} {
		if s, ok := res.Symbols.Methods[pkg+k]; !ok || s.Stub {
			t.Errorf("%s: want a translated constructor, got %+v (present %v)", k, s, ok)
		}
	}
	if !strings.Contains(strings.Join(methods, " "), "Main$Doubler.<init>(L") {
		t.Fatal("the request must carry the bytecode form")
	}
}
