// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command runner replays the round-2 fixtures through config.Load and
// compares the result with each Boot recording. Run it from a module that
// replaces github.com/marcelocantos/jago with the frozen tree, with
// GOWORK=off. See commands.md.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/rt/config"
)

func main() {
	fixtures := "docs/reviews/rt-config-import-r2/fixtures"
	outPath := "docs/reviews/rt-config-import-r2/results.json"
	if len(os.Args) > 1 {
		fixtures = os.Args[1]
	}
	if len(os.Args) > 2 {
		outPath = os.Args[2]
	}
	entries, err := os.ReadDir(fixtures)
	if err != nil {
		fatal(err)
	}
	var rows []row
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		rows = append(rows, replay(filepath.Join(fixtures, e.Name())))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	b, err := json.MarshalIndent(rows, "", " ")
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(outPath, append(b, '\n'), 0o644); err != nil {
		fatal(err)
	}
	counts := map[string]int{}
	for _, r := range rows {
		for _, line := range r.Lines {
			counts[line.Line+" "+line.Outcome]++
			if line.Outcome != "MATCH" {
				fmt.Printf("%s %s %s\n", line.Outcome, r.ID, line.Line)
			}
		}
	}
	fmt.Println("---")
	for _, k := range sortedKeys(counts) {
		fmt.Printf("%s %d\n", k, counts[k])
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

type row struct {
	ID    string `json:"id"`
	Lines []line `json:"lines"`
	Panic string `json:"panic,omitempty"`
}

type line struct {
	Line    string   `json:"line"`
	Outcome string   `json:"outcome"`
	Feature string   `json:"feature,omitempty"`
	Spring  string   `json:"spring,omitempty"`
	Go      string   `json:"go,omitempty"`
	Diffs   []string `json:"diffs,omitempty"`
}

func replay(dir string) (r row) {
	r.ID = filepath.Base(dir)
	defer func() {
		if v := recover(); v != nil {
			r.Panic = fmt.Sprint(v)
			if len(r.Lines) == 0 {
				r.Lines = []line{{Line: "load", Outcome: "CRASH", Go: r.Panic}}
			}
		}
	}()
	var c caseFile
	if err := readJSON(filepath.Join(dir, "case.json"), &c); err != nil {
		r.Lines = []line{{Line: "load", Outcome: "CRASH", Go: err.Error()}}
		return r
	}
	cp, err := classpathOf(dir, c.ClasspathJar)
	if err != nil {
		r.Lines = []line{{Line: "load", Outcome: "CRASH", Go: err.Error()}}
		return r
	}
	work := filepath.Join(dir, "work")
	if st, err := os.Stat(work); err != nil || !st.IsDir() {
		work = os.TempDir()
	}
	env, loadErr := config.Load(&config.Args{
		Dir: work, Classpath: cp, Environ: c.Environ, Args: c.Args, Defaults: c.Defaults,
	})
	var goErr string
	var refused string
	if loadErr != nil {
		goErr = loadErr.Error()
		var ue *config.UnsupportedError
		if errors.As(loadErr, &ue) {
			refused = ue.Feature
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "expected*.json"))
	sort.Strings(files)
	if len(files) == 0 {
		r.Lines = []line{{Line: "none", Outcome: "CRASH", Go: "no recording"}}
		return r
	}
	for _, f := range files {
		var x expected
		if err := readJSON(f, &x); err != nil {
			r.Lines = append(r.Lines, line{Line: filepath.Base(f), Outcome: "CRASH", Go: err.Error()})
			continue
		}
		label := "4.2.0"
		if strings.HasPrefix(filepath.Base(f), "expected-") {
			label = strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "expected-"), ".json")
		}
		r.Lines = append(r.Lines, compare(label, &c, env, loadErr, goErr, refused, &x))
	}
	return r
}

