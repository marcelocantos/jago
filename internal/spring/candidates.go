// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/wiring"
)

const (
	condPkg                = "org/springframework/boot/autoconfigure/condition/"
	annConditional         = "org/springframework/context/annotation/Conditional"
	annProfile             = "org/springframework/context/annotation/Profile"
	annImport              = "org/springframework/context/annotation/Import"
	annComponentScan       = "org/springframework/context/annotation/ComponentScan"
	annPrimary             = "org/springframework/context/annotation/Primary"
	annFallback            = "org/springframework/context/annotation/Fallback"
	annEnableAutoConfig    = "org/springframework/boot/autoconfigure/EnableAutoConfiguration"
	annSpringBootApp       = "org/springframework/boot/autoconfigure/SpringBootApplication"
	annAutoConfiguration   = "org/springframework/boot/autoconfigure/AutoConfiguration"
	annAutoConfigureAfter  = "org/springframework/boot/autoconfigure/AutoConfigureAfter"
	annAutoConfigureBefore = "org/springframework/boot/autoconfigure/AutoConfigureBefore"
	annAutoConfigureOrder  = "org/springframework/boot/autoconfigure/AutoConfigureOrder"
	annEnableConfigProps   = "org/springframework/boot/context/properties/EnableConfigurationProperties"
	annConfigProps         = "org/springframework/boot/context/properties/ConfigurationProperties"
	annConfigPropsScan     = "org/springframework/boot/context/properties/ConfigurationPropertiesScan"
	autoConfigImports      = "META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports"
)

// Universe is every bean definition Spring could register for an
// application on its fixed class path, in registration order, with
// the conditions on each as guards. It is read from class files; no
// configuration is consulted, so it holds for every configuration.
type Universe struct {
	Candidates []*wiring.Candidate
	// Gates are the conditions on each configuration class.
	Gates map[string]*wiring.Gate
	// Dynamic lists the import selectors and registrars met on the
	// way: definition-phase code that registers beans programmatically
	// and that this static reading cannot see through.
	Dynamic []DynamicImport
	// WebApplication is the application type the class path implies.
	WebApplication string
	// MainClass is the application's start class.
	MainClass string
	// AutoConfigurations are the auto-configuration classes on the
	// class path after static exclusions, in Boot's sorted order.
	AutoConfigurations []string
	// Notes are things the reading could not follow, each named.
	Notes []string
}

// DynamicImport is one import selector or registrar.
type DynamicImport struct {
	Class  string
	Kind   string // selector, deferred-selector, registrar
	Source string // the class that imports it
	Guards []wiring.Guard
	// Modelled is set when packs/participants.yaml says what it
	// contributes and the universe holds that contribution; otherwise
	// Why says why it is not followed.
	Modelled bool
	Why      string
}

type universeBuilder struct {
	ix       *Index
	u        *Universe
	seenCfg  map[string]bool
	seenName map[string]bool
	autoSet  map[string]bool
	// regPriority and regIndex track the names participants register.
	regPriority map[string]int
	regIndex    map[string]int
	// pending are registrars' registrations waiting for the end of the
	// importing class's own definitions.
	pending []func()
	// ambiguous logs conditions the class path alone does not decide: a
	// name the JDK may supply, a resource it cannot read, a Java version that
	// belongs to the runtime. It records; the universe ignores it.
	ambiguous []string
	// notes holds, for each guard the last top-level conditions call
	// returned, the ambiguous entries that guard's own annotation logged.
	// A reader that decides conditions from the fold table (ClassCondition)
	// names a guard with notes instead of deciding it, and decides the rest.
	notes [][]string
	// composing guards against a cycle of composed annotations.
	composing map[string]bool
}

func declaresAliasFor(c *classfile.Class) bool {
	for _, m := range c.Methods {
		for _, a := range m.Annotations {
			if a.TypeName() == aliasFor {
				return true
			}
		}
	}
	return false
}

// Candidates reads the universe of bean candidates.
func (ix *Index) Candidates() *Universe {
	b := &universeBuilder{ix: ix, u: &Universe{Gates: map[string]*wiring.Gate{}}, seenCfg: map[string]bool{}, seenName: map[string]bool{}, autoSet: map[string]bool{}}
	b.u.WebApplication = ix.webApplication()
	main := ix.mainClass()
	b.u.MainClass = main
	if main == "" {
		b.u.Notes = append(b.u.Notes, "no start class found: not a Spring Boot executable jar and no @SpringBootApplication class")
		return b.u
	}
	mainEntry := ix.App.Classes[main]
	if mainEntry == nil || mainEntry.Class == nil {
		b.u.Notes = append(b.u.Notes, "start class "+main+" could not be read")
		return b.u
	}
	autos := ix.autoConfigurations(main, b.u)
	for _, a := range autos {
		b.autoSet[a] = true
	}
	b.u.AutoConfigurations = autos

	// What the application context and Boot's initialisers register
	// before any configuration class is read.
	if ix.Participants != nil {
		for _, r := range ix.Participants.Context {
			if !b.presentAll(r.IfPresent) || b.presentAny(r.IfAbsent) {
				continue
			}
			b.add(&wiring.Candidate{Name: r.Name, Type: r.Type, Source: contextSource})
		}
	}
	// The main class is registered first, by SpringApplication.
	b.add(&wiring.Candidate{Name: decapitalize(shortName(main)), Type: main, Source: main})
	// Component scanning registers scanned classes as it finds them,
	// before any configuration class's bean methods are loaded.
	mainAnns := ix.App.Classes[main].Class.Annotations
	var scanned []string
	for _, scan := range ix.FindAll(mainAnns, annComponentScan) {
		pkgs := append(scan.Attrs.Strings("basePackages"), scan.Attrs.Strings("value")...)
		for _, c := range scan.Attrs.Classes("basePackageClasses") {
			pkgs = append(pkgs, strings.ReplaceAll(pkgOf(c), "/", "."))
		}
		if len(pkgs) == 0 {
			pkgs = []string{strings.ReplaceAll(pkgOf(main), "/", ".")}
		}
		scanned = append(scanned, ix.scan(pkgs, b.autoSet, main)...)
	}
	if !ix.Has(mainAnns, annComponentScan) {
		b.u.Notes = append(b.u.Notes, "start class has no @ComponentScan: nothing scanned")
	}
	for _, name := range scanned {
		entry := ix.App.Classes[name]
		if entry == nil || entry.Class == nil {
			b.u.Notes = append(b.u.Notes, "scanned class "+name+" could not be read")
			continue
		}
		c := entry.Class
		b.add(&wiring.Candidate{
			Name: ix.componentName(name), Type: name, Source: name,
			Primary: ix.Has(c.Annotations, annPrimary), Fallback: ix.Has(c.Annotations, annFallback),
			Guards: b.conditions(c.Annotations, name, ""),
		})
	}
	if ix.Has(mainAnns, annConfigPropsScan) {
		for _, name := range ix.App.AppClasses() {
			c := ix.App.Classes[name].Class
			if cp := ix.Find(c.Annotations, annConfigProps); cp != nil && !ix.Has(c.Annotations, AnnComponent) {
				b.configProps(name, name, nil)
			}
		}
	}
	// Then configuration classes load in parse order: the start class
	// and what it scans and imports, then auto-configurations.
	b.config(main, "", false, nil)
	for _, name := range scanned {
		b.config(name, "", false, nil)
	}
	for _, a := range autos {
		dotted := strings.ReplaceAll(a, "/", ".")
		b.config(a, "", true, []wiring.Guard{{Kind: wiring.Custom, Class: "jago/NotExcluded", Source: a, Why: "spring.autoconfigure.exclude does not list " + dotted, Attrs: map[string]string{"class": dotted}}})
	}
	return b.u
}

