// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
)

const (
	annBoot            = "org/springframework/boot/autoconfigure/SpringBootApplication"
	annScan            = "org/springframework/context/annotation/ComponentScan"
	annScans           = "org/springframework/context/annotation/ComponentScans"
	annImportResource  = "org/springframework/context/annotation/ImportResource"
	annAutoImport      = "org/springframework/boot/autoconfigure/ImportAutoConfiguration"
	annFeign           = "org/springframework/cloud/openfeign/EnableFeignClients"
	feignConfiguration = "org/springframework/cloud/openfeign/FeignAutoConfiguration"
)

// ScanAttestation binds the supported scan to the archive it was checked
// against. A failed assessment supplies only diagnostic candidates.
type ScanAttestation struct {
	app      *appjar.App
	classes  map[string]bool
	beans    map[string]bool
	explicit map[string]bool
	// inactive are classes the scan finds and the wiring table decides are
	// not registered (a condition that is false under the packaged
	// configuration). They are in the scan's scope and are not beans.
	inactive        map[string]bool
	propertySources []string
}

func (a ScanAttestation) Covers(app *appjar.App, name string) bool {
	return app != nil && a.app == app && (name == "" || a.classes[name])
}

// Registers reports whether the supported scan or an explicit import
// registers this class. Covers also includes non-beans in the scan scope.
func (a ScanAttestation) Registers(app *appjar.App, name string) bool {
	return a.Covers(app, name) && a.beans[name]
}

// Inactive reports whether a class's own conditions decide Spring does not
// register it.
func (a ScanAttestation) Inactive(app *appjar.App, name string) bool {
	return app != nil && a.app == app && a.inactive[name]
}

// PropertySources lists packaged resources in supported @PropertySource
// declarations. The scan establishes registration, not Go-side binding.
func (a ScanAttestation) PropertySources() []string { return a.propertySources }

// RegistrationAttestation binds the static registration to one archive
// and one operation. An unchecked declaration cannot issue it.
type RegistrationAttestation struct {
	app                 *appjar.App
	name, class, method string
}

func (a RegistrationAttestation) Covers(app *appjar.App, op Operation) bool {
	return app != nil && a.app == app && (op.Kind == "http" || op.Kind == "activity" || op.Kind == "workflow" || IsKafkaOperation(op)) &&
		a.name == op.Name && a.class == op.Class && a.method == op.Method
}

// AssessedOperation pairs a discovered operation with any registration
// proof the supported scan can issue for it.
type AssessedOperation struct {
	Operation    Operation
	Registration RegistrationAttestation
}

func (ix *Index) AssessmentOperations(scan ScanAttestation) []AssessedOperation {
	var operations []AssessedOperation
	for _, op := range ix.Operations() {
		if scan.Inactive(ix.App, op.Class) {
			continue
		}
		if scan.Covers(ix.App, "") && (!scan.Covers(ix.App, op.Class) || op.Kind == "http" && !scan.Registers(ix.App, op.Class)) {
			continue
		}
		reg := scan.attestHTTP(ix, op)
		if IsKafkaOperation(op) {
			reg = scan.attestKafka(ix, op)
		}
		operations = append(operations, AssessedOperation{op, reg})
	}
	return append(operations, ix.temporalCandidates(scan)...)
}

// attestHTTP attests an unconditional annotation-mapped handler on
// an independent component the supported scan owns.
func (a ScanAttestation) attestHTTP(ix *Index, op Operation) RegistrationAttestation {
	if op.Kind != "http" || !a.Registers(ix.App, op.Class) ||
		strings.Contains(op.Name, "${") || strings.Contains(op.Name, "#{") ||
		ix.ClassCondition(op.Class).Outcome != ConditionActive {
		return RegistrationAttestation{}
	}
	c := ix.App.Classes[op.Class].Class
	for _, inner := range c.InnerClasses {
		if inner.Inner == c.Name && (inner.Outer == "" || inner.Access&classfile.AccStatic == 0 ||
			ix.ClassCondition(inner.Outer).Outcome != ConditionActive) {
			return RegistrationAttestation{}
		}
	}
	if ix.Has(op.HandlerAnnotations(), annConditional) {
		return RegistrationAttestation{}
	}
	return RegistrationAttestation{app: ix.App, name: op.Name, class: op.Class, method: op.Method}
}

func underPackage(class, base string) bool {
	return strings.HasPrefix(class, base+"/")
}

// AssessScan certifies the default @SpringBootApplication component scan.
// Other registration arrangements need actual Spring configuration
// evidence. On failure the caller can still show raw declaration candidates.
func (ix *Index) AssessScan(start string) (ScanAttestation, []string) {
	entry := ix.App.Classes[start]
	separator := strings.LastIndexByte(start, '/')
	if entry == nil || entry.Origin != appjar.OriginApp || separator < 1 {
		return ScanAttestation{}, []string{"the start class must be an application class in a named package"}
	}
	base := start[:separator]
	boot, bootCount := false, 0
	for _, a := range entry.Class.Annotations {
		if a.TypeName() == annBoot && a.Visible {
			bootCount++
			boot = len(a.Elements) == 0
		}
	}
	if bootCount != 1 || !boot {
		return ScanAttestation{}, []string{"the start class must declare one @SpringBootApplication with default scan settings"}
	}
	if ix.Has(ix.ClassAnnotations(start), "org/springframework/context/annotation/Conditional") {
		return ScanAttestation{}, []string{"the start class's component scan is conditional"}
	}

	return ix.assessScanGraph(start, base)
}

