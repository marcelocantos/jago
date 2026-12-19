// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// inputHang is how long one input may run through Load and the reads
// before the test treats it as hung. The work is CPU. A 5s wall bound
// failed TestAdversarialInputs under load (cv 6102: "long placeholder
// chain: took longer than 5s"); the same case has taken 14.8s wall when
// probed under load (docs/reviews/rt-config-review-round3.md). CPU for
// the whole TestAdversarialInputs is about 2.3s user+sys (measured
// 19 Dec 2026 at load 80, wall 1.35s). 60s is that work with room for a
// loaded machine; a hang still fails.
const inputHang = 60 * time.Second

// exercise loads the inputs and reads everything it can, failing the test
// on a panic or when it takes longer than inputHang. Whatever the input,
// Load answers or fails, and so does every read.
func exercise(t *testing.T, what string, args *Args, files map[string]string, extra ...string) {
	t.Helper()
	done := make(chan string, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Sprintf("panicked: %v", r)
			}
		}()
		fsys := fstest.MapFS{}
		for n, c := range files {
			fsys[n] = &fstest.MapFile{Data: []byte(c)}
		}
		args.Classpath = fsys
		if args.Dir == "" {
			args.Dir = t.TempDir()
		}
		env, err := Load(args)
		if err != nil {
			done <- ""
			return
		}
		// Every key, up to a bound: reading all of a chain of n placeholders
		// is n² work in Boot too.
		for i, k := range env.Keys() {
			if i == 200 {
				break
			}
			env.Lookup(k)
			env.Bind(k)
		}
		env.Bind("")
		for _, x := range extra {
			env.Lookup(x)
			env.Bind(x)
			env.Accepts(x)
		}
		env.ActiveProfiles()
		done <- ""
	}()
	select {
	case msg := <-done:
		if msg != "" {
			t.Errorf("%s: %s", what, msg)
		}
	case <-time.After(inputHang):
		t.Fatalf("%s: took longer than %v", what, inputHang)
	}
}

// Generated inputs from the characters that carry meaning in each syntax.
func TestInputsNeverPanic(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	alphabets := []string{
		"0123456789_.+-:xbeEiInNfFaAOo~ ",
		"${}:\\a.b[]0-_ ,;",
		"!#=:\\\t\n\r ab[]u0-",
		"{}[],:\"\\/ualse0-.eE1 ",
		"=-,;*/:.optionalfile configtree classpath env resource [].yml",
		"&*<>!|-?:{}[], \n#'\"%@`a0~",
	}
	gen := func(a string, max int) string {
		n := rnd.Intn(max)
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(a[rnd.Intn(len(a))])
		}
		return b.String()
	}
	for i := 0; i < 1500; i++ {
		a := alphabets[rnd.Intn(len(alphabets))]
		s := gen(a, 24)
		exercise(t, fmt.Sprintf("yaml scalar %q", s), &Args{}, map[string]string{"application.yml": "v: " + s + "\nk: " + s + "\n"}, s)
		exercise(t, fmt.Sprintf("yaml %q", s), &Args{}, map[string]string{"application.yml": s}, s)
		exercise(t, fmt.Sprintf("yaml key %q", s), &Args{}, map[string]string{"application.yml": s + ": 1\n"}, s)
		exercise(t, fmt.Sprintf("properties %q", s), &Args{}, map[string]string{"application.properties": s + "\n" + s + "=" + s + "\n"}, s)
		exercise(t, fmt.Sprintf("json %q", s), &Args{Environ: []string{"SPRING_APPLICATION_JSON=" + s, "VCAP_SERVICES=" + s}}, nil, s)
		exercise(t, fmt.Sprintf("arguments %q", s), &Args{Args: []string{"--" + s, "--" + s + "=" + s, "--spring.profiles.active=" + s, "--spring.config.additional-location=optional:" + s, "--spring.config.name=" + s, "--spring.profiles.group.x=" + s}}, nil, s)
		exercise(t, fmt.Sprintf("environment %q", s), &Args{Environ: []string{s, s + "=" + s, "SPRING_PROFILES_ACTIVE=" + s, "A_" + s + "=1", "X=" + s}, Args: []string{"--spring.config.additional-location=optional:env:X"}}, nil, s)
		exercise(t, fmt.Sprintf("on-profile %q", s), &Args{}, map[string]string{"application.yml": "a: 1\n---\nspring.config.activate.on-profile: '" + strings.ReplaceAll(s, "'", "") + "'\nb: 2\n"}, s)
	}
}

