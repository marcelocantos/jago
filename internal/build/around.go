// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/spring"
)

const (
	annAspect         = "org/aspectj/lang/annotation/Aspect"
	annAround         = "org/aspectj/lang/annotation/Around"
	annBefore         = "org/aspectj/lang/annotation/Before"
	annAfter          = "org/aspectj/lang/annotation/After"
	annAfterReturning = "org/aspectj/lang/annotation/AfterReturning"
	annAfterThrowing  = "org/aspectj/lang/annotation/AfterThrowing"
)

// findArounds reads every application @Aspect. The only shape that is
// applied is a public instance @Around("@annotation(param)") whose
// bound parameter is an annotation type. Any other advice on an
// @Aspect class is refused by name, so a check that was not recorded
// cannot be skipped.
func findArounds(ix *spring.Index) ([]gen.AroundAdvice, error) {
	if ix == nil || ix.App == nil {
		return nil, nil
	}
	var out []gen.AroundAdvice
	var problems []string
	for _, name := range ix.App.AppClasses() {
		e := ix.App.Classes[name]
		if e == nil || e.Class == nil || !ix.Has(e.Class.Annotations, annAspect) {
			continue
		}
		for _, m := range e.Class.Methods {
			others := unmodelledAdvice(ix, m)
			around := ix.Find(m.Annotations, annAround)
			if around == nil && len(others) == 0 {
				continue
			}
			where := strings.ReplaceAll(name, "/", ".") + "." + m.Name + m.Descriptor
			if m.Name == "<init>" || m.Name == "<clinit>" || m.Access&classfile.AccStatic != 0 || m.Access&classfile.AccPublic == 0 || m.Access&(classfile.AccSynthetic|classfile.AccBridge) != 0 {
				problems = append(problems, where+": advice on a method that is not a public instance method was not recorded")
				continue
			}
			if len(others) > 0 {
				problems = append(problems, where+": "+strings.Join(others, ", ")+" is not implemented")
			}
			if around == nil {
				continue
			}
			param, refused, ok := gen.ParseAroundPointcut(around.Attrs.String("value"))
			if !ok {
				problems = append(problems, where+": "+refused)
				continue
			}
			annType, why := annotationParam(ix, m, param)
			if why != "" {
				problems = append(problems, where+": "+why)
				continue
			}
			out = append(out, gen.AroundAdvice{
				Aspect:  name,
				Method:  m.Name + m.Descriptor,
				Param:   param,
				AnnType: annType,
			})
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("stage 5: %s", strings.Join(problems, "; "))
	}
	return out, nil
}

func unmodelledAdvice(ix *spring.Index, m *classfile.Member) []string {
	var out []string
	for _, pair := range []struct{ ann, label string }{
		{annBefore, "@Before"},
		{annAfter, "@After"},
		{annAfterReturning, "@AfterReturning"},
		{annAfterThrowing, "@AfterThrowing"},
	} {
		if ix.Has(m.Annotations, pair.ann) {
			out = append(out, pair.label)
		}
	}
	return out
}

// annotationParam is the annotation type the pointcut's parameter
// names. When the class was compiled with parameter names, that name
// is used. Otherwise the single annotation-typed parameter is used,
// and any other count is refused: which parameter the pointcut bound
// was not recorded.
func annotationParam(ix *spring.Index, m *classfile.Member, param string) (string, string) {
	params, _ := classfile.SplitDescriptor(m.Descriptor)
	if len(m.ParamNames) == len(params) && len(params) > 0 {
		for i, n := range m.ParamNames {
			if n != param {
				continue
			}
			if typ, ok := annotationType(ix, params[i]); ok {
				return typ, ""
			}
			return "", "pointcut parameter " + param + " is not an annotation type"
		}
		return "", "pointcut parameter " + param + " is not a parameter of " + m.Name
	}
	var found string
	n := 0
	for _, d := range params {
		typ, ok := annotationType(ix, d)
		if !ok {
			continue
		}
		found = typ
		n++
	}
	if n != 1 {
		return "", fmt.Sprintf("%s: parameter names were not recorded and %d annotation parameters were found", m.Name, n)
	}
	return found, ""
}

func annotationType(ix *spring.Index, desc string) (string, bool) {
	if len(desc) < 3 || desc[0] != 'L' || desc[len(desc)-1] != ';' {
		return "", false
	}
	name := desc[1 : len(desc)-1]
	e, ok := ix.App.Classes[name]
	if !ok || e.Class == nil || e.Class.Access&classfile.AccAnnotation == 0 {
		return "", false
	}
	return name, true
}
