// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"crypto/sha256"
	"fmt"
	"sync"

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

// The replays send the same Basic credentials to every configuration on
// every line, and bcrypt's answer for one (password, salt, rounds) never
// changes: compute each once per test process. Each first computation is
// real, so a wrong bcrypt still fails the first exchange that uses it
// (and the encoder differentials, whose inputs are all distinct).
var (
	bcryptMemoMu sync.Mutex
	bcryptMemoed = map[string]*bcryptMemoEntry{}
)

type bcryptMemoEntry struct {
	once sync.Once
	out  []byte
}

func init() {
	bcryptMemo = func(key string, compute func() []byte) []byte {
		bcryptMemoMu.Lock()
		e := bcryptMemoed[key]
		if e == nil {
			e = &bcryptMemoEntry{}
			bcryptMemoed[key] = e
		}
		bcryptMemoMu.Unlock()
		e.once.Do(func() { e.out = compute() })
		return append([]byte(nil), e.out...)
	}
}

// A login that upgrades a stored password encodes it with a random salt
// at cost 10, so no two such encodes can share a memo entry, and the
// JDBC replays do hundreds of them. The replays compare shape, not salt
// (the salt is random in Spring's recording too), so gensalt gives each
// call one of three fixed salts in turn: still distinct values, but each
// (password, salt) is computed once. Salt randomness itself is Go's
// crypto/rand and is not what these tests hold.
type cycleSalts struct {
	mu sync.Mutex
	n  int
}

func (c *cycleSalts) Read(p []byte) (int, error) {
	c.mu.Lock()
	k := c.n % 3
	c.n++
	c.mu.Unlock()
	sum := sha256.Sum256([]byte(fmt.Sprintf("jago bcrypt test salt %d", k)))
	return copy(p, sum[:]), nil
}

func init() { bcryptSaltSource = &cycleSalts{} }
