// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package sweep finds every point in a built application where code
// can enter or be chosen by name (docs/design/principles.md section 6).
// It is default-deny: a reference from kept code into a replaced
// framework that no pack models is reported, never assumed harmless.
package sweep

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
)

// Site statuses.
const (
	StatusStatic = "static" // resolved statically: the deciding argument is a constant
	StatusPack   = "pack"   // resolved by a pack: a model entry covers the reference
	StatusOpen   = "open"   // needs a decision
)

// Report is the sweep's output. Every list is sorted, so two runs on
// the same input give the same bytes.
type Report struct {
	Summary      Summary       `json:"summary"`
	Primitives   []Primitive   `json:"primitives"`
	SeamTypes    []SeamType    `json:"seam_types"`
	SeamMembers  []SeamMember  `json:"seam_members"`
	Participants []Participant `json:"participants"`
	// JDKMembers are the JDK fields and methods kept code uses. The
	// JDK is default-denied like a framework: a member with no model
	// entry is open. The primitives above are the members known to
	// load or choose code; this list is what makes the sweep complete
	// for the ones nobody has classified. A member reached through a
	// kept subclass is attributed to the JDK supertype; the JDK's own
	// hierarchy is not walked, so a member a JDK type inherits from a
	// modelled supertype is reported open: over-reporting, never the
	// reverse.
	JDKMembers  []SeamMember `json:"jdk_members"`
	KeptLibrary []string     `json:"kept_library_classes"`
	// WitnessedOnly are the dependency classes kept only because a
	// boot of real Spring registered them: no static rule reached
	// them. Present when witness facts were given.
	WitnessedOnly []WitnessedClass `json:"witnessed_only,omitempty"`
	// Lifecycle compares init and destroy registrations for each recorded boot.
	Lifecycle []LifecycleComparison `json:"lifecycle,omitempty"`
	// ScheduledMethods comes from the kept class files, including classes
	// brought into scope by facts. Each boot is compared separately.
	ScheduledMethods []witness.ScheduledMethod `json:"scheduled_methods,omitempty"`
	Scheduled        []ScheduledComparison     `json:"scheduled,omitempty"`
	// WitnessedFrameworkMade are the dependency classes outside the
	// frameworks that a boot registered through a factory that is not
	// kept code, and that nothing keeps. A matching product class
	// argument brings the class into WitnessedOnly. Without that
	// evidence the choice may still belong to the application. List
	// the remaining classes here for a person to judge (J31).
	WitnessedFrameworkMade []WitnessedClass `json:"witnessed_framework_made,omitempty"`
	// UnreferencedLibraries are the dependency jars that hold classes
	// outside every framework and the JDK, none of which is kept: no
	// code or resource of the application leads to them. They run only
	// if a framework's own code uses them (the Redis driver behind
	// Spring Data's auto-configuration), and are replaced with it;
	// their internals are not swept. Listed so that the boundary is
	// visible.
	UnreferencedLibraries []UnreferencedLibrary `json:"unreferenced_libraries"`
	Missing               []string              `json:"missing_classes"`
	Skipped               []string              `json:"unparsed_class_files"`
	bodies                BodyAttestation
}

// BodyAttestation is issued when the sweep reads every class and method
// body in its inventory. In particular a zero-value report cannot issue it.
type BodyAttestation struct {
	app *appjar.App
}

func (r *Report) BodyAttestation() BodyAttestation { return r.bodies }

func (a BodyAttestation) Covers(app *appjar.App) bool { return app != nil && a.app == app }

// WitnessedClass is one class kept only because Spring registered it.
type WitnessedClass struct {
	Class string `json:"class"`
	// Beans names the beans that show it, as configuration:bean.
	Beans []string `json:"beans"`
}

// UnreferencedLibrary is one dependency jar no kept code leads to.
type UnreferencedLibrary struct {
	Jar string `json:"jar"`
	// Classes is how many of its classes are outside every framework
	// and the JDK.
	Classes int `json:"classes"`
}

// Summary counts the report.
type Summary struct {
	Scheduled          []ScheduledSummary `json:"scheduled,omitempty"`
	Lifecycle          []LifecycleSummary `json:"lifecycle,omitempty"`
	AppClasses         int                `json:"app_classes"`
	KeptLibraryClasses int                `json:"kept_library_classes"`
	DependencyJars     int                `json:"dependency_jars"`
	Primitives         map[string]int     `json:"primitives_by_status"`
	SeamTypes          map[string]int     `json:"seam_types_by_status"`
	SeamMembers        map[string]int     `json:"seam_members_by_status"`
	SeamByFramework    map[string]int     `json:"seam_types_by_framework"`
	JDKMembers         map[string]int     `json:"jdk_members_by_status"`
	Participants       map[string]int     `json:"participants_by_kind"`
	OpenSites          int                `json:"open_sites"`
}

// Where names a place in kept code.
type Where struct {
	Class  string `json:"class"`
	Member string `json:"member,omitempty"` // name+descriptor; empty for class-level
	Line   int    `json:"line,omitempty"`
	PC     int    `json:"pc,omitempty"`
	// Variant is set when the site is in another body of the class
	// that a JVM may load in place of the usual one (a multi-release
	// version, a duplicate entry); it says which.
	Variant string `json:"variant,omitempty"`
}

func (w Where) key() string {
	return fmt.Sprintf("%s\x00%s\x00%08d\x00%s", w.Class, w.Member, w.PC, w.Variant)
}

// Primitive is one call to a JVM dynamic primitive in kept code.
type Primitive struct {
	Where
	Primitive string `json:"primitive"`
	Category  string `json:"category"`
	Status    string `json:"status"`
	// Value is the constant that resolved the site, when static.
	Value string `json:"value,omitempty"`
}

// SeamType is one framework type that kept code refers to.
type SeamType struct {
	Type      string `json:"type"`
	Framework string `json:"framework"`
	Status    string `json:"status"`
	Pack      string `json:"pack,omitempty"`
	// Uses lists how the type is used: annotation, supertype, signature,
	// code, constant.
	Uses []string `json:"uses"`
	// ReferencedBy lists the kept classes that refer to it.
	ReferencedBy []string `json:"referenced_by"`
}

// SeamMember is one framework field or method that kept code uses.
type SeamMember struct {
	Member    string  `json:"member"` // owner.name+descriptor
	Framework string  `json:"framework"`
	Status    string  `json:"status"`
	Pack      string  `json:"pack,omitempty"`
	Sites     []Where `json:"sites"`
	// OpenReason says why a modelled member is still open.
	OpenReason string `json:"open_reason,omitempty"`
}

// Participant is a kept class that takes part in the framework's
// definition phase or extends the framework.
type Participant struct {
	Class string `json:"class"`
	// Kind is the first of the class's kinds in the order of the
	// definition phase first; Kinds lists every one, since a class may
	// be a repository and conditional, or a filter and a bean reader.
	Kind  string   `json:"kind"`
	Kinds []string `json:"kinds,omitempty"`
	// Via lists the framework types or registration files that make it
	// a participant.
	Via []string `json:"via"`
	// Names are the string constants in the class that name a class on
	// the class path: what an import selector or a registrar may bring
	// in by name. The participant stays an open decision point; this
	// is what there is to see.
	Names []string `json:"names_classes,omitempty"`
}

type sweeper struct {
	jdkMembers map[string]*SeamMember
	benign     map[string]bool
	app        *appjar.App
	cat        *packs.Catalog
	model      *packs.Model
	kept       map[string]bool
	missing    map[string]bool
	// annKind is the participant kind an annotation gives a class.
	annKind map[string]string
	// libClasses are the dependency classes outside every framework
	// and the JDK, sorted, for finding those under a package.
	libClasses []string
	// witnessed are the beans Spring was seen to register;
	// witnessedOnly the classes kept for that reason alone, with the
	// beans that show them.
	witnessed     []Witnessed
	witnessedOnly map[string][]string
	// frameworkMade are the unkept dependency classes Spring was seen
	// to register through a factory that is not kept code.
	frameworkMade map[string][]string
	// lifecycle maps a kept class to the methods the container calls
	// on it because a factory method makes it (a declared or inferred
	// init or destroy method).
	lifecycle map[string][]factoryCallback
}

// Run sweeps a loaded application.
func Run(app *appjar.App, cat *packs.Catalog, model *packs.Model) *Report {
	return RunWitnessed(app, cat, model, nil)
}

// Witnessed is one bean that real Spring registered when the
// application was booted under a reference configuration (jago
// witness). Class names are internal names.
type Witnessed struct {
	Config string // the reference configuration's name
	Bean   string // the bean's name
	Type   string // the class of the bean
	// DefinitionClass is the class the bean definition names when it
	// differs from Type: a FactoryBean, whose product is the bean.
	DefinitionClass string
	// FactoryType is the class of the bean whose factory method made
	// this one; empty when the bean was scanned, imported or
	// registered directly.
	FactoryType string
	// ProductClassArgument means the definition passed the observed
	// product class explicitly to its factory, e.g. createBean(Class).
	ProductClassArgument bool
}

// RunWitnessed sweeps a loaded application and reconciles what the
// static rules keep with the beans Spring was seen to register. A
// dependency class outside the frameworks that Spring registered
// without a framework factory (found by a scan, imported, or made by
// kept code) and that no static rule reached is kept all the same and
// listed in the report as witnessed only: a miss of the static rules,
// made visible and repaired for the configurations that were booted.
// A boot shows what was registered under its configuration; it says
// nothing of beans behind a guard that configuration did not open.
func RunWitnessed(app *appjar.App, cat *packs.Catalog, model *packs.Model, witnessed []Witnessed) *Report {
	return RunWithFacts(app, cat, model, Facts{Beans: witnessed})
}

