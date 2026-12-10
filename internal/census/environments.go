// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/wiring"
)

// This file answers the second half of target T7's third criterion:
// how often two environments of one service need different code.
//
// For each unordered pair of a service's reference configurations it
// builds the two Environments with rt/config from the configuration
// files packaged in the jar, evaluates every bean candidate under each
// with wiring.EvaluateOpen (the evaluation the generator uses, extended
// to guards that cannot be answered), and classifies the candidate:
//
//   - same: registered under both or under neither;
//   - different: registered under one and not the other;
//   - undecided: under at least one of the two, a guard cannot be
//     answered statically (a custom condition with no implementation, a
//     guard over beans that depends on another undecided candidate, a
//     property whose placeholder cannot be resolved).
//
// An operation needs different code in the two environments when a
// bean it reaches is wired differently.
//
// How a reference configuration becomes an Environment (the rule):
//
//  1. Every file it lists must be a packaged application configuration
//     file: under src/main/resources in the checkout, present in the
//     jar, directly in the class path root or its config/ directory, and
//     named application.{properties,yml,yaml} or
//     application-<profile>.{properties,yml,yaml}. A configuration that
//     lists no file, or a file that is not one of these (an SQL schema, a
//     file of the unpacked distribution), cannot be built and the pair is
//     not measured; the reason is recorded.
//  2. The profiles it implies are the <profile> parts of the file names.
//     The base application file always loads, listed or not, as it does
//     for a running application.
//  3. The Environment is loaded from the jar's configuration with no
//     command line, no environment variables and no working directory.
//     If the profiles the files imply are all active already (the base
//     file's own spring.profiles.active, or spring.profiles.include and
//     the groups, selects them), that is the Environment. Otherwise they
//     are set as spring.profiles.active on the command line, which
//     replaces whatever the base file selected, as it does on a real run;
//     spring.profiles.include, .group and .default then act as they do in
//     Boot because rt/config is a port of Boot's loading.
//
// The profile set comes from the files alone. Where a reference
// configuration also needs a profile that no listed file names (the
// jdbc profile of PetClinic REST's postgres-jdbc, named only in the
// corpus's boot command and note), the Environment is built without it
// and the comparison says so in its profiles, not by guessing.

// EnvConfig is how one reference configuration was read.
type EnvConfig struct {
	Name  string   `json:"name"`
	Files []string `json:"files,omitempty"`
	// ProfilesFromFiles are the profiles the file names imply.
	ProfilesFromFiles []string `json:"profiles_from_files"`
	// ActiveProfiles are the profiles the Environment ended with.
	ActiveProfiles []string `json:"active_profiles,omitempty"`
	// Activation says how the profiles came to be active.
	Activation string `json:"activation,omitempty"`
	// NotMeasured is why this configuration could not be built.
	NotMeasured string `json:"not_measured,omitempty"`
}

// Split counts candidates by who defines them.
type Split struct {
	Application int `json:"application"`
	Library     int `json:"library"`
}

// Total is the sum of both.
func (s Split) Total() int { return s.Application + s.Library }

// EnvPair is the comparison of two reference configurations.
type EnvPair struct {
	A string `json:"a"`
	B string `json:"b"`
	// NotMeasured is why the pair could not be compared, naming the
	// configuration at fault.
	NotMeasured string `json:"not_measured,omitempty"`

	Candidates int   `json:"candidates"`
	Same       Split `json:"same"`
	Different  Split `json:"different"`
	Undecided  Split `json:"undecided"`

	// Operations is the service's operation count; the others are the
	// operations whose closure reaches a candidate that is different
	// (any, and only the application's own) or undecided.
	Operations                     int `json:"operations"`
	OperationsDifferent            int `json:"operations_reaching_different"`
	OperationsDifferentApplication int `json:"operations_reaching_different_application"`
	OperationsUndecided            int `json:"operations_reaching_undecided"`

	// Causes are the configuration keys and profile names whose
	// difference changes a candidate's outcome, each with the candidates
	// it changes (a candidate with two causes counts under both).
	Causes map[string]int `json:"causes,omitempty"`
	// Differences lists every different candidate.
	Differences []EnvDifference `json:"differences,omitempty"`
	// DifferentThroughBeans counts different candidates whose only
	// failing guard is over beans: they follow from another difference.
	DifferentThroughBeans int `json:"different_through_beans,omitempty"`
	// UndecidedBecause counts undecided candidates by what could not be
	// answered.
	UndecidedBecause map[string]int `json:"undecided_because,omitempty"`
}

