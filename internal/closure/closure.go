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
	"github.com/marcelocantos/jago/internal/jparead"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/jpa"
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
	Reason string `json:"reason,omitempty"`
	Kind   string `json:"kind"`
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
	// Optional, scoped to a witnessed configuration of this exact jar.
	JPA   *jparead.Model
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
	// Inactive, when set, holds bean sources (a class, or
	// class#method) that no configuration in the supported region
	// registers. Their code is not part of any operation: the binary
	// refuses a configuration that would register them. Nil means
	// every bean may be registered.
	Inactive map[string]bool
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
	a.findCrossCutting()
	return a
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
	xmlElements                                               map[string]bool
	witnessed                                                 map[string]bool
	wrapperType, wrapperGetter                                string
	declared                                                  bool
	graph                                                     bool
	reload                                                    bool
	page                                                      bool
	pageModel                                                 string
	pageGetter                                                string
	cached                                                    bool
	batchOwner, batchField                                    string
	repo, call, controller, handler, caller, dispatch, denied string
	optional                                                  bool
	a                                                         *Analysis
	seenM                                                     map[string]bool
	seenC                                                     map[string]bool
	seenB                                                     map[string]bool
	queue                                                     []root
	blockers                                                  []Blocker
	cross                                                     bool
	digest                                                    []string
	tx                                                        bool
	// writeCalls are the repository members a witnessed write program
	// calls from its service method (🎯T29.4).
	writeCalls map[string]bool
}