func (b *universeBuilder) add(c *wiring.Candidate) {
	if c.Types == nil {
		c.Types = append([]string{c.Type}, b.ix.Supers(c.Type)...)
	}
	sortGuards(c.Guards)
	b.u.Candidates = append(b.u.Candidates, c)
}

// sortGuards orders guards as Spring orders conditions: what the class
// path decides first, bean conditions last. The conjunction is the
// same in any order; the order decides which guard is reported and
// whether an opaque condition is reached at all.
func sortGuards(gs []wiring.Guard) {
	rank := func(g wiring.Guard) int {
		switch g.Kind {
		case wiring.OnGate:
			return -1
		case wiring.Folded, wiring.Asserted:
			return 0
		case wiring.OnWebApplication, wiring.OnNotWebApplication:
			return 1
		case wiring.OnProperty, wiring.OnProfile, wiring.OnThreading:
			return 2
		case wiring.Custom:
			return 3
		}
		return 4
	}
	sort.SliceStable(gs, func(i, j int) bool { return rank(gs[i]) < rank(gs[j]) })
}

// config processes one configuration class: its gate, nested
// configuration classes, imports, properties beans, then its bean
// methods. importer is the configuration class that nests or imports
// it, "" for a class found by scanning or listed as an
// auto-configuration.
func (b *universeBuilder) config(name, importer string, registerSelf bool, extra []wiring.Guard) {
	e, ok := b.ix.App.Classes[name]
	if !ok {
		b.u.Notes = append(b.u.Notes, "configuration class not on the class path: "+name)
		return
	}
	c := e.Class
	gate := b.u.Gates[name]
	if gate == nil {
		gate = &wiring.Gate{Guards: append(append([]wiring.Guard{}, extra...), b.conditions(c.Annotations, name, "")...)}
		sortGuards(gate.Guards)
		b.u.Gates[name] = gate
	}
	if importer != "" {
		dup := false
		for _, i := range gate.Importers {
			dup = dup || i == importer
		}
		if !dup {
			gate.Importers = append(gate.Importers, importer)
		}
	}
	if b.seenCfg[name] {
		return
	}
	b.seenCfg[name] = true
	if foldedFalse(gate.Guards) {
		// The class path rules it out for every configuration.
		return
	}
	gated := []wiring.Guard{{Kind: wiring.OnGate, Gate: name, Source: name, Why: "configuration class " + strings.ReplaceAll(name, "/", ".") + " is accepted"}}
	mark := len(b.pending)
	// Member classes first, as ConfigurationClassParser does, the
	// class's own then its superclasses' (it processes a superclass as
	// part of the class).
	for cur, ok := e, true; ok; cur, ok = b.ix.App.Classes[cur.Class.Super] {
		if strings.HasPrefix(cur.Class.Name, "java/") {
			break
		}
		for _, ic := range cur.Class.InnerClasses {
			if ic.Outer != cur.Class.Name || ic.Inner == cur.Class.Name {
				continue
			}
			if b.ix.isConfigCandidate(ic.Inner) {
				b.config(ic.Inner, name, true, nil)
			}
		}
	}
	for _, target := range b.ix.Imports(c.Annotations) {
		b.importTarget(target, name, c, gated)
	}
	if registerSelf {
		b.add(&wiring.Candidate{Name: b.importedName(name), Type: name, Source: name, Guards: append([]wiring.Guard{}, gated...)})
	}
	for _, ecp := range b.ix.FindAll(c.Annotations, annEnableConfigProps) {
		for _, target := range ecp.Attrs.Classes("value") {
			b.configProps(target, name, gated)
		}
	}
	// Bean methods, the class's own then its superclasses'.
	for cur, ok := e, true; ok; cur, ok = b.ix.App.Classes[cur.Class.Super] {
		for _, m := range cur.Class.Methods {
			bean := b.ix.Find(m.Annotations, AnnBean)
			if bean == nil {
				continue
			}
			_, ret := classfile.SplitDescriptor(m.Descriptor)
			typ := strings.TrimSuffix(strings.TrimPrefix(ret, "L"), ";")
			bname := m.Name
			if n := append(bean.Attrs.Strings("name"), bean.Attrs.Strings("value")...); len(n) > 0 {
				bname = n[0]
			}
			g := append(append([]wiring.Guard{}, gated...), b.conditions(m.Annotations, name+"#"+m.Name, typ)...)
			b.add(&wiring.Candidate{
				Name: bname, Type: typ, Source: name + "#" + m.Name,
				Primary: b.ix.Has(m.Annotations, annPrimary), Fallback: b.ix.Has(m.Annotations, annFallback),
				Guards: g,
			})
		}
	}
	// Then the registrars this class imported.
	pending := b.pending[mark:]
	b.pending = b.pending[:mark]
	for _, f := range pending {
		f()
	}
}

// contextSource is the source of the beans the context registers itself.
const contextSource = "jago/context"

// importedName is the bean name of an imported configuration class: the
// value of its stereotype, else its binary name.
func (b *universeBuilder) importedName(class string) string {
	e, ok := b.ix.App.Classes[class]
	if ok {
		for _, a := range e.Class.Annotations {
			if a.TypeName() != AnnComponent && !b.ix.Has([]*classfile.Annotation{a}, AnnComponent) {
				continue
			}
			for _, el := range a.Elements {
				if el.Name == "value" {
					if v, ok := el.Value.Const.(string); ok && v != "" {
						return v
					}
				}
			}
		}
	}
	return strings.ReplaceAll(class, "/", ".")
}

