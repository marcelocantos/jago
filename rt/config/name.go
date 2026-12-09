// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strings"
	"unicode"
)

// elemType is Spring Boot's ElementType for one element of a
// configuration property name.
type elemType int

const (
	typeEmpty elemType = iota
	typeUniform
	typeDashed
	typeNonUniform
	typeIndexed
	typeNumericallyIndexed
)

func (t elemType) indexed() bool { return t == typeIndexed || t == typeNumericallyIndexed }

// element is one dot-separated part of a name: the text without the
// brackets of an index, and how Boot classified it.
type element struct {
	text string
	typ  elemType
}

// propName is a ConfigurationPropertyName: the unit in which Boot
// compares property names, ignoring case, dashes and underscores.
type propName struct {
	elems []element
}

func isAlpha(c rune) bool   { return c >= 'a' && c <= 'z' }
func isNumeric(c rune) bool { return c >= '0' && c <= '9' }
func isAlnum(c rune) bool   { return isAlpha(c) || isNumeric(c) }
func isValidNameChar(c rune, index int) bool {
	return isAlpha(c) || isNumeric(c) || (index != 0 && c == '-')
}

func updateType(existing elemType, c rune, index int) elemType {
	if existing.indexed() {
		if existing == typeNumericallyIndexed && !isNumeric(c) {
			return typeIndexed
		}
		return existing
	}
	if existing == typeEmpty && isValidNameChar(c, index) {
		return typeUniform
	}
	if existing == typeUniform && c == '-' {
		return typeDashed
	}
	if !isValidNameChar(c, index) {
		return typeNonUniform
	}
	return existing
}

// parseElements is Boot's ElementsParser. sep is '.' for property
// names and '_' for environment variable names. process, when not nil,
// rewrites each element's text (the environment mapper lower-cases it).
func parseElements(s string, sep rune, process func(string) string) []element {
	runes := []rune(s)
	var out []element
	open := 0
	start := 0
	typ := typeEmpty
	add := func(from, to int, t elemType) {
		if to-from < 1 || t == typeEmpty {
			return
		}
		text := string(runes[from:to])
		if process != nil {
			text = process(text)
		}
		out = append(out, element{text: text, typ: t})
	}
	for i, c := range runes {
		switch {
		case c == '[':
			if open == 0 {
				add(start, i, typ)
				start = i + 1
				typ = typeNumericallyIndexed
			}
			open++
		case c == ']':
			open--
			if open == 0 {
				add(start, i, typ)
				start = i + 1
				typ = typeEmpty
			}
		case !typ.indexed() && c == sep:
			add(start, i, typ)
			start = i + 1
			typ = typeEmpty
		default:
			typ = updateType(typ, c, i-start)
		}
	}
	if open != 0 {
		typ = typeNonUniform
	}
	add(start, len(runes), typ)
	return out
}

// strictName is ConfigurationPropertyName.of(name, true): the name as
// Environment.getProperty sees it, or false when it is not a valid
// canonical name (upper case, underscores, empty elements, ...).
func strictName(s string) (*propName, bool) {
	if s == "" || s[0] == '.' || s[len(s)-1] == '.' {
		return nil, false
	}
	elems := parseElements(s, '.', nil)
	if len(elems) == 0 {
		return nil, false
	}
	for _, e := range elems {
		if e.typ == typeNonUniform {
			return nil, false
		}
	}
	return &propName{elems: elems}, true
}

// adaptName is ConfigurationPropertyName.adapt(name, '.'): any
// property source key, however spelled.
func adaptName(s string) *propName {
	elems := parseElements(s, '.', nil)
	if len(elems) == 0 {
		return nil
	}
	return &propName{elems: elems}
}

// adaptEnvName is the SystemEnvironmentPropertyMapper's reading of an
// environment variable name: split at '_', lower-cased, numbers are
// indexes. Names with characters an environment variable normally
// does not have are not mapped.
func adaptEnvName(s string) *propName {
	for _, c := range s {
		if !(c == '_' || isAlnum(unicode.ToLower(c))) {
			return nil
		}
	}
	elems := parseElements(s, '_', strings.ToLower)
	if len(elems) == 0 {
		return nil
	}
	for i := range elems {
		if allDigits(elems[i].text) {
			elems[i].typ = typeNumericallyIndexed
		}
	}
	return &propName{elems: elems}
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !isNumeric(c) {
			return false
		}
	}
	return true
}

