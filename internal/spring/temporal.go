// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/config"
)

const (
	temporalWorkflowImpl      = "io/temporal/spring/boot/WorkflowImpl"
	temporalActivityImpl      = "io/temporal/spring/boot/ActivityImpl"
	temporalWorkflowInterface = "io/temporal/workflow/WorkflowInterface"
	temporalActivityInterface = "io/temporal/activity/ActivityInterface"
	temporalWorkflowMethod    = "io/temporal/workflow/WorkflowMethod"
	temporalActivityMethod    = "io/temporal/activity/ActivityMethod"
)

// Names of the facts a Temporal declaration depends on.
const (
	TemporalNamespace     = "namespace"
	TemporalTaskQueue     = "task queue"
	TemporalWorkerPackage = "worker package"
)

// TemporalFacts are what the bytecode and packaged properties decide
// about where a @WorkflowImpl or @ActivityImpl class is registered. A
// fact that is a placeholder, computed or absent is not decided: it is
// in Unresolved, with the reason, and its value is empty.
type TemporalFacts struct {
	Namespace  string   `json:"namespace,omitempty"`
	TaskQueues []string `json:"task_queues,omitempty"`
	Packages   []string `json:"worker_packages,omitempty"`
	// Unresolved lists the undecided facts in a fixed order.
	Unresolved []TemporalGap `json:"unresolved,omitempty"`
}

// TemporalGap names one fact the packaged inputs do not decide.
type TemporalGap struct {
	Fact   string `json:"fact"`
	Reason string `json:"reason"`
}

