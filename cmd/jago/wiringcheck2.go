// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/wiring"
)

func init() {
	commands["wiringcheck"] = command{"compare the beans the Go wiring registers with Spring's, by name, type and factory, per witness boot (target T8)", runWiringCheck}
}

// beanRow is one registered bean as either side reports it.
type beanRow struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Factory string `json:"factory,omitempty"`
}

// beanDiff is one difference.
type beanDiff struct {
	Name   string   `json:"name"`
	Spring *beanRow `json:"spring,omitempty"`
	Go     *beanRow `json:"go,omitempty"`
	Why    string   `json:"why"`
}

// wiringCase is one configuration's comparison.
type wiringCase struct {
	Facts string   `json:"facts"`
	Args  []string `json:"args"`
	// Source says which Go side was compared: the built binary's
	// --jago.beans (the form that counts) or the in-process evaluation.
	Source string `json:"go_side"`
	// Refused is the Go side's startup refusal: the configuration is
	// outside the supported region and nothing is compared.
	Refused string `json:"go_refused,omitempty"`
	// Spring is the number of beans Spring registered that are in
	// scope (application beans and framework beans a pack models); Go
	// the number the Go wiring registered.
	Spring      int        `json:"spring_in_scope"`
	Go          int        `json:"go_registered"`
	Equal       int        `json:"equal"`
	Differences []beanDiff `json:"differences"`
	Verdict     string     `json:"verdict"` // equal, differs, refused
}

var cglibSuffix = regexp.MustCompile(`\$\$SpringCGLIB\$\$\d+$|\$\$EnhancerBySpringCGLIB\$\$[0-9a-f]+$`)

