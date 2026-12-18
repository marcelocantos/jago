// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package spring reads what an application declares to Spring from its
// class files: stereotypes, request mappings, scheduled and listener
// entry points, bean candidates and their conditions. It reads
// annotations the way Spring's merged-annotation model does, through
// meta-annotations and @AliasFor.
package spring

import (
	"sort"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/config"
)

// Index gives annotation lookups over a loaded application.
type Index struct {
	App *appjar.App
	// Participants are the definition-phase participants packs model
	// (packs/participants.yaml); nil reads none of them: every import
	// selector and registrar is then recorded as unfollowed.
	Participants *packs.Participants
	// Reference is the configuration Spring properties are decided
	// against; nil means none was given, so none is decided (reference.go).
	Reference *ReferenceConfig

	referenceLoaded bool
	reference       *config.Environment
	referenceWhy    string
	packaged        *config.Environment // packaged configuration alone, for quoting
	packagedLoaded  bool
	outside         map[string]bool // properties asked for with no reference given
	// outsideConditions are the properties class-level conditions asked for
	// with no reference given, by the classes that asked.
	conditionMu       sync.Mutex
	outsideConditions map[string]map[string]bool
}

// Imports collects every class an @Import on the declared annotations
// names, through every meta-annotation path, in declaration order and
// without repeats, as ConfigurationClassParser.collectImports does (an
// @Enable annotation may import directly and through another
// meta-annotation, as @EnableWebSecurity does through
// @EnableGlobalAuthentication).
func (ix *Index) Imports(declared []*classfile.Annotation) []string {
	var out []string
	seenClass := map[string]bool{}
	visited := map[string]bool{}
	var visit func(anns []*classfile.Annotation)
	visit = func(anns []*classfile.Annotation) {
		for _, a := range anns {
			if !a.Visible {
				continue
			}
			name := a.TypeName()
			if name == "org/springframework/context/annotation/Import" {
				m := directAttrs(a)
				for _, c := range m.Attrs.Classes("value") {
					if !seenClass[c] {
						seenClass[c] = true
						out = append(out, c)
					}
				}
				continue
			}
			if visited[name] || strings.HasPrefix(name, "java/") {
				continue
			}
			visited[name] = true
			if e, ok := ix.App.Classes[name]; ok {
				visit(e.Class.Annotations)
			}
		}
	}
	visit(declared)
	return out
}

// Attrs are an annotation's attribute values after merging: string,
// bool, int32, int64, float32, float64, EnumValue, ClassValue,
// *Merged (nested annotation), or []any of those. Single values given
// for array attributes are kept as written; use Strings to read them.
type Attrs map[string]any

// EnumValue is an enum constant in an annotation.
type EnumValue struct{ Type, Name string }

// ClassValue is a class literal in an annotation (internal name).
type ClassValue struct{ Name string }

// Merged is one annotation found on an element, directly or through a
// composed annotation.
type Merged struct {
	Type  string // internal name
	Attrs Attrs
	// Via is the annotation written on the element, when different.
	Via string
}

const aliasFor = "org/springframework/core/annotation/AliasFor"

func convert(v classfile.ElementValue) any {
	switch v.Tag {
	case 'e':
		t := v.EnumType
		if len(t) > 2 && t[0] == 'L' {
			t = t[1 : len(t)-1]
		}
		return EnumValue{Type: t, Name: v.EnumName}
	case 'c':
		t := v.Class
		if len(t) > 2 && t[0] == 'L' {
			t = t[1 : len(t)-1]
		}
		return ClassValue{Name: t}
	case '@':
		return directAttrs(v.Annotation)
	case '[':
		out := make([]any, 0, len(v.Array))
		for _, x := range v.Array {
			out = append(out, convert(x))
		}
		return out
	default:
		return v.Const
	}
}

func directAttrs(a *classfile.Annotation) *Merged {
	m := &Merged{Type: a.TypeName(), Attrs: Attrs{}}
	for _, e := range a.Elements {
		m.Attrs[e.Name] = convert(e.Value)
	}
	return m
}

