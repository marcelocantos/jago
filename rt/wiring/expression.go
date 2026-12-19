// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

// ExpressionCondition is the class a @ConditionalOnExpression guard
// carries when its expression is in the slice Go evaluates
// (ParseExpression); any other expression keeps Boot's
// OnExpressionCondition and stays opaque, a build question.
const ExpressionCondition = "jago/Expression"

// Expr is a @ConditionalOnExpression expression evaluated as Boot's
// OnExpressionCondition does: first every ${…} placeholder in the whole
// text is replaced (Environment.resolvePlaceholders: lenient, so one
// with neither value nor default stays as written), then the result is
// parsed and evaluated as SpEL. Go parses a strict subset of SpEL with
// SpEL's own precedence:
//
//	or      and (('||' | 'or') and)*
//	and     rel (('&&' | 'and') rel)*
//	rel     unary [('==' | '!=' | '>' | '>=' | '<' | '<=' | eq ne gt ge lt le) unary]
//	unary   ('!' | 'not' | '-') unary | primary
//	primary atom ('.' 'length' '(' ')')*
//	atom    true | false | null | integer | 'string' | "string" | '(' or ')'
//
// with keywords in any case, and evaluated as SpEL evaluates it:
// logical operators take booleans, and strings converted as Spring's
// StringToBooleanConverter does; == and != compare any two values (of
// different kinds they are unequal); ordering compares integers,
// strings by UTF-16 unit, booleans, and null below everything;
// .length() counts UTF-16 units; the result is a boolean, and null
// counts as false. Anything else, in the expression or in what a
// property substitutes into it, is an error, never a guess: Boot's
// context fails on most of it, and the rest is outside what jago
// evaluates.
// rt/wiring/testdata/expressions.jvm.tsv records Boot 4.0.2's answers.
type Expr struct {
	template string
	keys     []string
}

// ParseExpression admits an expression whose text, with every
// placeholder standing for a value, is in the subset. The keys it reads
// are its placeholders'.
func ParseExpression(s string) (*Expr, error) {
	// OnExpressionCondition wraps the text in #{…} unless it starts so.
	if strings.HasPrefix(s, "#{") {
		if !strings.HasSuffix(s, "}") || strings.Count(s, "#{") != 1 {
			return nil, fmt.Errorf("expression %q: a template beside the #{…} expression", s)
		}
		s = s[2 : len(s)-1]
	}
	if strings.Contains(s, `\$`) {
		return nil, fmt.Errorf("expression %q: an escaped placeholder", s)
	}
	var keys []string
	shape, err := substitute(s, func(key, def string, hasDefault bool) (string, error) {
		if key == "" {
			return "", fmt.Errorf("expression %q: a placeholder with no key", s)
		}
		if strings.Contains(def, "${") {
			return "", fmt.Errorf("expression %q: a placeholder in a default", s)
		}
		keys = append(keys, key)
		return "true", nil
	})
	if err != nil {
		return nil, err
	}
	if _, err := parseSpEL(shape); err != nil {
		return nil, fmt.Errorf("expression %q: %w", s, err)
	}
	return &Expr{template: s, keys: keys}, nil
}

// Keys lists the properties the expression reads, in order.
func (e *Expr) Keys() []string { return append([]string(nil), e.keys...) }

// Eval evaluates the expression against env as Boot does.
func (e *Expr) Eval(env Env) (bool, error) {
	text, err := substitute(e.template, func(key, def string, hasDefault bool) (string, error) {
		return resolveValue(env, key, def, hasDefault, map[string]bool{})
	})
	if err != nil {
		return false, err
	}
	n, err := parseSpEL(text)
	if err != nil {
		return false, fmt.Errorf("@ConditionalOnExpression %q: %q is outside the SpEL jago evaluates: %w", e.template, text, err)
	}
	v, err := n.eval()
	if err != nil {
		return false, fmt.Errorf("@ConditionalOnExpression %q (%q): %w", e.template, text, err)
	}
	switch v.kind {
	case kBool:
		return v.b, nil
	case kNull:
		// OnExpressionCondition: result != null && (Boolean) result.
		return false, nil
	}
	return false, fmt.Errorf("@ConditionalOnExpression %q (%q): the result is %s, not a boolean", e.template, text, v.kind)
}