func (b *universeBuilder) present(n string) bool {
	n = strings.ReplaceAll(n, ".", "/")
	_, ok := b.ix.App.Classes[n]
	return ok
}

func (b *universeBuilder) presentAll(ns []string) bool {
	for _, n := range ns {
		if !b.present(n) {
			return false
		}
	}
	return true
}

func (b *universeBuilder) presentAny(ns []string) bool {
	for _, n := range ns {
		if b.present(n) {
			return true
		}
	}
	return false
}

// importTarget handles one class an @Import (or a modelled selector)
// names: a configuration class is read; a selector or registrar is
// followed when packs/participants.yaml models it, and recorded as
// unfollowed otherwise.
//
// A registrar's bean definitions are registered after the importing
// class's own bean methods, as ConfigurationClassBeanDefinitionReader
// does: they are appended to b.pending and config flushes them.
func (b *universeBuilder) importTarget(target, importer string, importerClass *classfile.Class, gated []wiring.Guard) {
	kind := ""
	switch {
	case b.ix.IsA(target, "org/springframework/context/annotation/DeferredImportSelector"):
		if target == "org/springframework/boot/autoconfigure/AutoConfigurationImportSelector" {
			return // the auto-configurations, read from the .imports files
		}
		kind = "deferred-selector"
	case b.ix.IsA(target, "org/springframework/context/annotation/ImportSelector"):
		kind = "selector"
	case b.ix.IsA(target, "org/springframework/context/annotation/ImportBeanDefinitionRegistrar"):
		kind = "registrar"
	default:
		b.config(target, importer, true, nil)
		return
	}
	d := DynamicImport{Class: target, Kind: kind, Source: importer, Guards: gated}
	var p *packs.Participant
	if b.ix.Participants != nil {
		p = b.ix.Participants.Imports[target]
	}
	if p == nil {
		d.Why = "not modelled in packs/participants.yaml" // config:ok: a message
		b.u.Dynamic = append(b.u.Dynamic, d)
		return
	}
	for _, class := range sortedMapKeys(p.Origins) {
		entry := b.ix.App.Classes[class]
		if entry == nil || entry.Origin != p.Origins[class] || !b.ix.App.OrdinaryClass(class) {
			d.Why = fmt.Sprintf("model requires a single definition of %s from %s", class, p.Origins[class])
			b.u.Dynamic = append(b.u.Dynamic, d)
			return
		}
	}
	// The enabling annotation's attributes the model covers.
	for _, k := range sortedMapKeys(p.When) {
		ann, attr, _ := strings.Cut(k, ".")
		want := p.When[k]
		got := ""
		if m := b.findAnnotationBySimpleName(importerClass, ann); m != nil {
			got = attrText(m, attr)
		}
		if got == "" {
			continue // the annotation's default, which the model covers
		}
		if got != want {
			d.Why = fmt.Sprintf("modelled only for %s = %s, and %s says %s", k, want, strings.ReplaceAll(importer, "/", "."), got)
			b.u.Dynamic = append(b.u.Dynamic, d)
			return
		}
	}
	d.Why = p.Residue
	d.Modelled = p.Residue == ""
	b.u.Dynamic = append(b.u.Dynamic, d)
	for _, r := range p.Registers {
		if !b.presentAll(r.IfPresent) || b.presentAny(r.IfAbsent) || !b.when(r.When, importerClass) {
			continue
		}
		guards := append([]wiring.Guard{}, gated...)
		if r.IfBean != "" {
			guards = append(guards, wiring.Guard{Kind: wiring.OnBean, BeanNames: []string{r.IfBean}, Source: target, Why: "registered by " + strings.ReplaceAll(target, "/", ".") + " only when bean " + r.IfBean + " is"})
		}
		c, priority := &wiring.Candidate{Name: r.Name, Type: r.Type, Source: target, Guards: guards}, r.Priority
		b.pending = append(b.pending, func() {
			if r.UniqueBase != "" {
				// BeanDefinitionReaderUtils.uniqueBeanName starts at
				// zero. Even a conditional predecessor can change the
				// suffix. Leave that case to the open registrar.
				c.Name = r.UniqueBase + "#0"
				for _, prev := range b.u.Candidates {
					if prev.Name == c.Name {
						b.u.Notes = append(b.u.Notes, target+" cannot predict a unique name for "+r.UniqueBase)
						return
					}
				}
			}
			b.addRegistration(c, priority)
		})
	}
	var more []string
	for _, imp := range p.Imports {
		if b.presentAll(imp.IfPresent) && !b.presentAny(imp.IfAbsent) && b.when(imp.When, importerClass) {
			more = append(more, imp.Class)
		}
	}
	if p.ImportsFromResource != "" {
		var lines []byte
		for _, f := range libMetaFiles(b.ix.App, p.ImportsFromResource) {
			lines = append(append(lines, f.Data...), '\n')
		}
		if data, ok := resourceData(b.ix.App, p.ImportsFromResource); ok {
			lines = append(lines, data...)
		}
		for _, line := range strings.Split(string(lines), "\n") {
			if i := strings.IndexByte(line, '#'); i >= 0 {
				line = line[:i]
			}
			if line = strings.TrimSpace(line); line != "" && b.present(line) {
				more = append(more, strings.ReplaceAll(line, ".", "/"))
			}
		}
	}
	for _, fi := range p.ImportsFromFactories {
		if !b.presentAll(fi.IfPresent) {
			continue
		}
		files := append([]appjar.LibFile{}, b.ix.App.LibMeta["META-INF/spring.factories"]...)
		if data, ok := b.ix.App.Resources["META-INF/spring.factories"]; ok {
			files = append(files, appjar.LibFile{Data: data})
		}
		for _, f := range files {
			for _, v := range parseFactories(f.Data)[fi.Key] {
				if b.present(v) {
					more = append(more, strings.ReplaceAll(v, ".", "/"))
				}
			}
		}
	}
	for _, imp := range dedupe(more) {
		if b.excluded(imp, p.ExcludeAnnotated) {
			continue
		}
		b.importTarget(imp, importer, importerClass, gated)
	}
}

// when checks conditions on the enabling annotation's attributes
// ("EnableAspectJAutoProxy.proxyTargetClass": "true"). "*" stands for
// any annotation on the class (AutoProxyRegistrar reads every
// annotation that has the attribute).
func (b *universeBuilder) when(conds map[string]string, importerClass *classfile.Class) bool {
	for _, k := range sortedMapKeys(conds) {
		ann, attr, _ := strings.Cut(k, ".")
		ok := false
		if ann == "*" {
			for _, a := range importerClass.Annotations {
				if m := b.ix.Find([]*classfile.Annotation{a}, a.TypeName()); m != nil && attrText(m, attr) == conds[k] {
					ok = true
				}
			}
		} else if m := b.findAnnotationBySimpleName(importerClass, ann); m != nil {
			ok = attrText(m, attr) == conds[k]
		}
		if !ok {
			return false
		}
	}
	return true
}

