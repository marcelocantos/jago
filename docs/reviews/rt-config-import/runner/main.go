//go:build jagoreview

// Command runner replays recorded Spring Boot fixtures against rt/config
// and classifies each case per Boot line as MATCH, REFUSED BY NAME, or MISMATCH.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/rt/config"
)

type fixtureCase struct {
	Description  string            `json:"description"`
	Args         []string          `json:"args"`
	Environ      []string          `json:"environ"`
	Defaults     map[string]string `json:"defaults"`
	Queries      []string          `json:"queries"`
	Subs         []string          `json:"subs"`
	ProfileExprs []string          `json:"profile_exprs"`
	ClasspathJar bool              `json:"classpath_jar"`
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

var importErrorClasses = []string{
	"org.springframework.boot.context.config.ConfigDataLocationNotFoundException",
	"org.springframework.boot.context.config.ConfigDataResourceNotFoundException",
	"org.springframework.boot.context.config.InvalidConfigDataPropertyException",
	"org.springframework.boot.context.config.InactiveConfigDataAccessException",
}

func main() {
	fixturesDir := flag.String("fixtures", "docs/reviews/rt-config-import/fixtures", "fixtures dir")
	flag.Parse()

	entries, err := os.ReadDir(*fixturesDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(*fixturesDir, e.Name()))
		}
	}
	sort.Strings(dirs)

	counts420 := map[string]int{}
	counts413 := map[string]int{}

	for _, dir := range dirs {
		name := filepath.Base(dir)
		var c fixtureCase
		data, err := os.ReadFile(filepath.Join(dir, "case.json"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			continue
		}
		if err := json.Unmarshal(data, &c); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			continue
		}

		for _, line := range []struct {
			label string
			file  string
			cnt   map[string]int
		}{
			{"4.2.0", "expected.json", counts420},
			{"4.1.3", "expected-4.1.3.json", counts413},
		} {
			ep := filepath.Join(dir, line.file)
			edata, err := os.ReadFile(ep)
			if err != nil {
				fmt.Printf("%-50s  %s  MISSING (%v)\n", name, line.label, err)
				continue
			}
			var x expected
			if err := json.Unmarshal(edata, &x); err != nil {
				fmt.Printf("%-50s  %s  BADJSON (%v)\n", name, line.label, err)
				continue
			}
			outcome, detail := evalOne(dir, &c, &x)
			line.cnt[outcome]++
			if detail != "" {
				fmt.Printf("%-50s  %s  %-16s  %s\n", name, line.label, outcome, detail)
			} else {
				fmt.Printf("%-50s  %s  %-16s\n", name, line.label, outcome)
			}
		}
	}

	fmt.Printf("\nSUMMARY 4.2.0: MATCH=%d REFUSED=%d MISMATCH=%d\n",
		counts420["MATCH"], counts420["REFUSED BY NAME"], counts420["MISMATCH"])
	fmt.Printf("SUMMARY 4.1.3: MATCH=%d REFUSED=%d MISMATCH=%d\n",
		counts413["MATCH"], counts413["REFUSED BY NAME"], counts413["MISMATCH"])
}

func evalOne(dir string, c *fixtureCase, x *expected) (string, string) {
	tmpDir, err := os.MkdirTemp("", "jago-rev-run-*")
	if err != nil {
		return "MISMATCH", err.Error()
	}
	defer os.RemoveAll(tmpDir)

	args := &config.Args{
		Environ:  c.Environ,
		Args:     c.Args,
		Defaults: c.Defaults,
	}
	if st, err := os.Stat(filepath.Join(dir, "work")); err == nil && st.IsDir() {
		args.Dir = filepath.Join(dir, "work")
	} else {
		args.Dir = tmpDir
	}
	if st, err := os.Stat(filepath.Join(dir, "classpath")); err == nil && st.IsDir() {
		args.Classpath = os.DirFS(filepath.Join(dir, "classpath"))
	} else {
		args.Classpath = fstest.MapFS{}
	}

	env, err := config.Load(args)
	if err != nil {
		var ue *config.UnsupportedError
		if errors.As(err, &ue) {
			bootNote := "Boot succeeded"
			if x.Error != "" {
				bootNote = "Boot failed: " + x.Error
			}
			return "REFUSED BY NAME", fmt.Sprintf("feature=%q (%s); err=%v", ue.Feature, bootNote, err)
		}
		if x.Error != "" {
			if msgDiff := checkErrorMessage(x, err); msgDiff != "" {
				return "MISMATCH", msgDiff
			}
			return "MATCH", "both failed: " + x.Error
		}
		return "MISMATCH", fmt.Sprintf("Go Load failed (%v), Boot succeeded (sources=%q)", err, x.Sources)
	}
	if x.Error != "" {
		return "MISMATCH", fmt.Sprintf("Boot failed (%s | root=%s), Go Load succeeded (sources=%q)", x.Error, x.RootError, env.Sources())
	}

	diffs := compareEnv(env, c, x)
	if len(diffs) > 0 {
		return "MISMATCH", strings.Join(diffs, " ; ")
	}
	return "MATCH", ""
}