// Generated YAML structures: anchors, aliases, merge keys, recursion and
// documents, nested at random.
func TestYAMLStructuresNeverPanic(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))
	var node func(depth int, anchors *int) string
	node = func(depth int, anchors *int) string {
		pick := rnd.Intn(9)
		if depth > 6 {
			pick = 0
		}
		anchor := ""
		if rnd.Intn(4) == 0 {
			*anchors++
			anchor = fmt.Sprintf("&a%d ", *anchors)
		}
		switch pick {
		case 0:
			return anchor + []string{"1", "x", "~", "''", "yes", "0x1F", "1:20", ".5", "=", "<<"}[rnd.Intn(10)]
		case 1, 2:
			var parts []string
			for i := rnd.Intn(4); i >= 0; i-- {
				parts = append(parts, node(depth+1, anchors))
			}
			return anchor + "[" + strings.Join(parts, ", ") + "]"
		case 3, 4, 5:
			var parts []string
			for i := rnd.Intn(4); i >= 0; i-- {
				key := []string{"a", "b", "<<", "1", "~", "'a'", "c.d", "[x]"}[rnd.Intn(8)]
				parts = append(parts, key+": "+node(depth+1, anchors))
			}
			return anchor + "{" + strings.Join(parts, ", ") + "}"
		default:
			if *anchors > 0 {
				return fmt.Sprintf("*a%d", 1+rnd.Intn(*anchors))
			}
			return "z"
		}
	}
	for i := 0; i < 3000; i++ {
		anchors := 0
		var docs []string
		for d := rnd.Intn(3); d >= 0; d-- {
			docs = append(docs, "root: "+node(0, &anchors))
		}
		y := strings.Join(docs, "\n---\n")
		exercise(t, fmt.Sprintf("yaml %q", y), &Args{}, map[string]string{"application.yml": y}, "root", "root.a")
	}
}