// Find returns the first annotation of the wanted type on a list of
// declared annotations, looking through meta-annotations. Attribute
// values written on a composed annotation override the meta-annotation
// through @AliasFor, and the annotation's own defaults are filled in.
func (ix *Index) Find(declared []*classfile.Annotation, want string) *Merged {
	all := ix.FindAll(declared, want)
	if len(all) == 0 {
		return nil
	}
	return all[0]
}

// FindAll returns every annotation of the wanted type, in declaration
// order (repeatable annotations, several composed annotations).
func (ix *Index) FindAll(declared []*classfile.Annotation, want string) []*Merged {
	var out []*Merged
	for _, a := range declared {
		if m := ix.resolve(a, want, map[string]bool{}); m != nil {
			out = append(out, m)
		}
	}
	return out
}

// Has reports whether the wanted annotation is present.
func (ix *Index) Has(declared []*classfile.Annotation, want string) bool {
	return ix.Find(declared, want) != nil
}

func (ix *Index) resolve(a *classfile.Annotation, want string, seen map[string]bool) *Merged {
	if !a.Visible {
		return nil
	}
	name := a.TypeName()
	if name == want {
		m := directAttrs(a)
		ix.fillDefaults(m)
		ix.mirrorAliases(m, a)
		return m
	}
	if seen[name] || strings.HasPrefix(name, "java/lang/annotation/") {
		return nil
	}
	seen[name] = true
	e, ok := ix.App.Classes[name]
	if !ok {
		return nil
	}
	for _, meta := range e.Class.Annotations {
		m := ix.resolve(meta, want, seen)
		if m == nil {
			continue
		}
		// Attributes of the composed annotation that alias attributes
		// of the wanted one override it.
		given := map[string]any{}
		for _, el := range a.Elements {
			given[el.Name] = convert(el.Value)
		}
		for _, meth := range e.Class.Methods {
			var target, attr string
			explicit := false
			for _, ma := range meth.Annotations {
				if !ma.Visible || ma.TypeName() != aliasFor {
					continue
				}
				explicit = true
				al := directAttrs(ma)
				if c, ok := al.Attrs["annotation"].(ClassValue); ok {
					target = c.Name
				}
				if s, ok := al.Attrs["attribute"].(string); ok && s != "" {
					attr = s
				} else if s, ok := al.Attrs["value"].(string); ok && s != "" {
					attr = s
				}
			}
			if !explicit || target != want {
				continue
			}
			if attr == "" {
				attr = meth.Name
			}
			v, ok := given[meth.Name]
			if !ok && meth.AnnotationDefault != nil {
				v = convert(*meth.AnnotationDefault)
				ok = !isEmpty(v)
			}
			if ok {
				m.Attrs[attr] = v
				ix.mirrorTo(m, attr, v)
			}
		}
		m.Via = name
		return m
	}
	return nil
}

func isEmpty(v any) bool {
	switch x := v.(type) {
	case []any:
		return len(x) == 0
	case string:
		return x == ""
	}
	return false
}

// fillDefaults adds the annotation type's declared defaults.
func (ix *Index) fillDefaults(m *Merged) {
	e, ok := ix.App.Classes[m.Type]
	if !ok {
		return
	}
	for _, meth := range e.Class.Methods {
		if _, set := m.Attrs[meth.Name]; !set && meth.AnnotationDefault != nil {
			m.Attrs[meth.Name] = convert(*meth.AnnotationDefault)
		}
	}
}

// aliasPairs returns the attributes of an annotation type that alias
// each other within the type (value and path on @RequestMapping).
func (ix *Index) aliasPairs(typ string) map[string]string {
	out := map[string]string{}
	e, ok := ix.App.Classes[typ]
	if !ok {
		return out
	}
	for _, meth := range e.Class.Methods {
		for _, ma := range meth.Annotations {
			if !ma.Visible || ma.TypeName() != aliasFor {
				continue
			}
			al := directAttrs(ma)
			if c, ok := al.Attrs["annotation"].(ClassValue); ok && c.Name != typ && c.Name != "java/lang/annotation/Annotation" {
				continue
			}
			other, _ := al.Attrs["attribute"].(string)
			if other == "" {
				other, _ = al.Attrs["value"].(string)
			}
			if other != "" {
				out[meth.Name] = other
			}
		}
	}
	return out
}

