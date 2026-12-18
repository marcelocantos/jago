// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package packs holds the data that describes replaced frameworks: the
// catalogue of framework families, the JVM primitives the sweep looks
// for, and the model entries each runtime pack declares.
package packs

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed catalog.yaml jdk-packages.txt models participants.yaml process_defaults.txt
var files embed.FS

// Framework is one replaced framework family.
type Framework struct {
	Name     string   `yaml:"name"`
	Prefixes []string `yaml:"prefixes"`
}

// Primitive is one JVM method through which code can enter by name.
type Primitive struct {
	Owner    string `yaml:"owner"`
	Name     string `yaml:"name"`
	Category string `yaml:"category"`
	Static   string `yaml:"static"`
	// Only limits the static rule to these parameter lists
	// ("(Ljava/lang/String;)"); other overloads are always open.
	Only []string `yaml:"only"`
	// When limits the primitive itself to these parameter lists: other
	// overloads of the member are not primitives.
	When []string `yaml:"when"`
}

// DynamicPackage is a JDK package denied whole.
type DynamicPackage struct {
	Prefix   string `yaml:"prefix"`
	Category string `yaml:"category"`
}

// Catalog is packs/catalog.yaml.
type Catalog struct {
	Frameworks      []Framework         `yaml:"frameworks"`
	ExtensionPoints map[string][]string `yaml:"extension_points"`
	// AnnotationParticipants lists, by kind, the annotations that make
	// a class take part in the framework without implementing one of
	// its interfaces: a configuration class, an advice, an aspect. An
	// annotation carrying one of these on its own declaration counts.
	AnnotationParticipants map[string][]string `yaml:"annotation_participants"`
	// OrdinaryAnnotations are the framework annotations positively
	// known to give a class no start-up or extension role of its own
	// (a stereotype, a route mapping, a validation constraint, a
	// serialisation hint): a name, or a package prefix ending in "/".
	// A framework annotation on a class or method that is neither a
	// participant annotation nor ordinary makes the class an
	// unclassified participant: nothing is left out for being unknown.
	OrdinaryAnnotations []string `yaml:"ordinary_annotations"`
	// ScanAnnotations are the annotations that make the framework scan
	// packages for components: the package of the class that carries
	// one, and any package its values name.
	ScanAnnotations []string    `yaml:"scan_annotations"`
	Primitives      []Primitive `yaml:"primitives"`
	KnownBootstraps []string    `yaml:"known_bootstraps"`
	// DynamicTypes and DynamicPackages are denied whole: every member
	// is a primitive unless Primitives gives it a rule or
	// BenignMembers ("owner.name" or "owner.*") lists it.
	DynamicTypes    []string         `yaml:"dynamic_types"`
	DynamicPackages []DynamicPackage `yaml:"dynamic_packages"`
	BenignMembers   []string         `yaml:"benign_members"`
	// SelfContained lists framework families that serve only their own
	// endpoints: a bean method whose product type belongs to one is not
	// cross-cutting for the application's operations.
	SelfContained []string `yaml:"self_contained"`
	// RouteChecked lists framework families whose auto-configuration
	// providers are admitted one by one, each only when its own code is
	// proven not to add a filter, mapping, handler or error dispatch to
	// the application's routes. Unlike SelfContained it does not change
	// any operation's closure; it only decides which metadata
	// registrations the try report refuses by name.
	RouteChecked []string `yaml:"route_checked"`
	// EntryProperties maps a route-checked family to the property
	// prefixes that register entry points into application code by
	// name. A provider of the family is refused while the reference
	// configuration sets any key under one (or cannot be read); with no
	// reference configuration the prefix is named in the run's
	// configuration gap (internal/spring EntryKeys).
	EntryProperties map[string][]string `yaml:"entry_properties"`
}

// IsRouteChecked reports whether a family's providers are admitted
// when their code is proven not to touch routes.
func (c *Catalog) IsRouteChecked(family string) bool {
	for _, f := range c.RouteChecked {
		if f == family {
			return true
		}
	}
	return false
}

// IsSelfContained reports whether a framework family serves only its
// own endpoints.
func (c *Catalog) IsSelfContained(family string) bool {
	for _, f := range c.SelfContained {
		if f == family {
			return true
		}
	}
	return false
}

