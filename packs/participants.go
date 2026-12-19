// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package packs

import (
	"bytes"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Participants is participants.yaml: what each definition-phase
// participant jago models contributes (docs/design/generator.md,
// "Definition-phase participants are decision points"). Every entry is
// checked against the witness facts of the services at hand
// (internal/spring's participant test). A participant not listed here
// that is active in a reference configuration is a question.
type Participants struct {
	// Context are bean definitions the application context and Boot's
	// own initialisers register before any configuration class is read.
	Context []Registration `yaml:"context"`
	// Imports are import selectors and registrars, by class.
	Imports map[string]*Participant `yaml:"imports"`
	// Processors are bean types that take part in the definition phase
	// or in every request (post-processors, servlet context
	// initialisers, filters), by type: what each does and which pack
	// covers it, or why it changes nothing a converted operation
	// observes.
	Processors map[string]*Processor `yaml:"processors"`
}

// Participant is one import selector or registrar.
type Participant struct {
	// Source says where the behaviour was read (a class's bytecode at a
	// version).
	Source string `yaml:"source"`
	// Residue keeps a partly understood participant open even when
	// its known definitions can already be added to the universe.
	Residue string `yaml:"residue"`
	// Origins restrict a contribution to the class path studied.
	// Keys are class names, values are the containing jar names.
	Origins map[string]string `yaml:"origins"`
	// When are attribute values of the enabling annotation on the
	// importing class the model covers ("EnableCaching.mode: PROXY");
	// another value is unmodelled.
	When map[string]string `yaml:"when"`
	// Imports are configuration classes, selectors or registrars the
	// participant imports, each when its IfPresent classes are present.
	Imports []Import `yaml:"imports"`
	// ImportsFromResource names a class-path resource whose lines are
	// further imports (Boot's .imports files).
	ImportsFromResource string `yaml:"imports_from_resource"`
	// ImportsFromFactories are spring.factories keys whose values are
	// further imports, each when its IfPresent classes are present.
	ImportsFromFactories []FactoriesImport `yaml:"imports_from_factories"`
	// ExcludeAnnotated drops resource or factories imports carrying an
	// annotation attribute ("ManagementContextConfiguration.value: CHILD").
	ExcludeAnnotated map[string]string `yaml:"exclude_annotated"`
	// Registers are bean definitions it registers itself.
	Registers []Registration `yaml:"registers"`
}

// Import is one class a participant imports.
type Import struct {
	Class     string   `yaml:"class"`
	IfPresent []string `yaml:"if_present"`
	IfAbsent  []string `yaml:"if_absent"`
	// When are attribute values of the enabling annotation under which
	// it is imported ("EnableMethodSecurity.securedEnabled": "true").
	When map[string]string `yaml:"when"`
}

// FactoriesImport is one spring.factories key a participant imports.
type FactoriesImport struct {
	Key       string   `yaml:"key"`
	IfPresent []string `yaml:"if_present"`
}

// Registration is one bean definition a participant registers.
type Registration struct {
	Name string `yaml:"name"`
	// UniqueBase requests Spring's first generated name, base#0.
	// Collisions are outside this partial model.
	UniqueBase string   `yaml:"unique_base"`
	Type       string   `yaml:"type"`
	IfPresent  []string `yaml:"if_present"`
	IfAbsent   []string `yaml:"if_absent"`
	// Priority orders registrations of one name: the highest active one
	// gives the bean its type (AopConfigUtils escalates the auto-proxy
	// creator this way).
	Priority int `yaml:"priority"`
	// When are attribute values of the enabling annotation on the
	// importing class under which it is registered
	// ("EnableAspectJAutoProxy.proxyTargetClass": "true"; "*" for any
	// annotation on the class).
	When map[string]string `yaml:"when"`
	// IfBean registers it only when a bean of that name is registered
	// before it.
	IfBean string `yaml:"if_bean"`
}

// Processor is one definition-phase or per-request participant type.
type Processor struct {
	// Effect says what it does to the application.
	Effect string `yaml:"effect"`
	// Covered says which pack implements that effect for converted
	// operations, or why converted operations do not observe it.
	Covered string `yaml:"covered"`
	// UnlessAppAnnotated and UnlessAppImplements name what in the
	// application makes the processor act where the covering statement
	// does not reach: an application class carrying one of these
	// annotations, or implementing one of these types, makes it
	// unmodelled (a question).
	UnlessAppAnnotated  []string `yaml:"unless_app_annotated"`
	UnlessAppImplements []string `yaml:"unless_app_implements"`
	// WebHandlersCovered says that unless_app_annotated does not count a
	// controller, or an interface that only controllers implement: what
	// the processor does to their handler methods is implemented by
	// rt/web (the covering statement says how), and only another bean
	// carrying the annotation makes the processor act where it does not
	// reach.
	WebHandlersCovered bool `yaml:"web_handlers_covered"`
	// UnlessAppMethodAnnotated names annotation attribute values on an
	// application method ("org.springframework.context.annotation.Bean.bootstrap":
	// "BACKGROUND", an enum constant's name or a constant's text) that
	// make the processor act where the covering statement does not reach.
	UnlessAppMethodAnnotated map[string]string `yaml:"unless_app_method_annotated"`
	// UnlessAppBeanType names types an application @Bean method may
	// return (that type or a subtype) that make the processor act where
	// the covering statement does not reach (KafkaAdmin and NewTopic).
	UnlessAppBeanType []string `yaml:"unless_app_bean_type"`
	// UnlessAdvised makes it a question when a converted operation's
	// wiring proxies a method (an advised method, internal/gen G6): the
	// processor then changes the proxies those operations go through.
	UnlessAdvised bool `yaml:"unless_advised"`
}

// LoadParticipants returns the embedded participants file, with class
// names in internal form.
func LoadParticipants() (*Participants, error) {
	data, err := files.ReadFile("participants.yaml")
	if err != nil {
		return nil, err
	}
	p := &Participants{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(p); err != nil {
		return nil, fmt.Errorf("packs/participants.yaml: %w", err)
	}
	in := func(s string) string { return strings.ReplaceAll(s, ".", "/") }
	ins := func(ss []string) []string {
		out := make([]string, len(ss))
		for i, s := range ss {
			out[i] = in(s)
		}
		return out
	}
	fixReg := func(rs []Registration) {
		for i := range rs {
			rs[i].Type = in(rs[i].Type)
			rs[i].IfPresent = ins(rs[i].IfPresent)
			rs[i].IfAbsent = ins(rs[i].IfAbsent)
		}
	}
	fixReg(p.Context)
	imports := map[string]*Participant{}
	for k, v := range p.Imports {
		if v == nil {
			return nil, fmt.Errorf("packs/participants.yaml: %s has no entry", k)
		}
		for _, reg := range v.Registers {
			if (reg.Name == "") == (reg.UniqueBase == "") || reg.UniqueBase != "" && v.Residue == "" {
				return nil, fmt.Errorf("packs/participants.yaml: %s needs a name or, for a partial model, a unique_base", k)
			}
		}
		origins := make(map[string]string, len(v.Origins))
		for class, jar := range v.Origins {
			origins[in(class)] = jar
		}
		v.Origins = origins
		for i := range v.ImportsFromFactories {
			v.ImportsFromFactories[i].IfPresent = ins(v.ImportsFromFactories[i].IfPresent)
		}
		for i := range v.Imports {
			v.Imports[i].Class = in(v.Imports[i].Class)
			v.Imports[i].IfPresent = ins(v.Imports[i].IfPresent)
			v.Imports[i].IfAbsent = ins(v.Imports[i].IfAbsent)
		}
		fixReg(v.Registers)
		imports[in(k)] = v
	}
	p.Imports = imports
	procs := map[string]*Processor{}
	for k, v := range p.Processors {
		if v == nil || v.Effect == "" || v.Covered == "" {
			return nil, fmt.Errorf("packs/participants.yaml: processor %s must say its effect and what covers it", k)
		}
		v.UnlessAppAnnotated = ins(v.UnlessAppAnnotated)
		v.UnlessAppImplements = ins(v.UnlessAppImplements)
		v.UnlessAppBeanType = ins(v.UnlessAppBeanType)
		methodAnn := map[string]string{}
		for k, val := range v.UnlessAppMethodAnnotated {
			i := strings.LastIndexByte(k, '.')
			if i < 0 {
				return nil, fmt.Errorf("packs/participants.yaml: processor %s: unless_app_method_annotated key %q is not annotation.attribute", k, k)
			}
			methodAnn[in(k[:i])+"."+k[i+1:]] = val
		}
		v.UnlessAppMethodAnnotated = methodAnn
		procs[in(k)] = v
	}
	p.Processors = procs
	return p, nil
}
