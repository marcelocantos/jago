// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/wiring"
)

// ConditionOutcome is what the fold table says of a class's conditions.
type ConditionOutcome int

const (
	// ConditionActive: every condition holds, so Spring registers the class.
	ConditionActive ConditionOutcome = iota
	// ConditionInactive: a condition is decided false, so Spring skips it.
	ConditionInactive
	// ConditionUnknown: a condition has no answer without a boot. The text
	// names it.
	ConditionUnknown
)

// ClassCondition is the outcome for a class's own conditions. Why names the
// condition that decided it (inactive) or that could not be answered
// (unknown); it is empty when the class is unconditional or active.
type ClassCondition struct {
	Outcome ConditionOutcome
	Why     string
	// Outside lists the properties the conditions read that were left
	// undecided for want of a reference configuration. They are stated once
	// for the run, not on each class or operation, so Why does not carry them.
	Outside []string
}

// ClassCondition applies the fold table (candidates.go: the same guards the
// wiring universe is built from) to a class's own condition annotations.
// Only conditions the packaged class path and the reference configuration
// (Index.Reference, through ConditionProperty) answer are decided; the rest
// stay named, and a property with no reference configuration is stated once
// for the run. @Conditional is not
// inherited, so a condition on a superclass is named and never decided.
func (ix *Index) ClassCondition(class string) ClassCondition {
	e := ix.App.Classes[class]
	if e == nil || e.Class == nil {
		return ClassCondition{}
	}
	// Whether a class has one definition is appjar's answer. Conditions read
	// from a class that has several are not decided.
	if issue := ix.App.ClassIssue(class); issue != "" {
		return ClassCondition{Outcome: ConditionUnknown, Why: "the class has no single definition: " + issue}
	}
	out := ix.conditionOutcome(e.Class.Annotations, class, true)
	if out.Outcome == ConditionInactive {
		return out
	}
	// A condition inherited from a superclass is not applied by Spring.
	// jago does not model that, so it names the condition instead.
	for super := e.Class.Super; super != ""; {
		s := ix.App.Classes[super]
		if s == nil || s.Class == nil {
			break
		}
		if issue := ix.App.ClassIssue(super); issue != "" {
			return ClassCondition{Outcome: ConditionUnknown, Why: "the superclass " + dotted(super) + " has no single definition: " + issue}
		}
		if ix.Has(s.Class.Annotations, annConditional) {
			why := "a condition declared on the superclass " + dotted(super) + ": " + ix.ConditionText(s.Class.Annotations)
			if out.Outcome == ConditionUnknown {
				why = out.Why + "; " + why
			}
			return ClassCondition{Outcome: ConditionUnknown, Why: why, Outside: out.Outside}
		}
		super = s.Class.Super
	}
	return out
}

// ConditionText names every condition on the annotations without deciding
// any of them. It is "" when there is none.
func (ix *Index) ConditionText(anns []*classfile.Annotation) string {
	b := &universeBuilder{ix: ix, u: &Universe{Gates: map[string]*wiring.Gate{}}}
	guards := b.conditions(anns, "", "")
	var parts []string
	for _, g := range guards {
		parts = append(parts, describeGuard(g))
	}
	if len(parts) == 0 && ix.Has(anns, annConditional) {
		return "@Conditional (no readable condition class)"
	}
	return strings.Join(parts, ", ")
}

// InactiveByOwnCondition reports whether the class's own conditions are
// decided false: the one outcome that says Spring skips it. It records
// nothing for the run's configuration gap, so a caller that only needs to
// know whether a class is skipped (a provider, which is not an operation)
// does not add the properties it reads to that gap.
func (ix *Index) InactiveByOwnCondition(class string) bool {
	e := ix.App.Classes[class]
	if e == nil || e.Class == nil || ix.App.ClassIssue(class) != "" {
		return false
	}
	return ix.conditionOutcome(e.Class.Annotations, class, false).Outcome == ConditionInactive
}

// conditionOutcome decides the conditions on anns. With note set, the
// properties left undecided for want of a reference configuration are
// recorded for the run's configuration gap.
func (ix *Index) conditionOutcome(anns []*classfile.Annotation, class string, note bool) ClassCondition {
	b := &universeBuilder{ix: ix, u: &Universe{Gates: map[string]*wiring.Gate{}}}
	guards := b.conditions(anns, class, "")
	if len(guards) == 0 {
		if ix.Has(anns, annConditional) {
			return ClassCondition{Outcome: ConditionUnknown, Why: "@Conditional (no readable condition class)"}
		}
		return ClassCondition{}
	}
	var unknown, pending []string
	inactive := ""
	var properties []wiring.Guard
	notes := b.notes
	for i, g := range guards {
		switch g.Kind {
		case wiring.Folded:
			// The fold table decides on what the class path holds. A name the
			// JDK might supply, or a resource or version it cannot read, is
			// not something the jar decides: that guard is named, and the
			// guards beside it are still decided.
			if len(notes[i]) != 0 {
				unknown = append(unknown, describeGuard(g)+" ("+strings.Join(dedupe(notes[i]), "; ")+")")
			} else if !g.Value {
				inactive = describeGuard(g) + " does not hold on this class path"
			}
		case wiring.OnProperty:
			properties = append(properties, g)
		default:
			unknown = append(unknown, describeGuard(g))
		}
	}
	// A condition the class path decides false makes the property conditions
	// beside it moot, so they are not read.
	if inactive == "" {
		for _, g := range properties {
			state, why, outside := ix.evaluateProperty(g, class)
			switch state {
			case propFalse:
				inactive = describeGuard(g) + " does not match the reference configuration: " + why
			case propUnknown:
				pending = append(pending, outside...)
				switch {
				case why != "":
					unknown = append(unknown, describeGuard(g)+" ("+why+")")
				case len(outside) == 0:
					// Unknown with no reason and nothing for the run's gap
					// must still be named, never read as active.
					unknown = append(unknown, describeGuard(g)+" (undecided)")
				}
			}
			if inactive != "" {
				break
			}
		}
	}
	switch {
	case inactive != "":
		return ClassCondition{Outcome: ConditionInactive, Why: inactive}
	case len(unknown) != 0 || len(pending) != 0:
		if note {
			ix.noteOutsideCondition(pending, class)
		}
		return ClassCondition{Outcome: ConditionUnknown, Why: strings.Join(unknown, ", "), Outside: dedupe(pending)}
	}
	return ClassCondition{}
}

