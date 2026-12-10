// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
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
		res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, "cases/"+name)})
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

// TestGoCheckStubs checks the translator's check of its own output: the
// Go that three wrong model entries expand to either does not
// type-check or does not parse, and each method that uses one is a stub
// naming the Java method, its callers are tainted, and every other
// method of the file (a neighbour, an inner class's) is translated.
func TestGoCheckStubs(t *testing.T) {
	work := t.TempDir()
	m := exportCorpus(t, work, []string{"go_check_probe"})
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, "cases/go_check_probe")})
	if err != nil {
		t.Fatal(err)
	}
	const pkg = "cases/go_check_probe"
	wantStubs := []string{
		"Main$Inner.missingToo()I",
		"Main.inLambda()Ljava/util/function/IntSupplier;",
		"Main.missing()I",
		"Main.unparsable()I",
		"Main.wrong()Ljava/lang/String;",
	}
	if got := short(res.NotEmitted, pkg); strings.Join(got, "\n") != strings.Join(wantStubs, "\n") {
		t.Errorf("NotEmitted:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantStubs, "\n"))
	}
	if got := short(res.Tainted, pkg); len(got) != 1 || got[0] != "Main.callsMissing()I" {
		t.Errorf("Tainted = %v, want only Main.callsMissing()I", got)
	}
	for _, k := range []string{"Main.fine(I)I", "Main.alsoFine(I)I", "Main$Inner.fineToo()I", "Main.main([Ljava/lang/String;)V"} {
		if s, ok := res.Symbols.Methods[pkg+"/"+k]; !ok || s.Stub {
			t.Errorf("%s: want a translated method, got %+v (present %v)", k, s, ok)
		}
	}
	for _, d := range res.Diagnostics {
		if d.Kind != "internal" || !strings.HasSuffix(d.File, "Main.java") || d.Line == 0 || d.Method == "" {
			t.Errorf("diagnostic lacks the Java file, line or method: %+v", d)
		}
	}
	if len(res.Diagnostics) != len(wantStubs) {
		t.Errorf("%d diagnostics, want %d: %v", len(res.Diagnostics), len(wantStubs), res.Diagnostics)
	}
}

// TestSymbolsFields checks Symbols.Classes[...].Fields and Embed against
// the Go the translator emitted: the struct's declared fields in order,
// their Go types, the embedded type, and the package variables of the
// static fields.
func TestSymbolsFields(t *testing.T) {
	cases := []string{"basics_classes", "inheritance", "static_init", "records", "enums", "generics", "inner_classes_more", "nested_classes", "init_order", "iface_members", "strings_utf16"}
	results := translateCases(t, cases...)
	for _, name := range cases {
		res := results[name]
		for class, cs := range res.Symbols.Classes {
			if cs.Interface {
				if cs.Embed != "" {
					t.Errorf("%s: interface with Embed %q", class, cs.Embed)
				}
				continue
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, cs.File, res.Files[cs.File], 0)
			if err != nil {
				t.Fatal(err)
			}
			typeName := strings.TrimPrefix(cs.GoType, "*")
			var st *ast.StructType
			for _, d := range f.Decls {
				if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
					for _, sp := range g.Specs {
						if ts := sp.(*ast.TypeSpec); ts.Name.Name == typeName {
							st, _ = ts.Type.(*ast.StructType)
						}
					}
				}
			}
			if st == nil {
				t.Errorf("%s: no struct %s in %s", class, typeName, cs.File)
				continue
			}
			var embedded string
			var declared []string
			hidden := func(n string) bool {
				return n == "outer_" || n == "th_" || strings.HasPrefix(n, "cap_")
			}
			for _, fl := range st.Fields.List {
				var tb strings.Builder
				printer.Fprint(&tb, fset, fl.Type)
				if len(fl.Names) == 0 {
					if embedded == "" {
						embedded = tb.String()
					}
					continue
				}
				for _, n := range fl.Names {
					if !hidden(n.Name) {
						declared = append(declared, n.Name+" "+tb.String())
					}
				}
			}
			if cs.Embed != embedded {
				t.Errorf("%s: Embed %q, struct embeds %q", class, cs.Embed, embedded)
			}
			var want []string
			for _, fs := range cs.Fields {
				if !fs.Static {
					want = append(want, fs.GoName+" "+fs.GoType)
				}
			}
			if strings.Join(want, ";") != strings.Join(declared, ";") {
				t.Errorf("%s: instance fields %v, struct has %v", class, want, declared)
			}
			for _, fs := range cs.Fields {
				if !fs.Static {
					continue
				}
				found := false
				for _, d := range f.Decls {
					if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR {
						for _, sp := range g.Specs {
							for _, n := range sp.(*ast.ValueSpec).Names {
								if n.Name == fs.GoName {
									found = true
								}
							}
						}
					}
				}
				if !found {
					t.Errorf("%s: static field %s: no package variable %s", class, fs.Name, fs.GoName)
				}
				if fs.Ref != "" && !strings.Contains(string(res.Files[cs.File]), "func "+fs.Ref+"()") {
					t.Errorf("%s: static field %s: no function %s", class, fs.Name, fs.Ref)
				}
			}
		}
	}
}
