// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/translate"
)

// TestCustomValidatorsAreWiredToTheTranslatedClasses: a constraint
// whose validator is an application class (petclinic's @PetAge) runs
// that class's translated isValid. The start used to refuse every build
// that validates such a constraint, "is not translated", because the
// generated main passed a function that always answered nil. The pet
// operations (POST /api/pets and the owner's pet routes) validate a
// PetFieldsDto with it. A class whose isValid or constructor is not
// translated stays out, so the pack still refuses it by name.
func TestCustomValidatorsAreWiredToTheTranslatedClasses(t *testing.T) {
	e := &emitter{a: &EmitArgs{}, sym: &translate.Symbols{Methods: map[string]translate.MethodSymbol{
		"a/b/AgeValidator.<init>()V": {GoName: "New_AgeValidator"},
		"a/b/AgeValidator.isValid(Ljava/lang/Object;Ljakarta/validation/ConstraintValidatorContext;)Z": {GoName: "isValid__Object_ConstraintValidatorContext"},
		"a/b/ThreadValidator.<init>()V": {GoName: "New_ThreadValidator", Thread: true},
		"a/b/ThreadValidator.isValid(Ljava/lang/Object;Ljakarta/validation/ConstraintValidatorContext;)Z": {GoName: "isValid__Object_ConstraintValidatorContext"},
		"a/b/StubbedValidator.<init>()V": {GoName: "New_StubbedValidator"},
		"a/b/StubbedValidator.isValid(Ljava/lang/Object;Ljakarta/validation/ConstraintValidatorContext;)Z": {GoName: "isValid__Object_ConstraintValidatorContext", Stub: true},
	}}, imports: map[string]bool{}}
	var b strings.Builder
	e.customValidators(&b, []string{"a/b/AgeValidator", "a/b/ThreadValidator", "a/b/StubbedValidator"})
	src := b.String()
	if _, err := parser.ParseFile(token.NewFileSet(), "v.go", "package p\n"+src, 0); err != nil {
		t.Fatalf("the emitted function does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		"func jagoCustomValidators(class string) web.CustomValidator {",
		"case \"a.b.AgeValidator\":\n\t\treturn web.Custom(New_AgeValidator())",
		"case \"a.b.ThreadValidator\":\n\t\treturn web.Custom(New_ThreadValidator(java.CurrentThread()))",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the emitted function lacks %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "StubbedValidator") {
		t.Errorf("a validator whose isValid is a stub is wired:\n%s", src)
	}
}
