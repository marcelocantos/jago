// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package closure computes, for each operation of an application, the
// kept code it can reach and everything in that code that stands
// between the operation and conversion. An operation converts whole or
// stays on Java whole, so one blocker anywhere in its closure keeps it
// on Java.
package closure

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
)

// Blocker kinds.
const (
	BlockSeamType   = "framework-type"   // a framework type no pack models
	BlockSeamMember = "framework-member" // a framework field or method no pack models
	BlockPrimitive  = "jvm-primitive"    // an open JVM dynamic primitive
	BlockMissing    = "missing-code"     // a call into a kept class that is not in the build
)

// Blocker is one thing in an operation's closure that is not
// supported.
type Blocker struct {
	Kind string `json:"kind"`
	// Name is the framework type or member, or the primitive.
	Name string `json:"name"`
	// Framework is the family the name belongs to.
	Framework string `json:"framework,omitempty"`
	// Where is the first place in the closure that uses it.
	Where sweep.Where `json:"where"`
	// CrossCutting is set when the use is in code that applies to
	// every operation (advice, filters, security configuration) and
	// not in the operation's own call tree.
	CrossCutting bool `json:"cross_cutting,omitempty"`
}

// Result is the analysis of one operation.
type Result struct {
	Operation spring.Operation `json:"operation"`
	Closes    bool             `json:"closes"`
	// First is the first blocker in discovery order: the handler's own
	// call tree breadth-first, then cross-cutting code.
	First *Blocker `json:"first_blocker,omitempty"`
	// Blockers are the distinct blockers, in discovery order.
	Blockers []Blocker `json:"blockers"`
	// Methods are the kept methods in the closure, sorted
	// (class.name+descriptor), and Classes the kept classes whose
	// declarations are in it.
	Methods []string `json:"methods"`
	Classes []string `json:"classes"`
	// Fingerprint identifies the code the operation concerns: it
	// changes when any method or class declaration in the closure
	// changes.
	Fingerprint string `json:"fingerprint"`
	// Writes reports whether the closure calls a framework member that
	// writes to a database or sends a message, as far as names tell.
	Transactional bool `json:"transactional"`
}

// Analysis holds what every operation's closure shares.
type Analysis struct {
	App   *appjar.App
	Ix    *spring.Index
	Cat   *packs.Catalog
	Model *packs.Model

	kept       map[string]bool
	primitives map[string][]sweep.Primitive // by class + "\x00" + member
	subclasses map[string][]string          // direct and indirect, app classes only
	crossHTTP  []root
	crossAll   []root
	injectedFw map[string]bool
	// beanClass holds the classes Spring could register as beans
	// (scanned components, configuration classes), and beanMethod the
	// bean methods, as class#method.
	beanClass  map[string]bool
	beanMethod map[string]bool
	// factoryHooks is every @Bean method, keyed by the product type
	// and by each kept subtype of it. class() of that type runs the
	// factory and the init method the annotation names.
	factoryHooks map[string][]factoryHook
	// Inactive, when set, holds bean sources (a class, or
	// class#method) that no configuration in the supported region
	// registers. Their code is not part of any operation: the binary
	// refuses a configuration that would register them. Nil means
	// every bean may be registered.
	Inactive map[string]bool
}

// factoryHook is one @Bean method and the init method it names.
// Destruction is not here: it does not run for the request.
type factoryHook struct {
	owner  string
	method *classfile.Member
	init   string
}

// SetInactive records the bean sources that the supported region never
// registers and recomputes the cross-cutting code.
func (a *Analysis) SetInactive(inactive map[string]bool) {
	a.Inactive = inactive
	a.crossHTTP, a.crossAll = nil, nil
	a.findCrossCutting()
}

type root struct {
	class  string
	method *classfile.Member // nil: the class declaration only
}

// New prepares the analysis of an application.
func New(app *appjar.App, cat *packs.Catalog, model *packs.Model) *Analysis {
	a := &Analysis{App: app, Ix: &spring.Index{App: app}, Cat: cat, Model: model,
		kept: map[string]bool{}, primitives: map[string][]sweep.Primitive{}, subclasses: map[string][]string{}, injectedFw: map[string]bool{}}
	rep := sweep.Run(app, cat, model)
	for _, n := range app.AppClasses() {
		a.kept[n] = true
	}
	for _, n := range rep.KeptLibrary {
		a.kept[n] = true
	}
	for _, p := range rep.Primitives {
		if p.Status == sweep.StatusOpen {
			k := p.Class + "\x00" + p.Member
			a.primitives[k] = append(a.primitives[k], p)
		}
	}
	for n := range a.kept {
		for _, s := range a.Ix.Supers(n) {
			if a.kept[s] {
				a.subclasses[s] = append(a.subclasses[s], n)
			}
		}
	}
	for _, subs := range a.subclasses {
		sort.Strings(subs)
	}
	a.beanClass, a.beanMethod = map[string]bool{}, map[string]bool{}
	for _, c := range a.Ix.Candidates().Candidates {
		class, _, isMethod := strings.Cut(c.Source, "#")
		if isMethod {
			a.beanMethod[c.Source] = true
		} else if c.Type == class {
			a.beanClass[class] = true
		}
	}
	a.indexFactoryHooks()
	a.findCrossCutting()
	return a
}

