// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package wiring is guarded bean wiring: an ordered list of candidate
// bean definitions, each behind guards over configuration properties
// and over the beans already registered. It is Spring's ahead-of-time
// wiring with the conditions left in, evaluated when the Go binary
// starts (docs/design/principles.md section 4).
package wiring

import (
	"fmt"
	"sort"
	"strings"
)

// Guard kinds.
const (
	OnProperty          = "on-property"
	OnBean              = "on-bean"
	OnMissingBean       = "on-missing-bean"
	OnSingleCandidate   = "on-single-candidate"
	OnProfile           = "profile"
	OnWebApplication    = "on-web-application"
	OnNotWebApplication = "on-not-web-application"
	OnThreading         = "on-threading"
	// OnGate holds when the configuration class that declares or
	// imports the candidate was itself accepted. Spring evaluates a
	// configuration class's conditions once, before any of its beans,
	// and members inherit the result.
	OnGate   = "gate"
	Folded   = "folded"   // decided when the class path was fixed
	Asserted = "asserted" // fixed by an assertion in the decisions file
	Custom   = "custom"   // a condition class; needs a registered implementation
)

// Guard is one condition on a candidate.
type Guard struct {
	Kind string
	// Why is the condition as the application or framework wrote it,
	// for reports and refusals.
	Why string
	// Source is the class, or class#method, the condition is written
	// on.
	Source string

	// OnGate: the configuration class.
	Gate string

	// OnProperty: every name must match.
	Prefix         string
	Names          []string
	HavingValue    string
	MatchIfMissing bool

	// OnBean, OnMissingBean, OnSingleCandidate: bean types (internal
	// class names) and bean names.
	Types     []string
	BeanNames []string

	// OnProfile: profile expressions, any of which may match.
	Profiles []string

	// OnWebApplication: "ANY", "SERVLET" or "REACTIVE". OnThreading:
	// "PLATFORM" or "VIRTUAL".
	Mode string

	// Folded and Asserted.
	Value bool

	// Custom: the condition's class and the attributes of the
	// annotation that carried it.
	Class string
	Attrs map[string]string
}

// Candidate is one bean definition that may be registered.
type Candidate struct {
	// Name is the bean name Spring gives the definition.
	Name string
	// Type is the bean's declared type; Types lists it and everything
	// it is assignable to (internal class names).
	Type  string
	Types []string
	// Source is the class, or class#method, that declares it.
	Source  string
	Primary bool
	// Fallback marks a @Fallback bean.
	Fallback bool
	// Guards are evaluated in order; all must hold.
	Guards []Guard
	// Presence marks a candidate that exists only so guards on other
	// candidates can see it; it is never instantiated by Go.
	Presence bool
}

// Gate is the conditions on one configuration class. It holds when
// the class's own guards hold and, if anything imports it, at least
// one of its importers' gates holds.
type Gate struct {
	Importers []string
	Guards    []Guard
}

// Env is the configuration a guard reads.
type Env interface {
	// Get returns a property the way Spring's Environment does.
	Get(key string) (string, bool)
	// AcceptsProfiles evaluates a @Profile expression.
	AcceptsProfiles(expr string) bool
}

// CustomCondition implements a condition class.
type CustomCondition func(ctx *Context, g *Guard) (bool, error)

// Context is what guards are evaluated against.
type Context struct {
	Env Env
	// WebApplication is the application type deduced from the class
	// path: "SERVLET", "REACTIVE" or "NONE".
	WebApplication string
	// Conditions are the implementations of custom condition classes,
	// by class name.
	Conditions map[string]CustomCondition
	// Gates are the configuration-class gates, by class.
	Gates map[string]*Gate
	// BeanOracle, when set, is consulted for every guard over beans
	// (on-bean, on-missing-bean, on-single-candidate) with the answer
	// the registered candidates give; it returns another answer and
	// true when it decides instead. The build uses it where beans a
	// definition-phase participant registers are not in the candidate
	// list, answering from what the witness observed.
	BeanOracle func(cand *Candidate, g *Guard, static bool) (bool, bool)

	gateResult map[string]bool
	gateBusy   map[string]bool

	registered []*Candidate
	byName     map[string]*Candidate
	// open is set while EvaluateOpen runs.
	open *openState
}