// describeGuard names a condition for the report. A custom condition names
// its condition class, whatever annotation carries it.
func describeGuard(g wiring.Guard) string {
	switch g.Kind {
	case wiring.OnProfile:
		return "@Profile " + strings.Join(g.Profiles, ",")
	case wiring.Custom:
		class := dotted(g.Class)
		if strings.Contains(g.Why, class) {
			return g.Why
		}
		return g.Why + " (condition class " + class + ")"
	}
	return g.Why
}

func dotted(class string) string { return strings.ReplaceAll(class, "/", ".") }

// Property conditions are decided by Index.ConditionProperty, which is
// Index.Property's decision (reference.go): the reference configuration
// that rt/config.Load resolved, with the command line, the environment,
// SPRING_APPLICATION_JSON, profile files, imports and placeholders in it.
// With no reference configuration nothing is decided, and the property is
// recorded for the run's one configuration gap instead of named on each
// operation. What Load does not model stays named here.

type propState int

const (
	propTrue propState = iota
	propFalse
	propUnknown
)

// conditionFacts are what an archive says about inputs Load does not
// model, read once.
type conditionFacts struct {
	// notModelled is a packaged input that can change an environment
	// property and that Load does not model; "" when there is none.
	notModelled string
	// sourced notes that a @PropertySource can supply a key the reference
	// configuration lacks.
	sourced bool
}

// conditionFacts reads the facts once per Index, which is once per run:
// nothing outlives the assessment that read it.
func (ix *Index) conditionFacts() *conditionFacts {
	ix.conditionFactsOnce.Do(func() {
		f := &conditionFacts{sourced: ix.declaresPropertySource()}
		switch dup := duplicatedResources(ix.App); {
		case len(dup) != 0:
			f.notModelled = dup[0] + " is packaged more than once"
		default:
			f.notModelled = ix.environmentContributors()
		}
		ix.conditionFactsValue = f
	})
	return ix.conditionFactsValue
}

// environmentContributors reports a spring.factories entry that adds to the
// environment before the conditions are read.
func (ix *Index) environmentContributors() string {
	check := func(label string, data []byte) string {
		factories := parseFactories(data)
		for _, key := range []string{"org.springframework.boot.EnvironmentPostProcessor", "org.springframework.boot.env.EnvironmentPostProcessor", "org.springframework.context.ApplicationContextInitializer"} {
			for _, impl := range factories[key] {
				if !strings.HasPrefix(impl, "org.springframework.boot.") {
					return label + " registers " + impl + ", which can add properties"
				}
			}
		}
		return ""
	}
	if data, ok := ix.App.Resources["META-INF/spring.factories"]; ok {
		if why := check("META-INF/spring.factories", data); why != "" {
			return why
		}
	}
	for _, f := range ix.App.LibMeta["META-INF/spring.factories"] {
		if why := check(f.Jar+"!META-INF/spring.factories", f.Data); why != "" {
			return why
		}
	}
	return ""
}

func (ix *Index) declaresPropertySource() bool {
	for _, name := range ix.App.AppClasses() {
		for _, a := range ix.App.Classes[name].Class.Annotations {
			if t := a.TypeName(); t == annPropertySource || t == annPropertySource+"s" {
				return true
			}
		}
	}
	return false
}

// evaluateProperty applies Spring's OnPropertyCondition to the reference
// configuration. It reports false for a mismatch the reference decides,
// whatever else is unknown. outside lists the properties it could not read
// for want of a reference configuration; why names any other reason.
func (ix *Index) evaluateProperty(g wiring.Guard, class string) (state propState, why string, outside []string) {
	if len(g.Names) == 0 {
		return propUnknown, "the condition names no property", nil
	}
	facts := ix.conditionFacts()
	if facts.notModelled != "" {
		return propUnknown, facts.notModelled, nil
	}
	prefix := g.Prefix
	if prefix != "" && !strings.HasSuffix(prefix, ".") {
		prefix += "."
	}
	state = propTrue
	for _, n := range g.Names {
		key := prefix + n
		d := ix.ConditionProperty(key, class)
		switch {
		case !d.Decided:
			if ix.Reference == nil {
				outside = append(outside, key)
			} else if why == "" {
				// A failure in this key, or a reference that did not load:
				// either way the condition is undecided for this reason.
				why = d.Why
			}
			state = propUnknown
		case !d.Set:
			switch {
			case facts.sourced:
				state, why = propUnknown, key+" is not in the reference configuration, and a @PropertySource may supply it"
			case !g.MatchIfMissing:
				return propFalse, key + " is not set", nil
			}
		case g.HavingValue == "":
			// A reason names the key, never the value the reference
			// configuration gives it.
			if strings.EqualFold(d.Value, "false") {
				return propFalse, key + " is false", nil
			}
		case !strings.EqualFold(d.Value, g.HavingValue):
			return propFalse, key + " is not " + g.HavingValue, nil
		}
	}
	return state, why, outside
}
