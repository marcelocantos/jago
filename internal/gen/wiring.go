// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/wiring"
)

// Bean implementation kinds.
const (
	ImplComponent  = "component"   // a translated application class, built by its constructor
	ImplBeanMethod = "bean-method" // the product of a translated @Bean method
	ImplPack       = "pack"        // a framework bean a runtime pack builds
)

// BeanImpl says how Go builds one candidate.
type BeanImpl struct {
	Kind      string
	Candidate *wiring.Candidate
	// Component and bean-method: the class and the constructor or
	// method, with what Spring injects into it.
	Class      string
	Method     *classfile.Member
	Injections []Injection
	// Fields are @Autowired and @Value fields set after construction.
	Fields []FieldInjection
	// PostConstruct are lifecycle methods called once injected.
	PostConstruct []string
	// Bean-method: the configuration class candidate the method is
	// called on; nil for a static method.
	Config *wiring.Candidate
	// Pack: the pack's constructor and the dependencies its
	// expression names.
	Pack *packs.ModelBean
}

// FieldInjection is one injected field.
type FieldInjection struct {
	Field string
	Injection
}

// WiringPlan is the guarded wiring a set of converted operations
// needs: the candidates Go builds, the candidates kept only so guards
// can see them, in registration order, and what could not be resolved.
type WiringPlan struct {
	Universe *spring.Universe
	// Included are the emitted candidates, in registration order.
	Included []*wiring.Candidate
	Impl     map[*wiring.Candidate]*BeanImpl
	// Gates are the gates the included candidates refer to.
	Gates map[string]*wiring.Gate
	// Opaque are condition classes that guard an included candidate
	// and have no Go implementation: open decision points.
	Opaque []OpaqueCondition
	// Unsupported are injections the generator cannot express. Any
	// entry means the operations that need the bean cannot convert.
	Unsupported []Unsupported
	// Keys are the configuration keys the included guards consult.
	Keys []string
}

// OpaqueCondition is one condition class without an implementation.
type OpaqueCondition struct {
	Class   string
	Sources []string
	Why     string
}

// PlanArgs are the inputs of PlanWiring.
type PlanArgs struct {
	Ix       *spring.Index
	Universe *spring.Universe
	Model    *packs.Model
	// Classes and Methods are the closure of the converted
	// operations: kept classes, and kept methods as
	// class.name+descriptor.
	Classes map[string]bool
	Methods map[string]bool
}

var depRef = regexp.MustCompile(`\$(dep|opt)\(([^)]+)\)`)