// Trace records how one candidate fared.
type Trace struct {
	Candidate  *Candidate
	Registered bool
	// Failed is the first guard that did not hold.
	Failed *Guard
}

// OpaqueError reports a guard that cannot be evaluated: a custom
// condition with no implementation. The pipeline turns it into a
// question for the decisions file; the binary refuses to start.
type OpaqueError struct {
	Candidate string
	Guard     Guard
}

func (e *OpaqueError) Error() string {
	return fmt.Sprintf("wiring: candidate %s is guarded by condition %s, which has no implementation (%s)", e.Candidate, e.Guard.Class, e.Guard.Why)
}

// Evaluate walks the candidates in order and registers those whose
// guards hold. Guards over beans see only what was registered before
// them, as Spring's do.
func (c *Context) Evaluate(candidates []*Candidate) ([]Trace, error) {
	c.registered = nil
	c.byName = map[string]*Candidate{}
	c.gateResult = map[string]bool{}
	c.gateBusy = map[string]bool{}
	traces := make([]Trace, 0, len(candidates))
	for _, cand := range candidates {
		t := Trace{Candidate: cand, Registered: true}
		for i := range cand.Guards {
			ok, err := c.eval(cand, &cand.Guards[i])
			if err != nil {
				return traces, err
			}
			if !ok {
				t.Registered = false
				t.Failed = &cand.Guards[i]
				break
			}
		}
		if t.Registered {
			if prev, dup := c.byName[cand.Name]; dup {
				// A later definition with the same name overrides only
				// when overriding is allowed; Boot disables it, and the
				// earlier definition stays.
				_ = prev
				t.Registered = false
			} else {
				c.registered = append(c.registered, cand)
				c.byName[cand.Name] = cand
			}
		}
		traces = append(traces, t)
	}
	return traces, nil
}

// Registered returns the names of the registered candidates, sorted.
func (c *Context) Registered() []string {
	out := make([]string, 0, len(c.registered))
	for _, r := range c.registered {
		out = append(out, r.Name)
	}
	sort.Strings(out)
	return out
}

// RegisteredCandidates returns the registered candidates in
// registration order.
func (c *Context) RegisteredCandidates() []*Candidate {
	return append([]*Candidate{}, c.registered...)
}

// Factory names what makes a candidate's bean as the witness reports
// it: "class#method" (dotted) for a bean method, "" for a class
// instantiated by its constructor.
func (c *Candidate) Factory() string {
	class, method, ok := strings.Cut(c.Source, "#")
	if !ok || c.Type == class || strings.HasPrefix(class, "jago/") {
		// A class, or a bean jago's build added (synthetic, or observed
		// by the witness), whose factory is unknown.
		return ""
	}
	return strings.ReplaceAll(class, "/", ".") + "#" + method
}