// RunWithFacts also compares the participants with each boot's registrations.
func RunWithFacts(app *appjar.App, cat *packs.Catalog, model *packs.Model, facts Facts) *Report {
	s := &sweeper{app: app, cat: cat, model: model, kept: map[string]bool{}, missing: map[string]bool{}, witnessed: facts.Beans, witnessedOnly: map[string][]string{}, frameworkMade: map[string][]string{}}
	s.benign = map[string]bool{}
	for _, b := range cat.BenignMembers {
		s.benign[b] = true
	}
	s.annKind = map[string]string{}
	for kind, anns := range cat.AnnotationParticipants {
		for _, a := range anns {
			s.annKind[a] = kind
		}
	}
	for name, e := range app.Classes {
		if e.Origin != appjar.OriginApp && cat.FrameworkOf(name) == "" && !jdkPackage(name) {
			s.libClasses = append(s.libClasses, name)
		}
	}
	sort.Strings(s.libClasses)
	s.closeKept()
	s.findLifecycle()

	rep := &Report{Skipped: append([]string(nil), app.Skipped...)}
	prims := map[string]*packs.Primitive{}
	for i := range cat.Primitives {
		p := &cat.Primitives[i]
		prims[p.Owner+"."+p.Name] = p
	}
	knownBoot := map[string]bool{}
	for _, b := range cat.KnownBootstraps {
		knownBoot[b] = true
	}
	extKind := map[string]string{}
	for kind, types := range cat.ExtensionPoints {
		for _, t := range types {
			extKind[t] = kind
		}
	}

	types := map[string]*SeamType{}
	typeUses := map[string]map[string]bool{}
	typeBy := map[string]map[string]bool{}
	members := map[string]*SeamMember{}
	s.jdkMembers = map[string]*SeamMember{}
	noteType := func(from, name, use string) {
		name = elementClass(name)
		if name == "" {
			return
		}
		fw := s.frameworkOf(name)
		if fw == "" {
			return
		}
		if types[name] == nil {
			types[name] = &SeamType{Type: name, Framework: fw}
			typeUses[name] = map[string]bool{}
			typeBy[name] = map[string]bool{}
		}
		typeUses[name][use] = true
		typeBy[name][from] = true
	}

	// sweepBody reads one body of a kept class. variant is empty for
	// the body in app.Classes.
	sweepBody := func(name, origin string, c *classfile.Class, variant string) {
		noteType(name, c.Super, "supertype")
		for _, i := range c.Interfaces {
			noteType(name, i, "supertype")
		}
		for _, t := range classfile.DescriptorClasses(c.Signature) {
			noteType(name, t, "signature")
		}
		// An annotation is a reference to its type, to each element it
		// assigns and to each enum constant among the values: the
		// framework reads them, so each is a seam member.
		annotated := func(as []*classfile.Annotation, member string) {
			s.noteAnnotations(name, as, noteType)
			w := Where{Class: name, Member: member, Variant: variant}
			s.annotationMembers(as, w, members, func(t, use string) { noteType(name, t, use) })
		}
		annotated(c.Annotations, "")
		annotated(c.TypeAnnotations, "")
		for _, k := range c.ConstantClasses() {
			noteType(name, k, "constant")
		}
		// Every descriptor in the constant pool, whichever instruction
		// or bootstrap method uses it: the type of a dynamic constant
		// and a method type handed to a bootstrap are resolved by the
		// JVM like the descriptor of a call.
		for _, d := range c.ConstantDescriptors() {
			for _, t := range classfile.DescriptorClasses(d) {
				noteType(name, t, "signature")
			}
		}
		// A native method's body is machine code bound by name outside
		// the class files.
		for _, m := range c.Methods {
			if err := m.BodyError(); err != nil {
				rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s: %s.%s%s: %v", origin, name, m.Name, m.Descriptor, err))
			}
			if m.Access&classfile.AccNative != 0 {
				rep.Primitives = append(rep.Primitives, Primitive{Where: Where{Class: name, Member: m.Name + m.Descriptor, Variant: variant}, Primitive: "native method", Category: "native", Status: StatusOpen})
			}
		}
		for _, list := range [][]*classfile.Member{c.Fields, c.Methods} {
			for _, m := range list {
				for _, t := range classfile.DescriptorClasses(m.Descriptor) {
					noteType(name, t, "signature")
				}
				for _, t := range classfile.DescriptorClasses(m.Signature) {
					noteType(name, t, "signature")
				}
				for _, t := range m.Exceptions {
					noteType(name, t, "signature")
				}
				annotated(m.Annotations, m.Name+m.Descriptor)
				annotated(m.TypeAnnotations, m.Name+m.Descriptor)
				for _, pa := range m.ParamAnnotations {
					annotated(pa, m.Name+m.Descriptor)
				}
				if m.AnnotationDefault != nil {
					s.noteElement(name, *m.AnnotationDefault, noteType)
					s.elementMembers(*m.AnnotationDefault, Where{Class: name, Member: m.Name + m.Descriptor, Variant: variant}, members, func(t, use string) { noteType(name, t, use) })
				}
				if m.Code == nil || m.BodyError() != nil {
					continue
				}
				for _, h := range m.Code.Handlers {
					noteType(name, h, "code")
				}
				for i := range m.Code.Refs {
					r := &m.Code.Refs[i]
					w := Where{Class: name, Member: m.Name + m.Descriptor, Line: r.Line, PC: r.PC, Variant: variant}
					s.sweepRef(c, r, w, prims, knownBoot, rep, members, func(t, use string) { noteType(name, t, use) })
				}
			}
		}
	}
	// The module descriptor carries annotations and nothing else the
	// sweep reads.
	if d := app.ModuleDescriptor; d != nil {
		w := Where{Class: moduleDescriptor}
		s.noteAnnotations(moduleDescriptor, d.Annotations, noteType)
		s.annotationMembers(d.Annotations, w, members, func(t, use string) { noteType(moduleDescriptor, t, use) })
	}
	for _, name := range s.keptNames() {
		e := app.Classes[name]
		// A scan whose packages come from configuration: which
		// classes it brings in is decided when the service starts.
		if s.scans(name) {
			for _, body := range s.bodies(name) {
				for _, str := range annotationStrings(body) {
					if strings.Contains(str, "${") {
						rep.Primitives = append(rep.Primitives, Primitive{Where: Where{Class: name}, Primitive: "component scan of packages named by configuration: " + str, Category: "component-scan", Status: StatusOpen})
					}
				}
			}
		}
		sweepBody(name, e.Origin, e.Class, "")
		for _, v := range app.Variants[name] {
			sweepBody(name, e.Origin, v.Class, v.Label)
		}
		// A kept class that is itself a class loader defines classes.
		if s.hasSuper(name, "java/lang/ClassLoader") {
			rep.Primitives = append(rep.Primitives, Primitive{Where: Where{Class: name}, Primitive: "extends java/lang/ClassLoader", Category: "class-define", Status: StatusOpen})
		}
		if p := s.participant(name, extKind); p != nil {
			rep.Participants = append(rep.Participants, *p)
		}
	}
	s.registered(rep)
	s.manifest(rep)

	for name, t := range types {
		if _, ok := model.Types[name]; ok {
			t.Status = StatusPack
			t.Pack = model.Pack[name]
		} else {
			t.Status = StatusOpen
		}
		t.Uses = sortedKeys(typeUses[name])
		t.ReferencedBy = sortedKeys(typeBy[name])
		rep.SeamTypes = append(rep.SeamTypes, *t)
	}
	for _, m := range members {
		sort.Slice(m.Sites, func(i, j int) bool { return m.Sites[i].key() < m.Sites[j].key() })
		rep.SeamMembers = append(rep.SeamMembers, *m)
	}
	for _, m := range s.jdkMembers {
		sort.Slice(m.Sites, func(i, j int) bool { return m.Sites[i].key() < m.Sites[j].key() })
		rep.JDKMembers = append(rep.JDKMembers, *m)
	}
	if rep.JDKMembers == nil {
		rep.JDKMembers = []SeamMember{}
	}
	sort.Slice(rep.JDKMembers, func(i, j int) bool { return rep.JDKMembers[i].Member < rep.JDKMembers[j].Member })
	sort.Slice(rep.SeamTypes, func(i, j int) bool { return rep.SeamTypes[i].Type < rep.SeamTypes[j].Type })
	sort.Slice(rep.SeamMembers, func(i, j int) bool { return rep.SeamMembers[i].Member < rep.SeamMembers[j].Member })
	sort.Slice(rep.Primitives, func(i, j int) bool {
		a, b := rep.Primitives[i], rep.Primitives[j]
		if a.key() != b.key() {
			return a.key() < b.key()
		}
		return a.Primitive < b.Primitive
	})
	sort.Slice(rep.Participants, func(i, j int) bool {
		a, b := rep.Participants[i], rep.Participants[j]
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		return a.Kind < b.Kind
	})
	for name := range s.kept {
		if app.Classes[name].Origin != appjar.OriginApp {
			rep.KeptLibrary = append(rep.KeptLibrary, name)
		}
	}
	if rep.KeptLibrary == nil {
		rep.KeptLibrary = []string{}
	}
	if rep.Primitives == nil {
		rep.Primitives = []Primitive{}
	}
	sort.Strings(rep.KeptLibrary)
	perJar, keptInJar := map[string]int{}, map[string]bool{}
	for _, name := range s.libClasses {
		jar := app.Classes[name].Origin
		perJar[jar]++
		keptInJar[jar] = keptInJar[jar] || s.kept[name]
	}
	for _, class := range sortedKeys(keysOf(s.witnessedOnly)) {
		beans := s.witnessedOnly[class]
		sort.Strings(beans)
		rep.WitnessedOnly = append(rep.WitnessedOnly, WitnessedClass{Class: class, Beans: beans})
	}
	for _, class := range sortedKeys(keysOf(s.frameworkMade)) {
		if s.kept[class] {
			continue
		}
		beans := s.frameworkMade[class]
		sort.Strings(beans)
		rep.WitnessedFrameworkMade = append(rep.WitnessedFrameworkMade, WitnessedClass{Class: class, Beans: beans})
	}
	rep.UnreferencedLibraries = []UnreferencedLibrary{}
	for _, jar := range sortedKeys(keptInJar) {
		if !keptInJar[jar] {
			rep.UnreferencedLibraries = append(rep.UnreferencedLibraries, UnreferencedLibrary{Jar: jar, Classes: perJar[jar]})
		}
	}
	rep.Missing = sortedKeys(s.missing)
	sort.Strings(rep.Skipped)
	rep.ScheduledMethods = s.scheduledMethods()
	for _, boot := range facts.Boots {
		rep.Lifecycle = append(rep.Lifecycle, s.compareLifecycle(rep.Participants, boot))
		rep.Scheduled = append(rep.Scheduled, s.compareScheduled(rep, boot))
	}
	sort.SliceStable(rep.Scheduled, func(i, j int) bool { return rep.Scheduled[i].Config < rep.Scheduled[j].Config })
	sort.SliceStable(rep.Lifecycle, func(i, j int) bool { return rep.Lifecycle[i].Config < rep.Lifecycle[j].Config })
	s.summarise(rep)
	if len(rep.Skipped) == 0 {
		rep.bodies = BodyAttestation{app: app}
	}
	return rep
}

