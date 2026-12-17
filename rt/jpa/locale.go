// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import "strings"

// jlocale is the part of a java.util.Locale that a LocaleChangeInterceptor
// value can produce: its base locale and, for the two JDK compatibility
// variants, the extension the constructor adds.
type jlocale struct{ language, script, region, variant, ext string }

// parseLocale is Spring's StringUtils.parseLocale, which the interceptor
// uses, over the JDK's Locale. The value has passed validateLocalePart.
// ok is false for a well-formed tag with a BCP 47 extension, private use
// or a legacy (grandfathered) form: the JDK keeps those, and this runtime
// does not model them, so the caller answers with a visible failure.
func parseLocale(value string) (l jlocale, ok bool) {
	if !strings.ContainsAny(value, "_ ") {
		tag, modelled := forLanguageTag(value)
		if !modelled {
			return jlocale{}, false
		}
		if tag.language != "" {
			return tag, true
		}
	}
	delimiter := "_"
	if !strings.Contains(value, "_") && strings.Contains(value, " ") {
		delimiter = " "
	}
	tokens := strings.Split(value, delimiter)
	switch len(tokens) {
	case 1:
		return newLocale(tokens[0], "", ""), true
	case 2:
		return newLocale(tokens[0], tokens[1], ""), true
	}
	return newLocale(tokens[0], tokens[1], strings.Join(tokens[2:], delimiter)), true
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

// oldISO is the JDK's mapping of withdrawn language codes (JDK 17 and later).
func oldISO(language string) string {
	switch language {
	case "iw":
		return "he"
	case "ji":
		return "yi"
	case "in":
		return "id"
	}
	return language
}

// newLocale is the Locale(language, country, variant) constructor.
func newLocale(language, country, variant string) jlocale {
	l := jlocale{language: oldISO(asciiLower(language)), region: asciiUpper(country), variant: variant}
	switch {
	case l.language == "ja" && l.region == "JP" && variant == "JP":
		l.ext = "u-ca-japanese"
	case l.language == "th" && l.region == "TH" && variant == "TH":
		l.ext = "u-nu-thai"
	}
	return l
}

func isAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isAlnum(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= '0' && c <= '9') && !(c|0x20 >= 'a' && c|0x20 <= 'z') {
			return false
		}
	}
	return true
}

func isLanguage(s string) bool { return len(s) >= 2 && len(s) <= 8 && isAlpha(s) }
func isScript(s string) bool   { return len(s) == 4 && isAlpha(s) }
func isRegion(s string) bool {
	return len(s) == 2 && isAlpha(s) || len(s) == 3 && isDigits(s)
}
func isVariant(s string) bool {
	return len(s) >= 5 && len(s) <= 8 && isAlnum(s) || len(s) == 4 && s[0] >= '0' && s[0] <= '9' && isAlnum(s)
}
func isPrivateuseSubtag(s string) bool { return len(s) >= 1 && len(s) <= 8 && isAlnum(s) }

// legacy are the JDK's grandfathered tags, which map to other tags.
var legacy = map[string]bool{
	"art-lojban": true, "cel-gaulish": true, "en-gb-oed": true, "i-ami": true, "i-bnn": true, "i-default": true,
	"i-enochian": true, "i-hak": true, "i-klingon": true, "i-lux": true, "i-mingo": true, "i-navajo": true,
	"i-pwn": true, "i-tao": true, "i-tay": true, "i-tsu": true, "no-bok": true, "no-nyn": true, "sgn-be-fr": true,
	"sgn-be-nl": true, "sgn-ch-de": true, "zh-guoyu": true, "zh-hakka": true, "zh-min": true, "zh-min-nan": true,
	"zh-xiang": true,
}

// forLanguageTag is Locale.forLanguageTag: LanguageTag.parse, which keeps
// the well-formed prefix and stops at the first subtag that does not fit.
func forLanguageTag(tag string) (jlocale, bool) {
	if legacy[asciiLower(tag)] {
		return jlocale{}, false
	}
	tokens := strings.Split(tag, "-")
	i := 0
	var l jlocale
	extension := false
	if isLanguage(tokens[0]) {
		l.language = tokens[0]
		i = 1
		for n := 0; n < 3 && i < len(tokens) && len(tokens[i]) == 3 && isAlpha(tokens[i]); n++ {
			if n == 0 {
				// The first extended language subtag is the language.
				l.language = tokens[i]
			}
			i++
		}
		if i < len(tokens) && isScript(tokens[i]) {
			l.script = strings.ToUpper(tokens[i][:1]) + asciiLower(tokens[i][1:])
			i++
		}
		if i < len(tokens) && isRegion(tokens[i]) {
			l.region = asciiUpper(tokens[i])
			i++
		}
		var variants []string
		for ; i < len(tokens) && isVariant(tokens[i]); i++ {
			variants = append(variants, tokens[i])
		}
		l.variant = strings.Join(variants, "_")
		// An extension is a singleton and at least one subtag of 2 to 8.
		extension = i+1 < len(tokens) && len(tokens[i]) == 1 && isAlnum(tokens[i]) && tokens[i] != "x" && tokens[i] != "X" &&
			len(tokens[i+1]) >= 2 && len(tokens[i+1]) <= 8 && isAlnum(tokens[i+1])
	}
	l.language = oldISO(asciiLower(l.language))
	if l.language == "und" {
		l.language = ""
	}
	// Extensions and private use are kept only with a language; without
	// one, parseLocale falls back to the constructor and drops them.
	private := i < len(tokens) && (tokens[i] == "x" || tokens[i] == "X") && i+1 < len(tokens) && isPrivateuseSubtag(tokens[i+1])
	if l.language != "" && (extension || private) {
		return jlocale{}, false
	}
	return l, true
}

// tag is Locale.toLanguageTag (LanguageTag.parseLocale): ill-formed parts
// are left out, ill-formed variants after the well-formed ones become
// private use "lvariant", and a missing language is "und" unless private
// use is all there is.
func (l jlocale) tag() string {
	language, variant := "", l.variant
	if isLanguage(l.language) {
		language = l.language
	}
	var parts []string
	hasSubtag := false
	if isScript(l.script) {
		parts = append(parts, l.script)
		hasSubtag = true
	}
	region := ""
	if isRegion(l.region) {
		region = l.region
		parts = append(parts, region)
		hasSubtag = true
	}
	if language == "no" && region == "NO" && variant == "NY" {
		language, variant = "nn", ""
	}
	var private []string
	if variant != "" {
		tokens := strings.Split(variant, "_")
		j := 0
		for ; j < len(tokens) && isVariant(tokens[j]); j++ {
			parts = append(parts, tokens[j])
			hasSubtag = true
		}
		for ; j < len(tokens) && isPrivateuseSubtag(tokens[j]); j++ {
			private = append(private, tokens[j])
		}
	}
	if l.ext != "" {
		parts = append(parts, l.ext)
	}
	if len(private) > 0 {
		parts = append(parts, "x-lvariant-"+strings.Join(private, "-"))
	}
	if language == "" && (hasSubtag || len(private) == 0) {
		language = "und"
	}
	if language != "" {
		parts = append([]string{language}, parts...)
	}
	return strings.Join(parts, "-")
}
