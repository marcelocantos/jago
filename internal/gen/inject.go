// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package gen writes the parts of the output that join translated
// application code to the runtime packs: wiring, routes, proxies,
// codecs, the entry point and the statement of the supported region.
package gen

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/rt/web"
)

// Injection kinds.
const (
	InjectBean     = "bean"     // one bean by type
	InjectOptional = "optional" // one bean, absent allowed
	InjectAll      = "all"      // every bean of the type, as a list
	InjectValue    = "value"    // @Value("${...}")
	// InjectDerived is a value Spring makes from another bean for each
	// injection point: an HttpSecurity (a prototype) or the global
	// AuthenticationManagerBuilder, both from AuthenticationConfiguration.
	// Type is the bean it is made from and Derive the Go method.
	InjectDerived = "derived"
)

// Injection is one thing Spring supplies to a bean: a constructor or
// bean-method parameter, or an injected field.
type Injection struct {
	Kind string
	// Type is the bean type asked for (internal name); for a value,
	// the descriptor of the parameter.
	Type string
	// Name is the parameter or field name, which Spring uses to break
	// ties between candidates.
	Name      string
	Qualifier string
	// Placeholder is the @Value expression.
	Placeholder string
	// Descriptor is the Java type of the parameter or field.
	Descriptor string
	// Derive is the method of the Type bean that makes a derived value.
	Derive string
}

const (
	annAutowired = "org/springframework/beans/factory/annotation/Autowired"
	annQualifier = "org/springframework/beans/factory/annotation/Qualifier"
	annValue     = "org/springframework/beans/factory/annotation/Value"
	annLazy      = "org/springframework/context/annotation/Lazy"
)

// Unsupported describes an injection the generator cannot express.
type Unsupported struct {
	Where string
	What  string
}

func (u Unsupported) Error() string { return u.Where + ": " + u.What }

// injectionOf classifies one injection point from its descriptor,
// generic signature and annotations.
func injectionOf(ix *spring.Index, where, name, desc, sig string, anns []*classfile.Annotation) (Injection, error) {
	in := Injection{Name: name, Descriptor: desc}
	if q := ix.Find(anns, annQualifier); q != nil {
		in.Qualifier = q.Attrs.String("value")
	}
	if ix.Has(anns, annLazy) {
		return in, Unsupported{where, "@Lazy injection needs a proxy"}
	}
	if v := ix.Find(anns, annValue); v != nil {
		in.Kind = InjectValue
		in.Placeholder = v.Attrs.String("value")
		in.Type = desc
		if strings.Contains(in.Placeholder, "#{") && !web.SpELSupported(in.Placeholder) {
			return in, Unsupported{where, "@Value with a SpEL expression: " + in.Placeholder}
		}
		return in, nil
	}
	if !strings.HasPrefix(desc, "L") {
		return in, Unsupported{where, "injection of a " + desc + " that is not a bean and has no @Value"}
	}
	typ := desc[1 : len(desc)-1]
	required := true
	if a := ix.Find(anns, annAutowired); a != nil {
		if r, ok := a.Attrs["required"].(bool); ok {
			required = r
		}
	}
	arg := func() (string, bool) {
		// The single type argument of the generic signature:
		// Ljava/util/List<Lcom/x/Foo;>; -> com/x/Foo.
		i := strings.IndexByte(sig, '<')
		j := strings.LastIndexByte(sig, '>')
		if i < 0 || j < i {
			return "", false
		}
		inner := strings.TrimLeft(sig[i+1:j], "+-")
		if !strings.HasPrefix(inner, "L") || strings.Count(inner, ";") != 1 || strings.Contains(inner, "<") {
			return "", false
		}
		return inner[1 : len(inner)-1], true
	}
	switch typ {
	case TypeHttpSecurity:
		// A prototype bean: Spring makes one per injection point.
		in.Kind, in.Type, in.Derive = InjectDerived, TypeAuthenticationConfiguration, "HttpSecurity"
		return in, nil
	case TypeAuthenticationManagerBuilder:
		in.Kind, in.Type, in.Derive = InjectDerived, TypeAuthenticationConfiguration, "AuthenticationManagerBuilder"
		return in, nil
	case "java/util/List", "java/util/Collection", "java/util/Set":
		t, ok := arg()
		if !ok {
			return in, Unsupported{where, "collection injection whose element type is not a plain class: " + sig}
		}
		in.Kind, in.Type = InjectAll, t
	case "java/util/Optional":
		t, ok := arg()
		if !ok {
			return in, Unsupported{where, "Optional injection whose type is not a plain class: " + sig}
		}
		in.Kind, in.Type = InjectOptional, t
	case "org/springframework/beans/factory/ObjectProvider", "jakarta/inject/Provider", "javax/inject/Provider", "java/util/Map":
		return in, Unsupported{where, "injection of " + strings.ReplaceAll(typ, "/", ".") + " defers the lookup to run time"}
	default:
		in.Kind, in.Type = InjectBean, typ
		if !required {
			in.Kind = InjectOptional
		}
	}
	return in, nil
}

