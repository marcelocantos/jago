// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command mutate seeds one fault at a time into rt/form (and what it
// relies on) and requires the named test to fail for each. Every named
// test must first pass on the tree as it is. A fault is caught only by
// that test's own failure: a timeout, a build that fails, another test's
// failure or a test that did not run is an error. It builds through go
// test -overlay, so the tree is never edited. Run it from the module
// root:
//
//	make form-mutate
//
// A mutation whose text no longer occurs exactly once is an error: the
// list follows the source.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/internal/child"
)

type mutation struct {
	name, file, old, new string
	// test is the test, or subtest, that must fail; "" is the replay of
	// the JVM's recording. pkg is its package, rt/form where empty.
	test, pkg string
}

func (m mutation) target() target {
	t := target{m.pkg, m.test}
	if t.pkg == "" {
		t.pkg = "./rt/form"
	}
	if t.test == "" {
		t.test = replay
	}
	return t
}

// target is one test of one package.
type target struct{ pkg, test string }

const replay = "TestPetClinicFormsMatchTheJVM/null_String_as_nil"

const (
	formGo  = "rt/form/form.go"
	result  = "rt/form/result.go"
	valid   = "rt/form/validate.go"
	javaRE  = "rt/web/javaregexp.go"
	timefmt = "rt/json/timefmt.go"
)

