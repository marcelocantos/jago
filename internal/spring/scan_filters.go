// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
)

const (
	scanProvider        = "org/springframework/context/annotation/ClassPathScanningCandidateComponentProvider"
	annotationFilter    = "org/springframework/core/type/filter/AnnotationTypeFilter"
	typeExcludeFilter   = "org/springframework/boot/context/TypeExcludeFilter"
	autoExcludeFilter   = "org/springframework/boot/autoconfigure/AutoConfigurationExcludeFilter"
	autoImportsResource = "META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports"
)

type scanAnnotation struct {
	name string
	meta bool
}

type scanFilters struct {
	include, exclude   []scanAnnotation
	autoConfigurations map[string]bool // non-nil when Boot's filter is active
	typeExclude        bool
}

func (ix *Index) matchesScanAnnotation(c *classfile.Class, filter scanAnnotation) bool {
	if filter.meta {
		return ix.Has(c.Annotations, filter.name)
	}
	return hasDirectAnnotation(c, filter.name)
}

func (ix *Index) scanIncludes(c *classfile.Class, f scanFilters) bool {
	if f.autoConfigurations != nil && ix.Has(c.Annotations, "org/springframework/context/annotation/Configuration") &&
		(f.autoConfigurations[c.Name] || ix.Has(c.Annotations, annAutoConfiguration)) {
		return false
	}
	for _, exclude := range f.exclude {
		if ix.matchesScanAnnotation(c, exclude) {
			return false
		}
	}
	for _, include := range f.include {
		if ix.matchesScanAnnotation(c, include) {
			return true
		}
	}
	return false
}

// readScanFilters models only filter declarations that can be evaluated
// from the archive. An unfamiliar filter invalidates the whole scan.
func (ix *Index) readScanFilters(scan *classfile.Annotation, defaults func() ([]scanAnnotation, error)) (scanFilters, error) {
	var out scanFilters
	if !ix.App.UniqueOrdinaryClass(annScan) || !ix.App.UniqueOrdinaryClass(annScan+"$Filter") {
		return out, fmt.Errorf("@ComponentScan filter definitions are missing or ambiguous")
	}
	m := directAttrs(scan)
	ix.fillDefaults(m)
	for _, attr := range ix.App.Classes[annScan].Class.Methods {
		switch attr.Name {
		case "value", "basePackages", "basePackageClasses", "useDefaultFilters", "includeFilters", "excludeFilters",
			"resourcePattern", "nameGenerator", "scopeResolver", "scopedProxy", "lazyInit":
		default:
			return out, fmt.Errorf("unsupported @ComponentScan setting %s", attr.Name)
		}
	}
	for _, opt := range []struct {
		name  string
		value any
	}{
		{"resourcePattern", "**/*.class"},
		{"nameGenerator", ClassValue{Name: "org/springframework/beans/factory/support/BeanNameGenerator"}},
		{"scopeResolver", ClassValue{Name: "org/springframework/context/annotation/AnnotationScopeMetadataResolver"}},
		{"scopedProxy", EnumValue{Type: "org/springframework/context/annotation/ScopedProxyMode", Name: "DEFAULT"}},
		{"lazyInit", false},
	} {
		if m.Attrs[opt.name] != opt.value {
			return out, fmt.Errorf("unsupported @ComponentScan %s %v", opt.name, m.Attrs[opt.name])
		}
	}
	useDefault, ok := m.Attrs["useDefaultFilters"].(bool)
	if !ok {
		return out, fmt.Errorf("@ComponentScan has no readable useDefaultFilters setting")
	}
	if useDefault {
		var err error
		out.include, err = defaults()
		if err != nil {
			return out, err
		}
	}
	for _, attr := range []string{"includeFilters", "excludeFilters"} {
		filters, ok := m.Attrs[attr].([]any)
		if !ok {
			return out, fmt.Errorf("@ComponentScan has unreadable %s", attr)
		}
		for _, value := range filters {
			filter, ok := value.(*Merged)
			if !ok || filter.Type != annScan+"$Filter" {
				return out, fmt.Errorf("@ComponentScan has an unrecognized %s entry", attr)
			}
			ix.fillDefaults(filter)
			kind, _ := filter.Attrs["type"].(EnumValue)
			classes := filter.Attrs.Classes("classes")
			alias := filter.Attrs.Classes("value")
			if len(classes) != 0 && len(alias) != 0 {
				return out, fmt.Errorf("@ComponentScan %s uses both filter aliases %v and %v", attr, classes, alias)
			}
			classes = append(classes, alias...)
			patterns := filter.Attrs.Strings("pattern")
			if kind.Type == "org/springframework/context/annotation/FilterType" && len(classes) != 0 && len(patterns) == 0 {
				switch kind.Name {
				case "ANNOTATION":
					for _, name := range classes {
						if err := ix.checkScanAnnotation(name); err != nil {
							return out, err
						}
						a := scanAnnotation{name: name, meta: true}
						if attr == "includeFilters" {
							out.include = append(out.include, a)
						} else {
							out.exclude = append(out.exclude, a)
						}
					}
					continue
				case "CUSTOM":
					if attr == "excludeFilters" && len(classes) == 1 && ix.standardBootFilter(classes[0]) {
						switch classes[0] {
						case typeExcludeFilter:
							out.typeExclude = true
							continue
						case autoExcludeFilter:
							out.autoConfigurations = ix.scanAutoConfigurations()
							continue
						}
					}
				}
			}
			return out, fmt.Errorf("unsupported @ComponentScan %s %s classes %v patterns %v", attr, kind.Name, classes, patterns)
		}
	}
	return out, nil
}