// indexFactoryHooks records @Bean methods under each kept type the
// declared product can be. The init method is read here once; class()
// only looks the name up.
func (a *Analysis) indexFactoryHooks() {
	a.factoryHooks = map[string][]factoryHook{}
	for _, n := range a.App.AppClasses() {
		c := a.App.Classes[n].Class
		for _, m := range c.Methods {
			if !a.Ix.Has(m.Annotations, spring.AnnBean) {
				continue
			}
			_, ret := classfile.SplitDescriptor(m.Descriptor)
			seen := map[string]bool{}
			var products []string
			add := func(t string) {
				if !a.kept[t] || seen[t] {
					return
				}
				seen[t] = true
				products = append(products, t)
			}
			for _, t := range classfile.DescriptorClasses(ret) {
				add(t)
				for _, sub := range a.subclasses[t] {
					add(sub)
				}
			}
			hook := factoryHook{owner: n, method: m, init: beanInitMethod(m)}
			for _, p := range products {
				a.factoryHooks[p] = append(a.factoryHooks[p], hook)
			}
		}
	}
}

// beanInitMethod is the initMethod element of a direct @Bean, or ""
// when the bean names none. "(inferred)" is Spring's destroy default
// and is not an init method.
func beanInitMethod(m *classfile.Member) string {
	for _, an := range m.Annotations {
		if an.TypeName() != spring.AnnBean {
			continue
		}
		for _, el := range an.Elements {
			if el.Name != "initMethod" {
				continue
			}
			s, _ := el.Value.Const.(string)
			if s == "" || s == "(inferred)" {
				return ""
			}
			return s
		}
	}
	return ""
}

// directUse lists the extension types whose implementations are used
// only where code refers to them, so they are not cross-cutting.
var directUse = map[string]bool{
	"org/springframework/jdbc/core/RowMapper":                      true,
	"org/springframework/jdbc/core/ResultSetExtractor":             true,
	"org/springframework/jdbc/core/RowCallbackHandler":             true,
	"org/springframework/jdbc/core/PreparedStatementSetter":        true,
	"org/springframework/jdbc/core/PreparedStatementCreator":       true,
	"org/springframework/jdbc/core/BatchPreparedStatementSetter":   true,
	"org/springframework/security/core/userdetails/UserDetails":    true,
	"org/springframework/security/core/GrantedAuthority":           true,
	"org/springframework/security/core/Authentication":             true,
	"org/springframework/data/repository/Repository":               true,
	"org/springframework/web/client/ResponseErrorHandler":          true,
	"org/springframework/http/client/ClientHttpRequestInterceptor": true,
}

var webOnly = []string{"org/springframework/web/", "org/springframework/security/web/", "org/springframework/security/config/", "jakarta/servlet/", "javax/servlet/", "org/springframework/boot/web/", "org/springframework/boot/webmvc/"}

// findCrossCutting collects the code that applies to operations
// without being called by them: advice, aspects, framework extensions
// registered as beans, and bean methods whose product only the
// framework consumes.
func (a *Analysis) findCrossCutting() {
	app := a.App.AppClasses()
	// Framework types the application's own beans ask to be injected.
	for _, n := range app {
		c := a.App.Classes[n].Class
		for _, m := range c.Methods {
			if m.Name != "<init>" && !a.Ix.Has(m.Annotations, spring.AnnBean) && !a.Ix.Has(m.Annotations, "org/springframework/beans/factory/annotation/Autowired") {
				continue
			}
			for _, t := range classfile.DescriptorClasses(m.Descriptor[:strings.IndexByte(m.Descriptor, ')')+1]) {
				a.injectedFw[t] = true
			}
		}
		for _, f := range c.Fields {
			for _, t := range classfile.DescriptorClasses(f.Descriptor) {
				a.injectedFw[t] = true
			}
		}
	}
	extKind := map[string]string{}
	for kind, types := range a.Cat.ExtensionPoints {
		for _, t := range types {
			extKind[t] = kind
		}
	}
	for _, n := range app {
		c := a.App.Classes[n].Class
		if c.Access&(classfile.AccInterface|classfile.AccAnnotation) != 0 {
			continue
		}
		anns := a.Ix.ClassAnnotations(n)
		web, all := false, false
		if a.Ix.Has(anns, spring.AnnControllerAdv) {
			web = true
		}
		if a.Ix.Has(anns, "org/aspectj/lang/annotation/Aspect") {
			all = true
		}
		for _, s := range a.Ix.Supers(n) {
			kind, ok := extKind[s]
			if !ok || directUse[s] || kind == "exception" || kind == "data-repository" {
				continue
			}
			isWeb := false
			for _, p := range webOnly {
				if strings.HasPrefix(s, p) {
					isWeb = true
				}
			}
			if isWeb {
				web = true
			} else {
				all = true
			}
		}
		// Advice, aspects and extensions apply only when Spring
		// registers the class as a bean. One that is merely on the
		// class path (an aspect nobody declares) does nothing; one
		// built inside a bean method is reached through that method.
		if (web || all) && (!a.beanClass[n] || a.Inactive[n]) {
			web, all = false, false
		}
		if web || all {
			for _, m := range c.Methods {
				if m.Access&classfile.AccSynthetic != 0 {
					continue
				}
				r := root{n, m}
				if all {
					a.crossAll = append(a.crossAll, r)
				} else {
					a.crossHTTP = append(a.crossHTTP, r)
				}
			}
			continue
		}
		// Bean methods whose product no application bean injects: the
		// framework is the consumer (a security filter chain, a
		// customizer, an object mapper).
		for _, m := range c.Methods {
			if !a.Ix.Has(m.Annotations, spring.AnnBean) || a.Inactive[n] || a.Inactive[n+"#"+m.Name] {
				continue
			}
			_, ret := classfile.SplitDescriptor(m.Descriptor)
			rt := strings.TrimSuffix(strings.TrimPrefix(strings.TrimLeft(ret, "["), "L"), ";")
			if a.kept[rt] || a.Cat.FrameworkOf(rt) == "" || a.injectedFw[rt] {
				continue
			}
			// A product only a self-contained framework consumes (an
			// OpenAPI description) serves that framework's own
			// endpoints, not the application's operations.
			if a.Cat.IsSelfContained(a.Cat.FrameworkOf(rt)) {
				continue
			}
			isWeb := false
			for _, p := range webOnly {
				if strings.HasPrefix(rt, p) {
					isWeb = true
				}
			}
			if isWeb {
				a.crossHTTP = append(a.crossHTTP, root{n, m})
			} else {
				a.crossAll = append(a.crossAll, root{n, m})
			}
		}
	}
}