func (ix *Index) mirrorAliases(m *Merged, a *classfile.Annotation) {
	pairs := ix.aliasPairs(m.Type)
	for _, el := range a.Elements {
		if other, ok := pairs[el.Name]; ok {
			m.Attrs[other] = m.Attrs[el.Name]
		}
	}
}

func (ix *Index) mirrorTo(m *Merged, attr string, v any) {
	if other, ok := ix.aliasPairs(m.Type)[attr]; ok {
		m.Attrs[other] = v
	}
}

// Strings reads a string or string-array attribute.
func (a Attrs) Strings(name string) []string {
	switch v := a[name].(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// String reads a string attribute, or the first of an array.
func (a Attrs) String(name string) string {
	if s := a.Strings(name); len(s) > 0 {
		return s[0]
	}
	return ""
}

// Bool reads a boolean attribute.
func (a Attrs) Bool(name string) bool {
	b, _ := a[name].(bool)
	return b
}

// Enums reads an enum or enum-array attribute as constant names.
func (a Attrs) Enums(name string) []string {
	switch v := a[name].(type) {
	case EnumValue:
		return []string{v.Name}
	case []any:
		var out []string
		for _, x := range v {
			if e, ok := x.(EnumValue); ok {
				out = append(out, e.Name)
			}
		}
		return out
	}
	return nil
}

// Classes reads a class or class-array attribute as internal names.
func (a Attrs) Classes(name string) []string {
	switch v := a[name].(type) {
	case ClassValue:
		return []string{v.Name}
	case []any:
		var out []string
		for _, x := range v {
			if c, ok := x.(ClassValue); ok {
				out = append(out, c.Name)
			}
		}
		return out
	}
	return nil
}

// Supers returns every supertype of a class, transitively, nearest
// first, deterministic.
func (ix *Index) Supers(name string) []string {
	seen := map[string]bool{}
	var out []string
	var visit func(n string)
	visit = func(n string) {
		e, ok := ix.App.Classes[n]
		if !ok {
			return
		}
		for _, d := range append([]string{e.Class.Super}, e.Class.Interfaces...) {
			if d == "" || seen[d] {
				continue
			}
			seen[d] = true
			out = append(out, d)
			visit(d)
		}
	}
	visit(name)
	return out
}

// IsA reports whether class name is, extends or implements typ.
func (ix *Index) IsA(name, typ string) bool {
	if name == typ {
		return true
	}
	for _, s := range ix.Supers(name) {
		if s == typ {
			return true
		}
	}
	return false
}

// MethodAnnotations returns the annotations Spring sees on a method:
// its own, then those of the methods it overrides or implements.
func (ix *Index) MethodAnnotations(class string, m *classfile.Member) []*classfile.Annotation {
	out := append([]*classfile.Annotation{}, m.Annotations...)
	for _, s := range ix.Supers(class) {
		e, ok := ix.App.Classes[s]
		if !ok {
			continue
		}
		for _, sm := range e.Class.Methods {
			if sm.Name == m.Name && sm.Descriptor == m.Descriptor {
				out = append(out, sm.Annotations...)
			}
		}
	}
	return out
}

// ClassAnnotations returns a class's annotations and its superclasses'.
func (ix *Index) ClassAnnotations(class string) []*classfile.Annotation {
	var out []*classfile.Annotation
	for e, ok := ix.App.Classes[class]; ok; e, ok = ix.App.Classes[e.Class.Super] {
		out = append(out, e.Class.Annotations...)
	}
	return out
}

// Implementations returns the application's concrete classes that are
// or extend typ, sorted.
func (ix *Index) Implementations(typ string) []string {
	var out []string
	for _, name := range ix.App.AppClasses() {
		c := ix.App.Classes[name].Class
		if c.Access&(classfile.AccInterface|classfile.AccAbstract) != 0 {
			continue
		}
		if ix.IsA(name, typ) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
