// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Locale lookup as Temurin 21 did it on 2026-12-17. Locale.getDefault()
// was en_AU, from AppleLocale, while LANG was en_US.UTF-8. The parse
// and lookup cases below are the headers that were run against [en, cy],
// and the IllegalArgumentException texts for an empty range and a bad
// weight. A tag shape that recording did not cover is refused by name.

type languageRange struct {
	tag    string
	weight float64
}

// NewLocale is `new Locale(String)`, the constructor FACT's resolver uses.
func NewLocale(lang string) *Locale { return LocaleOf(lang) }

// LocaleGetDefault is Locale.getDefault().
func LocaleGetDefault() *Locale { return localeFromTag(hostLocaleTag()) }

var (
	hostLocaleOnce sync.Once
	hostLocale     string
)

func hostLocaleTag() string {
	hostLocaleOnce.Do(func() {
		var tag string
		var err error
		switch runtime.GOOS {
		case "darwin":
			var out []byte
			out, err = exec.Command("defaults", "read", "-g", "AppleLocale").Output()
			tag = strings.TrimSpace(string(out))
		default:
			tag = os.Getenv("LC_ALL")
			if tag == "" || tag == "C" || tag == "POSIX" {
				tag = os.Getenv("LANG")
			}
		}
		if err != nil || strings.TrimSpace(tag) == "" {
			hostLocale = ""
			return
		}
		hostLocale = strings.TrimSpace(tag)
	})
	if hostLocale == "" {
		panic(NewUnsupportedOperationException("jago: Locale.getDefault is not modelled without a host locale"))
	}
	return hostLocale
}

// localeFromTag reads a POSIX or Apple locale tag: "en_AU", "en-AU.UTF-8".
// A script or variant (a third subtag) is not modelled.
func localeFromTag(tag string) *Locale {
	tag = strings.TrimSpace(tag)
	if i := strings.IndexByte(tag, '.'); i >= 0 {
		tag = tag[:i]
	}
	tag = strings.ReplaceAll(tag, "-", "_")
	lang, rest, _ := strings.Cut(tag, "_")
	if strings.Contains(rest, "_") {
		panic(NewUnsupportedOperationException("jago: Locale.getDefault with a script or variant is not modelled (" + tag + ")"))
	}
	return &Locale{lang: asciiLower(lang), country: asciiUpper(rest)}
}

// LocaleLanguageRangeParse is Locale.LanguageRange.parse(String).
func LocaleLanguageRangeParse(ranges string) List {
	if ranges == NullString {
		panic(NewNullPointerException(NullString))
	}
	parts := strings.Split(ranges, ",")
	parsed := make([]languageRange, 0, len(parts))
	for _, part := range parts {
		parsed = append(parsed, parseLanguageRange(part))
	}
	sort.SliceStable(parsed, func(i, j int) bool { return parsed[i].weight > parsed[j].weight })
	list := NewArrayList()
	for i := range parsed {
		list.Add(&parsed[i])
	}
	return list
}

func parseLanguageRange(part string) languageRange {
	part = strings.TrimSpace(part)
	if part == "" {
		panic(NewIllegalArgumentException("range="))
	}
	segs := strings.Split(part, ";")
	tag := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(segs[0]), " ", ""))
	if tag == "" {
		panic(NewIllegalArgumentException("range="))
	}
	if strings.ContainsFunc(tag, func(r rune) bool {
		return r != '*' && r != '-' && !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	}) {
		panic(NewUnsupportedOperationException("jago: LanguageRange.parse of " + strconv.Quote(part) + " is not modelled"))
	}
	weight := 1.0
	for _, seg := range segs[1:] {
		seg = strings.TrimSpace(seg)
		raw, ok := strings.CutPrefix(seg, "q=")
		if !ok {
			panic(NewUnsupportedOperationException("jago: LanguageRange parameter " + strconv.Quote(seg) + " is not modelled"))
		}
		raw = strings.TrimSpace(raw)
		w, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			panic(NewIllegalArgumentException("weight=" + strconv.Quote(raw) + " for language range \"" + tag + "\""))
		}
		if w < 0 || w > 1 {
			panic(NewIllegalArgumentException("weight=" + javaDouble(w) + " for language range \"" + tag + "\". It must be between 0.0 and 1.0."))
		}
		weight = w
	}
	return languageRange{tag: tag, weight: weight}
}

func javaDouble(w float64) string {
	s := strconv.FormatFloat(w, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// LocaleLookup is Locale.lookup(List, Collection). A weight of 0 and the
// range "*" do not match, as recorded. A one-character subtag (the RFC
// singleton truncation) was not recorded and is refused by name.
func LocaleLookup(priority List, locales Collection) *Locale {
	if priority == nil || locales == nil {
		panic(NewNullPointerException(NullString))
	}
	have := locales.ToArray()
	for _, item := range priority.ToArray() {
		lr, ok := item.(*languageRange)
		if !ok || lr == nil {
			panic(NewUnsupportedOperationException("jago: Locale.lookup of a list not from LanguageRange.parse is not modelled"))
		}
		if lr.weight == 0 || lr.tag == "*" {
			continue
		}
		tag := lr.tag
		for {
			for _, loc := range have {
				l, ok := loc.(*Locale)
				if !ok || l == nil {
					panic(NewUnsupportedOperationException("jago: Locale.lookup of a collection that is not Locales is not modelled"))
				}
				if strings.EqualFold(l.ToLanguageTag(), tag) {
					return l
				}
			}
			i := strings.LastIndex(tag, "-")
			if i < 0 {
				break
			}
			if len(tag)-i-1 == 1 {
				panic(NewUnsupportedOperationException("jago: Locale.lookup truncation of a singleton subtag is not modelled (" + lr.tag + ")"))
			}
			tag = tag[:i]
		}
	}
	return nil
}
