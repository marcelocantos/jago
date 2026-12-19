// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Thymeleaf standard expressions, and the SpEL inside ${...}: the
// closed subset this pack evaluates. The two languages have their own
// rules for equality, "+" and truth, so every operator knows which one
// it was written in. Anything else is a parse error, which compile
// reports as a refusal of the template.
//
// Every expression is parsed when the template is compiled. A
// preprocessed part (__${x}__) is a hole in an already parsed
// expression: it is allowed only inside a link and as the field name of
// a *{...}, and the value is checked to be plain text or a name.

type expr interface {
	eval(c *scope) (any, error)
}

type (
	litExpr struct{ v any }
	varExpr struct{ name string }
	msgExpr struct{ key string }
	// textExpr is literal text with preprocessed holes.
	textExpr struct{ parts []prePart }
	linkExpr struct{ base expr }
	// fieldExpr is a name in a *{...}: a property of the selected
	// object, written out or preprocessed.
	fieldExpr struct {
		name string
		hole expr
	}
	propExpr struct {
		x    expr
		name string
		safe bool // ?.
	}
	callExpr struct {
		name string
		f    function
		args []expr
	}
	// intExpr is SpEL's "-", "<", ">", "<=" and ">=" on integers.
	intExpr struct {
		l, r expr
		op   string
	}
	addExpr struct {
		l, r expr
		spel bool
	}
	eqExpr struct {
		l, r      expr
		neg, spel bool
	}
	notExpr struct {
		x    expr
		spel bool
	}
	ternaryExpr struct {
		cond, then, els expr
		spel            bool
	}
	fragExpr struct {
		tpl      *template // where the expression is written
		template string    // "" for this template
		selector string
		args     []expr
		nodes    []*node // the elements selected, set by resolve
	}
)

// prePart is literal text, or the expression of one preprocessed hole.
type prePart struct {
	text string
	e    expr
}

type exprParser struct {
	tpl    *template
	s      string
	pos    int
	spel   bool   // inside ${...}
	inLink bool   // inside @{...}, where a hole is allowed
	sel    bool   // inside *{...}, where names are properties
	holes  []expr // preprocessed expressions, by placeholder number
	frags  *[]*fragExpr
}

func unsupported(format string, a ...any) error {
	return fmt.Errorf("unsupported: "+format, a...)
}

const holeMark = '\x00'