func attrText(m *Merged, attr string) string {
	if es := m.Attrs.Enums(attr); len(es) > 0 {
		return es[0]
	}
	if m.Attrs[attr] == nil {
		return ""
	}
	return renderAttr(m.Attrs[attr])
}

// excluded reports whether a class carries an annotation attribute the
// participant drops ("ManagementContextConfiguration.value: CHILD").
func (b *universeBuilder) excluded(class string, rules map[string]string) bool {
	e, ok := b.ix.App.Classes[class]
	if !ok {
		return false
	}
	for _, k := range sortedMapKeys(rules) {
		ann, attr, _ := strings.Cut(k, ".")
		m := b.findAnnotationBySimpleName(e.Class, ann)
		if m == nil {
			continue
		}
		if attrText(m, attr) == rules[k] {
			return true
		}
	}
	return false
}

// findAnnotationBySimpleName finds an annotation on a class, directly
// or as a meta-annotation, by its simple name.
func (b *universeBuilder) findAnnotationBySimpleName(c *classfile.Class, simple string) *Merged {
	if c == nil {
		return nil
	}
	for _, a := range c.Annotations {
		var found *Merged
		visited := map[string]bool{}
		var visit func(a *classfile.Annotation)
		visit = func(a *classfile.Annotation) {
			if found != nil {
				return
			}
			t := a.TypeName()
			if t[strings.LastIndexByte(t, '/')+1:] == simple {
				found = b.ix.Find([]*classfile.Annotation{a}, t)
				return
			}
			if visited[t] || strings.HasPrefix(t, "java/") {
				return
			}
			visited[t] = true
			if e, ok := b.ix.App.Classes[t]; ok {
				for _, m := range e.Class.Annotations {
					visit(m)
				}
			}
		}
		visit(a)
		if found != nil {
			// Attributes on the class's own annotation override.
			return found
		}
	}
	return nil
}

// addRegistration adds a bean a participant registers. A name already
// registered by a participant keeps one definition whose type is the
// highest priority's (AopConfigUtils escalates the auto-proxy creator
// this way): the higher-priority candidate is placed where the name was
// first registered, so it wins when its importer is accepted.
func (b *universeBuilder) addRegistration(c *wiring.Candidate, priority int) {
	if b.regPriority == nil {
		b.regPriority = map[string]int{}
		b.regIndex = map[string]int{}
	}
	if i, ok := b.regIndex[c.Name]; ok {
		if priority > b.regPriority[c.Name] {
			c.Types = append([]string{c.Type}, b.ix.Supers(c.Type)...)
			sortGuards(c.Guards)
			cs := b.u.Candidates
			b.u.Candidates = append(cs[:i:i], append([]*wiring.Candidate{c}, cs[i:]...)...)
			for n, j := range b.regIndex {
				if j >= i {
					b.regIndex[n] = j + 1
				}
			}
			b.regIndex[c.Name] = i
			b.regPriority[c.Name] = priority
			return
		}
		// A lower or equal priority still registers the name when its
		// importer is the only one accepted.
		b.add(c)
		return
	}
	b.regIndex[c.Name] = len(b.u.Candidates)
	b.regPriority[c.Name] = priority
	b.add(c)
}

func sortedMapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (b *universeBuilder) configProps(target, source string, guards []wiring.Guard) {
	name := strings.ReplaceAll(target, "/", ".")
	if e, ok := b.ix.App.Classes[target]; ok {
		if cp := b.ix.Find(e.Class.Annotations, annConfigProps); cp != nil {
			prefix := cp.Attrs.String("prefix")
			if prefix == "" {
				prefix = cp.Attrs.String("value")
			}
			if prefix != "" {
				name = prefix + "-" + name
			}
		}
	}
	b.add(&wiring.Candidate{Name: name, Type: target, Source: source, Guards: append([]wiring.Guard{}, guards...)})
}

func foldedFalse(gs []wiring.Guard) bool {
	for _, g := range gs {
		if g.Kind == wiring.Folded && !g.Value {
			return true
		}
	}
	return false
}

func (ix *Index) isConfigCandidate(name string) bool {
	e, ok := ix.App.Classes[name]
	if !ok || e.Class.Access&(classfile.AccInterface|classfile.AccAnnotation) != 0 {
		return false
	}
	anns := e.Class.Annotations
	if ix.Has(anns, AnnComponent) || ix.Has(anns, annComponentScan) || ix.Has(anns, annImport) || ix.Has(anns, "org/springframework/context/annotation/ImportResource") {
		return true
	}
	for _, m := range e.Class.Methods {
		if ix.Has(m.Annotations, AnnBean) {
			return true
		}
	}
	return false
}

// mainClass returns the start class named by the jar's manifest, or
// the application's @SpringBootApplication class.
func (ix *Index) mainClass() string {
	if mf, ok := ix.App.Resources["META-INF/MANIFEST.MF"]; ok {
		for _, line := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(string(mf), "\r\n", "\n"), "\n ", ""), "\n") {
			if v, ok := strings.CutPrefix(line, "Start-Class:"); ok {
				return strings.ReplaceAll(strings.TrimSpace(v), ".", "/")
			}
		}
	}
	for _, n := range ix.App.AppClasses() {
		if ix.Has(ix.App.Classes[n].Class.Annotations, annSpringBootApp) || ix.Has(ix.App.Classes[n].Class.Annotations, annEnableAutoConfig) {
			return n
		}
	}
	return ""
}

func (ix *Index) webApplication() string {
	has := func(n string) bool { _, ok := ix.App.Classes[n]; return ok }
	servlet := (has("jakarta/servlet/Servlet") || has("javax/servlet/Servlet")) && has("org/springframework/web/context/ConfigurableWebApplicationContext")
	mvc := has("org/springframework/web/servlet/DispatcherServlet")
	flux := has("org/springframework/web/reactive/DispatcherHandler")
	switch {
	case flux && !mvc && !has("org/glassfish/jersey/servlet/ServletContainer"):
		return "REACTIVE"
	case servlet:
		return "SERVLET"
	}
	return "NONE"
}

