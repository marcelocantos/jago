// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"net/http/httptest"
	"testing"
)

func TestJSONWireText(t *testing.T) {
	w := httptest.NewRecorder()
	respond(w, 200, "Rock & <Roll>")
	if got := w.Body.String(); got != "\"Rock & <Roll>\"\n" {
		t.Fatal(got)
	}
}