// resolveValue is PropertyPlaceholderHelper's value for one
// placeholder: the property, else the default, each with its own
// placeholders resolved; with neither, the placeholder as written.
func resolveValue(env Env, key, def string, hasDefault bool, seen map[string]bool) (string, error) {
	if seen[key] {
		return "", fmt.Errorf("@ConditionalOnExpression: circular placeholder reference %q", key)
	}
	v, ok := env.Get(key)
	if !ok {
		if !hasDefault {
			return "${" + key + "}", nil
		}
		v = def
	}
	seen[key] = true
	defer delete(seen, key)
	return substitute(v, func(k, d string, h bool) (string, error) { return resolveValue(env, k, d, h, seen) })
}

// substitute replaces each ${key[:default]} in s, braces balanced, by
// what f returns for it. Text after an unclosed ${ is left as written.
func substitute(s string, f func(key, def string, hasDefault bool) (string, error)) (string, error) {
	var b strings.Builder
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			b.WriteString(s)
			return b.String(), nil
		}
		b.WriteString(s[:i])
		depth, end := 0, -1
		for j := i + 2; j < len(s) && end < 0; j++ {
			switch {
			case strings.HasPrefix(s[j:], "${"):
				depth++
				j++
			case s[j] == '}' && depth == 0:
				end = j
			case s[j] == '}':
				depth--
			}
		}
		if end < 0 {
			b.WriteString(s[i:])
			return b.String(), nil
		}
		body := s[i+2 : end]
		key, def, has := strings.Cut(body, ":")
		if strings.Contains(key, "${") {
			return "", fmt.Errorf("a placeholder %q whose key is itself a placeholder", body)
		}
		v, err := f(key, def, has)
		if err != nil {
			return "", err
		}
		b.WriteString(v)
		s = s[end+1:]
	}
}

// ---- the SpEL subset

type kind int

const (
	kNull kind = iota
	kBool
	kInt
	kString
)

func (k kind) String() string {
	return [...]string{"null", "a boolean", "an integer", "a string"}[k]
}

type value struct {
	kind kind
	b    bool
	i    int64
	s    string
}

type node struct {
	op   string // literal, or, and, not, neg, length, == != > >= < <=
	lit  value
	a, b *node
}

func parseSpEL(s string) (*node, error) {
	toks, err := tokenize(s)
	if err != nil {
		return nil, err
	}
	p := &spelParser{toks: toks}
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.i != len(p.toks) {
		return nil, fmt.Errorf("unexpected %q", p.toks[p.i].text)
	}
	return n, nil
}

type token struct {
	kind string // op, word, int, string
	text string
	s    string // a string literal's value
}

func tokenize(s string) ([]token, error) {
	var out []token
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '\'' || c == '"':
			var b strings.Builder
			j := i + 1
			for {
				if j >= len(s) {
					return nil, fmt.Errorf("unterminated string literal")
				}
				if s[j] == c {
					if j+1 < len(s) && s[j+1] == c {
						b.WriteByte(c)
						j += 2
						continue
					}
					break
				}
				b.WriteByte(s[j])
				j++
			}
			out = append(out, token{kind: "string", text: s[i : j+1], s: b.String()})
			i = j + 1
		case c >= '0' && c <= '9':
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j < len(s) && (isLetter(s[j]) || s[j] == '.' && j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9') {
				return nil, fmt.Errorf("a number literal %q other than a decimal int", s[i:min(j+2, len(s))])
			}
			out = append(out, token{kind: "int", text: s[i:j]})
			i = j
		case isLetter(c):
			j := i
			for j < len(s) && (isLetter(s[j]) || s[j] >= '0' && s[j] <= '9') {
				j++
			}
			out = append(out, token{kind: "word", text: s[i:j]})
			i = j
		default:
			op := ""
			// ++ and -- are SpEL's increment and decrement, which
			// nothing here accepts.
			for _, o := range []string{"++", "--", "||", "&&", "==", "!=", ">=", "<=", ">", "<", "!", "(", ")", ".", "-"} {
				if strings.HasPrefix(s[i:], o) {
					op = o
					break
				}
			}
			if op == "" {
				return nil, fmt.Errorf("%q", s[i:i+1])
			}
			out = append(out, token{kind: "op", text: op})
			i += len(op)
		}
	}
	return out, nil
}