type walker struct {
	a        *Analysis
	seenM    map[string]bool
	seenC    map[string]bool
	seenB    map[string]bool
	queue    []root
	blockers []Blocker
	cross    bool
	digest   []string
	tx       bool
	// live is a field (owner, name, descriptor) a reached consumer reads.
	// fields remembers declarations so a read can use the field's type
	// and annotations. exposed is a class whose fields are binding or
	// serialisation roots, as opposed to a class that was only read in
	// order to call one of its methods.
	live    map[string]bool
	fields  map[string]*classfile.Member
	exposed map[string]bool
	// sigRoot is the handler method. Its generic signature is a
	// binding and serialisation root. Other methods' signatures are
	// roots only when their class is already exposed: a getter the
	// framework does not call (a controller's getRequest) is not.
	sigRoot string
}

func (a *Analysis) newWalker() *walker {
	return &walker{
		a:       a,
		seenM:   map[string]bool{},
		seenC:   map[string]bool{},
		seenB:   map[string]bool{},
		live:    map[string]bool{},
		fields:  map[string]*classfile.Member{},
		exposed: map[string]bool{},
	}
}

// Analyze computes the closure of one operation.
func (a *Analysis) Analyze(op spring.Operation) *Result {
	w := a.newWalker()
	if e, ok := a.App.Classes[op.Class]; ok {
		name, desc := splitMember(op.Method)
		if m := a.findMethod(e.Class.Name, name, desc); m != nil {
			w.sigRoot = m.class + "." + m.method.Name + m.method.Descriptor
			w.enqueue(m.class, m.method)
		} else {
			w.block(Blocker{Kind: BlockMissing, Name: op.Class + "." + op.Method, Where: sweep.Where{Class: op.Class}})
		}
	}
	w.drain()
	w.cross = true
	if op.Kind == "http" {
		for _, r := range a.crossHTTP {
			w.enqueue(r.class, r.method)
		}
	}
	for _, r := range a.crossAll {
		w.enqueue(r.class, r.method)
	}
	w.drain()

	res := &Result{Operation: op, Blockers: w.blockers, Closes: len(w.blockers) == 0, Transactional: w.tx}
	if len(w.blockers) > 0 {
		res.First = &w.blockers[0]
	}
	if res.Blockers == nil {
		res.Blockers = []Blocker{}
	}
	for m := range w.seenM {
		res.Methods = append(res.Methods, m)
	}
	sort.Strings(res.Methods)
	for c := range w.seenC {
		res.Classes = append(res.Classes, c)
	}
	sort.Strings(res.Classes)
	sort.Strings(w.digest)
	h := sha256.New()
	for _, d := range w.digest {
		h.Write([]byte(d))
		h.Write([]byte{'\n'})
	}
	res.Fingerprint = hex.EncodeToString(h.Sum(nil))
	return res
}

// isConditional reports whether an annotation is @Conditional or is
// meta-annotated with it (Boot's @ConditionalOn... annotations).
func (a *Analysis) isConditional(an *classfile.Annotation) bool {
	const conditional = "org/springframework/context/annotation/Conditional"
	if an.TypeName() == conditional {
		return true
	}
	return a.Ix.Find([]*classfile.Annotation{an}, conditional) != nil
}

func splitMember(m string) (name, desc string) {
	i := strings.IndexByte(m, '(')
	if i < 0 {
		return m, ""
	}
	return m[:i], m[i:]
}

