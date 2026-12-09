// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
	"unicode"
)

// profileExpr is a parsed @Profile / on-profile expression.
type profileExpr interface {
	matches(active func(string) bool) bool
}

type (
	profileName string
	profileNot  struct{ x profileExpr }
	profileAnd  []profileExpr
	profileOr   []profileExpr
)

func (p profileName) matches(f func(string) bool) bool { return f(string(p)) }
func (p profileNot) matches(f func(string) bool) bool  { return !p.x.matches(f) }
func (p profileAnd) matches(f func(string) bool) bool {
	for _, x := range p {
		if !x.matches(f) {
			return false
		}
	}
	return true
}
func (p profileOr) matches(f func(string) bool) bool {
	for _, x := range p {
		if x.matches(f) {
			return true
		}
	}
	return false
}

type profileParser struct {
	expr   string
	tokens []string
	pos    int
}

func malformed(expr string) error {
	return fmt.Errorf("config: Malformed profile expression [%s]", expr)
}

// parseProfileExpr parses an expression: names, "!", "&", "|" and
// parentheses. "&" and "|" do not mix without parentheses.
func parseProfileExpr(expr string) (profileExpr, error) {
	if strings.TrimSpace(expr) == "" {
		return nil, fmt.Errorf("config: Invalid profile expression [%s]: must contain text", expr)
	}
	p := &profileParser{expr: expr, tokens: tokenizeProfile(expr)}
	e, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.tokens) {
		return nil, malformed(expr)
	}
	return e, nil
}

func tokenizeProfile(expr string) []string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			tokens = append(tokens, t)
		}
		cur.Reset()
	}
	for _, c := range expr {
		if strings.ContainsRune("()&|!", c) {
			flush()
			tokens = append(tokens, string(c))
			continue
		}
		cur.WriteRune(c)
	}
	flush()
	return tokens
}

func (p *profileParser) peek() string {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return ""
}

func (p *profileParser) parseExpr() (profileExpr, error) {
	first, err := p.parseUnit()
	if err != nil {
		return nil, err
	}
	items := []profileExpr{first}
	op := ""
	for p.peek() == "&" || p.peek() == "|" {
		cur := p.tokens[p.pos]
		if op != "" && cur != op {
			return nil, malformed(p.expr)
		}
		op = cur
		for p.peek() == cur { // a repeated operator counts once
			p.pos++
		}
		u, err := p.parseUnit()
		if err != nil {
			return nil, err
		}
		items = append(items, u)
	}
	switch {
	case len(items) == 1:
		return items[0], nil
	case op == "&":
		return profileAnd(items), nil
	}
	return profileOr(items), nil
}

func (p *profileParser) parseUnit() (profileExpr, error) {
	t := p.peek()
	switch t {
	case "":
		return nil, malformed(p.expr)
	case "!":
		p.pos++
		x, err := p.parseUnit()
		if err != nil {
			return nil, err
		}
		return profileNot{x}, nil
	case "(":
		p.pos++
		x, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if p.peek() != ")" {
			return nil, malformed(p.expr)
		}
		p.pos++
		return x, nil
	case ")", "&", "|":
		return nil, malformed(p.expr)
	}
	for _, c := range t {
		if unicode.IsSpace(c) {
			return nil, malformed(p.expr)
		}
	}
	p.pos++
	return profileName(t), nil
}
