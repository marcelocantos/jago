// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
)

// Reads is what a condition class reads, derived from its code
// (docs/design/generator.md, "Every decision is tied to code";
// internal/gen/DECISIONS.md G15).
type Reads struct {
	// Keys are the configuration keys the condition reads, sorted.
	Keys []string `json:"keys"`
	// Derived is false when some read could not be derived; Why says
	// which, and then no assertion about the condition is possible.
	Derived bool   `json:"derived"`
	Why     string `json:"why,omitempty"`
	// FromAttributes is set when a key was taken from the attributes of
	// the annotation that carries the condition at each guarded site
	// (the condition reads a key it was given there).
	FromAttributes bool `json:"from_annotation_attributes,omitempty"`
	// Methods are the methods followed, as class.name+descriptor.
	Methods []string `json:"-"`
}

const (
	typePropertyResolver = "org/springframework/core/env/PropertyResolver"
	typeConditionContext = "org/springframework/context/annotation/ConditionContext"
	typeTypeMetadata     = "org/springframework/core/type/AnnotatedTypeMetadata"
	typeMergedAnns       = "org/springframework/core/annotation/MergedAnnotations"
	typeMergedAnn        = "org/springframework/core/annotation/MergedAnnotation"
	typeBinder           = "org/springframework/boot/context/properties/bind/Binder"
	maxConditionMethods  = 400
	conditionBase        = "org/springframework/boot/autoconfigure/condition/SpringBootCondition"
)

var placeholderKey = regexp.MustCompile(`\$\{([^}:]+)`)

// envTypes are the types through which a condition can reach the
// configuration: passing one to code that cannot be followed makes the
// reads underivable.
var envTypes = []string{
	"Lorg/springframework/core/env/", "Lorg/springframework/context/annotation/ConditionContext;",
	"Lorg/springframework/boot/context/properties/bind/Binder;",
	"Lorg/springframework/beans/factory/", "Lorg/springframework/context/ApplicationContext;",
}

