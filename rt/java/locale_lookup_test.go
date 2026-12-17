// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
	"testing"
)

// Recorded from Temurin 21 on 2026-12-17: Locale.getDefault() was en_AU,
// and Locale.lookup of LanguageRange.parse(header) against
// [new Locale("en"), new Locale("cy")] returned these languages
// ("" means null). A change that ignores Welsh (cy -> en, or cy -> null)
// fails the cy rows.

func TestLocaleLookupRecorded(t *testing.T) {
	supported := NewArrayList()
	supported.Add(NewLocale("en"))
	supported.Add(NewLocale("cy"))
	cases := []struct{ header, want string }{
		{"cy", "cy"},
		{"en", "en"},
		{"fr", ""},
		{"en-GB", "en"},
		{"cy-GB", "cy"},
		{"en-US,cy;q=0.5", "en"},
		{"cy,en;q=0.8", "cy"},
		{"*", ""},
		{"EN", "en"},
		{"en-US,cy;q=0.9", "en"},
		{"en, cy", "en"},
		{" en ", "en"},
		{"en-US, cy;q=0.5", "en"},
		{"cy; q=0.8", "cy"},
		{"en;q=1", "en"},
		{"en;q=0", ""},
		{"en;q=1.0", "en"},
		{"*;q=0.1, en", "en"},
	}
	for _, c := range cases {
		got := LocaleLookup(LocaleLanguageRangeParse(c.header), supported)
		lang := ""
		if got != nil {
			lang = got.GetLanguage()
		}
		if lang != c.want {
			t.Errorf("lookup %q = %q, recorded %q", c.header, lang, c.want)
		}
	}
}

func TestLocaleParseRefusesRecordedErrors(t *testing.T) {
	cases := []struct{ header, want string }{
		{"", "range="},
		{"en;q=2", `weight=2.0 for language range "en". It must be between 0.0 and 1.0.`},
		{"en;q=abc", `weight="abc" for language range "en"`},
	}
	for _, c := range cases {
		msg := panicMessage(func() { LocaleLanguageRangeParse(c.header) })
		if !strings.Contains(msg, c.want) {
			t.Errorf("parse %q: %q, recorded %q", c.header, msg, c.want)
		}
	}
}

func TestLocaleGetDefaultRecorded(t *testing.T) {
	if hostLocaleTag() != "en_AU" {
		t.Fatalf("host locale %s; the JVM recording on 2026-12-17 was en_AU", hostLocaleTag())
	}
	got := LocaleGetDefault()
	if got.ToString() != "en_AU" || got.GetLanguage() != "en" || got.GetCountry() != "AU" {
		t.Fatalf("getDefault %s language %s country %s, recorded en_AU", got.ToString(), got.GetLanguage(), got.GetCountry())
	}
}

func panicMessage(f func()) (msg string) {
	defer func() {
		r := recover()
		if r == nil {
			msg = ""
			return
		}
		if t := Caught(r); t != nil {
			msg = t.GetMessage()
			return
		}
		msg = toString(r)
	}()
	f()
	return ""
}

func toString(r any) string {
	if e, ok := r.(interface{ Error() string }); ok {
		return e.Error()
	}
	return ""
}