// Analyze computes the closure of one operation.
func (a *Analysis) Analyze(op spring.Operation) *Result {
	w := &walker{a: a, seenM: map[string]bool{}, seenC: map[string]bool{}, seenB: map[string]bool{}}
	if a.JPA != nil && op.HTTPMethod != "GET" {
		key := op.HTTPMethod + " " + op.Path
		w.denied = a.JPA.WriteDenied[key]
		if wr, ok := a.JPA.Writes[key]; ok && wr.Controller == op.Class && wr.Handler == op.Method {
			// The witness proved the handler's delegation, the service
			// program, its repository calls and the exception handlers.
			w.repo, w.controller, w.handler = wr.Repository, wr.Controller, wr.Handler
			w.caller, w.dispatch = wr.Service, wr.ServiceMethod
			w.digest = append(w.digest, "JPA "+a.JPA.Digest)
			w.witnessed = map[string]bool{}
			for _, site := range wr.Roots {
				w.witnessed[site] = true
			}
			w.writeCalls = map[string]bool{}
			for _, s := range wr.Program.Steps {
				switch s.Op {
				case "find":
					w.writeCalls["findById(Ljava/lang/Object;)Ljava/util/Optional;"] = true
				case "save":
					w.writeCalls["save(Ljava/lang/Object;)Ljava/lang/Object;"] = true
				case "delete":
					w.writeCalls["delete(Ljava/lang/Object;)V"] = true
				case "deleteById":
					w.writeCalls["deleteById(Ljava/lang/Object;)V"] = true
				}
			}
			w.enqueue(wr.Entity.ClassName, nil)
		}
	}
	if a.JPA != nil && op.HTTPMethod == "GET" {
		w.denied = a.JPA.Denied[op.Path]
		if r, ok := a.JPA.Reads[op.Path]; ok && r.Controller == op.Class && r.Handler == op.Method {
			w.repo, w.call, w.controller, w.handler = r.Repository, r.Call, r.Controller, r.Handler
			w.caller, w.dispatch = r.Controller, r.Handler
			if r.Service != nil {
				w.caller, w.dispatch = r.Service.ClassName, r.Service.Method
			}
			if g := r.Graph; g != nil {
				// Spring calls the model factory before the handler; the
				// factory is the only caller of the witnessed lookup.
				w.repo, w.call, w.dispatch, w.graph = g.Repository, g.Call, g.Factory, true
				// With Reload the handler repeats the lookup and returns a
				// ModelAndView; the witness proved its whole body.
				w.reload = g.Reload
			}
			w.digest = append(w.digest, "JPA "+a.JPA.Digest)
			// JVM descriptors erase generic element types. Keep both
			// mapped classes even when the return type is only List.
			w.witnessed = make(map[string]bool, len(r.Effects.Roots))
			for _, site := range r.Effects.Roots {
				w.witnessed[site] = true
			}
			if r.XML != nil {
				w.xmlElements = map[string]bool{}
				for _, f := range r.XML.Items.Children {
					w.xmlElements[f.Getter] = true
					for _, child := range f.Children {
						w.xmlElements[child.Getter] = true
					}
				}
			}
			w.page = r.Kind == "page"
			if pv := r.PageView; pv != nil {
				// The handler pages through its own private methods: one
				// calls the repository, one fills the model; the witness
				// proved all three bodies.
				w.dispatch, w.pageModel = pv.Dispatch, pv.Model
				// The view reads the relation through its getter, which
				// the witness proved returns the relation sorted. JAXB
				// metadata on that getter matters only to a marshaller,
				// and a page view renders a template.
				if r.Relation != nil && r.Relation.JSON != "" {
					w.pageGetter = r.Root.ClassName + "#get" + strings.ToUpper(r.Relation.JSON[:1]) + r.Relation.JSON[1:] + "()"
				}
			}
			w.optional = r.Response == "of"
			w.wrapperType, w.wrapperGetter = r.WrapperType, r.WrapperGetter
			w.declared = r.Kind == "jpql"
			w.cached = r.Cache != ""
			if r.Root.ClassName != "" {
				w.enqueue(r.Root.ClassName, nil)
			}
			if r.Relation != nil {
				w.batchOwner = r.Root.ClassName
				_, w.batchField, _ = strings.Cut(r.Relation.Role, strings.ReplaceAll(w.batchOwner, "/", ".")+".")
				w.enqueue(r.Relation.Child.ClassName, nil)
			}
			if r.Call != "" {
				name, desc := splitMember(r.Call)
				if f := a.findMethod(r.Repository, name, desc); f != nil {
					w.enqueue(f.class, f.method)
				}
			}
			if g := r.Graph; g != nil {
				name, desc := splitMember(g.Factory)
				if f := a.findMethod(r.Controller, name, desc); f != nil {
					w.enqueue(f.class, f.method)
				} else {
					w.block(Blocker{Kind: BlockMissing, Name: r.Controller + "." + g.Factory, Where: sweep.Where{Class: r.Controller}})
				}
				var visit func(n *jpa.GraphNode)
				visit = func(n *jpa.GraphNode) {
					w.enqueue(n.ClassName, nil)
					for _, at := range n.Attrs {
						if at.Join != nil {
							visit(at.Join)
						}
					}
					if n.Plural != nil {
						visit(&n.Plural.Element)
					}
				}
				visit(&g.Root)
			}
		}
	}
	if e, ok := a.App.Classes[op.Class]; ok {
		name, desc := splitMember(op.Method)
		if m := a.findMethod(e.Class.Name, name, desc); m != nil {
			w.enqueue(m.class, m.method)
		} else {
			w.block(Blocker{Kind: BlockMissing, Name: op.Class + "." + op.Method, Where: sweep.Where{Class: op.Class}})
		}
	}
	w.drain()
	w.cross = true
	if op.Kind == "http" {
		for _, r := range a.crossHTTP {
			if !w.witnessed[r.class+"#"+r.method.Name+r.method.Descriptor] {
				w.enqueue(r.class, r.method)
			}
		}
	}
	for _, r := range a.crossAll {
		if !w.witnessed[r.class+"#"+r.method.Name+r.method.Descriptor] {
			w.enqueue(r.class, r.method)
		}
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
	if w.page && !w.cross && ((at.Class == w.controller && at.Member == w.handler) || (at.Class == w.caller && at.Member == w.dispatch)) && name == "org/springframework/data/domain/Page" {
		return
	}
	if w.reloading(at) && name == modelAndView {
		return
	}
	// The repository method the plan calls declares Pageable and Page;
	// the witness proved that one call, so its signature is no use.
	if w.pageModel != "" && !w.cross && at.Class == w.repo && at.Member == w.call && (name == pageType || name == pageableType) {
		return
	}
	if w.paging(at) && (name == pageType || name == modelType || name == redirectAttributes || name == pageableType || name == pageRequestType) {
		return
	}
	if name == "" || len(name) == 1 {
		return
	}
	if w.a.kept[name] {
		// Constructor wiring mentions every injected repository. A sibling
		// field is not a call. Actual invocations still enter member.
		if !w.cross && w.controller != "" && name != w.repo && (at.Class == w.controller || at.Class == w.caller) &&
			(!strings.Contains(at.Member, "(") || strings.HasPrefix(at.Member, "<init>(")) {
			for _, sup := range w.a.Ix.Supers(name) {
				if sup == "org/springframework/data/repository/Repository" {
					return
				}
			}
		}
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

const modelAndView = "org/springframework/web/servlet/ModelAndView"

const (
	pageType           = "org/springframework/data/domain/Page"
	pageableType       = "org/springframework/data/domain/Pageable"
	pageRequestType    = "org/springframework/data/domain/PageRequest"
	modelType          = "org/springframework/ui/Model"
	redirectAttributes = "org/springframework/web/servlet/mvc/support/RedirectAttributes"
)

// paging reports a site in a page view's handler or its two private
// methods (jpa.PageView).
func (w *walker) paging(at sweep.Where) bool {
	return w.pageModel != "" && !w.cross && at.Class == w.controller &&
		(at.Member == w.handler || at.Member == w.dispatch || at.Member == w.pageModel)
}

// pageMembers are the framework calls the witness proved in a page view.
var pageMembers = map[string]bool{
	pageRequestType + ".of(II)L" + pageRequestType + ";":                                                   true,
	pageType + ".getTotalPages()I":                                                                         true,
	pageType + ".getContent()Ljava/util/List;":                                                             true,
	pageType + ".getTotalElements()J":                                                                      true,
	modelType + ".addAttribute(Ljava/lang/String;Ljava/lang/Object;)L" + modelType + ";":                   true,
	redirectAttributes + ".addAttribute(Ljava/lang/String;Ljava/lang/Object;)L" + redirectAttributes + ";": true,
}

// reloading reports a site in the handler of a graph view that loads the
// entity again (jpa.Graph.Reload).
func (w *walker) reloading(at sweep.Where) bool {
	return w.reload && !w.cross && at.Class == w.controller && at.Member == w.handler
}

func isJDKName(name string) bool {
	return strings.HasPrefix(name, "java/") || strings.HasPrefix(name, "javax/sql/") || strings.HasPrefix(name, "javax/naming/") || strings.HasPrefix(name, "javax/crypto/") || strings.HasPrefix(name, "javax/net/") || strings.HasPrefix(name, "javax/xml/") || strings.HasPrefix(name, "javax/security/")
}

func (w *walker) annotations(as []*classfile.Annotation, at sweep.Where) {
	for _, an := range as {
		// A verified plan discharges only the annotation at its exact
		// site. Other methods, attributes and cross-cutters still walk.
		declared := w.declared && at.Class == w.repo && at.Member == w.call && (an.TypeName() == "org/springframework/data/jpa/repository/Query" || an.TypeName() == "org/springframework/data/repository/query/Param")
		wrapper := w.wrapperType != "" && at.Class == w.wrapperType && ((at.Member == "" && an.TypeName() == "jakarta/xml/bind/annotation/XmlRootElement") || (at.Member == w.wrapperGetter && an.TypeName() == "jakarta/xml/bind/annotation/XmlElement"))
		xml := an.TypeName() == "jakarta/xml/bind/annotation/XmlElement" && (w.xmlElements[at.Class+"#"+at.Member] ||
			w.pageGetter != "" && !w.cross && strings.HasPrefix(at.Class+"#"+at.Member, w.pageGetter))
		factory := w.graph && at.Class == w.caller && at.Member == w.dispatch && an.TypeName() == "org/springframework/web/bind/annotation/ModelAttribute"
		handled := !w.cross && (xml || wrapper || declared || factory || (w.cached && at.Class == w.repo && at.Member == w.call && an.TypeName() == "org/springframework/cache/annotation/Cacheable") ||
			(w.batchOwner != "" && at.Class == w.batchOwner && at.Member == w.batchField && an.TypeName() == "org/hibernate/annotations/BatchSize"))
		if !handled {
			w.useType(an.TypeName(), at)
		}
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
		// Only this receiver has a witnessed implementation. The same
		// interface on a different route keeps its ordinary blockers.
		if i == "org/springframework/data/repository/Repository" || i == "org/springframework/data/jpa/repository/JpaRepository" {
			if name == w.repo && !w.cross {
				continue
			}
			reason := w.denied
			if reason == "" || w.cross {
				reason = "no witnessed read or write for this receiver and handler"
			}
			w.block(Blocker{Kind: BlockSeamType, Name: i, Framework: w.a.Cat.FrameworkOf(i), Where: at, Reason: reason})
			continue
		}
		w.useType(i, at)
	}
	w.annotations(c.Annotations, at)
	for _, f := range c.Fields {
		fat := sweep.Where{Class: name, Member: f.Name}
		fmt.Fprintf(h, "field %s %s %04x %v\n", f.Name, f.Descriptor, f.Access, f.ConstantValue)
		hashAnnotations(h, f.Annotations)
		for _, t := range classfile.DescriptorClasses(f.Descriptor) {
			w.useType(t, fat)
		}
		w.annotations(f.Annotations, fat)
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
		// framework (binding, serialisation), so they come too.
		// A proven @InitBinder method can look like a JavaBean setter.
		accessor := isAccessor(m) && !(name == w.controller && w.witnessed[name+"#"+m.Name+m.Descriptor])
		if m.Name == "<init>" || m.Name == "<clinit>" || accessor || (callback && m.Access&classfile.AccSynthetic == 0 && m.Code != nil) {
			w.enqueue(name, m)
		}
	}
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

	for _, t := range classfile.DescriptorClasses(m.Descriptor) {
		w.useType(t, at)
	}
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
				for _, arg := range c.Bootstrap[r.Dynamic.Bootstrap].Args {
					if mh, ok := arg.(classfile.MethodHandle); ok {
						w.member(mh.Ref, true, rat)
					}
				}
			}
		case r.Member.Owner != "":
			w.member(r.Member, r.Op == classfile.OpInvokevirtual || r.Op == classfile.OpInvokeinterface, rat)
		}
	}
}