func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$'
}

type spelParser struct {
	toks []token
	i    int
}

// is consumes the next token when it is one of alts: an operator, or a
// keyword in any case.
func (p *spelParser) is(alts ...string) (string, bool) {
	if p.i >= len(p.toks) {
		return "", false
	}
	t := p.toks[p.i]
	for _, a := range alts {
		if t.kind == "op" && t.text == a || t.kind == "word" && strings.EqualFold(t.text, a) {
			p.i++
			return a, true
		}
	}
	return "", false
}

func (p *spelParser) or() (*node, error) {
	l, err := p.and()
	for err == nil {
		if _, ok := p.is("||", "or"); !ok {
			break
		}
		var r *node
		if r, err = p.and(); err == nil {
			l = &node{op: "or", a: l, b: r}
		}
	}
	return l, err
}

func (p *spelParser) and() (*node, error) {
	l, err := p.rel()
	for err == nil {
		if _, ok := p.is("&&", "and"); !ok {
			break
		}
		var r *node
		if r, err = p.rel(); err == nil {
			l = &node{op: "and", a: l, b: r}
		}
	}
	return l, err
}

var textualRel = map[string]string{"eq": "==", "ne": "!=", "gt": ">", "ge": ">=", "lt": "<", "le": "<="}

func (p *spelParser) rel() (*node, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	op, ok := p.is("==", "!=", ">=", "<=", ">", "<", "eq", "ne", "gt", "ge", "lt", "le")
	if !ok {
		return l, nil
	}
	if t, ok := textualRel[op]; ok {
		op = t
	}
	r, err := p.unary()
	if err != nil {
		return nil, err
	}
	return &node{op: op, a: l, b: r}, nil
}

func (p *spelParser) unary() (*node, error) {
	if _, ok := p.is("!", "not"); ok {
		a, err := p.unary()
		return &node{op: "not", a: a}, err
	}
	if _, ok := p.is("-"); ok {
		a, err := p.unary()
		return &node{op: "neg", a: a}, err
	}
	n, err := p.atom()
	for err == nil {
		if _, ok := p.is("."); !ok {
			break
		}
		if _, ok := p.is("length"); !ok {
			return nil, fmt.Errorf("a method other than length()")
		}
		if _, ok := p.is("("); !ok {
			return nil, fmt.Errorf("length without ()")
		}
		if _, ok := p.is(")"); !ok {
			return nil, fmt.Errorf("length() with arguments")
		}
		n = &node{op: "length", a: n}
	}
	return n, err
}

func (p *spelParser) atom() (*node, error) {
	if p.i >= len(p.toks) {
		return nil, fmt.Errorf("unexpected end")
	}
	if _, ok := p.is("("); ok {
		n, err := p.or()
		if err != nil {
			return nil, err
		}
		if _, ok := p.is(")"); !ok {
			return nil, fmt.Errorf("missing )")
		}
		return n, nil
	}
	t := p.toks[p.i]
	p.i++
	switch t.kind {
	case "string":
		return &node{op: "literal", lit: value{kind: kString, s: t.s}}, nil
	case "int":
		i, err := strconv.ParseInt(t.text, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("integer %s out of range", t.text)
		}
		return &node{op: "literal", lit: value{kind: kInt, i: i}}, nil
	case "word":
		switch strings.ToLower(t.text) {
		case "true":
			return &node{op: "literal", lit: value{kind: kBool, b: true}}, nil
		case "false":
			return &node{op: "literal", lit: value{kind: kBool}}, nil
		case "null":
			return &node{op: "literal", lit: value{kind: kNull}}, nil
		}
	}
	return nil, fmt.Errorf("unexpected %q", t.text)
}

