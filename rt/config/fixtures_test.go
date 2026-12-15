// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// fixtureCase is testdata/fixtures/<case>/case.json: the inputs.
type fixtureCase struct {
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Unsupported string `json:"unsupported"` // Spring succeeds; this package must refuse, naming this
	// UnsupportedReads lists what must fail at the read, not at Load: a key to
	// Lookup, or "bind:<prefix>". Load must succeed.
	UnsupportedReads []string          `json:"unsupported_reads"`
	Args             []string          `json:"args"`
	Environ          []string          `json:"environ"`
	Defaults         map[string]string `json:"defaults"`
	Queries          []string          `json:"queries"`
	Subs             []string          `json:"subs"`
	ProfileExprs     []string          `json:"profile_exprs"`
}

// answer is what Spring said about one name.
type answer struct {
	Unsupported bool   `json:"unsupported"` // a read rt/config refuses
	Found       bool   `json:"found"`
	Value       string `json:"value"`
	Error       string `json:"error"`
}

type subAnswer struct {
	Unsupported bool              `json:"unsupported"`
	Bound       bool              `json:"bound"`
	Map         map[string]string `json:"map"`
	Error       string            `json:"error"`
}

type exprAnswer struct {
	Result bool   `json:"result"`
	Error  string `json:"error"`
}

// expected is testdata/fixtures/<case>/expected.json: what real Spring
// Boot answered. The recorder writes it; nothing here edits it.
type expected struct {
	Error         string                `json:"error"`
	RootError     string                `json:"root_error"`
	ActiveProfile []string              `json:"active_profiles"`
	Sources       []string              `json:"property_sources"`
	Properties    map[string]answer     `json:"properties"`
	SourceKeys    map[string][]string   `json:"source_keys"`
	Queries       map[string]answer     `json:"queries"`
	Subs          map[string]subAnswer  `json:"subs"`
	ProfileExprs  map[string]exprAnswer `json:"profile_exprs"`
}

func loadFixture(t *testing.T, dir string) (*fixtureCase, *expected) {
	t.Helper()
	var c fixtureCase
	var x expected
	for name, v := range map[string]any{"case.json": &c, "expected.json": &x} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return &c, &x
}

func fixtureArgs(t *testing.T, dir string, c *fixtureCase) *Args {
	t.Helper()
	a := &Args{Environ: c.Environ, Args: c.Args, Defaults: c.Defaults}
	if st, err := os.Stat(filepath.Join(dir, "work")); err == nil && st.IsDir() {
		a.Dir = filepath.Join(dir, "work")
	} else {
		a.Dir = t.TempDir()
	}
	if st, err := os.Stat(filepath.Join(dir, "classpath")); err == nil && st.IsDir() {
		a.Classpath = os.DirFS(filepath.Join(dir, "classpath"))
	} else {
		a.Classpath = fstest.MapFS{}
	}
	return a
}

// expectedFiles are a case's recordings: expected.json (Spring Boot 4.2.0, the
// reference line) and expected-<line>.json for each other Boot line the case
// was recorded on. Each is compared with the same Load.
func expectedFiles(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "expected-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	return append([]string{filepath.Join(dir, "expected.json")}, files...)
}

