// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"maps"
	"slices"
	"strings"
)

// jlocale is a java.util.Locale as a LocaleChangeInterceptor value can
// produce it: the base locale, its extensions other than private use in
// their canonical form ("a-bb-u-ca-buddhist", including the extension the
// constructor adds for the two JDK compatibility variants), and its
// private use without the "x-" prefix.
type jlocale struct{ language, script, region, variant, ext, private string }

// parseLocale is Spring's StringUtils.parseLocale, which the interceptor
// uses, over the JDK's Locale. The value has passed validLocaleValue. It
// models every value: testdata/locale/corpus.tsv pins it to the JVM.
func parseLocale(value string) jlocale {
	if !strings.ContainsAny(value, "_ ") {
		if tag := forLanguageTag(value); tag.language != "" {
			return tag
		}
	}
	delimiter := "_"
	if !strings.Contains(value, "_") && strings.Contains(value, " ") {
		delimiter = " "
	}
	tokens := strings.Split(value, delimiter)
	switch len(tokens) {
	case 1:
		return newLocale(tokens[0], "", "")
	case 2:
		return newLocale(tokens[0], tokens[1], "")
	}
	return newLocale(tokens[0], tokens[1], strings.Join(tokens[2:], delimiter))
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
	l.ext = compatibility(l.language, "", l.region, variant)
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

// legacy are the JDK's grandfathered tags (LanguageTag.LEGACY): the whole
// tag, in any case, is parsed as its preferred form instead.
var legacy = map[string]string{
	"art-lojban": "jbo", "cel-gaulish": "xtg-x-cel-gaulish", "en-gb-oed": "en-GB-x-oed", "i-ami": "ami",
	"i-bnn": "bnn", "i-default": "en-x-i-default", "i-enochian": "und-x-i-enochian", "i-hak": "hak",
	"i-klingon": "tlh", "i-lux": "lb", "i-mingo": "see-x-i-mingo", "i-navajo": "nv", "i-pwn": "pwn",
	"i-tao": "tao", "i-tay": "tay", "i-tsu": "tsu", "no-bok": "nb", "no-nyn": "nn", "sgn-be-fr": "sfb",
	"sgn-be-nl": "vgt", "sgn-ch-de": "sgg", "zh-guoyu": "cmn", "zh-hakka": "hak", "zh-min": "nan-x-zh-min",
	"zh-min-nan": "nan", "zh-xiang": "hsn",
}

func isSingleton(s string) bool        { return len(s) == 1 && isAlpha(s) && s != "x" && s != "X" }
func isExtensionSubtag(s string) bool  { return len(s) >= 2 && len(s) <= 8 && isAlnum(s) }
func isUnicodeAttribute(s string) bool { return len(s) >= 3 && len(s) <= 8 && isAlnum(s) }
func isUnicodeKey(s string) bool       { return len(s) == 2 && isAlnum(s) }

// forLanguageTag is Locale.forLanguageTag: LanguageTag.parse, which keeps
// the well-formed prefix and stops at the first subtag that does not fit,
// then InternalLocaleBuilder (the first of a repeated extension or Unicode
// keyword wins; a private use "lvariant" sequence becomes the variant)
// and LocaleExtensions (lower case, sorted by singleton).
func forLanguageTag(tag string) jlocale {
	if preferred, ok := legacy[asciiLower(tag)]; ok {
		tag = preferred
	}
	tokens := strings.Split(tag, "-")
	i := 0
	var l jlocale
	var exts []string
	private := ""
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
		for i < len(tokens) && isSingleton(tokens[i]) {
			j := i + 1
			for j < len(tokens) && isExtensionSubtag(tokens[j]) {
				j++
			}
			if j == i+1 {
				// An incomplete extension ends the parse, private use included.
				i = len(tokens) + 1
				break
			}
			exts = append(exts, strings.Join(tokens[i:j], "-"))
			i = j
		}
	}
	if i < len(tokens) && (tokens[i] == "x" || tokens[i] == "X") {
		j := i + 1
		for j < len(tokens) && isPrivateuseSubtag(tokens[j]) {
			j++
		}
		if j > i+1 {
			private = strings.Join(tokens[i+1:j], "-")
		}
	}
	if l.language == "und" {
		l.language = ""
	}
	l.language = oldISO(asciiLower(l.language))
	// The base locale takes what follows the first "lvariant" in private
	// use as variants; private use keeps only what precedes it.
	if private != "" {
		parts := strings.Split(private, "-")
		for k, part := range parts {
			if asciiLower(part) == "lvariant" && k+1 < len(parts) {
				if l.variant != "" {
					l.variant += "_"
				}
				l.variant += strings.Join(parts[k+1:], "_")
				private = strings.Join(parts[:k], "-")
				break
			}
		}
	}
	l.private = asciiLower(private)
	others := map[byte]string{}
	var unicode []string
	for _, e := range exts {
		key := asciiLower(e[:1])[0]
		if _, seen := others[key]; seen || key == 'u' && unicode != nil {
			continue
		}
		if key == 'u' {
			unicode = strings.Split(e, "-")[1:]
			continue
		}
		others[key] = asciiLower(e[2:])
	}
	if unicode != nil {
		if value := unicodeExtension(unicode); value != "" {
			others['u'] = value
		}
	}
	keys := slices.Sorted(maps.Keys(others))
	var parts []string
	for _, key := range keys {
		parts = append(parts, string(key)+"-"+others[key])
	}
	l.ext = strings.Join(parts, "-")
	if l.ext == "" && l.private == "" {
		l.ext = compatibility(l.language, l.script, l.region, l.variant)
	}
	return l
}

