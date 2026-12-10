// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"math/rand"
	"net/url"
	"strings"
)

// The scalar mode draws the values of path variables, query parameters,
// headers, cookies and JSON scalar bodies from the input classes where Go's
// library and the JDK's part: digits of every script, whitespace of every
// Unicode kind, signs, radix prefixes, overflow, empty strings, and the
// letters of boolean and enum names in other cases and scripts. The
// routes are the ones whose handler parameters are the scalar types the
// pack converts.

type parameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Annotations []struct {
		Type       string         `json:"type"`
		Attributes map[string]any `json:"attributes"`
	} `json:"annotations"`
}

// scalarValues are the input classes.
var scalarValues = []string{
	// ASCII integers: signs, zeros, radix prefixes, separators, ranges.
	"0", "1", "12", "+12", "-12", "-0", "+0", "012", "00", "0x1F", "0X1f", "-0x10", "+0x10", "0x", "#1F", "-#1F", "010", "1_000", "1,000", "1e3", "1.5", ".5", "5.", "0.0",
	"127", "128", "-128", "-129", "255", "32767", "32768", "-32768", "-32769", "65536",
	"2147483647", "2147483648", "-2147483648", "-2147483649", "4294967296", "9223372036854775807", "9223372036854775808", "-9223372036854775808", "-9223372036854775809", "99999999999999999999",
	"0x7fffffff", "0x80000000", "0xffffffff", "-0x80000000", "0x7fffffffffffffff", "0x8000000000000000",
	"", " ", "  12  ", "1 2", "- 1", "+ 1", "--1", "+-1", "1-", "1+",
	// Digits of other scripts: fullwidth, Arabic-Indic, extended Arabic-Indic, Devanagari, Thai, Mathematical, superscripts, Roman numerals.
	"１２", "-１２", "+１２", "０", "٣", "١٢", "۱۲", "१२", "๑๒", "១២", "𝟏𝟐", "𝟙", "²", "Ⅻ", "①", "１２.５", "٣.٥", "１e1",
	// Whitespace: every kind a conversion may or may not strip.
	"1\u20032", "1\u20092", "1\u00a02", "1\u20072", "1\u202f2", "1\u30002", "1\u00852", "1\u001f2", "1\u180e2", "1\u200b2", "1\ufeff2", "1\u000b2", "\u00a012", "12\u00a0", "\u200312", "12\u2003", "\t12\t", "\n12\n", "\u000c12", "\u001c12",
	// Boolean words in other cases and scripts.
	"true", "TRUE", "True", "tRuE", "false", "FALSE", "yes", "YES", "no", "NO", "on", "ON", "oN", "off", "OFF", "1", "0", "truе", "TRUE\u00a0", "True\u2003", " true ", "\ttrue", "ｔｒｕｅ", "Kon", "İ", "ı", "ſ", "trueX", "t", "y", "n",
	// UUIDs.
	"123e4567-e89b-12d3-a456-426614174000", "123E4567-E89B-12D3-A456-426614174000", "123e4567e89b12d3a456426614174000", "1-1-1-1-1", "+1-1-1-1-1", "-1-1-1-1-1", "１２３e4567-e89b-12d3-a456-426614174000",
	"123e4567-e89b-12d3-a456-4266141740000", "123e4567-e89b-12d3-a456-42661417400", "123e4567-e89b-12d3-a456-426614174000-1", "g23e4567-e89b-12d3-a456-426614174000", "ｆ23e4567-e89b-12d3-a456-426614174000",
	// Enum constants and near misses.
	"Red", "red", "RED", "Red ", " Red", "Red\u2003", "ＲＥＤ", "Green", "BLUE", "Blue", "", "Purple",
	// Dates and times.
	"2024-01-02", "2024-1-2", "２０２４-０１-０２", "٢٠٢٤-٠١-٠٢", "2024-01-02T03:04:05", "2024-01-02T03:04:05Z", "03:04:05", "03:04", "2024-02-30", "+2024-01-02", "-2024-01-02", "20240102", "2024-01-02 ",
	// Decimals.
	"1.50", "-1.50", "1e400", "1E-400", "NaN", "Infinity", "-Infinity", "0x1p3", "1d", "1f", "1L", "9.99999999999999999", "٣.٥", "1.5e", "1.5e+", "e5",
}