type found struct {
	class  string
	method *classfile.Member
}

// findMethod resolves a method by name and descriptor in a kept class
// or its kept supertypes.
func (a *Analysis) findMethod(class, name, desc string) *found {
	for _, n := range append([]string{class}, a.Ix.Supers(class)...) {
		if !a.kept[n] {
			continue
		}
		for _, m := range a.App.Classes[n].Class.Methods {
			if m.Name == name && m.Descriptor == desc {
				return &found{n, m}
			}
		}
	}
	return nil
}

// declaringSuper returns the first supertype outside kept code that
// declares a method, when a kept type inherits it; "" when none on the
// class path does.
func (a *Analysis) declaringSuper(class, name, desc string) string {
	for _, n := range a.Ix.Supers(class) {
		if a.kept[n] {
			continue
		}
		e, ok := a.App.Classes[n]
		if !ok {
			continue
		}
		for _, m := range e.Class.Methods {
			if m.Name == name && m.Descriptor == desc {
				return n
			}
		}
	}
	return ""
}

// findBody is the nearest kept method with this name and descriptor
// that has code. An abstract declaration on the way (the interface a
// subclass implements, while the body lives on a superclass that does
// not) is skipped.
func (a *Analysis) findBody(class, name, desc string) *found {
	for _, n := range append([]string{class}, a.Ix.Supers(class)...) {
		if !a.kept[n] {
			continue
		}
		for _, m := range a.App.Classes[n].Class.Methods {
			if m.Name == name && m.Descriptor == desc && m.Code != nil {
				return &found{n, m}
			}
		}
	}
	return nil
}

// findInit resolves a @Bean init method. A no-arg void method wins;
// otherwise every method of that name with code can be the one Spring
// called. None means the name is missing.
func (a *Analysis) findInit(class, name string) []found {
	var voids, rest []found
	for _, n := range append([]string{class}, a.Ix.Supers(class)...) {
		if !a.kept[n] {
			continue
		}
		for _, m := range a.App.Classes[n].Class.Methods {
			if m.Name != name || m.Code == nil {
				continue
			}
			f := found{n, m}
			if m.Descriptor == "()V" {
				voids = append(voids, f)
			} else {
				rest = append(rest, f)
			}
		}
	}
	if len(voids) > 0 {
		return voids[:1]
	}
	return rest
}

func (w *walker) block(b Blocker) {
	k := b.Kind + "\x00" + b.Name
	if w.seenB[k] {
		return
	}
	w.seenB[k] = true
	b.CrossCutting = w.cross
	w.blockers = append(w.blockers, b)
}

func (w *walker) enqueue(class string, m *classfile.Member) {
	k := class
	if m != nil {
		k = class + "." + m.Name + m.Descriptor
	}
	if m != nil && w.seenM[k] {
		return
	}
	if m != nil {
		w.seenM[k] = true
	}
	w.queue = append(w.queue, root{class, m})
}

func (w *walker) drain() {
	for len(w.queue) > 0 {
		r := w.queue[0]
		w.queue = w.queue[1:]
		w.class(r.class)
		if r.method != nil {
			w.method(r.class, r.method)
		}
	}
}

// useType records a use of a type by kept code.
func (w *walker) useType(name string, at sweep.Where) {
	name = strings.TrimLeft(name, "[")
	if strings.HasPrefix(name, "L") && strings.HasSuffix(name, ";") {
		name = name[1 : len(name)-1]
	}
	if name == "" || len(name) == 1 {
		return
	}
	if w.a.kept[name] {
		w.class(name)
		return
	}
	fw := w.a.Cat.FrameworkOf(name)
	if fw == "" {
		return
	}
	if _, onPath := w.a.App.Classes[name]; !onPath && isJDKName(name) {
		return
	}
	if _, ok := w.a.Model.Types[name]; !ok {
		w.block(Blocker{Kind: BlockSeamType, Name: name, Framework: fw, Where: at})
	}
}

func isJDKName(name string) bool {
	return strings.HasPrefix(name, "java/") || strings.HasPrefix(name, "javax/sql/") || strings.HasPrefix(name, "javax/naming/") || strings.HasPrefix(name, "javax/crypto/") || strings.HasPrefix(name, "javax/net/") || strings.HasPrefix(name, "javax/xml/") || strings.HasPrefix(name, "javax/security/")
}

func (w *walker) annotations(as []*classfile.Annotation, at sweep.Where) {
	for _, an := range as {
		w.useType(an.TypeName(), at)
		if an.TypeName() == spring.AnnTransactional {
			w.tx = true
		}
		if w.a.isConditional(an) {
			// The condition classes a @Conditional names run in the
			// definition phase, not in any operation: the wiring
			// stage evaluates them, or asks about them when no Go
			// implementation exists (docs/design/generator.md, stage
			// 2). Their annotation type is still a use.
			continue
		}
		for _, el := range an.Elements {
			w.element(el.Value, at)
		}
	}
}

