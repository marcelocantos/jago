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
	app  *appjar.App
	base string
}

func (a ScanAttestation) Covers(app *appjar.App, name string) bool {
	return app != nil && a.app == app && (name == "" || underPackage(name, a.base))
}

// RegistrationAttestation binds the static registration to one archive
// and one operation. An unchecked declaration cannot issue it.
type RegistrationAttestation struct {
	app                 *appjar.App
	name, class, method string
}

func (a RegistrationAttestation) Covers(app *appjar.App, op Operation) bool {
	return app != nil && a.app == app && op.Kind == "http" &&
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
		if scan.Covers(ix.App, "") && !scan.Covers(ix.App, op.Class) {
			continue
		}
		operations = append(operations, AssessedOperation{op, scan.attestHTTP(ix, op)})
	}
	return operations
}

// attestHTTP attests an unconditional annotation-mapped handler on
// an independent component the supported scan owns.
func (a ScanAttestation) attestHTTP(ix *Index, op Operation) RegistrationAttestation {
	if op.Kind != "http" || !a.Covers(ix.App, op.Class) ||
		strings.Contains(op.Name, "${") || strings.Contains(op.Name, "#{") ||
		ix.Has(ix.ClassAnnotations(op.Class), annConditional) {
		return RegistrationAttestation{}
	}
	c := ix.App.Classes[op.Class].Class
	for _, inner := range c.InnerClasses {
		if inner.Inner == c.Name && (inner.Outer == "" || inner.Access&classfile.AccStatic == 0 ||
			ix.Has(ix.ClassAnnotations(inner.Outer), annConditional)) {
			return RegistrationAttestation{}
		}
	}
	if ix.Has(op.HandlerAnnotations(), annConditional) {
		return RegistrationAttestation{}
	}
	for _, ann := range c.Annotations {
		if ann.Visible && ix.Has([]*classfile.Annotation{ann}, AnnComponent) {
			return RegistrationAttestation{app: ix.App, name: op.Name, class: op.Class, method: op.Method}
		}
	}
	return RegistrationAttestation{}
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

	var problems []string
	for _, name := range ix.App.AppClasses() {
		if !underPackage(name, base) {
			continue
		}
		for _, class := range append([]string{name}, ix.Supers(name)...) {
			e := ix.App.Classes[class]
			if e == nil {
				continue // the discovery check covers unresolved supertypes
			}
			for _, a := range e.Class.Annotations {
				if !a.Visible {
					continue
				}
				if reason := ix.scanEffect(class, start, a, map[string]bool{}); reason != "" {
					problems = append(problems, class+": "+reason)
				}
			}
		}
	}
	for name, e := range ix.App.Classes {
		if e.Origin == appjar.OriginApp || !underPackage(name, base) {
			continue
		}
		if e.VersionDir != "" || len(ix.App.Variants[name]) != 0 {
			problems = append(problems, name+": component scan can see alternate class definitions")
		}
		// Dependency annotations and configuration in the scan can
		// contribute application entry points outside the archive.
		if anns := ix.ClassAnnotations(name); ix.Has(anns, AnnComponent) ||
			ix.Has(anns, AnnController) || ix.Has(anns, annScan) || ix.Has(anns, annImport) {
			problems = append(problems, name+": component in "+e.Origin+" inside the start class's scan")
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return ScanAttestation{}, slices.Compact(problems)
	}
	return ScanAttestation{app: ix.App, base: base}, nil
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
		if e.Resource != "" || e.VersionDir != "" || len(ix.App.Variants[name]) != 0 {
			problems = append(problems, name+" has no unique ordinary class definition")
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