// scan returns the component classes under the base packages, in the
// order the scanner meets them (by class file path).
func (ix *Index) scan(pkgs []string, autos map[string]bool, main string) []string {
	var out []string
	for _, name := range ix.App.AppClasses() {
		if name == main {
			continue
		}
		in := false
		for _, p := range pkgs {
			p = strings.ReplaceAll(p, ".", "/")
			if p == "" || strings.HasPrefix(name, p+"/") {
				in = true
			}
		}
		if !in {
			continue
		}
		c := ix.App.Classes[name].Class
		if c.Access&(classfile.AccInterface|classfile.AccAbstract|classfile.AccAnnotation) != 0 {
			continue
		}
		if strings.Contains(name, "$") && !ix.isStaticNested(name) {
			continue
		}
		if !ix.Has(c.Annotations, AnnComponent) || autos[name] {
			continue
		}
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool { return out[i]+".class" < out[j]+".class" })
	return out
}

func (ix *Index) isStaticNested(name string) bool {
	c := ix.App.Classes[name].Class
	for _, ic := range c.InnerClasses {
		if ic.Inner == name {
			return ic.Access&classfile.AccStatic != 0
		}
	}
	return false
}

// componentName is the bean name of a scanned component: the
// stereotype's value, or the decapitalised short class name.
func (ix *Index) componentName(name string) string {
	c := ix.App.Classes[name].Class
	for _, a := range c.Annotations {
		t := a.TypeName()
		if t != AnnComponent && !ix.Has([]*classfile.Annotation{a}, AnnComponent) {
			continue
		}
		for _, el := range a.Elements {
			if el.Name == "value" {
				if s, ok := el.Value.Const.(string); ok && s != "" {
					return s
				}
			}
		}
	}
	return decapitalize(shortName(name))
}

func shortName(internal string) string {
	s := internal[strings.LastIndexByte(internal, '/')+1:]
	return strings.ReplaceAll(s, "$", ".")
}

// decapitalize is java.beans.Introspector.decapitalize.
func decapitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 || (len(r) > 1 && unicode.IsUpper(r[0]) && unicode.IsUpper(r[1])) {
		return s
	}
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

func pkgOf(internal string) string {
	if i := strings.LastIndexByte(internal, '/'); i >= 0 {
		return internal[:i]
	}
	return ""
}

// autoConfigurations lists the auto-configuration classes in Boot's
// order: by name, then @AutoConfigureOrder, then before/after.
func (ix *Index) autoConfigurations(main string, u *Universe) []string {
	entry := ix.App.Classes[main]
	if entry == nil || entry.Class == nil {
		return nil
	}
	mainAnns := entry.Class.Annotations
	enable := ix.Find(mainAnns, annEnableAutoConfig)
	if enable == nil {
		return nil
	}
	set := map[string]bool{}
	addLines := func(data []byte) {
		for _, line := range strings.Split(string(data), "\n") {
			if i := strings.IndexByte(line, '#'); i >= 0 {
				line = line[:i]
			}
			if line = strings.TrimSpace(line); line != "" {
				set[strings.ReplaceAll(line, ".", "/")] = true
			}
		}
	}
	for _, f := range ix.App.LibMeta[autoConfigImports] {
		addLines(f.Data)
	}
	if data, ok := ix.App.Resources[autoConfigImports]; ok {
		addLines(data)
	}
	// Boot 2 lists them in spring.factories.
	factories := append([]appjar.LibFile{}, ix.App.LibMeta["META-INF/spring.factories"]...)
	if data, ok := ix.App.Resources["META-INF/spring.factories"]; ok {
		factories = append(factories, appjar.LibFile{Data: data})
	}
	for _, f := range factories {
		for key, vals := range parseFactories(f.Data) {
			if key == "org.springframework.boot.autoconfigure.EnableAutoConfiguration" {
				for _, v := range vals {
					set[strings.ReplaceAll(v, ".", "/")] = true
				}
			}
		}
	}
	excluded := map[string]bool{}
	for _, src := range []*Merged{enable, ix.Find(mainAnns, annSpringBootApp)} {
		if src == nil {
			continue
		}
		for _, c := range src.Attrs.Classes("exclude") {
			excluded[c] = true
		}
		for _, n := range src.Attrs.Strings("excludeName") {
			excluded[strings.ReplaceAll(n, ".", "/")] = true
		}
	}
	var names []string
	for n := range set {
		if excluded[n] {
			continue
		}
		if _, ok := ix.App.Classes[n]; !ok {
			// A nested class may be listed with a dot before its simple
			// name, which ClassUtils.forName resolves as $.
			nested := n
			for i := strings.LastIndexByte(nested, '/'); i > 0; i = strings.LastIndexByte(nested[:i], '/') {
				nested = nested[:i] + "$" + nested[i+1:]
				if _, ok := ix.App.Classes[nested]; ok {
					break
				}
			}
			if _, ok := ix.App.Classes[nested]; !ok || excluded[nested] {
				u.Notes = append(u.Notes, "auto-configuration listed but not on the class path: "+n)
				continue
			}
			n = nested
		}
		names = append(names, n)
	}
	sort.Strings(names)

	order := map[string]int{}
	after := map[string][]string{}
	before := map[string][]string{}
	for _, n := range names {
		anns := ix.App.Classes[n].Class.Annotations
		if o := ix.Find(anns, annAutoConfigureOrder); o != nil {
			if v, ok := o.Attrs["value"].(int32); ok {
				order[n] = int(v)
			}
		}
		dots := func(ss []string) []string {
			out := make([]string, len(ss))
			for i, s := range ss {
				out[i] = strings.ReplaceAll(s, ".", "/")
			}
			return out
		}
		for _, a := range ix.FindAll(anns, annAutoConfigureAfter) {
			after[n] = append(after[n], a.Attrs.Classes("value")...)
			after[n] = append(after[n], dots(a.Attrs.Strings("name"))...)
		}
		for _, a := range ix.FindAll(anns, annAutoConfigureBefore) {
			before[n] = append(before[n], a.Attrs.Classes("value")...)
			before[n] = append(before[n], dots(a.Attrs.Strings("name"))...)
		}
		// @AutoConfiguration(after=..., before=...) aliases the two
		// annotations above; read it directly in case the alias
		// metadata is not on the class path.
		for _, a := range anns {
			if a.TypeName() != annAutoConfiguration {
				continue
			}
			d := directAttrs(a)
			after[n] = append(after[n], d.Attrs.Classes("after")...)
			after[n] = append(after[n], dots(d.Attrs.Strings("afterName"))...)
			before[n] = append(before[n], d.Attrs.Classes("before")...)
			before[n] = append(before[n], dots(d.Attrs.Strings("beforeName"))...)
		}
		after[n] = dedupe(after[n])
		before[n] = dedupe(before[n])
	}
	sort.SliceStable(names, func(i, j int) bool { return order[names[i]] < order[names[j]] })

	// AutoConfigurationSorter.sortByAnnotation.
	toSort := append([]string{}, names...)
	index := func(n string) int {
		for i, s := range toSort {
			if s == n {
				return i
			}
		}
		return -1
	}
	requestedAfter := func(cur string) []string {
		out := append([]string{}, after[cur]...)
		for _, n := range names {
			for _, bf := range before[n] {
				if bf == cur {
					out = append(out, n)
				}
			}
		}
		return dedupe(out)
	}
	var sorted []string
	inSorted := map[string]bool{}
	processing := map[string]bool{}
	var visit func(cur string)
	visit = func(cur string) {
		processing[cur] = true
		afters := requestedAfter(cur)
		sort.SliceStable(afters, func(i, j int) bool { return index(afters[i]) < index(afters[j]) })
		for _, a := range afters {
			if processing[a] {
				continue // a cycle; Boot throws, we keep going
			}
			if !inSorted[a] && index(a) >= 0 {
				visit(a)
			}
		}
		delete(processing, cur)
		if !inSorted[cur] {
			inSorted[cur] = true
			sorted = append(sorted, cur)
		}
	}
	for len(toSort) > 0 {
		cur := toSort[0]
		toSort = toSort[1:]
		visit(cur)
	}
	return sorted
}

