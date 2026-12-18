// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/config"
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
}

// ClassCondition applies the fold table (candidates.go: the same guards the
// wiring universe is built from) to a class's own condition annotations.
// Only conditions the packaged class path and the packaged base
// configuration answer are decided; the rest stay named. @Conditional is not
// inherited, so a condition on a superclass is named and never decided.
func (ix *Index) ClassCondition(class string) ClassCondition {
	e := ix.App.Classes[class]
	if e == nil || e.Class == nil {
		return ClassCondition{}
	}
	// Whether a class has one definition is appjar's answer. Conditions read
	// from a class that has several are not decided.
	if issue := ix.App.ClassIssue(class); issue != "" {
		return ClassCondition{ConditionUnknown, "the class has no single definition: " + issue}
	}
	out := ix.conditionOutcome(e.Class.Annotations, class)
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
			return ClassCondition{ConditionUnknown, "the superclass " + dotted(super) + " has no single definition: " + issue}
		}
		if ix.Has(s.Class.Annotations, annConditional) {
			why := "a condition declared on the superclass " + dotted(super) + ": " + ix.ConditionText(s.Class.Annotations)
			if out.Outcome == ConditionUnknown {
				why = out.Why + "; " + why
			}
			return ClassCondition{ConditionUnknown, why}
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

func (ix *Index) conditionOutcome(anns []*classfile.Annotation, class string) ClassCondition {
	b := &universeBuilder{ix: ix, u: &Universe{Gates: map[string]*wiring.Gate{}}}
	guards := b.conditions(anns, class, "")
	if len(guards) == 0 {
		if ix.Has(anns, annConditional) {
			return ClassCondition{ConditionUnknown, "@Conditional (no readable condition class)"}
		}
		return ClassCondition{}
	}
	var unknown []string
	inactive := ""
	for _, g := range guards {
		switch g.Kind {
		case wiring.Folded:
			// The fold table decides on what the class path holds. A name the
			// JDK might supply, or a resource or version it cannot read, is
			// not something the jar decides.
			if len(b.ambiguous) != 0 {
				unknown = append(unknown, describeGuard(g)+" ("+strings.Join(dedupe(b.ambiguous), "; ")+")")
			} else if !g.Value {
				inactive = describeGuard(g) + " does not hold on this class path"
			}
		case wiring.OnProperty:
			state, why := ix.packagedConfig().evaluate(g)
			switch state {
			case propFalse:
				inactive = describeGuard(g) + " does not match the packaged configuration: " + why
			case propUnknown:
				unknown = append(unknown, describeGuard(g)+" ("+why+")")
			}
		default:
			unknown = append(unknown, describeGuard(g))
		}
	}
	switch {
	case inactive != "":
		return ClassCondition{ConditionInactive, inactive}
	case len(unknown) != 0:
		return ClassCondition{ConditionUnknown, strings.Join(unknown, ", ")}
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

// Packaged configuration, as the one reference the property conditions are
// decided against: the application's own base application.properties or
// application.yml, read the way Boot reads a lone document. Anything that
// could supply or change a key from elsewhere in the archive makes the key
// undecided, and the reason is the text.
//
// 🎯T32 replaces this reader: it makes ix.Property the only way to read a
// property, and the reads below (packagedConfig and its evaluate) become
// calls to it.

type propState int

const (
	propTrue propState = iota
	propFalse
	propUnknown
)

type packagedProperty struct {
	value string
	yaml  bool
}

type packagedConfiguration struct {
	file       string                      // the base file, "" when none is packaged
	values     map[string]packagedProperty // by exact key
	unresolved string                      // why no key can be decided, "" when they can
	// sourced notes that a @PropertySource can supply a key the base
	// configuration lacks, and when it does so depends on the phase the
	// condition is evaluated in.
	sourced bool
}

var packagedConfigurations sync.Map // *appjar.App -> *packagedConfiguration

func (ix *Index) packagedConfig() *packagedConfiguration {
	if c, ok := packagedConfigurations.Load(ix.App); ok {
		return c.(*packagedConfiguration)
	}
	c, _ := packagedConfigurations.LoadOrStore(ix.App, ix.readPackagedConfiguration())
	return c.(*packagedConfiguration)
}

var baseConfigurationNames = []string{"application.properties", "application.yml", "application.yaml"}

func (ix *Index) readPackagedConfiguration() *packagedConfiguration {
	c := &packagedConfiguration{values: map[string]packagedProperty{}}
	var found []string
	for name := range ix.App.Resources {
		if !appjar.IsBootConfiguration(name) {
			continue
		}
		if slices.Contains(baseConfigurationNames, name) {
			found = append(found, name)
		} else if c.unresolved == "" || name < c.unresolved {
			c.unresolved = name + " can supply configuration from outside the base application file"
		}
	}
	for name, files := range ix.App.LibMeta {
		if appjar.IsBootConfiguration(name) && len(files) != 0 {
			c.unresolved = files[0].Jar + "!" + name + " is configuration from a dependency"
		}
	}
	if len(ix.App.DuplicateConfiguration) != 0 {
		c.unresolved = ix.App.DuplicateConfiguration[0] + " is packaged more than once"
	}
	slices.Sort(found)
	if len(found) > 1 {
		c.unresolved = strings.Join(found, " and ") + " are both packaged"
	}
	if why := ix.environmentContributors(); why != "" && c.unresolved == "" {
		c.unresolved = why
	}
	if c.unresolved == "" && len(found) == 1 {
		c.file = found[0]
		docs, err := config.PackagedPropertyDocuments(ix.App.Resources[c.file], path.Ext(c.file) != ".properties")
		switch {
		case err != nil:
			c.unresolved = c.file + " cannot be read: " + err.Error()
		case len(docs) > 1:
			c.unresolved = c.file + " holds several documents"
		default:
			for _, doc := range docs {
				for _, p := range doc {
					key := routingPropertyKey(p.Key)
					if strings.HasPrefix(key, "springconfig") || strings.HasPrefix(key, "springprofiles") {
						c.unresolved = c.file + " sets " + p.Key
					}
					yaml := path.Ext(c.file) != ".properties"
					if yaml && c.unresolved == "" {
						// YAML 1.1 reads a key such as on, off, yes or no as a boolean.
						for _, segment := range strings.FieldsFunc(p.Key, func(r rune) bool { return r == '.' || r == '[' || r == ']' }) {
							if !plainYAMLValue.MatchString(segment) || slices.Contains(yamlSpecial, strings.ToLower(segment)) ||
								strings.EqualFold(segment, "true") || strings.EqualFold(segment, "false") {
								c.unresolved = p.Key + " is a YAML key the loader may read as another type"
							}
						}
					}
					c.values[p.Key] = packagedProperty{value: p.Value, yaml: yaml}
				}
			}
		}
	}
	c.sourced = ix.declaresPropertySource()
	return c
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

// A YAML scalar the loader may turn into something else (a YAML 1.1 boolean
// such as "off", a number in another notation) is not the text it was
// written as.
var plainYAMLValue = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*|0|[1-9][0-9]*)$`)

var yamlSpecial = []string{"y", "n", "yes", "no", "on", "off", "null", "~", "inf", "nan"}

// evaluate applies Spring's OnPropertyCondition to the packaged
// configuration. It reports false only for a mismatch the packaged
// configuration decides, whatever else may be unknown.
func (c *packagedConfiguration) evaluate(g wiring.Guard) (propState, string) {
	if len(g.Names) == 0 {
		return propUnknown, "the condition names no property"
	}
	prefix := g.Prefix
	if prefix != "" && !strings.HasSuffix(prefix, ".") {
		prefix += "."
	}
	state, reason := propTrue, ""
	for _, n := range g.Names {
		s, why := c.property(prefix+n, g)
		switch {
		case s == propFalse:
			return propFalse, why
		case s == propUnknown && state == propTrue:
			state, reason = propUnknown, why
		}
	}
	return state, reason
}

func (c *packagedConfiguration) property(key string, g wiring.Guard) (propState, string) {
	if c.unresolved != "" {
		return propUnknown, c.unresolved
	}
	p, present := c.values[key]
	if !present {
		for k := range c.values {
			switch {
			case routingPropertyKey(k) == routingPropertyKey(key):
				return propUnknown, k + " is spelled differently from " + key
			case strings.HasPrefix(k, key+".") || strings.HasPrefix(k, key+"["):
				return propUnknown, k + " sits below " + key
			}
		}
		if c.sourced {
			return propUnknown, key + " is not in the base configuration, and a @PropertySource may supply it"
		}
		if g.MatchIfMissing {
			return propTrue, ""
		}
		return propFalse, key + " is not set"
	}
	v := p.value
	switch {
	case strings.Contains(v, "${"):
		return propUnknown, key + " is a placeholder: " + v
	case v == "" || v != strings.TrimSpace(v):
		return propUnknown, key + " has an empty or padded value"
	case p.yaml && (slices.Contains(yamlSpecial, strings.ToLower(v)) || !plainYAMLValue.MatchString(v) && !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false")):
		return propUnknown, key + " is a YAML scalar the loader may read as another type: " + v
	}
	if g.HavingValue == "" {
		if strings.EqualFold(v, "false") {
			return propFalse, fmt.Sprintf("%s is %s", key, v)
		}
		return propTrue, ""
	}
	if !strings.EqualFold(v, g.HavingValue) {
		return propFalse, fmt.Sprintf("%s is %s, not %s", key, v, g.HavingValue)
	}
	return propTrue, ""
}