func (s *sweeper) sweepRef(c *classfile.Class, r *classfile.Ref, w Where, prims map[string]*packs.Primitive, knownBoot map[string]bool, rep *Report, members map[string]*SeamMember, noteType func(t, use string)) {
	switch {
	case r.Class != "":
		noteType(r.Class, "code")
	case r.Op == classfile.OpLdc:
		switch k := r.Const.(type) {
		case classfile.ClassConst:
			noteType(k.Name, "constant")
		case classfile.MethodHandle:
			// A method handle constant is a deferred call to its
			// target, like a method reference.
			if p := s.primitiveFor(k.Ref, prims); p != nil {
				rep.Primitives = append(rep.Primitives, Primitive{Where: w, Primitive: p.Owner + "." + p.Name + " (method handle constant)", Category: p.Category, Status: StatusOpen})
			}
			s.memberRef(k.Ref, w, members, noteType, nil)
		case classfile.MethodType:
			for _, t := range classfile.DescriptorClasses(k.Descriptor) {
				noteType(t, "signature")
			}
		case classfile.Dynamic:
			rep.Primitives = append(rep.Primitives, Primitive{Where: w, Primitive: "constant-dynamic " + k.Name, Category: "dynamic-constant", Status: StatusOpen})
			seen := map[int]bool{}
			for q := []classfile.Dynamic{k}; len(q) > 0; q = q[1:] {
				d := q[0]
				// The constant's own type is resolved when it links.
				for _, t := range classfile.DescriptorClasses(d.Descriptor) {
					noteType(t, "signature")
				}
				if d.Bootstrap >= len(c.Bootstrap) || seen[d.Bootstrap] {
					continue
				}
				seen[d.Bootstrap] = true
				bm := c.Bootstrap[d.Bootstrap]
				for _, a := range append([]any{bm.Handle}, bm.Args...) {
					switch x := a.(type) {
					case classfile.MethodHandle:
						if p := s.primitiveFor(x.Ref, prims); p != nil {
							rep.Primitives = append(rep.Primitives, Primitive{Where: w, Primitive: p.Owner + "." + p.Name + " (inside a dynamic constant)", Category: p.Category, Status: StatusOpen})
						}
						s.memberRef(x.Ref, w, members, noteType, nil)
					case classfile.Dynamic:
						q = append(q, x)
					case classfile.MethodType:
						for _, t := range classfile.DescriptorClasses(x.Descriptor) {
							noteType(t, "signature")
						}
					case classfile.ClassConst:
						noteType(x.Name, "constant")
					}
				}
			}
		}
	case r.Dynamic != nil:
		for _, t := range classfile.DescriptorClasses(r.Dynamic.Descriptor) {
			noteType(t, "signature")
		}
		if r.Dynamic.Bootstrap < len(c.Bootstrap) {
			bm := c.Bootstrap[r.Dynamic.Bootstrap]
			if !knownBoot[bm.Handle.Ref.Owner] {
				rep.Primitives = append(rep.Primitives, Primitive{Where: w, Primitive: "invokedynamic " + bm.Handle.Ref.Owner + "." + bm.Handle.Ref.Name, Category: "invokedynamic", Status: StatusOpen})
			}
			// A bootstrap argument may itself be a dynamic constant
			// with its own bootstrap and arguments, to any depth.
			args := append([]any{}, bm.Args...)
			seenBoot := map[int]bool{r.Dynamic.Bootstrap: true}
			for i := 0; i < len(args); i++ {
				if d, ok := args[i].(classfile.Dynamic); ok {
					rep.Primitives = append(rep.Primitives, Primitive{Where: w, Primitive: "constant-dynamic " + d.Name + " (bootstrap argument)", Category: "dynamic-constant", Status: StatusOpen})
					if d.Bootstrap < len(c.Bootstrap) && !seenBoot[d.Bootstrap] {
						seenBoot[d.Bootstrap] = true
						inner := c.Bootstrap[d.Bootstrap]
						args = append(args, inner.Handle)
						args = append(args, inner.Args...)
					}
				}
			}
			for _, a := range args {
				switch k := a.(type) {
				case classfile.MethodHandle:
					// The target of a lambda or method reference. A
					// reference to a primitive has no constant
					// argument: whatever is passed later decides.
					if p := s.primitiveFor(k.Ref, prims); p != nil {
						rep.Primitives = append(rep.Primitives, Primitive{Where: w, Primitive: p.Owner + "." + p.Name + " (method reference)", Category: p.Category, Status: StatusOpen})
					}
					s.memberRef(k.Ref, w, members, noteType, nil)
				case classfile.MethodType:
					for _, t := range classfile.DescriptorClasses(k.Descriptor) {
						noteType(t, "signature")
					}
				case classfile.ClassConst:
					noteType(k.Name, "constant")
				}
			}
		} else {
			rep.Primitives = append(rep.Primitives, Primitive{Where: w, Primitive: "invokedynamic (bootstrap missing)", Category: "invokedynamic", Status: StatusOpen})
		}
	case r.Member.Owner != "":
		if r.IsInvoke() {
			if p := s.primitiveFor(r.Member, prims); p != nil {
				rep.Primitives = append(rep.Primitives, discharge(p, r, w))
			}
		}
		s.memberRef(r.Member, w, members, noteType, r)
	}
}

// primitiveFor matches a call against the primitives: first the
// listed members, by the owner named at the call and by that owner's
// supertypes (a call to MyLoader.loadClass is a call to
// ClassLoader.loadClass); then the types and packages denied whole.
func (s *sweeper) primitiveFor(m classfile.MemberRef, prims map[string]*packs.Primitive) *packs.Primitive {
	if strings.HasPrefix(m.Owner, "[") {
		return nil
	}
	owners := []string{m.Owner}
	if !strings.HasPrefix(m.Owner, "java/") {
		owners = append(owners, s.supers(m.Owner)...)
	}
	// The JDK's own loaders are not on the class path to walk: each
	// stands for ClassLoader too.
	for _, o := range owners {
		switch o {
		case "java/net/URLClassLoader", "java/security/SecureClassLoader", "javax/management/loading/MLet", "javax/management/loading/PrivateMLet",
			"jdk/internal/loader/BuiltinClassLoader", "jdk/internal/loader/ClassLoaders$AppClassLoader", "jdk/internal/loader/ClassLoaders$PlatformClassLoader":
			owners = append(owners, "java/lang/ClassLoader")
		}
	}
	params := m.Descriptor
	if i := strings.IndexByte(params, ')'); i >= 0 {
		params = params[:i+1]
	}
	for _, o := range owners {
		if p := prims[o+"."+m.Name]; p != nil {
			if len(p.When) == 0 {
				return p
			}
			for _, w := range p.When {
				if w == params {
					return p
				}
			}
		}
	}
	for _, o := range owners {
		if s.benign[o+"."+m.Name] || s.benign[o+".*"] {
			return nil
		}
		// The call is named by its own owner and member. When what is
		// denied is a supertype, the member may be the subtype's own:
		// naming it as the supertype's would invent a member the JDK
		// does not have (the census review found 667 such names).
		named := func(category string) *packs.Primitive {
			if o == m.Owner {
				return &packs.Primitive{Owner: o, Name: m.Name, Category: category, Static: "never"}
			}
			return &packs.Primitive{Owner: m.Owner, Name: m.Name + " (on a subtype of " + o + ")", Category: category, Static: "never"}
		}
		for _, t := range s.cat.DynamicTypes {
			if o == t {
				return named("dynamic-type")
			}
		}
		for _, pkg := range s.cat.DynamicPackages {
			if strings.HasPrefix(o, pkg.Prefix) {
				return named(pkg.Category)
			}
		}
	}
	return nil
}

