// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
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
		lang          string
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

// Round 3: under tr, az or lt the JVM finished r2_case_special and the
// Go threw before its first output. Startup now refuses every default
// locale but en and en_US by name, before any translated code runs.
func TestDefaultLocaleCheckedAtStartup(t *testing.T) {
	reset := func() { defaultLocaleOnce = sync.Once{} }
	defer reset()
	for _, c := range []struct {
		lang, country string
		ok            bool
	}{{"", "", true}, {"en", "", true}, {"en", "US", true}, {"en", "GB", false}, {"tr", "", false}, {"az", "", false}, {"lt", "LT", false}, {"de", "DE", false}} {
		reset()
		t.Setenv("JAGO_USER_LANGUAGE", c.lang)
		t.Setenv("JAGO_USER_COUNTRY", c.country)
		err := CheckDefaultLocale()
		if (err == nil) != c.ok {
			t.Errorf("%s_%s: CheckDefaultLocale() = %v, want ok %v", c.lang, c.country, err, c.ok)
		}
		if err != nil && !strings.Contains(err.Error(), "outside the supported region") {
			t.Errorf("%s_%s: the refusal does not name the region: %v", c.lang, c.country, err)
		}
	}
}