// Inputs built to be large, deep or recursive.
func TestAdversarialInputs(t *testing.T) {
	laughs := "a0: &a0 [x, x, x, x, x, x, x, x, x, x]\n"
	for i := 1; i < 12; i++ {
		laughs += fmt.Sprintf("a%d: &a%d [*a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d]\n", i, i, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1)
	}
	mapLaughs := "m0: &m0 {x: 1, y: 2}\n"
	for i := 1; i < 40; i++ {
		mapLaughs += fmt.Sprintf("m%d: &m%d {p: *m%d, q: *m%d}\n", i, i, i-1, i-1)
	}
	var many strings.Builder
	for i := 0; i < 50000; i++ {
		fmt.Fprintf(&many, "k%d: %d\n", i, i)
	}
	var props strings.Builder
	for i := 0; i < 50000; i++ {
		fmt.Fprintf(&props, "p%d=${p%d:%d}\n", i, i+1, i)
	}
	cases := []struct {
		what  string
		args  *Args
		files map[string]string
		reads []string
	}{
		{"billion laughs (lists)", &Args{}, map[string]string{"application.yml": laughs}, []string{"a11"}},
		{"billion laughs (maps)", &Args{}, map[string]string{"application.yml": mapLaughs}, []string{"m39"}},
		{"recursive sequence", &Args{}, map[string]string{"application.yml": "a: &a [ *a ]\n"}, nil},
		{"recursive mapping", &Args{}, map[string]string{"application.yml": "a: &a {b: *a}\n"}, nil},
		{"self merge", &Args{}, map[string]string{"application.yml": "a: &a\n  <<: *a\n  x: 1\n"}, []string{"a.x"}},
		{"deep flow nesting", &Args{}, map[string]string{"application.yml": "a: " + strings.Repeat("[", 100000) + strings.Repeat("]", 100000)}, nil},
		{"deep block nesting", &Args{}, map[string]string{"application.yml": deepBlock(2000)}, nil},
		{"many keys", &Args{}, map[string]string{"application.yml": many.String()}, []string{"k49999"}},
		{"long placeholder chain", &Args{}, map[string]string{"application.properties": props.String()}, []string{"p0"}},
		{"nested placeholder openers", &Args{Args: []string{"--a=" + strings.Repeat("${", 20000) + "x" + strings.Repeat("}", 20000)}}, nil, []string{"a"}},
		{"long name", &Args{Args: []string{"--" + strings.Repeat("a.", 5000) + "b=1"}}, nil, []string{strings.Repeat("a.", 5000) + "b"}},
		{"long element", &Args{Args: []string{"--" + strings.Repeat("ab", 100000) + "=1"}}, nil, []string{strings.Repeat("ab", 100000)}},
		{"long bracketed name", &Args{Args: []string{"--" + strings.Repeat("[", 20000) + "=1"}}, nil, nil},
		{"deep JSON", &Args{Environ: []string{"SPRING_APPLICATION_JSON=" + strings.Repeat(`{"a":`, 100000) + "1" + strings.Repeat("}", 100000)}}, nil, nil},
		{"many documents", &Args{}, map[string]string{"application.properties": strings.Repeat("spring.config.activate.on-profile=${x}\nx=a\n#---\n", 2000)}, nil},
		{"group cycle", &Args{Args: []string{"--spring.profiles.active=a", "--spring.profiles.group.a=b", "--spring.profiles.group.b=a"}}, nil, nil},
	}
	for _, c := range cases {
		exercise(t, c.what, c.args, c.files, c.reads...)
	}
}

func deepBlock(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(strings.Repeat(" ", i) + "a:\n")
	}
	b.WriteString(strings.Repeat(" ", n) + "b: 1\n")
	return b.String()
}

// FuzzLoad runs fuzzed bytes as a YAML file, a properties file, an
// argument, JSON and a name to read. Without -fuzz it runs the seeds.
func FuzzLoad(f *testing.F) {
	for _, s := range []string{"a: 1", "a: &a [ *a ]", "a: &a {<<: *a, x: 1}", "k=${k}", "%YAML 1.1\n---\na: b", "{\"a\":[1,{}]}", "x[0].y=1", "a:\n  - b: [c, {d: e}]", "\xef\xbb\xbfa=1", "!!binary aGk="} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		exercise(t, fmt.Sprintf("yaml %q", s), &Args{}, map[string]string{"application.yml": s}, s)
		exercise(t, fmt.Sprintf("properties %q", s), &Args{}, map[string]string{"application.properties": s}, s)
		exercise(t, fmt.Sprintf("argument %q", s), &Args{Args: []string{"--" + s, "--k=" + s, "--spring.config.location=optional:" + s}}, nil, s)
		exercise(t, fmt.Sprintf("json %q", s), &Args{Environ: []string{"SPRING_APPLICATION_JSON=" + s}}, nil, s)
	})
}

// Reads from several goroutines at once are safe (run with -race).
func TestConcurrentReads(t *testing.T) {
	env, err := Load(&Args{Dir: t.TempDir(), Args: []string{"--app.retry-count=1", "--app.retryCount=2"},
		Classpath: fstest.MapFS{"application.yml": {Data: []byte("app:\n  a: ${app.retry-count}\n  b: x\n")}}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan bool)
	for i := 0; i < 8; i++ {
		go func() {
			for j := 0; j < 200; j++ {
				env.Lookup("app.a")
				env.Lookup("app.retrycount")
				env.Bind("app")
				env.Accepts("dev | !prod")
			}
			done <- true
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}