func (w *walker) element(v classfile.ElementValue, at sweep.Where) {
	switch v.Tag {
	case 'e':
		w.useType(v.EnumType, at)
	case 'c':
		w.useType(v.Class, at)
	case '@':
		w.annotations([]*classfile.Annotation{v.Annotation}, at)
	case '[':
		for _, x := range v.Array {
			w.element(x, at)
		}
	}
}

// class brings a kept class's declaration into the closure: its
// supertypes, annotations, fields, and the constructors and
// initialisers that run when it is created.
func (w *walker) class(name string) {
	if w.seenC[name] || !w.a.kept[name] {
		return
	}
	w.seenC[name] = true
	c := w.a.App.Classes[name].Class
	at := sweep.Where{Class: name}
	h := sha256.New()
	fmt.Fprintf(h, "class %s %04x super %s %v sig %s\n", c.Name, c.Access, c.Super, c.Interfaces, c.Signature)
	hashAnnotations(h, c.Annotations)
	w.useType(c.Super, at)
	for _, i := range c.Interfaces {
		w.useType(i, at)
	}
	w.annotations(c.Annotations, at)
	for _, f := range c.Fields {
		// The declaration still changes the class digest. The type is a
		// use when a reached method reads the field, or when this class
		// is a binding or serialisation root (useSignature marks those
		// fields live). An unread field of a class that was only
		// constructed is not a use: construction is the constructors
		// and lifecycle methods, and they name their own types.
		fmt.Fprintf(h, "field %s %s %04x %v\n", f.Name, f.Descriptor, f.Access, f.ConstantValue)
		hashAnnotations(h, f.Annotations)
		w.fields[fieldKey(name, f.Name, f.Descriptor)] = f
	}
	w.digest = append(w.digest, "C "+name+" "+hex.EncodeToString(h.Sum(nil)))
	// A kept class that extends or implements a framework type is
	// called by the framework through that type: a constraint
	// validator named by an annotation, a row mapper passed to a
	// template. Every method it declares may run.
	callback := false
	for _, sup := range w.a.Ix.Supers(name) {
		if !w.a.kept[sup] && w.a.Cat.FrameworkOf(sup) != "" {
			callback = true
			break
		}
	}
	for _, m := range c.Methods {
		// Constructors and the static initialiser run whenever the
		// class is used. Accessors of a data class are called by the
		// framework (binding, serialisation), so they come too, as do
		// the request callbacks the class declares.
		if m.Name == "<init>" || m.Name == "<clinit>" || isAccessor(m) || w.lifecycle(name, m) || w.requestCallback(m) || (callback && m.Access&classfile.AccSynthetic == 0 && m.Code != nil) {
			w.enqueue(name, m)
		}
	}
	w.factoryInit(name)
}

func isAccessor(m *classfile.Member) bool {
	if m.Access&classfile.AccPublic == 0 || m.Access&classfile.AccStatic != 0 {
		return false
	}
	params, ret := classfile.SplitDescriptor(m.Descriptor)
	switch {
	case strings.HasPrefix(m.Name, "get") && len(m.Name) > 3 && len(params) == 0 && ret != "V":
		return true
	case strings.HasPrefix(m.Name, "is") && len(m.Name) > 2 && len(params) == 0 && ret == "Z":
		return true
	case strings.HasPrefix(m.Name, "set") && len(m.Name) > 3 && len(params) == 1:
		return true
	}
	return false
}

func hashAnnotations(h interface{ Write([]byte) (int, error) }, as []*classfile.Annotation) {
	for _, a := range as {
		fmt.Fprintf(h, "@%s", a.Type)
		for _, e := range a.Elements {
			fmt.Fprintf(h, " %s=%s", e.Name, renderElement(e.Value))
		}
		h.Write([]byte{'\n'})
	}
}

