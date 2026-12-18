// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/marcelocantos/jago/rt/form"
	"github.com/marcelocantos/jago/rt/web"
)

// What PetClinic does not use is refused, by name.
func TestRefusals(t *testing.T) {
	_, today := load(t)
	a := newApp(t, config(newJDK()), today)

	refused := func(name, mention string, err error) {
		t.Helper()
		var n *form.NotImplementedError
		if !errors.As(err, &n) {
			t.Errorf("%s: not refused: %v", name, err)
		} else if !strings.Contains(err.Error(), mention) {
			t.Errorf("%s: %q does not name %q", name, err, mention)
		}
	}
	one := func(p *form.Property) *form.Class {
		return &form.Class{Name: "com.example.C", Properties: []*form.Property{p}}
	}
	var held any
	property := func(convert *form.Converter) *form.Property {
		return &form.Property{Name: "f", JavaType: "java.lang.Integer", Get: func(any) any { return held },
			Set: func(_, v any) { held = v }, Convert: convert}
	}
	bind := func(b form.Binder, in form.Input) error {
		_, err := a.env.Bind(b, &struct{}{}, in, "en")
		return err
	}
	params := func(k, v string) form.Input { return form.Input{Params: url.Values{k: {v}}} }

	refused("multipart", "multipart/form-data", bind(a.ownerBinder(true), form.Input{ContentType: "multipart/form-data; boundary=x"}))
	refused("unconverted type", "java.lang.Integer",
		bind(form.Binder{Name: "c", Class: one(property(nil))}, params("f", "1")))
	refused("nested property", "f.g",
		bind(form.Binder{Name: "c", Class: one(property(form.Text()))}, params("f.g", "1")))
	refused("allowed pattern", "f*",
		bind(form.Binder{Name: "c", Class: one(property(form.Text())), Allowed: []string{"f*"}}, params("f", "1")))

	for annotation, attrs := range map[string]map[string]any{
		"jakarta.validation.constraints.Email":   nil,
		"jakarta.validation.constraints.Min":     {"value": 1.0},
		"jakarta.validation.constraints.NotNull": nil,
	} {
		v := &web.Validator{Class: "com.example.C", Props: []*web.ValidProp{{Name: "f", Get: func(any) any { return "x" },
			Constraints: []*web.Constraint{{Annotation: annotation, Message: "m", Attrs: attrs}}}}}
		c := one(property(form.Text()))
		c.Constraints = v
		refused("constraint", annotation, bind(form.Binder{Name: "c", Class: c, Valid: true}, form.Input{}))
	}
	dated := one(property(nil))
	dated.Constraints = &web.Validator{Class: "com.example.C", Props: []*web.ValidProp{{Name: "f", Get: func(any) any { return nil },
		Constraints: []*web.Constraint{{Annotation: "jakarta.validation.constraints.NotBlank"}}}}}
	refused("constraint on a converted field", "com.example.C.f", bind(form.Binder{Name: "c", Class: dated, Valid: true}, form.Input{}))

	cascade := one(property(form.Text()))
	cascade.Constraints = &web.Validator{Class: "com.example.C", Props: []*web.ValidProp{{Name: "f", Get: func(any) any { return nil }, Cascade: &web.Validator{}}}}
	refused("cascade", "cascaded", bind(form.Binder{Name: "c", Class: cascade, Valid: true}, form.Input{}))

	cfg := config(newJDK())
	for _, version := range []string{"8.0.3.Final", "9.0.1.Final", ""} {
		cfg.ValidatorVersion = version
		_, err := form.New(cfg)
		refused("validator "+version, "Hibernate Validator", err)
	}
	cfg = config(newJDK())
	cfg.Classpath = fstest.MapFS{"ValidationMessages.properties": {Data: []byte("a=b")}}
	_, err := form.New(cfg)
	refused("application ValidationMessages", "ValidationMessages.properties", err)
	for _, pattern := range []string{"dd/MM/yyyy", ""} {
		_, err := form.Date(newJDK(), pattern)
		refused("date pattern", "DateTimeFormat", err)
	}

	// MessageFormat would rewrite a bundle message with a quote or a brace.
	cfg = config(newJDK())
	cfg.Classpath = overlay{cfg.Classpath, "messages/messages.properties", "\ntypeMismatch.birthDate=l'année\n"}
	q := newApp(t, cfg, today)
	res, err := q.env.Bind(q.petBinder(), &Pet{}, params("birthDate", "x"), "en")
	if err != nil {
		t.Fatal(err)
	}
	_, err = res.Messages("birthDate")
	refused("MessageFormat", "typeMismatch.birthDate", err)

	// A rejectValue of a field the object lacks fails as Spring's does.
	res, err = a.env.Bind(a.petBinder(), &Pet{}, form.Input{}, "en")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if p := recover(); p == nil || !strings.Contains(p.(string), `"colour"`) {
			t.Errorf("rejectValue of an unknown field: %v", p)
		}
	}()
	res.RejectValue("colour", "required")
}
