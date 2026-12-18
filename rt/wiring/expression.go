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
// OnExpressionCondition and stays opaque.
const ExpressionCondition = "jago/Expression"

// Expr is a @ConditionalOnExpression expression that is a function of
// configuration alone. Spring resolves the ${…} placeholders as text
// first and evaluates the result as SpEL; the slice is the boolean
// combinations of two placeholder forms:
//
//	${key:default}                    a boolean literal once resolved
//	'${key:default}'.length() OP n    a string literal's length
//
// joined by ||, && and !, with parentheses. Anything else (method
// calls, bean references, nested placeholders, other operators) is
// refused by ParseExpression.
type Expr struct {
	op   byte // '|', '&', '!', 'b' (boolean placeholder), 'l' (length)
	a, b *Expr
	ph   placeholder
	cmp  string
	n    int
}

type placeholder struct {
	key        string
	def        string
	hasDefault bool
}

// ParseExpression parses an expression in the slice Expr describes.
func ParseExpression(s string) (*Expr, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "#{") && strings.HasSuffix(s, "}") {
		s = s[2 : len(s)-1]
	}
	p := &exprParser{s: s}
	e, err := p.or()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i != len(p.s) {
		return nil, fmt.Errorf("expression %q: unexpected %q", s, p.s[p.i:])
	}
	return e, nil
}

// Keys lists the properties the expression reads, in order.
func (e *Expr) Keys() []string {
	var out []string
	var walk func(*Expr)
	walk = func(e *Expr) {
		if e == nil {
			return
		}
		if e.op == 'b' || e.op == 'l' {
			out = append(out, e.ph.key)
		}
		walk(e.a)
		walk(e.b)
	}
	walk(e)
	return out
}

// Eval evaluates the expression as Boot's OnExpressionCondition does
// (rt/wiring/testdata/expressions.jvm.tsv records the JVM's answers).
// Placeholders resolve leniently: one with no value and no default
// stays as its own text. A boolean placeholder must resolve to true,
// false or (as the whole expression) null, in any case; anything else
// is an error, as it fails the JVM's context.
func (e *Expr) Eval(env Env) (bool, error) {
	v, null, err := e.eval(env)
	if null {
		return false, err
	}
	return v, err
}

func (e *Expr) eval(env Env) (v, null bool, err error) {
	operand := func(x *Expr) (bool, error) {
		v, null, err := x.eval(env)
		if err == nil && null {
			err = fmt.Errorf("@ConditionalOnExpression: ${%s} is null, which %c cannot take", x.ph.key, e.op)
		}
		return v, err
	}
	switch e.op {
	case '|', '&':
		l, err := operand(e.a)
		if err != nil || l == (e.op == '|') {
			return l, false, err
		}
		r, err := operand(e.b)
		return r, false, err
	case '!':
		v, err := operand(e.a)
		return !v, false, err
	case 'b':
		v := e.ph.resolve(env)
		// SpEL reads true, false and null in any case.
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true":
			return true, false, nil
		case "false":
			return false, false, nil
		case "null":
			return false, true, nil
		}
		return false, false, fmt.Errorf("@ConditionalOnExpression: ${%s} is %q, which SpEL does not read as a boolean", e.ph.key, v)
	case 'l':
		v := e.ph.resolve(env)
		// Inside the SpEL string literal a doubled quote is one quote;
		// a single one ends the literal, which then fails to parse
		// (or, contrived, parses as something else: refused).
		var units int
		for i := 0; i < len(v); i++ {
			if v[i] == '\'' {
				if i+1 < len(v) && v[i+1] == '\'' {
					i++
				} else {
					return false, false, fmt.Errorf("@ConditionalOnExpression: ${%s} is %q, whose quote ends the SpEL string literal", e.ph.key, v)
				}
			}
		}
		// String.length counts UTF-16 units.
		for _, r := range strings.ReplaceAll(v, "''", "'") {
			units += len(utf16.Encode([]rune{r}))
		}
		n := units
		switch e.cmp {
		case ">":
			return n > e.n, false, nil
		case ">=":
			return n >= e.n, false, nil
		case "<":
			return n < e.n, false, nil
		case "<=":
			return n <= e.n, false, nil
		case "==":
			return n == e.n, false, nil
		case "!=":
			return n != e.n, false, nil
		}
	}
	return false, false, fmt.Errorf("@ConditionalOnExpression: unknown node %q", e.op)
}

