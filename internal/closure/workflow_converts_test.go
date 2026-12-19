// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
)

// TestWorkflowConvertsOperandTypes holds both shapes of an implicit
// toString in workflow code to the operand's class. javac 9 to 18
// (before JDK-8273914, which 17u later took) passes each concatenated
// operand to the invokedynamic site with its static type; current
// javac converts it first through String.valueOf(Object), whose
// operand class only the bytecode reader's ArgTypes knows. No local
// javac emits the first shape, so its site is built here; jago try's
// cases (cmd/jago) hold the second against compiled code.
// TestOnlyNewTimerReturnsAPromise locks the exemption that lets
// workflow code call Promise.get. The exemption is sound only while
// newTimer is the only modelled member that returns a Promise: get on
// any other value would be a Promise the closure still refuses.
func TestOnlyNewTimerReturnsAPromise(t *testing.T) {
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	const (
		promise = "Lio/temporal/workflow/Promise;"
		want    = "io/temporal/workflow/Workflow.newTimer(Ljava/time/Duration;)Lio/temporal/workflow/Promise;"
	)
	var got []string
	for name, typ := range model.Types {
		for desc := range typ.Members {
			i := strings.LastIndex(desc, ")")
			if i < 0 || !strings.HasPrefix(desc[i+1:], promise) {
				continue
			}
			got = append(got, name+"."+desc)
		}
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("modelled members returning Promise: %v, want only %s", got, want)
	}
	if why := workflowTemporalRefusal("io/temporal/workflow/Promise", "get"); why != "" {
		t.Fatalf("Promise.get refused: %s", why)
	}
	if why := workflowTemporalRefusal("io/temporal/workflow/Promise", "isCompleted"); why == "" {
		t.Fatal("Promise.isCompleted is allowed")
	}
}

func TestWorkflowConvertsOperandTypes(t *testing.T) {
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
	a := New(app, catalog, model)
	concat := &classfile.Class{Bootstrap: []classfile.BootstrapMethod{{Handle: classfile.MethodHandle{Kind: 6, Ref: classfile.MemberRef{
		Owner: "java/lang/invoke/StringConcatFactory", Name: "makeConcatWithConstants"}}}}}
	other := &classfile.Class{Bootstrap: []classfile.BootstrapMethod{{Handle: classfile.MethodHandle{Kind: 6, Ref: classfile.MemberRef{
		Owner: "java/lang/invoke/LambdaMetafactory", Name: "metafactory"}}}}}
	site := func(desc string, types ...string) *classfile.Ref {
		return &classfile.Ref{Dynamic: &classfile.Dynamic{Name: "makeConcatWithConstants", Descriptor: desc}, ArgTypes: types}
	}
	valueOf := func(argType string) *classfile.Ref {
		return &classfile.Ref{Op: classfile.OpInvokestatic, Member: classfile.MemberRef{Owner: "java/lang/String", Name: "valueOf",
			Descriptor: "(Ljava/lang/Object;)Ljava/lang/String;"}, ArgTypes: []string{argType}}
	}
	const dateRefusal = "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"
	const objectRefusal = "java/lang/Object.toString()Ljava/lang/String; in workflow code"
	cases := []struct {
		name string
		c    *classfile.Class
		r    *classfile.Ref
		want string // "" when the conversion is allowed
	}{
		{"a typed Date operand", concat, site("(Ljava/lang/String;Ljava/util/Date;)Ljava/lang/String;", "", ""), dateRefusal},
		{"a typed array operand", concat, site("(Ljava/lang/String;[I)Ljava/lang/String;", "", ""), objectRefusal},
		{"an Object operand known to be a Date", concat, site("(Ljava/lang/Object;)Ljava/lang/String;", "java/util/Date"), dateRefusal},
		{"strings, numbers and a Duration", concat, site("(Ljava/lang/String;IJZLjava/time/Duration;)Ljava/lang/String;"), ""},
		{"an Object operand of unknown class", concat, site("(Ljava/lang/Object;)Ljava/lang/String;", ""), ""},
		{"another bootstrap", other, site("(Ljava/util/Date;)Ljava/lang/String;", ""), ""},
		{"String.valueOf of a Date", nil, valueOf("java/util/Date"), dateRefusal},
		{"String.valueOf of an Object", nil, valueOf("java/lang/Object"), objectRefusal},
		{"String.valueOf of an Integer", nil, valueOf("java/lang/Integer"), ""},
		{"String.valueOf of an unknown class", nil, valueOf(""), ""},
		{"String.valueOf of a Serializable", nil, valueOf("java/io/Serializable"), ""},
		{"String.valueOf of a File", nil, valueOf("java/io/File"), "java/io/File"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &walker{a: a, seenM: map[string]bool{}, seenC: map[string]bool{}, seenB: map[string]bool{}, workflow: true}
			w.workflowConverts(tc.c, tc.r, sweep.Where{Class: "sample/Flow"})
			var names []string
			for _, b := range w.blockers {
				names = append(names, b.Name)
			}
			got := strings.Join(names, "\n")
			if tc.want == "" && got != "" {
				t.Errorf("want no blocker, got %s", got)
			}
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Errorf("want a blocker naming %q, got %q", tc.want, got)
			}
		})
	}
}
