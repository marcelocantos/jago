// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sync"
	"testing"
)

// The JVM under -Duser.language=tr lower-cases "I" to "ı" (measured by
// the round 2 review); the runtime does not implement Turkish case
// mapping, so under JAGO_USER_LANGUAGE=tr it throws instead of
// answering in English.
func TestDefaultLocaleIsHonoured(t *testing.T) {
	reset := func() { defaultLocaleOnce = sync.Once{} }
	defer reset()
	for _, c := range []struct {
		lang            string
		caseOK, fmtOK bool
	}{{"", true, true}, {"en", true, true}, {"tr", false, false}, {"lt", false, false}, {"de", true, false}} {
		reset()
		t.Setenv("JAGO_USER_LANGUAGE", c.lang)
		gotCase := !panics(func() { StringToLowerCaseDefault("I") })
		gotFmt := !panics(func() { StringFormatDefault("%d", []any{BoxInt(1)}) })
		if gotCase != c.caseOK || gotFmt != c.fmtOK {
			t.Errorf("JAGO_USER_LANGUAGE=%q: case mapping ok %v (want %v), format ok %v (want %v)", c.lang, gotCase, c.caseOK, gotFmt, c.fmtOK)
		}
	}
}

func panics(f func()) (p bool) {
	defer func() { p = recover() != nil }()
	f()
	return false
}