// PlanWiring computes the wiring for the converted operations.
func PlanWiring(args *PlanArgs) *WiringPlan {
	ix, u := args.Ix, args.Universe
	p := &WiringPlan{Universe: u, Impl: map[*wiring.Candidate]*BeanImpl{}, Gates: map[string]*wiring.Gate{}}
	included := map[*wiring.Candidate]bool{}
	bySource := map[string][]*wiring.Candidate{}
	for _, c := range u.Candidates {
		bySource[c.Source] = append(bySource[c.Source], c)
	}
	ofType := func(t string) []*wiring.Candidate {
		var out []*wiring.Candidate
		for _, c := range u.Candidates {
			for _, ct := range c.Types {
				if ct == t {
					out = append(out, c)
					break
				}
			}
		}
		return out
	}
	isApp := func(class string) bool {
		e, ok := ix.App.Classes[class]
		return ok && e.Origin == appjar.OriginApp
	}

	var queue []*wiring.Candidate
	include := func(c *wiring.Candidate) {
		if !included[c] {
			included[c] = true
			queue = append(queue, c)
		}
	}
	// need marks every candidate that could satisfy a type: each is
	// included, and implemented when Go can build it.
	var need func(t string)
	seenNeed := map[string]bool{}
	need = func(t string) {
		if seenNeed[t] {
			return
		}
		seenNeed[t] = true
		for _, c := range ofType(t) {
			include(c)
		}
	}

	// Roots: the bean candidates the closure contains.
	for _, c := range u.Candidates {
		class, method, isMethod := strings.Cut(c.Source, "#")
		if !isApp(class) {
			continue
		}
		if isMethod {
			for m := range args.Methods {
				if strings.HasPrefix(m, class+"."+method+"(") {
					include(c)
				}
			}
		} else if args.Classes[class] && c.Type == class {
			include(c)
		}
	}

	implement := func(c *wiring.Candidate) {
		class, method, isMethod := strings.Cut(c.Source, "#")
		switch {
		case isApp(class) && !isMethod && c.Type == class:
			// A scanned component or a configuration class.
			cls := ix.App.Classes[class].Class
			impl := &BeanImpl{Kind: ImplComponent, Candidate: c, Class: class}
			ctor, err := constructorOf(ix, cls)
			if err != nil {
				p.Unsupported = append(p.Unsupported, err.(Unsupported))
				return
			}
			impl.Method = ctor
			if impl.Injections, err = methodInjections(ix, class, ctor); err != nil {
				p.Unsupported = append(p.Unsupported, err.(Unsupported))
				return
			}
			for e, ok := ix.App.Classes[class], true; ok && isApp(e.Class.Name); e, ok = ix.App.Classes[e.Class.Super] {
				for _, f := range e.Class.Fields {
					if !ix.Has(f.Annotations, annAutowired) && !ix.Has(f.Annotations, annValue) && !ix.Has(f.Annotations, "jakarta/annotation/Resource") && !ix.Has(f.Annotations, "javax/annotation/Resource") && !ix.Has(f.Annotations, "jakarta/inject/Inject") && !ix.Has(f.Annotations, "javax/inject/Inject") {
						continue
					}
					where := strings.ReplaceAll(class, "/", ".") + " field " + f.Name
					in, err := injectionOf(ix, where, f.Name, f.Descriptor, f.Signature, f.Annotations)
					if err != nil {
						p.Unsupported = append(p.Unsupported, err.(Unsupported))
						return
					}
					impl.Fields = append(impl.Fields, FieldInjection{Field: f.Name, Injection: in})
				}
				for _, m := range e.Class.Methods {
					if ix.Has(m.Annotations, "jakarta/annotation/PostConstruct") || ix.Has(m.Annotations, "javax/annotation/PostConstruct") {
						impl.PostConstruct = append(impl.PostConstruct, m.Name)
					}
					if m.Name != "<init>" && ix.Has(m.Annotations, annAutowired) {
						p.Unsupported = append(p.Unsupported, Unsupported{strings.ReplaceAll(class, "/", ".") + "." + m.Name, "setter or method injection"})
					}
				}
			}
			if ix.IsA(class, "org/springframework/beans/factory/InitializingBean") {
				impl.PostConstruct = append(impl.PostConstruct, "afterPropertiesSet")
			}
			p.Impl[c] = impl
		case isApp(class) && isMethod:
			cls := ix.App.Classes[class].Class
			var m *classfile.Member
			for _, cm := range cls.Methods {
				if cm.Name == method && ix.Has(cm.Annotations, spring.AnnBean) {
					m = cm
				}
			}
			if m == nil {
				return
			}
			impl := &BeanImpl{Kind: ImplBeanMethod, Candidate: c, Class: class, Method: m}
			var err error
			if impl.Injections, err = methodInjections(ix, class, m); err != nil {
				p.Unsupported = append(p.Unsupported, err.(Unsupported))
				return
			}
			if m.Access&classfile.AccStatic == 0 {
				for _, cfg := range bySource[class] {
					if cfg.Type == class {
						impl.Config = cfg
						include(cfg)
					}
				}
			}
			p.Impl[c] = impl
		default:
			if b, ok := args.Model.Beans[c.Type]; ok {
				bean := b
				impl := &BeanImpl{Kind: ImplPack, Candidate: c, Pack: &bean}
				for _, m := range depRef.FindAllStringSubmatch(b.Go, -1) {
					kind := InjectBean
					if m[1] == "opt" {
						kind = InjectOptional
					}
					impl.Injections = append(impl.Injections, Injection{Kind: kind, Type: strings.ReplaceAll(m[2], ".", "/")})
				}
				p.Impl[c] = impl
			}
		}
	}

	seenGate := map[string]bool{}
	var guardNeeds func(gs []wiring.Guard)
	guardNeeds = func(gs []wiring.Guard) {
		for _, g := range gs {
			switch g.Kind {
			case wiring.OnGate:
				if seenGate[g.Gate] {
					continue
				}
				seenGate[g.Gate] = true
				gate := u.Gates[g.Gate]
				if gate == nil {
					continue
				}
				p.Gates[g.Gate] = gate
				guardNeeds(gate.Guards)
				for _, imp := range gate.Importers {
					guardNeeds([]wiring.Guard{{Kind: wiring.OnGate, Gate: imp}})
				}
			case wiring.OnBean, wiring.OnMissingBean, wiring.OnSingleCandidate:
				for _, t := range g.Types {
					need(t)
				}
				for _, n := range g.BeanNames {
					for _, c := range u.Candidates {
						if c.Name == n {
							include(c)
						}
					}
				}
			}
		}
	}

	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		implement(c)
		if impl := p.Impl[c]; impl != nil {
			ins := append([]Injection{}, impl.Injections...)
			for _, f := range impl.Fields {
				ins = append(ins, f.Injection)
			}
			for _, in := range ins {
				if in.Kind == InjectValue {
					continue
				}
				need(in.Type)
				// A required bean that no candidate could ever provide
				// is registered by code this reading cannot see: an
				// import selector, a registrar, a post-processor.
				if in.Kind == InjectBean && len(ofType(in.Type)) == 0 {
					p.Unsupported = append(p.Unsupported, Unsupported{c.Source, "needs a bean of type " + strings.ReplaceAll(in.Type, "/", ".") + ", which no statically readable bean definition provides (it is registered programmatically)"})
				}
			}
		}
		guardNeeds(c.Guards)
	}

	for _, c := range u.Candidates {
		if included[c] {
			p.Included = append(p.Included, c)
		}
	}
	p.collect(args.Model)
	return p
}