// ConditionReads follows a condition class's code (its own methods,
// its superclasses' and every method they call that has a body on the
// class path, JDK classes excepted) and collects the keys it reads
// from the Environment. A read whose key is not a constant, a binding
// of a whole prefix, a read of the bean factory, a system property or
// variable, or the configuration handed to code that cannot be
// followed makes the reads underivable. A key read from the attributes
// of the annotation that carries the condition is taken from those
// attributes at each site (attrs).
func ConditionReads(ix *spring.Index, class string, attrs []map[string]string) Reads {
	app := ix.App
	r := Reads{Derived: true}
	keys := map[string]bool{}
	fail := func(format string, args ...any) {
		if r.Derived {
			r.Derived = false
			r.Why = fmt.Sprintf(format, args...)
		}
	}
	type mref struct{ class, name, desc string }
	seen := map[mref]bool{}
	var queue []mref
	push := func(class, name, desc string) {
		k := mref{class, name, desc}
		if !seen[k] {
			seen[k] = true
			queue = append(queue, k)
		}
	}
	jdk := func(c string) bool {
		return strings.HasPrefix(c, "java/") || strings.HasPrefix(c, "javax/") || strings.HasPrefix(c, "jdk/") || strings.HasPrefix(c, "sun/")
	}
	// findMethod resolves a method through the superclass chain.
	findMethod := func(class, name, desc string) (string, *classfile.Member) {
		for c := class; c != "" && !jdk(c); {
			e, ok := app.Classes[c]
			if !ok {
				return "", nil
			}
			for _, m := range e.Class.Methods {
				if m.Name == name && m.Descriptor == desc {
					return c, m
				}
			}
			c = e.Class.Super
		}
		return "", nil
	}
	// self are the methods of the condition class and its superclasses:
	// a virtual call on the condition object lands in one of them.
	self := map[string]bool{}
	if e, ok := app.Classes[class]; ok {
		for c := e; ; {
			if c.Class.Name == conditionBase {
				// SpringBootCondition.matches only logs and records the
				// outcome its subclass's getMatchOutcome decides.
				break
			}
			for _, m := range c.Class.Methods {
				if m.Code != nil && !self[m.Name+m.Descriptor] {
					self[m.Name+m.Descriptor] = true
					push(c.Class.Name, m.Name, m.Descriptor)
				}
			}
			next, ok := app.Classes[c.Class.Super]
			if !ok || jdk(c.Class.Super) {
				break
			}
			c = next
		}
	} else {
		fail("the condition class is not on the class path")
	}
	readsAttributes := false
	var unknownKeyAt []string
	for len(queue) > 0 && r.Derived {
		if len(seen) > maxConditionMethods {
			fail("the condition's code reaches more than %d methods; its reads were not followed to the end", maxConditionMethods)
			break
		}
		cur := queue[0]
		queue = queue[1:]
		owner, m := findMethod(cur.class, cur.name, cur.desc)
		if m == nil {
			continue
		}
		where := strings.ReplaceAll(owner, "/", ".") + "." + m.Name
		r.Methods = append(r.Methods, owner+"."+m.Name+m.Descriptor)
		if m.Code == nil {
			continue
		}
		for _, ref := range m.Code.Refs {
			if !ref.IsInvoke() {
				continue
			}
			if ref.Op == classfile.OpInvokedynamic {
				// A lambda or method reference: its body is a synthetic
				// method of this class (javac's lambda$...), which runs
				// wherever the functional object is called. Every one of
				// the class's lambda bodies is followed.
				if e, ok := app.Classes[owner]; ok {
					for _, lm := range e.Class.Methods {
						if strings.HasPrefix(lm.Name, "lambda$") && lm.Code != nil {
							push(owner, lm.Name, lm.Descriptor)
						}
					}
				}
				continue
			}
			mr := ref.Member
			isA := func(t string) bool { return mr.Owner == t || ix.IsA(mr.Owner, t) }
			switch {
			case isA(typePropertyResolver) && (mr.Name == "getProperty" || mr.Name == "getRequiredProperty" || mr.Name == "containsProperty"):
				if len(ref.Args) > 0 {
					if s, ok := ref.Args[0].(string); ok {
						keys[s] = true
						continue
					}
				}
				unknownKeyAt = append(unknownKeyAt, where)
			case isA(typePropertyResolver) && (mr.Name == "resolvePlaceholders" || mr.Name == "resolveRequiredPlaceholders"):
				if len(ref.Args) > 0 {
					if s, ok := ref.Args[0].(string); ok {
						for _, k := range placeholderKey.FindAllStringSubmatch(s, -1) {
							keys[k[1]] = true
						}
						continue
					}
				}
				unknownKeyAt = append(unknownKeyAt, where)
			case isA(typePropertyResolver) || strings.HasPrefix(mr.Owner, "org/springframework/core/env/"):
				if mr.Name == "getActiveProfiles" || mr.Name == "acceptsProfiles" || mr.Name == "matchesProfiles" || mr.Name == "getDefaultProfiles" {
					keys["spring.profiles.active"] = true
					continue
				}
				fail("%s calls %s.%s, a read of the configuration whose keys are not known", where, strings.ReplaceAll(mr.Owner, "/", "."), mr.Name)
			case mr.Owner == typeBinder || ix.IsA(mr.Owner, typeBinder):
				if mr.Name == "get" {
					continue
				}
				fail("%s binds configuration through Binder.%s: every key under a prefix, not a fixed set", where, mr.Name)
			case isA(typeConditionContext):
				switch mr.Name {
				case "getEnvironment", "getClassLoader", "getResourceLoader":
				default:
					fail("%s calls ConditionContext.%s: it consults the bean factory or registry, whose content is not a configuration key", where, mr.Name)
				}
			case isA(typeTypeMetadata) || isA(typeMergedAnns) || isA(typeMergedAnn) || strings.HasPrefix(mr.Owner, "org/springframework/core/annotation/AnnotationAttributes"):
				readsAttributes = true
			case mr.Owner == "java/lang/System" && (mr.Name == "getProperty" || mr.Name == "getenv" || mr.Name == "getProperties"):
				fail("%s reads a JVM system property or environment variable directly (System.%s)", where, mr.Name)
			case strings.HasPrefix(mr.Owner, "org/springframework/beans/factory/") || strings.HasPrefix(mr.Owner, "org/springframework/context/") && strings.Contains(mr.Owner, "ApplicationContext"):
				fail("%s calls %s.%s: it consults the bean factory, whose content is not a configuration key", where, strings.ReplaceAll(mr.Owner, "/", "."), mr.Name)
			case strings.HasPrefix(mr.Owner, "javax/naming/") || strings.Contains(mr.Owner, "/jndi/"):
				fail("%s consults JNDI (%s), which is not a configuration key", where, strings.ReplaceAll(mr.Owner, "/", "."))
			default:
				if jdk(mr.Owner) || loggingCode(mr.Owner) {
					// Logging writes what the condition decided; it does
					// not decide it.
					continue
				}
				if (ref.Op == classfile.OpInvokevirtual || ref.Op == classfile.OpInvokeinterface) && self[mr.Name+mr.Descriptor] && (mr.Owner == class || ix.IsA(class, mr.Owner)) {
					// A call on the condition object itself.
					continue
				}
				if c, mm := findMethod(mr.Owner, mr.Name, mr.Descriptor); mm != nil && mm.Code != nil && (ref.Op == classfile.OpInvokestatic || ref.Op == classfile.OpInvokespecial || app.Classes[c].Class.Access&classfile.AccInterface == 0) {
					push(c, mr.Name, mr.Descriptor)
					// A virtual call may land in a subclass: follow every
					// override the application holds (a framework
					// override is fixed by the jar, which the build
					// identity covers).
					if ref.Op == classfile.OpInvokevirtual {
						for _, sub := range overrides(app, ix, mr.Owner, mr.Name, mr.Descriptor) {
							push(sub, mr.Name, mr.Descriptor)
						}
					}
					continue
				}
				// Code that cannot be followed: an interface or abstract
				// method, or a class not on the class path. Harmless
				// unless the configuration is handed to it.
				params, _ := classfile.SplitDescriptor(mr.Descriptor)
				for _, p := range params {
					for _, t := range envTypes {
						if strings.HasPrefix(p, t) {
							fail("%s hands %s to %s.%s, which cannot be followed", where, strings.ReplaceAll(strings.Trim(p, "L;"), "/", "."), strings.ReplaceAll(mr.Owner, "/", "."), mr.Name)
						}
					}
				}
			}
		}
	}
	if r.Derived && len(unknownKeyAt) > 0 {
		if !readsAttributes || len(attrs) == 0 {
			fail("%s reads a key computed at run time", unknownKeyAt[0])
		} else {
			// The key comes from the annotation at each site: every
			// string attribute value there is a key the condition may
			// read.
			r.FromAttributes = true
			n := 0
			for _, a := range attrs {
				for _, v := range a {
					for _, s := range strings.Split(strings.Trim(v, "[]"), ",") {
						if s = strings.TrimSpace(s); s != "" && !strings.ContainsAny(s, " /") {
							keys[s] = true
							n++
						}
					}
				}
			}
			if n == 0 {
				fail("%s reads a key computed at run time, and the annotation at the guarded sites names none", unknownKeyAt[0])
			}
		}
	}
	for k := range keys {
		r.Keys = append(r.Keys, k)
	}
	sort.Strings(r.Keys)
	sort.Strings(r.Methods)
	if !r.Derived {
		r.Keys = nil
		r.FromAttributes = false
	}
	return r
}

// overrides lists the classes on the class path that override a method
// of owner.
func overrides(app *appjar.App, ix *spring.Index, owner, name, desc string) []string {
	var out []string
	for _, cname := range app.AppClasses() {
		e := app.Classes[cname]
		if cname == owner || !ix.IsA(cname, owner) {
			continue
		}
		for _, m := range e.Class.Methods {
			if m.Name == name && m.Descriptor == desc && m.Code != nil {
				out = append(out, cname)
			}
		}
	}
	sort.Strings(out)
	return out
}

// loggingCode reports whether a class belongs to a logging library.
func loggingCode(class string) bool {
	for _, p := range []string{"org/apache/commons/logging/", "org/slf4j/", "ch/qos/logback/", "org/apache/logging/log4j/", "org/springframework/core/log/"} {
		if strings.HasPrefix(class, p) {
			return true
		}
	}
	return false
}
