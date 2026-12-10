// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
	"unicode"
)

// This file is Spring Boot's ConfigurationPropertyName: the unit in which
// Boot compares property names, ignoring case, dashes and underscores.
// It is a port, element types and short cuts included, because Boot's
// answers depend on them (a name parsed from "qk." is not equal to "qk",
// because both print as their source text and the texts differ).

// elemType is ConfigurationPropertyName.ElementType.
type elemType uint8

const (
	typeEmpty elemType = iota
	typeUniform
	typeDashed
	typeNonUniform
	typeIndexed
	typeNumericallyIndexed
)

func (t elemType) indexed() bool { return t == typeIndexed || t == typeNumericallyIndexed }
func (t elemType) fastEquality() bool {
	return t == typeUniform || t == typeNumericallyIndexed
}
func (t elemType) dashIgnoring() bool { return t.fastEquality() || t == typeDashed }

// element is one element of a name: its characters (for an index, the
// text between the brackets) and type.
type element struct {
	text       []rune
	typ        elemType
	start, end int // positions in the parsed source; used by the short cut
	hash       int32
	hashed     bool
}

// cpName is a ConfigurationPropertyName.
type cpName struct {
	elems []element
	// source is the text the name was parsed from; parsed reports that
	// the elements are still slices of it (Elements.resolved == null):
	// only then can toString and equals use the source as it is.
	source []rune
	parsed bool
	hash   int32
	hashed bool
	str    string
	strSet bool
}

var emptyName = &cpName{parsed: true}

func isAlphaChar(c rune) bool   { return c >= 'a' && c <= 'z' }
func isNumericChar(c rune) bool { return c >= '0' && c <= '9' }
func isAlnumChar(c rune) bool   { return isAlphaChar(c) || isNumericChar(c) }
func isValidNameChar(c rune, index int) bool {
	return isAlphaChar(c) || isNumericChar(c) || (index != 0 && c == '-')
}

func updateType(existing elemType, c rune, index int) elemType {
	if existing.indexed() {
		if existing == typeNumericallyIndexed && !isNumericChar(c) {
			return typeIndexed
		}
		return existing
	}
	if existing == typeEmpty && isValidNameChar(c, index) {
		if index == 0 {
			return typeUniform
		}
		return typeNonUniform
	}
	if existing == typeUniform && c == '-' {
		return typeDashed
	}
	if !isValidNameChar(c, index) {
		if existing == typeEmpty && !isValidNameChar(javaLowerChar(c), index) {
			return typeEmpty
		}
		return typeNonUniform
	}
	return existing
}

// errResolvedElement is the Assert in ElementsParser.add: a processed
// element that parses as more than one element.
var errResolvedElement = fmt.Errorf("config: resolved element must not contain multiple elements")

// parseElements is ElementsParser.parse. process, when not nil, rewrites
// each element's text (the environment variable mapper) and the element
// takes the type of its rewritten text.
func parseElements(src []rune, sep rune, process func(string) string) ([]element, bool, error) {
	var out []element
	open := 0
	start := 0
	typ := typeEmpty
	resolved := false
	add := func(from, to int, t elemType) error {
		if to-from < 1 || t == typeEmpty {
			return nil
		}
		e := element{text: src[from:to], typ: t, start: from, end: to}
		if process != nil {
			resolved = true
			r := []rune(process(string(src[from:to])))
			sub, _, _ := parseElements(r, '.', nil)
			if len(sub) != 1 {
				return errResolvedElement
			}
			e.text = sub[0].text
			e.typ = sub[0].typ
		}
		out = append(out, e)
		return nil
	}
	for i, c := range src {
		var err error
		switch {
		case c == '[':
			if open == 0 {
				err = add(start, i, typ)
				start = i + 1
				typ = typeNumericallyIndexed
			}
			open++
		case c == ']':
			open--
			if open == 0 {
				err = add(start, i, typ)
				start = i + 1
				typ = typeEmpty
			}
		case !typ.indexed() && c == sep:
			err = add(start, i, typ)
			start = i + 1
			typ = typeEmpty
		default:
			typ = updateType(typ, c, i-start)
		}
		if err != nil {
			return nil, false, err
		}
	}
	if open != 0 {
		typ = typeNonUniform
	}
	if err := add(start, len(src), typ); err != nil {
		return nil, false, err
	}
	return out, resolved, nil
}

