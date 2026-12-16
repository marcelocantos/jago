// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// TestPathPatternDifferential generates thousands of pattern and path
// pairs (multi-byte and surrogate characters, '?', '*', '**', {var},
// {var:regex}, {*var}, trailing separators, encoded separators and
// escapes, case variants, path parameters) and asks real Spring on each
// line (PathPatternParser.defaultInstance and new AntPathMatcher(),
// their defaults: case-sensitive, no optional trailing separator; other
// settings are refused at translation) whether each pattern matches
// each path, and compares this pack's answer.
//
// The semantics are compared with the regex-bound check off (S28), so
// every pattern is compared; then, on the line's own Spring Framework,
// every pattern this pack accepts must not make Spring throw on any
// path, the longest the container admits included: Spring's own charAt
// count is reported for those.
//
// A match where Spring does not match, or the reverse, is an access
// decision that can differ; on a path the container and the firewall
// let through, either fails the test. Pairs whose path Tomcat or
// StrictHttpFirewall refuses before any matcher runs are compared and
// reported, and do not fail it. testdata/diff/paths.tsv holds pairs
// kept as fixtures; they are always included.
func TestPathPatternDifferential(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the recorder and runs the JVM")
	}
	seed := diffSeed(t)
	count := 4000
	if v := os.Getenv("JAGO_SECURITY_DIFF_PAIRS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatal(err)
		}
		count = n
	}
	pairs := generatePathPairs(seed, count)
	kept := readKeptPairs(t)
	pairs = append(pairs, kept...)
	long := longPathPairs()
	for _, line := range bootLines {
		if only := os.Getenv("JAGO_SECURITY_DIFF_BOOT"); only != "" && only != line.boot {
			continue // diagnosis only
		}
		t.Run(line.boot, func(t *testing.T) {
			var queries [][]string
			for _, p := range pairs {
				queries = append(queries, []string{p.op, p.pattern, p.path})
			}
			for _, p := range long {
				queries = append(queries, []string{p.op + "count", p.pattern, p.path})
			}
			askSpring := springQueries(t, fullBoot(line))
			answers := askSpring(queries)
			if err := security.UseVersion(line.security); err != nil {
				t.Fatal(err)
			}
			// Semantics, with the bound check off.
			if err := security.UseFrameworkVersion("7.0.7"); err != nil {
				t.Fatal(err)
			}
			tally := map[string]int{}
			var blockers, unreachable []string
			for i, p := range pairs {
				spring := answers[i]
				goes := goPathOutcome(p.op, p.pattern, p.path)
				class := comparePath(spring, goes)
				reach := reachable(p.path)
				tally[p.op+" "+class]++
				if spring == "true" || spring == "false" {
					tally[p.op+" spring-"+spring]++
				}
				if class == "same" || class == "both-refuse-pattern" || class == "go-refuses-the-pattern" {
					continue
				}
				desc := fmt.Sprintf("%s %s %s: spring %s, go %s", p.op, sectest.QuoteJava(p.pattern), sectest.QuoteJava(p.path), spring, goes)
				if reach != "" {
					unreachable = append(unreachable, desc+" ("+reach+")")
					continue
				}
				blockers = append(blockers, class+": "+desc)
			}
			// The bound, on the line's own Framework: every pattern this
			// pack accepts must not make Spring throw.
			if err := security.UseFrameworkVersion(line.framework); err != nil {
				t.Fatal(err)
			}
			refused, maxCount := 0, map[string]int64{}
			for i, p := range long {
				spring := answers[len(pairs)+i]
				result, count, _ := strings.Cut(spring, " charAt=")
				goes := goPathOutcome(p.op, p.pattern, p.path)
				n, _ := strconv.ParseInt(count, 10, 64)
				if goes == "refused" {
					refused++
					t.Logf("%s %s on a %d-char segment: refused here; Spring: %s, %d charAt", p.op, p.pattern, len(p.path), result, n)
					continue
				}
				if n > maxCount[p.op] {
					maxCount[p.op] = n
				}
				if strings.Contains(result, "IllegalStateException") {
					blockers = append(blockers, fmt.Sprintf("bound: %s %s on a %d-char path: Spring throws (%s) and this pack accepts the pattern (%s)", p.op, p.pattern, len(p.path), result, goes))
				} else if result != goes {
					blockers = append(blockers, fmt.Sprintf("long: %s %s on a %d-char path: spring %s, go %s", p.op, p.pattern, len(p.path), result, goes))
				}
			}
			for _, b := range blockers {
				t.Error(b)
			}
			sort.Strings(unreachable)
			for i, u := range unreachable {
				if i < 30 {
					t.Logf("differs where the container or firewall refuses the path first: %s", u)
				}
			}
			var keys []string
			for k := range tally {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var parts []string
			for _, k := range keys {
				parts = append(parts, fmt.Sprintf("%s=%d", k, tally[k]))
			}
			t.Logf("Boot %s (Framework %s), seed %d: %d pairs (%d kept) %s; %d differ only where the container or firewall refuses the path; %d blocking",
				line.boot, line.framework, seed, len(pairs), len(kept), strings.Join(parts, " "), len(unreachable), len(blockers))
			t.Logf("Boot %s: %d longest-segment pairs: %d patterns refused here (S28); of the accepted, Spring's most charAt calls on one segment: PathPattern %d, Ant %d (the bound is %d)",
				line.boot, len(long), refused, maxCount["pp"], maxCount["ant"], 1_000_000)
		})
	}
}