func parseFactories(data []byte) map[string][]string {
	out := map[string][]string{}
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\\\n", "")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out[strings.TrimSpace(k)] = append(out[strings.TrimSpace(k)], x)
			}
		}
	}
	return out
}

var javaVersions = map[string]int{"EIGHT": 8, "NINE": 9, "TEN": 10, "ELEVEN": 11, "TWELVE": 12, "THIRTEEN": 13, "FOURTEEN": 14, "FIFTEEN": 15, "SIXTEEN": 16, "SEVENTEEN": 17, "EIGHTEEN": 18, "NINETEEN": 19, "TWENTY": 20, "TWENTY_ONE": 21, "TWENTY_TWO": 22, "TWENTY_THREE": 23, "TWENTY_FOUR": 24, "TWENTY_FIVE": 25, "TWENTY_SIX": 26}

// ReferenceJavaVersion is the Java version conditions on the Java
// version are folded against: the JDK the witness and the oracle's
// reference runs use.
const ReferenceJavaVersion = 21

// conditions turns the condition annotations on a class or bean method
// into guards. beanType is the bean method's return type, used when a
// bean condition names no type.
func (b *universeBuilder) conditions(anns []*classfile.Annotation, source, beanType string) []wiring.Guard {
	ix := b.ix
	var out []wiring.Guard
	// notes runs beside out: each guard gets what its own annotation
	// logged to b.ambiguous, so one runtime-decided condition does not
	// leave the guards beside it undecided.
	var notes [][]string
	mark := len(b.ambiguous)
	note := func() {
		for len(notes) < len(out) {
			notes = append(notes, append([]string(nil), b.ambiguous[mark:]...))
		}
		mark = len(b.ambiguous)
	}
	// present answers whether a class is on the class path, and whether
	// the answer is the runtime's (a name the JDK may or may not supply).
	present := func(n string) (found, runtime bool) {
		n = strings.ReplaceAll(n, ".", "/")
		if _, ok := ix.App.Classes[n]; ok {
			return true, false
		}
		if strings.HasPrefix(n, "java/") || isJDKJavax(n) {
			return true, false
		}
		return false, jdkMayProvide(n)
	}
	// classes folds @ConditionalOnClass (want true) or
	// @ConditionalOnMissingClass (want false) over names. One name decided
	// against the condition decides it false; only when none is does a
	// name the runtime supplies leave it undecided, and only then is it
	// logged as ambiguous.
	classes := func(names []string, want bool) bool {
		var runtime []string
		for _, n := range names {
			found, rt := present(n)
			switch {
			case rt:
				runtime = append(runtime, strings.ReplaceAll(n, "/", "."))
			case found != want:
				return false
			}
		}
		for _, n := range runtime {
			b.ambiguous = append(b.ambiguous, "the JDK may provide "+n)
		}
		return len(runtime) == 0
	}
	dotted := func(ss []string) string { return strings.ReplaceAll(strings.Join(ss, ", "), "/", ".") }
	for _, a := range anns {
		note()
		t := a.TypeName()
		d := directAttrs(a)
		ix.fillDefaults(d)
		at := d.Attrs
		short := "@" + t[strings.LastIndexByte(t, '/')+1:]
		switch t {
		case condPkg + "ConditionalOnClass":
			names := append(at.Classes("value"), at.Strings("name")...)
			out = append(out, wiring.Guard{Kind: wiring.Folded, Value: classes(names, true), Why: short + " " + dotted(names)})
		case condPkg + "ConditionalOnMissingClass":
			names := at.Strings("value")
			out = append(out, wiring.Guard{Kind: wiring.Folded, Value: classes(names, false), Why: short + " " + dotted(names)})
		case condPkg + "ConditionalOnProperty", condPkg + "ConditionalOnBooleanProperty":
			names := append(at.Strings("name"), at.Strings("value")...)
			g := wiring.Guard{Kind: wiring.OnProperty, Prefix: at.String("prefix"), Names: dedupe(names), MatchIfMissing: at.Bool("matchIfMissing")}
			if t == condPkg+"ConditionalOnBooleanProperty" {
				g.HavingValue = "true"
				if hv, ok := at["havingValue"].(bool); ok && !hv {
					g.HavingValue = "false"
				}
			} else {
				g.HavingValue = at.String("havingValue")
			}
			g.Why = fmt.Sprintf("%s prefix=%q name=%v havingValue=%q matchIfMissing=%v", short, g.Prefix, g.Names, g.HavingValue, g.MatchIfMissing)
			out = append(out, g)
		case condPkg + "ConditionalOnBean", condPkg + "ConditionalOnMissingBean", condPkg + "ConditionalOnSingleCandidate":
			kind := map[string]string{"ConditionalOnBean": wiring.OnBean, "ConditionalOnMissingBean": wiring.OnMissingBean, "ConditionalOnSingleCandidate": wiring.OnSingleCandidate}[t[len(condPkg):]]
			types := at.Classes("value")
			for _, n := range at.Strings("type") {
				if n != "" {
					types = append(types, strings.ReplaceAll(n, ".", "/"))
				}
			}
			g := wiring.Guard{Kind: kind, Types: types, BeanNames: at.Strings("name")}
			if len(at.Classes("annotation")) > 0 || len(at.Classes("parameterizedContainer")) > 0 || len(at.Classes("ignored")) > 0 || len(at.Strings("ignoredType")) > 0 {
				// Selection by annotation, container or exclusion is
				// not expressible as a type guard.
				out = append(out, wiring.Guard{Kind: wiring.Custom, Class: "org/springframework/boot/autoconfigure/condition/OnBeanCondition", Why: short + " with annotation, container or ignored types", Attrs: stringAttrs(at)})
				continue
			}
			if len(g.Types) == 0 && len(g.BeanNames) == 0 && beanType != "" {
				g.Types = []string{beanType}
			}
			g.Why = fmt.Sprintf("%s types=[%s] names=%v", short, dotted(g.Types), g.BeanNames)
			out = append(out, g)
		case condPkg + "ConditionalOnWebApplication":
			mode := "ANY"
			if e := at.Enums("type"); len(e) > 0 {
				mode = e[0]
			}
			out = append(out, wiring.Guard{Kind: wiring.OnWebApplication, Mode: mode, Why: short + " " + mode})
		case condPkg + "ConditionalOnNotWebApplication":
			out = append(out, wiring.Guard{Kind: wiring.OnNotWebApplication, Why: short})
		case condPkg + "ConditionalOnResource":
			ok := true
			for _, r := range at.Strings("resources") {
				if !strings.HasPrefix(r, "classpath:") && strings.Contains(r, ":") || strings.ContainsAny(r, "*?${") || strings.HasSuffix(r, "/") {
					b.ambiguous = append(b.ambiguous, "the resource "+r+" is not a plain class-path file")
				}
				r = strings.TrimPrefix(strings.TrimPrefix(r, "classpath:"), "/")
				ok = ok && hasResource(ix.App, r)
			}
			out = append(out, wiring.Guard{Kind: wiring.Folded, Value: ok, Why: short + " " + strings.Join(at.Strings("resources"), ", ")})
		case condPkg + "ConditionalOnJava":
			v := ReferenceJavaVersion
			if e := at.Enums("value"); len(e) > 0 {
				v = javaVersions[e[0]]
			}
			older := false
			if e := at.Enums("range"); len(e) > 0 {
				older = e[0] == "OLDER_THAN"
			}
			ok := ReferenceJavaVersion >= v
			if older {
				ok = ReferenceJavaVersion < v
			}
			b.ambiguous = append(b.ambiguous, "the Java version belongs to the runtime")
			out = append(out, wiring.Guard{Kind: wiring.Folded, Value: ok, Why: fmt.Sprintf("%s folded against Java %d", short, ReferenceJavaVersion)})
		case condPkg + "ConditionalOnWarDeployment":
			out = append(out, wiring.Guard{Kind: wiring.Folded, Value: false, Why: short + ": an executable jar is not a war deployment"})
		case condPkg + "ConditionalOnNotWarDeployment":
			out = append(out, wiring.Guard{Kind: wiring.Folded, Value: true, Why: short})
		case condPkg + "ConditionalOnCheckpointRestore":
			b.ambiguous = append(b.ambiguous, "checkpoint and restore belong to the runtime")
			out = append(out, wiring.Guard{Kind: wiring.Folded, Value: classes([]string{"org/crac/Resource"}, true), Why: short})
		case condPkg + "ConditionalOnThreading":
			mode := "PLATFORM"
			if e := at.Enums("value"); len(e) > 0 {
				mode = e[0]
			}
			out = append(out, wiring.Guard{Kind: wiring.OnThreading, Mode: mode, Why: short + " " + mode})
		case annProfile:
			out = append(out, wiring.Guard{Kind: wiring.OnProfile, Profiles: at.Strings("value"), Why: fmt.Sprintf("%s %v", short, at.Strings("value"))})
		case annConditional:
			for _, c := range at.Classes("value") {
				out = append(out, wiring.Guard{Kind: wiring.Custom, Class: c, Why: "@Conditional(" + strings.ReplaceAll(c, "/", ".") + ")"})
			}
		default:
			// A composed annotation carrying @Conditional (the
			// specialised Boot conditions and any the application
			// defines).
			if strings.HasPrefix(t, "java/lang/") {
				continue
			}
			if m := ix.Find([]*classfile.Annotation{a}, annProfile); m != nil {
				out = append(out, wiring.Guard{Kind: wiring.OnProfile, Profiles: m.Attrs.Strings("value"), Why: fmt.Sprintf("%s -> @Profile %v", short, m.Attrs.Strings("value"))})
				continue
			}
			// A composed annotation with no attributes of its own applies
			// its meta-annotations verbatim, so the table reads them as if
			// they were written on the element. One that forwards
			// attributes (@AliasFor) stays opaque.
			if ae := ix.App.Classes[t]; ae != nil && len(a.Elements) == 0 && !b.composing[t] && !declaresAliasFor(ae.Class) {
				if b.composing == nil {
					b.composing = map[string]bool{}
				}
				b.composing[t] = true
				inner := b.conditions(ae.Class.Annotations, source, beanType)
				delete(b.composing, t)
				if len(inner) != 0 {
					// Each inner guard keeps the notes its own annotation
					// logged, at any depth, not the whole tail.
					out = append(out, inner...)
					notes = append(notes, b.notes...)
					mark = len(b.ambiguous)
					continue
				}
			}
			for _, m := range ix.FindAll([]*classfile.Annotation{a}, annConditional) {
				for _, c := range m.Attrs.Classes("value") {
					out = append(out, wiring.Guard{Kind: wiring.Custom, Class: c, Why: short + " " + renderAttrs(at), Attrs: stringAttrs(at)})
				}
			}
		}
	}
	note()
	// Boot's nested conditions are evaluated from their member classes'
	// condition annotations, read like any other.
	var expanded []wiring.Guard
	var expandedNotes [][]string
	for i, g := range out {
		if g.Kind == wiring.Custom && g.Class == onJndiCondition {
			// JNDI is available to a JVM only through a provider named
			// by a jndi.properties resource or the
			// java.naming.factory.initial system property
			// (javax.naming.InitialContext); jndiProvider decides it.
			// Decided absent, the guard is false; otherwise it stays a
			// custom condition, which no reader decides, and says why.
			absent, why := b.ix.jndiProvider()
			if absent {
				expanded = append(expanded, wiring.Guard{Kind: wiring.Folded, Value: false, Why: g.Why + ": " + why})
				expandedNotes = append(expandedNotes, notes[i])
				continue
			}
			if why != "" && !strings.Contains(g.Why, why) { // a composed annotation reaches here twice
				g.Why += " (" + why + ")"
			}
		}
		// @ConditionalOnExpression over configuration alone is
		// evaluated in Go (wiring.ParseExpression); any other
		// expression keeps Boot's class and stays opaque.
		if g.Kind == wiring.Custom && g.Class == onExpressionCondition {
			if _, err := wiring.ParseExpression(g.Attrs["value"]); err == nil {
				g.Class = wiring.ExpressionCondition
			}
		}
		if g.Kind == wiring.Custom {
			if gs, ns, ok := b.nested(g.Class, source, beanType, 0); ok {
				for _, n := range ns {
					expandedNotes = append(expandedNotes, append(append([]string(nil), notes[i]...), n...))
				}
				expanded = append(expanded, gs...)
				continue
			}
		}
		expanded = append(expanded, g)
		expandedNotes = append(expandedNotes, notes[i])
	}
	out = expanded
	for i := range out {
		out[i].Source = source
	}
	b.notes = expandedNotes
	return out
}