// nameOf is ConfigurationPropertyName.of(name, true): nil when the name
// is not a valid canonical name.
func nameOf(s string) *cpName {
	n, err := nameOfStrict(s)
	if err != nil {
		return nil
	}
	return n
}

// nameOfStrict is ConfigurationPropertyName.of(name): an
// InvalidConfigurationPropertyNameException when the name is not valid.
func nameOfStrict(s string) (*cpName, error) {
	if s == "" {
		return emptyName, nil
	}
	if s[0] == '.' || s[len(s)-1] == '.' || s[len(s)-1] == '[' {
		return nil, fmt.Errorf("config: Configuration property name '%s' is not valid", s)
	}
	src := []rune(s)
	elems, _, _ := parseElements(src, '.', nil)
	for _, e := range elems {
		if e.typ == typeNonUniform {
			return nil, fmt.Errorf("config: Configuration property name '%s' is not valid", s)
		}
	}
	return &cpName{elems: elems, source: src, parsed: true}, nil
}

func mustName(s string) *cpName {
	n, err := nameOfStrict(s)
	if err != nil {
		panic("config: bad built-in name " + s)
	}
	return n
}

// adaptName is ConfigurationPropertyName.adapt(name, sep, processor); an
// error is the processor's element splitting in two.
func adaptName(s string, sep rune, process func(string) string) (*cpName, error) {
	if s == "" {
		return emptyName, nil
	}
	src := []rune(s)
	elems, resolved, err := parseElements(src, sep, process)
	if err != nil {
		return nil, err
	}
	if len(elems) == 0 {
		return emptyName, nil
	}
	return &cpName{elems: elems, source: src, parsed: !resolved}, nil
}

func (n *cpName) isEmpty() bool { return len(n.elems) == 0 }
func (n *cpName) size() int     { return len(n.elems) }

func (n *cpName) isIndexed(i int) bool { return n.elems[i].typ.indexed() }

func (n *cpName) lastIndexed() bool { return len(n.elems) > 0 && n.isIndexed(len(n.elems)-1) }

// canShortcut is Elements.canShortcutWithSource.
func (n *cpName) canShortcut(a, b elemType) bool {
	if !n.parsed {
		return false
	}
	for i, e := range n.elems {
		if e.typ != a && e.typ != b {
			return false
		}
		if i > 0 && n.elems[i-1].end+1 != e.start {
			return false
		}
	}
	return true
}

type form int

const (
	formOriginal form = iota
	formDashed
	formUniform
)

// element is getElement(i, form).
func (n *cpName) element(i int, f form) string {
	e := n.elems[i]
	if e.typ.indexed() {
		return string(e.text)
	}
	switch f {
	case formOriginal:
		if e.typ != typeNonUniform {
			return string(e.text)
		}
		return convertElement(e.text, false, func(c rune, i int) bool {
			return c == '_' || isValidNameChar(javaLowerChar(c), i)
		})
	case formDashed:
		if e.typ == typeUniform || e.typ == typeDashed {
			return string(e.text)
		}
		return convertElement(e.text, true, isValidNameChar)
	}
	if e.typ == typeUniform {
		return string(e.text)
	}
	return convertElement(e.text, true, func(c rune, _ int) bool { return isAlnumChar(c) })
}