var (
	holeText = regexp.MustCompile("\x00([0-9]+)\x00")
	// A name, as SpEL and a standard-expression token may spell it here.
	spelName    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*`)
	tokenName   = regexp.MustCompile(`^[A-Za-z0-9_.\-]+`)
	plainToken  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9\-]*$`)
	plainNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)
	messageKey  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.\-]*$`)
	plainPath   = regexp.MustCompile(`^[A-Za-z0-9/._\-]+$`)
)

var operatorWords = map[string]bool{
	"not": true, "and": true, "or": true, "eq": true, "ne": true, "neq": true, "gt": true, "lt": true,
	"ge": true, "le": true, "new": true, "T": true, "instanceof": true, "matches": true, "between": true,
	"div": true, "mod": true,
}

// expression parses a whole attribute value as a standard expression,
// returning it and the fragment expressions it holds.
func expression(tpl *template, src string) (expr, []*fragExpr, error) {
	if strings.IndexByte(src, holeMark) >= 0 {
		return nil, nil, unsupported("NUL in an expression")
	}
	var holes []expr
	var b strings.Builder
	for rest := src; rest != ""; {
		i := strings.Index(rest, "__")
		if i < 0 {
			b.WriteString(rest)
			break
		}
		j := strings.Index(rest[i+2:], "__")
		if j < 0 {
			return nil, nil, unsupported("unterminated preprocessing in %q", src)
		}
		inner := strings.TrimSpace(rest[i+2 : i+2+j])
		if !strings.HasPrefix(inner, "${") || !strings.HasSuffix(inner, "}") {
			return nil, nil, unsupported("preprocessing of anything but ${...} in %q", src)
		}
		var none []*fragExpr
		p := &exprParser{tpl: tpl, s: inner, frags: &none}
		e, err := p.whole()
		if err != nil {
			return nil, nil, err
		}
		b.WriteString(rest[:i])
		fmt.Fprintf(&b, "\x00%d\x00", len(holes))
		holes = append(holes, e)
		rest = rest[i+2+j+2:]
	}
	var frags []*fragExpr
	p := &exprParser{tpl: tpl, s: b.String(), holes: holes, frags: &frags}
	e, err := p.whole()
	if err != nil {
		return nil, nil, err
	}
	return e, frags, nil
}

func (p *exprParser) whole() (expr, error) {
	e, err := p.ternary()
	if err != nil {
		return nil, err
	}
	p.ws()
	if p.pos != len(p.s) {
		return nil, unsupported("expression %q at %q", p.shown(p.s), p.shown(p.s[p.pos:]))
	}
	return e, nil
}

// shown is s with its holes marked readably.
func (p *exprParser) shown(s string) string { return holeText.ReplaceAllString(s, "__..__") }

func (p *exprParser) sub(s string, spel, inLink bool) *exprParser {
	return &exprParser{tpl: p.tpl, s: s, spel: spel, inLink: inLink, sel: p.sel && spel, holes: p.holes, frags: p.frags}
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
		return nil, unsupported("conditional without an else branch in %q", p.shown(p.s))
	}
	els, err := p.ternary()
	if err != nil {
		return nil, err
	}
	return ternaryExpr{cond, then, els, p.spel}, nil
}

func (p *exprParser) equality() (expr, error) {
	l, err := p.additive()
	if err != nil {
		return nil, err
	}
	p.ws()
	rest := p.s[p.pos:]
	if p.spel && rest != "" && (rest[0] == '<' || rest[0] == '>') {
		op := rest[:1]
		if strings.HasPrefix(rest[1:], "=") {
			op = rest[:2]
		}
		p.pos += len(op)
		r, err := p.additive()
		if err != nil {
			return nil, err
		}
		return intExpr{l, r, op}, nil
	}
	if strings.HasPrefix(rest, "==") || strings.HasPrefix(rest, "!=") {
		p.pos += 2
		r, err := p.additive()
		if err != nil {
			return nil, err
		}
		return eqExpr{l, r, rest[0] == '!', p.spel}, nil
	}
	if rest != "" && strings.ContainsRune("<>*/%-=&|^", rune(rest[0])) {
		return nil, unsupported("operator %q in %q", rest[:1], p.shown(p.s))
	}
	if w := spelName.FindString(rest); operatorWords[w] {
		return nil, unsupported("operator %q in %q", w, p.shown(p.s))
	}
	return l, nil
}

func (p *exprParser) additive() (expr, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		if p.spel && p.accept("-") {
			r, err := p.unary()
			if err != nil {
				return nil, err
			}
			l = intExpr{l, r, "-"}
			continue
		}
		if !p.accept("+") {
			return l, nil
		}
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		// Thymeleaf itself does not parse "'a' + null", and what it
		// makes of a boolean there is not recorded.
		for _, side := range []expr{l, r} {
			if lit, ok := side.(litExpr); ok && !p.spel {
				switch lit.v.(type) {
				case nil, bool:
					return nil, unsupported("null or a boolean literal beside \"+\" outside ${...} in %q", p.shown(p.s))
				}
			}
		}
		l = addExpr{l, r, p.spel}
	}
}

func (p *exprParser) unary() (expr, error) {
	p.ws()
	if p.pos < len(p.s) && p.s[p.pos] == '!' && !strings.HasPrefix(p.s[p.pos:], "!=") {
		p.pos++
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return notExpr{x, p.spel}, nil
	}
	e, err := p.primary()
	if err != nil || !p.spel {
		return e, err
	}
	return p.postfix(e)
}

var (
	indexName = regexp.MustCompile(`^\[\s*'([A-Za-z][A-Za-z0-9_]*)'\s*\]`)
	methodRef = regexp.MustCompile(`^#([A-Za-z]+)\.([A-Za-z]+)\(`)
)

// postfix reads the property accesses after a SpEL term: ".name",
// "?.name" and "['name']".
func (p *exprParser) postfix(e expr) (expr, error) {
	for p.pos < len(p.s) {
		rest := p.s[p.pos:]
		switch {
		case rest[0] == '.' || strings.HasPrefix(rest, "?."):
			safe := rest[0] == '?'
			p.pos++
			if safe {
				p.pos++
			}
			name := spelName.FindString(p.s[p.pos:])
			if name == "" || strings.HasPrefix(p.s[p.pos+len(name):], "(") {
				return nil, unsupported("property or method access in ${%s}", p.shown(p.s))
			}
			p.pos += len(name)
			e = propExpr{e, name, safe}
		case rest[0] == '[':
			m := indexName.FindStringSubmatch(rest)
			if m == nil {
				return nil, unsupported("index access in ${%s}", p.shown(p.s))
			}
			p.pos += len(m[0])
			e = propExpr{e, m[1], false}
		default:
			return e, nil
		}
	}
	return e, nil
}

