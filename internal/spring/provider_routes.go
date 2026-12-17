// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"regexp"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
)

// routeEffectPrefixes name the framework types through which code adds
// to, or intercepts, the application's HTTP surface: servlet filters,
// servlets and listeners, request and handler mappings, interceptors,
// exception resolvers, the error dispatch, routing functions and
// reactive web filters. A class that names one of these (in a bean
// type, a call, a field, an annotation or a supertype) is not proven
// route-neutral. This is a denylist on purpose: a library that touches
// one is refused by name, and the list only needs to grow when a new
// kind of route effect is modeled or discovered. Client-side types
// (RestTemplate, RestClient, WebClient and their customizers) are not
// listed: they call out and do not receive requests.
var routeEffectPrefixes = []string{
	"jakarta/servlet/", "javax/servlet/",
	"org/springframework/boot/web/servlet/",
	"org/springframework/boot/webmvc/", "org/springframework/boot/webflux/",
	"org/springframework/boot/web/reactive/filter/", "org/springframework/boot/web/reactive/error/",
	"org/springframework/boot/actuate/endpoint/annotation/", "org/springframework/boot/actuate/endpoint/web/",
	"org/springframework/web/filter/", "org/springframework/web/server/",
	"org/springframework/web/servlet/", "org/springframework/web/method/",
	"org/springframework/web/bind/annotation/", "org/springframework/web/context/",
	"org/springframework/web/WebApplicationInitializer", "org/springframework/web/HttpRequestHandler",
	"org/springframework/web/reactive/config/", "org/springframework/web/reactive/handler/",
	"org/springframework/web/reactive/function/server/", "org/springframework/web/reactive/result/",
	"org/springframework/web/reactive/DispatcherHandler",
	"org/springframework/stereotype/Controller", "org/springframework/security/web/",
}

var descriptorClass = regexp.MustCompile(`L([A-Za-z0-9_$/]+)[;<]`)

// routeEffect names the first route effect found in the provider's own
// code, or "". The provider is judged together with every class of the
// same jar it can reach (nested configurations, imported
// configurations, helpers it instantiates), because the declaring
// library is the unit its metadata registered. The supertypes of every
// class it names are followed through the archive, so a bean typed as
// a library class that extends a servlet filter is caught.
func (c *registrationChannels) routeEffect(provider, jar string) string {
	index := map[string]*classfile.Class{}
	var queue []string
	visit := func(name string) {
		if name == "" {
			return
		}
		if _, seen := index[name]; seen {
			return
		}
		index[name] = nil
		queue = append(queue, name)
	}
	visit(provider)
	// Nested classes are reached through the provider's InnerClasses.
	checked := map[string]bool{}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		entry := c.ix.App.Classes[name]
		if entry == nil || entry.Origin != jar {
			continue // judged by name only, see below
		}
		if len(c.ix.App.Variants[name]) != 0 || entry.Resource != "" || entry.VersionDir != "" {
			return name + " has more than one body"
		}
		index[name] = entry.Class
		for _, ref := range classReferences(entry.Class) {
			if effect := c.nameRouteEffect(ref, checked); effect != "" {
				return effect
			}
			visit(ref)
		}
	}
	return ""
}

// nameRouteEffect reports a route effect in one named class or its
// supertypes within the archive.
func (c *registrationChannels) nameRouteEffect(name string, checked map[string]bool) string {
	if checked[name] {
		return ""
	}
	checked[name] = true
	if prefix := routeEffectType(name); prefix != "" {
		return name
	}
	entry := c.ix.App.Classes[name]
	if entry == nil {
		return "" // a class the archive lacks cannot be loaded or instantiated
	}
	if e := c.nameRouteEffect(entry.Class.Super, checked); e != "" {
		return e
	}
	for _, i := range entry.Class.Interfaces {
		if e := c.nameRouteEffect(i, checked); e != "" {
			return e
		}
	}
	return ""
}

func routeEffectType(name string) string {
	for _, p := range routeEffectPrefixes {
		if strings.HasPrefix(name, p) {
			return p
		}
	}
	return ""
}

// classReferences lists every class a class file names: constants,
// descriptors, generic signatures, supertypes, annotation types and
// their class-valued elements (@Import targets among them), and its
// nest members.
func classReferences(cls *classfile.Class) []string {
	set := map[string]bool{}
	add := func(name string) {
		name = strings.TrimLeft(name, "[")
		if strings.HasPrefix(name, "L") && strings.HasSuffix(name, ";") {
			name = name[1 : len(name)-1]
		}
		if name != "" {
			set[name] = true
		}
	}
	fromDescriptor := func(d string) {
		for _, m := range descriptorClass.FindAllStringSubmatch(d, -1) {
			set[m[1]] = true
		}
	}
	add(cls.Super)
	for _, i := range cls.Interfaces {
		add(i)
	}
	for _, n := range cls.ConstantClasses() {
		add(n)
	}
	for _, d := range cls.ConstantDescriptors() {
		fromDescriptor(d)
	}
	fromDescriptor(cls.Signature)
	for _, ic := range cls.InnerClasses {
		if ic.Outer == cls.Name || ic.Inner == cls.Name || strings.HasPrefix(ic.Inner, cls.Name+"$") {
			add(ic.Inner)
		}
	}
	var annotations func(list []*classfile.Annotation)
	var value func(v classfile.ElementValue)
	value = func(v classfile.ElementValue) {
		switch v.Tag {
		case 'c':
			fromDescriptor(v.Class)
			add(v.Class)
		case 'e':
			fromDescriptor(v.EnumType)
		case '@':
			annotations([]*classfile.Annotation{v.Annotation})
		case '[':
			for _, e := range v.Array {
				value(e)
			}
		}
	}
	annotations = func(list []*classfile.Annotation) {
		for _, a := range list {
			if a == nil {
				continue
			}
			add(a.TypeName())
			for _, e := range a.Elements {
				value(e.Value)
			}
		}
	}
	annotations(cls.Annotations)
	for _, group := range [][]*classfile.Member{cls.Fields, cls.Methods} {
		for _, m := range group {
			fromDescriptor(m.Descriptor)
			fromDescriptor(m.Signature)
			annotations(m.Annotations)
			for _, p := range m.ParamAnnotations {
				annotations(p)
			}
			for _, e := range m.Exceptions {
				add(e)
			}
		}
	}
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
