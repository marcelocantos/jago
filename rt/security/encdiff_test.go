// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// diffEncoders are the encoders the differential compares, by the names
// testdata/diff/src/diff/Diff.java gives them.
func diffEncoders() map[string]security.PasswordEncoder {
	return map[string]security.PasswordEncoder{
		"bcrypt":        security.NewBCryptPasswordEncoder(nil),
		"bcrypt(4)":     security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Strength: 4}),
		"bcrypt($2B,4)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2b", Strength: 4}),
		"bcrypt($2Y,4)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2y", Strength: 4}),
		"delegating":    security.CreateDelegatingPasswordEncoder(),
		"noop":          security.NoOpPasswordEncoderInstance(),
		"pbkdf2(v5_8)":  security.Pbkdf2DefaultsForSpringSecurity_v5_8(),
		"pbkdf2(v5_5)":  security.Pbkdf2DefaultsForSpringSecurity_v5_5(),
		"scrypt(v5_8)":  security.SCryptDefaultsForSpringSecurity_v5_8(),
		"scrypt(v4_1)":  security.SCryptDefaultsForSpringSecurity_v4_1(),
		"argon2(v5_8)":  security.Argon2DefaultsForSpringSecurity_v5_8(),
		"argon2(v5_2)":  security.Argon2DefaultsForSpringSecurity_v5_2(),
		"sha256":        security.NewStandardPasswordEncoder(),
		"MD5":           security.NewMessageDigestPasswordEncoder("MD5"),
		"SHA-1":         security.NewMessageDigestPasswordEncoder("SHA-1"),
		"SHA-256":       security.NewMessageDigestPasswordEncoder("SHA-256"),
		"MD4":           security.NewMd4PasswordEncoder(),
		"ldap":          security.NewLdapShaPasswordEncoder(),
	}
}

// expensive encoders take a tenth of a second or more per check: they
// get fewer passwords.
var expensiveEncoders = map[string]bool{
	"bcrypt": true, "pbkdf2(v5_8)": true, "pbkdf2(v5_5)": true, "scrypt(v5_8)": true, "scrypt(v4_1)": true,
	"argon2(v5_8)": true, "argon2(v5_2)": true,
}

// The delegating encoder's ids, with the encoder each names.
var delegatingIDs = [][2]string{
	{"bcrypt", "bcrypt"}, {"noop", "noop"}, {"pbkdf2@SpringSecurity_v5_8", "pbkdf2(v5_8)"}, {"pbkdf2", "pbkdf2(v5_5)"},
	{"scrypt@SpringSecurity_v5_8", "scrypt(v5_8)"}, {"scrypt", "scrypt(v4_1)"}, {"argon2@SpringSecurity_v5_8", "argon2(v5_8)"},
	{"argon2", "argon2(v5_2)"}, {"sha256", "sha256"}, {"MD5", "MD5"}, {"SHA-1", "SHA-1"}, {"SHA-256", "SHA-256"},
	{"MD4", "MD4"}, {"ldap", "ldap"},
}

// TestPasswordEncoderDifferential asks real Spring on each line whether
// each encoder matches each password against each stored value and
// compares this pack's answer: passwords empty, very long, at BCrypt's
// 72-byte limit, non-ASCII, astral, with a NUL, with lone surrogates,
// and random ones from the seed; stored values Spring made, malformed
// ones, and every prefix of what the delegating encoder stores for each
// of its ids. A match here where Spring does not match (an admission
// Spring refuses) or the reverse fails the test; other differences (a
// different exception, or an exception against false) are reported.
// Hashes this pack makes are given to Spring too, which must accept
// them with their password and refuse them with another.
func TestPasswordEncoderDifferential(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the recorder and runs the JVM")
	}
	// Each line is its own process. UseVersion is process-wide.
	// The Java sources and the seed are inputs of this test, opened
	// here so a change is not hidden by the test cache.
	runAcrossLines(t, "diff", bootLines, diffInputPaths(t))
}

