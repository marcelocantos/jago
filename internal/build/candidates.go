// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/wiring"
)

// FactsEnv answers guards from a witness boot's resolved properties
// and active profiles.
type FactsEnv struct{ F *witness.Facts }

// Get returns a property as the witness resolved it, with relaxed
// binding of the name.
func (e FactsEnv) Get(key string) (string, bool) {
	if v, ok := e.F.Properties[key]; ok {
		return v, true
	}
	want := canonicalKey(key)
	for k, v := range e.F.Properties {
		if canonicalKey(k) == want {
			return v, true
		}
	}
	return "", false
}

// AcceptsProfiles evaluates a profile expression against the boot's
// active profiles.
func (e FactsEnv) AcceptsProfiles(expr string) bool {
	expr = strings.TrimSpace(expr)
	neg := strings.HasPrefix(expr, "!")
	name := strings.TrimPrefix(expr, "!")
	profiles := e.F.Profiles
	if len(profiles) == 0 {
		profiles = []string{"default"}
	}
	active := false
	for _, p := range profiles {
		active = active || p == name
	}
	return active != neg
}

// processorTypes are the types whose beans take part in the definition
// phase or in every request: an active bean of one is a participant.
var processorTypes = []string{
	"org/springframework/beans/factory/config/BeanFactoryPostProcessor",
	"org/springframework/beans/factory/support/BeanDefinitionRegistryPostProcessor",
	"org/springframework/boot/web/servlet/ServletContextInitializer",
	"jakarta/servlet/Filter",
	"javax/servlet/Filter",
	// A bean post-processor can wrap or replace any bean; a factory
	// bean registers its product, not itself; a smart initialising
	// singleton runs code once every singleton exists (second review,
	// finding 1).
	"org/springframework/beans/factory/config/BeanPostProcessor",
	"org/springframework/beans/factory/FactoryBean",
	"org/springframework/beans/factory/SmartInitializingSingleton",
}

// Participant is one definition-phase participant active under a
// configuration.
type Participant struct {
	Class  string `json:"class"`
	Kind   string `json:"kind"`
	Source string `json:"imported_by,omitempty"`
	Bean   string `json:"bean,omitempty"`
	// Modelled is set when packs/participants.yaml covers it.
	Modelled bool   `json:"modelled"`
	Why      string `json:"why,omitempty"`
	// Can says what a participant of its kind can do.
	Can string `json:"can"`
	// unlessAdvised: modelled only while no converted operation's
	// wiring proxies a method (packs.Processor.UnlessAdvised).
	unlessAdvised bool
}

// CandidateReport compares the statically read bean candidates with
// what Spring registered in one witness boot.
type CandidateReport struct {
	Candidates   int               `json:"candidates"`
	SpringBeans  int               `json:"spring_beans"`
	Both         int               `json:"registered_by_both"`
	JagoOnly     []string          `json:"registered_by_jago_only"`
	DeniedByJago map[string]string `json:"registered_by_spring_denied_by_a_jago_guard"`
	// Undecided are Spring's beans a jago guard over beans denied while
	// an unmodelled participant was active: the static universe may
	// lack the bean the guard looks for, so the guard was answered by
	// the witness.
	Undecided    map[string]string `json:"answered_by_the_witness_unmodelled_participant_active"`
	NoCandidate  []string          `json:"registered_by_spring_no_candidate"`
	Participants []Participant     `json:"active_participants"`
}

// participantCan says what a participant of a kind can do, for a
// question.
func participantCan(kind string) string {
	switch kind {
	case "registrar":
		return "registers bean definitions in code: any bean, a servlet filter included, under any name"
	case "selector", "deferred-selector":
		return "chooses configuration classes in code: any bean they declare may be registered"
	case "processor":
		return "post-processes bean definitions or the bean factory, or acts on every request (a filter or servlet context initialiser)"
	}
	return "takes part in the definition phase"
}

