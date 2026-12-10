// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/packs"
)

// translateCases translates the named cases, each as its own request.
func translateCases(t *testing.T, names ...string) map[string]*Result {
	t.Helper()
	work := t.TempDir()
	m := exportCorpus(t, work, names)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	out := map[string]*Result{}
	for _, name := range names {
		res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, Classes: classesOf(m, "cases/"+name)})
		if err != nil {
			t.Fatal(err)
		}
		out[name] = res
	}
	return out
}

// short strips the case's package from method keys.
func short(keys []string, pkg string) []string {
	var out []string
	for _, k := range keys {
		out = append(out, strings.TrimPrefix(k, pkg+"/"))
	}
	sort.Strings(out)
	return out
}

// TestStubsAndTaint checks what the translator reports for methods it
// refuses: each is a stub in NotEmitted, a method that calls one is
// in Tainted, and the rest are translated.
func TestStubsAndTaint(t *testing.T) {
	res := translateCases(t, "diagnosed")["diagnosed"]
	const pkg = "cases/diagnosed"
	wantStubs := []string{
		"Main.arrayCovariance([Ljava/lang/String;)[Ljava/lang/Object;",
		"Main.callsGenericArray()Ljava/lang/String;",
		"Main.deconstruction(Ljava/lang/Object;)I",
		"Main.parallel(Ljava/util/List;)I",
		"Main.reflection(Ljava/lang/Object;)Ljava/lang/String;",
		"Main.stringIdentity(Ljava/lang/String;Ljava/lang/String;)Z",
		"Main.stringIdentityNot(Ljava/lang/String;Ljava/lang/String;)Z",
		"Main.unmodelledMember()I",
		"Main.unmodelledStatic()J",
	}
	if got := short(res.NotEmitted, pkg); strings.Join(got, "\n") != strings.Join(wantStubs, "\n") {
		t.Errorf("NotEmitted:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantStubs, "\n"))
	}
	if got := short(res.Tainted, pkg); len(got) != 1 || got[0] != "Main.tainted()I" {
		t.Errorf("Tainted = %v, want only Main.tainted()I", got)
	}
	for _, k := range wantStubs {
		if s, ok := res.Symbols.Methods[pkg+"/"+k]; !ok || !s.Stub {
			t.Errorf("%s: not marked as a stub (%+v)", k, s)
		}
	}
	for _, k := range []string{"Main.fine(Ljava/lang/String;)Ljava/lang/String;", "Main.main([Ljava/lang/String;)V", "Main.genericArray([Ljava/lang/Object;)Ljava/lang/Object;"} {
		if s, ok := res.Symbols.Methods[pkg+"/"+k]; !ok || s.Stub {
			t.Errorf("%s: want a translated method, got %+v (present %v)", k, s, ok)
		}
	}
	for _, d := range res.Diagnostics {
		if d.File == "" || d.Line == 0 || d.Kind == "" || d.Message == "" || d.Method == "" {
			t.Errorf("diagnostic lacks file, line, kind, message or method: %+v", d)
		}
	}
}

// TestThreadTokenErasure checks the fixed point: a method takes the
// token only when it can reach a member that needs it, and every
// implementation of a virtual method agrees.
func TestThreadTokenErasure(t *testing.T) {
	res := translateCases(t, "thread_token")["thread_token"]
	const pkg = "cases/thread_token/"
	want := map[string]bool{
		"Main.untouched(II)I":                                 false,
		"Main.direct(Ljava/lang/String;)Ljava/lang/String;":   true,
		"Main.indirect(Ljava/lang/String;)Ljava/lang/String;": true,
		"Main$Service.pure(I)I":                               false,
		"Main$Service.twice(Ljava/lang/String;)V":             true,
		"Main$Audited.handle(Ljava/lang/String;)V":            true,
		// Silent.handle does not need the token, but Audited.handle
		// does and they are one virtual method.
		"Main$Silent.handle(Ljava/lang/String;)V":                  true,
		"Main$Recording.run(Ljava/lang/String;)Ljava/lang/String;": true,
		"Main$Quiet.run(Ljava/lang/String;)Ljava/lang/String;":     true,
		"Main$Pure.size(Ljava/lang/String;)I":                      false,
		"Main.viaLambda()V":                                        true,
	}
	for k, thread := range want {
		s, ok := res.Symbols.Methods[pkg+k]
		if !ok {
			t.Errorf("%s: not among the emitted methods", k)
			continue
		}
		if s.Thread != thread {
			t.Errorf("%s: Thread = %v, want %v", k, s.Thread, thread)
		}
	}
}