func TestFixtures(t *testing.T) {
	dirs, err := filepath.Glob("testdata/fixtures/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, dir := range dirs {
		dir := dir
		t.Run(filepath.Base(dir), func(t *testing.T) {
			c, x := loadFixture(t, dir)
			args := fixtureArgs(t, dir, c)
			workDir, err := filepath.Abs(args.Dir)
			if err != nil {
				t.Fatal(err)
			}
			env, err := Load(args)
			if c.Unsupported != "" && len(c.UnsupportedReads) > 0 {
				if err != nil {
					t.Fatalf("Load: %v (the refusal is at the read)", err)
				}
				for _, r := range c.UnsupportedReads {
					var rerr error
					if prefix, ok := strings.CutPrefix(r, "bind:"); ok {
						_, rerr = env.Bind(prefix)
					} else {
						_, _, rerr = env.Lookup(r)
					}
					var ue *UnsupportedError
					if !errors.As(rerr, &ue) || !strings.Contains(rerr.Error(), c.Unsupported) {
						t.Errorf("reading %s: want an UnsupportedError naming %q, got %v", r, c.Unsupported, rerr)
					}
				}
				compareEnvironment(t, env, c, x)
				return
			}
			if c.Unsupported != "" {
				if err == nil {
					t.Fatalf("Spring accepts this configuration but %s is not implemented: Load must fail naming it", c.Unsupported)
				}
				var ue *UnsupportedError
				if !errors.As(err, &ue) || !strings.Contains(err.Error(), c.Unsupported) {
					t.Fatalf("want an UnsupportedError naming %q, got %v", c.Unsupported, err)
				}
				return
			}
			for _, file := range expectedFiles(t, dir) {
				x := loadExpected(t, file, workDir)
				if x.Error != "" {
					if err == nil {
						t.Fatalf("%s: Spring stops with %s; Load succeeded", filepath.Base(file), x.Error)
					}
					checkErrorMessage(t, filepath.Base(file), x, err)
					continue
				}
				if err != nil {
					t.Fatalf("%s: Load: %v", filepath.Base(file), err)
				}
				t.Run(strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
					initial := *env.ps.mapper
					compareEnvironment(t, env, c, x)
					// Replay the same JVM observation with warm caches.
					// The previous spelling is observable, so start with
					// exactly the same mapper state as the first read.
					*env.ps.mapper = initial
					t.Run("warm", func(t *testing.T) { compareEnvironment(t, env, c, x) })
				})
			}
		})
	}
}

func loadExpected(t *testing.T, file, workDir string) *expected {
	t.Helper()
	var x expected
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	quoted := strconv.Quote(workDir)
	data = []byte(strings.ReplaceAll(string(data), "$WORK_DIR/", quoted[1:len(quoted)-1]+"/"))
	if err := json.Unmarshal(data, &x); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return &x
}

// importErrorClasses are the exceptions of Boot's config data machinery whose
// message names the location or resource, and which this package words as
// Boot does: when Spring stops with one, Load's error must carry the same
// message.
var importErrorClasses = []string{
	"org.springframework.boot.context.config.ConfigDataLocationNotFoundException",
	"org.springframework.boot.context.config.ConfigDataResourceNotFoundException",
	"org.springframework.boot.context.config.InvalidConfigDataPropertyException",
	"org.springframework.boot.context.config.InactiveConfigDataAccessException",
}

func checkErrorMessage(t *testing.T, file string, x *expected, err error) {
	t.Helper()
	for _, class := range importErrorClasses {
		if msg, ok := strings.CutPrefix(x.Error, class+": "); ok {
			// Boot appends where the property was read from; this package does
			// not track origins.
			if i := strings.Index(msg, " [origin: "); i >= 0 {
				msg = msg[:i]
			}
			if strings.Contains(err.Error(), msg) {
				continue
			}
			t.Errorf("%s: Spring stops with %s: %s\n Load's error: %v", file, class[strings.LastIndex(class, ".")+1:], msg, err)
		}
	}
	// "Unable to load config data from 'x'" wraps the reason, which is what
	// says what is wrong with the location.
	if strings.HasPrefix(x.Error, "java.lang.IllegalStateException: Unable to load config data from ") {
		if _, reason, ok := strings.Cut(x.RootError, ": "); ok && !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: Spring stops with %s\n Load's error: %v", file, x.RootError, err)
		}
	}
}