var mutations = []mutation{
	// Against the recording.
	{name: "NotBlank as trim() (Hibernate 8, rt/web)", file: valid, old: `return !ok || !hasText(s)`,
		new: `return !ok || strings.TrimFunc(s, func(r rune) bool { return r <= ' ' }) == ""`},
	{name: "headers not bound", file: formGo, old: "for i, h := range in.Headers {", new: "for i, h := range in.Headers[:0] {"},
	{name: "header names matched ignoring case", file: formGo, old: "name = string(unicode.ToLower(r)) + name[n:]",
		new: "name = string(unicode.ToLower(r)) + strings.ToLower(name[n:])"},
	{name: "header beats parameter", file: formGo, old: "if out.has(name) {\n\t\t\tcontinue", new: "if false {\n\t\t\tcontinue"},
	{name: "parameters bound in reverse order", file: formGo, old: "slices.Sort(names)",
		new: "slices.Sort(names)\n\tslices.Reverse(names)"},
	{name: "field marker ignored", file: formGo, old: `return strings.CutPrefix(n, "_") }`, new: `return n, false }`},
	{name: "default marker overrides the field", file: formGo, old: "p != nil && p.Set != nil && !out.has(field) {",
		new: "p != nil && p.Set != nil {"},
	{name: "array suffix ignored", file: formGo, old: `return strings.CutSuffix(n, "[]") }`, new: `return n, false }`},
	{name: "repeated String takes the first", file: formGo, old: "if p.Convert.text && len(v.values) > 1 {", new: "if false {"},
	{name: "repeated date takes all", file: formGo, old: "if p.Convert.text && len(v.values) > 1 {", new: "if len(v.values) > 1 {"},
	{name: "long rejected value not cut", file: formGo, old: "if len(u) <= 100 {", new: "if len(u) <= 100000 {"},
	{name: "allowed fields not enforced", file: formGo, old: "if !b.allows(path) {", new: "if false {"},
	{name: "blank is a conversion failure", file: formGo, old: "case null:\n\t\t\t\treturn nil, true",
		new: "case null:\n\t\t\t\treturn nil, false"},
	{name: "@Valid ignored: always validate", file: formGo, old: "if b.Valid {", new: "if true {"},
	{name: "codes: field before object", file: result, old: `out := []string{code + "." + r.Name + "." + field, code + "." + field}`,
		new: `out := []string{code + "." + field, code + "." + r.Name + "." + field}`},
	{name: "input shows the current value", file: result, old: "if e := r.first(field); e == nil {",
		new: "if e := r.first(field); e == nil || true {"},
	{name: "select compares the rejected text", file: result, old: "return r.print(p, r.env.get(p.Get, r.target))\n}",
		new: "_ = p\n\treturn r.FieldValue(field)\n}"},
	{name: "handler rejection drops the value", file: result, old: "Rejected: r.env.get(p.Get, r.target), Code: code",
		new: "Rejected: nil, Code: code"},
	{name: "default message beats the bundle", file: result, old: "for _, code := range e.Codes {\n",
		new: "for _, code := range e.Codes[:0] {\n"},
	{name: "validator messages always English", file: valid, old: "text, locale, lookup, 0)", new: `text, "en", lookup, 0)`},
	{name: "attributes not substituted", file: valid, old: "v, ok := c.Attrs[name]", new: `v, ok := c.Attrs[name+"?"]`},
	{name: "header bytes read as UTF-8", file: formGo, old: "v.values = append(v.values, latin1(o.Value))",
		new: "v.values = append(v.values, o.Value)"},
	{name: "invalid UTF-8 parameter bound", file: formGo, old: "if !utf8.ValidString(name) || ", new: "if false && "},
	{name: "suppressed fields not recorded", file: formGo, old: "r.suppressed = append(r.suppressed, path)", new: "_ = r"},
	{name: "hidden id shows nothing", file: result, old: "return fmt.Sprint(v)", new: `return ""`},

	// Against the refusals and the JVM's tables.
	{name: "allowed fields ignore case", file: formGo, test: "TestNamesSpringMatchesRefused",
		old: "return len(b.Allowed) == 0 || slices.Contains(b.Allowed, name)",
		new: "return len(b.Allowed) == 0 || slices.ContainsFunc(b.Allowed, func(a string) bool { return strings.EqualFold(a, name) })"},
	{name: "@Pattern's dot takes line terminators", file: javaRE, test: "TestPatternsAsHibernate",
		old: "b.WriteString(javaDot)", new: `b.WriteString("(?s:.)")`},
	{name: `@Pattern's \s as Go reads it`, file: javaRE, test: "TestPatternsAsHibernate",
		old: "b.WriteString(`[` + javaSpace + `]`)", new: "b.WriteString(`\\s`)"},
	{name: "an unproven @Pattern evaluated", file: valid, test: "TestUnprovenPatternsRefused",
		old: "&& !c.ExactPattern() {", new: "&& false {"},
	{name: "markers not stripped before the nested check", file: formGo, test: "TestNestedPathsRefused",
		old: `bare := strings.TrimSuffix(strings.TrimLeft(core, "!_"), "[]")`, new: "bare := core"},
	{name: "an allowed-fields list skips the nested check", file: formGo, test: "TestNestedPathsRefused",
		old: "if path := canonicalName(core); b.allows(path) {", new: "if path := canonicalName(core); len(b.Allowed) == 0 {"},
	{name: "first-letter case variants dropped", file: formGo, test: "TestNamesSpringMatchesRefused",
		old: "p != nil && p.Set != nil {\n\t\t\treturn", new: "p != nil && false {\n\t\t\treturn"},
	{name: "a year cut at 18 digits", file: timefmt, test: "TestLongSignedYear",
		old: "total = total*10 + uint64(ch-'0')",
		new: "if pos-position > 18 {\n\t\t\t\tpos--\n\t\t\t\tbreak\n\t\t\t}\n\t\t\ttotal = total*10 + uint64(ch-'0')"},
	{name: "a padded count written as spelled", file: javaRE, test: "TestPatternsAsHibernate",
		old: "b.WriteString(count)", new: "_ = count\n\t\t\t\tb.WriteString(string(s[i : end+1]))"},
	{name: "the allowed-fields list compared as spelled", file: formGo, test: "TestQuotedAllowedFields",
		old: "allowed[i] = canonicalName(a)", new: "allowed[i] = a"},
	{name: "a path left by one marker dropped", file: formGo, test: "TestQuotedAllowedFields",
		old: "if isPath(field) && b.allows(field) {", new: "if false {"},
	{name: "a parsed field that makes no time not range-checked", file: timefmt, pkg: "./rt/json", test: "TestResolveAsJDK",
		old: "if err := check(field, p.val[field]); err != nil {", new: "if err := (*DateTimeError)(nil); err != nil {"},
	{name: "a parsed weekday not compared", file: timefmt, pkg: "./rt/json", test: "TestResolveAsJDK",
		old: "conflict(fDayOfWeek, floorMod(r.Date.EpochDay()+3, 7)+1,", new: "conflict(fDayOfWeek, p.val[fDayOfWeek],"},
}

// parallel runs f over 0..n-1, a few at a time: each run is a build and
// a short test, and they share only the build cache.
func parallel(n int, f func(int)) {
	slots := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			f(i)
		}()
	}
	wg.Wait()
}