func (ix *Index) standardBootFilter(name string) bool {
	e := ix.App.Classes[name]
	if e == nil || e.Origin == appjar.OriginApp || !ix.App.UniqueOrdinaryClass(name) || e.Class.Super != "java/lang/Object" {
		return false
	}
	// The custom filters have executable implementations. Bind the model
	// to their understood bodies, independent of the name of the jar.
	// These normalized digests come from Boot 3.5.16 and 4.2.0. Both
	// use the same match rule; 4.2 relocated the imports loader.
	var methods map[string]string
	switch name {
	case typeExcludeFilter:
		methods = map[string]string{
			"<init>":         "55f8846fe7cc6efd1df097be539f513747e33bc3fe8809fe68ba22de9d2f819c",
			"setBeanFactory": "4a8ea696378998e2766a3352eeddbb5596bde71a3f221cc4c1235e5295baf484",
			"match":          "a3fbd9c8de30e178d269ce739f9d38e5ae9af8d5ec8b2a70aa780d0528f78434",
			"getDelegates":   "0d0df1d6470f26e70e9c8de7713adb03e1dd3faf2d81fadf5764402c4165c7ea",
			"equals":         "c51d7db5cf26074b49e3b40e4f64a3358c8fdc75079625976f1264ec0051f39d",
			"hashCode":       "d320fd0d5bede0b1b8649589aeeb1052d0b73c6e1c98b60bf7af45557a072626",
		}
	case autoExcludeFilter:
		methods = map[string]string{
			"<init>":                "55f8846fe7cc6efd1df097be539f513747e33bc3fe8809fe68ba22de9d2f819c",
			"setBeanClassLoader":    "105b3f0f51e4cd838fb0722f0ba411c2e11d33f6b9e83a887558692443232d82",
			"match":                 "465fc9e93e39fd9f80601269ab076e98cfe19574d14d201420ff51c69571275d",
			"isConfiguration":       "393fe34f75f3fd7ba6dcc34cf96c3111731e8893c035b307a7ca181994883d4d",
			"isAutoConfiguration":   "18c5c72996cd64a09d725fb4c27aeb999be46cc0c0f59507169f1d374f8b0dcd",
			"getAutoConfigurations": "10e3d47e8e083bb6e436bef6e4bf2677024f4e73bc533afd74ac88f452f76dd4 99d31e9eeb86aad2d2c413d59025f839b6aa6727ee8374cbf251351a92c41abb",
		}
	default:
		return false
	}
	for _, m := range e.Class.Methods {
		if m.Code == nil || m.Code.Err != nil || !strings.Contains(" "+methods[m.Name]+" ", fmt.Sprintf(" %x ", m.Code.Digest)) {
			return false
		}
		delete(methods, m.Name)
	}
	return len(methods) == 0
}

func (ix *Index) scanAutoConfigurations() map[string]bool {
	out := map[string]bool{}
	add := func(data []byte) {
		for _, registration := range metadataProviders(autoImportsResource, data) {
			out[strings.ReplaceAll(registration.provider, ".", "/")] = true
		}
	}
	add(ix.App.Resources[autoImportsResource])
	for _, resource := range ix.App.LibMeta[autoImportsResource] {
		add(resource.Data)
	}
	return out
}

func (ix *Index) checkScanAnnotation(name string) error {
	e := ix.App.Classes[name]
	if e == nil || !ix.App.UniqueOrdinaryClass(name) || e.Class.Access&classfile.AccAnnotation == 0 {
		return fmt.Errorf("unknown component scan annotation %s", name)
	}
	if hasDirectAnnotation(e.Class, "java/lang/annotation/Inherited") {
		return fmt.Errorf("component scan annotation %s uses an inherited filter", name)
	}
	return nil
}