func discharge(p *packs.Primitive, r *classfile.Ref, w Where) Primitive {
	out := Primitive{Where: w, Primitive: p.Owner + "." + p.Name, Category: p.Category, Status: StatusOpen}
	str := func(v any) (string, bool) { s, ok := v.(string); return s, ok }
	cls := func(v any) (string, bool) {
		k, ok := v.(classfile.ClassConst)
		return k.Name, ok
	}
	arg0 := func() any {
		if len(r.Args) > 0 {
			return r.Args[0]
		}
		return nil
	}
	if len(p.Only) > 0 {
		params := r.Member.Descriptor[:strings.IndexByte(r.Member.Descriptor, ')')+1]
		listed := false
		for _, o := range p.Only {
			listed = listed || o == params
		}
		if !listed {
			return out
		}
	}
	// A caller-supplied class loader decides where a name resolves.
	if strings.Contains(r.Member.Descriptor[:strings.IndexByte(r.Member.Descriptor, ')')+1], "Ljava/lang/ClassLoader;") {
		return out
	}
	switch p.Static {
	case "arg0-class+arg1-string":
		v, ok1 := cls(arg0())
		var n string
		ok2 := false
		if len(r.Args) > 1 {
			n, ok2 = str(r.Args[1])
		}
		if ok1 && ok2 {
			out.Status, out.Value = StatusStatic, v+"#"+n
		}
	case "arg0-string":
		if v, ok := str(arg0()); ok {
			out.Status, out.Value = StatusStatic, v
		}
	case "arg0-class":
		if v, ok := cls(arg0()); ok {
			out.Status, out.Value = StatusStatic, v
		}
	case "recv-class":
		if v, ok := cls(r.Recv); ok {
			out.Status, out.Value = StatusStatic, v
		}
	case "recv-class+arg0-string":
		v, ok1 := cls(r.Recv)
		n, ok2 := str(arg0())
		if ok1 && ok2 {
			out.Status, out.Value = StatusStatic, v+"#"+n
		}
	}
	return out
}

func (s *sweeper) memberRef(m classfile.MemberRef, w Where, members map[string]*SeamMember, noteType func(t, use string), r *classfile.Ref) {
	owner := elementClass(m.Owner)
	noteType(m.Owner, "code")
	for _, t := range classfile.DescriptorClasses(m.Descriptor) {
		noteType(t, "signature")
	}
	if s.kept[owner] {
		// javac names the kept subclass as the owner of a member it
		// inherits. Find where the member really lives: in kept code
		// (nothing to report) or in the first framework or JDK
		// supertype, which is then the owner that matters.
		declared := false
		real, firstJDK, firstOther := "", "", ""
		declares := func(c *classfile.Class) bool {
			for _, list := range [][]*classfile.Member{c.Methods, c.Fields} {
				for _, mem := range list {
					if mem.Name == m.Name && mem.Descriptor == m.Descriptor {
						return true
					}
				}
			}
			return false
		}
		for _, n := range append([]string{owner}, s.supers(owner)...) {
			if s.kept[n] {
				if declares(s.app.Classes[n].Class) {
					declared = true
					break
				}
				continue
			}
			if e, onPath := s.app.Classes[n]; onPath && !s.isJDKClass(n) {
				// A framework or library type on the class path: it is
				// the owner only if it declares the member.
				if declares(e.Class) {
					real = n
					break
				}
				if firstOther == "" {
					firstOther = n
				}
				continue
			}
			// A JDK type, which is not on the class path to inspect.
			if firstJDK == "" && n != "java/lang/Object" {
				firstJDK = n
			}
		}
		if !declared && real == "" {
			// No type that can be inspected declares it: it comes from
			// the JDK part of the hierarchy, or from a type that is
			// missing.
			switch {
			case firstJDK != "":
				real = firstJDK
			case firstOther != "":
				real = firstOther
			default:
				real = "java/lang/Object"
			}
		}
		if declared || real == "" {
			return
		}
		owner = real
		m = classfile.MemberRef{Owner: real, Name: m.Name, Descriptor: m.Descriptor}
	}
	fw := s.frameworkOf(owner)
	if fw == "" {
		if !s.isJDKClass(owner) {
			return
		}
		// The JDK, default-denied.
		fw = "jdk"
		members = s.jdkMembers
	}
	key := m.String()
	sm := members[key]
	if sm == nil {
		sm = &SeamMember{Member: key, Framework: fw, Status: StatusOpen}
		if mt, ok := s.model.Types[owner]; ok {
			mm, listed := mt.Members[m.Name+m.Descriptor]
			if !listed {
				mm, listed = mt.Members[m.Name]
			}
			if listed || mt.AllMembers {
				sm.Status = StatusPack
				sm.Pack = s.model.Pack[owner]
			}
			_ = mm
		}
		members[key] = sm
	}
	sm.Sites = append(sm.Sites, w)
	// A modelled member with a dynamic argument is resolved only when
	// that argument is a constant at every site.
	if sm.Status == StatusPack {
		mt := s.model.Types[owner]
		mm, ok := mt.Members[m.Name+m.Descriptor]
		if !ok {
			mm = mt.Members[m.Name]
		}
		for _, i := range mm.Dynamic {
			// r is nil for a method reference: its arguments arrive
			// later and are never constants here.
			if r == nil || i >= len(r.Args) || r.Args[i] == nil {
				sm.Status = StatusOpen
				sm.OpenReason = fmt.Sprintf("argument %d can name code and is not a constant at %s line %d", i, w.Class, w.Line)
			}
		}
	}
}

func (s *sweeper) noteAnnotations(from string, as []*classfile.Annotation, noteType func(from, name, use string)) {
	for _, a := range as {
		noteType(from, a.TypeName(), "annotation")
		for _, el := range a.Elements {
			s.noteElement(from, el.Value, noteType)
		}
	}
}

func (s *sweeper) noteElement(from string, v classfile.ElementValue, noteType func(from, name, use string)) {
	switch v.Tag {
	case 'e':
		for _, t := range classfile.DescriptorClasses(v.EnumType) {
			noteType(from, t, "annotation")
		}
	case 'c':
		for _, t := range classfile.DescriptorClasses(v.Class) {
			noteType(from, t, "annotation")
		}
	case '@':
		s.noteAnnotations(from, []*classfile.Annotation{v.Annotation}, noteType)
	case '[':
		for _, x := range v.Array {
			s.noteElement(from, x, noteType)
		}
	}
}

// annotationMembers reports, for each annotation, the elements it
// assigns and the enum constants among its values as member
// references. An element is a method of the annotation type; its
// descriptor is read from that type when the archive holds it.
func (s *sweeper) annotationMembers(as []*classfile.Annotation, w Where, members map[string]*SeamMember, noteType func(t, use string)) {
	for _, a := range as {
		owner := a.TypeName()
		for _, el := range a.Elements {
			s.memberRef(classfile.MemberRef{Owner: owner, Name: el.Name, Descriptor: s.elementDescriptor(owner, el.Name)}, w, members, noteType, nil)
			s.elementMembers(el.Value, w, members, noteType)
		}
	}
}

func (s *sweeper) elementMembers(v classfile.ElementValue, w Where, members map[string]*SeamMember, noteType func(t, use string)) {
	switch v.Tag {
	case 'e':
		if owner := strings.TrimSuffix(strings.TrimPrefix(v.EnumType, "L"), ";"); owner != "" {
			s.memberRef(classfile.MemberRef{Owner: owner, Name: v.EnumName, Descriptor: v.EnumType}, w, members, noteType, nil)
		}
	case '@':
		s.annotationMembers([]*classfile.Annotation{v.Annotation}, w, members, noteType)
	case '[':
		for _, x := range v.Array {
			s.elementMembers(x, w, members, noteType)
		}
	}
}

// unknownElementDescriptor stands for the descriptor of an annotation
// element whose annotation type the archive does not hold.
const unknownElementDescriptor = "()Ljava/lang/Object;"

// elementDescriptor returns the descriptor of an annotation type's
// element, a method without parameters.
func (s *sweeper) elementDescriptor(owner, element string) string {
	for _, c := range s.bodies(owner) {
		for _, m := range c.Methods {
			if m.Name == element && strings.HasPrefix(m.Descriptor, "()") {
				return m.Descriptor
			}
		}
	}
	return unknownElementDescriptor
}

// metaAnnotations returns the types of the annotations on any body of
// a class and of the annotations on those annotation types, to any
// depth: @SpringBootApplication is a @Configuration because its own
// declaration carries one.
func (s *sweeper) metaAnnotations(name string) []string {
	seen := map[string]bool{}
	var out []string
	var visit func(as []*classfile.Annotation)
	visit = func(as []*classfile.Annotation) {
		for _, a := range as {
			// An annotation held as a value of another (the container
			// of a repeated annotation) is on the class as well.
			visit(nestedAnnotations(a))
			t := a.TypeName()
			if seen[t] || strings.HasPrefix(t, "java/lang/annotation/") {
				continue
			}
			seen[t] = true
			out = append(out, t)
			for _, c := range s.bodies(t) {
				visit(c.Annotations)
			}
		}
	}
	for _, c := range s.bodies(name) {
		visit(c.Annotations)
		// A class is also what its methods' annotations make it: a
		// component with @Bean methods is a configuration source.
		// A constructor's annotations say how the class is built,
		// which is ordinary instantiation.
		for _, m := range c.Methods {
			if m.Name != "<init>" {
				visit(m.Annotations)
			}
		}
	}
	return out
}