// EnvDifference is one candidate that is registered under one of the
// two configurations and not the other.
type EnvDifference struct {
	// Bean is the bean name and Source the class, or class#method, that
	// declares the candidate.
	Bean   string `json:"bean"`
	Source string `json:"source"`
	// Application is set for a candidate the application's own classes
	// define.
	Application bool `json:"application"`
	// RegisteredIn names the configuration that registers it.
	RegisteredIn string `json:"registered_in"`
	// Because names the keys and profiles whose difference decides it;
	// empty when the failing guard is over beans or the bean name.
	Because []string `json:"because,omitempty"`
	// Operations is how many of the service's operations reach it.
	Operations int `json:"operations"`
}

// Environments is the comparison of a service's reference
// configurations.
type Environments struct {
	Configurations []EnvConfig `json:"configurations"`
	Pairs          []EnvPair   `json:"pairs"`
}

// envMeasure holds one service's comparison while its operations are
// analysed.
type envMeasure struct {
	app   *appjar.App
	cands []*wiring.Candidate
	cfgs  []*EnvConfig
	// all holds every pair, in order; pairs those that were compared.
	all   []*EnvPair
	pairs []*pairWork
	reach [][]int // by operation: the relevant candidates its closure reaches
	rel   []int
}

type pairWork struct {
	pair      *EnvPair
	different map[int]bool
	undecided map[int]bool
	appCand   map[int]bool
	diffs     map[int]*EnvDifference
	order     []int     // the different candidates, in candidate order
	names     [2]string // the two configurations' names, for RegisteredIn
}

var configFileName = regexp.MustCompile(`^application(?:-([^/]+))?\.(properties|yml|yaml)$`)

// resourcesRoot is the directory a build tool packages as the class
// path root.
const resourcesRoot = "src/main/resources/"

// newEnvMeasure compares a service's reference configurations. It
// returns nil when the service has fewer than two.
func newEnvMeasure(app *appjar.App, u *spring.Universe, refs []ReferenceConfig, ops int) *envMeasure {
	if len(refs) < 2 {
		return nil
	}
	m := &envMeasure{app: app, cands: u.Candidates}
	emptyDir, err := os.MkdirTemp("", "jago-census-nodir-")
	if err != nil {
		emptyDir = ""
	} else {
		defer os.RemoveAll(emptyDir)
	}
	resources := fstest.MapFS{}
	for p, data := range app.Resources {
		if strings.HasPrefix(p, "BOOT-INF/") || p == "META-INF/MANIFEST.MF" {
			continue
		}
		resources[p] = &fstest.MapFile{Data: data}
	}

	type built struct {
		cfg    *EnvConfig
		env    *config.Environment
		traces []wiring.OpenTrace
	}
	var all []*built
	for _, rc := range refs {
		cfg := &EnvConfig{Name: rc.Name, Files: rc.Files, ProfilesFromFiles: []string{}}
		b := &built{cfg: cfg}
		if emptyDir == "" {
			cfg.NotMeasured = "no scratch directory could be made for loading the configuration"
		} else {
			b.env = loadReference(app, resources, emptyDir, cfg)
		}
		if b.env != nil {
			ctx := &wiring.Context{Env: b.env, WebApplication: u.WebApplication, Conditions: wiring.Builtin(), Gates: u.Gates}
			b.traces = ctx.EvaluateOpen(u.Candidates)
		}
		m.cfgs = append(m.cfgs, cfg)
		all = append(all, b)
	}

	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			a, b := all[i], all[j]
			p := &EnvPair{A: a.cfg.Name, B: b.cfg.Name, Operations: ops}
			m.all = append(m.all, p)
			if a.env == nil || b.env == nil {
				var why []string
				for _, x := range []*built{a, b} {
					if x.env == nil {
						why = append(why, fmt.Sprintf("configuration %s: %s", x.cfg.Name, x.cfg.NotMeasured))
					}
				}
				p.NotMeasured = strings.Join(why, "; ")
				continue
			}
			w := &pairWork{pair: p, different: map[int]bool{}, undecided: map[int]bool{}, appCand: map[int]bool{}, diffs: map[int]*EnvDifference{}, names: [2]string{a.cfg.Name, b.cfg.Name}}
			m.classify(w, a.env, b.env, a.traces, b.traces)
			m.pairs = append(m.pairs, w)
		}
	}
	// The candidates an operation must be checked against.
	seen := map[int]bool{}
	for _, w := range m.pairs {
		for c := range w.different {
			seen[c] = true
		}
		for c := range w.undecided {
			seen[c] = true
		}
	}
	for c := range seen {
		m.rel = append(m.rel, c)
	}
	sort.Ints(m.rel)
	m.reach = make([][]int, ops)
	return m
}

