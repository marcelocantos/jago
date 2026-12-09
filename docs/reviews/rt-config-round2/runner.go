package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"github.com/marcelocantos/jago/rt/config"
)

type fixtureCase struct {
	Description  string            `json:"description"`
	Kind         string            `json:"kind"`
	Unsupported  string            `json:"unsupported"`
	Args         []string          `json:"args"`
	Environ      []string          `json:"environ"`
	Defaults     map[string]string `json:"defaults"`
	Queries      []string          `json:"queries"`
	Subs         []string          `json:"subs"`
	ProfileExprs []string          `json:"profile_exprs"`
}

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

type expected struct {
	Error          string                `json:"error"`
	RootError      string                `json:"root_error"`
	ActiveProfiles []string              `json:"active_profiles"`
	DefaultProfile []string              `json:"default_profiles"`
	Sources        []string              `json:"property_sources"`
	Properties     map[string]answer     `json:"properties"`
	SourceKeys     map[string][]string   `json:"source_keys"`
	Queries        map[string]answer     `json:"queries"`
	Subs           map[string]subAnswer  `json:"subs"`
	ProfileExprs   map[string]exprAnswer `json:"profile_exprs"`
}

func main() {
	one := flag.String("one", "", "run a single case directory")
	isolate := flag.Bool("isolate", false, "run each case in a subprocess to catch fatal crashes like stack overflow")
	flag.Parse()
	if *one != "" {
		debug.SetMaxStack(4 << 20)
		diffs := runCase(filepath.Base(*one), *one)
		if len(diffs) == 0 {
			fmt.Printf("PASS %s\n", filepath.Base(*one))
			return
		}
		fmt.Printf("FAIL %s (%d diffs)\n", filepath.Base(*one), len(diffs))
		for _, d := range diffs {
			fmt.Printf("  - %s\n", d)
		}
		os.Exit(1)
	}
	if flag.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: runner [-isolate] <fixtures-dir>")
		os.Exit(2)
	}
	dir := flag.Arg(0)
	entries, err := os.ReadDir(dir)
	if err != nil {
		panic(err)
	}
	exe, _ := os.Executable()
	pass, fail := 0, 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		cdir := filepath.Join(dir, name)
		if *isolate {
			var out bytes.Buffer
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			cmd := exec.CommandContext(ctx, exe, "-one", cdir)
			cmd.Stdout = &out
			cmd.Stderr = &out
			err := cmd.Run()
			cancel()
			if err == nil {
				fmt.Print(out.String())
				pass++
			} else {
				s := out.String()
				if strings.HasPrefix(s, "FAIL ") {
					fmt.Print(s)
				} else {
					fmt.Printf("CRASH %s: %v\n", name, err)
					lines := strings.Split(strings.TrimSpace(s), "\n")
					if len(lines) > 12 {
						lines = lines[:12]
					}
					for _, l := range lines {
						fmt.Printf("  | %s\n", l)
					}
				}
				fail++
			}
			continue
		}
		diffs := runCase(name, cdir)
		if len(diffs) == 0 {
			fmt.Printf("PASS %s\n", name)
			pass++
		} else {
			fmt.Printf("FAIL %s (%d diffs)\n", name, len(diffs))
			for _, d := range diffs {
				fmt.Printf("  - %s\n", d)
			}
			fail++
		}
	}
	fmt.Printf("\nSUMMARY: %d passed, %d failed (total %d)\n", pass, fail, pass+fail)
}