// methodInjections classifies every parameter of a constructor or bean
// method.
func methodInjections(ix *spring.Index, class string, m *classfile.Member) ([]Injection, error) {
	params, _ := classfile.SplitDescriptor(m.Descriptor)
	sigParams := params
	if m.Signature != "" {
		if sp := splitSignatureParams(m.Signature); len(sp) == len(params) {
			sigParams = sp
		}
	}
	out := make([]Injection, len(params))
	for i, p := range params {
		name := fmt.Sprintf("arg%d", i)
		if i < len(m.ParamNames) && m.ParamNames[i] != "" {
			name = m.ParamNames[i]
		}
		var anns []*classfile.Annotation
		if i < len(m.ParamAnnotations) {
			anns = m.ParamAnnotations[i]
		}
		// A qualifier on a single-parameter method applies to it.
		where := fmt.Sprintf("%s.%s parameter %s", strings.ReplaceAll(class, "/", "."), m.Name, name)
		in, err := injectionOf(ix, where, name, p, sigParams[i], anns)
		if err != nil {
			return nil, err
		}
		out[i] = in
	}
	return out, nil
}

// splitSignatureParams splits the parameter part of a generic method
// signature into one signature per parameter.
func splitSignatureParams(sig string) []string {
	open := strings.IndexByte(sig, '(')
	if open < 0 {
		return nil
	}
	var out []string
	i := open + 1
	for i < len(sig) && sig[i] != ')' {
		start := i
		for i < len(sig) && sig[i] == '[' {
			i++
		}
		switch {
		case i < len(sig) && (sig[i] == 'L' || sig[i] == 'T'):
			depth := 0
			for i < len(sig) {
				switch sig[i] {
				case '<':
					depth++
				case '>':
					depth--
				}
				if sig[i] == ';' && depth == 0 {
					break
				}
				i++
			}
			i++
		default:
			i++
		}
		if i > len(sig) {
			i = len(sig)
		}
		out = append(out, sig[start:i])
	}
	return out
}

// constructorOf picks the constructor Spring uses to create a
// component: the only one, the @Autowired one, or the no-argument one.
func constructorOf(ix *spring.Index, c *classfile.Class) (*classfile.Member, error) {
	var ctors []*classfile.Member
	for _, m := range c.Methods {
		if m.Name == "<init>" && m.Access&classfile.AccSynthetic == 0 {
			ctors = append(ctors, m)
		}
	}
	if len(ctors) == 1 {
		return ctors[0], nil
	}
	var noArg *classfile.Member
	var autowired []*classfile.Member
	for _, m := range ctors {
		if m.Descriptor == "()V" {
			noArg = m
		}
		if ix.Has(m.Annotations, annAutowired) {
			autowired = append(autowired, m)
		}
	}
	switch {
	case len(autowired) == 1:
		return autowired[0], nil
	case len(autowired) > 1:
		return nil, Unsupported{strings.ReplaceAll(c.Name, "/", "."), "more than one @Autowired constructor"}
	case noArg != nil:
		return noArg, nil
	}
	return nil, Unsupported{strings.ReplaceAll(c.Name, "/", "."), "several constructors and none is @Autowired or takes no arguments"}
}
