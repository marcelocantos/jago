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
	Found bool   `json:"found"`
	Value string `json:"value"`
	Error string `json:"error"`
}

type subAnswer struct {
	Bound bool              `json:"bound"`
	Map   map[string]string `json:"map"`
	Error string            `json:"error"`
}

type exprAnswer struct {
	Result bool   `json:"result"`
	Error  string `json:"error"`
}

// expected is testdata/fixtures/<case>/expected.json: what real Spring
// Boot answered. The recorder writes it; nothing here edits it.
type expected struct {
	Error         string                `json:"error"`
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

func TestFixtures(t *testing.T) {
	dirs, err := filepath.Glob("testdata/fixtures/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, dir := range dirs {
		dir := dir
		t.Run(filepath.Base(dir), func(t *testing.T) {
			c, x := loadFixture(t, dir)
			env, err := Load(fixtureArgs(t, dir, c))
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
			if x.Error != "" {
				if err == nil {
					t.Fatalf("Spring stops with %s; Load succeeded", x.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			compareEnvironment(t, env, c, x)
		})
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
	for k, want := range x.Properties {
		checkAnswer(t, env, k, want)
	}
	for k, want := range x.Queries {
		checkAnswer(t, env, k, want)
	}
	for prefix, want := range x.Subs {
		got, err := env.Bind(prefix)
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

func checkAnswer(t *testing.T, env *Environment, key string, want answer) {
	t.Helper()
	got, ok, err := env.Lookup(key)
	switch {
	case want.Error != "":
		if err == nil {
			t.Errorf("Lookup(%q) = %q, %v; Spring failed: %s", key, got, ok, want.Error)
		}
	case err != nil:
		t.Errorf("Lookup(%q): %v; Spring found %v %q", key, err, want.Found, want.Value)
	case ok != want.Found:
		t.Errorf("Lookup(%q) found = %v, Spring %v (%q)", key, ok, want.Found, want.Value)
	case ok && key == "spring.application.pid":
		if want.Value != "<pid>" || got != strconv.Itoa(os.Getpid()) {
			t.Errorf("spring.application.pid = %q", got)
		}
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
