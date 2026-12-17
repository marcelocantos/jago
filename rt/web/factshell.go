// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
)

// Types the FACT request shell's translated configuration calls.
// Members that were not recorded stay refused by name.

// LocaleResolver is org.springframework.web.servlet.LocaleResolver.
// FACT replaces resolveLocale; the interface exists so the subclass
// has a type to extend.
type LocaleResolver interface {
	ResolveLocale(req security.HttpServletRequest) *java.Locale
}

// AcceptHeaderLocaleResolver is the superclass FACT's resolver extends.
// Its constructor is a bare Init. Spring's own resolveLocale was not
// on the recorded request path (FACT overrides it) and is refused.
type AcceptHeaderLocaleResolver struct{ java.Object }

func (a *AcceptHeaderLocaleResolver) Init() {}

func (a *AcceptHeaderLocaleResolver) ResolveLocale(security.HttpServletRequest) *java.Locale {
	panic(&ShellUnsupported{Member: "org.springframework.web.servlet.i18n.AcceptHeaderLocaleResolver.resolveLocale"})
}

// WebMvcConfigurer is the two callbacks FACT's WebConfiguration overrides.
type WebMvcConfigurer interface {
	AddFormatters(registry FormatterRegistry)
	ConfigurePathMatch(configurer *PathMatchConfigurer)
}

// FormatterRegistry receives the converters an application registers.
type FormatterRegistry interface {
	AddConverter(c ObjectConverter)
}

// ObjectConverter is Spring's erased Converter.convert(Object).
// The name is not Converter: that struct is the request-parameter
// conversion service in bind.go.
type ObjectConverter interface {
	Convert(src any) any
}

// Registry is the FormatterRegistry the startup hook passes to configurers.
type Registry struct {
	converters []ObjectConverter
}

func (r *Registry) AddConverter(c ObjectConverter) { r.converters = append(r.converters, c) }

// Converters is what addConverter stored, in order.
func (r *Registry) Converters() []ObjectConverter {
	out := make([]ObjectConverter, len(r.converters))
	copy(out, r.converters)
	return out
}

// PathMatchConfigurer is the object configurePathMatch receives.
// setUseTrailingSlashMatch(Boolean.TRUE) is what FACT calls. The flag
// is stored; the route table reads it through TrailingSlash.
type PathMatchConfigurer struct {
	java.Object
	trailingSlash bool
	set           bool
}

func NewPathMatchConfigurer() *PathMatchConfigurer {
	p := &PathMatchConfigurer{}
	p.SetSelf(p)
	return p
}

func (p *PathMatchConfigurer) SetUseTrailingSlashMatch(v *bool) *PathMatchConfigurer {
	if v == nil {
		panic(java.NewNullPointerException(java.NullString))
	}
	p.trailingSlash = *v
	p.set = true
	return p
}

// TrailingSlash reports the flag configurePathMatch set, and whether
// the application set it.
func (p *PathMatchConfigurer) TrailingSlash() (bool, bool) { return p.trailingSlash, p.set }

// ProceedingJoinPoint is the argument of an @Around advice. Proceed
// runs the next advice or the target method, which the generator
// installs.
type ProceedingJoinPoint struct {
	java.Object
	proceed func() any
}

func NewProceedingJoinPoint(proceed func() any) *ProceedingJoinPoint {
	p := &ProceedingJoinPoint{proceed: proceed}
	p.SetSelf(p)
	return p
}

func (p *ProceedingJoinPoint) Proceed() any {
	if p.proceed == nil {
		panic(&ShellUnsupported{Member: "org.aspectj.lang.ProceedingJoinPoint.proceed"})
	}
	return p.proceed()
}

// ShellUnsupported names a shell member this pack does not implement.
type ShellUnsupported struct{ Member string }

func (e *ShellUnsupported) Error() string { return e.Member + " is not implemented" }