// nestedAnnotations returns the annotations that are values of an
// annotation's elements, directly or in arrays.
func nestedAnnotations(a *classfile.Annotation) []*classfile.Annotation {
	var out []*classfile.Annotation
	var value func(v classfile.ElementValue)
	value = func(v classfile.ElementValue) {
		switch v.Tag {
		case '@':
			out = append(out, v.Annotation)
		case '[':
			for _, x := range v.Array {
				value(x)
			}
		}
	}
	for _, el := range a.Elements {
		value(el.Value)
	}
	return out
}

// directAnnotations returns the types of the annotations written on
// any body of a class and on its methods other than constructors,
// with those held in repeatable containers.
func (s *sweeper) directAnnotations(name string) []string {
	seen := map[string]bool{}
	var note func(as []*classfile.Annotation)
	note = func(as []*classfile.Annotation) {
		for _, a := range as {
			seen[a.TypeName()] = true
			note(nestedAnnotations(a))
		}
	}
	for _, c := range s.bodies(name) {
		note(c.Annotations)
		for _, m := range c.Methods {
			if m.Name != "<init>" {
				note(m.Annotations)
			}
		}
	}
	return sortedKeys(seen)
}

// ordinary reports whether the catalogue says an annotation gives a
// class no start-up or extension role of its own.
func (s *sweeper) ordinary(ann string) bool {
	for _, o := range s.cat.OrdinaryAnnotations {
		if o == ann || strings.HasSuffix(o, "/") && strings.HasPrefix(ann, o) {
			return true
		}
	}
	return false
}

// beanAnnotation is the annotation of a factory method.
const beanAnnotation = "org/springframework/context/annotation/Bean"

// inferredDestroyMethods are the methods Spring calls when a context
// closes on a factory method's product that declares no destroy
// method of its own.
var inferredDestroyMethods = []factoryCallback{{"destroy", "close"}, {"destroy", "shutdown"}}

type factoryCallback struct {
	phase, method string
}

// findLifecycle records, for every factory method in kept code, the
// classes it may produce (its return type and every class it
// instantiates) that have a method the container will call: the init
// or destroy method the annotation names, or one Spring infers. The
// factory declares the callback; the product is the class called.
func (s *sweeper) findLifecycle() {
	s.lifecycle = map[string][]factoryCallback{}
	hasMethod := func(class, method string) bool {
		for _, owner := range append([]string{class}, s.supers(class)...) {
			for _, c := range s.bodies(owner) {
				for _, m := range c.Methods {
					if m.Name == method && strings.HasPrefix(m.Descriptor, "()") {
						return true
					}
				}
			}
		}
		return false
	}
	subtypes := map[string][]string{}
	for _, name := range s.keptNames() {
		for _, sup := range s.supers(name) {
			if s.kept[sup] {
				subtypes[sup] = append(subtypes[sup], name)
			}
		}
	}
	for _, name := range s.keptNames() {
		for _, c := range s.bodies(name) {
			for _, m := range c.Methods {
				var bean *classfile.Annotation
				for _, a := range m.Annotations {
					if a.TypeName() == beanAnnotation {
						bean = a
					}
				}
				if bean == nil {
					continue
				}
				// Annotation element order has no meaning. Disabling
				// destruction must leave explicit initialization alone.
				var initMethod string
				methods := slices.Clone(inferredDestroyMethods)
				for _, el := range bean.Elements {
					str, ok := el.Value.Const.(string)
					if !ok {
						continue
					}
					switch el.Name {
					case "initMethod":
						initMethod = str
					case "destroyMethod":
						if str == "(inferred)" {
							continue
						}
						methods = nil
						if str != "" {
							methods = append(methods, factoryCallback{"destroy", str})
						}
					}
				}
				if initMethod != "" {
					methods = append(methods, factoryCallback{"init", initMethod})
				}
				// What the method may produce: its declared type, every
				// kept class that is one (the object may be built
				// elsewhere and only returned here), and every class
				// the body instantiates.
				_, ret := classfile.SplitDescriptor(m.Descriptor)
				products := classfile.DescriptorClasses(ret)
				for _, declared := range classfile.DescriptorClasses(ret) {
					if s.kept[declared] {
						products = append(products, subtypes[declared]...)
					}
				}
				if m.Code != nil {
					for i := range m.Code.Refs {
						if r := &m.Code.Refs[i]; r.Op == classfile.OpNew && r.Class != "" {
							products = append(products, r.Class)
						}
					}
				}
				for _, product := range products {
					if !s.kept[product] {
						continue
					}
					for _, callback := range methods {
						if hasMethod(product, callback.method) && !slices.Contains(s.lifecycle[product], callback) {
							s.lifecycle[product] = append(s.lifecycle[product], callback)
						}
					}
				}
			}
		}
	}
}

// participant reports a kept class with a framework supertype.
func (s *sweeper) participant(name string, extKind map[string]string) *Participant {
	rank := map[string]int{"definition-phase": 0, "container-access": 1, "runtime-extension": 2, "data-repository": 3, "lifecycle": 4, "annotated-callback": 5, "exception": 6, "unclassified": 7}
	kinds := map[string]bool{}
	via := map[string]bool{}
	any := false
	for _, sup := range s.supers(name) {
		if s.frameworkOf(sup) == "" {
			continue
		}
		any = true
		if k, ok := extKind[sup]; ok {
			via[sup] = true
			kinds[k] = true
		}
	}
	// By annotation: a configuration class, an advice, an aspect take
	// part without implementing anything. The annotations of the
	// class's supertypes in the archive count: Spring was measured
	// treating a class as a configuration source for a factory method
	// or an import its superclass or an interface declares.
	for _, owner := range append([]string{name}, s.supers(name)...) {
		for _, ann := range s.metaAnnotations(owner) {
			if k, ok := s.annKind[ann]; ok {
				any = true
				via[ann] = true
				kinds[k] = true
			}
		}
	}
	// A framework annotation written on the class or one of its
	// methods that the catalogue neither classifies (directly or
	// through an annotation it carries) nor lists as ordinary: what it
	// makes of the class is not known, so the class is listed.
	classified := func(ann string) bool {
		if _, ok := s.annKind[ann]; ok {
			return true
		}
		for _, meta := range s.metaAnnotations(ann) {
			if _, ok := s.annKind[meta]; ok {
				return true
			}
		}
		return false
	}
	for _, ann := range s.directAnnotations(name) {
		if s.frameworkOf(ann) != "" && !classified(ann) && !s.ordinary(ann) {
			any = true
			via[ann] = true
			kinds["unclassified"] = true
		}
	}
	// A product of a factory method with a method the container calls.
	if len(s.lifecycle[name]) > 0 {
		any = true
		via[beanAnnotation] = true
		kinds["lifecycle"] = true
	}
	if !any {
		return nil
	}
	// A framework supertype with no catalogued kind, of its own or
	// through what it extends: the class extends the framework in a
	// way the catalogue does not classify. That is said whatever other
	// kinds the class has, and the supertype is named.
	catalogued := func(d string) bool {
		if _, ok := extKind[d]; ok {
			return true
		}
		for _, sup := range s.supers(d) {
			if _, ok := extKind[sup]; ok {
				return true
			}
		}
		return false
	}
	for _, owner := range append([]string{name}, s.supers(name)...) {
		if owner != name && s.frameworkOf(owner) != "" {
			continue
		}
		for _, c := range s.bodies(owner) {
			for _, d := range append([]string{c.Super}, c.Interfaces...) {
				if d != "" && s.frameworkOf(d) != "" && !catalogued(d) {
					kinds["unclassified"] = true
					via[d] = true
					// Its framework ancestors are named with it.
					for _, sup := range s.supers(d) {
						if s.frameworkOf(sup) != "" {
							via[sup] = true
						}
					}
				}
			}
		}
	}
	if len(kinds) == 0 {
		kinds["unclassified"] = true
		for _, sup := range s.supers(name) {
			if s.frameworkOf(sup) != "" {
				via[sup] = true
			}
		}
	}
	all := sortedKeys(kinds)
	sort.SliceStable(all, func(i, j int) bool { return rank[all[i]] < rank[all[j]] })
	kind := all[0]
	names := map[string]bool{}
	for _, c := range s.bodies(name) {
		for _, str := range c.ConstantStrings() {
			if _, found := s.app.Classes[strings.ReplaceAll(str, ".", "/")]; found && strings.Contains(str, ".") {
				names[str] = true
			}
		}
	}
	p := &Participant{Class: name, Kind: kind, Via: sortedKeys(via), Names: sortedKeys(names)}
	if len(all) > 1 {
		p.Kinds = all
	}
	return p
}

// registered reports kept classes named by the registration files the
// framework reads at the definition phase.
func (s *sweeper) registered(rep *Report) {
	var files []string
	for path := range s.app.Resources {
		if path == "META-INF/spring.factories" || (strings.HasPrefix(path, "META-INF/spring/") && strings.HasSuffix(path, ".imports")) || strings.HasPrefix(path, "META-INF/services/") {
			files = append(files, path)
		}
	}
	sort.Strings(files)
	for name, via := range s.libRegistrations() {
		rep.Participants = append(rep.Participants, Participant{Class: name, Kind: "registered", Via: via})
	}
	for _, path := range files {
		for _, n := range registrationNames(s.app.Resources[path]) {
			rep.Participants = append(rep.Participants, Participant{Class: n, Kind: "registered", Via: []string{path}})
		}
	}
}