// call reads #object.method(arguments).
func (p *exprParser) call() (expr, error) {
	m := methodRef.FindStringSubmatch(p.s[p.pos:])
	if m == nil {
		return nil, unsupported("expression object in ${%s}", p.shown(p.s))
	}
	name := m[1] + "." + m[2]
	f, ok := functions[name]
	if !ok {
		return nil, unsupported("method #%s", name)
	}
	p.pos += len(m[0])
	c := callExpr{name: name, f: f}
	for !p.accept(")") {
		if len(c.args) > 0 && !p.accept(",") {
			return nil, unsupported("arguments of #%s in ${%s}", name, p.shown(p.s))
		}
		a, err := p.ternary()
		if err != nil {
			return nil, err
		}
		c.args = append(c.args, a)
	}
	if len(c.args) != f.args {
		return nil, unsupported("#%s with %d arguments", name, len(c.args))
	}
	return c, nil
}

// selectionBody parses the inside of *{...}.
func (p *exprParser) selectionBody(body string) (expr, error) {
	body = strings.TrimSpace(body)
	if m := holeText.FindStringSubmatch(body); m != nil && m[0] == body {
		n, err := strconv.Atoi(m[1])
		if err != nil || n >= len(p.holes) {
			return nil, unsupported("preprocessing in *{%s}", p.shown(body))
		}
		return fieldExpr{hole: p.holes[n]}, nil
	}
	s := p.sub(body, true, false)
	s.sel = true
	return s.whole()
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
		case c == '\'' || c == '"':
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
	return "", unsupported("unterminated expression %q", p.shown(p.s))
}

// text is literal text that may hold preprocessed holes.
func (p *exprParser) text(s string) (expr, error) {
	if strings.IndexByte(s, holeMark) < 0 {
		return litExpr{s}, nil
	}
	if !p.inLink {
		return nil, unsupported("preprocessing outside a link")
	}
	var parts []prePart
	last := 0
	for _, m := range holeText.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > last {
			parts = append(parts, prePart{text: s[last:m[0]]})
		}
		n, err := strconv.Atoi(s[m[2]:m[3]])
		if err != nil || n >= len(p.holes) {
			return nil, unsupported("preprocessing in %q", p.shown(s))
		}
		parts = append(parts, prePart{e: p.holes[n]})
		last = m[1]
	}
	if last < len(s) {
		parts = append(parts, prePart{text: s[last:]})
	}
	return textExpr{parts}, nil
}

