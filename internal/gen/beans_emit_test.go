// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
)

// TestBeanDescriptorsBindTheTranslatedAccessors: jago_beans.go gives
// rt/jdbc each application class's descriptors as Spring's BeanWrapper
// sees them (petclinic's Owner reached rt/jdbc's
// BeanPropertySqlParameterSource with none and answered 500): getters
// and setters bound to the translated methods, an inherited accessor
// through the superclass, a primitive boxed, the class property through
// java.GetClass. A class with an accessor that has no translation is
// left out whole and named.
func TestBeanDescriptorsBindTheTranslatedAccessors(t *testing.T) {
	sym := &translate.Symbols{
		Classes: map[string]translate.ClassSymbol{
			"a/Person": {GoType: "*Person"},
			"a/Owner":  {GoType: "*Owner"},
			"a/Broken": {GoType: "*Broken"},
		},
		Methods: map[string]translate.MethodSymbol{
			"a/Owner.<init>()V":                    {GoName: "New_Owner", Static: true, Result: "*Owner"},
			"a/Owner.getCity()Ljava/lang/String;":  {GoName: "getCity", Result: "string"},
			"a/Owner.setCity(Ljava/lang/String;)V": {GoName: "setCity", Params: []string{"string"}},
			"a/Owner.getAge()I":                    {GoName: "getAge", Result: "int32"},
			"a/Owner.setAge(I)V":                   {GoName: "setAge", Params: []string{"int32"}},
			"a/Person.getName()Ljava/lang/String;": {GoName: "getName", Result: "string"},
			"a/Broken.getGone()Ljava/lang/String;": {GoName: "getGone", Result: "string", Stub: true},
		},
	}
	get := func(class, name string) *JSONMember { return &JSONMember{Kind: "method", Class: class, Name: name} }
	set := func(class, name, typ string) *JSONMember {
		return &JSONMember{Kind: "method", Class: class, Name: name, Params: []string{typ}}
	}
	a := &EmitArgs{Module: "example.com/m", Model: &packs.Model{}, Ix: &spring.Index{App: &appjar.App{Classes: map[string]*appjar.Entry{}}},
		BeanClasses: []*BeanClass{
			{Class: "a.Owner", NoArgConstructor: true, Properties: []BeanClassProperty{
				{Name: "age", Type: "int", Read: get("a.Owner", "getAge"), Write: set("a.Owner", "setAge", "int")},
				{Name: "city", Type: "java.lang.String", Read: get("a.Owner", "getCity"), Write: set("a.Owner", "setCity", "java.lang.String")},
				{Name: "class", Type: "java.lang.Class", Read: get("java.lang.Object", "getClass")},
				{Name: "name", Type: "java.lang.String", Read: get("a.Person", "getName")},
			}},
			{Class: "a.Broken", Properties: []BeanClassProperty{{Name: "gone", Type: "java.lang.String", Read: get("a.Broken", "getGone")}}},
		}}
	e := &emitter{a: a, sym: sym, imports: map[string]bool{}}
	src := e.beanDescriptors()
	if _, err := parser.ParseFile(token.NewFileSet(), "jago_beans.go", src, 0); err != nil {
		t.Fatalf("jago_beans.go does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`jdbc.RegisterBean(&jdbc.BeanInfo{Class: Owner_class,`,
		`New: func() any { return New_Owner() }`,
		`{Name: "age", Type: java.JDKClass("int"), Get: func(o any) any { return java.BoxInt(o.(*Owner).getAge()) }, Set: func(o, v any) { o.(*Owner).setAge(java.Unbox(java.As[*int32](v), "")) }}`,
		`{Name: "city", Type: java.JDKClass("java.lang.String"), Get: func(o any) any { return java.Any(o.(*Owner).getCity()) }, Set: func(o, v any) { o.(*Owner).setCity(java.AStr(v)) }}`,
		`{Name: "class", Type: java.JDKClass("java.lang.Class"), Get: func(o any) any { return java.GetClass(o) }}`,
		`{Name: "name", Type: java.JDKClass("java.lang.String"), Get: func(o any) any { return java.Any(o.(*Owner).As_Person().getName()) }}`,
		"//   a.Broken: a.Broken.getGone has no translation",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("jago_beans.go lacks %s\n%s", want, src)
		}
	}
	if strings.Contains(src, "Class: Broken_class") {
		t.Errorf("a class with an untranslated accessor was registered:\n%s", src)
	}
}
