// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"strconv"
	"strings"
)

// Thymeleaf standard expressions, and the SpEL inside ${...}: the
// closed subset this pack evaluates. Anything else is a parse error,
// which compile reports as a refusal of the template.

type expr interface {
	eval(c *scope) (any, error)
}

type (
	litExpr    struct{ v any }
	varExpr    struct{ name string }
	msgExpr    struct{ key string }
	linkExpr   struct{ base expr }
	concatExpr struct{ l, r expr }
	eqExpr     struct {
		l, r expr
		neg  bool
	}
	notExpr     struct{ x expr }
	ternaryExpr struct{ cond, then, els expr }
	fragExpr    struct {
		tpl      *template // where the expression is written
		template string    // "" for this template
		selector string
		args     []expr
	}
)

type exprParser struct {
	tpl  *template
	s    string
	pos  int
	spel bool // inside ${...}
}

func unsupported(format string, a ...any) error {
	return fmt.Errorf("unsupported: "+format, a...)
}

// parseExpr parses a whole attribute value as a standard expression.
func parseExpr(tpl *template, s string) (expr, error) {
	p := &exprParser{tpl: tpl, s: s}
	e, err := p.ternary()
	if err != nil {
		return nil, err
	}
	p.ws()
	if p.pos != len(p.s) {
		return nil, unsupported("expression %q at %q", s, p.s[p.pos:])
	}
	return e, nil
}

func (p *exprParser) ws() {
	for p.pos < len(p.s) && isSpace(p.s[p.pos]) {
		p.pos++
	}
}

func (p *exprParser) accept(tok string) bool {
	p.ws()
	if strings.HasPrefix(p.s[p.pos:], tok) {
		p.pos += len(tok)
		return true
	}
	return false
}

func (p *exprParser) ternary() (expr, error) {
	cond, err := p.equality()
	if err != nil {
		return nil, err
	}
	p.ws()
	if strings.HasPrefix(p.s[p.pos:], "?:") {
		return nil, unsupported("default operator ?:")
	}
	if !p.accept("?") {
		return cond, nil
	}
	then, err := p.ternary()
	if err != nil {
		return nil, err
	}
	if !p.accept(":") {
		return nil, unsupported("conditional without an else branch in %q", p.s)
	}
	els, err := p.ternary()
	if err != nil {
		return nil, err
	}
	return ternaryExpr{cond, then, els}, nil
}

func (p *exprParser) equality() (expr, error) {
	l, err := p.additive()
	if err != nil {
		return nil, err
	}
	p.ws()
	rest := p.s[p.pos:]
	switch {
	case strings.HasPrefix(rest, "=="), strings.HasPrefix(rest, "!="):
		neg := rest[0] == '!'
		p.pos += 2
		r, err := p.additive()
		if err != nil {
			return nil, err
		}
		return eqExpr{l, r, neg}, nil
	case rest != "" && strings.ContainsRune("<>*/%-", rune(rest[0])):
		return nil, unsupported("operator %q in %q", rest[:1], p.s)
	}
	for _, w := range []string{"and", "or", "eq", "ne", "gt", "lt", "ge", "le", "&&", "||"} {
		if strings.HasPrefix(rest, w) && (len(rest) == len(w) || isSpace(rest[len(w)]) || !isNameStart(w[0])) {
			return nil, unsupported("operator %q in %q", w, p.s)
		}
	}
	return l, nil
}

func (p *exprParser) additive() (expr, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.accept("+") {
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		l = concatExpr{l, r}
	}
	return l, nil
}

func (p *exprParser) unary() (expr, error) {
	p.ws()
	if p.pos < len(p.s) && p.s[p.pos] == '!' && !strings.HasPrefix(p.s[p.pos:], "!=") {
		p.pos++
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return notExpr{x}, nil
	}
	return p.primary()
}

// braced returns the text between the "{" at p.pos and its matching
// "}", quotes and nesting respected, and moves past it.
func (p *exprParser) braced() (string, error) {
	start := p.pos + 1
	depth := 0
	var quote byte
	for i := p.pos; i < len(p.s); i++ {
		c := p.s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				p.pos = i + 1
				return p.s[start:i], nil
			}
		}
	}
	return "", unsupported("unterminated expression %q", p.s)
}

