// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package census measures what stands between each corpus service and
// conversion (target T7): open sites, extension points, decision
// points, and for every operation whether it closes and what its
// first unsupported dependency is. It reads built jars only; nothing
// here boots an application.
package census

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/wiring"
)

// Service is the census of one service.
type Service struct {
	Name      string `json:"name"`
	BootMajor int    `json:"boot_major,omitempty"`
	// AppClasses and Operations size the service.
	AppClasses int `json:"app_classes"`
	// Modules are the dependency jars that are the project's own
	// modules: their classes count as the application's.
	Modules []string `json:"modules,omitempty"`

	// Sites: every site of the sweep by status, and how many stay
	// open after static and pack discharge.
	Sites SiteCounts `json:"sites"`
	// Extensions are the framework extension interfaces the
	// application implements, by kind, with the classes.
	Extensions map[string][]string `json:"framework_extensions"`
	// ExtensionTypes are the distinct framework types implemented or
	// extended.
	ExtensionTypes []string `json:"framework_extension_types"`

	// DecisionPoints classifies the configuration keys that guards on
	// this class path consult.
	DecisionPoints DecisionPoints `json:"decision_points"`
	// KeysConsulted are the documented configuration keys consulted by
	// definition-phase code (conditions on bean candidates).
	KeysConsulted       []string `json:"documented_keys_consulted"`
	UndocumentedKeys    []string `json:"undocumented_keys_consulted"`
	DocumentedKeysTotal int      `json:"documented_keys_on_class_path"`
	// OpaqueConditions are condition classes with no Go
	// implementation, with how many candidates each guards.
	OpaqueConditions map[string]int `json:"opaque_conditions"`
	// DynamicImports are import selectors and registrars: definition
	// phase code that registers beans programmatically.
	DynamicImports map[string]int `json:"dynamic_imports"`
	Candidates     int            `json:"bean_candidates"`
	AppCandidates  int            `json:"application_bean_candidates"`
	// Environments compares the service's reference configurations in
	// pairs: which bean candidates are wired differently and how many
	// operations reach one. Present for a service with at least two.
	Environments *Environments `json:"environments,omitempty"`

	Operations []Operation `json:"operations"`
	// SeamTypes and SeamMembers are what the application's kept code
	// references in replaced frameworks.
	SeamTypes   []string `json:"seam_types"`
	SeamMembers []string `json:"seam_members"`
	// Stereotypes counts application classes by Spring stereotype and
	// InjectedFrameworkTypes lists the framework types the
	// application's beans ask for: the bean kinds it relies on.
	Stereotypes            map[string]int `json:"stereotypes"`
	InjectedFrameworkTypes []string       `json:"injected_framework_types"`
	Notes                  []string       `json:"notes,omitempty"`
}

// SiteCounts counts sweep sites.
type SiteCounts struct {
	PrimitivesStatic int `json:"jvm_primitives_resolved_statically"`
	PrimitivesOpen   int `json:"jvm_primitives_open"`
	SeamTypesPack    int `json:"framework_types_resolved_by_pack"`
	SeamTypesOpen    int `json:"framework_types_open"`
	SeamMembersPack  int `json:"framework_members_resolved_by_pack"`
	SeamMembersOpen  int `json:"framework_members_open"`
	OpenSites        int `json:"open_sites_after_discharge"`
}

// DecisionPoints counts configuration keys by state
// (docs/design/principles.md section 3), under the packs that exist.
// A key is free when every bean candidate it guards has a modelled
// type, fixed when none has, constrained otherwise.
type DecisionPoints struct {
	Free        int      `json:"free"`
	Constrained int      `json:"constrained"`
	Fixed       int      `json:"fixed"`
	FreeKeys    []string `json:"free_keys,omitempty"`
}