func compare(label string, c *caseFile, env *config.Environment, loadErr error, goErr, refused string, x *expected) line {
	ln := line{Line: label, Go: goErr, Feature: refused}
	if x.Error != "" {
		ln.Spring = x.Error
		if x.RootError != "" {
			ln.Spring = x.Error + " || " + x.RootError
		}
		if loadErr == nil {
			ln.Outcome = "MISMATCH"
			ln.Go = "Load succeeded"
			return ln
		}
		if refused != "" {
			ln.Outcome = "REFUSED BY NAME"
			return ln
		}
		if failureMatch(x, goErr) {
			ln.Outcome = "MATCH"
			return ln
		}
		ln.Outcome = "MISMATCH"
		return ln
	}
	if loadErr != nil {
		if refused != "" {
			ln.Outcome = "REFUSED BY NAME"
			ln.Spring = "Load succeeded"
			return ln
		}
		ln.Outcome = "MISMATCH"
		ln.Spring = "Load succeeded"
		return ln
	}
	ln.Diffs = diffs(c, env, x)
	if len(ln.Diffs) == 0 {
		ln.Outcome = "MATCH"
		return ln
	}
	ln.Outcome = "MISMATCH"
	return ln
}

var importClasses = []string{
	"org.springframework.boot.context.config.ConfigDataLocationNotFoundException",
	"org.springframework.boot.context.config.ConfigDataResourceNotFoundException",
	"org.springframework.boot.context.config.InvalidConfigDataPropertyException",
	"org.springframework.boot.context.config.InactiveConfigDataAccessException",
}

func failureMatch(x *expected, goErr string) bool {
	for _, class := range importClasses {
		msg, ok := strings.CutPrefix(x.Error, class+": ")
		if !ok {
			continue
		}
		if i := strings.Index(msg, " [origin: "); i >= 0 {
			msg = msg[:i]
		}
		return msg != "" && strings.Contains(goErr, msg)
	}
	if strings.HasPrefix(x.Error, "java.lang.IllegalStateException: Unable to load config data from ") {
		if _, reason, ok := strings.Cut(x.RootError, ": "); ok && reason != "" {
			return strings.Contains(goErr, reason)
		}
	}
	msg := x.Error
	if i := strings.Index(msg, " [origin: "); i >= 0 {
		msg = msg[:i]
	}
	if _, rest, ok := strings.Cut(msg, ": "); ok && rest != "" && strings.Contains(goErr, rest) {
		return true
	}
	if _, rest, ok := strings.Cut(x.RootError, ": "); ok && rest != "" && strings.Contains(goErr, rest) {
		return true
	}
	return false
}

func diffs(c *caseFile, env *config.Environment, x *expected) []string {
	var d []string
	if got, want := orEmpty(env.ActiveProfiles()), orEmpty(x.ActiveProfiles); !equalStrings(got, want) {
		d = append(d, fmt.Sprintf("active profiles: go %q spring %q", got, want))
	}
	if got, want := orEmpty(env.DefaultProfiles()), orEmpty(x.DefaultProfiles); !equalStrings(got, want) {
		d = append(d, fmt.Sprintf("default profiles: go %q spring %q", got, want))
	}
	if got := env.Sources(); !equalStrings(got, x.Sources) {
		d = append(d, fmt.Sprintf("sources:\n  go     %q\n  spring %q", got, x.Sources))
	}
	for name, want := range x.SourceKeys {
		if got := env.SourceKeys(name); !equalStrings(orEmpty(got), orEmpty(want)) {
			d = append(d, fmt.Sprintf("source %q keys:\n  go     %q\n  spring %q", name, got, want))
		}
	}
	var wantKeys []string
	for k := range x.Properties {
		wantKeys = append(wantKeys, k)
	}
	sort.Strings(wantKeys)
	if got := env.Keys(); !equalStrings(got, wantKeys) {
		d = append(d, fmt.Sprintf("keys:\n  go     %q\n  spring %q", got, wantKeys))
	}
	props := map[string]read{}
	for _, src := range env.Sources() {
		if src == "systemProperties" || src == "systemEnvironment" {
			continue
		}
		for _, k := range env.SourceKeys(src) {
			if _, done := props[k]; done {
				continue
			}
			var r read
			if k != "spring.application.pid" {
				r.v, r.ok, r.err = env.Lookup(k)
			}
			r.valid = true
			props[k] = r
		}
	}
	for k, want := range x.Properties {
		if k == "spring.application.pid" || want.Unsupported {
			continue
		}
		d = append(d, check(k, props[k], want)...)
	}
	for _, k := range c.Queries {
		v, ok, err := env.Lookup(k)
		want := x.Queries[k]
		if want.Unsupported {
			continue
		}
		d = append(d, check("query "+k, read{v: v, ok: ok, err: err, valid: true}, want)...)
	}
	for expr, want := range x.ProfileExprs {
		got, err := env.Accepts(expr)
		switch {
		case want.Error != "" && err == nil:
			d = append(d, fmt.Sprintf("accepts %q: go %v spring error %s", expr, got, want.Error))
		case err != nil && want.Error == "":
			d = append(d, fmt.Sprintf("accepts %q: go error %v spring %v", expr, err, want.Result))
		case err == nil && want.Error == "" && got != want.Result:
			d = append(d, fmt.Sprintf("accepts %q: go %v spring %v", expr, got, want.Result))
		}
	}
	sort.Strings(d)
	return d
}