// defaultScanFilters recognizes Spring's straight-line additions to
// includeFilters and its optional ClassNotFoundException-guarded additions.
// Every instruction and catch range must fit those shapes. Annotation names
// come from the method operands, never from a version-to-stereotype table.
func (ix *Index) defaultScanFilters() ([]scanAnnotation, error) {
	owner := ix.App.Classes[scanProvider]
	if owner == nil || owner.Origin == appjar.OriginApp || !ix.App.UniqueOrdinaryClass(scanProvider) {
		return nil, fmt.Errorf("%s.registerDefaultFilters is missing or ambiguous", scanProvider)
	}
	body, handlers, err := classfile.InspectMethod(owner.Raw, "registerDefaultFilters", "()V")
	if err != nil {
		return nil, fmt.Errorf("%s.registerDefaultFilters: %w", scanProvider, err)
	}
	const (
		aload0  = 0x2a
		aload1  = 0x2b
		astore1 = 0x4c
		astore2 = 0x4d
		dup     = 0x59
		pop     = 0x57
		iconst0 = 0x03
		jump    = 0xa7
		ret     = 0xb1
	)
	const listAdd = "java/util/List.add(Ljava/lang/Object;)Z"
	const filterField = scanProvider + ".includeFiltersLjava/util/List;"
	shape := func(code []classfile.Instruction, ops ...uint8) bool {
		if len(code) < len(ops) {
			return false
		}
		for i, op := range ops {
			if code[i].Op != op {
				return false
			}
		}
		return true
	}
	var filters []scanAnnotation
	for shape(body, aload0, classfile.OpGetfield, classfile.OpNew, dup, classfile.OpLdc, classfile.OpInvokespecial, classfile.OpInvokeinterface, pop) {
		typ, ok := body[4].Const.(classfile.ClassConst)
		if !ok || body[1].Member.String() != filterField || body[2].Class != annotationFilter ||
			body[5].Member.String() != annotationFilter+".<init>(Ljava/lang/Class;)V" || body[6].Member.String() != listAdd {
			break
		}
		if err := ix.checkScanAnnotation(typ.Name); err != nil {
			return nil, err
		}
		filters = append(filters, scanAnnotation{name: typ.Name, meta: true})
		body = body[8:]
	}
	loadedClassLoader := shape(body, classfile.OpLdc, classfile.OpInvokevirtual, astore1) && body[0].Const == (classfile.ClassConst{Name: scanProvider}) &&
		body[1].Member.String() == "java/lang/Class.getClassLoader()Ljava/lang/ClassLoader;"
	if loadedClassLoader {
		body = body[3:]
	}
	for loadedClassLoader && len(handlers) != 0 && shape(body, aload0, classfile.OpGetfield, classfile.OpNew, dup, classfile.OpLdc, aload1,
		classfile.OpInvokestatic, iconst0, classfile.OpInvokespecial, classfile.OpInvokeinterface, pop,
		aload0, classfile.OpGetfield, classfile.OpLdc, classfile.OpInvokeinterface, jump, astore2) && len(body) > 17 {
		name, ok := body[4].Const.(string)
		h := handlers[0]
		if !ok || body[1].Member.String() != filterField || body[2].Class != annotationFilter ||
			body[6].Member.String() != "org/springframework/util/ClassUtils.forName(Ljava/lang/String;Ljava/lang/ClassLoader;)Ljava/lang/Class;" ||
			body[8].Member.String() != annotationFilter+".<init>(Ljava/lang/Class;Z)V" || body[9].Member.String() != listAdd ||
			body[12].Member.String() != scanProvider+".loggerLorg/apache/commons/logging/Log;" ||
			body[14].Member.String() != "org/apache/commons/logging/Log.trace(Ljava/lang/Object;)V" ||
			h.Type != "java/lang/ClassNotFoundException" || h.Start != body[0].PC || h.End != body[15].PC ||
			h.Target != body[16].PC || body[15].Target != body[17].PC {
			break
		}
		name = strings.ReplaceAll(name, ".", "/")
		if ix.App.Classes[name] != nil {
			if err := ix.checkScanAnnotation(name); err != nil {
				return nil, err
			}
			filters = append(filters, scanAnnotation{name: name})
		}
		body, handlers = body[17:], handlers[1:]
	}
	if len(handlers) != 0 || len(body) != 1 || body[0].Op != ret {
		for _, i := range body {
			if i.Class != "" && i.Class != annotationFilter {
				return nil, fmt.Errorf("unsupported default component scan filter %s in %s.registerDefaultFilters", i.Class, scanProvider)
			}
			if c, ok := i.Const.(classfile.ClassConst); ok && c.Name != scanProvider {
				return nil, fmt.Errorf("unsupported default component scan annotation %s in %s.registerDefaultFilters", c.Name, scanProvider)
			}
			if name, ok := i.Const.(string); ok && strings.Contains(name, ".") && !strings.ContainsRune(name, ' ') {
				return nil, fmt.Errorf("unsupported default component scan annotation %s in %s.registerDefaultFilters", name, scanProvider)
			}
		}
		return nil, fmt.Errorf("unsupported bytecode in %s.registerDefaultFilters", scanProvider)
	}
	return filters, nil
}