// manifestPath is where an archive keeps its manifest.
const manifestPath = "META-INF/MANIFEST.MF"

// propertiesLaunchers are Spring Boot's launchers that take the class
// path from loader.path and loader.home at launch.
var propertiesLaunchers = map[string]bool{
	"org.springframework.boot.loader.launch.PropertiesLauncher": true,
	"org.springframework.boot.loader.PropertiesLauncher":        true,
}

// agentAttributes are the manifest attributes that name a class the
// JVM runs as an agent.
var agentAttributes = []string{"Launcher-Agent-Class", "Premain-Class", "Agent-Class"}

// manifest reports what the archive's own manifest says about code
// from outside it or run by name: a Class-Path the JVM adds to the
// application class loader, an agent class, and a launcher whose
// class path is decided at launch. The manifests of dependency jars
// are not read.
func (s *sweeper) manifest(rep *Report) {
	data, ok := s.app.Resources[manifestPath]
	if !ok {
		return
	}
	attrs := appjar.MainAttributes(data)
	at := Where{Class: manifestPath}
	if cp := appjar.ManifestAttribute(attrs, "Class-Path"); cp != "" {
		rep.Primitives = append(rep.Primitives, Primitive{Where: at, Primitive: "manifest Class-Path: " + cp, Category: "class-path", Status: StatusOpen})
	}
	for _, name := range agentAttributes {
		if class := appjar.ManifestAttribute(attrs, name); class != "" {
			rep.Primitives = append(rep.Primitives, Primitive{Where: at, Primitive: "manifest " + name + ": " + class, Category: "agent", Status: StatusOpen})
		}
	}
	if main := appjar.ManifestAttribute(attrs, "Main-Class"); propertiesLaunchers[main] {
		rep.Primitives = append(rep.Primitives, Primitive{Where: at, Primitive: "launcher " + main + ": the class path is set at launch", Category: "class-path", Status: StatusOpen})
	}
}

// manifestClasses are the classes the archive's manifest names to be
// run: the main class, Boot's start class and agents.
func (s *sweeper) manifestClasses() []string {
	data, ok := s.app.Resources[manifestPath]
	if !ok {
		return nil
	}
	attrs := appjar.MainAttributes(data)
	var out []string
	for _, name := range append([]string{"Main-Class", "Start-Class"}, agentAttributes...) {
		if class := appjar.ManifestAttribute(attrs, name); class != "" {
			out = append(out, strings.ReplaceAll(class, ".", "/"))
		}
	}
	return out
}

// registrationNames parses a spring.factories, *.imports or
// META-INF/services file into the class names it lists.
func registrationNames(data []byte) []string {
	var out []string
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\\\n", "")
	for _, line := range strings.Split(text, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		if i := strings.IndexByte(line, '='); i >= 0 {
			line = line[i+1:]
		}
		for _, n := range strings.Split(line, ",") {
			if n = strings.TrimSpace(n); n != "" {
				out = append(out, strings.ReplaceAll(n, ".", "/"))
			}
		}
	}
	return out
}

