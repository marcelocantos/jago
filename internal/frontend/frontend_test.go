// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"os"
	"path/filepath"
	"testing"
)

// TestAnnotationProcessorsAreApplied checks that the exported trees
// are the ones javac holds after annotation processing: Lombok's
// generated members are in the class it rewrote, and the class
// MapStruct generated is exported with resolved calls into Lombok's
// builder.
//
// The processors are third-party jars; `make frontend-apt-test`
// downloads them into a scratch directory and sets JAGO_APT_LIBS.
// Without that variable the test fails rather than passing unrun,
// unless JAGO_SKIP_APT=1 says the caller knows.
func TestAnnotationProcessorsAreApplied(t *testing.T) {
	libs := os.Getenv("JAGO_APT_LIBS")
	if libs == "" {
		if os.Getenv("JAGO_SKIP_APT") == "1" {
			t.Skip("JAGO_SKIP_APT=1")
		}
		t.Fatal("JAGO_APT_LIBS is not set: run `make frontend-apt-test`")
	}
	jars, err := filepath.Glob(filepath.Join(libs, "*.jar"))
	if err != nil || len(jars) < 3 {
		t.Fatalf("expected lombok, mapstruct and mapstruct-processor jars in %s", libs)
	}
	tmp := t.TempDir()
	sum, err := Export(&Args{SourceRoots: []string{"testdata/apt"}, Classpath: jars, OutDir: filepath.Join(tmp, "trees"), WorkDir: tmp})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Unresolved) != 0 || sum.Expressions != sum.ExpressionsTyped || sum.Calls != sum.CallsResolved {
		t.Fatalf("unresolved: %+v", sum)
	}
	units, err := Load(filepath.Join(tmp, "trees"))
	if err != nil {
		t.Fatal(err)
	}
	members := map[string]map[string]bool{}
	for _, u := range units {
		members[u.Class] = map[string]bool{}
		for _, m := range u.Tree.Children("members") {
			if m.Sym != nil {
				members[u.Class][m.Sym.Name+m.Sym.Desc] = true
			}
		}
	}
	for _, want := range []string{"getName()Ljava/lang/String;", "setAge(I)V", "equals(Ljava/lang/Object;)Z", "hashCode()I", "<init>(Ljava/lang/String;I)V"} {
		if !members["demo/Person"][want] {
			t.Errorf("Lombok member %s missing from demo/Person: %v", want, members["demo/Person"])
		}
	}
	if !members["demo/PersonMapperImpl"]["toDto(Ldemo/Person;)Ldemo/PersonDto;"] {
		t.Errorf("the class MapStruct generated was not exported: %v", members)
	}
	// The generated mapper calls Lombok's generated builder: both
	// processors ran before attribution.
	var impl *Unit
	for _, u := range units {
		if u.Class == "demo/PersonMapperImpl" {
			impl = u
		}
	}
	calls := map[string]bool{}
	impl.Tree.Walk(func(n *Node) bool {
		if n.Kind == "METHOD_INVOCATION" {
			if sel := n.Child("methodSelect"); sel != nil && sel.Sym != nil {
				calls[sel.Sym.Owner+"."+sel.Sym.Name] = true
			}
		}
		return true
	})
	for _, want := range []string{"demo/PersonDto.builder", "demo/PersonDto$PersonDtoBuilder.build", "demo/Person.getName"} {
		if !calls[want] {
			t.Errorf("MapStruct's generated code should call %s; calls: %v", want, calls)
		}
	}
}
