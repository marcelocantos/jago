// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

// Cases PetClinic's recordings cannot tell apart: they follow Spring's
// code (BindStatus, AbstractBindingResult.getFieldValue) and have no JVM
// recording.

func renderOne(t *testing.T, src string, model map[string]any) (string, error) {
	t.Helper()
	e, err := Compile(fstest.MapFS{"templates/t.html": {Data: []byte(src)}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	err = e.Render(&b, "t", model, RequestContext{Locale: "en"})
	return b.String(), err
}

func TestFieldInErrorShowsTheRejectedValue(t *testing.T) {
	const src = `<form th:object="${o}"><input th:field="*{name}"/></form>`
	model := map[string]any{
		"o": &recordedBean{props: map[string]any{"name": "now"}},
		BindingResultPrefix + "o": &BindingResult{Errors: []BindingError{
			{Field: "name", Rejected: "then", Codes: []string{"duplicate"}},
		}},
	}
	got, err := renderOne(t, src, model)
	if want := `<form><input id="name" name="name" value="then"/></form>`; err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestFieldOfATemplateVariableIsRefused(t *testing.T) {
	const src = `<form th:each="o : ${all}" th:object="${o}"><input th:field="*{name}"/></form>`
	model := map[string]any{"all": []any{&recordedBean{props: map[string]any{"name": "n"}}}}
	if _, err := renderOne(t, src, model); err == nil || !strings.Contains(err.Error(), "not a model attribute") {
		t.Fatalf("got %v", err)
	}
}

// What only the model can show is wrong is refused while rendering, and
// nothing is written.
func TestRefusedAtRender(t *testing.T) {
	bean := &recordedBean{str: "o", props: map[string]any{"name": "n", "when": LocalDate{2000, 1, 2}}}
	for name, c := range map[string]struct{ src, say string }{
		"iterating text":           {`<p th:each="x : ${o.name}">x</p>`, "iteration over text"},
		"inlining a list":          {`<p>[[${list}]]</p>`, "a list as text"},
		"selecting null":           {`<div th:object="${none}"></div>`, "selecting null"},
		"missing property":         {`<p th:text="${o.nope}">x</p>`, "no property"},
		"property of null":         {`<p th:text="${none.name}">x</p>`, "of null"},
		"selection with no object": {`<p th:text="*{name}">x</p>`, "outside th:object"},
		"date without a pattern":   {`<div th:object="${o}"><input th:field="*{when}"></div>`, "DateTimeFormat"},
		"option without a value":   {`<div th:object="${o}"><select th:field="*{name}"><option>n</option></select></div>`, "without a value"},
		"name that is not a name":  {`<div th:object="${o}" th:with="f='a b'"><p th:text="*{__${f}__}">x</p></div>`, "preprocessed field name"},
	} {
		t.Run(name, func(t *testing.T) {
			e, err := Compile(fstest.MapFS{"templates/t.html": {Data: []byte("before\n" + c.src)}}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if errs := e.Check("t"); len(errs) != 0 {
				t.Fatal(errs)
			}
			var b bytes.Buffer
			model := map[string]any{"o": bean, "list": []any{"a"}, "none": nil}
			err = e.Render(&b, "t", model, RequestContext{Locale: "en"})
			if err == nil || !strings.Contains(err.Error(), c.say) || !strings.Contains(err.Error(), "t:2:") {
				t.Errorf("got %v, want %q on line 2", err, c.say)
			}
			if b.Len() != 0 {
				t.Errorf("wrote %q", b.String())
			}
		})
	}
}