func (n *node) eval() (value, error) {
	boolean := func(x *node) (bool, error) {
		v, err := x.eval()
		if err != nil {
			return false, err
		}
		return asBoolean(v)
	}
	switch n.op {
	case "literal":
		return n.lit, nil
	case "or", "and":
		l, err := boolean(n.a)
		if err != nil || l == (n.op == "or") {
			return value{kind: kBool, b: l}, err
		}
		r, err := boolean(n.b)
		return value{kind: kBool, b: r}, err
	case "not":
		v, err := boolean(n.a)
		return value{kind: kBool, b: !v}, err
	case "neg":
		v, err := n.a.eval()
		if err == nil && v.kind != kInt {
			err = fmt.Errorf("unary minus on %s", v.kind)
		}
		return value{kind: kInt, i: -v.i}, err
	case "length":
		v, err := n.a.eval()
		if err == nil && v.kind != kString {
			err = fmt.Errorf("length() on %s", v.kind)
		}
		// String.length counts UTF-16 units.
		return value{kind: kInt, i: int64(len(utf16.Encode([]rune(v.s))))}, err
	}
	l, err := n.a.eval()
	if err != nil {
		return value{}, err
	}
	r, err := n.b.eval()
	if err != nil {
		return value{}, err
	}
	if n.op == "==" || n.op == "!=" {
		// SpEL's equalityCheck: values of different kinds are unequal.
		return value{kind: kBool, b: (l == r) == (n.op == "==")}, nil
	}
	c, err := compare(l, r)
	if err != nil {
		return value{}, err
	}
	var b bool
	switch n.op {
	case ">":
		b = c > 0
	case ">=":
		b = c >= 0
	case "<":
		b = c < 0
	case "<=":
		b = c <= 0
	}
	return value{kind: kBool, b: b}, nil
}

// compare is SpEL's StandardTypeComparator for the kinds here: null
// sorts below everything, and otherwise both sides are of one kind.
func compare(l, r value) (int, error) {
	switch {
	case l.kind == kNull && r.kind == kNull:
		return 0, nil
	case l.kind == kNull:
		return -1, nil
	case r.kind == kNull:
		return 1, nil
	case l.kind != r.kind:
		return 0, fmt.Errorf("%s compared with %s", l.kind, r.kind)
	case l.kind == kInt:
		return cmpOrdered(l.i, r.i), nil
	case l.kind == kBool:
		return cmpOrdered(b2i(l.b), b2i(r.b)), nil
	}
	// String.compareTo orders by UTF-16 unit, not by code point.
	a, b := utf16.Encode([]rune(l.s)), utf16.Encode([]rune(r.s))
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return cmpOrdered(a[i], b[i]), nil
		}
	}
	return cmpOrdered(len(a), len(b)), nil
}

func cmpOrdered[T int | int64 | uint16](a, b T) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// asBoolean is SpEL's getValue(Boolean.class): a boolean as it is, a
// string through Spring's StringToBooleanConverter, and an error for
// null (an empty string converts to null) and anything else.
func asBoolean(v value) (bool, error) {
	switch v.kind {
	case kBool:
		return v.b, nil
	case kString:
		switch strings.ToLower(strings.TrimFunc(v.s, func(r rune) bool { return r <= ' ' })) {
		case "true", "on", "yes", "1":
			return true, nil
		case "false", "off", "no", "0":
			return false, nil
		case "":
			return false, fmt.Errorf("a logical operator on null (an empty string)")
		}
		return false, fmt.Errorf("a logical operator on the string %q, which is not a boolean", v.s)
	}
	return false, fmt.Errorf("a logical operator on %s", v.kind)
}