func convertElement(text []rune, lower bool, keep func(rune, int) bool) string {
	var b strings.Builder
	for i, c := range text {
		if lower {
			c = javaLowerChar(c)
		}
		if keep(c, i) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// String is toString(): the source text when it can be used as it is,
// otherwise elements in dashed form joined by dots, indexes in brackets.
func (n *cpName) String() string {
	if n.strSet {
		return n.str
	}
	var s string
	if n.canShortcut(typeUniform, typeDashed) {
		s = string(n.source)
	} else {
		var b strings.Builder
		for i := range n.elems {
			if n.isIndexed(i) {
				b.WriteString("[" + n.element(i, formOriginal) + "]")
				continue
			}
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(n.element(i, formDashed))
		}
		s = b.String()
	}
	n.str, n.strSet = s, true
	return s
}

// systemEnvironmentForm is toString(SYSTEM_ENVIRONMENT) (legacy false)
// or toString(LEGACY_SYSTEM_ENVIRONMENT) (legacy true).
func (n *cpName) systemEnvironmentForm(legacy bool) string {
	parts := make([]string, len(n.elems))
	for i := range n.elems {
		if legacy {
			parts[i] = strings.ReplaceAll(n.element(i, formOriginal), "-", "_")
		} else {
			parts[i] = n.element(i, formUniform)
		}
	}
	return strings.Join(parts, "_")
}

func (n *cpName) elemHash(i int) int32 {
	e := &n.elems[i]
	if e.hashed {
		return e.hash
	}
	var h int32
	for _, c := range e.text {
		if !e.typ.indexed() {
			c = javaLowerChar(c)
		}
		if isAlnumChar(c) {
			h = 31*h + int32(c)
		}
	}
	e.hash, e.hashed = h, true
	return h
}

// hashCode is ConfigurationPropertyName.hashCode.
func (n *cpName) hashCode() int32 {
	if !n.hashed {
		var h int32
		for i := range n.elems {
			h = 31*h + n.elemHash(i)
		}
		n.hash, n.hashed = h, true
	}
	return n.hash
}

// equals is ConfigurationPropertyName.equals.
func (n *cpName) equals(o *cpName) bool {
	if n == o {
		return true
	}
	if len(n.elems) != len(o.elems) {
		return false
	}
	if n.canShortcut(typeUniform, typeUniform) && o.canShortcut(typeUniform, typeUniform) {
		return n.String() == o.String()
	}
	if n.hashCode() != o.hashCode() {
		return false
	}
	if n.String() == o.String() {
		return true
	}
	return n.prefixElementsEqual(o)
}

// prefixElementsEqual is endsWithElementsEqualTo: every element of n
// equals the element of o at the same position.
func (n *cpName) prefixElementsEqual(o *cpName) bool {
	for i := len(n.elems) - 1; i >= 0; i-- {
		if !elementEquals(n.elems[i], o.elems[i]) {
			return false
		}
	}
	return true
}

// isAncestorOf reports whether n is a proper prefix of o.
func (n *cpName) isAncestorOf(o *cpName) bool {
	if len(n.elems) >= len(o.elems) {
		return false
	}
	return n.prefixElementsEqual(o)
}

func (n *cpName) isParentOf(o *cpName) bool {
	return len(n.elems) == len(o.elems)-1 && n.isAncestorOf(o)
}

func elementEquals(a, b element) bool {
	switch {
	case a.typ.fastEquality() && b.typ.fastEquality():
		return string(a.text) == string(b.text)
	case a.typ.dashIgnoring() && b.typ.dashIgnoring():
		return dashIgnoringEquals(a, b)
	}
	return defaultEquals(a, b)
}

func dashIgnoringEquals(a, b element) bool {
	x, y := a.text, b.text
	i1, i2 := 0, 0
	for i1 < len(x) {
		if i2 >= len(y) {
			return remainderIsDashes(a, i1)
		}
		switch c1, c2 := x[i1], y[i2]; {
		case c1 == '-':
			i1++
		case c2 == '-':
			i2++
		case c1 != c2:
			return false
		default:
			i1++
			i2++
		}
	}
	if i2 < len(y) {
		if b.typ.indexed() {
			return false
		}
		for ; i2 < len(y); i2++ {
			if y[i2] != '-' {
				return false
			}
		}
	}
	return true
}

func defaultEquals(a, b element) bool {
	x, y := a.text, b.text
	ia, ib := a.typ.indexed(), b.typ.indexed()
	i1, i2 := 0, 0
	for i1 < len(x) {
		if i2 >= len(y) {
			return remainderNotAlnum(a, i1)
		}
		c1, c2 := x[i1], y[i2]
		if !ia {
			c1 = javaLowerChar(c1)
		}
		if !ib {
			c2 = javaLowerChar(c2)
		}
		switch {
		case !ia && !isAlnumChar(c1):
			i1++
		case !ib && !isAlnumChar(c2):
			i2++
		case c1 != c2:
			return false
		default:
			i1++
			i2++
		}
	}
	if i2 < len(y) {
		return remainderNotAlnum(b, i2)
	}
	return true
}

func remainderNotAlnum(e element, from int) bool {
	if e.typ.indexed() {
		return false
	}
	for ; from < len(e.text); from++ {
		if isAlnumChar(javaLowerChar(e.text[from])) {
			return false
		}
	}
	return true
}

func remainderIsDashes(e element, from int) bool {
	if e.typ.indexed() {
		return false
	}
	for ; from < len(e.text); from++ {
		if e.text[from] != '-' {
			return false
		}
	}
	return true
}

// derived builds a name whose elements are no longer slices of a parsed
// source (Elements.resolved != null after append, chop and subName).
func derived(elems []element) *cpName {
	return &cpName{elems: elems}
}

// chop is chop(size).
func (n *cpName) chop(size int) *cpName {
	if size >= len(n.elems) {
		return n
	}
	// Elements are not changed once parsed, so a prefix can share them.
	return derived(n.elems[:size:size])
}

// parent is getParent.
func (n *cpName) parent() *cpName {
	if len(n.elems) <= 1 {
		return emptyName
	}
	return n.chop(len(n.elems) - 1)
}

// appendName is append(ConfigurationPropertyName).
func (n *cpName) appendName(o *cpName) *cpName {
	return derived(append(append([]element(nil), n.elems...), o.elems...))
}

// appendIndex is append("[i]").
func (n *cpName) appendIndex(i int) *cpName {
	t := []rune(fmt.Sprint(i))
	return derived(append(append([]element(nil), n.elems...), element{text: t, typ: typeNumericallyIndexed}))
}

// appendString is append(String suffix): the suffix parsed as a name.
func (n *cpName) appendString(s string) (*cpName, error) {
	if s == "" {
		return n, nil
	}
	o, err := nameOfStrict(s)
	if err != nil {
		return nil, err
	}
	return n.appendName(o), nil
}

// hasDashedElement is hasDashedElement.
func (n *cpName) hasDashedElement() bool {
	for i := range n.elems {
		if strings.Contains(n.element(i, formDashed), "-") {
			return true
		}
	}
	return false
}

// legacyEnvironmentName is asSystemEnvironmentLegacyName: dashes as dots.
func (n *cpName) legacyEnvironmentName() *cpName {
	parts := make([]string, len(n.elems))
	for i := range n.elems {
		parts[i] = strings.ReplaceAll(n.element(i, formDashed), "-", ".")
	}
	return nameOf(strings.Join(parts, "."))
}

// envElementProcessor is SystemEnvironmentPropertyMapper.processElementValue.
func envElementProcessor(v string) string {
	r := javaLower(v)
	allDigits := true
	for _, c := range r {
		if !unicode.IsDigit(c) {
			allDigits = false
		}
	}
	if allDigits {
		return "[" + r + "]"
	}
	return r
}

// nameSet is a set or map keyed by names under Boot's equality, in
// insertion order (a LinkedHashMap or HashSet of names whose order does
// not matter here).
type nameSet[V any] struct {
	byHash map[int32][]int
	keys   []*cpName
	vals   []V
}

func (s *nameSet[V]) find(n *cpName) int {
	for _, i := range s.byHash[n.hashCode()] {
		if s.keys[i].equals(n) {
			return i
		}
	}
	return -1
}

func (s *nameSet[V]) get(n *cpName) (V, bool) {
	if i := s.find(n); i >= 0 {
		return s.vals[i], true
	}
	var zero V
	return zero, false
}

// put adds the key if it is absent and returns its slot.
func (s *nameSet[V]) slot(n *cpName) *V {
	if i := s.find(n); i >= 0 {
		return &s.vals[i]
	}
	if s.byHash == nil {
		s.byHash = map[int32][]int{}
	}
	h := n.hashCode()
	s.byHash[h] = append(s.byHash[h], len(s.keys))
	s.keys = append(s.keys, n)
	var zero V
	s.vals = append(s.vals, zero)
	return &s.vals[len(s.vals)-1]
}

func (s *nameSet[V]) contains(n *cpName) bool { return s.find(n) >= 0 }
