// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import "testing"

// Each row is what Spring 7.1's StringUtils.parseLocale and JDK 21's
// Locale.toLanguageTag and getLanguage answered for the input, recorded by
// running them (the review's four cases are " de", "zh_Hant_TW", "_" and
// "a"). Rows marked unmodelled keep an extension, private use or a legacy
// tag on the JVM; the runtime must say so rather than drop it.
func TestParseLocaleMatchesSpring(t *testing.T) {
	for _, c := range []struct {
		in, tag, language string
		modelled          bool
	}{
		{"de", "de", "de", true},
		{"DE", "de", "de", true},
		{"de_CH", "de-CH", "de", true},
		{"de-CH", "de-CH", "de", true},
		{"de_ch", "de-CH", "de", true},
		{" de", "und-DE", "", true},
		{"zh_Hant_TW", "zh-x-lvariant-TW", "zh", true},
		{"zh-Hant-TW", "zh-Hant-TW", "zh", true},
		{"_", "und", "", true},
		{"a", "und", "a", true},
		{"en", "en", "en", true},
		{"en_US", "en-US", "en", true},
		{"en-US", "en-US", "en", true},
		{"fr ", "fr", "fr", true},
		{"fr fr", "fr-FR", "fr", true},
		{"fr fr x", "fr-FR-x-lvariant-x", "fr", true},
		{"x", "und", "x", true},
		{"iw", "he", "he", true},
		{"iw_IL", "he-IL", "he", true},
		{"in", "id", "id", true},
		{"ji", "yi", "yi", true},
		{"he", "he", "he", true},
		{"no_NO_NY", "nn-NO", "no", true},
		{"ja_JP_JP", "ja-JP-u-ca-japanese-x-lvariant-JP", "ja", true},
		{"th_TH_TH", "th-TH-u-nu-thai-x-lvariant-TH", "th", true},
		{"sr_RS_#Latn", "sr-RS", "sr", true},
		{"de__POSIX", "de-POSIX", "de", true},
		{"de_DE_POSIX", "de-DE-POSIX", "de", true},
		{"de_DE_posix_abc", "de-DE-posix-x-lvariant-abc", "de", true},
		{"de_DE_a_b", "de-DE-x-lvariant-a-b", "de", true},
		{"de_DE_123", "de-DE-x-lvariant-123", "de", true},
		{"de-DE-1996", "de-DE-1996", "de", true},
		{"de-DE-1996-fonipa", "de-DE-1996-fonipa", "de", true},
		{"zh-yue", "yue", "yue", true},
		{"zh-yue-HK", "yue-HK", "yue", true},
		{"und", "und", "und", true},
		{"und-DE", "und", "und-de", true},
		{"qaa", "qaa", "qaa", true},
		{"de-", "de", "de", true},
		{"-de", "und", "-de", true},
		{"de--CH", "de", "de", true},
		{"DE-ch", "de-CH", "de", true},
		{"de-Latn", "de-Latn", "de", true},
		{"de-latn-ch", "de-Latn-CH", "de", true},
		{"de-419", "de-419", "de", true},
		{"de-CH-1", "de-CH", "de", true},
		{"en-US-u-ca-buddhist", "en-US-u-ca-buddhist", "en", false},
		{"en-x-foo", "en-x-foo", "en", false},
		{"i-klingon", "tlh", "tlh", false},
		{"x-foo", "und", "x-foo", true},
		{"de_DE_", "de-DE", "de", true},
		{"de__", "de", "de", true},
		{"__x", "x-lvariant-x", "", true},
		{"\u00fc", "und", "\u00fc", true},
		{"\u00fcb_DE", "und-DE", "\u00fcb", true},
		{"de#x", "und", "de#x", true},
		{"#", "und", "#", true},
		{"-", "und", "-", true},
		{"--", "und", "--", true},
		{"es_419", "es-419", "es", true},
		{"abcdefghi", "und", "abcdefghi", true},
		{"abcdefgh", "abcdefgh", "abcdefgh", true},
		{"de_ABC", "de", "de", true},
		{"de_123", "de-123", "de", true},
	} {
		l, ok := parseLocale(c.in)
		if ok != c.modelled {
			t.Errorf("%q: modelled %v, want %v", c.in, ok, c.modelled)
			continue
		}
		if ok && (l.tag() != c.tag || l.language != c.language) {
			t.Errorf("%q: got %q %q, want %q %q", c.in, l.tag(), l.language, c.tag, c.language)
		}
	}
}