// equals is ConfigurationPropertyName.equals: element by element,
// indexed elements exactly, the others ignoring case and every
// character that is not a letter or digit.
func (n *propName) equals(o *propName) bool {
	if len(n.elems) != len(o.elems) {
		return false
	}
	for i := range n.elems {
		if !elementEquals(n.elems[i], o.elems[i]) {
			return false
		}
	}
	return true
}

// hasPrefix reports whether p is a proper ancestor of n.
func (n *propName) hasPrefix(p *propName) bool {
	if len(n.elems) <= len(p.elems) {
		return false
	}
	for i := range p.elems {
		if !elementEquals(n.elems[i], p.elems[i]) {
			return false
		}
	}
	return true
}

func (t elemType) fastEquality() bool { return t == typeUniform || t == typeNumericallyIndexed }
func (t elemType) dashIgnoring() bool { return t.fastEquality() || t == typeDashed }

func elementEquals(a, b element) bool {
	x, y := []rune(a.text), []rune(b.text)
	switch {
	case a.typ.fastEquality() && b.typ.fastEquality():
		return string(x) == string(y)
	case a.typ.dashIgnoring() && b.typ.dashIgnoring():
		return dashIgnoringEquals(x, y)
	}
	return defaultEquals(a, b, x, y)
}

func dashIgnoringEquals(x, y []rune) bool {
	i1, i2 := 0, 0
	for i1 < len(x) {
		if i2 >= len(y) {
			return false
		}
		switch {
		case x[i1] == '-':
			i1++
		case y[i2] == '-':
			i2++
		case x[i1] != y[i2]:
			return false
		default:
			i1++
			i2++
		}
	}
	for ; i2 < len(y); i2++ {
		if y[i2] != '-' {
			return false
		}
	}
	return true
}

func defaultEquals(a, b element, x, y []rune) bool {
	ia, ib := a.typ.indexed(), b.typ.indexed()
	i1, i2 := 0, 0
	for i1 < len(x) {
		if i2 >= len(y) {
			return remainderNotAlnum(x, i1)
		}
		c1, c2 := x[i1], y[i2]
		if !ia {
			c1 = unicode.ToLower(c1)
		}
		if !ib {
			c2 = unicode.ToLower(c2)
		}
		switch {
		case !ia && !isAlnum(c1):
			i1++
		case !ib && !isAlnum(c2):
			i2++
		case c1 != c2:
			return false
		default:
			i1++
			i2++
		}
	}
	if i2 < len(y) {
		if ib {
			return false
		}
		for ; i2 < len(y); i2++ {
			if isAlnum(unicode.ToLower(y[i2])) {
				return false
			}
		}
	}
	return true
}

func remainderNotAlnum(x []rune, from int) bool {
	for ; from < len(x); from++ {
		if isAlnum(unicode.ToLower(x[from])) {
			return false
		}
	}
	return true
}

// uniform is Form.UNIFORM of element i: lower-case letters and digits.
func (n *propName) uniform(i int) string {
	e := n.elems[i]
	if e.typ.indexed() {
		return e.text
	}
	var b strings.Builder
	for _, c := range e.text {
		c = unicode.ToLower(c)
		if isAlnum(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// original is Form.ORIGINAL of element i.
func (n *propName) original(i int) string {
	e := n.elems[i]
	if e.typ.indexed() || e.typ != typeNonUniform {
		return e.text
	}
	var b strings.Builder
	for j, c := range []rune(e.text) {
		if c == '_' || isValidNameChar(unicode.ToLower(c), j) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// envCandidates are the environment variable names Boot's
// SystemEnvironmentPropertyMapper derives from a property name.
func (n *propName) envCandidates() []string {
	var u, l []string
	for i := range n.elems {
		u = append(u, strings.ToUpper(n.uniform(i)))
		l = append(l, strings.ToUpper(strings.ReplaceAll(n.original(i), "-", "_")))
	}
	a, b := strings.Join(u, "_"), strings.Join(l, "_")
	if a == b {
		return []string{a}
	}
	return []string{a, b}
}

// keyAfter is the binder's map key for the elements after the first
// n: original forms joined by dots.
func (n *propName) keyAfter(skip int) string {
	var parts []string
	for i := skip; i < len(n.elems); i++ {
		parts = append(parts, n.original(i))
	}
	return strings.Join(parts, ".")
}
