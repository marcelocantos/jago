// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/config"
)

const annPropertySource = "org/springframework/context/annotation/PropertySource"

// assessScanGraph follows only literal package scans and explicit class
// imports. These reach application participants without assuming that a
// library's file name identifies who wrote it.
func (ix *Index) assessScanGraph(start, base string) (ScanAttestation, []string) {
	a := ScanAttestation{app: ix.App, classes: map[string]bool{}, explicit: map[string]bool{start: true}}
	jars := map[string]bool{}
	for _, name := range ix.App.Jars {
		if jars[name] {
			return ScanAttestation{}, []string{"ambiguous nested archive name " + name}
		}
		jars[name] = true
	}
	names := make([]string, 0, len(ix.App.Classes))
	for name := range ix.App.Classes {
		names = append(names, name)
	}
	sort.Strings(names)
	var todo []string
	scanned := map[string]bool{}
	imports := map[string][]string{}
	add := func(name string) {
		if !a.classes[name] {
			a.classes[name] = true
			todo = append(todo, name)
		}
	}
	packages := map[string]bool{}
	addPackage := func(pkg string) {
		if packages[pkg] {
			return
		}
		packages[pkg] = true
		for _, name := range names {
			if underPackage(name, pkg) && ix.classpathScanCanSee(name, pkg) {
				scanned[name] = true
				add(name)
			}
		}
	}
	add(start)
	// A directly declared ComponentScan hides the Boot meta-annotation's
	// scan on the same class. Process it before adding the default package.
	if !hasDirectAnnotation(ix.App.Classes[start].Class, annScan) {
		addPackage(base)
	}

	var problems []string
	for len(todo) != 0 {
		name := todo[0]
		todo = todo[1:]
		if !ix.App.UniqueOrdinaryClass(name) {
			problems = append(problems, name+": registration scope can see alternate class definitions")
			continue
		}
		registered := a.explicit[name] || ix.Has(ix.ClassAnnotations(name), AnnComponent)
		for _, owner := range append([]string{name}, ix.Supers(name)...) {
			e := ix.App.Classes[owner]
			if e == nil {
				continue // discovery reports the missing type
			}
			for _, ann := range e.Class.Annotations {
				if !ann.Visible {
					continue
				}
				kind := ann.TypeName()
				if owner == name && (kind == annScan || kind == annImport || kind == annPropertySource) {
					if !registered {
						continue // a plain class is not a Spring registration source
					}
					if ix.Has(ix.ClassAnnotations(name), annConditional) || !independentClass(e.Class) {
						problems = append(problems, name+": conditional or dependent registration via @"+path.Base(kind))
						continue
					}
					switch kind {
					case annScan:
						if pkgs, ok := ix.literalScanPackages(name, ann); ok {
							for _, pkg := range pkgs {
								addPackage(pkg)
							}
						} else {
							problems = append(problems, name+": @ComponentScan must use literal packages and the default filters")
						}
					case annImport:
						targets := directAttrs(ann).Attrs.Classes("value")
						if len(targets) == 0 {
							problems = append(problems, name+": @Import must list concrete classes")
						}
						for _, target := range targets {
							if !ix.literalImport(target) {
								problems = append(problems, name+": unsupported @Import target "+target)
								continue
							}
							imports[name] = append(imports[name], target)
							if !a.explicit[target] {
								a.explicit[target] = true
								if a.classes[target] {
									// An already visited plain class now participates
									// as an explicitly registered bean.
									todo = append(todo, target)
								} else {
									add(target)
								}
							}
						}
					case annPropertySource:
						if reason := ix.checkPropertySource(ann); reason != "" {
							problems = append(problems, name+": @PropertySource "+reason)
						} else {
							a.propertySources = append(a.propertySources, directAttrs(ann).Attrs.Strings("value")...)
						}
					}
					continue
				}
				if reason := ix.scanEffect(owner, start, ann, map[string]bool{}); reason != "" {
					problems = append(problems, owner+": "+reason)
				}
			}
		}
	}
	visiting, visited := map[string]bool{}, map[string]bool{}
	var visitImports func(string)
	visitImports = func(name string) {
		if visiting[name] {
			problems = append(problems, name+": circular @Import")
			return
		}
		if visited[name] {
			return
		}
		visiting[name] = true
		for _, target := range imports[name] {
			visitImports(target)
		}
		visiting[name], visited[name] = false, true
	}
	for _, name := range names {
		if len(imports[name]) != 0 {
			visitImports(name)
		}
	}
	beanNames := map[string]string{}
	for _, name := range names {
		e := ix.App.Classes[name]
		if !scanned[name] || !independentClass(e.Class) ||
			e.Class.Access&(classfile.AccInterface|classfile.AccAbstract) != 0 ||
			!ix.Has(ix.ClassAnnotations(name), AnnComponent) {
			continue
		}
		bean := ix.componentName(name)
		if previous := beanNames[bean]; previous != "" {
			problems = append(problems, name+": scanned component name "+bean+" also belongs to "+previous)
		} else {
			beanNames[bean] = name
		}
	}
	if len(problems) != 0 {
		sort.Strings(problems)
		return ScanAttestation{}, slices.Compact(problems)
	}
	sort.Strings(a.propertySources)
	a.propertySources = slices.Compact(a.propertySources)
	return a, nil
}