// baseline runs every test the mutations name on the tree as it is, and
// returns what stops any of them from being evidence.
func baseline() []string {
	var targets []target
	for _, m := range mutations {
		if t := m.target(); !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	problems := make([]string, len(targets))
	parallel(len(targets), func(i int) {
		t := targets[i]
		if got, err := goTest("", t.pkg, t.test); err != nil {
			problems[i] = fmt.Sprintf("%s %s: %v", t.pkg, t.test, err)
		} else if got != passed {
			problems[i] = fmt.Sprintf("%s %s fails with no fault seeded", t.pkg, t.test)
		}
	})
	return slices.DeleteFunc(problems, func(p string) bool { return p == "" })
}

func main() {
	if problems := baseline(); len(problems) > 0 {
		for _, p := range problems {
			fmt.Println("BASELINE", p)
		}
		fmt.Println("no fault seeded: the unmutated tests must pass first")
		os.Exit(1)
	}
	work, err := os.MkdirTemp("", "jago-formmutate-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(work)
	out := make([]string, len(mutations))
	missed := make([]bool, len(mutations))
	parallel(len(mutations), func(i int) {
		m := mutations[i]
		verdict, err := run(filepath.Join(work, fmt.Sprint(i)), m)
		if err != nil {
			verdict = "ERROR " + err.Error()
		}
		missed[i] = verdict != "caught"
		out[i] = fmt.Sprintf("%-7s %s", verdict, m.name)
	})
	n := 0
	for i, line := range out {
		fmt.Println(line)
		if !missed[i] {
			n++
		}
	}
	fmt.Printf("%d of %d seeded faults caught\n", n, len(mutations))
	if n != len(mutations) {
		os.RemoveAll(work)
		os.Exit(1)
	}
}

// What a named test did.
const (
	passed = "passed"
	failed = "failed"
)

// goTest runs one test of pkg, in dir, and reports what it did. Anything
// short of its own pass or fail is an error: a timeout, a build or setup
// that failed, a killed process, a failure elsewhere, or no such run.
func goTest(dir, pkg, test string, flags ...string) (string, error) {
	// -run takes one anchored pattern for each level of subtest.
	parts := strings.Split(test, "/")
	for i, p := range parts {
		parts[i] = "^" + regexp.QuoteMeta(p) + "$"
	}
	args := append([]string{"test", "-json", "-vet=off", "-count=1", "-run", strings.Join(parts, "/")}, flags...)
	cmd := child.Command("go", append(args, pkg)...)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	var exit *exec.ExitError
	if runErr != nil && (!errors.As(runErr, &exit) || !exit.Exited()) {
		return "", fmt.Errorf("go test did not finish: %w", runErr)
	}
	var text strings.Builder
	verdict := ""
	for line := range strings.Lines(string(out)) {
		var e struct{ Action, Test, Output string }
		if json.Unmarshal([]byte(line), &e) != nil {
			text.WriteString(line) // not an event: the go command's own
			continue
		}
		text.WriteString(e.Output)
		if e.Test == test {
			switch e.Action {
			case "pass":
				verdict = passed
			case "fail":
				verdict = failed
			}
		}
	}
	switch log := text.String(); {
	case strings.Contains(log, "panic: test timed out"):
		return "", fmt.Errorf("timed out:\n%s", log)
	case strings.Contains(log, "[build failed]") || strings.Contains(log, "[setup failed]"):
		return "", fmt.Errorf("does not build:\n%s", log)
	case verdict == failed && runErr != nil, verdict == passed && runErr == nil:
		return verdict, nil
	default:
		return "", fmt.Errorf("%s neither passed nor failed:\n%s", test, log)
	}
}

func run(dir string, m mutation) (string, error) {
	path, err := filepath.Abs(m.file)
	if err != nil {
		return "", err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if n := strings.Count(string(src), m.old); n != 1 {
		return "", fmt.Errorf("%q occurs %d times in %s", m.old, n, m.file)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	mutant, overlay := filepath.Join(dir, filepath.Base(path)), filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(mutant, []byte(strings.Replace(string(src), m.old, m.new, 1)), 0o644); err != nil {
		return "", err
	}
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{path: mutant}})
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(overlay, data, 0o644); err != nil {
		return "", err
	}
	t := m.target()
	got, err := goTest("", t.pkg, t.test, "-overlay", overlay)
	switch {
	case err != nil:
		return "", err
	case got == passed:
		return "MISSED", nil
	}
	return "caught", nil
}
