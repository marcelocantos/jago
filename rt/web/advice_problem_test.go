// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
)

// TestExceptionInstanceOfDoesNotAskAnUnknownSuperclass: a more specific
// handler is tried first. Its class is not a fact of this runtime, and
// Class.getSuperclass panics; the match is false and the general
// handler still runs.
func TestExceptionInstanceOfDoesNotAskAnUnknownSuperclass(t *testing.T) {
	ex := java.New1((*security.AuthorizationDeniedException).InitM, "denied")
	if !ExceptionInstanceOf(ex, "java.lang.Exception") {
		t.Fatal("AuthorizationDeniedException is a java.lang.Exception")
	}
	if ExceptionInstanceOf(ex, "org.springframework.dao.DataIntegrityViolationException") {
		t.Fatal("matched a class outside its chain")
	}
	nv := TestingNotValid()
	if !ExceptionInstanceOf(nv, nv.class) {
		t.Fatal("the validation exception did not match its class")
	}
	if ExceptionInstanceOf(nv, "org.springframework.dao.DataIntegrityViolationException") {
		t.Fatal("the validation exception matched the decoy")
	}
}