func diffPasswordLine(t *testing.T, line bootLine) {
	seed := diffSeed(t)
	r := rand.New(rand.NewPCG(seed, seed^0xc2b2ae3d27d4eb4f))
	passwords := []string{"", "a", "password", "Password", " password", "password ", "pässwörd", "密码", "😀",
		strings.Repeat("x", 72), strings.Repeat("x", 73), strings.Repeat("é", 36), strings.Repeat("é", 37),
		strings.Repeat("p", 1000), strings.Repeat("é", 600), "\x00", "a\x00b", "K",
		java.StringValueOfChars([]uint16{0xD800}), java.StringValueOfChars([]uint16{0xDC00}),
		java.StringValueOfChars([]uint16{0xD800, 'x'}), java.StringValueOfChars([]uint16{'a', 'b', 0xDBFF})}
	pool := []uint16{'a', 'z', 'A', '0', ' ', '$', '{', '}', '%', 0xE9, 0x4E2D, 0xD83D, 0xDE00, 0xD800, 0xDC00, 0, 0x212A}
	for i := 0; i < 20; i++ {
		var u []uint16
		for k := r.IntN(90); k > 0; k-- {
			u = append(u, pool[r.IntN(len(pool))])
		}
		passwords = append(passwords, java.StringValueOfChars(u))
	}
	malformed := []string{"", " ", "x", "{", "}", "{}", "{}x", "{noop}", "{noop}password", "{bcrypt}", "{bcrypt}x", "{unknown}x",
		"{{bcrypt}}x", "{bcrypt", "bcrypt}x", "{BCRYPT}$2a$04$abcdefghijklmnopqrstuuCq7YPn5Rq63x1Lad4cllHVsNJmRDjZm",
		"$2a$", "$2a$10$", "$2a$10$abc", "$2$04$abcdefghijklmnopqrstuuCq7YPn5Rq63x1Lad4cllHVsNJmRDjZm",
		"$2x$04$abcdefghijklmnopqrstuuCq7YPn5Rq63x1Lad4cllHVsNJmRDjZm", "$2a$99$abcdefghijklmnopqrstuuCq7YPn5Rq63x1Lad4cllHVsNJmRDjZm",
		"$2a$04$!!!!!!!!!!!!!!!!!!!!!!Cq7YPn5Rq63x1Lad4cllHVsNJmRDjZm", "abc", "abcd", "0123456789abcdef", strings.Repeat("zz", 40),
		strings.Repeat("ab", 41) + "a", "$e0801$", "$e0801$x$y", "$argon2id$v=19$m=16384,t=2,p=1$", "$argon2id$v=19$m=16384,t=2,p=1$YWJj$YWJj",
		"$argon2x$v=19$m=16,t=2,p=1$YWJj$YWJj", "{SSHA}", "{SHA}", "{SSHA}YWJj", "{MD5}", "{SHA-1}xyz", "{ldap}", "{ldap}{SSHA}",
		"{sha256}", "{sha256}zz", "{MD4}", "{MD4}{x}y", "{pbkdf2}", "{scrypt}", "{argon2}", "{argon2}$argon2id$", "password"}

	boot := fullBoot(line)
	if err := security.UseVersion(line.security); err != nil {
		t.Fatal(err)
	}
	names := sortedKeys(diffEncoders())
	// 1. Spring makes hashes: each encoder, a few passwords.
	var encodeQ [][]string
	for _, e := range names {
		for _, p := range diffEncodePasswords(e) {
			encodeQ = append(encodeQ, []string{"encode", e, p})
		}
	}
	askSpring := springQueries(t, boot)
	encoded := askSpring(encodeQ)
	made := map[string][]string{} // encoder -> stored values Spring made
	madeFor := map[string]string{}
	for i, q := range encodeQ {
		if !strings.HasPrefix(encoded[i], "error: ") && encoded[i] != java.NullString {
			made[q[1]] = append(made[q[1]], encoded[i])
			madeFor[q[1]+"\x00"+encoded[i]] = q[2]
		}
	}
	// 2. The matches queries.
	type query struct{ encoder, raw, stored string }
	var qs []query
	for _, e := range names {
		ps := diffMatchPasswords(e, passwords)
		stored := append(append([]string{}, malformed...), made[e]...)
		for _, s := range stored {
			for _, p := range ps {
				qs = append(qs, query{e, p, s})
			}
			// The password the value was made from, and a variant.
			if p, ok := madeFor[e+"\x00"+s]; ok {
				qs = append(qs, query{e, p, s}, query{e, p + "x", s})
			}
		}
		// Every prefix of each value Spring made (cheap encoders;
		// the expensive ones are covered through the delegating
		// encoder below, with one password).
		if !expensiveEncoders[e] {
			for _, s := range made[e] {
				for _, pre := range prefixesOf(s) {
					qs = append(qs, query{e, madeFor[e+"\x00"+s], pre})
				}
			}
		}
	}
	// Every prefix of what the delegating encoder stores, for each id.
	prefixes := 0
	for _, id := range delegatingIDs {
		if len(made[id[1]]) == 0 {
			continue
		}
		s := made[id[1]][0]
		full := "{" + id[0] + "}" + s
		pw := madeFor[id[1]+"\x00"+s]
		for _, pre := range append(prefixesOf(full), full) {
			qs = append(qs, query{"delegating", pw, pre})
			prefixes++
		}
		qs = append(qs, query{"delegating", pw + "x", full})
	}
	// Hashes this pack makes, for Spring to verify.
	encs := diffEncoders()
	goMade := 0
	for _, e := range names {
		if expensiveEncoders[e] && e != "bcrypt" {
			continue
		}
		for _, p := range diffGoMadePasswords(e) {
			h := outcome(func() string { return java.Str(java.SAny(encs[e].Encode(p))) })
			if strings.HasPrefix(h, "error: ") || h == "null" {
				continue
			}
			qs = append(qs, query{e, p, h}, query{e, p + "x", h})
			goMade++
		}
	}
	var matchQ [][]string
	for _, q := range qs {
		matchQ = append(matchQ, []string{"match", q.encoder, q.raw, q.stored})
	}
	answers := askSpring(matchQ)
	if err := security.UseVersion(line.security); err != nil {
		t.Fatal(err)
	}
	encs = diffEncoders()
	tally := map[string]int{}
	var blockers, others []string
	for i, q := range qs {
		spring := answers[i]
		goes := outcome(func() string { return fmt.Sprint(encs[q.encoder].Matches(q.raw, q.stored)) })
		desc := fmt.Sprintf("%s raw=%.60s stored=%.90s: spring %s, go %s", q.encoder, sectest.QuoteJava(q.raw), sectest.QuoteJava(q.stored), spring, goes)
		kind := diffClass(spring, goes)
		tally[kind]++
		switch kind {
		case "go-admits-where-spring-denies":
			blockers = append(blockers, "admits where Spring denies: "+desc)
		case "go-denies-where-spring-admits":
			blockers = append(blockers, "denies where Spring admits: "+desc)
		case "both-deny-differently":
			others = append(others, desc)
		}
	}
	for _, b := range blockers {
		t.Error(b)
	}
	sort.Strings(others)
	for i, o := range others {
		if i < 40 {
			t.Logf("both deny, differently: %s", o)
		}
	}
	t.Logf("Boot %s (Spring Security %s), seed %d: %d matches pairs (%d prefixes of delegating values over %d ids, %d hashes this pack made): %v",
		line.boot, line.security, seed, len(qs), prefixes, len(delegatingIDs), goMade, tally)
}