func (p *exprParser) primary() (expr, error) {
	p.ws()
	if p.pos >= len(p.s) {
		return nil, unsupported("empty expression in %q", p.shown(p.s))
	}
	c := p.s[p.pos]
	next := byte(0)
	if p.pos+1 < len(p.s) {
		next = p.s[p.pos+1]
	}
	switch {
	case p.spel && c == '#':
		return p.call()
	case c == '(':
		p.pos++
		e, err := p.ternary()
		if err != nil {
			return nil, err
		}
		if !p.accept(")") {
			return nil, unsupported("unclosed parenthesis in %q", p.shown(p.s))
		}
		return e, nil
	case c == '\'':
		end := strings.IndexByte(p.s[p.pos+1:], '\'')
		if end < 0 {
			return nil, unsupported("unterminated literal in %q", p.shown(p.s))
		}
		v := p.s[p.pos+1 : p.pos+1+end]
		p.pos += end + 2
		if strings.Contains(v, `\`) || p.pos < len(p.s) && p.s[p.pos] == '\'' {
			return nil, unsupported("escape in literal %q", p.shown(v))
		}
		return p.text(v)
	case next == '{' && !p.spel && strings.IndexByte("$*#@~", c) >= 0:
		p.pos++
		body, err := p.braced()
		if err != nil {
			return nil, err
		}
		switch c {
		case '$':
			if strings.HasPrefix(body, "{") {
				return nil, unsupported("converted expression ${%s}", p.shown(body))
			}
			return p.sub(body, true, false).whole()
		case '*':
			return p.selectionBody(body)
		case '#':
			key := strings.TrimSpace(body)
			if !messageKey.MatchString(key) {
				return nil, unsupported("message expression #{%s} with a quoted or computed key or parameters", p.shown(body))
			}
			return msgExpr{key}, nil
		case '@':
			return p.link(body)
		default:
			return p.fragment(body)
		}
	}
	// A token: a name, a number or a keyword. In SpEL a name is a
	// variable; outside it is a literal token.
	name := tokenName
	if p.spel {
		name = spelName
		if c >= '0' && c <= '9' {
			name = tokenName
		}
	}
	tok := name.FindString(p.s[p.pos:])
	if tok == "" {
		return nil, unsupported("expression %q at %q", p.shown(p.s), p.shown(p.s[p.pos:]))
	}
	p.pos += len(tok)
	switch tok {
	case "true":
		return litExpr{true}, nil
	case "false":
		return litExpr{false}, nil
	case "null":
		return litExpr{nil}, nil
	}
	if operatorWords[tok] {
		return nil, unsupported("operator %q in %q", tok, p.shown(p.s))
	}
	if tok[0] >= '0' && tok[0] <= '9' {
		if !plainNumber.MatchString(tok) {
			return nil, unsupported("number %q in %q", tok, p.shown(p.s))
		}
		n, _ := strconv.ParseInt(tok, 10, 64)
		return litExpr{n}, nil
	}
	if !p.spel {
		if !plainToken.MatchString(tok) {
			return nil, unsupported("token %q in %q", tok, p.shown(p.s))
		}
		return litExpr{tok}, nil
	}
	if rest := p.s[p.pos:]; strings.HasPrefix(rest, "(") || strings.HasPrefix(rest, "#") {
		return nil, unsupported("method access after %q in ${%s}", tok, p.shown(p.s))
	}
	if p.sel {
		return fieldExpr{name: tok}, nil
	}
	// th:each would also declare <name>Stat, which is not modelled.
	if strings.HasSuffix(tok, "Stat") {
		return nil, unsupported("iteration status variable %s", tok)
	}
	return varExpr{tok}, nil
}

// link parses the inside of @{...}: a context-relative path written
// out, a quoted literal with other terms, or an expression.
func (p *exprParser) link(body string) (expr, error) {
	body = strings.TrimSpace(body)
	shown := p.shown(body)
	if strings.HasSuffix(body, ")") && strings.Contains(body, "(") {
		return nil, unsupported("link parameters in @{%s}", shown)
	}
	if body == "" {
		return nil, unsupported("empty link @{}")
	}
	if strings.IndexByte("'$#", body[0]) >= 0 {
		base, err := p.sub(body, false, true).whole()
		if err != nil {
			return nil, err
		}
		return linkExpr{base}, nil
	}
	bare := holeText.ReplaceAllString(body, "x")
	if !plainPath.MatchString(bare) {
		return nil, unsupported("link @{%s}", shown)
	}
	base, err := p.sub(body, false, true).text(body)
	if err != nil {
		return nil, err
	}
	if lit, ok := base.(litExpr); ok {
		if s := lit.v.(string); !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") {
			return nil, unsupported("link @{%s} that is not context-relative", shown)
		}
	}
	return linkExpr{base}, nil
}

var (
	fragTemplate = regexp.MustCompile(`^[A-Za-z0-9_\-]+(/[A-Za-z0-9_\-]+)*$`)
	fragSelector = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_\-]*$`)
)

// fragment parses the inside of ~{...}: "template :: selector
// (arguments)" or ":: selector (arguments)", with both names written
// out.
func (p *exprParser) fragment(body string) (expr, error) {
	shown := p.shown(body)
	sep := strings.Index(body, "::")
	if sep < 0 {
		return nil, unsupported("fragment ~{%s} naming a whole template", shown)
	}
	f := &fragExpr{tpl: p.tpl, template: strings.TrimSpace(body[:sep])}
	if f.template != "" && (!fragTemplate.MatchString(f.template) || f.template == "this") {
		return nil, unsupported("fragment ~{%s} with a computed template name", shown)
	}
	rest := strings.TrimSpace(body[sep+2:])
	if open := strings.IndexByte(rest, '('); open >= 0 {
		if !strings.HasSuffix(rest, ")") {
			return nil, unsupported("fragment ~{%s}", shown)
		}
		args, err := splitArgs(rest[open+1 : len(rest)-1])
		if err != nil {
			return nil, err
		}
		for _, a := range args {
			if topLevelAssign(a) {
				return nil, unsupported("named fragment arguments in ~{%s}", shown)
			}
			e, err := p.sub(a, false, false).whole()
			if err != nil {
				return nil, err
			}
			f.args = append(f.args, e)
		}
		rest = strings.TrimSpace(rest[:open])
	}
	if !fragSelector.MatchString(rest) {
		return nil, unsupported("fragment selector %q", p.shown(rest))
	}
	f.selector = rest
	*p.frags = append(*p.frags, f)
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
	return value(v)
}

func (e msgExpr) eval(c *scope) (any, error) {
	return c.r.eng.messages.message(e.key, c.r.rc.Locale)
}

// field is the property name a *{...} names.
func (e fieldExpr) field(c *scope) (string, error) {
	if e.hole == nil {
		return e.name, nil
	}
	v, err := e.hole.eval(c)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok || spelName.FindString(s) != s || s == "" || operatorWords[s] || s == "true" || s == "false" || s == "null" {
		return "", unsupported("preprocessed field name %v", v)
	}
	return s, nil
}

func (e fieldExpr) eval(c *scope) (any, error) {
	name, err := e.field(c)
	if err != nil {
		return nil, err
	}
	sel, err := c.selected()
	if err != nil {
		return nil, err
	}
	return property(sel.value, name)
}

func (e propExpr) eval(c *scope) (any, error) {
	v, err := e.x.eval(c)
	if err != nil || v == nil && e.safe {
		return nil, err
	}
	return property(v, e.name)
}

func (e callExpr) eval(c *scope) (any, error) {
	args := make([]any, len(e.args))
	for i, a := range e.args {
		v, err := a.eval(c)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}
	v, err := e.f.call(c, args)
	if err != nil {
		return nil, fmt.Errorf("#%s: %w", e.name, err)
	}
	return v, nil
}

func (e intExpr) eval(c *scope) (any, error) {
	l, err := e.l.eval(c)
	if err != nil {
		return nil, err
	}
	r, err := e.r.eval(c)
	if err != nil {
		return nil, err
	}
	a, b, err := integers(l, r, e.op)
	if err != nil {
		return nil, err
	}
	switch e.op {
	case "<":
		return a < b, nil
	case ">":
		return a > b, nil
	case "<=":
		return a <= b, nil
	case ">=":
		return a >= b, nil
	}
	if n := a - b; n >= math.MinInt32 && n <= math.MaxInt32 {
		return n, nil
	}
	return nil, unsupported("integer arithmetic outside 32 bits")
}

// eval splices the holes into the text. The JVM parses the spliced
// attribute again, so a value that is not plainly text is an error.
func (e textExpr) eval(c *scope) (any, error) {
	var b strings.Builder
	for _, p := range e.parts {
		if p.e == nil {
			b.WriteString(p.text)
			continue
		}
		v, err := p.e.eval(c)
		if err != nil {
			return nil, err
		}
		s, err := toString(v)
		if err != nil {
			return nil, err
		}
		if v == nil || !plainPath.MatchString(s) || strings.Contains(s, "__") {
			return nil, unsupported("preprocessed value %q, which could change the expression", s)
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

func (e linkExpr) eval(c *scope) (any, error) {
	v, err := e.base.eval(c)
	if err != nil {
		return nil, err
	}
	s, ok := v.(string)
	if !ok {
		return nil, unsupported("a link whose value is not text")
	}
	return c.r.link(s)
}

func (e addExpr) eval(c *scope) (any, error) {
	l, err := e.l.eval(c)
	if err != nil {
		return nil, err
	}
	r, err := e.r.eval(c)
	if err != nil {
		return nil, err
	}
	if e.spel {
		ln, lok := l.(int64)
		rn, rok := r.(int64)
		if lok && rok {
			if n := ln + rn; n >= math.MinInt32 && n <= math.MaxInt32 {
				return n, nil
			}
			return nil, unsupported("integer arithmetic outside 32 bits")
		}
		_, ls := l.(string)
		_, rs := r.(string)
		if !ls && !rs {
			return nil, unsupported("\"+\" between %s and %s", kind(l), kind(r))
		}
	} else {
		// Thymeleaf adds two numbers, and text that reads as one.
		_, lok := number(l)
		_, rok := number(r)
		if lok && rok {
			return nil, unsupported("\"+\" of two numbers outside ${...}")
		}
	}
	ls, err := toString(l)
	if err != nil {
		return nil, err
	}
	rs, err := toString(r)
	if err != nil {
		return nil, err
	}
	return ls + rs, nil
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
	equal := thymeleafEquals
	if e.spel {
		equal = spelEquals
	}
	same, err := equal(l, r)
	if err != nil {
		return nil, err
	}
	return same != e.neg, nil
}

// truthOf is a value as a condition. Thymeleaf converts anything; SpEL
// is modelled for booleans only.
func truthOf(v any, spel bool) (bool, error) {
	if !spel {
		return toBool(v), nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, unsupported("%s as a condition inside ${...}", kind(v))
	}
	return b, nil
}

func (e notExpr) eval(c *scope) (any, error) {
	v, err := e.x.eval(c)
	if err != nil {
		return nil, err
	}
	b, err := truthOf(v, e.spel)
	if err != nil {
		return nil, err
	}
	return !b, nil
}

func (e ternaryExpr) eval(c *scope) (any, error) {
	v, err := e.cond.eval(c)
	if err != nil {
		return nil, err
	}
	b, err := truthOf(v, e.spel)
	if err != nil {
		return nil, err
	}
	if b {
		return e.then.eval(c)
	}
	return e.els.eval(c)
}

func (e *fragExpr) eval(c *scope) (any, error) {
	f := &Fragment{nodes: e.nodes}
	for _, a := range e.args {
		v, err := a.eval(c)
		if err != nil {
			return nil, err
		}
		f.args = append(f.args, v)
	}
	return f, nil
}

// Values: see model.go. Integers are int64 from here on.

func value(v any) (any, error) {
	switch v := v.(type) {
	case nil, string, bool, int64, *Fragment, LocalDate, Object, []any, *BindingResult, Errors:
		return v, nil
	case int:
		return int64(v), nil
	case int32:
		return int64(v), nil
	}
	return nil, unsupported("a model value of Go type %T", v)
}

func kind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "text"
	case bool:
		return "a boolean"
	case int64:
		return "a number"
	case *Fragment:
		return "a fragment"
	case LocalDate:
		return "a date"
	case []any:
		return "a list"
	case Object:
		return "an object"
	}
	return fmt.Sprintf("a %T", v)
}

// toString is Java's String.valueOf for the values modelled.
func toString(v any) (string, error) {
	switch v := v.(type) {
	case nil:
		return "null", nil
	case string:
		return v, nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case bool:
		return strconv.FormatBool(v), nil
	case LocalDate:
		return v.String(), nil
	case Object:
		return v.String(), nil
	}
	return "", unsupported("%s as text", kind(v))
}

var bigDecimal = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]{1,3})?$`)

// number is Thymeleaf's EvaluationUtils.evaluateAsNumber: a number, or
// text that starts like one and parses as a BigDecimal.
func number(v any) (*big.Rat, bool) {
	switch v := v.(type) {
	case int64:
		return new(big.Rat).SetInt64(v), true
	case string:
		if v == "" || !(v[0] >= '0' && v[0] <= '9' || v[0] == '+' || v[0] == '-') {
			return nil, false
		}
		s := strings.TrimFunc(v, func(r rune) bool { return r <= ' ' })
		if !bigDecimal.MatchString(s) {
			return nil, false
		}
		return new(big.Rat).SetString(s)
	}
	return nil, false
}

// thymeleafEquals is EqualsExpression: two things that read as numbers
// compare by value; otherwise by equality of the same type.
func thymeleafEquals(l, r any) (bool, error) {
	if l == nil || r == nil {
		return l == nil && r == nil, nil
	}
	if ln, ok := number(l); ok {
		if rn, ok := number(r); ok {
			return ln.Cmp(rn) == 0, nil
		}
	}
	switch l := l.(type) {
	case string:
		s, ok := r.(string)
		return ok && l == s, nil
	case bool:
		b, ok := r.(bool)
		return ok && l == b, nil
	case int64:
		n, ok := r.(int64)
		return ok && l == n, nil
	}
	return false, unsupported("comparing %s", kind(l))
}

// spelEquals is SpEL's ==: no conversion between text and numbers.
func spelEquals(l, r any) (bool, error) {
	if l == nil || r == nil {
		return l == nil && r == nil, nil
	}
	switch l := l.(type) {
	case string:
		s, ok := r.(string)
		return ok && l == s, nil
	case bool:
		b, ok := r.(bool)
		return ok && l == b, nil
	case int64:
		n, ok := r.(int64)
		return ok && l == n, nil
	}
	return false, unsupported("comparing %s", kind(l))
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
	case string:
		s := strings.ToLower(strings.TrimFunc(v, func(r rune) bool { return r <= ' ' }))
		return s != "false" && s != "off" && s != "no"
	}
	return true
}