// OfType returns the registered candidates assignable to a type.
func (c *Context) OfType(typ string) []*Candidate {
	if c.open != nil {
		c.open.noteType(typ)
	}
	var out []*Candidate
	for _, r := range c.registered {
		for _, t := range r.Types {
			if t == typ {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

func (c *Context) eval(cand *Candidate, g *Guard) (bool, error) {
	switch g.Kind {
	case Folded, Asserted:
		return g.Value, nil
	case OnGate:
		return c.gate(cand, g.Gate)
	case OnProperty:
		prefix := g.Prefix
		if prefix != "" && !strings.HasSuffix(prefix, ".") {
			prefix += "."
		}
		for _, n := range g.Names {
			v, ok := c.Env.Get(prefix + n)
			switch {
			case !ok:
				if !g.MatchIfMissing {
					return false, nil
				}
			case g.HavingValue == "":
				if strings.EqualFold(v, "false") {
					return false, nil
				}
			default:
				if !strings.EqualFold(v, g.HavingValue) {
					return false, nil
				}
			}
		}
		return true, nil
	case OnBean, OnMissingBean, OnSingleCandidate:
		v := c.beanGuard(g)
		if c.BeanOracle != nil {
			if w, ok := c.BeanOracle(cand, g, v); ok {
				return w, nil
			}
		}
		return v, nil
	case OnProfile:
		for _, p := range g.Profiles {
			if c.Env.AcceptsProfiles(p) {
				return true, nil
			}
		}
		return false, nil
	case OnWebApplication, OnNotWebApplication:
		web := c.WebApplication
		if v, ok := c.Env.Get("spring.main.web-application-type"); ok {
			web = strings.ToUpper(v)
		}
		is := web != "NONE" && web != "" && (g.Mode == "" || g.Mode == "ANY" || g.Mode == web)
		if g.Kind == OnNotWebApplication {
			return web == "NONE" || web == "", nil
		}
		return is, nil
	case OnThreading:
		v, _ := c.Env.Get("spring.threads.virtual.enabled")
		virtual := strings.EqualFold(v, "true")
		return (g.Mode == "VIRTUAL") == virtual, nil
	case Custom:
		if f := c.Conditions[g.Class]; f != nil {
			return f(c, g)
		}
		return false, &OpaqueError{Candidate: cand.Name, Guard: *g}
	}
	return false, fmt.Errorf("wiring: candidate %s has a guard of unknown kind %q", cand.Name, g.Kind)
}

// gate evaluates a configuration class's gate once and remembers the
// answer, as Spring's tracked condition evaluator does.
func (c *Context) gate(cand *Candidate, name string) (bool, error) {
	if v, ok := c.gateResult[name]; ok {
		return v, nil
	}
	g := c.Gates[name]
	if g == nil {
		return false, fmt.Errorf("wiring: candidate %s refers to gate %s, which is not defined", cand.Name, name)
	}
	if c.gateBusy[name] {
		return false, nil // an import cycle cannot admit itself
	}
	c.gateBusy[name] = true
	defer delete(c.gateBusy, name)
	ok := len(g.Importers) == 0
	for _, imp := range g.Importers {
		v, err := c.gate(cand, imp)
		if err != nil {
			return false, err
		}
		if v {
			ok = true
			break
		}
	}
	if ok {
		for i := range g.Guards {
			v, err := c.eval(cand, &g.Guards[i])
			if err != nil {
				return false, err
			}
			if !v {
				ok = false
				break
			}
		}
	}
	c.gateResult[name] = ok
	return ok, nil
}

// beanGuard evaluates a guard over the beans registered so far.
func (c *Context) beanGuard(g *Guard) bool {
	switch g.Kind {
	case OnBean:
		for _, t := range g.Types {
			if len(c.OfType(t)) == 0 {
				return false
			}
		}
		for _, n := range g.BeanNames {
			if c.byName[n] == nil {
				return false
			}
		}
		return true
	case OnMissingBean:
		for _, t := range g.Types {
			if len(c.OfType(t)) > 0 {
				return false
			}
		}
		for _, n := range g.BeanNames {
			if c.byName[n] != nil {
				return false
			}
		}
		return true
	case OnSingleCandidate:
		for _, t := range g.Types {
			found := c.OfType(t)
			if len(found) == 1 {
				continue
			}
			primaries, regular := 0, 0
			for _, f := range found {
				if f.Primary {
					primaries++
				}
				if !f.Fallback {
					regular++
				}
			}
			if primaries != 1 && regular != 1 {
				return false
			}
		}
		return true
	}
	return false
}
