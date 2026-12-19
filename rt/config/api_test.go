// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"testing"
	"testing/fstest"
)

// These tests cover the API's own decisions (panics, typed errors); what
// Boot answers is held by the fixtures in fixtures_test.go.

func loadMap(t *testing.T, files map[string]string, args *Args) *Environment {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	if args == nil {
		args = &Args{}
	}
	args.Classpath = fsys
	args.Dir = t.TempDir()
	env, err := Load(args)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestGetPanicsOnUnresolvablePlaceholder(t *testing.T) {
	env := loadMap(t, map[string]string{"application.properties": "bad=${nope}\ngood=1\n"}, nil)
	if v, ok := env.Get("good"); !ok || v != "1" {
		t.Fatalf("Get(good) = %q, %v", v, ok)
	}
	if _, _, err := env.Lookup("bad"); err == nil {
		t.Fatal("Lookup(bad) returned no error")
	} else {
		var pe *PlaceholderError
		if !errors.As(err, &pe) {
			t.Fatalf("error %T, want *PlaceholderError", err)
		}
	}
	defer func() {
		if _, ok := recover().(*PlaceholderError); !ok {
			t.Fatal("Get(bad) did not panic with a *PlaceholderError")
		}
	}()
	env.Get("bad")
}

func TestSubAndAcceptsProfilesPanic(t *testing.T) {
	env := loadMap(t, map[string]string{"application.properties": "leaf=1\napp.a=2\n"}, nil)
	if got := env.Sub("app"); len(got) != 1 || got["a"] != "2" {
		t.Fatalf("Sub(app) = %v", got)
	}
	if got := env.Sub("nothing"); len(got) != 0 {
		t.Fatalf("Sub(nothing) = %v", got)
	}
	for name, fn := range map[string]func(){
		"Sub on a leaf":              func() { env.Sub("leaf") },
		"Sub with an invalid prefix": func() { env.Sub("App") },
		"a malformed expression":     func() { env.AcceptsProfiles("a & b | c") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()
			fn()
		}()
	}
	if !env.AcceptsProfiles("default") || env.AcceptsProfiles("!default") {
		t.Error("with no active profile, 'default' must be accepted")
	}
}

func TestUnsupportedFeaturesNameThemselves(t *testing.T) {
	for feature, args := range map[string]*Args{
		"spring.config.import": {Args: []string{"--spring.config.import=optional:vault://secret/app"}},
		"${random.*}":          {Defaults: map[string]string{"v": "${random.int}"}},
	} {
		_, err := Load(args)
		var ue *UnsupportedError
		if !errors.As(err, &ue) || ue.Feature != feature {
			t.Errorf("Load(%v) = %v, want an UnsupportedError for %s", feature, err, feature)
		}
	}
	env := loadMap(t, nil, nil)
	if _, _, err := env.Lookup("random.int"); err == nil {
		t.Error("Lookup(random.int) must fail: ${random.*} is not implemented")
	}
}

func TestNilArgsAndEmptyEnvironment(t *testing.T) {
	env, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"configurationProperties", "systemProperties", "systemEnvironment", "random", "applicationInfo"}
	if got := env.Sources(); !equalStrings(got, want) {
		t.Errorf("Sources = %q, want %q", got, want)
	}
	if got := env.Keys(); len(got) != 1 || got[0] != "spring.application.pid" {
		t.Errorf("Keys = %q", got)
	}
}

// Boot binds the JVM's system properties under the empty prefix too, and
// a Go binary has none: Bind("") refuses, Bind of a prefix of the
// configuration's own names does not.
func TestBindEmptyPrefixRefusesTheJVMProperties(t *testing.T) {
	env := loadMap(t, map[string]string{"application.properties": "app.k=v\nplain=1\n"}, nil)
	var ue *UnsupportedError
	if _, err := env.Bind(""); !errors.As(err, &ue) || ue.Feature != "JVM system properties" {
		t.Errorf("Bind(\"\") error = %v, want an UnsupportedError naming JVM system properties", err)
	}
	got, err := env.Bind("app")
	if err != nil || got["k"] != "v" {
		t.Errorf("Bind(app) = %v, %v", got, err)
	}
}

