// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/internal/classfile"
)

const annRateLimiter = "io/github/resilience4j/ratelimiter/annotation/RateLimiter"

// RateLimitName is the limiter a handler uses. resilience4j 2.4.0's
// aspect pointcut is "@within(rateLimiter) || @annotation(rateLimiter)"
// and the advice uses the annotation the pointcut bound. A method
// annotation and a class annotation together were not recorded, so
// that shape is refused. fallbackMethod and configuration are read
// by the aspect and are refused until a use of them is recorded.
// The aspect bytecode does not read permits().
//
// A class-level annotation with no method annotation is what FACT's
// controllers use. Dropping the class list is the seeded fault
// "flipped the limiter off": the name comes back empty.
func RateLimitName(classAnns, methodAnns []*classfile.Annotation) (name string, apply bool, refused string) {
	classAnn := findAnn(classAnns, annRateLimiter)
	methodAnn := findAnn(methodAnns, annRateLimiter)
	switch {
	case classAnn != nil && methodAnn != nil:
		return "", false, "both a class and a method @RateLimiter; which binding the pointcut supplies was not recorded"
	case methodAnn != nil:
		return limiterName(methodAnn)
	case classAnn != nil:
		return limiterName(classAnn)
	default:
		return "", false, ""
	}
}

func limiterName(a *classfile.Annotation) (string, bool, string) {
	if v, ok := annString(a, "fallbackMethod"); ok && v != "" {
		return "", false, "RateLimiter.fallbackMethod is not implemented"
	}
	if v, ok := annString(a, "configuration"); ok && v != "" {
		return "", false, "RateLimiter.configuration is not implemented"
	}
	name, ok := annString(a, "name")
	if !ok || name == "" {
		return "", false, "RateLimiter.name is missing"
	}
	if !plainLimiterName(name) {
		return "", false, "RateLimiter.name " + name + " is not a literal; SpEL names are not implemented"
	}
	return name, true, ""
}

func plainLimiterName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r > unicode.MaxASCII || (!unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-') {
			return false
		}
	}
	return true
}

// AroundAdvice is one @Around("@annotation(param)") advice.
type AroundAdvice struct {
	// Aspect is the aspect class, internal name.
	Aspect string
	// Method is the advice method's name+descriptor.
	Method string
	// Param is the pointcut's bound parameter name.
	Param string
	// AnnType is that parameter's annotation type, internal name.
	AnnType string
}

// AroundBinding is one target method's advice and the annotation's
// value() strings.
type AroundBinding struct {
	Advice  AroundAdvice
	Values  []string
	Refused string
}

// ParseAroundPointcut accepts only @annotation(identifier). Anything
// else is refused by name, including the resilience4j pointcut, which
// the generator applies from the annotation itself rather than by
// translating the library aspect.
func ParseAroundPointcut(pointcut string) (param string, refused string, ok bool) {
	s := strings.TrimSpace(pointcut)
	rest, found := strings.CutPrefix(s, "@annotation(")
	if !found || !strings.HasSuffix(rest, ")") {
		return "", "pointcut " + pointcut + " is not implemented", false
	}
	param = strings.TrimSuffix(rest, ")")
	if param == "" || strings.ContainsAny(param, " \t()*") || strings.Contains(param, ".") {
		return "", "pointcut " + pointcut + " is not implemented", false
	}
	for _, r := range param {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return "", "pointcut " + pointcut + " is not implemented", false
		}
	}
	return param, "", true
}

// BindAround reports whether method annotations carry the advice's
// annotation. @annotation matches the method, not the class: a method
// with no such annotation is not advised, which is the seeded fault
// when the check is skipped.
func BindAround(advice AroundAdvice, methodAnns []*classfile.Annotation) (values []string, bound bool, refused string) {
	a := findAnn(methodAnns, advice.AnnType)
	if a == nil {
		return nil, false, ""
	}
	for _, el := range a.Elements {
		if el.Name != "value" {
			return nil, true, advice.AnnType + "." + el.Name + " is not implemented"
		}
	}
	vals, ok := annStrings(a, "value")
	if !ok {
		return nil, true, advice.AnnType + ".value is not a string array"
	}
	return vals, true, ""
}

func findAnn(list []*classfile.Annotation, typ string) *classfile.Annotation {
	for _, a := range list {
		if a != nil && a.TypeName() == typ {
			return a
		}
	}
	return nil
}

func annString(a *classfile.Annotation, name string) (string, bool) {
	vals, ok := annStrings(a, name)
	if !ok || len(vals) == 0 {
		return "", false
	}
	return vals[0], true
}

func annStrings(a *classfile.Annotation, name string) ([]string, bool) {
	for _, el := range a.Elements {
		if el.Name != name {
			continue
		}
		switch el.Value.Tag {
		case 's':
			s, ok := el.Value.Const.(string)
			if !ok {
				return nil, false
			}
			return []string{s}, true
		case '[':
			out := make([]string, 0, len(el.Value.Array))
			for _, x := range el.Value.Array {
				if x.Tag != 's' {
					return nil, false
				}
				s, ok := x.Const.(string)
				if !ok {
					return nil, false
				}
				out = append(out, s)
			}
			return out, true
		default:
			return nil, false
		}
	}
	return nil, false
}
