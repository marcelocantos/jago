// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"

	"github.com/marcelocantos/jago/rt/java"
)

// Test-only access to the path matchers, for the differential
// generators (pathdiff_test.go).

// diffOutcome runs f and gives its answer, or what stopped it: "refused"
// for a refusal by name, "error: CLASS: MESSAGE" for a Java exception.
func diffOutcome(f func() string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(*NotImplementedError); ok {
				out = "refused"
				return
			}
			if t := java.Caught(r); t != nil {
				out = "error: " + java.GetClass(t).GetName() + ": " + java.Str(java.SAny(t.GetMessage()))
				return
			}
			panic(r)
		}
	}()
	return f()
}

// PathPatternOutcome is PathPatternParser.defaultInstance.parse(pattern)
// .matches(PathContainer.parsePath(path)) as this pack does it: "true",
// "false", "perror" (the pattern does not parse), "refused" or an error.
func PathPatternOutcome(pattern, path string) string {
	return diffOutcome(func() string {
		p, err := parsePathPattern(pattern)
		if err != nil {
			if _, ok := err.(*patternError); ok {
				return "perror"
			}
			return "error: " + err.Error()
		}
		return fmt.Sprint(p.matches(parsePath(path)))
	})
}

// AntOutcome is new AntPathMatcher().match(pattern, path) as this pack
// does it, with the checks a matcher built from the pattern makes.
func AntOutcome(pattern, path string) string {
	return diffOutcome(func() string {
		if err := antPatternError(pattern); err != nil {
			return "perror"
		}
		checkAntBound("AntPathMatcher", pattern)
		return fmt.Sprint(antMatch(pattern, path))
	})
}

// ContextLookupClassified reports whether contextLookups classifies a
// type; ContextLookupTypes lists what it classifies.
func ContextLookupClassified(typ string) bool {
	_, ok := contextLookups[typ]
	return ok
}

func ContextLookupTypes() []string {
	out := make([]string, 0, len(contextLookups))
	for typ := range contextLookups {
		out = append(out, typ)
	}
	return out
}