// Probe evaluates the candidate universe of a jar under a witness boot's
// configuration and returns the registered candidates, the active
// participants and the guards answered by the witness. Conditions
// without a Go implementation are answered from Spring's own report
// (or whether their source's bean was registered).
func Probe(ix *spring.Index, u *spring.Universe, env wiring.Env, f *witness.Facts) ([]wiring.Trace, []Participant, map[string]string, error) {
	// The participants' gates are evaluated by probe candidates at the
	// end of the list, so every bean registered before is visible.
	cands := append([]*wiring.Candidate{}, u.Candidates...)
	for i, d := range u.Dynamic {
		cands = append(cands, &wiring.Candidate{Name: fmt.Sprintf("jago/probe#%d", i), Type: d.Class, Types: []string{d.Class}, Source: "jago/probe", Guards: d.Guards})
	}
	ctx := &wiring.Context{Env: env, WebApplication: u.WebApplication, Conditions: wildcard(u, witnessAnswer(f, nil)), Gates: u.Gates}
	traces, err := ctx.Evaluate(cands)
	if err != nil {
		return nil, nil, nil, err
	}
	var parts []Participant
	unmodelled := false
	seen := map[string]bool{}
	for i, d := range u.Dynamic {
		if !traces[len(u.Candidates)+i].Registered || seen[d.Class+" "+d.Source] {
			continue
		}
		seen[d.Class+" "+d.Source] = true
		parts = append(parts, Participant{Class: d.Class, Kind: d.Kind, Source: d.Source, Modelled: d.Modelled, Why: d.Why, Can: participantCan(d.Kind)})
		unmodelled = unmodelled || !d.Modelled
	}
	traces = traces[:len(u.Candidates)]
	// Active processor beans.
	for _, t := range traces {
		if !t.Registered || t.Candidate.Source == "jago/context" {
			continue
		}
		for _, pt := range processorTypes {
			if !ix.IsA(t.Candidate.Type, pt) {
				continue
			}
			p := Participant{Class: t.Candidate.Type, Kind: "processor", Bean: t.Candidate.Name, Source: t.Candidate.Source, Can: participantCan("processor")}
			if ix.Participants != nil {
				if proc := modelledProcessor(ix, ix.Participants, t.Candidate); proc != nil {
					if why := processorReach(ix, proc); why != "" {
						p.Why = "modelled, but " + why
					} else {
						p.Modelled, p.Why = true, proc.Effect+"; "+proc.Covered
						p.unlessAdvised = proc.UnlessAdvised
					}
				}
			}
			if !p.Modelled && p.Why == "" {
				p.Why = "not modelled in packs/participants.yaml"
			}
			parts = append(parts, p)
			break
		}
	}
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].Class+parts[i].Bean < parts[j].Class+parts[j].Bean })
	undecided := map[string]string{}
	if unmodelled {
		// Again, with every guard over beans that the static universe
		// denies answered by the witness when Spring registered the
		// candidate: an unmodelled participant may have registered the
		// bean the guard looks for.
		ctx.BeanOracle = func(cand *wiring.Candidate, g *wiring.Guard, static bool) (bool, bool) {
			if static || !springRegistered(f, cand) {
				return false, false
			}
			undecided[cand.Name] = fmt.Sprintf("%s: %s denied statically; Spring registered the bean, so the witness answers", cand.Source, g.Why)
			return true, true
		}
		traces, err = ctx.Evaluate(u.Candidates)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	return traces, parts, undecided, nil
}

// modelledProcessor finds the processor entry for a candidate: by the
// bean method or class that declares it, then by its type or a
// supertype.
func modelledProcessor(ix *spring.Index, p *packs.Participants, c *wiring.Candidate) *packs.Processor {
	if proc := p.Processors[c.Source]; proc != nil {
		return proc
	}
	typ := c.Type
	if proc := p.Processors[typ]; proc != nil {
		return proc
	}
	for _, s := range ix.Supers(typ) {
		if proc := p.Processors[s]; proc != nil {
			return proc
		}
	}
	return nil
}

// springRegistered reports whether the witness saw a candidate's bean:
// the name registered by the candidate's own source (for a bean method,
// the same method on the same configuration class).
func springRegistered(f *witness.Facts, c *wiring.Candidate) bool {
	b, ok := f.Beans[c.Name]
	if !ok {
		return false
	}
	class, method, isMethod := strings.Cut(c.Source, "#")
	dotted := strings.ReplaceAll(class, "/", ".")
	if !isMethod {
		return b.FactoryMethod == "" && (stripCGLIB(b.Type) == dotted || stripCGLIB(b.DefinitionClass) == dotted || c.Type != class)
	}
	if b.FactoryMethod != method {
		return false
	}
	owner := b.DefinitionClass
	if fb, ok := f.Beans[b.FactoryBean]; ok && b.FactoryBean != "" {
		owner = fb.Type
		if owner == "" {
			owner = fb.DefinitionClass
		}
	}
	return stripCGLIB(owner) == dotted
}

func stripCGLIB(s string) string {
	if i := strings.Index(s, "$$"); i >= 0 {
		return s[:i]
	}
	return s
}