type read struct {
	v     string
	ok    bool
	err   error
	valid bool
}

func check(key string, r read, want answer) []string {
	switch {
	case want.Error != "":
		if r.err == nil {
			return []string{fmt.Sprintf("%s: go %q found=%v spring error %s", key, r.v, r.ok, want.Error)}
		}
	case r.err != nil:
		return []string{fmt.Sprintf("%s: go error %v spring found=%v %q", key, r.err, want.Found, want.Value)}
	case !r.valid:
		return []string{fmt.Sprintf("%s: go has no value spring found=%v %q", key, want.Found, want.Value)}
	case r.ok != want.Found:
		return []string{fmt.Sprintf("%s: go found=%v %q spring found=%v %q", key, r.ok, r.v, want.Found, want.Value)}
	case r.ok && r.v != want.Value:
		return []string{fmt.Sprintf("%s: go %q spring %q", key, r.v, want.Value)}
	}
	return nil
}

func classpathOf(dir string, jar bool) (fs.FS, error) {
	cp := filepath.Join(dir, "classpath")
	st, err := os.Stat(cp)
	if err != nil || !st.IsDir() {
		return fstest.MapFS{}, nil
	}
	if !jar {
		return os.DirFS(cp), nil
	}
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	err = filepath.Walk(cp, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(cp, p)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if info.IsDir() {
			_, err := zw.Create(rel + "/")
			return err
		}
		w, err := zw.Create(rel)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(w, f)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		return nil, err
	}
	return zr, nil
}

type caseFile struct {
	Args         []string          `json:"args"`
	Environ      []string          `json:"environ"`
	Defaults     map[string]string `json:"defaults"`
	Queries      []string          `json:"queries"`
	ProfileExprs []string          `json:"profile_exprs"`
	ClasspathJar bool              `json:"classpath_jar"`
}

type answer struct {
	Unsupported bool   `json:"unsupported"`
	Found       bool   `json:"found"`
	Value       string `json:"value"`
	Error       string `json:"error"`
}

type exprAnswer struct {
	Result bool   `json:"result"`
	Error  string `json:"error"`
}

type expected struct {
	Error           string                `json:"error"`
	RootError       string                `json:"root_error"`
	ActiveProfiles  []string              `json:"active_profiles"`
	DefaultProfiles []string              `json:"default_profiles"`
	Sources         []string              `json:"property_sources"`
	Properties      map[string]answer     `json:"properties"`
	SourceKeys      map[string][]string   `json:"source_keys"`
	Queries         map[string]answer     `json:"queries"`
	ProfileExprs    map[string]exprAnswer `json:"profile_exprs"`
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
