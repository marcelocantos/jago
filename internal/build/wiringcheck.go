// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/wiring"
)

// The wiring check (docs/design/generator.md, "The wiring check
// compares what T8 says"): every bean Spring registered that is an
// application bean or a framework bean some pack models, against every
// bean the Go wiring registers, by name, type and the factory that made
// it. jago wiringcheck runs it on the built binary's --jago.beans.

// BeanRow is one registered bean as either side reports it.
type BeanRow struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Factory string `json:"factory,omitempty"`
	// Concrete is the class of the bean Go built (an application
	// bean's); empty when Go reports none (a pack's or a presence-only
	// bean).
	Concrete string `json:"concrete,omitempty"`
}

// BeanDiff is one difference.
type BeanDiff struct {
	Name   string   `json:"name"`
	Spring *BeanRow `json:"spring,omitempty"`
	Go     *BeanRow `json:"go,omitempty"`
	Why    string   `json:"why"`
}

// WiringCase is one configuration's comparison.
type WiringCase struct {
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
	Spring int `json:"spring_in_scope"`
	// DeclaredOnly are beans compared by declared type, Go reporting
	// no concrete class for them (a pack's bean).
	DeclaredOnly []string   `json:"compared_by_declared_type,omitempty"`
	Go           int        `json:"go_registered"`
	Equal        int        `json:"equal"`
	Differences  []BeanDiff `json:"differences"`
	Verdict      string     `json:"verdict"` // equal, differs, refused
}

var cglibSuffix = regexp.MustCompile(`\$\$SpringCGLIB\$\$\d+$|\$\$EnhancerBySpringCGLIB\$\$[0-9a-f]+$`)

// inProcess evaluates the wiring as the binary does at startup: the
// guards (conditions answered as the binary answers them: Go
// implementations, honoured assertions, nothing else), then the region
// checks (constrained keys, inactive beans, the beans the converted
// operations need). It returns the registered beans, or the refusal.
func InProcessBeans(res *Result, env *config.Environment, f *witness.Facts) ([]BeanRow, string) {
	plan := res.Wiring
	conds := wiring.Builtin()
	// A condition a pack implements in Go cannot run here: the facts
	// being checked (Spring's own outcome) answer it, which the report
	// says (the binary runs the Go implementation).
	if f != nil {
		answer := witnessAnswer(f, nil)
		for class := range res.State.Model.Conditions {
			conds[class] = answer
		}
	}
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
	var rows []BeanRow
	for _, cand := range ctx.RegisteredCandidates() {
		rows = append(rows, BeanRow{Name: cand.Name, Type: strings.ReplaceAll(cand.Type, "/", "."), Factory: cand.Factory()})
	}
	return rows, ""
}

