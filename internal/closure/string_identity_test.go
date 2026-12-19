// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
)

func identityWalker(t *testing.T) *walker {
	t.Helper()
	catalog, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return &walker{a: New(app, catalog, model), seenM: map[string]bool{}, seenC: map[string]bool{}, seenB: map[string]bool{}}
}

func identityBlockers(w *walker) string {
	var names []string
	for _, b := range w.blockers {
		names = append(names, b.Name)
	}
	return strings.Join(names, "\n")
}

// stringIdentity decides from known types and from constants that sit
// on the stack. Unknown types after a join, and a literal carried
// through a local, are left alone or refused to match the translator
// (🎯T47 review).
func TestStringIdentityRefs(t *testing.T) {
	ref := func(types []string, args []any, local []bool) *classfile.Ref {
		return &classfile.Ref{Op: classfile.OpIfacmpne, ArgTypes: types, Args: args, Values: args, ArgLocal: local}
	}
	cases := []struct {
		name string
		r    *classfile.Ref
		want string
	}{
		{"null and a String", ref([]string{"", "java/lang/String"}, []any{classfile.Null{}, nil}, []bool{false, true}), ""},
		{"two interned constants on the stack", ref([]string{"java/lang/String", "java/lang/String"}, []any{"a", "a"}, []bool{false, false}), ""},
		{"interned against computed", ref([]string{"java/lang/String", "java/lang/String"}, []any{"a", nil}, []bool{false, true}), "== on String values"},
		{"a literal carried through a local", ref([]string{"java/lang/String", "java/lang/String"}, []any{"a", "a"}, []bool{true, false}), "== on String values"},
		{"two unknown types after a join", ref([]string{"", ""}, []any{nil, nil}, []bool{true, true}), ""},
		{"two application-class locals", ref([]string{"sample/Node", "sample/Node"}, []any{nil, nil}, []bool{true, true}), ""},
		{"two String parameters", ref([]string{"java/lang/String", "java/lang/String"}, []any{nil, nil}, []bool{true, true}), "== on String values"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := identityWalker(t)
			w.stringIdentity(tc.r, sweep.Where{Class: "sample/Walk"})
			got := identityBlockers(w)
			if tc.want == "" && got != "" {
				t.Errorf("want no blocker, got %s", got)
			}
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Errorf("want a blocker naming %q, got %q", tc.want, got)
			}
		})
	}
}

// Two application-class locals compared after a loop are not a String
// ==: the join forgets their types, and "" is not a String (B1).
func TestStringIdentityIgnoresUnknownLocalsAfterALoop(t *testing.T) {
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "Walk.java")
	body := `package sample;
public class Walk {
    static class Node { Node next; }
    public static boolean walk(Node head, Node stop) {
        Node a = head, b = stop;
        while (a != b) { a = a.next; }
        return a == b;
    }
}`
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := child.Command(javac, "-proc:none", "-g:none", "-d", dir, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	app, err := appjar.Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := New(app, catalog, model).AnalyzeRoots("walk", []Root{{Class: "sample/Walk", Method: "walk(Lsample/Walk$Node;Lsample/Walk$Node;)Z"}})
	if len(got.Methods) == 0 {
		t.Fatalf("walk was not analysed: %+v", got)
	}
	for _, b := range got.Blockers {
		if strings.Contains(b.Name, "String values") {
			t.Fatalf("list traversal refused as String ==: %v", got.Blockers)
		}
	}
}
