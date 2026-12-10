// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
)

// profileMatcher is a parsed Profiles: whether the profiles a predicate
// accepts satisfy it.
type profileMatcher func(active func(string) bool) bool

// parseProfiles is Profiles.of(expressions...) (Spring's ProfilesParser):
// any of the expressions matching is a match; every expression must
// parse.
func parseProfiles(exprs []string) (profileMatcher, error) {
	if len(exprs) == 0 {
		return nil, fmt.Errorf("config: Must specify at least one profile expression")
	}
	parsed := make([]profileMatcher, len(exprs))
	for i, e := range exprs {
		m, err := parseProfileExpression(e)
		if err != nil {
			return nil, err
		}
		parsed[i] = m
	}
	return func(active func(string) bool) bool {
		for _, m := range parsed {
			if m(active) {
				return true
			}
		}
		return false
	}, nil
}

type profileContext int

const (
	ctxNone profileContext = iota
	ctxNegate
	ctxParenthesis
)

// profileTokens is java.util.StringTokenizer with "()&|!" as delimiters
// that are returned as tokens.
type profileTokens struct {
	tokens []string
	pos    int
}

func tokenizeProfiles(expr string) *profileTokens {
	t := &profileTokens{}
	start := 0
	for i, c := range expr {
		if strings.ContainsRune("()&|!", c) {
			if i > start {
				t.tokens = append(t.tokens, expr[start:i])
			}
			t.tokens = append(t.tokens, string(c))
			start = i + 1
		}
	}
	if start < len(expr) {
		t.tokens = append(t.tokens, expr[start:])
	}
	return t
}

func parseProfileExpression(expr string) (profileMatcher, error) {
	if !hasText(expr) {
		return nil, fmt.Errorf("config: Invalid profile expression [%s]: must contain text", expr)
	}
	return parseProfileTokens(expr, tokenizeProfiles(expr), ctxNone)
}

func malformed(expr string) error {
	return fmt.Errorf("config: Malformed profile expression [%s]", expr)
}

func parseProfileTokens(expr string, tokens *profileTokens, context profileContext) (profileMatcher, error) {
	var elements []profileMatcher
	operator := "" // "", "&" or "|"
	operandExpected := true
	wellFormed := func(ok bool) error {
		if !ok {
			return malformed(expr)
		}
		return nil
	}
	for tokens.pos < len(tokens.tokens) {
		token := javaTrim(tokens.tokens[tokens.pos])
		tokens.pos++
		if token == "" {
			continue
		}
		switch token {
		case "(":
			if err := wellFormed(operandExpected); err != nil {
				return nil, err
			}
			contents, err := parseProfileTokens(expr, tokens, ctxParenthesis)
			if err != nil {
				return nil, err
			}
			if context == ctxNegate {
				return contents, nil
			}
			elements = append(elements, contents)
			operandExpected = false
		case "&", "|":
			if err := wellFormed(operator == token || (operator == "" && !operandExpected)); err != nil {
				return nil, err
			}
			operator = token
			operandExpected = true
		case "!":
			if err := wellFormed(operandExpected); err != nil {
				return nil, err
			}
			inner, err := parseProfileTokens(expr, tokens, ctxNegate)
			if err != nil {
				return nil, err
			}
			negated := profileMatcher(func(a func(string) bool) bool { return !inner(a) })
			if context == ctxNegate {
				return negated, nil
			}
			elements = append(elements, negated)
			operandExpected = false
		case ")":
			if context == ctxParenthesis {
				if err := wellFormed(!operandExpected); err != nil {
					return nil, err
				}
				return mergeProfiles(expr, elements, operator)
			}
			return nil, malformed(expr)
		default:
			if err := wellFormed(operandExpected && !containsWhitespace(token)); err != nil {
				return nil, err
			}
			name := token
			value := profileMatcher(func(a func(string) bool) bool { return a(name) })
			if context == ctxNegate {
				return value, nil
			}
			elements = append(elements, value)
			operandExpected = false
		}
	}
	if err := wellFormed(context != ctxParenthesis && !operandExpected); err != nil {
		return nil, err
	}
	return mergeProfiles(expr, elements, operator)
}

func mergeProfiles(expr string, elements []profileMatcher, operator string) (profileMatcher, error) {
	if len(elements) == 0 {
		return nil, malformed(expr)
	}
	if len(elements) == 1 {
		return elements[0], nil
	}
	if operator == "&" {
		return func(a func(string) bool) bool {
			for _, e := range elements {
				if !e(a) {
					return false
				}
			}
			return true
		}, nil
	}
	return func(a func(string) bool) bool {
		for _, e := range elements {
			if e(a) {
				return true
			}
		}
		return false
	}, nil
}