func (ix *Index) classpathScanCanSee(name, pkg string) bool {
	e := ix.App.Classes[name]
	if e.Origin == appjar.OriginApp || ix.App.LibDirectories[e.Origin][pkg] {
		return true
	}
	for _, alternate := range ix.App.Variants[name] {
		if ix.App.LibDirectories[alternate.Origin][pkg] {
			return true
		}
	}
	return false
}

func hasDirectAnnotation(c *classfile.Class, typ string) bool {
	return slices.ContainsFunc(c.Annotations, func(ann *classfile.Annotation) bool {
		return ann.Visible && ann.TypeName() == typ
	})
}

func independentClass(c *classfile.Class) bool {
	for _, inner := range c.InnerClasses {
		if inner.Inner == c.Name {
			return inner.Outer != "" && inner.Access&classfile.AccStatic != 0
		}
	}
	return true
}

func (ix *Index) literalImport(name string) bool {
	if !ix.App.UniqueOrdinaryClass(name) {
		return false
	}
	c := ix.App.Classes[name].Class
	if c.Access&(classfile.AccAbstract|classfile.AccInterface|classfile.AccEnum) != 0 ||
		!independentClass(c) || ix.Has(ix.ClassAnnotations(name), annConditional) {
		return false
	}
	for _, hook := range append([]string{
		"org/springframework/beans/factory/config/BeanPostProcessor",
		"org/springframework/beans/factory/FactoryBean",
	}, registrationHooks...) {
		if ix.IsA(name, hook) {
			return false
		}
	}
	return true
}

func (ix *Index) literalScanPackages(owner string, ann *classfile.Annotation) ([]string, bool) {
	attrs := directAttrs(ann).Attrs
	for key := range attrs {
		switch key {
		case "value", "basePackages", "basePackageClasses":
		default:
			return nil, false
		}
	}
	if len(attrs.Strings("value")) != 0 && len(attrs.Strings("basePackages")) != 0 {
		return nil, false // conflicting Spring aliases need actual configuration evidence
	}
	var packages []string
	for _, key := range []string{"value", "basePackages"} {
		for _, value := range attrs.Strings(key) {
			for _, part := range strings.Split(value, ".") {
				if part == "" || strings.IndexFunc(part, func(r rune) bool {
					return r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
				}) >= 0 {
					return nil, false
				}
			}
			packages = append(packages, strings.ReplaceAll(value, ".", "/"))
		}
	}
	classes := attrs.Classes("basePackageClasses")
	if len(packages) == 0 && len(classes) == 0 {
		classes = []string{owner}
	}
	for _, name := range classes {
		i := strings.LastIndexByte(name, '/')
		if i < 1 || !ix.App.UniqueOrdinaryClass(name) {
			return nil, false
		}
		packages = append(packages, name[:i])
	}
	return packages, true
}

func (ix *Index) checkPropertySource(ann *classfile.Annotation) string {
	attrs := directAttrs(ann).Attrs
	for key := range attrs {
		if key != "value" {
			return "uses unsupported attribute " + key
		}
	}
	names := attrs.Strings("value")
	if len(names) == 0 {
		return "must name a fixed packaged .properties resource"
	}
	for _, location := range names {
		name, ok := strings.CutPrefix(location, "classpath:")
		name = strings.TrimPrefix(name, "/")
		if !ok || path.Ext(name) != ".properties" || path.Clean(name) != name ||
			strings.HasPrefix(name, "../") || strings.ContainsAny(name, "$#{}*?\\:") {
			return "uses an unsupported resource " + location
		}
		data, appFile := ix.App.Resources[name]
		libraries := ix.App.LibMeta[name]
		switch {
		case appFile && len(libraries) == 0:
		case !appFile && len(libraries) == 1:
			data = libraries[0].Data
		default:
			return "resource is missing or ambiguous: " + location
		}
		if slices.Contains(ix.App.DuplicateConfiguration, name) {
			return "resource has duplicate application entries: " + location
		}
		docs, err := config.PackagedPropertyDocuments(data, false)
		if err != nil {
			return "cannot read " + location + ": " + err.Error()
		}
		for _, doc := range docs {
			for _, p := range doc {
				key := routingPropertyKey(p.Key)
				if strings.HasPrefix(key, "spring") || strings.HasPrefix(key, "server") || strings.HasPrefix(key, "management") {
					return location + " contains configuration that may change registration: " + p.Key
				}
			}
		}
	}
	return ""
}
