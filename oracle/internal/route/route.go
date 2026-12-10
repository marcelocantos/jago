// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package route matches requests against a case's declared operation.
//
// An operation is "METHOD /path/template": an upper-case HTTP method, one
// space, and a path whose segments are literal or a {name} placeholder
// that matches exactly one non-empty segment. A request matches when its
// method is the operation's and its path (query string removed) has the
// same number of segments, each literal one equal. Nothing else is
// inferred: no prefix matching, no optional segments, no wildcards.
package route

import (
	"fmt"
	"regexp"
	"strings"
)

// Operation is a parsed operation.
type Operation struct {
	Method   string
	Segments []string // "{name}" for a placeholder
}

var methodRE = regexp.MustCompile(`^[A-Z]+$`)

// Parse reads "METHOD /path/template".
func Parse(op string) (Operation, error) {
	method, path, ok := strings.Cut(op, " ")
	if !ok || !methodRE.MatchString(method) || !strings.HasPrefix(path, "/") || strings.ContainsAny(path, " ?#") {
		return Operation{}, fmt.Errorf("operation %q: want \"METHOD /path\", path segments literal or {name}", op)
	}
	segs := split(path)
	for _, s := range segs {
		if strings.ContainsAny(s, "{}") && !isPlaceholder(s) {
			return Operation{}, fmt.Errorf("operation %q: segment %q mixes text and a placeholder", op, s)
		}
	}
	return Operation{Method: method, Segments: segs}, nil
}

func split(path string) []string {
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	return strings.Split(strings.TrimPrefix(path, "/"), "/")
}

func isPlaceholder(s string) bool {
	return len(s) > 2 && strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") && !strings.ContainsAny(s[1:len(s)-1], "{}")
}

// Matches reports whether a request that was sent (method and path as
// dispatched) is the operation.
func (o Operation) Matches(method, path string) bool {
	return o.match(method, path, false)
}

// MatchesTemplate reports whether a request as a suite writes it, before
// its ${…} captures are filled in, can be the operation: a segment that
// holds a capture matches a placeholder or any literal.
func (o Operation) MatchesTemplate(method, path string) bool {
	return o.match(method, path, true)
}

func (o Operation) match(method, path string, template bool) bool {
	if strings.ToUpper(method) != o.Method {
		return false
	}
	segs := split(path)
	if len(segs) != len(o.Segments) {
		return false
	}
	for i, want := range o.Segments {
		got := segs[i]
		switch {
		case template && strings.Contains(got, "${"):
		case isPlaceholder(want):
			if got == "" {
				return false
			}
		case got != want:
			return false
		}
	}
	return true
}

// String writes the operation back.
func (o Operation) String() string {
	return o.Method + " /" + strings.Join(o.Segments, "/")
}