func runCase(name, dir string) (diffs []string) {
	defer func() {
		if r := recover(); r != nil {
			diffs = append(diffs, fmt.Sprintf("PANIC: %v\n%s", r, string(debug.Stack())))
		}
	}()
	var c fixtureCase
	var x expected
	cd, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		return []string{"read case.json: " + err.Error()}
	}
	if err := json.Unmarshal(cd, &c); err != nil {
		return []string{"parse case.json: " + err.Error()}
	}
	xd, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		return []string{"read expected.json: " + err.Error()}
	}
	if err := json.Unmarshal(xd, &x); err != nil {
		return []string{"parse expected.json: " + err.Error()}
	}
	a := &config.Args{Environ: c.Environ, Args: c.Args, Defaults: c.Defaults}
	if st, err := os.Stat(filepath.Join(dir, "work")); err == nil && st.IsDir() {
		a.Dir = filepath.Join(dir, "work")
	} else {
		tmp, _ := os.MkdirTemp("", "empty-work-*")
		defer os.RemoveAll(tmp)
		a.Dir = tmp
	}
	if st, err := os.Stat(filepath.Join(dir, "classpath")); err == nil && st.IsDir() {
		a.Classpath = os.DirFS(filepath.Join(dir, "classpath"))
	} else {
		a.Classpath = fstest.MapFS{}
	}

	env, err := config.Load(a)
	if x.Error != "" {
		if err == nil {
			diffs = append(diffs, fmt.Sprintf("Load succeeded (active=%q, sources=%q), Spring FAILED with: %s (root: %s)", env.ActiveProfiles(), env.Sources(), x.Error, x.RootError))
			return diffs
		}
		var ue *config.UnsupportedError
		if errors.As(err, &ue) {
			fmt.Printf("  [info %s] both failed; Go returned UnsupportedError(Feature=%q, Detail=%q); Spring=%s\n", name, ue.Feature, ue.Detail, x.Error)
		} else {
			fmt.Printf("  [info %s] both failed; Go=%v; Spring=%s\n", name, err, x.Error)
		}
		return diffs
	}
	if err != nil {
		var ue *config.UnsupportedError
		if errors.As(err, &ue) {
			diffs = append(diffs, fmt.Sprintf("Go Load returned UnsupportedError(Feature=%q, Detail=%q); Spring SUCCEEDED (active=%q, queries=%v)", ue.Feature, ue.Detail, x.ActiveProfiles, x.Queries))
		} else {
			diffs = append(diffs, fmt.Sprintf("Go Load returned %T: %v; Spring SUCCEEDED (active=%q)", err, err, x.ActiveProfiles))
		}
		return diffs
	}

	if got, want := orEmpty(env.ActiveProfiles()), orEmpty(x.ActiveProfiles); !equalStrings(got, want) {
		diffs = append(diffs, fmt.Sprintf("ActiveProfiles: Go=%q vs Spring=%q", got, want))
	}
	if got, want := orEmpty(env.DefaultProfiles()), orEmpty(x.DefaultProfile); !equalStrings(got, want) {
		diffs = append(diffs, fmt.Sprintf("DefaultProfiles: Go=%q vs Spring=%q", got, want))
	}
	if got := env.Sources(); !equalStrings(got, x.Sources) {
		diffs = append(diffs, fmt.Sprintf("Sources:\n    Go    =%q\n    Spring=%q", got, x.Sources))
	}
	for sname, want := range x.SourceKeys {
		if got := env.SourceKeys(sname); !equalStrings(orEmpty(got), orEmpty(want)) {
			diffs = append(diffs, fmt.Sprintf("SourceKeys(%q): Go=%q vs Spring=%q", sname, got, want))
		}
	}
	var wantKeys []string
	for k := range x.Properties {
		wantKeys = append(wantKeys, k)
	}
	sort.Strings(wantKeys)
	if got := env.Keys(); !equalStrings(got, wantKeys) {
		diffs = append(diffs, fmt.Sprintf("Keys:\n    Go    =%q\n    Spring=%q", got, wantKeys))
	}
	for _, k := range sortedKeys(x.Properties) {
		if d := checkAns("Prop", env, k, x.Properties[k]); d != "" {
			diffs = append(diffs, d)
		}
	}
	for _, k := range sortedKeys(x.Queries) {
		if d := checkAns("Query", env, k, x.Queries[k]); d != "" {
			diffs = append(diffs, d)
		}
	}
	for _, prefix := range sortedSubKeys(x.Subs) {
		want := x.Subs[prefix]
		got, berr := env.Bind(prefix)
		switch {
		case want.Error != "":
			if berr == nil {
				diffs = append(diffs, fmt.Sprintf("Bind(%q): Go=%v (nil err), Spring FAILED: %s", prefix, got, want.Error))
			}
		case berr != nil:
			diffs = append(diffs, fmt.Sprintf("Bind(%q): Go ERR (%T: %v), Spring bound=%v map=%v", prefix, berr, berr, want.Bound, want.Map))
		case !equalMaps(got, want.Map):
			diffs = append(diffs, fmt.Sprintf("Bind(%q):\n    Go    =%v\n    Spring=%v (bound=%v)", prefix, got, want.Map, want.Bound))
		}
	}
	for _, expr := range sortedExprKeys(x.ProfileExprs) {
		want := x.ProfileExprs[expr]
		got, aerr := env.Accepts(expr)
		switch {
		case want.Error != "":
			if aerr == nil {
				diffs = append(diffs, fmt.Sprintf("Accepts(%q): Go=%v (nil err), Spring FAILED: %s", expr, got, want.Error))
			}
		case aerr != nil:
			diffs = append(diffs, fmt.Sprintf("Accepts(%q): Go ERR (%v), Spring=%v", expr, aerr, want.Result))
		case got != want.Result:
			diffs = append(diffs, fmt.Sprintf("Accepts(%q): Go=%v, Spring=%v", expr, got, want.Result))
		}
	}
	return diffs
}

func checkAns(kind string, env *config.Environment, key string, want answer) string {
	got, ok, err := env.Lookup(key)
	switch {
	case want.Error != "":
		if err == nil {
			return fmt.Sprintf("%s(%q): Go=(%q, found=%v), Spring FAILED: %s", kind, key, got, ok, want.Error)
		}
	case err != nil:
		var ue *config.UnsupportedError
		if errors.As(err, &ue) {
			return fmt.Sprintf("%s(%q): Go UnsupportedError(Feature=%q, Detail=%q), Spring=(%q, found=%v)", kind, key, ue.Feature, ue.Detail, want.Value, want.Found)
		}
		return fmt.Sprintf("%s(%q): Go ERR (%T: %v), Spring=(%q, found=%v)", kind, key, err, err, want.Value, want.Found)
	case ok != want.Found:
		return fmt.Sprintf("%s(%q): Go=(%q, found=%v), Spring=(%q, found=%v)", kind, key, got, ok, want.Value, want.Found)
	case ok && key == "spring.application.pid":
		if want.Value != "<pid>" || got != strconv.Itoa(os.Getpid()) {
			return fmt.Sprintf("%s(%q): pid mismatch Go=%q", kind, key, got)
		}
	case ok && got != want.Value:
		return fmt.Sprintf("%s(%q): Go=%q, Spring=%q", kind, key, got, want.Value)
	}
	return ""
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

func sortedKeys(m map[string]answer) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func sortedSubKeys(m map[string]subAnswer) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func sortedExprKeys(m map[string]exprAnswer) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