type pathPair struct{ op, pattern, path string }

func goPathOutcome(op, pattern, path string) string {
	if op == "ant" {
		return security.AntOutcome(pattern, path)
	}
	return security.PathPatternOutcome(pattern, path)
}

// comparePath classifies Spring's answer against this pack's.
func comparePath(spring, goes string) string {
	switch {
	case strings.HasPrefix(spring, "perror"):
		if goes == "perror" || goes == "refused" {
			return "both-refuse-pattern"
		}
		return "go-accepts-a-pattern-spring-refuses"
	case spring == goes:
		return "same"
	case goes == "perror":
		return "go-refuses-a-pattern-spring-accepts"
	case goes == "refused":
		return "go-refuses-the-pattern"
	case spring == "false" && goes == "true":
		return "go-matches-where-spring-does-not"
	case spring == "true" && goes == "false":
		return "spring-matches-where-go-does-not"
	case strings.HasPrefix(spring, "error"):
		return "spring-throws"
	}
	return "go-throws"
}

// reachable says why no request could carry the path to a matcher
// ("" when one could): Tomcat refuses a malformed escape and an escape
// that is not UTF-8; StrictHttpFirewall refuses ';', an encoded '/',
// '\', '%' or '.', '//', a '.' or '..' segment, NUL and control
// characters. This is a reading of their sources, checked by the
// recorded fixtures (basic.txt, text.txt), not exhaustive.
func reachable(path string) string {
	if !strings.HasPrefix(path, "/") {
		return "no leading '/'"
	}
	for i := 0; i < len(path); i++ {
		if path[i] != '%' {
			continue
		}
		if i+2 >= len(path) || !isHex(path[i+1]) || !isHex(path[i+2]) {
			return "malformed escape (Tomcat)"
		}
	}
	lower := strings.ToLower(path)
	for _, bad := range []string{";", "%2f", "%5c", "%25", "%2e", "%00", "\\", "//"} {
		if strings.Contains(lower, bad) {
			return "contains " + bad + " (firewall)"
		}
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "." || seg == ".." {
			return "a dot segment (firewall)"
		}
	}
	for _, r := range path {
		if r < 0x20 || r == 0x7f {
			return "a control character (firewall)"
		}
	}
	// Escapes must decode as UTF-8 (Tomcat).
	var raw []byte
	for i := 0; i < len(path); i++ {
		if path[i] == '%' {
			v, _ := strconv.ParseUint(path[i+1:i+3], 16, 8)
			raw = append(raw, byte(v))
			i += 2
			continue
		}
		raw = append(raw, path[i])
	}
	if !utf8.Valid(raw) {
		return "an escape that is not UTF-8 (Tomcat)"
	}
	return ""
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

var (
	// Characters for literal text: ASCII, Latin-1 and its case pairs, a
	// CJK character, an astral one (a surrogate pair in Java), the
	// Kelvin sign and the dotless and dotted i (case folding), a
	// titlecase digraph.
	literalChars = []string{"a", "b", "c", "x", "A", "B", "0", "9", "-", ".", "_", "~", "é", "É", "ß", "中", "😀", "K", "ı", "İ", "ǅ"}
	// Extra text a path may carry: escapes of ASCII, of multi-byte UTF-8
	// and of separators, '+', a path parameter, malformed escapes.
	pathExtras = []string{"%41", "%61", "%C3%A9", "%c3%a9", "%E4%B8%AD", "%F0%9F%98%80", "%20", "%2F", "%2f", "%5C", "%2E", "%25", "+", "%C3", "%zz", "%"}
	regexes    = []string{"[a-z]+", "\\d+", ".*", "a.c", "(?i)k", "[^-]+", "\\w+", "[é中]+", "x{2}", "[0-9]{3}", "(a|b)+", ".+", "[a-zA-Z0-9_-]+", "\\p{L}+", "[^/]+", "a*", "b?", "[😀]", ".", "\\.json"}
)

// generatePathPairs makes n pairs from a seed: a pattern from a small
// grammar, a path made from it (so that many match), then mutated.
func generatePathPairs(seed uint64, n int) []pathPair {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	pick := func(xs []string) string { return xs[r.IntN(len(xs))] }
	lit := func() string {
		var b strings.Builder
		for k := 1 + r.IntN(3); k > 0; k-- {
			b.WriteString(pick(literalChars))
		}
		return b.String()
	}
	text := func() string {
		var b strings.Builder
		for k := r.IntN(4); k > 0; k-- {
			if r.IntN(4) == 0 {
				b.WriteString(pick(pathExtras))
			} else {
				b.WriteString(pick(literalChars))
			}
		}
		return b.String()
	}
	var out []pathPair
	for len(out) < n {
		op := "pp"
		if r.IntN(3) == 0 {
			op = "ant"
		}
		var pat, path []string
		segs := 1 + r.IntN(4)
		vars := 0
		varName := func() string {
			if vars > 0 && r.IntN(8) == 0 {
				return "v" + strconv.Itoa(r.IntN(vars)) // a repeated name
			}
			vars++
			return "v" + strconv.Itoa(vars-1)
		}
		for s := 0; s < segs; s++ {
			var ps, xs string
			switch k := r.IntN(100); {
			case k < 30:
				ps = lit()
				xs = ps
			case k < 38:
				ps, xs = "*", text()
			case k < 44:
				ps = "**"
				var parts []string
				for m := r.IntN(3); m > 0; m-- {
					parts = append(parts, lit())
				}
				xs = strings.Join(parts, "/")
			case k < 52:
				a := lit()
				switch r.IntN(3) {
				case 0:
					ps, xs = a+"?", a+pick(literalChars)
				case 1:
					ps, xs = "?"+a, pick(literalChars)+a
				default:
					ps, xs = "??", pick(literalChars)+pick(literalChars)
				}
			case k < 60:
				ps, xs = "{"+varName()+"}", lit()
			case k < 70:
				re := pick(regexes)
				ps, xs = "{"+varName()+":"+re+"}", pick([]string{"abc", "123", "a", "k", "K", "K", "xx", "é中", "😀", "a.c", "abab", "x.json", "-", ""})
			case k < 78:
				a, b := lit(), lit()
				switch r.IntN(3) {
				case 0:
					ps, xs = a+"*", a+text()
				case 1:
					ps, xs = "*"+a, text()+a
				default:
					ps, xs = a+"*"+b, a+text()+b
				}
			case k < 81:
				a := lit()
				ps, xs = "*"+a+"*", text()+a+text()
			case k < 86:
				a, b := lit(), lit()
				ps, xs = a+"{"+varName()+"}"+b, a+lit()+b
			case k < 88:
				ps, xs = "{"+varName()+"}-{"+varName()+"}", lit()+"-"+lit()
			default:
				ps = "{*" + varName() + "}"
				var parts []string
				for m := r.IntN(3); m > 0; m-- {
					parts = append(parts, lit())
				}
				xs = strings.Join(parts, "/")
			}
			pat = append(pat, ps)
			path = append(path, xs)
		}
		p := strings.Join(pat, "/")
		x := strings.Join(path, "/")
		if r.IntN(20) != 0 {
			p = "/" + p
		}
		x = "/" + x
		if r.IntN(5) == 0 {
			p += "/"
		}
		if r.IntN(5) == 0 {
			x += "/"
		}
		// Mutations.
		for m := r.IntN(3); m > 0; m-- {
			switch r.IntN(9) {
			case 0: // case of one character
				rs := []rune(x)
				if len(rs) == 0 {
					// An earlier mutation trimmed "/" to nothing (third
					// review, seed 424242): no character to change. Every
					// seed that ran before draws as it did.
					break
				}
				i := r.IntN(len(rs))
				up, low := strings.ToUpper(string(rs[i])), strings.ToLower(string(rs[i]))
				if string(rs[i]) == up {
					x = string(rs[:i]) + low + string(rs[i+1:])
				} else {
					x = string(rs[:i]) + up + string(rs[i+1:])
				}
			case 1:
				x = strings.TrimSuffix(x, "/")
			case 2:
				x += "/"
			case 3:
				x += pick(literalChars)
			case 4:
				x += "/" + text()
			case 5: // an escape in place of a character
				x += pick(pathExtras)
			case 6:
				x += ";p=" + lit()
			case 7:
				if i := strings.LastIndexByte(x, '/'); i > 0 {
					x = x[:i]
				}
			case 8:
				x = "/" + lit() + x
			}
		}
		if r.IntN(10) == 0 {
			x = "/" + text() + "/" + text()
		}
		out = append(out, pathPair{op: op, pattern: p, path: x})
	}
	return out
}

// longPathPairs are patterns of every accepted and refused shape (S28)
// against the longest segment a request can carry (Tomcat's 8 KB
// request line, less the method and the rest of the line), each made
// to backtrack as much as the shape allows.
func longPathPairs() []pathPair {
	const n = 8100
	rep := func(s string, k int) string { return strings.Repeat(s, k) }
	shapes := []struct{ pattern, segment string }{
		{"/a/*x", rep("y", n)},
		{"/a/x*", "x" + rep("y", n)},
		{"/a/*.json", rep(".", n)},
		{"/a/{id:[0-9]+}", rep("1", n) + "z"},
		{"/a/{id:\\d+}x", rep("1", n)},
		{"/a/{id:[a-z0-9-]+}", rep("a", n) + "!"},
		{"/a/x{id}y", "x" + rep("y", n) + "z"},
		{"/a/?x?*", "axb" + rep("c", n)},
		{"/a/*.*", rep("a", n)},
		{"/a/{name}.{ext}", rep(".", n) + "x"},
		{"/a/{id:[😀]+}z", rep("😀", n/2)},
		// Shapes refused where the Framework has the bound.
		// Sized so that an unbounded engine still finishes (quadratic on
		// 3000 chars, exponential on a few dozen) and the bound, where
		// there is one, is passed.
		{"/a/*x*y", rep("x", 3000)},
		{"/a/{p}-{q}.txt", rep("-", 3000)},
		{"/a/{id:(a+)+b}", rep("a", 22)},
		{"/a/{id:(a|aa)+b}", rep("a", 30)},
	}
	var out []pathPair
	for _, op := range []string{"pp", "ant"} {
		for _, s := range shapes {
			out = append(out, pathPair{op: op, pattern: s.pattern, path: "/a/" + s.segment})
		}
	}
	return out
}

// readKeptPairs reads testdata/diff/paths.tsv: an operation, a pattern
// and a path per line, as Java literals.
func readKeptPairs(t *testing.T) []pathPair {
	f, err := os.Open(filepath.Join("testdata", "diff", "paths.tsv"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []pathPair
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields, err := sectest.SplitJavaLiterals(sc.Text())
		if err != nil {
			t.Fatal(err)
		}
		if len(fields) == 0 {
			continue
		}
		var v []string
		for _, f := range fields {
			s, err := sectest.ParseJavaLiteral(f)
			if err != nil {
				t.Fatal(err)
			}
			v = append(v, s)
		}
		if len(v) != 3 {
			t.Fatalf("paths.tsv: %q", sc.Text())
		}
		out = append(out, pathPair{op: v[0], pattern: v[1], path: v[2]})
	}
	return out
}