// unicodeExtension is InternalLocaleBuilder.setUnicodeLocaleExtension and
// UnicodeLocaleExtension: attributes, then keywords, each lower case,
// sorted and without repeats (the first keyword wins), a keyword's type
// being the subtags up to the next key.
func unicodeExtension(subtags []string) string {
	attributes := map[string]bool{}
	k := 0
	for ; k < len(subtags) && isUnicodeAttribute(subtags[k]); k++ {
		attributes[asciiLower(subtags[k])] = true
	}
	keywords := map[string]string{}
	key := ""
	var typ []string
	emit := func() {
		if key != "" {
			keywords[key] = asciiLower(strings.Join(typ, "-"))
		}
	}
	for ; k < len(subtags); k++ {
		s := subtags[k]
		if isUnicodeKey(s) {
			emit()
			key, typ = asciiLower(s), nil
			if _, seen := keywords[key]; seen {
				key = ""
			}
		} else if key != "" {
			typ = append(typ, s)
		}
	}
	emit()
	parts := slices.Sorted(maps.Keys(attributes))
	for _, key := range slices.Sorted(maps.Keys(keywords)) {
		parts = append(parts, key)
		if keywords[key] != "" {
			parts = append(parts, keywords[key])
		}
	}
	return strings.Join(parts, "-")
}

// compatibility is Locale.getCompatibilityExtensions, applied when a
// locale has no extensions: ja_JP_JP and th_TH_TH.
func compatibility(language, script, region, variant string) string {
	switch {
	case language == "ja" && script == "" && region == "JP" && variant == "JP":
		return "u-ca-japanese"
	case language == "th" && script == "" && region == "TH" && variant == "TH":
		return "u-nu-thai"
	}
	return ""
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
	if l.ext != "" {
		hasSubtag = true
	}
	privateuse := l.private
	if len(private) > 0 {
		if privateuse != "" {
			privateuse += "-"
		}
		privateuse += "lvariant-" + strings.Join(private, "-")
	}
	if privateuse != "" {
		parts = append(parts, "x-"+privateuse)
	}
	if language == "" && (hasSubtag || privateuse == "") {
		language = "und"
	}
	if language != "" {
		parts = append([]string{language}, parts...)
	}
	return strings.Join(parts, "-")
}