func compareEnvironment(t *testing.T, env *Environment, c *fixtureCase, x *expected) {
	t.Helper()
	if got, want := orEmpty(env.ActiveProfiles()), orEmpty(x.ActiveProfile); !equalStrings(got, want) {
		t.Errorf("ActiveProfiles = %q, Spring %q", got, want)
	}
	if got := env.Sources(); !equalStrings(got, x.Sources) {
		t.Errorf("Sources:\n got  %q\n want %q", got, x.Sources)
	}
	for name, want := range x.SourceKeys {
		if got := env.SourceKeys(name); !equalStrings(orEmpty(got), orEmpty(want)) {
			t.Errorf("SourceKeys(%q) = %q, Spring %q", name, got, want)
		}
	}
	var wantKeys []string
	for k := range x.Properties {
		wantKeys = append(wantKeys, k)
	}
	sort.Strings(wantKeys)
	if got := env.Keys(); !equalStrings(got, wantKeys) {
		t.Errorf("Keys:\n got  %q\n want %q", got, wantKeys)
	}
	// The reads happen in the recorder's order, because Boot's answers
	// for a name with several spellings depend on the name read before
	// (DefaultPropertyMapper's memory): every enumerable source in order,
	// its names sorted, then the queries, then the binds.
	type read struct {
		v     string
		ok    bool
		err   error
		valid bool
	}
	props := map[string]read{}
	for _, src := range env.Sources() {
		if src == "systemProperties" || src == "systemEnvironment" {
			continue
		}
		for _, k := range env.SourceKeys(src) {
			var r read
			if k != "spring.application.pid" {
				r.v, r.ok, r.err = env.Lookup(k)
			}
			r.valid = true
			if _, done := props[k]; !done {
				props[k] = r
			}
		}
	}
	queries := map[string]read{}
	for _, k := range c.Queries {
		var r read
		r.v, r.ok, r.err = env.Lookup(k)
		queries[k] = r
	}
	type bound struct {
		m   map[string]string
		err error
	}
	binds := map[string]bound{}
	for _, p := range c.Subs {
		m, err := env.Bind(p)
		binds[p] = bound{m, err}
	}
	for k, want := range x.Properties {
		if !want.Unsupported {
			r := props[k]
			checkRead(t, k, r.v, r.ok, r.err, want)
		}
	}
	for k, want := range x.Queries {
		if !want.Unsupported {
			r := queries[k]
			checkRead(t, k, r.v, r.ok, r.err, want)
		}
	}
	for prefix, want := range x.Subs {
		if want.Unsupported {
			continue
		}
		got, err := binds[prefix].m, binds[prefix].err
		switch {
		case want.Error != "":
			if err == nil {
				t.Errorf("Bind(%q) = %v, Spring failed: %s", prefix, got, want.Error)
			}
		case err != nil:
			t.Errorf("Bind(%q): %v, Spring bound %v", prefix, err, want.Map)
		case !equalMaps(got, want.Map):
			t.Errorf("Bind(%q) = %v, Spring %v", prefix, got, want.Map)
		}
	}
	if _, ok := x.Properties["spring.application.pid"]; ok {
		if v, _, _ := env.Lookup("spring.application.pid"); v != strconv.Itoa(os.Getpid()) {
			t.Errorf("spring.application.pid = %q", v)
		}
	}
	for expr, want := range x.ProfileExprs {
		got, err := env.Accepts(expr)
		switch {
		case want.Error != "":
			if err == nil {
				t.Errorf("Accepts(%q) = %v, Spring failed: %s", expr, got, want.Error)
			}
		case err != nil:
			t.Errorf("Accepts(%q): %v, Spring said %v", expr, err, want.Result)
		case got != want.Result:
			t.Errorf("Accepts(%q) = %v, Spring %v", expr, got, want.Result)
		}
	}
}

func checkRead(t *testing.T, key, got string, ok bool, err error, want answer) {
	t.Helper()
	switch {
	case want.Error != "":
		if err == nil {
			t.Errorf("Lookup(%q) = %q, %v; Spring failed: %s", key, got, ok, want.Error)
		}
	case err != nil:
		t.Errorf("Lookup(%q): %v; Spring found %v %q", key, err, want.Found, want.Value)
	case key == "spring.application.pid":
	case ok != want.Found:
		t.Errorf("Lookup(%q) found = %v, Spring %v (%q)", key, ok, want.Found, want.Value)
	case ok && got != want.Value:
		t.Errorf("Lookup(%q) = %q, Spring %q", key, got, want.Value)
	}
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

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

var _ fs.FS = fstest.MapFS{}
