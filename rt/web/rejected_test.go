// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import "testing"

// FieldError.getRejectedValue() of a property that was null is null.
// The pack holds a null String as NullString and a null box as a nil
// pointer; translated code that received either as a value would take
// it for an object (petclinic's advice wrote Objects.toString(value,
// "null") as JSON null where the JVM writes the string "null": the
// fourth oracle replay, case owner-create-invalid).
func TestRejectedValueOfANullPropertyIsNull(t *testing.T) {
	var box *int32
	for name, held := range map[string]any{"null String": NullString, "nil box": box, "nil": nil} {
		if got := (&FieldError{RejectedValue: held}).GetRejectedValue(); got != nil {
			t.Errorf("%s: getRejectedValue() = %#v, want nil", name, got)
		}
	}
	if got := (&FieldError{RejectedValue: "x"}).GetRejectedValue(); got != "x" {
		t.Errorf("getRejectedValue() = %#v, want \"x\"", got)
	}
	// The same value in Boot's error body ("errors"[i].rejectedValue).
	if got := rejected(nil, NullString); got != nil {
		t.Errorf("the error body's rejectedValue = %#v, want nil", got)
	}
	n := int32(7)
	if got := (&FieldError{RejectedValue: &n}).GetRejectedValue(); got != any(&n) {
		t.Errorf("getRejectedValue() = %#v, want the box", got)
	}
}