const (
	onJndiCondition       = "org/springframework/boot/autoconfigure/condition/OnJndiCondition"
	onExpressionCondition = "org/springframework/boot/autoconfigure/condition/OnExpressionCondition"
	nestedAll             = "org/springframework/boot/autoconfigure/condition/AllNestedConditions"
	nestedAny             = "org/springframework/boot/autoconfigure/condition/AnyNestedCondition"
	nestedNone            = "org/springframework/boot/autoconfigure/condition/NoneNestedConditions"
)

// nested turns a condition class extending one of Boot's nested
// conditions into guards: the conjunction of its member classes'
// conditions for AllNestedConditions; for AnyNestedCondition and
// NoneNestedConditions only what the class path decides (a member
// that folds), since a disjunction of guards that the configuration
// decides has no guard of its own. It reports false when the class
// cannot be expressed so, and the condition stays opaque.
//
// Beside the guards it returns each guard's notes (universeBuilder.notes):
// a member guard the runtime decides keeps its own, and a member decided
// false decides the member whatever the guards beside it say.
func (b *universeBuilder) nested(class, source, beanType string, depth int) ([]wiring.Guard, [][]string, bool) {
	e, ok := b.ix.App.Classes[class]
	if !ok || depth > 4 {
		return nil, nil, false
	}
	kind := ""
	switch {
	case e.Class.Super == nestedAll:
		kind = nestedAll
	case e.Class.Super == nestedAny:
		kind = nestedAny
	case e.Class.Super == nestedNone:
		kind = nestedNone
	default:
		return nil, nil, false
	}
	short := "@Conditional(" + strings.ReplaceAll(class, "/", ".") + ")"
	// Member classes, in the order the class file lists them (Boot reads
	// them through the class's metadata; the outcome does not depend on
	// the order).
	var members [][]wiring.Guard
	var memberNotes [][][]string
	for _, ic := range e.Class.InnerClasses {
		if ic.Outer != class || ic.Inner == class {
			continue
		}
		m, ok := b.ix.App.Classes[ic.Inner]
		if !ok {
			return nil, nil, false
		}
		gs := b.conditions(m.Class.Annotations, source, beanType)
		if len(gs) == 0 {
			continue
		}
		members = append(members, gs)
		memberNotes = append(memberNotes, b.notes)
	}
	if len(members) == 0 {
		return nil, nil, false
	}
	// folded decides a member, the conjunction of its guards: one guard
	// decided false decides it false; otherwise a guard that is not folded,
	// or that the runtime decides (it has notes), leaves it undecided.
	folded := func(m int) (value, decided bool) {
		undecided := false
		for i, g := range members[m] {
			switch {
			case g.Kind != wiring.Folded || len(memberNotes[m][i]) != 0:
				undecided = true
			case !g.Value:
				return false, true
			}
		}
		return !undecided, !undecided
	}
	none := func(n int) [][]string { return make([][]string, n) }
	switch kind {
	case nestedAll:
		var out []wiring.Guard
		var notes [][]string
		for m, gs := range members {
			for i, g := range gs {
				g.Why = short + ": " + g.Why
				out = append(out, g)
				notes = append(notes, memberNotes[m][i])
			}
		}
		return out, notes, true
	case nestedAny:
		undecided := 0
		last := -1
		for m, gs := range members {
			v, decided := folded(m)
			if decided && v {
				return []wiring.Guard{{Kind: wiring.Folded, Value: true, Why: short + ": a member holds on this class path (" + gs[0].Why + ")"}}, none(1), true
			}
			if !decided {
				undecided++
				last = m
			}
		}
		switch undecided {
		case 0:
			return []wiring.Guard{{Kind: wiring.Folded, Value: false, Why: short + ": no member holds on this class path"}}, none(1), true
		case 1:
			out := make([]wiring.Guard, len(members[last]))
			for i, g := range members[last] {
				g.Why = short + ": " + g.Why
				out[i] = g
			}
			return out, memberNotes[last], true
		}
		return nil, nil, false
	case nestedNone:
		for m := range members {
			v, decided := folded(m)
			if !decided {
				return nil, nil, false
			}
			if v {
				return []wiring.Guard{{Kind: wiring.Folded, Value: false, Why: short + ": a member holds on this class path"}}, none(1), true
			}
		}
		return []wiring.Guard{{Kind: wiring.Folded, Value: true, Why: short + ": no member holds on this class path"}}, none(1), true
	}
	return nil, nil, false
}