// loadReference builds the Environment of one reference configuration,
// or sets cfg.NotMeasured and returns nil.
func loadReference(app *appjar.App, resources fs.FS, dir string, cfg *EnvConfig) *config.Environment {
	if len(cfg.Files) == 0 {
		cfg.NotMeasured = "the corpus lists no configuration file for it"
		return nil
	}
	var profiles []string
	for _, f := range cfg.Files {
		i := strings.LastIndex(f, resourcesRoot)
		if i < 0 {
			cfg.NotMeasured = fmt.Sprintf("%s is not under %s, so it is not a packaged application configuration file", f, strings.TrimSuffix(resourcesRoot, "/"))
			return nil
		}
		rel := f[i+len(resourcesRoot):]
		if _, ok := app.Resources[rel]; !ok {
			cfg.NotMeasured = fmt.Sprintf("%s is absent from the jar (looked for %s)", f, rel)
			return nil
		}
		if d := path.Dir(rel); d != "." && d != "config" {
			cfg.NotMeasured = fmt.Sprintf("%s is packaged under %s/, which Spring Boot does not search for application files", f, d)
			return nil
		}
		match := configFileName.FindStringSubmatch(path.Base(rel))
		if match == nil {
			cfg.NotMeasured = fmt.Sprintf("%s is not named application.* or application-<profile>.*", f)
			return nil
		}
		if match[1] != "" {
			profiles = append(profiles, match[1])
		}
	}
	profiles = dedupeSorted(profiles)
	cfg.ProfilesFromFiles = append([]string{}, profiles...)
	if cfg.ProfilesFromFiles == nil {
		cfg.ProfilesFromFiles = []string{}
	}
	load := func(args []string) (env *config.Environment, err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		return config.Load(&config.Args{Dir: dir, Classpath: resources, Args: args})
	}
	env, err := load(nil)
	if err != nil {
		cfg.NotMeasured = "rt/config refuses the configuration: " + err.Error()
		return nil
	}
	active := env.ActiveProfiles()
	switch {
	case len(profiles) == 0:
		cfg.Activation = "no profile file listed: the configuration as it loads"
	case containsAll(active, profiles):
		cfg.Activation = "the configuration's own profile selection already activates them"
	default:
		replaced := strings.Join(active, ",")
		env, err = load([]string{"--spring.profiles.active=" + strings.Join(profiles, ",")})
		if err != nil {
			cfg.NotMeasured = "rt/config refuses the configuration with the profiles set: " + err.Error()
			return nil
		}
		cfg.Activation = "set as spring.profiles.active on the command line"
		if replaced != "" {
			cfg.Activation += " (replacing " + replaced + ")"
		}
	}
	cfg.ActiveProfiles = env.ActiveProfiles()
	if len(cfg.ActiveProfiles) == 0 {
		cfg.ActiveProfiles = env.DefaultProfiles()
	}
	return env
}

func containsAll(have, want []string) bool {
	set := map[string]bool{}
	for _, h := range have {
		set[h] = true
	}
	for _, w := range want {
		if !set[w] {
			return false
		}
	}
	return true
}