// Operation is the census of one operation.
type Operation struct {
	Name          string           `json:"name"`
	Kind          string           `json:"kind"`
	Write         bool             `json:"write"`
	Transactional bool             `json:"transactional"`
	Closes        bool             `json:"closes"`
	First         *closure.Blocker `json:"first_blocker,omitempty"`
	BlockerCount  int              `json:"blocker_count"`
	Methods       int              `json:"closure_methods"`
	// Blockers are every distinct blocker's name, for the corpus-wide
	// question of how much must be modelled before the operation
	// closes.
	Blockers []string `json:"blockers"`
	// OwnBlockers are the blockers first met in the handler's own
	// call tree; the rest are met only in code Spring applies around
	// the operation (filters, security configuration, advice, bean
	// methods whose product the framework consumes).
	OwnBlockers []string `json:"own_blockers"`
}

// OperationWorkers is how many closure analyses Measure runs side by
// side over one service's operations.
var OperationWorkers = 6

var stereotypes = map[string]string{
	"org/springframework/stereotype/Controller":                           "controller",
	"org/springframework/web/bind/annotation/RestController":              "rest-controller",
	"org/springframework/stereotype/Service":                              "service",
	"org/springframework/stereotype/Repository":                           "repository",
	"org/springframework/context/annotation/Configuration":                "configuration",
	"org/springframework/web/bind/annotation/ControllerAdvice":            "controller-advice",
	"org/springframework/web/bind/annotation/RestControllerAdvice":        "rest-controller-advice",
	"org/aspectj/lang/annotation/Aspect":                                  "aspect",
	"jakarta/persistence/Entity":                                          "jpa-entity",
	"javax/persistence/Entity":                                            "jpa-entity",
	"org/springframework/boot/context/properties/ConfigurationProperties": "configuration-properties",
	"org/apache/ibatis/annotations/Mapper":                                "mybatis-mapper",
}