// compare fills a case's differences: every bean Spring registered that
// is an application bean or a framework bean a pack models, and every
// bean the Go wiring registered, by name, then type and factory.
func CompareBeans(c *WiringCase, ix *spring.Index, model *packs.Model, plan *gen.WiringPlan, f *witness.Facts, goRows []BeanRow) {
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
	springRow := func(name string, b witness.Bean) BeanRow {
		r := BeanRow{Name: name, Type: cglibSuffix.ReplaceAllString(b.Type, "")}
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
	inScope := func(name string, r BeanRow) bool {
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
	spring := map[string]BeanRow{}
	for name, b := range f.Beans {
		r := springRow(name, b)
		spring[name] = r
	}
	goSide := map[string]BeanRow{}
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
			c.Differences = append(c.Differences, BeanDiff{Name: name, Spring: &sr, Why: why})
		case inG && !inS:
			gr := g
			c.Differences = append(c.Differences, BeanDiff{Name: name, Go: &gr, Why: "registered by Go, not by Spring"})
		case inWiring[name] != nil && strings.HasPrefix(inWiring[name].Source, "jago/witness#"):
			// A bean the witness saw with no static candidate, added to
			// the wiring as presence only when a participant's
			// assertion is honoured (G25): its name is what Go
			// registers; its type and factory are Spring's own.
			c.Equal++
		default:
			sr, gr := s, g
			var whys []string
			switch {
			case strings.HasPrefix(g.Concrete, "(not built"):
				whys = append(whys, "Go "+g.Concrete)
			case g.Concrete != "":
				// The concrete product, not assignability to the declared
				// type (second review, finding 2).
				if javaBinaryName(s.Type) != javaBinaryName(g.Concrete) {
					whys = append(whys, fmt.Sprintf("type: Spring made a %s, Go a %s", s.Type, g.Concrete))
				}
			default:
				c.DeclaredOnly = append(c.DeclaredOnly, name)
				if !typeMatches(ix, s.Type, g.Type) {
					whys = append(whys, fmt.Sprintf("type: Spring %s is not a %s", s.Type, g.Type))
				}
			}
			if s.Factory != g.Factory {
				whys = append(whys, fmt.Sprintf("factory: Spring %q, Go %q", s.Factory, g.Factory))
			}
			if len(whys) > 0 {
				c.Differences = append(c.Differences, BeanDiff{Name: name, Spring: &sr, Go: &gr, Why: strings.Join(whys, "; ")})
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

// javaBinaryName normalises a class name for comparison: a nested
// class's '$' and '.' spellings are the same class.
func javaBinaryName(n string) string {
	return strings.ReplaceAll(strings.ReplaceAll(n, "/", "."), "$", ".")
}

// CheckWiringArgs are the inputs of CheckWiring.
type CheckWiringArgs struct {
	Result   *Result
	Manifest *Manifest
	// Facts are witness boots: of a reference configuration (by its
	// name), or of another configuration booted in Base's directory and
	// environment with its own arguments.
	Facts []string
	// Bin is the built binary; empty evaluates in this process.
	Bin  string
	Base string
}

// CheckWiring runs the wiring check for each facts file, starting the
// Go side exactly as the witness started Spring: the configuration's
// working directory, its environment and nothing else of the caller's
// but PATH, HOME and TMPDIR, and the recorded arguments (second review,
// finding 3). It returns why the check failed, or "": a difference; a
// reference configuration refused; or a configuration refused although
// the build's own region check accepts it.
func CheckWiring(a *CheckWiringArgs) ([]WiringCase, string, error) {
	res, m := a.Result, a.Manifest
	st := res.State
	ix := st.Analysis.Ix
	if a.Bin != "" {
		out, err := child.Command(a.Bin, "--jago.identity").Output()
		if err != nil {
			return nil, "", fmt.Errorf("%s --jago.identity: %w", a.Bin, err)
		}
		if got := strings.TrimSpace(string(out)); got != res.Identity {
			return nil, "", fmt.Errorf("%s is build %s, not the build of this manifest (%s)", a.Bin, got, res.Identity)
		}
	}
	resources := fstest.MapFS{}
	for p, data := range st.App.Resources {
		if !strings.HasPrefix(p, "BOOT-INF/") && p != "META-INF/MANIFEST.MF" {
			resources[p] = &fstest.MapFile{Data: data}
		}
	}
	byName := map[string]ReferenceConfig{}
	for _, rc := range m.ReferenceConfigs {
		byName[rc.Name] = rc
	}
	var base *ReferenceConfig
	switch {
	case a.Base != "":
		rc, ok := byName[a.Base]
		if !ok {
			return nil, "", fmt.Errorf("-base %s is not a reference configuration", a.Base)
		}
		base = &rc
	case len(m.ReferenceConfigs) == 1:
		base = &m.ReferenceConfigs[0]
	}
	empty, err := os.MkdirTemp("", "jago-wiringcheck-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(empty)
	var cases []WiringCase
	var failures []string
	for _, path := range a.Facts {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", err
		}
		f := &witness.Facts{}
		if err := json.Unmarshal(data, f); err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
		rc, reference := byName[f.Config]
		if !reference {
			if base == nil {
				return nil, "", fmt.Errorf("%s records configuration %q, which is not a reference configuration; name the one it was booted in with -base", path, f.Config)
			}
			rc = *base
		}
		if f.Args == nil {
			return nil, "", fmt.Errorf("%s records no arguments: record it again with jago witness", path)
		}
		dir := empty
		if rc.Dir != "" {
			dir = m.Path(rc.Dir)
		}
		environ := []string{}
		for _, k := range []string{"PATH", "HOME", "TMPDIR"} {
			if v, ok := os.LookupEnv(k); ok {
				environ = append(environ, k+"="+v)
			}
		}
		var cfgEnv []string
		for _, k := range sortedKeys(rc.Env) {
			cfgEnv = append(cfgEnv, k+"="+os.ExpandEnv(rc.Env[k]))
		}
		environ = append(environ, cfgEnv...)
		c := WiringCase{Facts: path, Args: f.Args}
		// What the build's own region check says of this configuration.
		expected := ""
		if env, err := config.Load(&config.Args{Dir: dir, Classpath: fs.FS(resources), Environ: cfgEnv, Args: f.Args}); err != nil {
			expected = err.Error()
		} else {
			var rows []BeanRow
			rows, expected = InProcessBeans(res, env, f)
			if a.Bin == "" {
				c.Source = "in-process evaluation (a convenience; the binary's --jago.beans is the form that counts; conditions a pack implements in Go answered by these facts)"
				c.Refused = expected
				c.Go = len(rows)
				if expected == "" {
					CompareBeans(&c, ix, st.Model, res.Wiring, f, rows)
				}
			}
		}
		if a.Bin != "" {
			c.Source = "binary --jago.beans"
			cmd := child.Command(a.Bin, append(append([]string{}, f.Args...), "--jago.beans")...)
			cmd.Env = environ
			cmd.Dir = dir
			var stderr strings.Builder
			cmd.Stderr = &stderr
			outp, err := cmd.Output()
			if err != nil {
				c.Refused = strings.TrimSpace(stderr.String())
				for _, line := range strings.Split(c.Refused, "\n") {
					if strings.Contains(line, "refusing to start") {
						c.Refused = strings.TrimSpace(line)
					}
				}
				if c.Refused == "" {
					c.Refused = err.Error()
				}
			}
			var rows []BeanRow
			for _, line := range strings.Split(strings.TrimRight(string(outp), "\n"), "\n") {
				parts := strings.Split(line, "\t")
				if len(parts) < 2 {
					continue
				}
				r := BeanRow{Name: parts[0], Type: parts[1]}
				if len(parts) > 2 {
					r.Factory = parts[2]
				}
				if len(parts) > 3 {
					r.Concrete = parts[3]
				}
				rows = append(rows, r)
			}
			if c.Refused == "" {
				CompareBeans(&c, ix, st.Model, res.Wiring, f, rows)
			}
		}
		switch {
		case c.Refused != "" && reference:
			c.Verdict = "refused-reference"
			failures = append(failures, fmt.Sprintf("%s: the reference configuration %q was refused: %s", path, rc.Name, c.Refused))
		case c.Refused != "" && expected == "":
			c.Verdict = "refused-inside-region"
			failures = append(failures, fmt.Sprintf("%s: refused, although the build's region accepts the configuration: %s", path, c.Refused))
		case c.Refused != "":
			c.Verdict = "refused"
		case c.Verdict == "differs":
			failures = append(failures, fmt.Sprintf("%s: %d differences", path, len(c.Differences)))
		}
		cases = append(cases, c)
	}
	return cases, strings.Join(failures, "; "), nil
}