// jdkMayProvide reports a name outside the archive that the JDK could
// still supply, so its absence from the class path is no answer: the
// JDK's internal and XML packages, and the javax packages Java 8 shipped
// and Java 21 does not (jdk8RemovedJavax; a Boot 2 application may still
// run on Java 8). Any other javax package (javax.servlet, javax.xml.rpc,
// javax.security.auth.message...) is not the JDK's, so its absence is
// decided.
func jdkMayProvide(n string) bool {
	if p := javaxPackage(n); p != "" {
		return jdk8RemovedJavax[p]
	}
	for _, p := range []string{"jdk/", "sun/", "com/sun/", "org/w3c/", "org/xml/", "org/ietf/", "org/omg/"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// isJDKJavax reports a class in a javax package Java 21 has: the exact
// package list, never a prefix (javax.xml.rpc is not javax.xml's).
func isJDKJavax(n string) bool { return jdk21Javax[javaxPackage(n)] }

func stringAttrs(at Attrs) map[string]string {
	out := map[string]string{}
	for k, v := range at {
		out[k] = renderAttr(v)
	}
	return out
}

func renderAttrs(at Attrs) string {
	keys := make([]string, 0, len(at))
	for k := range at {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		if v := renderAttr(at[k]); v != "" && v != "[]" {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, " ")
}

func renderAttr(v any) string {
	switch x := v.(type) {
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = renderAttr(e)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case EnumValue:
		return x.Name
	case ClassValue:
		return strings.ReplaceAll(x.Name, "/", ".")
	case *Merged:
		return "@" + x.Type
	}
	return fmt.Sprint(v)
}