// Measure takes the census of one built application. refs are the
// service's reference configurations; with two or more, the census
// also compares them (environments.go).
func Measure(name string, app *appjar.App, cat *packs.Catalog, model *packs.Model, refs []ReferenceConfig) *Service {
	s := &Service{Name: name, Extensions: map[string][]string{}, OpaqueConditions: map[string]int{}, DynamicImports: map[string]int{}, Stereotypes: map[string]int{}}
	s.AppClasses = len(app.AppClasses())

	rep := sweep.Run(app, cat, model)
	for _, p := range rep.Primitives {
		if p.Status == sweep.StatusStatic {
			s.Sites.PrimitivesStatic++
		} else {
			s.Sites.PrimitivesOpen++
		}
	}
	for _, t := range rep.SeamTypes {
		s.SeamTypes = append(s.SeamTypes, t.Type)
		if t.Status == sweep.StatusPack {
			s.Sites.SeamTypesPack++
		} else {
			s.Sites.SeamTypesOpen++
		}
	}
	for _, m := range rep.SeamMembers {
		s.SeamMembers = append(s.SeamMembers, m.Member)
		if m.Status == sweep.StatusPack {
			s.Sites.SeamMembersPack++
		} else {
			s.Sites.SeamMembersOpen++
		}
	}
	s.Sites.OpenSites = rep.Summary.OpenSites
	extTypes := map[string]bool{}
	for _, p := range rep.Participants {
		s.Extensions[p.Kind] = append(s.Extensions[p.Kind], p.Class)
		if p.Kind != "registered" {
			for _, v := range p.Via {
				extTypes[v] = true
			}
		}
	}
	for t := range extTypes {
		s.ExtensionTypes = append(s.ExtensionTypes, t)
	}
	sort.Strings(s.ExtensionTypes)

	// The closure of each operation is independent of the others, and
	// a large service has hundreds of them: several analyses, each with
	// its own state over the same read-only application, share the
	// operations between them. Results keep the operations' order.
	an := closure.New(app, cat, model)
	ix := an.Ix
	ops := ix.Operations()
	envs := newEnvMeasure(app, ix.Candidates(), refs, len(ops))
	s.Operations = make([]Operation, len(ops))
	workers := min(OperationWorkers, len(ops))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			analysis := an
			if w > 0 {
				analysis = closure.New(app, cat, model)
			}
			for i := w; i < len(ops); i += workers {
				op := ops[i]
				res := analysis.Analyze(op)
				envs.addOperation(i, res)
				o := Operation{Name: op.Name, Kind: op.Kind, Closes: res.Closes, First: res.First, BlockerCount: len(res.Blockers), Methods: len(res.Methods), Transactional: res.Transactional}
				switch op.Kind {
				case "http":
					o.Write = op.HTTPMethod == "POST" || op.HTTPMethod == "PUT" || op.HTTPMethod == "PATCH" || op.HTTPMethod == "DELETE"
				default:
					o.Write = true
				}
				o.Blockers, o.OwnBlockers = []string{}, []string{}
				for _, b := range res.Blockers {
					o.Blockers = append(o.Blockers, b.Kind+" "+b.Name)
					if !b.CrossCutting {
						o.OwnBlockers = append(o.OwnBlockers, b.Kind+" "+b.Name)
					}
				}
				s.Operations[i] = o
			}
		}()
	}
	wg.Wait()
	s.Environments = envs.finish()

	// Stereotypes and injected framework types.
	injected := map[string]bool{}
	for _, n := range app.AppClasses() {
		c := app.Classes[n].Class
		for ann, label := range stereotypes {
			if ix.Has(c.Annotations, ann) && hasDirect(c.Annotations, ann) {
				s.Stereotypes[label]++
			}
		}
		if !ix.Has(c.Annotations, spring.AnnComponent) {
			continue
		}
		for _, m := range c.Methods {
			if m.Name != "<init>" && !ix.Has(m.Annotations, spring.AnnBean) && !ix.Has(m.Annotations, "org/springframework/beans/factory/annotation/Autowired") {
				continue
			}
			for _, t := range descriptorParams(m.Descriptor) {
				if cat.FrameworkOf(t) != "" {
					if _, kept := app.Classes[t]; kept && app.Classes[t].Origin == appjar.OriginApp {
						continue
					}
					injected[t] = true
				}
			}
		}
		for _, f := range c.Fields {
			if ix.Has(f.Annotations, "org/springframework/beans/factory/annotation/Autowired") || ix.Has(f.Annotations, "jakarta/annotation/Resource") || ix.Has(f.Annotations, "javax/annotation/Resource") || ix.Has(f.Annotations, "jakarta/inject/Inject") || ix.Has(f.Annotations, "javax/inject/Inject") {
				for _, t := range descriptorParams("(" + f.Descriptor + ")V") {
					if cat.FrameworkOf(t) != "" {
						injected[t] = true
					}
				}
			}
		}
	}
	for t := range injected {
		s.InjectedFrameworkTypes = append(s.InjectedFrameworkTypes, t)
	}
	sort.Strings(s.InjectedFrameworkTypes)

	s.decisionPoints(app, ix, model)
	for _, l := range []*[]string{&s.InjectedFrameworkTypes, &s.KeysConsulted, &s.UndocumentedKeys, &s.ExtensionTypes, &s.SeamTypes, &s.SeamMembers} {
		if *l == nil {
			*l = []string{}
		}
	}
	sort.Strings(s.SeamTypes)
	sort.Strings(s.SeamMembers)
	return s
}

func hasDirect(anns []*appjarAnnotation, want string) bool {
	for _, a := range anns {
		if a.TypeName() == want {
			return true
		}
	}
	return false
}

func descriptorParams(desc string) []string {
	var out []string
	i := strings.IndexByte(desc, ')')
	if i < 0 {
		return nil
	}
	for _, t := range classNames(desc[:i+1]) {
		out = append(out, t)
	}
	return out
}

