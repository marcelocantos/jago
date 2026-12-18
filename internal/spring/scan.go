// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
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
	a := ScanAttestation{app: ix.App, classes: map[string]bool{}, beans: map[string]bool{}, inactive: map[string]bool{}, explicit: map[string]bool{start: true}}
	conditions := map[string]ClassCondition{}
	condition := func(name string) ClassCondition {
		c, ok := conditions[name]
		if !ok {
			c = ix.ClassCondition(name)
			conditions[name] = c
		}
		return c
	}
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
	var problems []string
	scanned := map[string]bool{}
	imports := map[string][]string{}
	addBean := func(name string) {
		a.classes[name] = true
		// A class whose conditions the wiring table decides false is not
		// registered, whatever finds it (a scan or an import).
		if condition(name).Outcome == ConditionInactive {
			a.inactive[name] = true
			return
		}
		if !a.beans[name] {
			a.beans[name] = true
			todo = append(todo, name)
		}
	}
	defaults := sync.OnceValues(ix.defaultScanFilters)
	typeExclusion := false
	addPackage := func(pkg string, filters scanFilters) {
		typeExclusion = typeExclusion || filters.typeExclude
		for _, name := range names {
			if underPackage(name, pkg) && ix.classpathScanCanSee(name, pkg) {
				a.classes[name] = true
				if issue := ix.scanDefinitionIssue(name, pkg); issue != "" {
					problems = append(problems, name+": registration scope can see alternate class definitions: "+issue)
					continue
				}
				c := ix.App.Classes[name].Class
				if !independentClass(c) || c.Access&(classfile.AccInterface|classfile.AccAnnotation) != 0 || !ix.scanIncludes(c, filters) {
					continue
				}
				if c.Access&classfile.AccAbstract != 0 {
					for _, m := range c.Methods {
						if ix.Has(m.Annotations, "org/springframework/beans/factory/annotation/Lookup") {
							problems = append(problems, name+": abstract component uses @Lookup")
						}
					}
					continue
				}
				scanned[name] = true
				addBean(name)
			}
		}
	}
	addBean(start)
	// A directly declared ComponentScan hides the Boot meta-annotation's
	// scan on the same class. Process it before adding the default package.
	if !hasDirectAnnotation(ix.App.Classes[start].Class, annScan) {
		var scans []*classfile.Annotation
		if boot := ix.App.Classes[annBoot]; boot != nil && ix.App.OrdinaryClass(annBoot) {
			for _, ann := range boot.Class.Annotations {
				if ann.Visible && ann.TypeName() == annScan {
					scans = append(scans, ann)
				}
			}
		}
		if len(scans) != 1 {
			return ScanAttestation{}, []string{"@SpringBootApplication must declare one readable @ComponentScan"}
		}
		filters, err := ix.readScanFilters(scans[0], defaults)
		if err != nil {
			return ScanAttestation{}, []string{err.Error()}
		}
		pkgs, ok := ix.literalScanPackages(start, scans[0])
		if !ok || len(pkgs) != 1 || pkgs[0] != base {
			return ScanAttestation{}, []string{"unsupported @SpringBootApplication scan base packages"}
		}
		addPackage(base, filters)
	}

	for len(todo) != 0 {
		name := todo[0]
		todo = todo[1:]
		if issue := ix.App.ClassIssue(name); issue != "" {
			problems = append(problems, name+": registration scope can see alternate class definitions: "+issue)
			continue
		}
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
					// A condition the wiring table answers true lets the
					// registration through; one it cannot answer is named.
					if cc := condition(name); cc.Outcome != ConditionActive || !independentClass(e.Class) {
						reason := name + ": conditional or dependent registration via @" + path.Base(kind)
						if cc.Outcome != ConditionActive {
							reason += " (" + cc.Why + ")"
						}
						problems = append(problems, reason)
						continue
					}
					switch kind {
					case annScan:
						filters, err := ix.readScanFilters(ann, defaults)
						if err != nil {
							problems = append(problems, name+": "+err.Error())
						} else if pkgs, ok := ix.literalScanPackages(name, ann); ok {
							for _, pkg := range pkgs {
								addPackage(pkg, filters)
							}
						} else {
							problems = append(problems, name+": @ComponentScan must use literal packages and supported scan settings")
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
							a.explicit[target] = true
							addBean(target)
						}
					case annPropertySource:
						if present, reason := ix.checkPropertySource(ann); reason != "" {
							problems = append(problems, name+": @PropertySource "+reason)
						} else {
							a.propertySources = append(a.propertySources, present...)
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
		if typeExclusion && name != typeExcludeFilter && ix.IsA(name, typeExcludeFilter) {
			problems = append(problems, name+": a TypeExcludeFilter can change the component scan")
		}
		if typeExclusion && a.beans[name] {
			for _, m := range ix.App.Classes[name].Class.Methods {
				if !ix.Has(m.Annotations, AnnBean) {
					continue
				}
				_, result := classfile.SplitDescriptor(m.Descriptor)
				if result == "L"+typeExcludeFilter+";" || m.Code != nil && m.Code.ReturnAllocation == typeExcludeFilter {
					problems = append(problems, name+"."+m.Name+": @Bean provides a TypeExcludeFilter")
				}
			}
		}
		if !scanned[name] || a.inactive[name] {
			continue
		}
		bean, ok := ix.scanBeanName(name)
		if !ok {
			problems = append(problems, name+": scanned stereotypes declare conflicting bean names")
			continue
		}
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

// A supported scan uses Spring's annotation bean-name generator. Track
// conventional values and Component aliases, including the JSR stereotypes
// recognized by Spring 6 and 7. Conflicting names need registrar evidence.
func (ix *Index) scanBeanName(name string) (string, bool) {
	var values []string
	for _, ann := range ix.App.Classes[name].Class.Annotations {
		if !ann.Visible {
			continue
		}
		switch ann.TypeName() {
		case "jakarta/inject/Named", "javax/inject/Named", "jakarta/annotation/ManagedBean", "javax/annotation/ManagedBean":
			values = append(values, directAttrs(ann).Attrs.String("value"))
		default:
			if component := ix.Find([]*classfile.Annotation{ann}, AnnComponent); component != nil {
				values = append(values, component.Attrs.String("value"), directAttrs(ann).Attrs.String("value"))
			}
		}
	}
	var chosen string
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		if chosen != "" && chosen != value {
			return "", false
		}
		chosen = value
	}
	if chosen == "" {
		chosen = decapitalize(shortName(name))
	}
	return chosen, true
}

// scanDefinitionIssue says why the class-path scan of pkg cannot take the
// class as one definition, or "" when it can. Spring's scan reads every
// copy of a class it can see, so a shadowed copy that the scan sees is
// read as well as the one the class path loads: they are one definition
// only when they are byte-identical or when the scan reads the same
// thing from both (see scanView). Otherwise the scan registers a bean
// from a body that does not load, and the copies stay refused, named.
func (ix *Index) scanDefinitionIssue(name, pkg string) string {
	if issue := ix.App.ClassIssue(name); issue != "" {
		return issue
	}
	conflict := ix.App.ClassConflict(name)
	if conflict == "" {
		return ""
	}
	loaded := readScanView(ix.App.Classes[name].Class)
	for _, alternate := range ix.App.Alternates(name) {
		visible := alternate.Origin == appjar.OriginApp || ix.App.LibDirectories[alternate.Origin][pkg]
		if visible && !reflect.DeepEqual(loaded, readScanView(alternate.Class)) {
			return "the scan of " + pkg + " reads the copies differently: " + conflict
		}
	}
	return ""
}

// scanView is what component scanning and its conditions read from a class
// file without loading it: its kind, supertypes, nesting, and the
// annotations of the class and its methods (@Lookup, @Bean).
type scanView struct {
	Access      uint16
	Super       string
	Interfaces  []string
	Inner       []classfile.InnerClass
	Annotations []*classfile.Annotation
	Methods     []methodView
}

type methodView struct {
	Name, Descriptor string
	Access           uint16
	Annotations      []*classfile.Annotation
}

func readScanView(c *classfile.Class) scanView {
	v := scanView{Access: c.Access, Super: c.Super, Interfaces: c.Interfaces, Inner: c.InnerClasses, Annotations: c.Annotations}
	for _, m := range c.Methods {
		v.Methods = append(v.Methods, methodView{m.Name, m.Descriptor, m.Access, m.Annotations})
	}
	return v
}

func (ix *Index) classpathScanCanSee(name, pkg string) bool {
	e := ix.App.Classes[name]
	if e.Origin == appjar.OriginApp || ix.App.LibDirectories[e.Origin][pkg] {
		return true
	}
	for _, alternate := range ix.App.Alternates(name) {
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
	if !ix.App.OrdinaryClass(name) {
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
	scan := directAttrs(ann)
	for key := range scan.Attrs {
		switch key {
		case "value", "basePackages", "basePackageClasses", "useDefaultFilters", "includeFilters", "excludeFilters":
		default:
			return nil, false
		}
	}
	ix.fillDefaults(scan)
	attrs := scan.Attrs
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
		if i < 1 || !ix.App.OrdinaryClass(name) {
			return nil, false
		}
		packages = append(packages, name[:i])
	}
	return packages, true
}

// checkPropertySource returns the packaged resources the declaration reads,
// or the reason it is unsupported. With ignoreResourceNotFound, a location
// that no class-path entry holds adds no properties and is not read; a
// present one is read, and an ambiguous one is still a gap.
func (ix *Index) checkPropertySource(ann *classfile.Annotation) ([]string, string) {
	attrs := directAttrs(ann).Attrs
	for key := range attrs {
		if key != "value" && key != "ignoreResourceNotFound" {
			return nil, "uses unsupported attribute " + key
		}
	}
	_, flagged := attrs["ignoreResourceNotFound"]
	if _, isBool := attrs["ignoreResourceNotFound"].(bool); flagged && !isBool {
		return nil, "uses an ignoreResourceNotFound that is not a literal"
	}
	ignoreMissing := attrs.Bool("ignoreResourceNotFound")
	names := attrs.Strings("value")
	if len(names) == 0 {
		return nil, "must name a fixed packaged .properties resource"
	}
	var present []string
	for _, location := range names {
		name, ok := strings.CutPrefix(location, "classpath:")
		name = strings.TrimPrefix(name, "/")
		if !ok || path.Ext(name) != ".properties" || path.Clean(name) != name ||
			strings.HasPrefix(name, "../") || strings.ContainsAny(name, "$#{}*?\\:") {
			return nil, "uses an unsupported resource " + location
		}
		data, appFile := ix.App.Resources[name]
		libraries := ix.App.LibMeta[name]
		switch {
		case appFile && len(libraries) == 0:
		case !appFile && len(libraries) == 1:
			data = libraries[0].Data
		case ignoreMissing && !appFile && len(libraries) == 0 && !ix.App.LibResources[name]:
			continue // Spring skips it: no properties are added
		default:
			return nil, "resource is missing or ambiguous: " + location
		}
		if slices.Contains(ix.App.DuplicateConfiguration, name) {
			return nil, "resource has duplicate application entries: " + location
		}
		docs, err := config.PackagedPropertyDocuments(data, false)
		if err != nil {
			return nil, "cannot read " + location + ": " + err.Error()
		}
		for _, doc := range docs {
			for _, p := range doc {
				key := routingPropertyKey(p.Key)
				if strings.HasPrefix(key, "spring") || strings.HasPrefix(key, "server") || strings.HasPrefix(key, "management") {
					return nil, location + " contains configuration that may change registration: " + p.Key
				}
			}
		}
		present = append(present, location)
	}
	return present, ""
}
