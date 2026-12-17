// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
)

// AdviceMatches uses the OR selectors of Spring's HandlerTypePredicate.
// An unreadable hierarchy is conservative for the selectors that need it.
func (ix *Index) AdviceMatches(advice *Merged, controller string) (applies, uncertain bool) {
	attrs := advice.Attrs
	packages := append(attrs.Strings("value"), attrs.Strings("basePackages")...)
	markers := attrs.Classes("basePackageClasses")
	types := attrs.Classes("assignableTypes")
	annotations := attrs.Classes("annotations")
	for _, group := range [][]string{markers, types, annotations} {
		for _, name := range group {
			if ix.App.Classes[name] == nil && !classfile.IsPlatformType(name) {
				return true, true
			}
		}
	}
	for _, marker := range markers {
		if slash := strings.LastIndexByte(marker, '/'); slash >= 0 {
			packages = append(packages, strings.ReplaceAll(marker[:slash], "/", "."))
		}
	}
	hasPackages := false
	for _, pkg := range packages {
		if pkg = strings.TrimSpace(pkg); pkg != "" {
			hasPackages = true
			if strings.HasPrefix(controller, strings.ReplaceAll(strings.TrimSuffix(pkg, "."), ".", "/")+"/") {
				return true, false
			}
		}
	}
	for _, typ := range types {
		if ix.IsA(controller, typ) {
			return true, false
		}
	}
	if len(annotations) != 0 {
		declared := ix.controllerTypeAnnotations(controller)
		for _, ann := range annotations {
			if ix.Has(declared, ann) {
				return true, false
			}
		}
	}
	if len(types) != 0 || len(annotations) != 0 {
		for _, sup := range ix.Supers(controller) {
			if sup != "java/lang/Object" && ix.App.Classes[sup] == nil {
				return true, true
			}
		}
	}
	return !hasPackages && len(types) == 0 && len(annotations) == 0, false
}