// ModelType is the model entry for one framework type.
type ModelType struct {
	// AllMembers models every member of the type (annotations, plain
	// value types). Otherwise only the members listed are modelled.
	AllMembers bool `yaml:"all_members"`
	// BareAnnotation models an annotation only when it carries no
	// explicit element: a use that sets one (as written in the class
	// file) is a blocker naming the element.
	BareAnnotation bool `yaml:"bare_annotation"`
	// RefusedWith lists classes that, present on the application's class
	// path, change what the type does and which the model does not
	// cover: every use of the type is then a blocker naming the class
	// (a Jackson module that reads the annotation).
	RefusedWith []string `yaml:"refused_with"`
	// Go is the Go type that stands for this type in translated code
	// (docs/design/encoding.md), empty when the type never appears as
	// a value (an annotation).
	Go string `yaml:"go"`
	// Embed is the Go struct an application class embeds when it
	// extends this type ("java.RuntimeException"). Empty: extending
	// the type is a diagnostic. An embeddable type's constructors are
	// modelled as init methods on the struct (a bare method name), and
	// instanceof on it is the assertion to its As_<Name> method.
	Embed string `yaml:"embed"`
	// Is is the Go type that instanceof and casts assert, when it is
	// not Go (a concrete class whose static Go type is an interface),
	// or "fn:pkg.Func" for a predicate func(any) bool.
	Is string `yaml:"is"`
	// Widen converts a value of this type, where Java widens it to a
	// supertype whose Go type differs (a java.sql.Date as a
	// java.util.Date), by supertype internal name. The template's $x is
	// the value; it must pass nil through.
	Widen map[string]string `yaml:"widen"`
	// Supers are the modelled supertypes of the type, by internal
	// name. A member that is not listed on a type is looked up on its
	// supers; for types in dependency jars the class files' own
	// supertypes are consulted as well.
	Supers []string `yaml:"supers"`
	// Members is keyed by name+descriptor, or by bare name to model
	// every overload.
	Members map[string]ModelMember `yaml:"members"`
	// Workflow is "forbidden" for a type no member of which Temporal
	// workflow code may use: it does not replay as it ran
	// (docs/design/temporal.md section 5). An operation of kind
	// workflow refuses such a use by name; other operations are not
	// affected.
	Workflow string `yaml:"workflow"`
}

// ModelMember is the model entry for one member.
type ModelMember struct {
	// Dynamic lists the argument positions that can name code (a class
	// name, a bean name, an expression). A call whose dynamic argument
	// is not a constant is an open site.
	Dynamic []int `yaml:"dynamic"`
	// Go is the template the translator emits for a use of the member.
	Go string `yaml:"go"`
	// Thread marks a member that reads or writes thread-bound state
	// and so takes the logical-thread token.
	Thread bool `yaml:"thread"`
	// Workflow is "forbidden" for a member Temporal workflow code may
	// not use (the system clock, randomness, threads), as on ModelType.
	// LoadModel also sets it on every member whose Go reads a process
	// default (process_defaults.go).
	Workflow string `yaml:"workflow"`
	// Reads is what process defaults the member's Go reads (the default
	// locale, the log level), derived by LoadModel; empty for none.
	Reads string `yaml:"-"`
}

// ModelBean says how Go builds a framework bean: a bean candidate
// whose declared type is Type is created by the Go expression.
type ModelBean struct {
	Type string `yaml:"type"`
	// GoType is the Go type of the bean.
	GoType string `yaml:"go_type"`
	// Go is the constructor expression. $env is the configuration
	// environment; $container the bean container (*wiring.Container),
	// for a pack bean that looks beans up itself; $dep(<type>) a
	// required bean of a Java type; $opt(<type>) an optional one (nil
	// when absent).
	Go string `yaml:"go"`
	// Fallible marks a constructor that returns (bean, error).
	Fallible bool `yaml:"fallible"`
	// Close names a method to call at shutdown, if any.
	Close string `yaml:"close"`
}

// Model is the union of every pack's model file.
type Model struct {
	// Types is keyed by internal class name.
	Types map[string]ModelType
	// Pack records which pack file declared each type.
	Pack map[string]string
	// Imports maps the Go package qualifiers that templates use to
	// package paths under the output module ("jdbc" -> "rt/jdbc").
	Imports map[string]string
	// Beans are the framework beans packs can build, by bean type.
	Beans map[string]ModelBean
	// Conditions are Go implementations of framework condition
	// classes: class name to a Go expression of type
	// wiring.CustomCondition.
	Conditions map[string]string
}