// temporalCandidates inventories the starter's annotation declarations.
// A worker's registration is not established by these declarations, so
// none issues a receipt. The namespace, task queue and worker package
// are decided when they are literal and left named when they are not.
func (ix *Index) temporalCandidates() []AssessedOperation {
	var out []AssessedOperation
	settings := ix.temporalSettings()
	seen := map[[3]string]bool{}
	for name, entry := range ix.App.Classes {
		class := entry.Class
		if class.Access&(classfile.AccAbstract|classfile.AccInterface|classfile.AccEnum) != 0 {
			continue
		}
		workflow := hasDirectAnnotation(class, temporalWorkflowImpl)
		activity := hasDirectAnnotation(class, temporalActivityImpl)
		if !workflow && !activity {
			continue
		}
		facts := ix.temporalFacts(class, settings)
		implementations := map[string]bool{}
		for _, method := range ix.declaredAndInherited(name) {
			if method.Access&classfile.AccPublic != 0 && method.Access&(classfile.AccAbstract|classfile.AccStatic) == 0 {
				implementations[method.Name+method.Descriptor] = true
			}
		}
		for _, contract := range ix.Supers(name) {
			entry := ix.App.Classes[contract]
			if entry == nil || entry.Class.Access&classfile.AccInterface == 0 {
				continue
			}
			iface := entry.Class
			activityType := ix.Find(iface.Annotations, temporalActivityInterface)
			for _, method := range iface.Methods {
				signature := method.Name + method.Descriptor
				if !implementations[signature] || method.Access&(classfile.AccStatic|classfile.AccPrivate|classfile.AccSynthetic) != 0 {
					continue
				}
				var kind, remoteName string
				switch {
				case workflow && hasDirectAnnotation(iface, temporalWorkflowInterface):
					ann := ix.Find(method.Annotations, temporalWorkflowMethod)
					if ann == nil {
						continue
					}
					kind, remoteName = "workflow", ann.Attrs.String("name")
					if remoteName == "" {
						remoteName = contract[strings.LastIndexAny(contract, "/$")+1:]
					}
				case activity && activityType != nil:
					kind = "activity"
					if ann := ix.Find(method.Annotations, temporalActivityMethod); ann != nil {
						remoteName = ann.Attrs.String("name")
					}
					if remoteName == "" {
						letters := []rune(method.Name)
						letters[0] = unicode.ToUpper(letters[0])
						remoteName = activityType.Attrs.String("namePrefix") + string(letters)
					}
				default:
					continue
				}
				label := "temporal " + kind + " " + remoteName
				key := [3]string{label, name, signature}
				if !seen[key] {
					seen[key] = true
					out = append(out, AssessedOperation{Operation: Operation{
						Name: label, Kind: kind, Class: name, Method: signature, Temporal: facts,
					}})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Operation, out[j].Operation
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		return a.Method < b.Method
	})
	return out
}

// temporalFacts decides the task queue from the class's own annotations
// and the namespace and worker package from the packaged configuration.
func (ix *Index) temporalFacts(class *classfile.Class, cfg temporalSettings) *TemporalFacts {
	facts := &TemporalFacts{}
	var gaps = map[string]string{}

	var queues []string
	var named bool
	for _, typ := range []string{temporalWorkflowImpl, temporalActivityImpl} {
		if !hasDirectAnnotation(class, typ) {
			continue
		}
		ann := ix.Find(class.Annotations, typ)
		if ann == nil {
			continue
		}
		queues = append(queues, ann.Attrs.Strings("taskQueues")...)
		named = named || len(ann.Attrs.Strings("workers")) != 0
	}
	switch {
	case named:
		gaps[TemporalTaskQueue] = "registered through named workers, whose queues are configuration"
	case len(queues) == 0:
		gaps[TemporalTaskQueue] = "no taskQueues value, so the default worker's queue applies"
	default:
		for _, q := range queues {
			if q == "" || strings.Contains(q, "${") || strings.Contains(q, "#{") {
				gaps[TemporalTaskQueue] = fmt.Sprintf("taskQueues value %q is empty or a placeholder", q)
				break
			}
		}
		if gaps[TemporalTaskQueue] == "" {
			facts.TaskQueues = queues
		}
	}

	if cfg.namespaceWhy != "" {
		gaps[TemporalNamespace] = cfg.namespaceWhy
	} else {
		facts.Namespace = cfg.namespace
	}

	pkg := strings.ReplaceAll(path.Dir(class.Name), "/", ".")
	switch {
	case cfg.packagesWhy != "":
		gaps[TemporalWorkerPackage] = cfg.packagesWhy
	case !coveredByPackage(pkg, cfg.packages):
		gaps[TemporalWorkerPackage] = fmt.Sprintf("%s is not under the literal worker packages %s", pkg, strings.Join(cfg.packages, ", "))
	default:
		facts.Packages = cfg.packages
	}

	for _, fact := range []string{TemporalNamespace, TemporalTaskQueue, TemporalWorkerPackage} {
		if why := gaps[fact]; why != "" {
			facts.Unresolved = append(facts.Unresolved, TemporalGap{Fact: fact, Reason: why})
		}
	}
	return facts
}

func coveredByPackage(pkg string, roots []string) bool {
	for _, root := range roots {
		if pkg == root || strings.HasPrefix(pkg, root+".") {
			return true
		}
	}
	return false
}

// temporalSettings is what the packaged configuration decides for the
// whole application: either a literal, or why it is not decided.
type temporalSettings struct {
	namespace, namespaceWhy string
	packages                []string
	packagesWhy             string
}

const (
	temporalNamespaceKey = "springtemporalnamespace"
	temporalPackagesKey  = "springtemporalworkersautodiscoverypackages"
)

// temporalProperty is one occurrence of a key in a packaged document.
type temporalProperty struct {
	label, doc string
	value      string
	literal    bool
}

// temporalSettings reads spring.temporal.namespace and
// spring.temporal.workers-auto-discovery.packages. Each is decided only
// when exactly one unconditional literal sits in the application's base
// configuration and nothing the assessment cannot see may replace it.
func (ix *Index) temporalSettings() temporalSettings {
	var namespace, packages []temporalProperty
	var external, broken string
	scan := func(name, label string, data []byte) {
		if !appjar.IsBootConfiguration(name) {
			return
		}
		docs, err := config.PackagedPropertyDocuments(data, path.Ext(name) != ".properties")
		if err != nil {
			broken = label + ": " + err.Error()
			return
		}
		base := "application" + path.Ext(name)
		primary := label == name && (name == base || name == "config/"+base)
		for i, doc := range docs {
			conditional := false
			for _, p := range doc {
				key := routingPropertyKey(p.Key)
				if strings.HasPrefix(key, "springconfigactivate") || key == "springprofiles" {
					conditional = true
				}
			}
			where := fmt.Sprintf("%s (document %d)", label, i+1)
			for _, p := range doc {
				key := routingPropertyKey(stripIndexes(p.Key))
				occurrence := temporalProperty{
					label: where, doc: where, value: p.Value,
					literal: primary && !conditional && p.IsString && p.Value != "" &&
						!strings.Contains(p.Value, "${") && !strings.Contains(p.Value, "#{"),
				}
				switch key {
				case "springconfigimport", "springconfiglocation", "springconfigadditionallocation", "springconfigname":
					external = label + ": " + p.Key + " can supply configuration outside this assessment"
				case temporalNamespaceKey:
					namespace = append(namespace, occurrence)
				case temporalPackagesKey:
					packages = append(packages, occurrence)
				}
			}
		}
	}
	var names []string
	for name := range ix.App.Resources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		scan(name, name, ix.App.Resources[name])
	}
	var libs []string
	for name := range ix.App.LibMeta {
		libs = append(libs, name)
	}
	sort.Strings(libs)
	for _, name := range libs {
		for _, f := range ix.App.LibMeta[name] {
			scan(name, f.Jar+"!"+name, f.Data)
		}
	}

	var cfg temporalSettings
	decided := func(key string, found []temporalProperty) (string, []string) {
		switch {
		case broken != "":
			return broken, nil
		case external != "":
			return external, nil
		case len(found) == 0:
			return key + " is not set in packaged configuration", nil
		}
		var values []string
		for _, p := range found {
			switch {
			case p.doc != found[0].doc:
				return key + " is set in more than one configuration document", nil
			case !p.literal:
				return key + " in " + p.label + " is a placeholder, conditional, or not in the base application configuration", nil
			}
			values = append(values, p.value)
		}
		return "", values
	}
	var values []string
	cfg.namespaceWhy, values = decided("spring.temporal.namespace", namespace)
	if cfg.namespaceWhy == "" {
		if len(values) != 1 {
			cfg.namespaceWhy = "spring.temporal.namespace is set more than once"
		} else {
			cfg.namespace = values[0]
		}
	}
	cfg.packagesWhy, values = decided("spring.temporal.workers-auto-discovery.packages", packages)
	if cfg.packagesWhy == "" {
		for _, v := range values {
			for _, pkg := range strings.Split(v, ",") {
				if pkg = strings.TrimSpace(pkg); pkg != "" {
					cfg.packages = append(cfg.packages, pkg)
				}
			}
		}
		if len(cfg.packages) == 0 {
			cfg.packagesWhy = "spring.temporal.workers-auto-discovery.packages is empty"
		}
	}
	return cfg
}

// stripIndexes turns "a.b[0].c" into "a.b.c" for relaxed key matching.
func stripIndexes(key string) string {
	for {
		open := strings.IndexByte(key, '[')
		if open < 0 {
			return key
		}
		end := strings.IndexByte(key[open:], ']')
		if end < 0 {
			return key
		}
		key = key[:open] + key[open+end+1:]
	}
}
