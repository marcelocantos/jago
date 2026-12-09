// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"math/rand"
	"strings"
	"testing"
	"testing/fstest"
)

// Whatever a config file holds, Load answers or fails; it never panics.
// The reviewer found a panic on the YAML scalar "_"; this looks for the
// next one with generated scalars, property lines, JSON, arguments and
// environment names built from the characters that carry meaning in them.
func TestInputsNeverPanic(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	alphabets := []string{
		"0123456789_.+-:xbeEiInNfFaAOo~ ",
		"${}:\\a.b[]0-_ ,;",
		"!#=:\\\t\n ab[]u0",
		"{}[],:\"\\/ualse0-.eE1 ",
		"=-,;*/:.optionalfile configtree classpath",
	}
	gen := func(a string, max int) string {
		n := rnd.Intn(max)
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(a[rnd.Intn(len(a))])
		}
		return b.String()
	}
	run := func(what, input string, args *Args, files map[string]string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s %q panicked: %v", what, input, r)
			}
		}()
		fsys := fstest.MapFS{}
		for n, c := range files {
			fsys[n] = &fstest.MapFile{Data: []byte(c)}
		}
		args.Classpath = fsys
		args.Dir = t.TempDir()
		env, err := Load(args)
		if err != nil {
			return
		}
		for _, k := range env.Keys() {
			env.Lookup(k)
			env.Bind(k)
		}
		env.Lookup(input)
		env.Bind(input)
		env.Accepts(input)
	}
	for i := 0; i < 1500; i++ {
		a := alphabets[rnd.Intn(len(alphabets))]
		s := gen(a, 14)
		run("yaml scalar", s, &Args{}, map[string]string{"application.yml": "v: " + s + "\nk: " + s + "\n"})
		run("yaml key", s, &Args{}, map[string]string{"application.yml": s + ": 1\n"})
		run("properties line", s, &Args{}, map[string]string{"application.properties": s + "\n" + s + "=" + s + "\n"})
		run("json", s, &Args{Environ: []string{"SPRING_APPLICATION_JSON=" + s}}, nil)
		run("argument", s, &Args{Args: []string{"--" + s, "--" + s + "=" + s, "--spring.profiles.active=" + s, "--spring.config.location=" + s, "--spring.config.name=" + s, "--spring.profiles.group.x=" + s}}, nil)
		run("environment", s, &Args{Environ: []string{s, s + "=" + s, "SPRING_PROFILES_ACTIVE=" + s, "A_" + s + "=1"}}, nil)
		run("on-profile", s, &Args{}, map[string]string{"application.yml": "a: 1\n---\nspring.config.activate.on-profile: '" + strings.ReplaceAll(s, "'", "") + "'\nb: 2\n"})
	}
}