func runWiringCheck(args []string) error {
	fs0 := flag.NewFlagSet("wiringcheck", flag.ContinueOnError)
	inputs := inputsFlag(fs0)
	provisional := fs0.Bool("provisional", false, "as jago build -provisional")
	bin := fs0.String("bin", "", "the binary jago build made from the same manifest: compare its --jago.beans (the form that counts); without it the wiring is evaluated in this process, as a convenience")
	out := fs0.String("o", "", "write the comparison as JSON to this file")
	fs0.Usage = func() {
		fmt.Fprintln(fs0.Output(), "Usage: jago wiringcheck [-provisional] [-bin BINARY] [-o FILE] <jago.yaml> <facts.json>...")
		fmt.Fprintln(fs0.Output(), "Each facts file is a witness boot (jago witness) of the manifest's jar; its recorded arguments, with the first reference configuration's environment, configure the Go side. The Go side's startup region check runs first: a configuration it refuses is reported as refused, not compared. Every application bean and every framework bean a pack models that Spring registered is compared with every bean the Go wiring registered, by name, type and the factory that made it.")
		fs0.PrintDefaults()
	}
	if err := fs0.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if err := inputs(); err != nil {
		return err
	}
	if fs0.NArg() < 2 {
		fs0.Usage()
		return fmt.Errorf("wiringcheck: a manifest and at least one facts file are required")
	}
	m, err := build.LoadManifest(fs0.Arg(0))
	if err != nil {
		return err
	}
	res, err := build.Build(m, &build.Options{Version: version, Provisional: *provisional, WiringOnly: true})
	if err != nil {
		return err
	}
	plan := res.Wiring
	st := res.State
	ix := st.Analysis.Ix
	if *bin != "" {
		out, err := exec.Command(*bin, "--jago.identity").Output()
		if err != nil {
			return fmt.Errorf("wiringcheck: %s --jago.identity: %w", *bin, err)
		}
		if got := strings.TrimSpace(string(out)); got != res.Identity {
			return fmt.Errorf("wiringcheck: %s is build %s, not the build of this manifest (%s)", *bin, got, res.Identity)
		}
	}
	resources := fstest.MapFS{}
	for p, data := range st.App.Resources {
		if !strings.HasPrefix(p, "BOOT-INF/") && p != "META-INF/MANIFEST.MF" {
			resources[p] = &fstest.MapFile{Data: data}
		}
	}
	rc := m.ReferenceConfigs[0]
	var environ []string
	for k, v := range rc.Env {
		environ = append(environ, k+"="+os.ExpandEnv(v))
	}
	sort.Strings(environ)
	empty, err := os.MkdirTemp("", "jago-wiringcheck-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(empty)

	var cases []wiringCase
	allEqual := true
	for _, path := range fs0.Args()[1:] {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f := &witness.Facts{}
		if err := json.Unmarshal(data, f); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		var appArgs []string
		for _, a := range f.Args {
			if !strings.HasPrefix(a, "--server.port=") {
				appArgs = append(appArgs, a)
			}
		}
		c := wiringCase{Facts: path, Args: appArgs}
		var goRows []beanRow
		if *bin != "" {
			c.Source = "binary --jago.beans"
			cmd := exec.Command(*bin, append(append([]string{}, appArgs...), "--jago.beans")...)
			cmd.Env = append(os.Environ(), environ...)
			cmd.Dir = empty
			var stderr strings.Builder
			cmd.Stderr = &stderr
			outp, err := cmd.Output()
			if err != nil {
				c.Refused = strings.TrimSpace(stderr.String())
				if c.Refused == "" {
					c.Refused = err.Error()
				}
			}
			for _, line := range strings.Split(strings.TrimSpace(string(outp)), "\n") {
				parts := strings.Split(line, "\t")
				if len(parts) >= 2 {
					r := beanRow{Name: parts[0], Type: parts[1]}
					if len(parts) > 2 {
						r.Factory = parts[2]
					}
					goRows = append(goRows, r)
				}
			}
		} else {
			c.Source = "in-process evaluation (a convenience; the binary's --jago.beans is the form that counts)"
			env, err := config.Load(&config.Args{Dir: empty, Classpath: fs.FS(resources), Environ: environ, Args: appArgs})
			if err != nil {
				c.Refused = err.Error()
			} else {
				rows, refusal := inProcess(res, env)
				c.Refused, goRows = refusal, rows
			}
		}
		if c.Refused != "" {
			c.Verdict = "refused"
		} else {
			compare(&c, ix, st.Model, plan, f, goRows)
		}
		allEqual = allEqual && c.Verdict != "differs"
		cases = append(cases, c)
		fmt.Printf("%-8s %s: Spring %d in scope, Go %d, equal %d, differences %d %s\n", c.Verdict, path, c.Spring, c.Go, c.Equal, len(c.Differences), c.Refused)
		for _, d := range c.Differences {
			fmt.Printf("         %s: %s\n", d.Name, d.Why)
		}
	}
	if *out != "" {
		data, _ := json.MarshalIndent(cases, "", "  ")
		if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	if !allEqual {
		return fmt.Errorf("wiringcheck: the registered beans differ for at least one configuration")
	}
	return nil
}

// inProcess evaluates the wiring as the binary does at startup: the
// guards (conditions answered as the binary answers them: Go
// implementations, honoured assertions, nothing else), then the region
// checks (constrained keys, inactive beans, the beans the converted
// operations need). It returns the registered beans, or the refusal.
func inProcess(res *build.Result, env *config.Environment) ([]beanRow, string) {
	plan := res.Wiring
	conds := wiring.Builtin()
	for class, v := range res.Asserted {
		v := v
		conds[class] = func(*wiring.Context, *wiring.Guard) (bool, error) { return v, nil }
	}
	ctx := &wiring.Context{Env: env, WebApplication: plan.Universe.WebApplication, Conditions: conds, Gates: plan.Gates}
	if _, err := ctx.Evaluate(plan.Included); err != nil {
		return nil, err.Error()
	}
	for _, k := range sortedKeys(res.Constrained) {
		v, ok := env.Get(k)
		if !ok {
			v = "(unset)"
		}
		allowed := false
		for _, a := range res.Constrained[k] {
			allowed = allowed || a == v || a == "(any other value)"
		}
		if !allowed {
			return nil, fmt.Sprintf("configuration key %s is %q, outside the supported region; allowed: %s", k, v, strings.Join(res.Constrained[k], ", "))
		}
	}
	if err := plan.CheckConfig(env, conds); err != nil {
		var inactive *gen.InactiveError
		if errors.As(err, &inactive) {
			return nil, err.Error()
		}
		return nil, err.Error()
	}
	var rows []beanRow
	for _, cand := range ctx.RegisteredCandidates() {
		rows = append(rows, beanRow{Name: cand.Name, Type: strings.ReplaceAll(cand.Type, "/", "."), Factory: cand.Factory()})
	}
	return rows, ""
}

// compare fills a case's differences: every bean Spring registered that
// is an application bean or a framework bean a pack models, and every
// bean the Go wiring registered, by name, then type and factory.
func compare(c *wiringCase, ix *spring.Index, model *packs.Model, plan *gen.WiringPlan, f *witness.Facts, goRows []beanRow) {
	app := ix.App
	isApp := func(dotted string) bool {
		e, ok := app.Classes[strings.ReplaceAll(cglibSuffix.ReplaceAllString(dotted, ""), ".", "/")]
		return ok && e.Origin == appjar.OriginApp
	}
	inWiring := map[string]*wiring.Candidate{}
	for _, cand := range plan.Included {
		if inWiring[cand.Name] == nil {
			inWiring[cand.Name] = cand
		}
	}
	inUniverse := map[string]bool{}
	for _, cand := range plan.Universe.Candidates {
		inUniverse[cand.Name] = true
	}
	springRow := func(name string, b witness.Bean) beanRow {
		r := beanRow{Name: name, Type: cglibSuffix.ReplaceAllString(b.Type, "")}
		if b.FactoryMethod != "" {
			class := b.DefinitionClass
			if fb, ok := f.Beans[b.FactoryBean]; ok && b.FactoryBean != "" {
				class = fb.Type
				if class == "" {
					class = fb.DefinitionClass
				}
			}
			r.Factory = cglibSuffix.ReplaceAllString(class, "") + "#" + b.FactoryMethod
		}
		return r
	}
	modelled := func(typ string) bool {
		t := strings.ReplaceAll(typ, ".", "/")
		if _, ok := model.Beans[t]; ok {
			return true
		}
		for _, s := range ix.Supers(t) {
			if _, ok := model.Beans[s]; ok {
				return true
			}
		}
		return false
	}
	inScope := func(name string, r beanRow) bool {
		if isApp(r.Type) {
			return true
		}
		if class, _, ok := strings.Cut(r.Factory, "#"); ok && isApp(class) {
			return true
		}
		if cand := inWiring[name]; cand != nil {
			if _, ok := model.Beans[cand.Type]; ok {
				return true
			}
		}
		return modelled(r.Type)
	}
	spring := map[string]beanRow{}
	for name, b := range f.Beans {
		r := springRow(name, b)
		spring[name] = r
	}
	goSide := map[string]beanRow{}
	for _, r := range goRows {
		goSide[r.Name] = r
	}
	c.Go = len(goSide)
	var names []string
	for name, r := range spring {
		if inScope(name, r) {
			c.Spring++
			names = append(names, name)
		}
	}
	for name := range goSide {
		if _, ok := spring[name]; !ok || !inScope(name, spring[name]) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		s, inS := spring[name]
		g, inG := goSide[name]
		switch {
		case inS && !inG:
			why := "registered by Spring, not by Go: "
			switch {
			case inWiring[name] != nil:
				why += "the candidate is in the Go wiring and its guards did not register it"
			case inUniverse[name]:
				why += "not in the Go wiring (no converted operation needs it)"
			default:
				why += "no static candidate (registered by a definition-phase participant or the context)"
			}
			sr := s
			c.Differences = append(c.Differences, beanDiff{Name: name, Spring: &sr, Why: why})
		case inG && !inS:
			gr := g
			c.Differences = append(c.Differences, beanDiff{Name: name, Go: &gr, Why: "registered by Go, not by Spring"})
		default:
			sr, gr := s, g
			var whys []string
			if !typeMatches(ix, s.Type, g.Type) {
				whys = append(whys, fmt.Sprintf("type: Spring %s is not a %s", s.Type, g.Type))
			}
			if s.Factory != g.Factory {
				whys = append(whys, fmt.Sprintf("factory: Spring %q, Go %q", s.Factory, g.Factory))
			}
			if len(whys) > 0 {
				c.Differences = append(c.Differences, beanDiff{Name: name, Spring: &sr, Go: &gr, Why: strings.Join(whys, "; ")})
			} else {
				c.Equal++
			}
		}
	}
	c.Verdict = "equal"
	if len(c.Differences) > 0 {
		c.Verdict = "differs"
	}
}

// typeMatches says whether the type Spring registered is the Go
// candidate's declared type or assignable to it.
func typeMatches(ix *spring.Index, springType, goType string) bool {
	if springType == goType {
		return true
	}
	return ix.IsA(strings.ReplaceAll(springType, ".", "/"), strings.ReplaceAll(goType, ".", "/"))
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