// diffClass is how one pair is counted. An admit against a deny is a
// failure. The same exception class is not: the JVM drops the message
// of an implicit exception once the code is compiled.
func diffClass(spring, goes string) string {
	switch {
	case spring == goes:
		return "same"
	case goes == "true":
		return "go-admits-where-spring-denies"
	case spring == "true":
		return "go-denies-where-spring-admits"
	case exceptionClass(spring) != "" && exceptionClass(spring) == exceptionClass(goes):
		return "same-exception-class"
	default:
		return "both-deny-differently"
	}
}

// diffEncodePasswords is what Spring is asked to hash. Every encoder,
// bcrypt included, gets the same four passwords.
func diffEncodePasswords(string) []string {
	return []string{"password", "pässwörd", strings.Repeat("x", 73), "😀"}
}

// diffMatchPasswords is the raw passwords matched against stored
// values. Expensive encoders get four, not one: a shorter list is a
// check that did not run.
func diffMatchPasswords(encoder string, all []string) []string {
	if expensiveEncoders[encoder] {
		return []string{"", "password", strings.Repeat("x", 73), java.StringValueOfChars([]uint16{0xD800})}
	}
	return all
}

func diffGoMadePasswords(string) []string {
	return []string{"password", "pässwörd", "😀", strings.Repeat("é", 37)}
}

// TestSeededEncoderDisagreementIsAFailure locks the matrix the rejected
// cut removed. That cut kept raw password "password" for default bcrypt
// and dropped the empty password, the 73-byte password and the lone
// surrogate. A Go accept where Spring rejects on one of those is a
// failure only when the pair is in the set. Counted 2026-12-16: the
// short list catches 1 of these 4 passwords, the full list catches 4.
func TestSeededEncoderDisagreementIsAFailure(t *testing.T) {
	lone := java.StringValueOfChars([]uint16{0xD800})
	cases := []string{"", "password", strings.Repeat("x", 73), lone}
	got := diffMatchPasswords("bcrypt", cases)
	for _, want := range cases {
		if !stringIn(got, want) {
			t.Errorf("bcrypt matrix dropped a seeded password")
		}
	}
	short := []string{"password"}
	caught := 0
	for _, want := range cases {
		if stringIn(short, want) {
			caught++
		}
	}
	if caught != 1 || len(got) != len(cases) {
		t.Fatalf("short list catches %d of %d, full list has %d", caught, len(cases), len(got))
	}
	if len(diffEncodePasswords("bcrypt")) != 4 {
		t.Errorf("bcrypt encode list was shortened")
	}
	if diffClass("false", "true") != "go-admits-where-spring-denies" {
		t.Fatal("seeded disagreement was not a failure")
	}
	if diffClass("true", "false") != "go-denies-where-spring-admits" {
		t.Fatal("seeded disagreement was not a failure")
	}
	if diffClass("false", "false") != "same" {
		t.Fatal("agreement was classified as a failure")
	}
}

func stringIn(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// prefixesOf lists the proper prefixes of a Java string, by UTF-16
// unit, as Java's substring(0, k) gives them.
func prefixesOf(s string) []string {
	units := java.StringToCharArray(s)
	var out []string
	for k := 0; k < len(units); k++ {
		out = append(out, java.StringValueOfChars(units[:k]))
	}
	return out
}

// exceptionClass is the class of an "error: CLASS: MESSAGE" outcome.
func exceptionClass(outcome string) string {
	rest, ok := strings.CutPrefix(outcome, "error: ")
	if !ok {
		return ""
	}
	class, _, _ := strings.Cut(rest, ":")
	return class
}
