// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// Spring's ResourceBundleMessageSource over UTF-8 property files, as
// Boot configures it: one bundle per locale, each falling back to the
// base bundle, and a locale with no bundle of its own falling back to
// the JVM's default locale when fallback-to-system-locale is on.

type messages struct {
	bundles  map[string]map[string]string // "" is the base bundle
	fallback string
}

func loadMessages(classpath fs.FS, basename, fallback string) (*messages, error) {
	m := &messages{bundles: map[string]map[string]string{}, fallback: fallback}
	dir, base := path.Split(basename)
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(classpath, dir)
	if err != nil {
		return m, nil // no bundles: every message is absent
	}
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasPrefix(name, base) || !strings.HasSuffix(name, ".properties") {
			continue
		}
		locale := strings.TrimSuffix(strings.TrimPrefix(name, base), ".properties")
		if locale != "" {
			if locale[0] != '_' {
				continue
			}
			locale = locale[1:]
		}
		data, err := fs.ReadFile(classpath, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		m.bundles[locale] = parseJavaProperties(string(data))
	}
	return m, nil
}

// candidates are the bundle suffixes Java's ResourceBundle.Control
// consults for a locale written as Locale.toString writes it
// ("zh_TW_#Hant"), most specific first.
func candidates(locale string) ([]string, error) {
	rest, script, scripted := strings.Cut(locale, "#")
	if scripted {
		rest = strings.TrimSuffix(rest, "_")
		if strings.ContainsAny(script, "_-#") {
			return nil, unsupported("locale %q with extensions", locale)
		}
	}
	parts := strings.SplitN(rest, "_", 3)
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	language, region, variant := parts[0], parts[1], parts[2]
	if language == "no" || language == "nb" || language == "nn" {
		return nil, unsupported("Norwegian locale %q", locale)
	}
	if language == "zh" && script == "" {
		switch region {
		case "TW", "HK", "MO":
			script = "Hant"
		case "CN", "SG":
			script = "Hans"
		}
	}
	var variants []string
	for v := variant; v != ""; {
		variants = append(variants, v)
		i := strings.LastIndexByte(v, '_')
		if i < 0 {
			break
		}
		v = v[:i]
	}
	var out []string
	add := func(script, region, variant string) {
		name := language
		if script != "" {
			name += "_" + script
		}
		if region != "" || variant != "" {
			name += "_" + region
		}
		if variant != "" {
			name += "_" + variant
		}
		if name != "" {
			out = append(out, name)
		}
	}
	tier := func(script, region string) {
		for _, v := range variants {
			add(script, region, v)
		}
		if region != "" {
			add(script, region, "")
		}
		add(script, "", "")
	}
	if script != "" {
		r := region
		if language == "zh" && r == "" {
			switch script {
			case "Hant":
				r = "TW"
			case "Hans":
				r = "CN"
			}
		}
		tier(script, r)
	}
	tier("", region)
	return out, nil
}

// chain is the bundles consulted for a locale, most specific first.
// A locale whose order is not modelled (see candidates) has none.
func (m *messages) chain(locale string) []map[string]string {
	own := func(locale string) []map[string]string {
		names, _ := candidates(locale)
		var out []map[string]string
		for _, name := range names {
			if b, ok := m.bundles[name]; ok {
				out = append(out, b)
			}
		}
		return out
	}
	if _, err := candidates(locale); err != nil {
		return nil
	}
	out := own(locale)
	if len(out) == 0 && m.fallback != "" && m.fallback != locale {
		out = own(m.fallback)
	}
	if b, ok := m.bundles[""]; ok {
		out = append(out, b)
	}
	return out
}

// message resolves a key. An absent message is written the way
// Thymeleaf writes it.
func (m *messages) message(key, locale string) (string, error) {
	if _, err := candidates(locale); err != nil {
		return "", err
	}
	for _, b := range m.chain(locale) {
		if v, ok := b[key]; ok {
			return v, nil
		}
	}
	return "??" + key + "_" + locale + "??", nil
}

// parseJavaProperties reads java.util.Properties text from a reader
// (so the characters are already decoded; \uXXXX is still honoured).
func parseJavaProperties(src string) map[string]string {
	out := map[string]string{}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimLeft(lines[i], " \t\f")
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		// A line ending in an odd number of backslashes continues.
		for oddBackslashes(line) && i+1 < len(lines) {
			i++
			line = line[:len(line)-1] + strings.TrimLeft(lines[i], " \t\f")
		}
		// The key ends at the first unescaped '=', ':' or whitespace.
		k := 0
		for k < len(line) {
			c := line[k]
			if c == '\\' {
				k += 2
				continue
			}
			if c == '=' || c == ':' || c == ' ' || c == '\t' || c == '\f' {
				break
			}
			k++
		}
		if k > len(line) {
			k = len(line)
		}
		key := line[:k]
		rest := strings.TrimLeft(line[k:], " \t\f")
		if rest != "" && (rest[0] == '=' || rest[0] == ':') {
			rest = strings.TrimLeft(rest[1:], " \t\f")
		}
		out[unescapeProperty(key)] = unescapeProperty(rest)
	}
	return out
}

func oddBackslashes(s string) bool {
	n := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

func unescapeProperty(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			if c != '\\' {
				b.WriteByte(c)
			}
			continue
		}
		i++
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			if i+4 < len(s) {
				if n, err := strconv.ParseUint(s[i+1:i+5], 16, 16); err == nil {
					r := rune(n)
					i += 4
					// A surrogate pair is two escapes.
					if r >= 0xD800 && r < 0xDC00 && i+6 < len(s) && s[i+1] == '\\' && s[i+2] == 'u' {
						if lo, err := strconv.ParseUint(s[i+3:i+7], 16, 16); err == nil && lo >= 0xDC00 && lo < 0xE000 {
							r = 0x10000 + (r-0xD800)<<10 + (rune(lo) - 0xDC00)
							i += 6
						}
					}
					b.WriteRune(r)
					continue
				}
			}
			b.WriteByte('u')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