// member follows a field or method reference.
func (w *walker) member(ref classfile.MemberRef, virtual bool, at sweep.Where) {
	if w.optional && !w.cross && at.Class == w.controller && at.Member == w.handler && ref.Owner == "org/springframework/http/ResponseEntity" && ref.Name == "of" && ref.Descriptor == "(Ljava/util/Optional;)Lorg/springframework/http/ResponseEntity;" {
		return
	}
	if w.page && !w.cross && at.Class == w.caller && at.Member == w.dispatch && ref.Owner == "org/springframework/data/domain/PageRequest" && ref.Name == "of" && ref.Descriptor == "(II)Lorg/springframework/data/domain/PageRequest;" {
		return
	}
	if w.paging(at) && pageMembers[ref.Owner+"."+ref.Name+ref.Descriptor] {
		return
	}
	if w.reloading(at) && ref.Owner == modelAndView && (ref.Name+ref.Descriptor == "<init>(Ljava/lang/String;)V" ||
		ref.Name+ref.Descriptor == "addObject(Ljava/lang/Object;)L"+modelAndView+";") {
		return
	}
	owner := strings.TrimLeft(ref.Owner, "[")
	if strings.HasPrefix(owner, "L") && strings.HasSuffix(owner, ";") {
		owner = owner[1 : len(owner)-1]
	}
	if w.a.kept[owner] {
		w.class(owner)
		if owner == w.repo && strings.HasPrefix(ref.Descriptor, "(") {
			if (!w.cross && at.Class == w.caller && at.Member == w.dispatch || w.reloading(at)) && (ref.Name+ref.Descriptor == w.call || w.writeCalls[ref.Name+ref.Descriptor]) {
				w.tx = true
				return
			}
			w.block(Blocker{Kind: BlockSeamMember, Name: ref.String(), Framework: "spring-data", Where: at, Reason: "unwitnessed repository call"})
		}
		if !strings.HasPrefix(ref.Descriptor, "(") {
			return // a field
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
				w.member(classfile.MemberRef{Owner: real, Name: ref.Name, Descriptor: ref.Descriptor}, false, at)
			}
		}
		if virtual {
			// Class-hierarchy analysis: every kept override may run.
			for _, sub := range w.a.subclasses[owner] {
				if w.a.beanClass[sub] && w.a.Inactive[sub] {
					// A bean the supported region never registers.
					continue
				}
				for _, sm := range w.a.App.Classes[sub].Class.Methods {
					if sm.Name == ref.Name && sm.Descriptor == ref.Descriptor && sm.Code != nil {
						w.enqueue(sub, sm)
					}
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
	w := &walker{a: a, seenM: map[string]bool{}, seenC: map[string]bool{}, seenB: map[string]bool{}}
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