// classNamesIn returns the classes on the class path that a text
// names: every run of name characters that is the name of a class the
// archive holds, written with dots or with slashes, bare, as a
// descriptor (Lpkg/Name;) or as a resource path (pkg/Name.class).
// Comments, continuations and line endings need no handling: a name
// is a name wherever it stands.
func (s *sweeper) classNamesIn(data []byte) []string {
	var out []string
	seen := map[string]bool{}
	isName := func(b byte) bool {
		return b == '.' || b == '/' || b == '_' || b == '$' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	try := func(tok string) {
		name := strings.ReplaceAll(tok, ".", "/")
		if _, ok := s.app.Classes[name]; ok && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for i := 0; i < len(data); {
		if !isName(data[i]) {
			i++
			continue
		}
		j := i
		for j < len(data) && isName(data[j]) {
			j++
		}
		tok := strings.Trim(string(data[i:j]), "./")
		i = j
		if !strings.ContainsAny(tok, "./") {
			continue
		}
		try(tok)
		try(strings.TrimSuffix(tok, ".class"))
		if rest, ok := strings.CutPrefix(tok, "L"); ok {
			try(rest)
		}
	}
	return out
}

// moduleDescriptor names the application's module-info in a report.
const moduleDescriptor = "module-info"

// scans reports whether a class carries a scanning annotation, on
// itself or through another annotation.
func (s *sweeper) scans(name string) bool {
	for _, ann := range s.metaAnnotations(name) {
		if slices.Contains(s.cat.ScanAnnotations, ann) {
			return true
		}
	}
	return false
}

// maxExpansions bounds the texts one annotation string expands to
// when its placeholders have many values in the archive. At either
// limit the scan stays open and retains every candidate library class.
const maxExpansions = 1 << 14

// maxPlaceholderDepth bounds placeholders inside the values of
// placeholders.
const maxPlaceholderDepth = 8

// scannedClasses resolves a list of packages as the framework reads it:
// placeholders are replaced by what the archive says they stand for,
// and the result is split at commas, semicolons and white space.
func (s *sweeper) scannedClasses(text string) []string {
	expansions := s.expand(text, 0)
	if expansions == nil {
		// A value omitted from a truncated product can select any
		// package, including one after a comma in a nested value.
		return s.libClasses
	}
	var out []string
	for _, expanded := range expansions {
		for _, tok := range strings.FieldsFunc(expanded, func(r rune) bool { return strings.ContainsRune(",; \t\r\n", r) }) {
			if tok = strings.Trim(tok, "./"); tok != "" {
				out = append(out, s.underPackage(tok)...)
			}
		}
	}
	return out
}

// expand replaces each ${key} and ${key:default} of a text by what
// the archive itself says it stands for: the default, and each value
// a resource of the application gives the key as "key=value" or
// "key: value". Placeholders nest: a default, a key and a packaged
// value may hold further placeholders. A placeholder the archive
// gives no value for is replaced by nothing; the scan that uses it is
// reported as an open primitive, since its value comes when the
// service is started. A nil result means the search exceeded its
// budget, including inside a key, default or value. Never use a prefix
// of the product as though it were the complete result.
func (s *sweeper) expand(text string, depth int) []string {
	i := strings.Index(text, "${")
	if i < 0 {
		return []string{text}
	}
	if depth > maxPlaceholderDepth {
		return nil
	}
	// The closing brace that balances this opening one.
	j, open := -1, 0
	for k := i + 2; k < len(text); k++ {
		switch {
		case strings.HasPrefix(text[k:], "${"):
			open++
			k++
		case text[k] == '}' && open > 0:
			open--
		case text[k] == '}':
			j = k
		}
		if j >= 0 {
			break
		}
	}
	if j < 0 {
		return []string{text}
	}
	// key[:default], the colon being the first outside any nested
	// placeholder.
	inner := text[i+2 : j]
	key, def, hasDefault := inner, "", false
	open = 0
	for k := 0; k < len(inner); k++ {
		switch {
		case strings.HasPrefix(inner[k:], "${"):
			open++
			k++
		case inner[k] == '}' && open > 0:
			open--
		case inner[k] == ':' && open == 0:
			key, def, hasDefault = inner[:k], inner[k+1:], true
		}
		if hasDefault {
			break
		}
	}
	keys := s.expand(key, depth+1)
	if keys == nil {
		return nil
	}
	var values []string
	for _, k := range keys {
		for _, packaged := range s.packagedValues(k) {
			choices := s.expand(packaged, depth+1)
			if choices == nil || len(choices) > maxExpansions-len(values) {
				return nil
			}
			values = append(values, choices...)
		}
	}
	if hasDefault {
		choices := s.expand(def, depth+1)
		if choices == nil || len(choices) > maxExpansions-len(values) {
			return nil
		}
		values = append(values, choices...)
	}
	if len(values) == 0 {
		values = []string{""}
	}
	suffixes := s.expand(text[j+1:], depth)
	if suffixes == nil || len(suffixes) > maxExpansions/len(values) {
		return nil
	}
	out := make([]string, 0, len(values)*len(suffixes))
	for _, rest := range suffixes {
		for _, v := range values {
			out = append(out, text[:i]+v+rest)
		}
	}
	return out
}

// packagedValues returns the values the application's resources give
// a configuration key, as "key=value" or "key: value" on one line.
func (s *sweeper) packagedValues(key string) []string {
	if key == "" {
		return nil
	}
	var out []string
	for _, path := range sortedKeys(s.resourcePaths()) {
		data := s.app.Resources[path]
		for from := 0; ; {
			k := bytes.Index(data[from:], []byte(key))
			if k < 0 {
				break
			}
			from += k + len(key)
			line := data[from:]
			if n := bytes.IndexAny(line, "\r\n"); n >= 0 {
				line = line[:n]
			}
			value := strings.TrimLeft(string(line), " \t")
			if value == "" || (value[0] != '=' && value[0] != ':') {
				continue
			}
			out = append(out, unescapeProperty(strings.Trim(value[1:], " \t\"'")))
		}
	}
	return out
}

// unescapeProperty decodes the \uXXXX escapes of a Java properties
// file, which the framework reads before it uses the value.
func unescapeProperty(v string) string {
	if !strings.Contains(v, `\u`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if strings.HasPrefix(v[i:], `\u`) && i+6 <= len(v) {
			if n, err := strconv.ParseUint(v[i+2:i+6], 16, 16); err == nil {
				b.WriteRune(rune(n))
				i += 5
				continue
			}
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

// resourcePaths returns the application's resource paths as a set.
func (s *sweeper) resourcePaths() map[string]bool {
	out := make(map[string]bool, len(s.app.Resources))
	for path := range s.app.Resources {
		out[path] = true
	}
	return out
}

// annotationStrings returns every string value of every annotation in
// a class: on the class, its fields, methods and parameters, in
// defaults and in type annotations, nested to any depth.
func annotationStrings(c *classfile.Class) []string {
	var out []string
	var value func(v classfile.ElementValue)
	var list func(as []*classfile.Annotation)
	value = func(v classfile.ElementValue) {
		switch v.Tag {
		case 's':
			if str, ok := v.Const.(string); ok {
				out = append(out, str)
			}
		case '@':
			list([]*classfile.Annotation{v.Annotation})
		case '[':
			for _, x := range v.Array {
				value(x)
			}
		}
	}
	list = func(as []*classfile.Annotation) {
		for _, a := range as {
			for _, el := range a.Elements {
				value(el.Value)
			}
		}
	}
	list(c.Annotations)
	list(c.TypeAnnotations)
	for _, members := range [][]*classfile.Member{c.Fields, c.Methods} {
		for _, m := range members {
			list(m.Annotations)
			list(m.TypeAnnotations)
			for _, pa := range m.ParamAnnotations {
				list(pa)
			}
			if m.AnnotationDefault != nil {
				value(*m.AnnotationDefault)
			}
		}
	}
	return out
}

// underPackage returns the dependency classes outside every framework
// and the JDK in a package or below it, when the text is a package
// name written with dots or slashes; nil otherwise.
func (s *sweeper) underPackage(text string) []string {
	if text == "" || strings.ContainsFunc(text, func(r rune) bool {
		// A Java package name may use any letter or digit of Unicode.
		return !(r == '.' || r == '/' || r == '_' || r == '$' || r == '?' || r == '*' || unicode.IsLetter(r) || unicode.IsDigit(r))
	}) {
		return nil
	}
	pkg := strings.Trim(strings.ReplaceAll(text, ".", "/"), "/")
	// A trailing wildcard only says "and below", which is the rule.
	for _, tail := range []string{"/**", "/*"} {
		for strings.HasSuffix(pkg, tail) {
			pkg = strings.TrimSuffix(pkg, tail)
		}
	}
	if pkg == "" || pkg == "*" || pkg == "**" {
		return nil
	}
	var out []string
	if !strings.ContainsAny(pkg, "?*") {
		prefix := pkg + "/"
		for i := sort.SearchStrings(s.libClasses, prefix); i < len(s.libClasses) && strings.HasPrefix(s.libClasses[i], prefix); i++ {
			out = append(out, s.libClasses[i])
		}
		return out
	}
	// The framework resolves the package as a resource pattern: "?" is
	// one character, "*" any run within a segment, "**" any segments.
	var re strings.Builder
	re.WriteString("^")
	for i := 0; i < len(pkg); i++ {
		switch {
		case strings.HasPrefix(pkg[i:], "/**/"):
			// Any number of segments between, none included.
			re.WriteString("/(?:.*/)?")
			i += 3
		case strings.HasPrefix(pkg[i:], "**"):
			re.WriteString(".*")
			i++
		case pkg[i] == '*':
			re.WriteString("[^/]*")
		case pkg[i] == '?':
			re.WriteString("[^/]")
		default:
			re.WriteString(regexp.QuoteMeta(pkg[i : i+1]))
		}
	}
	re.WriteString("/.+$")
	pattern, err := regexp.Compile(re.String())
	if err != nil {
		return nil
	}
	for _, class := range s.libClasses {
		if pattern.MatchString(class) {
			out = append(out, class)
		}
	}
	return out
}

// resourceNamed returns the dependency classes outside every
// framework and the JDK that the application's own resources name.
func (s *sweeper) resourceNamed() []string {
	found := map[string]bool{}
	note := func(data []byte) {
		for _, name := range s.classNamesIn(data) {
			if e := s.app.Classes[name]; e.Origin != appjar.OriginApp && s.cat.FrameworkOf(name) == "" && !jdkPackage(name) {
				found[name] = true
			}
		}
	}
	for _, data := range s.app.Resources {
		// Every resource, whatever its size. A text in UTF-16 has a
		// zero byte beside each ASCII character: it is read again
		// with the zero bytes removed.
		note(data)
		if bytes.IndexByte(data, 0) >= 0 {
			note(bytes.ReplaceAll(data, []byte{0}, nil))
		}
	}
	return sortedKeys(found)
}

// libRegistrations returns the classes outside every framework that
// dependency jars register, with the files that name them.
func (s *sweeper) libRegistrations() map[string][]string {
	out := map[string][]string{}
	for path, files := range s.app.LibMeta {
		// Spring's own registration files only. A service-loader file in
		// a dependency registers a provider that runs only if its
		// service is looked up, and that lookup is itself a swept
		// primitive.
		if path != "META-INF/spring.factories" && path != "META-INF/spring.components" && !strings.HasSuffix(path, ".imports") {
			continue
		}
		for _, f := range files {
			// Every class the file names, on either side of an "=":
			// spring.components lists the class as the key.
			for _, name := range s.classNamesIn(f.Data) {
				e, ok := s.app.Classes[name]
				if !ok || e.Origin == appjar.OriginApp || s.cat.FrameworkOf(name) != "" {
					continue
				}
				out[name] = append(out[name], f.Jar+"!"+path)
			}
		}
	}
	for _, v := range out {
		sort.Strings(v)
	}
	return out
}

func (s *sweeper) libRegistered() []string {
	var out []string
	for name := range s.libRegistrations() {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// closeKept computes kept code: the application's classes and every
// dependency class outside the replaced frameworks that they reach.
func (s *sweeper) closeKept() {
	var work []string
	for name, e := range s.app.Classes {
		if e.Origin == appjar.OriginApp {
			s.kept[name] = true
			work = append(work, name)
		}
	}
	// Classes outside every framework that a dependency jar registers
	// with Spring or the service loader run without being referred to.
	for _, name := range s.libRegistered() {
		if !s.kept[name] {
			s.kept[name] = true
			work = append(work, name)
		}
	}
	// Dependency classes the application's own resources name: its
	// registration files (spring.factories, *.imports, service-loader
	// files, the component index) and any other text it ships (a
	// logging configuration, an XML bean file, properties). The
	// framework or the application reads the file and loads the class
	// by that name.
	for _, name := range s.resourceNamed() {
		if !s.kept[name] {
			s.kept[name] = true
			work = append(work, name)
		}
	}
	// Classes the manifest names to be run, when a dependency supplies
	// them. Framework classes (Boot's launcher) are the seam, not kept.
	for _, name := range s.manifestClasses() {
		if e, ok := s.app.Classes[name]; ok && !s.kept[name] && e.Origin != appjar.OriginApp && s.cat.FrameworkOf(name) == "" && !jdkPackage(name) {
			s.kept[name] = true
			work = append(work, name)
		}
	}
	sort.Strings(work)
	for ; len(work) > 0; work = s.keepWitnessed() {
		for len(work) > 0 {
			name := work[len(work)-1]
			work = work[:len(work)-1]
			// Every body a JVM may load for this class counts.
			bodies := []*classfile.Class{s.app.Classes[name].Class}
			for _, v := range s.app.Variants[name] {
				bodies = append(bodies, v.Class)
			}
			var refs []string
			for _, body := range bodies {
				refs = append(refs, classRefs(body)...)
			}
			named := len(refs)
			// A string constant that is the name of a dependency class
			// outside every framework may be how that class is brought in
			// (an import selector returns names; a bootstrap method is
			// handed a name and loads it). It is kept, whether an
			// instruction loads the string or a bootstrap receives it.
			for _, body := range bodies {
				for _, str := range body.ConstantStrings() {
					refs = append(refs, s.classNamesIn([]byte(str))...)
				}
				// A string value of an annotation is not a string constant
				// of the pool. It may name a class (@ConditionalOnClass)
				// or a package the framework scans for components.
				// On a class that carries a scanning annotation the string
				// is read as the framework reads a list of packages:
				// placeholders replaced, several packages in one string.
				// Elsewhere only a string that is a package name as a whole
				// counts, or any word of a query or a message would.
				scanning := s.scans(name)
				for _, str := range annotationStrings(body) {
					refs = append(refs, s.classNamesIn([]byte(str))...)
					if !scanning {
						refs = append(refs, s.underPackage(str)...)
						continue
					}
					refs = append(refs, s.scannedClasses(str)...)
				}
			}
			// A class that carries a scanning annotation, directly or
			// through another annotation, has its own package scanned:
			// the modules of a multi-module application are found so.
			if s.scans(name) {
				if i := strings.LastIndexByte(name, '/'); i > 0 {
					refs = append(refs, s.underPackage(name[:i])...)
				}
				// The packages may also be given as marker classes
				// (basePackageClasses) or through a placeholder.
				for _, body := range bodies {
					for _, class := range annotationClasses(body.Annotations) {
						if i := strings.LastIndexByte(class, '/'); i > 0 {
							refs = append(refs, s.underPackage(class[:i])...)
						}
					}
				}
			}
			for i, ref := range refs {
				if i >= named {
					// By name only: never report it as missing.
					if _, ok := s.app.Classes[ref]; !ok {
						continue
					}
				}
				ref = elementClass(ref)
				if ref == "" || s.kept[ref] {
					continue
				}
				e, ok := s.app.Classes[ref]
				if !ok {
					if !isJDK(ref) {
						s.missing[ref] = true
					}
					continue
				}
				if e.Origin == appjar.OriginApp || s.cat.FrameworkOf(ref) != "" || jdkPackage(ref) {
					continue
				}
				s.kept[ref] = true
				work = append(work, ref)
			}
		}
	}
}

// keepWitnessed keeps the dependency classes that Spring was seen to
// register and that nothing has reached, and returns them for the
// closure to continue from. A supplied class can be application-owned
// even when a framework factory instantiates it.
func (s *sweeper) keepWitnessed() []string {
	var added []string
	for _, w := range s.witnessed {
		for _, class := range []string{w.Type, w.DefinitionClass} {
			e, ok := s.app.Classes[class]
			if !ok || s.kept[class] && s.witnessedOnly[class] == nil || e.Origin == appjar.OriginApp || s.cat.FrameworkOf(class) != "" || jdkPackage(class) {
				continue
			}
			bean := w.Config + ":" + w.Bean
			supplied := class == w.Type && w.ProductClassArgument
			if w.FactoryType != "" && !s.kept[w.FactoryType] && !supplied {
				// Made by a factory that is not kept code. When the
				// framework chose the class it is the framework's
				// implementation (J31); when application code chose it
				// and handed it to a framework factory it is the
				// application's. Without an explicit matching class
				// argument the origin remains unknown. List it separately.
				if !slices.Contains(s.frameworkMade[class], bean) {
					s.frameworkMade[class] = append(s.frameworkMade[class], bean)
				}
				continue
			}
			if !s.kept[class] {
				s.kept[class] = true
				added = append(added, class)
			}
			if !slices.Contains(s.witnessedOnly[class], bean) {
				s.witnessedOnly[class] = append(s.witnessedOnly[class], bean)
			}
		}
	}
	sort.Strings(added)
	return added
}

func (s *sweeper) keptNames() []string {
	out := make([]string, 0, len(s.kept))
	for n := range s.kept {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// frameworkOf returns the framework of a class that kept code refers
// to: "" for kept code and for the JDK.
func (s *sweeper) frameworkOf(name string) string {
	if s.kept[name] || jdkPackage(name) {
		return ""
	}
	if _, ok := s.app.Classes[name]; !ok {
		if isJDK(name) {
			return ""
		}
		// Not on the class path (an optional dependency, a provided
		// annotation). Classify by name so it is still reported.
		if fw := s.cat.FrameworkOf(name); fw != "" {
			return fw
		}
		return ""
	}
	return s.cat.FrameworkOf(name)
}

// isJDKClass reports whether a name is a JDK class as the JVM resolves
// it. A class in a package the JDK's own modules define is the JDK's
// even when a dependency jar ships a class of that name: a platform
// module's package cannot be loaded from the class path.
func (s *sweeper) isJDKClass(name string) bool {
	if jdkPackage(name) {
		return true
	}
	if _, onPath := s.app.Classes[name]; onPath {
		return false
	}
	return isJDK(name)
}

// jdkPackages is the JDK runtime image's own package set.
var jdkPackages = func() map[string]bool {
	set, err := packs.JDKPackages()
	if err != nil {
		panic(err)
	}
	return set
}()

// jdkPackage reports whether a class is in a package of a JDK module,
// exported or concealed. The answer comes from the runtime image's
// package list, not from name prefixes.
func jdkPackage(name string) bool {
	i := strings.LastIndexByte(name, '/')
	return i > 0 && jdkPackages[name[:i]]
}

// supers returns every supertype of a class, transitively, in a
// deterministic order. Types not on the class path end the walk.
// bodies returns every body the archive holds for a class: the one in
// app.Classes and its variants.
func (s *sweeper) bodies(name string) []*classfile.Class {
	e, ok := s.app.Classes[name]
	if !ok {
		return nil
	}
	out := []*classfile.Class{e.Class}
	for _, v := range s.app.Variants[name] {
		out = append(out, v.Class)
	}
	return out
}

// supers returns every supertype any body of the class, or of a
// supertype, declares: a versioned body may extend or implement what
// the unversioned one does not.
func (s *sweeper) supers(name string) []string {
	seen := map[string]bool{}
	var out []string
	var visit func(n string)
	visit = func(n string) {
		for _, c := range s.bodies(n) {
			for _, d := range append([]string{c.Super}, c.Interfaces...) {
				if d == "" || seen[d] {
					continue
				}
				seen[d] = true
				out = append(out, d)
				visit(d)
			}
		}
	}
	visit(name)
	return out
}

func (s *sweeper) hasSuper(name, super string) bool {
	for _, sup := range s.supers(name) {
		if sup == super {
			return true
		}
	}
	return false
}

func (s *sweeper) summarise(rep *Report) {
	sum := Summary{
		AppClasses:      len(s.app.AppClasses()),
		DependencyJars:  len(s.app.Jars),
		Primitives:      map[string]int{},
		SeamTypes:       map[string]int{},
		SeamMembers:     map[string]int{},
		SeamByFramework: map[string]int{},
		Participants:    map[string]int{},
	}
	sum.KeptLibraryClasses = len(rep.KeptLibrary)
	for _, boot := range rep.Scheduled {
		sum.Scheduled = append(sum.Scheduled, boot.summary())
	}
	for _, boot := range rep.Lifecycle {
		sum.Lifecycle = append(sum.Lifecycle, boot.summary())
	}
	for _, p := range rep.Primitives {
		sum.Primitives[p.Status]++
		if p.Status == StatusOpen {
			sum.OpenSites++
		}
	}
	for _, t := range rep.SeamTypes {
		sum.SeamTypes[t.Status]++
		sum.SeamByFramework[t.Framework]++
	}
	for _, m := range rep.SeamMembers {
		sum.SeamMembers[m.Status]++
		if m.Status == StatusOpen {
			sum.OpenSites += len(m.Sites)
		}
	}
	for _, p := range rep.Participants {
		sum.Participants[p.Kind]++
	}
	sum.JDKMembers = map[string]int{}
	for _, m := range rep.JDKMembers {
		sum.JDKMembers[m.Status]++
	}
	rep.Summary = sum
}

// classRefs lists every class a class file refers to.
func classRefs(c *classfile.Class) []string {
	out := append([]string{c.Super}, c.Interfaces...)
	out = append(out, c.ConstantClasses()...)
	for _, d := range c.ConstantDescriptors() {
		out = append(out, classfile.DescriptorClasses(d)...)
	}
	out = append(out, classfile.DescriptorClasses(c.Signature)...)
	out = append(out, annotationClasses(c.Annotations)...)
	for _, list := range [][]*classfile.Member{c.Fields, c.Methods} {
		for _, m := range list {
			out = append(out, annotationClasses(m.Annotations)...)
			for _, pa := range m.ParamAnnotations {
				out = append(out, annotationClasses(pa)...)
			}
			out = append(out, classfile.DescriptorClasses(m.Descriptor)...)
			out = append(out, classfile.DescriptorClasses(m.Signature)...)
			out = append(out, m.Exceptions...)
			// An annotation attribute's default may be a class literal:
			// code that reads the attribute gets that class.
			if m.AnnotationDefault != nil {
				out = append(out, elementValueClasses(*m.AnnotationDefault)...)
			}
			if m.Code != nil {
				for i := range m.Code.Refs {
					r := &m.Code.Refs[i]
					out = append(out, classfile.DescriptorClasses(r.Member.Descriptor)...)
					if r.Dynamic != nil {
						out = append(out, classfile.DescriptorClasses(r.Dynamic.Descriptor)...)
					}
				}
			}
		}
	}
	return out
}

// annotationClasses lists the classes annotations name: their types
// and every class literal and enum type among their values. A class
// reached only as @Conditional(X.class) is reached all the same.
func annotationClasses(as []*classfile.Annotation) []string {
	var out []string
	for _, a := range as {
		out = append(out, a.TypeName())
		for _, el := range a.Elements {
			out = append(out, elementValueClasses(el.Value)...)
		}
	}
	return out
}

// elementValueClasses lists the classes one annotation value names.
func elementValueClasses(v classfile.ElementValue) []string {
	switch v.Tag {
	case 'e':
		return classfile.DescriptorClasses(v.EnumType)
	case 'c':
		return classfile.DescriptorClasses(v.Class)
	case '@':
		return annotationClasses([]*classfile.Annotation{v.Annotation})
	case '[':
		var out []string
		for _, x := range v.Array {
			out = append(out, elementValueClasses(x)...)
		}
		return out
	}
	return nil
}

// elementClass strips array dimensions from a class constant and
// returns "" for primitives.
func elementClass(name string) string {
	if !strings.HasPrefix(name, "[") {
		return name
	}
	name = strings.TrimLeft(name, "[")
	if strings.HasPrefix(name, "L") && strings.HasSuffix(name, ";") {
		return name[1 : len(name)-1]
	}
	return ""
}

// jdkJavax lists the javax packages that belong to the JDK; every other
// javax package is Java EE and comes from a dependency jar.
var jdkJavax = []string{"accessibility", "annotation/processing", "crypto", "imageio", "lang/model", "management", "naming", "net", "print", "rmi", "script", "security", "smartcardio", "sound", "sql", "swing", "tools", "transaction/xa", "xml"}

func isJDK(name string) bool {
	for _, p := range []string{"java/", "jdk/", "sun/", "com/sun/", "org/w3c/", "org/xml/", "org/ietf/"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	if rest, ok := strings.CutPrefix(name, "javax/"); ok {
		for _, p := range jdkJavax {
			if strings.HasPrefix(rest, p+"/") {
				return true
			}
		}
	}
	return false
}

// keysOf returns a map's keys as a set.
func keysOf[V any](m map[string]V) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