// scalarEncode writes a value into a target: percent-encoded as UTF-8
// (the way a client sends it), or raw when raw is true and the value has no
// reserved characters.
func scalarEncode(rng *rand.Rand, v string) string {
	if chance(rng, 85) {
		return url.PathEscape(v)
	}
	// Raw: the bytes of the value as they are, but for what ends or
	// splits a request target (Go's server answers those itself, before
	// any handler: README, "Declared residue").
	var b strings.Builder
	for _, r := range v {
		if r < 0x21 || r == 0x7f || strings.ContainsRune("#?/%;", r) {
			fmt.Fprintf(&b, "%%%02X", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func scalarQuery(v string) string {
	return url.QueryEscape(v)
}

func attr(p parameter, annotation string) (map[string]any, bool) {
	for _, a := range p.Annotations {
		if strings.HasSuffix(a.Type, "."+annotation) {
			return a.Attributes, true
		}
	}
	return nil, false
}

func nameOf(p parameter, attrs map[string]any) string {
	for _, k := range []string{"name", "value"} {
		if s, ok := attrs[k].(string); ok && s != "" {
			return s
		}
	}
	return p.Name
}

// scalarRequest writes a request to a route in scalar mode: every
// parameter of the handler takes a value of an input class, in the place
// its annotation says.
func scalarRequest(rng *rand.Rand, r route, prefix string) string {
	pattern := "/"
	if len(r.Paths) > 0 {
		pattern = pick(rng, r.Paths)
	}
	// Path variables.
	vars := map[string]string{}
	for _, p := range r.Parameters {
		if attrs, ok := attr(p, "PathVariable"); ok {
			vars[nameOf(p, attrs)] = scalarEncode(rng, pick(rng, scalarValues))
		}
	}
	path := pattern
	for name, v := range vars {
		path = strings.ReplaceAll(path, "{"+name+"}", v)
	}
	// Variables the handler does not bind by name (a regex, a catch-all).
	path = fill(rng, path)
	var q []string
	var headers []string
	var cookies []string
	body := ""
	hasBody := false
	for _, p := range r.Parameters {
		switch {
		case isAnnotated(p, "RequestParam"):
			attrs, _ := attr(p, "RequestParam")
			if chance(rng, 92) {
				q = append(q, url.QueryEscape(nameOf(p, attrs))+"="+scalarQuery(pick(rng, scalarValues)))
				if chance(rng, 10) {
					q = append(q, url.QueryEscape(nameOf(p, attrs))+"="+scalarQuery(pick(rng, scalarValues)))
				}
			}
		case isAnnotated(p, "RequestHeader"):
			attrs, _ := attr(p, "RequestHeader")
			if chance(rng, 92) {
				headers = append(headers, nameOf(p, attrs)+": "+headerSafe(pick(rng, scalarValues)))
			}
		case isAnnotated(p, "CookieValue"):
			attrs, _ := attr(p, "CookieValue")
			if chance(rng, 92) {
				cookies = append(cookies, nameOf(p, attrs)+"="+cookieSafe(pick(rng, scalarValues)))
			}
		case isAnnotated(p, "RequestBody"):
			hasBody = true
			v := pick(rng, scalarValues)
			switch {
			case chance(rng, 40):
				body = jsonString(v)
			case chance(rng, 50):
				body = v
			default:
				body = v
			}
		}
	}
	method := "GET"
	if len(r.Methods) > 0 {
		method = pick(rng, r.Methods)
	}
	target := prefix + path
	if len(q) > 0 {
		target += "?" + strings.Join(q, "&")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", method, target)
	b.WriteString("Accept: application/json\n")
	if hasBody {
		fmt.Fprintf(&b, "Content-Type: application/json\n")
	}
	for _, h := range headers {
		b.WriteString(h + "\n")
	}
	if len(cookies) > 0 {
		b.WriteString("Cookie: " + strings.Join(cookies, "; ") + "\n")
	}
	if hasBody && body != "" {
		fmt.Fprintf(&b, ">> %q\n", body)
	}
	return b.String()
}

func isAnnotated(p parameter, annotation string) bool {
	_, ok := attr(p, annotation)
	return ok
}

// headerSafe leaves out the control characters a header value cannot hold
// (both servers answer 400, with different pages: README, "Declared
// residue"), but keeps the tab.
func headerSafe(v string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, v)
}

// cookieSafe leaves out the characters that end a cookie pair.
func cookieSafe(v string) string {
	return strings.NewReplacer(";", "", ",", "").Replace(headerSafe(v))
}

func jsonString(v string) string {
	b := strings.Builder{}
	b.WriteByte('"')
	for _, r := range v {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
