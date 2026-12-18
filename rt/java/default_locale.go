// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"os"
	"sync"
)

// The default locale (D61). On the JVM, Locale.getDefault() comes from
// the system properties user.language and user.country, which the
// launcher takes from -D options or the operating system. A converted
// service is given them as the environment variables JAGO_USER_LANGUAGE
// and JAGO_USER_COUNTRY, read once; unset, the language is "en", the
// locale the differential oracle runs in.
//
// The runtime implements the English behaviour of the members that
// consult the default locale. Under another default they do not guess:
// the no-argument String.toLowerCase and toUpperCase throw
// UnsupportedOperationException under tr, az and lt (the languages whose
// case mapping differs from the root locale's), and String.format,
// formatted, printf and DateTimeFormatter.ofPattern(String) throw it
// under any language but English.

var (
	defaultLocaleOnce sync.Once
	defaultLang       string
	defaultCountry    string
)

func defaultLocale() (lang, country string) {
	ProcessDefault("the default locale")
	defaultLocaleOnce.Do(func() {
		defaultLang = os.Getenv("JAGO_USER_LANGUAGE")
		if defaultLang == "" {
			defaultLang = "en"
		}
		defaultCountry = os.Getenv("JAGO_USER_COUNTRY")
	})
	return defaultLang, defaultCountry
}

// CheckDefaultLocale is the startup check of the default locale (D61,
// round 3): the runtime implements the behaviour of the default locales
// en and en_US only, so any other JAGO_USER_LANGUAGE / JAGO_USER_COUNTRY
// is outside the supported region and is refused by name before the
// program runs, rather than discovered at the first member that consults
// it. RunMain calls it; a pack that starts translated code otherwise calls
// it first. It returns nil when the default is supported.
func CheckDefaultLocale() error {
	lang, country := defaultLocale()
	if lang == "en" && (country == "" || country == "US") {
		return nil
	}
	tag := lang
	if country != "" {
		tag += "_" + country
	}
	return &unsupportedLocale{tag}
}

type unsupportedLocale struct{ tag string }

func (e *unsupportedLocale) Error() string {
	return "jago: the default locale " + e.tag + " (JAGO_USER_LANGUAGE, JAGO_USER_COUNTRY) is outside the supported region: the runtime implements en and en_US only"
}

// ExitUnsupportedLocale is the exit status of a program refused at
// startup by CheckDefaultLocale.
const ExitUnsupportedLocale = 3

// needEnglishDefault throws when the default locale is not English: what
// is the member that would format in it.
func needEnglishDefault(what string) {
	if lang, _ := defaultLocale(); lang != "en" {
		panic(NewUnsupportedOperationException("jago: " + what + " in the default locale " + lang + " is not modelled (JAGO_USER_LANGUAGE)"))
	}
}

// needRootCaseDefault throws when the default locale's case mapping is
// not the root locale's.
func needRootCaseDefault(what string) {
	if lang, _ := defaultLocale(); lang == "tr" || lang == "az" || lang == "lt" {
		panic(NewUnsupportedOperationException("jago: " + what + " in the default locale " + lang + " is not modelled (JAGO_USER_LANGUAGE)"))
	}
}

// StringToLowerCaseDefault is the no-argument String.toLowerCase.
func StringToLowerCaseDefault(s string) string {
	needRootCaseDefault("String.toLowerCase()")
	return StringToLowerCase(s)
}

// StringToUpperCaseDefault is the no-argument String.toUpperCase.
func StringToUpperCaseDefault(s string) string {
	needRootCaseDefault("String.toUpperCase()")
	return StringToUpperCase(s)
}

// StringFormatDefault is String.format, formatted and printf without a
// Locale: the default locale's formatting.
func StringFormatDefault(format string, args []any) string {
	needEnglishDefault("String.format")
	return StringFormat(format, args)
}