func dedupeSorted(in []string) []string {
	sort.Strings(in)
	var out []string
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}

// isApplication reports whether the application's own classes define
// the candidate.
func (m *envMeasure) isApplication(c *wiring.Candidate) bool {
	e, ok := m.app.Classes[strings.SplitN(c.Source, "#", 2)[0]]
	return ok && e.Origin == appjar.OriginApp
}

// classify compares the two evaluations of every candidate.
func (m *envMeasure) classify(w *pairWork, ea, eb *config.Environment, ta, tb []wiring.OpenTrace) {
	p := w.pair
	p.Causes = map[string]int{}
	p.UndecidedBecause = map[string]int{}
	effA, effB := effectiveProfiles(ea), effectiveProfiles(eb)
	add := func(s *Split, app bool) {
		if app {
			s.Application++
		} else {
			s.Library++
		}
	}
	for i, c := range m.cands {
		app := m.isApplication(c)
		x, y := ta[i], tb[i]
		p.Candidates++
		switch {
		case x.Outcome == wiring.Undecided || y.Outcome == wiring.Undecided:
			add(&p.Undecided, app)
			w.undecided[i] = true
			t := x
			if t.Outcome != wiring.Undecided {
				t = y
			}
			p.UndecidedBecause[undecidedReason(t)]++
		case x.Outcome == y.Outcome:
			add(&p.Same, app)
		default:
			add(&p.Different, app)
			w.different[i] = true
			if app {
				w.appCand[i] = true
			}
			absent := x
			if y.Outcome == wiring.Absent {
				absent = y
			}
			causes := causeNames(absent.Failed, ea, eb, effA, effB)
			in := w.names[0]
			if x.Outcome != wiring.Registered {
				in = w.names[1]
			}
			d := &EnvDifference{Bean: c.Name, Source: c.Source, Application: app, RegisteredIn: in, Because: causes}
			w.diffs[i] = d
			w.order = append(w.order, i)
			if len(causes) == 0 {
				p.DifferentThroughBeans++
			}
			for _, k := range causes {
				p.Causes[k]++
			}
		}
	}
	if len(p.Causes) == 0 {
		p.Causes = nil
	}
	if len(p.UndecidedBecause) == 0 {
		p.UndecidedBecause = nil
	}
}

func undecidedReason(t wiring.OpenTrace) string {
	switch {
	case t.Unanswered != nil && t.Unanswered.Kind == wiring.Custom && strings.Contains(t.Why, "no implementation"):
		return "condition " + strings.ReplaceAll(t.Unanswered.Class, "/", ".") + " has no implementation"
	case t.Unanswered != nil && strings.Contains(t.Why, "reads beans"):
		return "a condition reads beans that an undecided candidate may provide"
	case t.Unanswered != nil && (t.Unanswered.Kind == wiring.OnBean || t.Unanswered.Kind == wiring.OnMissingBean || t.Unanswered.Kind == wiring.OnSingleCandidate):
		return "a guard over beans depends on an undecided candidate"
	case strings.Contains(t.Why, "same name"):
		return "an undecided earlier candidate has the same name"
	case t.Unanswered != nil && t.Unanswered.Kind == wiring.OnGate:
		return "the configuration class's gate depends on an undecided candidate"
	}
	return "a guard could not be answered: " + t.Why
}

func effectiveProfiles(e *config.Environment) map[string]bool {
	set := map[string]bool{}
	list := e.ActiveProfiles()
	if len(list) == 0 {
		list = e.DefaultProfiles()
	}
	for _, p := range list {
		set[p] = true
	}
	return set
}

// safeGet reads a property, treating a read that panics (an
// unresolvable placeholder) as a distinct state.
func safeGet(e *config.Environment, key string) (val string, present bool, broken bool) {
	defer func() {
		if r := recover(); r != nil {
			broken = true
		}
	}()
	val, present = e.Get(key)
	return
}