func checkErrorMessage(x *expected, err error) string {
	for _, class := range importErrorClasses {
		if msg, ok := strings.CutPrefix(x.Error, class+": "); ok {
			if i := strings.Index(msg, " [origin: "); i >= 0 {
				msg = msg[:i]
			}
			if !strings.Contains(err.Error(), msg) {
				return fmt.Sprintf("error message mismatch: Boot=%q Go=%q", x.Error, err.Error())
			}
		}
	}
	if strings.HasPrefix(x.Error, "java.lang.IllegalStateException: Unable to load config data from ") {
		if _, reason, ok := strings.Cut(x.RootError, ": "); ok && !strings.Contains(err.Error(), reason) {
			return fmt.Sprintf("root error mismatch: Boot=%q (root=%q) Go=%q", x.Error, x.RootError, err.Error())
		}
	}
	return ""
}

func compareEnv(env *config.Environment, c *fixtureCase, x *expected) []string {
	var diffs []string
	if got, want := orEmpty(env.ActiveProfiles()), orEmpty(x.ActiveProfile); !equalStrings(got, want) {
		diffs = append(diffs, fmt.Sprintf("ActiveProfiles Go=%q Boot=%q", got, want))
	}
	if got := env.Sources(); !equalStrings(got, x.Sources) {
		diffs = append(diffs, fmt.Sprintf("Sources Go=%q Boot=%q", got, x.Sources))
	}
	for name, want := range x.SourceKeys {
		if got := env.SourceKeys(name); !equalStrings(orEmpty(got), orEmpty(want)) {
			diffs = append(diffs, fmt.Sprintf("SourceKeys(%q) Go=%q Boot=%q", name, got, want))
		}
	}
	var wantKeys []string
	for k := range x.Properties {
		wantKeys = append(wantKeys, k)
	}
	sort.Strings(wantKeys)
	if got := env.Keys(); !equalStrings(got, wantKeys) {
		diffs = append(diffs, fmt.Sprintf("Keys Go=%q Boot=%q", got, wantKeys))
	}

	type read struct {
		v   string
		ok  bool
		err error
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

	for _, k := range wantKeys {
		want := x.Properties[k]
		r := props[k]
		if d := checkRead("prop:"+k, k, r.v, r.ok, r.err, want); d != "" {
			diffs = append(diffs, d)
		}
	}
	for _, k := range c.Queries {
		want, ok := x.Queries[k]
		if !ok {
			continue
		}
		r := queries[k]
		if d := checkRead("query:"+k, k, r.v, r.ok, r.err, want); d != "" {
			diffs = append(diffs, d)
		}
	}
	for _, prefix := range c.Subs {
		want, ok := x.Subs[prefix]
		if !ok {
			continue
		}
		got, err := binds[prefix].m, binds[prefix].err
		switch {
		case want.Error != "":
			if err == nil {
				diffs = append(diffs, fmt.Sprintf("Bind(%q) Go=%v BootErr=%s", prefix, got, want.Error))
			}
		case err != nil:
			diffs = append(diffs, fmt.Sprintf("Bind(%q) GoErr=%v Boot=%v", prefix, err, want.Map))
		case !equalMaps(got, want.Map):
			diffs = append(diffs, fmt.Sprintf("Bind(%q) Go=%v Boot=%v", prefix, got, want.Map))
		}
	}
	if _, ok := x.Properties["spring.application.pid"]; ok {
		if v, _, _ := env.Lookup("spring.application.pid"); v != strconv.Itoa(os.Getpid()) {
			diffs = append(diffs, fmt.Sprintf("pid Go=%q", v))
		}
	}
	for _, expr := range c.ProfileExprs {
		want, ok := x.ProfileExprs[expr]
		if !ok {
			continue
		}
		got, err := env.Accepts(expr)
		switch {
		case want.Error != "":
			if err == nil {
				diffs = append(diffs, fmt.Sprintf("Accepts(%q) Go=%v BootErr=%s", expr, got, want.Error))
			}
		case err != nil:
			diffs = append(diffs, fmt.Sprintf("Accepts(%q) GoErr=%v Boot=%v", expr, err, want.Result))
		case got != want.Result:
			diffs = append(diffs, fmt.Sprintf("Accepts(%q) Go=%v Boot=%v", expr, got, want.Result))
		}
	}
	return diffs
}

func checkRead(label, key, got string, ok bool, err error, want answer) string {
	switch {
	case want.Error != "":
		if err == nil {
			return fmt.Sprintf("%s Go=(%q,%v) BootErr=%s", label, got, ok, want.Error)
		}
	case err != nil:
		return fmt.Sprintf("%s GoErr=%v Boot=(%v,%q)", label, err, want.Found, want.Value)
	case key == "spring.application.pid":
	case ok != want.Found:
		return fmt.Sprintf("%s GoFound=%v BootFound=%v(%q)", label, ok, want.Found, want.Value)
	case ok && got != want.Value:
		return fmt.Sprintf("%s Go=%q Boot=%q", label, got, want.Value)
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
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
