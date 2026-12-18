// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/rt/config"
)

// ReferenceConfig is the configuration a Spring property is decided
// against: the command-line arguments, the process environment and the
// working directory (./application.*, ./config/) the application would
// start with. The assessment never reads its own process environment or
// directory. Nothing is decided from a reference that was not given.
type ReferenceConfig struct {
	Args    []string // command-line arguments, as passed to main
	Environ []string // KEY=VALUE, including SPRING_APPLICATION_JSON
	Dir     string   // working directory; "" is an empty directory
}

// The one rule for a Spring property. A property such as
// spring.temporal.namespace can be replaced by the process environment
// (with relaxed names), command-line arguments, SPRING_APPLICATION_JSON,
// system properties, and files outside the jar, and none of those is in
// the jar. So a literal in packaged application.* decides nothing by
// itself. A property is decided only from a reference configuration
// that rt/config.Load resolved, and without one it is named, with the
// packaged value quoted and the sources that could not be seen. Every
// decision that reads a Spring property goes through Property.

// PropertyDecision is what a reference configuration says about one
// Spring property.
type PropertyDecision struct {
	// Decided reports that the reference configuration settled the
	// property. Value is meaningful when Set is true; Decided with Set
	// false means the property is absent from it.
	Decided, Set bool
	Value        string
	// Why says why the property is not decided. Empty when it is.
	Why string
}

// Property decides one Spring property. Lists given as key[0], key[1]
// are read with PropertyList.
func (ix *Index) Property(key string) PropertyDecision {
	if ix.Reference == nil {
		if ix.outside == nil {
			ix.outside = map[string]bool{}
		}
		ix.outside[key] = true
	}
	return ix.decide(key)
}

// ConditionProperty is Property for a class-level condition. It is the same
// decision; what differs is where an undecided one is stated. The caller
// records it with noteOutsideCondition once the class's outcome is known to
// depend on it, and the report puts it under its own heading in the one
// configuration gap.
func (ix *Index) ConditionProperty(key, class string) PropertyDecision {
	return ix.decide(key)
}

func (ix *Index) decide(key string) PropertyDecision {
	env, why := ix.referenceEnvironment()
	if env == nil {
		return PropertyDecision{Why: ix.undecided(key, why)}
	}
	value, ok, err := env.Lookup(key)
	if err != nil {
		return PropertyDecision{Why: key + " in the reference configuration: " + err.Error()}
	}
	return PropertyDecision{Decided: true, Set: ok, Value: value}
}

// PropertyList decides a comma-separated or indexed list property. Set
// is true when the list has any entry.
func (ix *Index) PropertyList(key string) (PropertyDecision, []string) {
	d := ix.Property(key)
	if !d.Decided {
		return d, nil
	}
	var out []string
	if d.Set {
		for _, part := range strings.Split(d.Value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	for i := 0; ; i++ {
		item := ix.Property(key + "[" + strconv.Itoa(i) + "]")
		if !item.Decided {
			return item, nil
		}
		if !item.Set {
			break
		}
		if d.Set {
			return PropertyDecision{Why: key + " is set both as a list and by index"}, nil
		}
		if v := strings.TrimSpace(item.Value); v != "" {
			out = append(out, v)
		}
	}
	d.Set = len(out) != 0
	return d, out
}

// undecided says why a property has no decision, quoting the packaged
// value when there is one.
func (ix *Index) undecided(key, why string) string {
	if why != "" {
		return key + ": " + why
	}
	msg := key + " is a Spring property: the process environment, command-line arguments, SPRING_APPLICATION_JSON, system properties and files outside the jar can replace it, and no reference configuration was given"
	if !ix.packagedLoaded {
		ix.packagedLoaded = true
		ix.packaged, _ = ix.loadReference(&ReferenceConfig{})
	}
	if env := ix.packaged; env != nil {
		if v, ok, err := env.Lookup(key); err == nil && ok {
			return msg + " (packaged value: " + strconv.Quote(v) + ")"
		}
	}
	return msg + " (not set in packaged configuration)"
}

// referenceEnvironment loads the reference configuration once. It
// returns no environment, and the reason, when none was given or Load
// refused it.
func (ix *Index) referenceEnvironment() (*config.Environment, string) {
	if ix.Reference == nil {
		return nil, ""
	}
	if !ix.referenceLoaded {
		ix.referenceLoaded = true
		ix.reference, ix.referenceWhy = ix.loadReference(ix.Reference)
	}
	return ix.reference, ix.referenceWhy
}

// loadReference runs rt/config.Load over the packaged resources and the
// given arguments, environment and directory.
func (ix *Index) loadReference(ref *ReferenceConfig) (*config.Environment, string) {
	for name := range ix.App.LibResources {
		if appjar.IsBootConfiguration(name) {
			return nil, "a dependency jar packages configuration (" + name + ") that this assessment did not read"
		}
	}
	files := fstest.MapFS{}
	for name, data := range ix.App.Resources {
		files[name] = &fstest.MapFile{Data: data}
	}
	dir := ref.Dir
	if dir == "" {
		empty, err := os.MkdirTemp("", "jago-reference-*")
		if err != nil {
			return nil, err.Error()
		}
		defer os.RemoveAll(empty)
		dir = empty
	}
	env, err := config.Load(&config.Args{
		Dir: dir, Classpath: files, Environ: ref.Environ, Args: ref.Args,
	})
	if err != nil {
		return nil, fmt.Sprintf("the reference configuration did not load: %v", err)
	}
	return env, ""
}

func (ix *Index) noteOutsideCondition(keys []string, class string) {
	if len(keys) == 0 {
		return
	}
	ix.conditionMu.Lock()
	defer ix.conditionMu.Unlock()
	if ix.outsideConditions == nil {
		ix.outsideConditions = map[string]map[string]bool{}
	}
	for _, key := range keys {
		if ix.outsideConditions[key] == nil {
			ix.outsideConditions[key] = map[string]bool{}
		}
		ix.outsideConditions[key][class] = true
	}
}

// OutsideConditions maps each property a class-level condition read with no
// reference configuration to the classes whose conditions asked for it.
func (ix *Index) OutsideConditions() map[string][]string {
	ix.conditionMu.Lock()
	defer ix.conditionMu.Unlock()
	out := map[string][]string{}
	for key, classes := range ix.outsideConditions {
		for class := range classes {
			out[key] = append(out[key], class)
		}
		sort.Strings(out[key])
	}
	return out
}

// OutsideProperties lists, sorted, the Spring properties a decision
// asked for while no reference configuration was given. Each is
// undecided; the report states them once for the run.
func (ix *Index) OutsideProperties() []string {
	var out []string
	for key := range ix.outside {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// ReferenceProblem says why a reference configuration that was given
// could not be used. It is empty when none was given or it loaded.
func (ix *Index) ReferenceProblem() string {
	if ix.Reference == nil {
		return ""
	}
	_, why := ix.referenceEnvironment()
	return why
}