// causeNames names what differs between the two environments in the
// guard that failed under one of them: the configuration keys whose
// values differ, or the profile names whose activity differs. A guard
// over beans has none: its difference follows from another.
func causeNames(g *wiring.Guard, ea, eb *config.Environment, effA, effB map[string]bool) []string {
	if g == nil {
		return nil
	}
	switch g.Kind {
	case wiring.OnProperty:
		prefix := g.Prefix
		if prefix != "" && !strings.HasSuffix(prefix, ".") {
			prefix += "."
		}
		var all, differing []string
		for _, n := range g.Names {
			k := prefix + n
			all = append(all, k)
			va, pa, ba := safeGet(ea, k)
			vb, pb, bb := safeGet(eb, k)
			if va != vb || pa != pb || ba != bb {
				differing = append(differing, k)
			}
		}
		if len(differing) > 0 {
			return differing
		}
		return all
	case wiring.OnProfile:
		var all, differing []string
		for _, expr := range g.Profiles {
			for _, tok := range strings.FieldsFunc(expr, func(r rune) bool { return strings.ContainsRune("()&|! \t", r) }) {
				name := "profile " + tok
				all = append(all, name)
				if effA[tok] != effB[tok] {
					differing = append(differing, name)
				}
			}
		}
		if len(differing) > 0 {
			return dedupeSorted(differing)
		}
		return dedupeSorted(all)
	case wiring.OnWebApplication, wiring.OnNotWebApplication:
		return []string{"spring.main.web-application-type"}
	case wiring.OnThreading:
		return []string{"spring.threads.virtual.enabled"}
	case wiring.Custom:
		if g.Class == "jago/NotExcluded" {
			return []string{"spring.autoconfigure.exclude"}
		}
	}
	return nil
}

// addOperation records which of the candidates that differ or are
// undecided the closure of operation i reaches. It is safe to call
// concurrently for different i.
//
// A closure reaches a candidate when it holds the class the candidate
// is declared as, or, for a bean method, the bean method itself. A call
// through an interface reaches the beans of every implementation the
// closure follows. A bean that code reaches only through a framework
// type (a DataSource it asks Spring for) is not reached: the closure
// holds no class for it.
func (m *envMeasure) addOperation(i int, res *closure.Result) {
	if m == nil || len(m.rel) == 0 {
		return
	}
	hasClass := func(c string) bool {
		k := sort.SearchStrings(res.Classes, c)
		return k < len(res.Classes) && res.Classes[k] == c
	}
	hasMethod := func(class, method string) bool {
		prefix := class + "." + method + "("
		k := sort.SearchStrings(res.Methods, prefix)
		return k < len(res.Methods) && strings.HasPrefix(res.Methods[k], prefix)
	}
	var reached []int
	for _, ci := range m.rel {
		c := m.cands[ci]
		if c.Presence {
			continue
		}
		class, method, isMethod := strings.Cut(c.Source, "#")
		hit := hasClass(c.Type)
		if !hit {
			if isMethod {
				hit = hasMethod(class, method)
			} else {
				hit = hasClass(class)
			}
		}
		if hit {
			reached = append(reached, ci)
		}
	}
	m.reach[i] = reached
}

// finish tallies the operations that reach what differs.
func (m *envMeasure) finish() *Environments {
	if m == nil {
		return nil
	}
	for _, w := range m.pairs {
		for _, reached := range m.reach {
			var diff, diffApp, undec bool
			for _, ci := range reached {
				if d := w.diffs[ci]; d != nil {
					d.Operations++
				}
				diff = diff || w.different[ci]
				diffApp = diffApp || w.appCand[ci]
				undec = undec || w.undecided[ci]
			}
			if diff {
				w.pair.OperationsDifferent++
			}
			if diffApp {
				w.pair.OperationsDifferentApplication++
			}
			if undec {
				w.pair.OperationsUndecided++
			}
		}
	}
	out := &Environments{}
	for _, c := range m.cfgs {
		out.Configurations = append(out.Configurations, *c)
	}
	for _, w := range m.pairs {
		for _, ci := range w.order {
			w.pair.Differences = append(w.pair.Differences, *w.diffs[ci])
		}
	}
	for _, p := range m.all {
		out.Pairs = append(out.Pairs, *p)
	}
	return out
}