// CompareCandidates evaluates a jar's candidate universe, with the
// participants packs model, under a witness boot and compares the
// registered beans with Spring's.
func CompareCandidates(app *appjar.App, parts *packs.Participants, f *witness.Facts) (*CandidateReport, error) {
	ix := &spring.Index{App: app, Participants: parts}
	u := ix.Candidates()
	traces, active, undecided, err := Probe(ix, u, FactsEnv{f}, f)
	if err != nil {
		return nil, err
	}
	rep := &CandidateReport{Candidates: len(u.Candidates), SpringBeans: len(f.Beans), DeniedByJago: map[string]string{}, Undecided: map[string]string{}, Participants: active, JagoOnly: []string{}, NoCandidate: []string{}}
	registered := map[string]bool{}
	denied := map[string]string{}
	for _, t := range traces {
		switch {
		case t.Registered:
			registered[t.Candidate.Name] = true
		case t.Failed != nil:
			if _, ok := denied[t.Candidate.Name]; !ok {
				denied[t.Candidate.Name] = t.Candidate.Source + ": " + t.Failed.Kind + " " + strings.ReplaceAll(t.Failed.Class, "/", ".") + " " + t.Failed.Why
			}
		default:
			if _, ok := denied[t.Candidate.Name]; !ok {
				denied[t.Candidate.Name] = t.Candidate.Source + ": duplicate name"
			}
		}
	}
	known := map[string]bool{}
	for _, c := range u.Candidates {
		known[c.Name] = true
	}
	for name := range f.Beans {
		switch {
		case registered[name]:
			rep.Both++
			if why, ok := undecided[name]; ok {
				rep.Undecided[name] = why
			}
		case known[name]:
			rep.DeniedByJago[name] = denied[name]
		default:
			rep.NoCandidate = append(rep.NoCandidate, name)
		}
	}
	for name := range registered {
		if _, ok := f.Beans[name]; !ok {
			rep.JagoOnly = append(rep.JagoOnly, name)
		}
	}
	sort.Strings(rep.JagoOnly)
	sort.Strings(rep.NoCandidate)
	return rep, nil
}

// processorReach says which application class makes a modelled
// processor act beyond what its entry covers, or "".
func processorReach(ix *spring.Index, proc *packs.Processor) string {
	for _, n := range ix.App.AppClasses() {
		e := ix.App.Classes[n]
		for _, a := range proc.UnlessAppAnnotated {
			ann := a[strings.LastIndexByte(a, '/')+1:]
			if ix.Has(e.Class.Annotations, a) && !(proc.WebHandlersCovered && webHandlerType(ix, n)) {
				return strings.ReplaceAll(n, "/", ".") + " is annotated @" + ann
			}
			// A method carrying it is the processor's business too.
			for _, m := range e.Class.Methods {
				if ix.Has(m.Annotations, a) {
					return fmt.Sprintf("%s.%s is annotated @%s", strings.ReplaceAll(n, "/", "."), m.Name, ann)
				}
			}
		}
		for _, t := range proc.UnlessAppImplements {
			if n != t && ix.IsA(n, t) {
				return strings.ReplaceAll(n, "/", ".") + " is a " + strings.ReplaceAll(t, "/", ".")
			}
		}
		for _, m := range e.Class.Methods {
			if len(proc.UnlessAppBeanType) > 0 && ix.Has(m.Annotations, spring.AnnBean) {
				_, ret := classfile.SplitDescriptor(m.Descriptor)
				if len(ret) > 2 && ret[0] == 'L' {
					for _, t := range proc.UnlessAppBeanType {
						if ix.IsA(ret[1:len(ret)-1], t) {
							return fmt.Sprintf("%s.%s is a bean of type %s", strings.ReplaceAll(n, "/", "."), m.Name, strings.ReplaceAll(t, "/", "."))
						}
					}
				}
			}
			for key, want := range proc.UnlessAppMethodAnnotated {
				i := strings.LastIndexByte(key, '.')
				ann, attr := key[:i], key[i+1:]
				for _, got := range ix.FindAll(m.Annotations, ann) {
					v := got.Attrs[attr]
					if ev, ok := v.(spring.EnumValue); ok {
						v = ev.Name
					}
					if fmt.Sprint(v) == want {
						return fmt.Sprintf("%s.%s has @%s(%s = %s)", strings.ReplaceAll(n, "/", "."), m.Name, ann[strings.LastIndexByte(ann, '/')+1:], attr, want)
					}
				}
			}
		}
	}
	return ""
}

// webHandlerType reports whether an application class is a controller,
// or an interface that every application class implementing it is a
// controller of, or that none implements (the generated OpenAPI
// interfaces of a controller, @Validated or not, are such interfaces).
func webHandlerType(ix *spring.Index, name string) bool {
	const controller = "org/springframework/stereotype/Controller"
	e := ix.App.Classes[name]
	if e == nil {
		return false
	}
	if ix.Has(e.Class.Annotations, controller) {
		return true
	}
	if e.Class.Access&classfile.AccInterface == 0 {
		return false
	}
	for _, n := range ix.App.AppClasses() {
		c := ix.App.Classes[n]
		if n == name || c.Class.Access&classfile.AccInterface != 0 || !ix.IsA(n, name) {
			continue
		}
		if !ix.Has(c.Class.Annotations, controller) {
			return false
		}
	}
	// An interface nothing in the application implements has no bean to
	// proxy (the generated OpenAPI interface of an endpoint the
	// application never wrote a controller for).
	return true
}