func renderElement(v classfile.ElementValue) string {
	switch v.Tag {
	case 'e':
		return v.EnumType + "." + v.EnumName
	case 'c':
		return v.Class
	case '@':
		var sb strings.Builder
		hashAnnotations(&sb, []*classfile.Annotation{v.Annotation})
		return sb.String()
	case '[':
		parts := make([]string, len(v.Array))
		for i, x := range v.Array {
			parts[i] = renderElement(x)
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	return fmt.Sprintf("%v", v.Const)
}

// lifecycle reports a method the framework runs because of the bean's
// construction, not because the handler calls it. Destruction is not
// one of them: an unread dependency's close does not run for this
// operation. A constructor is already enqueued.
func (w *walker) lifecycle(class string, m *classfile.Member) bool {
	if m.Name == "<init>" || m.Name == "<clinit>" {
		return false
	}
	for _, a := range []string{
		"jakarta/annotation/PostConstruct",
		"javax/annotation/PostConstruct",
		"jakarta/inject/Inject",
		"javax/inject/Inject",
		"org/springframework/beans/factory/annotation/Autowired",
	} {
		if w.a.Ix.Has(m.Annotations, a) {
			return true
		}
	}
	return m.Name == "afterPropertiesSet" && m.Descriptor == "()V" && w.a.Ix.IsA(class, "org/springframework/beans/factory/InitializingBean")
}

// requestCallbacks are methods the framework runs for a request
// because of the annotation, not because the handler calls them.
// The annotation type is used when the method is processed; one no
// pack models stays a blocker.
var requestCallbacks = []string{
	"org/springframework/web/bind/annotation/InitBinder",
	"org/springframework/web/bind/annotation/ModelAttribute",
	"org/springframework/web/bind/annotation/ExceptionHandler",
	"com/fasterxml/jackson/annotation/JsonValue",
	"com/fasterxml/jackson/annotation/JsonCreator",
	"tools/jackson/annotation/JsonValue",
	"tools/jackson/annotation/JsonCreator",
}

func (w *walker) requestCallback(m *classfile.Member) bool {
	if m.Access&classfile.AccSynthetic != 0 {
		return false
	}
	for _, a := range requestCallbacks {
		if w.a.Ix.Has(m.Annotations, a) {
			return true
		}
	}
	return false
}

// factoryInit runs the @Bean methods that produce this type, and the
// init method each one names. A name that resolves to nothing is
// missing evidence, which keeps the blocker.
func (w *walker) factoryInit(name string) {
	for _, h := range w.a.factoryHooks[name] {
		if w.a.Inactive[h.owner] || w.a.Inactive[h.owner+"#"+h.method.Name] {
			continue
		}
		w.enqueue(h.owner, h.method)
		if h.init == "" {
			continue
		}
		bodies := w.a.findInit(name, h.init)
		if len(bodies) == 0 {
			w.block(Blocker{Kind: BlockMissing, Name: name + "." + h.init, Where: sweep.Where{Class: name, Member: h.init}})
			continue
		}
		for _, b := range bodies {
			w.enqueue(b.class, b.method)
		}
	}
}

func fieldKey(owner, name, desc string) string {
	return owner + "\x00" + name + "\x00" + desc
}

func splitFieldKey(key string) (owner, name, desc string) {
	owner, rest, _ := strings.Cut(key, "\x00")
	name, desc, _ = strings.Cut(rest, "\x00")
	return owner, name, desc
}

// useSignature names the types a reached method's descriptor contributes.
// Every one of them is a consumer the body cannot disown: the container
// constructs a parameter before the method runs, binding builds a
// request value the body may ignore, and serialisation reads the return
// value. SlotEffects proves only what the bytecode itself does with a
// slot, so it is not consulted; using it to drop a stored or ignored
// parameter is how a closure reported "closed" while the response still
// changed. A body that did not decode, and a native method, can hide a
// field read, so every field of that class is then read.
func (w *walker) useSignature(class string, m *classfile.Member, at sweep.Where) {
	names := classfile.DescriptorClasses(m.Descriptor)
	// Type arguments erased from the descriptor are roots for the
	// handler and for a class already being serialised or bound.
	// Walking every method's signature made OwnersApi.getRequest's
	// Optional<NativeWebRequest> a blocker for operations that never
	// call it.
	if m.Signature != "" && (w.exposed[class] || class+"."+m.Name+m.Descriptor == w.sigRoot) {
		names = append(names, classfile.DescriptorClasses(m.Signature)...)
	}
	seen := map[string]bool{}
	var expose []string
	construct := m.Name == "<init>" || m.Name == "<clinit>"
	for _, t := range names {
		if seen[t] {
			continue
		}
		seen[t] = true
		w.useType(t, at)
		// Binding and serialisation read fields the bytecode never
		// names. Constructor parameters are the other consumer: the
		// container builds them, and an unread field of something that
		// was only constructed is not part of the response.
		if !construct && w.a.kept[t] {
			expose = append(expose, t)
		}
	}
	for _, t := range expose {
		w.liveAllFields(t, at)
	}
	if (m.Code != nil && m.Code.Err != nil) || m.Access&classfile.AccNative != 0 {
		w.liveAllFields(class, at)
	}
}

func (w *walker) liveField(owner, name, desc string, at sweep.Where) {
	keys := []string{fieldKey(owner, name, desc)}
	for key, f := range w.fields {
		o, n, d := splitFieldKey(key)
		if f.Name == name && f.Descriptor == desc && o != owner && (w.a.Ix.IsA(owner, o) || w.a.Ix.IsA(o, owner)) {
			keys = append(keys, fieldKey(o, n, d))
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		w.markLive(key, at)
	}
}

func (w *walker) markLive(key string, at sweep.Where) {
	if w.live[key] {
		return
	}
	w.live[key] = true
	owner, name, desc := splitFieldKey(key)
	where := at
	if where.Class == "" {
		where = sweep.Where{Class: owner, Member: name}
	}
	if f := w.fields[key]; f != nil {
		// The signature carries type arguments the descriptor erases.
		// A reader of the field, including Jackson, sees those types.
		// Nested fields are exposed only when this class itself is a
		// binding or serialisation root (liveAllFields).
		w.useNamedTypes(f.Descriptor, f.Signature, where)
		w.annotations(f.Annotations, where)
	} else {
		w.useNamedTypes(desc, "", where)
	}
}

// useNamedTypes counts the classes a descriptor and an optional
// generic signature name.
func (w *walker) useNamedTypes(desc, sig string, at sweep.Where) {
	names := classfile.DescriptorClasses(desc)
	if sig != "" {
		names = append(names, classfile.DescriptorClasses(sig)...)
	}
	seen := map[string]bool{}
	for _, t := range names {
		if seen[t] {
			continue
		}
		seen[t] = true
		w.useType(t, at)
	}
}

func (w *walker) liveAllFields(class string, at sweep.Where) {
	if w.exposed[class] {
		return
	}
	w.exposed[class] = true
	e, ok := w.a.App.Classes[class]
	if !ok {
		return
	}
	for _, f := range e.Class.Fields {
		w.liveField(class, f.Name, f.Descriptor, at)
		names := classfile.DescriptorClasses(f.Descriptor)
		if f.Signature != "" {
			names = append(names, classfile.DescriptorClasses(f.Signature)...)
		}
		seen := map[string]bool{}
		for _, t := range names {
			if seen[t] || !w.a.kept[t] {
				continue
			}
			seen[t] = true
			w.liveAllFields(t, at)
		}
	}
}

func (w *walker) method(class string, m *classfile.Member) {
	at := sweep.Where{Class: class, Member: m.Name + m.Descriptor}
	h := sha256.New()
	fmt.Fprintf(h, "%s %s %04x %s %v\n", m.Name, m.Descriptor, m.Access, m.Signature, m.Exceptions)
	hashAnnotations(h, m.Annotations)
	for _, pa := range m.ParamAnnotations {
		hashAnnotations(h, pa)
	}
	if m.Code != nil {
		h.Write(m.Code.Digest[:])
	}
	w.digest = append(w.digest, "M "+class+"."+m.Name+m.Descriptor+" "+hex.EncodeToString(h.Sum(nil)))

	w.useSignature(class, m, at)
	for _, t := range m.Exceptions {
		w.useType(t, at)
	}
	w.annotations(w.a.Ix.MethodAnnotations(class, m), at)
	for _, pa := range m.ParamAnnotations {
		w.annotations(pa, at)
	}
	for _, p := range w.a.primitives[class+"\x00"+m.Name+m.Descriptor] {
		w.block(Blocker{Kind: BlockPrimitive, Name: p.Primitive, Where: p.Where})
	}
	if m.Code == nil {
		return
	}
	c := w.a.App.Classes[class].Class
	for _, t := range m.Code.Handlers {
		w.useType(t, at)
	}
	for i := range m.Code.Refs {
		r := &m.Code.Refs[i]
		rat := sweep.Where{Class: class, Member: m.Name + m.Descriptor, Line: r.Line, PC: r.PC}
		switch {
		case r.Class != "":
			w.useType(r.Class, rat)
		case r.Op == classfile.OpLdc:
			if k, ok := r.Const.(classfile.ClassConst); ok {
				w.useType(k.Name, rat)
			}
		case r.Dynamic != nil:
			if r.Dynamic.Bootstrap < len(c.Bootstrap) {
				bm := c.Bootstrap[r.Dynamic.Bootstrap]
				// The bootstrap's own target is a JDK metafactory for the
				// invokes the translator already models. A field handle,
				// on the target or an argument, is a read: the proof
				// cannot see which fields the bootstrap keeps.
				if bm.Handle.Ref.Owner != "" && !strings.HasPrefix(bm.Handle.Ref.Descriptor, "(") {
					w.member(bm.Handle.Ref, true, reachRead, rat)
				}
				for _, arg := range bm.Args {
					if mh, ok := arg.(classfile.MethodHandle); ok {
						w.member(mh.Ref, true, reachOfHandle(mh.Ref), rat)
					}
				}
			}
		case r.Member.Owner != "":
			w.member(r.Member, r.Op == classfile.OpInvokevirtual || r.Op == classfile.OpInvokeinterface, reachOfRef(r), rat)
		}
	}
}

// How a reference uses its target. A field write is not a read: the
// stored value's type stays unused until something reads the field.
const (
	reachCall = iota
	reachRead
	reachWrite
)

func reachOfRef(r *classfile.Ref) int {
	switch r.Op {
	case classfile.OpGetfield, classfile.OpGetstatic:
		return reachRead
	case classfile.OpPutfield, classfile.OpPutstatic:
		return reachWrite
	default:
		return reachCall
	}
}

func reachOfHandle(ref classfile.MemberRef) int {
	if !strings.HasPrefix(ref.Descriptor, "(") {
		return reachRead
	}
	return reachCall
}

// member follows a field or method reference.
func (w *walker) member(ref classfile.MemberRef, virtual bool, use int, at sweep.Where) {
	owner := strings.TrimLeft(ref.Owner, "[")
	if strings.HasPrefix(owner, "L") && strings.HasSuffix(owner, ";") {
		owner = owner[1 : len(owner)-1]
	}
	if w.a.kept[owner] {
		w.class(owner)
		if !strings.HasPrefix(ref.Descriptor, "(") {
			if use == reachRead {
				w.liveField(owner, ref.Name, ref.Descriptor, at)
			}
			return
		}
		f := w.a.findMethod(owner, ref.Name, ref.Descriptor)
		if f != nil {
			w.enqueue(f.class, f.method)
		}
		if f == nil {
			// The kept type inherits the method from a framework type
			// (an application repository interface extending Spring
			// Data's): the use is of that framework member.
			if real := w.a.declaringSuper(owner, ref.Name, ref.Descriptor); real != "" {
				w.member(classfile.MemberRef{Owner: real, Name: ref.Name, Descriptor: ref.Descriptor}, false, reachCall, at)
			}
		}
		if virtual {
			// Class-hierarchy analysis: every kept subtype may run.
			// The body can be inherited from a superclass that does
			// not itself implement the receiver's interface, so the
			// methods declared on the subtype are not enough.
			for _, sub := range w.a.subclasses[owner] {
				if w.a.beanClass[sub] && w.a.Inactive[sub] {
					// A bean the supported region never registers.
					continue
				}
				if body := w.a.findBody(sub, ref.Name, ref.Descriptor); body != nil {
					w.enqueue(body.class, body.method)
				}
			}
		}
		return
	}
	fw := w.a.Cat.FrameworkOf(owner)
	if fw == "" {
		for _, t := range classfile.DescriptorClasses(ref.Descriptor) {
			w.useType(t, at)
		}
		return
	}
	if _, onPath := w.a.App.Classes[owner]; !onPath && isJDKName(owner) {
		return
	}
	mt, ok := w.a.Model.Types[owner]
	if !ok {
		w.block(Blocker{Kind: BlockSeamType, Name: owner, Framework: fw, Where: at})
		return
	}
	// A modelled member carries its own Go side: the types in its
	// descriptor are the translator's to resolve (a result type with no
	// model entry is a translator diagnostic where the value is used,
	// and stage 4 of a build sends the operation back). Only an
	// unmodelled member's types are named here.
	if w.a.modelled(owner, ref.Name, ref.Descriptor, map[string]bool{}) {
		return
	}
	_ = mt
	for _, t := range classfile.DescriptorClasses(ref.Descriptor) {
		w.useType(t, at)
	}
	w.block(Blocker{Kind: BlockSeamMember, Name: ref.String(), Framework: fw, Where: at})
}

// modelled reports whether a framework member is modelled on its type
// or, as the translator resolves members, on a modelled supertype (the
// model's supers, then the class files' own) or a JDK supertype, which
// the translator checks against the JDK model.
func (a *Analysis) modelled(owner, name, desc string, seen map[string]bool) bool {
	if seen[owner] {
		return false
	}
	seen[owner] = true
	mt, ok := a.Model.Types[owner]
	if ok {
		if mt.AllMembers {
			return true
		}
		if _, ok := mt.Members[name+desc]; ok {
			return true
		}
		if _, ok := mt.Members[name]; ok {
			return true
		}
	} else if _, onPath := a.App.Classes[owner]; !onPath && isJDKName(owner) {
		return strings.HasPrefix(owner, "java/")
	}
	supers := append([]string{}, mt.Supers...)
	if e, ok := a.App.Classes[owner]; ok {
		if e.Class.Super != "" {
			supers = append(supers, e.Class.Super)
		}
		supers = append(supers, e.Class.Interfaces...)
	}
	for _, s := range supers {
		if a.modelled(s, name, desc, seen) {
			return true
		}
	}
	return false
}

// Root names one method that starts a closure: a class and a method
// name plus descriptor.
type Root struct {
	Class  string
	Method string
}

// AnalyzeRoots computes the closure of code the framework runs outside
// any one operation: the constructors, bean methods, injection methods
// and lifecycle methods the wiring of converted operations calls. No
// cross-cutting code is added; the result's Operation carries only the
// name given.
func (a *Analysis) AnalyzeRoots(name string, roots []Root) *Result {
	w := a.newWalker()
	for _, r := range roots {
		if _, ok := a.App.Classes[r.Class]; !ok {
			w.block(Blocker{Kind: BlockMissing, Name: r.Class + "." + r.Method, Where: sweep.Where{Class: r.Class}})
			continue
		}
		mname, desc := splitMember(r.Method)
		if f := a.findMethod(r.Class, mname, desc); f != nil {
			w.enqueue(f.class, f.method)
		} else {
			w.block(Blocker{Kind: BlockMissing, Name: r.Class + "." + r.Method, Where: sweep.Where{Class: r.Class}})
		}
		w.class(r.Class)
	}
	w.drain()
	res := &Result{Operation: spring.Operation{Name: name}, Blockers: w.blockers, Closes: len(w.blockers) == 0, Transactional: w.tx}
	if len(w.blockers) > 0 {
		res.First = &w.blockers[0]
	}
	if res.Blockers == nil {
		res.Blockers = []Blocker{}
	}
	for m := range w.seenM {
		res.Methods = append(res.Methods, m)
	}
	sort.Strings(res.Methods)
	for c := range w.seenC {
		res.Classes = append(res.Classes, c)
	}
	sort.Strings(res.Classes)
	sort.Strings(w.digest)
	h := sha256.New()
	for _, d := range w.digest {
		h.Write([]byte(d))
		h.Write([]byte{'\n'})
	}
	res.Fingerprint = hex.EncodeToString(h.Sum(nil))
	return res
}