type modelFile struct {
	Pack       string               `yaml:"pack"`
	Imports    map[string]string    `yaml:"imports"`
	Types      map[string]ModelType `yaml:"types"`
	Beans      []ModelBean          `yaml:"beans"`
	Conditions map[string]string    `yaml:"conditions"`
}

// LoadCatalog returns the embedded catalogue.
func LoadCatalog() (*Catalog, error) {
	data, err := files.ReadFile("catalog.yaml")
	if err != nil {
		return nil, err
	}
	c := &Catalog{}
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("packs/catalog.yaml: %w", err)
	}
	return c, nil
}

// LoadModel returns the union of the embedded model files.
func LoadModel() (*Model, error) {
	m := &Model{Types: map[string]ModelType{}, Pack: map[string]string{}, Imports: map[string]string{}, Beans: map[string]ModelBean{}, Conditions: map[string]string{}}
	entries, err := fs.ReadDir(files, "models")
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		data, err := files.ReadFile("models/" + e.Name())
		if err != nil {
			return nil, err
		}
		var mf modelFile
		if err := yaml.Unmarshal(data, &mf); err != nil {
			return nil, fmt.Errorf("packs/models/%s: %w", e.Name(), err)
		}
		for q, path := range mf.Imports {
			if prev, dup := m.Imports[q]; dup && prev != path {
				return nil, fmt.Errorf("packs/models/%s: import qualifier %s already means %s", e.Name(), q, prev)
			}
			m.Imports[q] = path
		}
		for _, b := range mf.Beans {
			b.Type = strings.ReplaceAll(b.Type, ".", "/")
			if _, dup := m.Beans[b.Type]; dup {
				return nil, fmt.Errorf("packs/models/%s: bean type %s already has a constructor", e.Name(), b.Type)
			}
			m.Beans[b.Type] = b
		}
		for class, expr := range mf.Conditions {
			m.Conditions[strings.ReplaceAll(class, ".", "/")] = expr
		}
		for name, t := range mf.Types {
			name = strings.ReplaceAll(name, ".", "/")
			if t.Workflow != "" && t.Workflow != "forbidden" {
				return nil, fmt.Errorf("packs/models/%s: type %s: workflow is %q; the only mark is forbidden", e.Name(), name, t.Workflow)
			}
			for mname, mm := range t.Members {
				if mm.Workflow != "" && mm.Workflow != "forbidden" {
					return nil, fmt.Errorf("packs/models/%s: %s.%s: workflow is %q; the only mark is forbidden", e.Name(), name, mname, mm.Workflow)
				}
			}
			if prev, dup := m.Pack[name]; dup {
				return nil, fmt.Errorf("packs/models/%s: type %s already modelled by pack %s", e.Name(), name, prev)
			}
			m.Types[name] = t
			m.Pack[name] = mf.Pack
		}
	}
	reads, err := processDefaults()
	if err != nil {
		return nil, err
	}
	m.markProcessDefaults(reads)
	return m, nil
}

// FrameworkOf returns the framework family a class in a dependency jar
// belongs to, or "" when it is kept code.
func (c *Catalog) FrameworkOf(class string) string {
	best, bestLen := "", 0
	for _, f := range c.Frameworks {
		for _, p := range f.Prefixes {
			if len(p) > bestLen && strings.HasPrefix(class, p) {
				best, bestLen = f.Name, len(p)
			}
		}
	}
	return best
}

// JDKPackages returns the packages of the JDK runtime image the
// catalogue was built for, as slash-separated names.
func JDKPackages() (map[string]bool, error) {
	data, err := files.ReadFile("jdk-packages.txt")
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out[line] = true
		}
	}
	return out, nil
}

// Digest identifies every embedded pack file: catalogue, model entries
// and participants. A build's identity includes it.
func Digest() string {
	var paths []string
	fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		data, _ := files.ReadFile(p)
		s := sha256.Sum256(data)
		fmt.Fprintf(h, "%s %s\n", p, hex.EncodeToString(s[:]))
	}
	return hex.EncodeToString(h.Sum(nil))
}