// collect gathers the keys consulted and the opaque conditions of the
// included candidates and gates.
func (p *WiringPlan) collect(model *packs.Model) {
	keys := map[string]bool{}
	opaque := map[string]*OpaqueCondition{}
	builtin := wiring.Builtin()
	visit := func(gs []wiring.Guard) {
		for _, g := range gs {
			switch g.Kind {
			case wiring.OnProperty:
				prefix := g.Prefix
				if prefix != "" && !strings.HasSuffix(prefix, ".") {
					prefix += "."
				}
				for _, n := range g.Names {
					keys[prefix+n] = true
				}
			case wiring.OnThreading:
				keys["spring.threads.virtual.enabled"] = true
			case wiring.OnWebApplication, wiring.OnNotWebApplication:
				keys["spring.main.web-application-type"] = true
			case wiring.OnProfile:
				keys["spring.profiles.active"] = true
			case wiring.Custom:
				if g.Class == "jago/NotExcluded" {
					keys["spring.autoconfigure.exclude"] = true
					continue
				}
				if builtin[g.Class] != nil || model.Conditions[g.Class] != "" {
					continue
				}
				o := opaque[g.Class]
				if o == nil {
					o = &OpaqueCondition{Class: g.Class, Why: g.Why}
					opaque[g.Class] = o
				}
				o.Sources = append(o.Sources, g.Source)
			}
		}
	}
	for _, c := range p.Included {
		visit(c.Guards)
	}
	for _, g := range p.Gates {
		visit(g.Guards)
	}
	for k := range keys {
		p.Keys = append(p.Keys, k)
	}
	sort.Strings(p.Keys)
	for _, o := range opaque {
		sort.Strings(o.Sources)
		o.Sources = dedupeSorted(o.Sources)
		p.Opaque = append(p.Opaque, *o)
	}
	sort.Slice(p.Opaque, func(i, j int) bool { return p.Opaque[i].Class < p.Opaque[j].Class })
	sort.Slice(p.Unsupported, func(i, j int) bool { return p.Unsupported[i].Error() < p.Unsupported[j].Error() })
}

func dedupeSorted(in []string) []string {
	var out []string
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}

// Describe prints the plan for people.
func (p *WiringPlan) Describe() string {
	var sb strings.Builder
	for _, c := range p.Included {
		kind := "presence-only"
		if impl := p.Impl[c]; impl != nil {
			kind = impl.Kind
		}
		fmt.Fprintf(&sb, "%-14s %-40s %s\n", kind, c.Name, c.Source)
	}
	return sb.String()
}