// resolve is Environment.resolvePlaceholders: lenient, so a
// placeholder with neither value nor default stays as written.
func (p placeholder) resolve(env Env) string {
	if v, ok := env.Get(p.key); ok {
		return v
	}
	if p.hasDefault {
		return p.def
	}
	return "${" + p.key + "}"
}

type exprParser struct {
	s string
	i int
}

func (p *exprParser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n') {
		p.i++
	}
}

func (p *exprParser) eat(tok string) bool {
	p.space()
	if strings.HasPrefix(p.s[p.i:], tok) {
		p.i += len(tok)
		return true
	}
	return false
}

func (p *exprParser) or() (*Expr, error) {
	l, err := p.and()
	for err == nil && p.eat("||") {
		var r *Expr
		if r, err = p.and(); err == nil {
			l = &Expr{op: '|', a: l, b: r}
		}
	}
	return l, err
}

func (p *exprParser) and() (*Expr, error) {
	l, err := p.unary()
	for err == nil && p.eat("&&") {
		var r *Expr
		if r, err = p.unary(); err == nil {
			l = &Expr{op: '&', a: l, b: r}
		}
	}
	return l, err
}

func (p *exprParser) unary() (*Expr, error) {
	if p.eat("!") {
		e, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &Expr{op: '!', a: e}, nil
	}
	if p.eat("(") {
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		if !p.eat(")") {
			return nil, fmt.Errorf("expression %q: missing ) at %d", p.s, p.i)
		}
		return e, nil
	}
	if p.eat("'") {
		ph, err := p.placeholder()
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(p.s[p.i:], "'") {
			return nil, fmt.Errorf("expression %q: a string literal holds more than one placeholder", p.s)
		}
		p.i++
		if !p.eat(".length()") {
			return nil, fmt.Errorf("expression %q: a string placeholder is read only by .length()", p.s)
		}
		var cmp string
		for _, c := range []string{">=", "<=", "==", "!=", ">", "<"} {
			if p.eat(c) {
				cmp = c
				break
			}
		}
		if cmp == "" {
			return nil, fmt.Errorf("expression %q: .length() is compared with >, >=, <, <=, == or !=", p.s)
		}
		p.space()
		j := p.i
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
		}
		n, err := strconv.Atoi(p.s[j:p.i])
		if err != nil {
			return nil, fmt.Errorf("expression %q: .length() is compared with an integer", p.s)
		}
		return &Expr{op: 'l', ph: ph, cmp: cmp, n: n}, nil
	}
	p.space()
	ph, err := p.placeholder()
	if err != nil {
		return nil, err
	}
	return &Expr{op: 'b', ph: ph}, nil
}

// placeholder reads ${key} or ${key:default}, the default holding no
// placeholder, brace or quote of its own.
func (p *exprParser) placeholder() (placeholder, error) {
	if !strings.HasPrefix(p.s[p.i:], "${") {
		return placeholder{}, fmt.Errorf("expression %q: expected ${…} at %d", p.s, p.i)
	}
	end := strings.IndexByte(p.s[p.i:], '}')
	if end < 0 {
		return placeholder{}, fmt.Errorf("expression %q: unclosed ${", p.s)
	}
	body := p.s[p.i+2 : p.i+end]
	p.i += end + 1
	if strings.ContainsAny(body, "${}'#") {
		return placeholder{}, fmt.Errorf("expression %q: a nested or quoted placeholder", p.s)
	}
	key, def, has := strings.Cut(body, ":")
	if key = strings.TrimSpace(key); key == "" {
		return placeholder{}, fmt.Errorf("expression %q: an empty placeholder", p.s)
	}
	return placeholder{key: key, def: def, hasDefault: has}, nil
}