func TestRandomNamesAreRefusedAtTheRead(t *testing.T) {
	env := loadMap(t, map[string]string{"application.properties": "random.thing=ordinary\n"}, nil)
	for _, k := range []string{"random.int", "random.uuid", "random.int(10)", "random.thing", "random."} {
		var ue *UnsupportedError
		if _, _, err := env.Lookup(k); !errors.As(err, &ue) {
			t.Errorf("Lookup(%q) error = %v, want an UnsupportedError", k, err)
		}
	}
	if _, ok := env.Get("RANDOM.int"); ok {
		t.Error("RANDOM.int is not the random source")
	}
}

// spring.application.version comes from the jar's manifest (sourced from
// ApplicationInfoPropertySource; the recorder's application has none).
func TestApplicationVersion(t *testing.T) {
	env, err := Load(&Args{Dir: t.TempDir(), ApplicationVersion: "4.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := env.Get("spring.application.version"); !ok || v != "4.0.0" {
		t.Errorf("spring.application.version = %q, %v", v, ok)
	}
	if keys := env.SourceKeys("applicationInfo"); len(keys) != 2 {
		t.Errorf("applicationInfo keys = %q", keys)
	}
}

// A -D system property sits above the environment and the files and
// below the command line, and replaces a JDK property of its name.
func TestSystemPropertiesPrecedence(t *testing.T) {
	files := map[string]string{"application.properties": "a=file\nb=file\nc=file\n"}
	env := loadMap(t, files, &Args{
		Environ:          []string{"A=env", "B=env"},
		Args:             []string{"--a=arg"},
		SystemProperties: map[string]string{"a": "sys", "b": "sys", "user.dir": "/given"},
	})
	for key, want := range map[string]string{"a": "arg", "b": "sys", "c": "file", "user.dir": "/given"} {
		if v, _, err := env.Lookup(key); err != nil || v != want {
			t.Errorf("%s = %q, %v; want %q", key, v, err, want)
		}
	}
}

// BindList takes the whole list from the first source that has any of it.
func TestBindListFirstSource(t *testing.T) {
	files := map[string]string{"application.yml": "p:\n  - a\n  - b\n"}
	env := loadMap(t, files, &Args{Environ: []string{"P_0_=x"}})
	if list, ok, err := env.BindList("p"); err != nil || !ok || len(list) != 1 || list[0] != "x" {
		t.Fatalf("BindList(p) = %v, %v, %v; want [x]", list, ok, err)
	}
	if list, ok, err := env.BindList("q"); err != nil || ok || list != nil {
		t.Fatalf("BindList(q) = %v, %v, %v; want unset", list, ok, err)
	}
}

// ResolvePlaceholders resolves nested defaults as a request mapping's
// ${server.error.path:${error.path:/error}} is resolved.
func TestResolvePlaceholders(t *testing.T) {
	const mapping = "/${server.error.path:${error.path:/error}}"
	for _, tc := range []struct {
		files map[string]string
		want  string
	}{
		{nil, "//error"},
		{map[string]string{"application.properties": "error.path=/legacy\n"}, "//legacy"},
		{map[string]string{"application.properties": "error.path=/legacy\nserver.error.path=/oops\n"}, "//oops"},
	} {
		env := loadMap(t, tc.files, nil)
		if got, err := env.ResolvePlaceholders(mapping); err != nil || got != tc.want {
			t.Errorf("%v: %q, %v; want %q", tc.files, got, err, tc.want)
		}
	}
	if _, err := loadMap(t, nil, nil).ResolvePlaceholders("${nope}"); err == nil {
		t.Error("an unresolvable placeholder resolved")
	}
}