// scanEffect inspects the annotation graph for mechanisms that change
// which components Spring finds. The known imports below register
// specific framework facilities, without adding a controller scan.
func (ix *Index) scanEffect(class, start string, a *classfile.Annotation, seen map[string]bool) string {
	name := a.TypeName()
	if seen[name] || classfile.IsPlatformType(name) {
		return ""
	}
	seen[name] = true
	switch name {
	case annBoot:
		if class == start {
			return ""
		}
		return "another @SpringBootApplication is inside the component scan"
	case annScan, annScans, annImport, annImportResource,
		"org/springframework/context/annotation/PropertySource",
		"org/springframework/context/annotation/PropertySources":
		return "unsupported component registration via @" + name[strings.LastIndexByte(name, '/')+1:]
	case annAutoImport:
		attrs := directAttrs(a).Attrs
		for _, attr := range []string{"value", "classes"} {
			if len(attrs) == 1 && slices.Equal(attrs.Classes(attr), []string{feignConfiguration}) {
				return ""
			}
		}
		return "unsupported @ImportAutoConfiguration"
	case annFeign, "org/springframework/context/annotation/ImportRuntimeHints",
		"org/springframework/scheduling/annotation/EnableScheduling",
		"org/springframework/scheduling/annotation/EnableAsync",
		"org/springframework/cache/annotation/EnableCaching",
		"org/springframework/transaction/annotation/EnableTransactionManagement",
		"org/springframework/boot/context/properties/EnableConfigurationProperties",
		"org/springframework/security/config/annotation/web/configuration/EnableWebSecurity",
		"org/springframework/security/config/annotation/method/configuration/EnableMethodSecurity":
		return ""
	}
	if e := ix.App.Classes[name]; e != nil {
		for _, meta := range e.Class.Annotations {
			if meta.Visible {
				if reason := ix.scanEffect("", start, meta, seen); reason != "" {
					return reason
				}
			}
		}
	}
	return ""
}

// DiscoveryAttestation covers the class hierarchy and runtime annotation
// definitions the static operation inventory depends on.
type DiscoveryAttestation struct {
	app *appjar.App
}

func (a DiscoveryAttestation) Covers(app *appjar.App) bool { return app != nil && a.app == app }

// AssessDiscovery resolves declarations that can change the operation
// inventory. The sweep's broader Missing list also includes optional
// library implementations and compile-only metadata. A missing name in
// that list is a discovery failure when reached by this declaration walk.
func (ix *Index) AssessDiscovery(scan ScanAttestation, missing []string) (DiscoveryAttestation, []string) {
	seen := map[string]bool{}
	absent := map[string]bool{}
	for _, name := range missing {
		absent[name] = true
	}
	var problems []string
	var visit func(string, string, bool)
	visit = func(name, from string, annotation bool) {
		if name == "" || classfile.IsPlatformType(name) || seen[name] {
			return
		}
		e := ix.App.Classes[name]
		if annotation && e == nil && optionalTransactionalCDIMetadata(name, from) {
			return
		}
		seen[name] = true
		if absent[name] || e == nil {
			problems = append(problems, fmt.Sprintf("%s needed by %s is missing", name, from))
			return
		}
		c := e.Class
		if annotation && c.Access&classfile.AccAnnotation == 0 {
			problems = append(problems, name+" used as an annotation but has no annotation definition")
			return
		}
		if issue := ix.App.ClassIssue(name); issue != "" {
			problems = append(problems, name+" has no ordinary class definition: "+issue)
		}
		visit(c.Super, name, false)
		for _, it := range c.Interfaces {
			visit(it, name, false)
		}
		for _, a := range c.Annotations {
			if a.Visible {
				visit(a.TypeName(), name, true)
			}
		}
		for _, m := range c.Methods {
			for _, a := range m.Annotations {
				if a.Visible {
					visit(a.TypeName(), name+"."+m.Name, true)
				}
			}
		}
	}
	for _, name := range ix.App.AppClasses() {
		if scan.Covers(ix.App, "") && !scan.Covers(ix.App, name) {
			continue
		}
		visit(name, "application discovery", false)
		if ix.Has(ix.controllerTypeAnnotations(name), AnnController) {
			methods := ix.declaredAndInherited(name)
			problems = append(problems, ix.httpHandlerMethods(name, methods).unresolved...)
			for _, method := range methods {
				for _, ref := range classfile.DescriptorClasses(method.Descriptor) {
					if absent[ref] || ix.App.Classes[ref] == nil && !classfile.IsPlatformType(ref) {
						problems = append(problems, ref+" needed by controller method "+name+"."+method.Name+" is missing")
					}
				}
			}
		}
	}
	if len(problems) != 0 {
		sort.Strings(problems)
		return DiscoveryAttestation{}, slices.Compact(problems)
	}
	return DiscoveryAttestation{app: ix.App}, nil
}

// Spring MVC sees the same handlers with or without these CDI markers on
// Jakarta Transactions' annotation declaration. Only those three edges
// are optional, and a present marker still goes through discovery.
func optionalTransactionalCDIMetadata(name, from string) bool {
	const transactional = "jakarta/transaction/Transactional"
	switch name {
	case "jakarta/interceptor/InterceptorBinding":
		return from == transactional
	case "jakarta/enterprise/util/Nonbinding":
		return from == transactional+".rollbackOn" || from == transactional+".dontRollbackOn"
	default:
		return false
	}
}