func (p *exprParser) primary() (expr, error) {
	p.ws()
	if p.pos >= len(p.s) {
		return nil, unsupported("empty expression in %q", p.s)
	}
	c := p.s[p.pos]
	next := byte(0)
	if p.pos+1 < len(p.s) {
		next = p.s[p.pos+1]
	}
	switch {
	case c == '(':
		p.pos++
		e, err := p.ternary()
		if err != nil {
			return nil, err
		}
		if !p.accept(")") {
			return nil, unsupported("unclosed parenthesis in %q", p.s)
		}
		return e, nil
	case c == '\'':
		end := strings.IndexByte(p.s[p.pos+1:], '\'')
		if end < 0 {
			return nil, unsupported("unterminated literal in %q", p.s)
		}
		v := p.s[p.pos+1 : p.pos+1+end]
		p.pos += end + 2
		if strings.Contains(v, `\`) {
			return nil, unsupported("escape in literal %q", v)
		}
		return litExpr{v}, nil
	case next == '{' && !p.spel && strings.IndexByte("$*#@~", c) >= 0:
		p.pos++
		body, err := p.braced()
		if err != nil {
			return nil, err
		}
		switch c {
		case '$':
			in := &exprParser{tpl: p.tpl, s: body, spel: true}
			e, err := in.ternary()
			if err != nil {
				return nil, err
			}
			if in.ws(); in.pos != len(in.s) {
				return nil, unsupported("expression ${%s} at %q", body, in.s[in.pos:])
			}
			return e, nil
		case '*':
			return nil, unsupported("selection expression *{%s}", body)
		case '#':
			key := strings.TrimSpace(body)
			if key == "" || strings.ContainsAny(key, "(${ ") {
				return nil, unsupported("message expression #{%s} with parameters or a computed key", body)
			}
			return msgExpr{key}, nil
		case '@':
			return parseLink(p.tpl, body)
		default:
			return parseFragment(p.tpl, body)
		}
	}
	// A token: a name, a number or a keyword. In SpEL a name is a
	// variable; outside it is a literal token.
	i := p.pos
	for i < len(p.s) && (isNameStart(p.s[i]) || p.s[i] >= '0' && p.s[i] <= '9' || p.s[i] == '_' || (!p.spel && (p.s[i] == '-' || p.s[i] == '.'))) {
		i++
	}
	tok := p.s[p.pos:i]
	if tok == "" {
		return nil, unsupported("expression %q at %q", p.s, p.s[p.pos:])
	}
	p.pos = i
	switch tok {
	case "true":
		return litExpr{true}, nil
	case "false":
		return litExpr{false}, nil
	case "null":
		return litExpr{nil}, nil
	case "not", "and", "or", "eq", "ne", "gt", "lt", "ge", "le", "new", "T", "instanceof", "matches", "between":
		return nil, unsupported("operator %q in %q", tok, p.s)
	}
	if n, err := strconv.ParseInt(tok, 10, 64); err == nil {
		return litExpr{n}, nil
	}
	if !p.spel {
		return litExpr{tok}, nil
	}
	if tok[0] >= '0' && tok[0] <= '9' {
		return nil, unsupported("number %q in %q", tok, p.s)
	}
	if p.pos < len(p.s) {
		switch p.s[p.pos] {
		case '.', '[', '(':
			return nil, unsupported("property, index or method access after %q in ${%s}", tok, p.s)
		case '?':
			if strings.HasPrefix(p.s[p.pos:], "?.") {
				return nil, unsupported("safe navigation after %q in ${%s}", tok, p.s)
			}
		case '#':
			return nil, unsupported("expression object in ${%s}", p.s)
		}
	}
	return varExpr{tok}, nil
}

// parseLink parses the inside of @{...}. A base that is not written as
// an expression is the URL itself.
func parseLink(tpl *template, body string) (expr, error) {
	body = strings.TrimSpace(body)
	if strings.HasSuffix(body, ")") && strings.Contains(body, "(") {
		return nil, unsupported("link parameters in @{%s}", body)
	}
	if body == "" {
		return nil, unsupported("empty link @{}")
	}
	if strings.IndexByte("'$#*", body[0]) >= 0 {
		base, err := parseExpr(tpl, body)
		if err != nil {
			return nil, err
		}
		return linkExpr{base}, nil
	}
	if strings.ContainsAny(body, "${}' ") {
		return nil, unsupported("link @{%s}", body)
	}
	if !strings.HasPrefix(body, "/") || strings.HasPrefix(body, "//") {
		return nil, unsupported("link @{%s} that is not context-relative", body)
	}
	return linkExpr{litExpr{body}}, nil
}

// parseFragment parses the inside of ~{...}: "template :: selector
// (arguments)" or ":: selector (arguments)".
func parseFragment(tpl *template, body string) (expr, error) {
	sep := strings.Index(body, "::")
	if sep < 0 {
		return nil, unsupported("fragment ~{%s} naming a whole template", body)
	}
	f := fragExpr{tpl: tpl, template: strings.TrimSpace(body[:sep])}
	if f.template != "" {
		tpl.refs = append(tpl.refs, f.template)
	}
	if strings.ContainsAny(f.template, "${}'\" ") || f.template == "this" {
		return nil, unsupported("fragment ~{%s} with a computed template name", body)
	}
	rest := strings.TrimSpace(body[sep+2:])
	if open := strings.IndexByte(rest, '('); open >= 0 {
		if !strings.HasSuffix(rest, ")") {
			return nil, unsupported("fragment ~{%s}", body)
		}
		args, err := splitArgs(rest[open+1 : len(rest)-1])
		if err != nil {
			return nil, err
		}
		for _, a := range args {
			if eq := topLevelAssign(a); eq {
				return nil, unsupported("named fragment arguments in ~{%s}", body)
			}
			e, err := parseExpr(tpl, a)
			if err != nil {
				return nil, err
			}
			f.args = append(f.args, e)
		}
		rest = strings.TrimSpace(rest[:open])
	}
	if rest == "" || strings.ContainsAny(rest, " ./[]#>%${}") {
		return nil, unsupported("fragment selector %q", rest)
	}
	f.selector = rest
	return f, nil
}

// splitArgs splits a comma-separated list at the top level.
func splitArgs(s string) ([]string, error) {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'':
			quote = c
		case c == '(' || c == '{' || c == '[':
			depth++
		case c == ')' || c == '}' || c == ']':
			depth--
		case c == ',' && depth == 0:
			out = append(out, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	if quote != 0 || depth != 0 {
		return nil, unsupported("argument list %q", s)
	}
	if last := strings.TrimSpace(s[start:]); last != "" || len(out) > 0 {
		out = append(out, last)
	}
	return out, nil
}

// topLevelAssign reports whether s is "name=value" outside quotes and
// braces (and not "==").
func topLevelAssign(s string) bool {
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'':
			quote = c
		case c == '(' || c == '{' || c == '[':
			depth++
		case c == ')' || c == '}' || c == ']':
			depth--
		case c == '=' && depth == 0:
			if i+1 < len(s) && s[i+1] == '=' || i > 0 && (s[i-1] == '=' || s[i-1] == '!') {
				continue
			}
			return true
		}
	}
	return false
}

// Evaluation.

func (e litExpr) eval(*scope) (any, error) { return e.v, nil }

func (e varExpr) eval(c *scope) (any, error) {
	v, _ := c.lookup(e.name)
	return v, nil
}

func (e msgExpr) eval(c *scope) (any, error) {
	return c.r.eng.messages.message(e.key, c.r.rc.Locale), nil
}

func (e linkExpr) eval(c *scope) (any, error) {
	v, err := e.base.eval(c)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, fmt.Errorf("link expression evaluated to null")
	}
	return c.r.link(toString(v))
}

func (e concatExpr) eval(c *scope) (any, error) {
	l, err := e.l.eval(c)
	if err != nil {
		return nil, err
	}
	r, err := e.r.eval(c)
	if err != nil {
		return nil, err
	}
	ln, lok := l.(int64)
	rn, rok := r.(int64)
	if lok && rok {
		return ln + rn, nil
	}
	return toString(l) + toString(r), nil
}

func (e eqExpr) eval(c *scope) (any, error) {
	l, err := e.l.eval(c)
	if err != nil {
		return nil, err
	}
	r, err := e.r.eval(c)
	if err != nil {
		return nil, err
	}
	return valuesEqual(l, r) != e.neg, nil
}

func (e notExpr) eval(c *scope) (any, error) {
	v, err := e.x.eval(c)
	if err != nil {
		return nil, err
	}
	return !toBool(v), nil
}

func (e ternaryExpr) eval(c *scope) (any, error) {
	v, err := e.cond.eval(c)
	if err != nil {
		return nil, err
	}
	if toBool(v) {
		return e.then.eval(c)
	}
	return e.els.eval(c)
}

func (e fragExpr) eval(c *scope) (any, error) {
	tpl := e.tpl
	if e.template != "" {
		tpl = c.r.eng.templates[e.template]
		if tpl == nil {
			return nil, fmt.Errorf("template %q not found", e.template)
		}
	}
	nodes := tpl.selectFragment(e.selector)
	if len(nodes) == 0 {
		return nil, fmt.Errorf("fragment %q not found in template %q", e.selector, tpl.name)
	}
	f := &Fragment{nodes: nodes}
	for _, a := range e.args {
		v, err := a.eval(c)
		if err != nil {
			return nil, err
		}
		f.args = append(f.args, v)
	}
	return f, nil
}

// toString is the text of a value as Thymeleaf writes it; null is
// "null" in a concatenation and is handled by the caller elsewhere.
func toString(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case string:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case int:
		return strconv.Itoa(v)
	case bool:
		return strconv.FormatBool(v)
	}
	return fmt.Sprint(v)
}

func toNumber(v any) (int64, bool) {
	switch v := v.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		return n, err == nil
	}
	return 0, false
}

// valuesEqual is Thymeleaf's EqualsExpression: numbers compare by
// value whatever their form, everything else by equality.
func valuesEqual(l, r any) bool {
	if l == nil || r == nil {
		return l == nil && r == nil
	}
	if ln, ok := toNumber(l); ok {
		if rn, ok := toNumber(r); ok {
			return ln == rn
		}
	}
	if lb, ok := l.(bool); ok {
		rb, ok := r.(bool)
		return ok && lb == rb
	}
	if _, ok := r.(bool); ok {
		return false
	}
	return toString(l) == toString(r)
}

// toBool is Thymeleaf's conversion to a condition.
func toBool(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case int64:
		return v != 0
	case int:
		return v != 0
	case string:
		return v != "false" && v != "off" && v != "no"
	}
	return true
}