// decisionPoints reads the guards on every bean candidate.
func (s *Service) decisionPoints(app *appjar.App, ix *spring.Index, model *packs.Model) {
	u := ix.Candidates()
	s.Notes = append(s.Notes, u.Notes...)
	s.Candidates = len(u.Candidates)
	documented := map[string]bool{}
	for path, files := range app.LibMeta {
		if !strings.HasSuffix(path, "spring-configuration-metadata.json") {
			continue
		}
		for _, f := range files {
			var meta struct {
				Properties []struct {
					Name string `json:"name"`
				} `json:"properties"`
			}
			if json.Unmarshal(f.Data, &meta) == nil {
				for _, p := range meta.Properties {
					documented[p.Name] = true
				}
			}
		}
	}
	s.DocumentedKeysTotal = len(documented)

	type keyUse struct{ modelled, unmodelled int }
	keys := map[string]*keyUse{}
	builtin := wiring.Builtin()
	note := func(c *wiring.Candidate, gs []wiring.Guard, seenOpaque map[string]bool) {
		_, modelled := model.Types[c.Type]
		for _, g := range gs {
			var ks []string
			switch g.Kind {
			case wiring.OnProperty:
				prefix := g.Prefix
				if prefix != "" && !strings.HasSuffix(prefix, ".") {
					prefix += "."
				}
				for _, n := range g.Names {
					ks = append(ks, prefix+n)
				}
			case wiring.OnThreading:
				ks = []string{"spring.threads.virtual.enabled"}
			case wiring.OnWebApplication, wiring.OnNotWebApplication:
				ks = []string{"spring.main.web-application-type"}
			case wiring.OnProfile:
				ks = []string{"spring.profiles.active"}
			case wiring.Custom:
				if g.Class == "jago/NotExcluded" {
					ks = []string{"spring.autoconfigure.exclude"}
				} else if builtin[g.Class] == nil && !seenOpaque[g.Class+"@"+g.Source] {
					seenOpaque[g.Class+"@"+g.Source] = true
					s.OpaqueConditions[g.Class]++
				}
			}
			for _, k := range ks {
				if keys[k] == nil {
					keys[k] = &keyUse{}
				}
				if modelled {
					keys[k].modelled++
				} else {
					keys[k].unmodelled++
				}
			}
		}
	}
	seenOpaque := map[string]bool{}
	for _, c := range u.Candidates {
		if e, ok := app.Classes[strings.SplitN(c.Source, "#", 2)[0]]; ok && e.Origin == appjar.OriginApp {
			s.AppCandidates++
		}
		note(c, c.Guards, seenOpaque)
		// The gates the candidate sits behind guard it too.
		seen := map[string]bool{}
		var walk func(gs []wiring.Guard)
		walk = func(gs []wiring.Guard) {
			for _, g := range gs {
				if g.Kind != wiring.OnGate || seen[g.Gate] {
					continue
				}
				seen[g.Gate] = true
				gate := u.Gates[g.Gate]
				if gate == nil {
					continue
				}
				note(c, gate.Guards, seenOpaque)
				for _, imp := range gate.Importers {
					walk([]wiring.Guard{{Kind: wiring.OnGate, Gate: imp}})
				}
			}
		}
		walk(c.Guards)
	}
	for _, d := range u.Dynamic {
		s.DynamicImports[d.Class]++
	}
	for k, use := range keys {
		if documented[k] {
			s.KeysConsulted = append(s.KeysConsulted, k)
		} else {
			s.UndocumentedKeys = append(s.UndocumentedKeys, k)
		}
		switch {
		case use.unmodelled == 0:
			s.DecisionPoints.Free++
			s.DecisionPoints.FreeKeys = append(s.DecisionPoints.FreeKeys, k)
		case use.modelled == 0:
			s.DecisionPoints.Fixed++
		default:
			s.DecisionPoints.Constrained++
		}
	}
	sort.Strings(s.KeysConsulted)
	sort.Strings(s.UndocumentedKeys)
	sort.Strings(s.DecisionPoints.FreeKeys)
}
