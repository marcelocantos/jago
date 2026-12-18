// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// FilterRegistration is a Boot FilterRegistrationBean that a bean
// method builds around a filter it allocates, as far as the method's
// own instructions decide it: the order, the URL patterns and the
// dispatcher types it ends with. It is the registration rt/web runs
// (Web), so a method is decided only when that model can represent
// what the method says. Everything else is a refusal that names the
// call or the value.
type FilterRegistration struct {
	// Class and Method are the bean method.
	Class, Method string
	// Filter is the filter class the method allocates.
	Filter string
	// OncePerRequest is whether that filter extends OncePerRequestFilter,
	// which Boot registers for every dispatcher type when none is set.
	OncePerRequest bool
	// Order is setOrder's value when OrderSet; otherwise the wrapper's
	// default, Ordered.LOWEST_PRECEDENCE.
	Order    int32
	OrderSet bool
	// URLPatterns are the servlet patterns, in the order the wrapper
	// holds them (a set: setUrlPatterns replaces, addUrlPatterns adds
	// what is not there). Empty means "/*".
	URLPatterns []string
	// DispatcherTypes are the selected types; nil means Boot's default
	// for the filter.
	DispatcherTypes []string
}

const (
	filterIface        = "jakarta/servlet/Filter"
	dispatcherTypeName = "jakarta/servlet/DispatcherType"
	oncePerRequest     = "org/springframework/web/filter/OncePerRequestFilter"
)

// EffectiveOrder is FilterRegistrationBean.getOrder.
func (r *FilterRegistration) EffectiveOrder() int32 {
	if r.OrderSet {
		return r.Order
	}
	return math.MaxInt32
}

// Types are the dispatcher types the filter is registered for.
func (r *FilterRegistration) Types() []string {
	switch {
	case r.DispatcherTypes != nil:
		return r.DispatcherTypes
	case r.OncePerRequest:
		return []string{"REQUEST", "FORWARD", "INCLUDE", "ERROR", "ASYNC"}
	}
	return []string{"REQUEST"}
}

// Web is the registration rt/web runs.
func (r *FilterRegistration) Web() *webjava.Registration {
	return &webjava.Registration{Order: r.EffectiveOrder(), DispatcherTypes: slices.Clone(r.DispatcherTypes), URLPatterns: slices.Clone(r.URLPatterns)}
}

// MayRun reports whether the filter may run while the operation at this
// path is served. A filter registered for REQUEST alone runs for the
// request's own path, which the patterns select; any other type (the
// error dispatch after a failure, a forward, an include, an async
// dispatch) can follow any request, so the filter belongs to every
// operation.
func (r *FilterRegistration) MayRun(opPath string) bool {
	if types := r.Types(); len(types) != 1 || types[0] != "REQUEST" {
		return true
	}
	if len(r.URLPatterns) == 0 {
		return true
	}
	return slices.ContainsFunc(r.URLPatterns, func(p string) bool { return servletPatternMayMatch(p, opPath) })
}

// servletPatternMayMatch is whether some request the Spring mapping
// accepts is selected by the servlet pattern (Servlet 6 section 12.2):
// it errs toward true.
func servletPatternMayMatch(pattern, opPath string) bool {
	if pattern == "/*" || pattern == "/" {
		return true
	}
	segs := splitPath(opPath)
	open := func(s string) bool { return s == "**" || strings.HasPrefix(s, "{*") }
	segMay := func(lit, seg string) bool { return strings.ContainsAny(seg, "{*?$") || lit == seg }
	switch {
	case pattern == "":
		return len(segs) == 0 || slices.ContainsFunc(segs, open)
	case strings.HasPrefix(pattern, "*."):
		if len(segs) == 0 {
			return false
		}
		last := segs[len(segs)-1]
		return strings.ContainsAny(last, "{*?$") || strings.HasSuffix(last, pattern[1:])
	case strings.HasSuffix(pattern, "/*"):
		prefix := splitPath(strings.TrimSuffix(pattern, "/*"))
		for i, lit := range prefix {
			if i >= len(segs) {
				return false
			}
			if open(segs[i]) {
				return true
			}
			if !segMay(lit, segs[i]) {
				return false
			}
		}
		return true
	}
	exact := splitPath(pattern)
	for i, lit := range exact {
		if i >= len(segs) {
			return false
		}
		if open(segs[i]) {
			return true
		}
		if !segMay(lit, segs[i]) {
			return false
		}
	}
	return len(segs) == len(exact) || len(segs) > 0 && open(segs[len(exact)])
}

// splitPath splits on slashes outside braces: a variable's regular
// expression may contain one.
func splitPath(p string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i <= len(p); i++ {
		switch {
		case i == len(p) || p[i] == '/' && depth == 0:
			if seg := p[start:i]; seg != "" {
				out = append(out, seg)
			}
			start = i + 1
		case p[i] == '{':
			depth++
		case p[i] == '}' && depth > 0:
			depth--
		}
	}
	return out
}

// pureRegistrationHelpers are the JDK factories the setters' arguments
// are built with. Each is evaluated by the class-file reader when its
// arguments are known, and refused otherwise: a call whose result the
// model cannot read may run application code (iterator, equals,
// hashCode), so it is not a harmless helper.
var pureRegistrationHelpers = map[string][]string{
	"java/util/Arrays":      {"asList"},
	"java/util/List":        {"of"},
	"java/util/Set":         {"of"},
	"java/util/Collections": {"singletonList", "singleton", "emptyList", "emptySet"},
	"java/util/EnumSet":     {"of", "noneOf"},
}

var dispatcherTypes = []string{"REQUEST", "FORWARD", "INCLUDE", "ERROR", "ASYNC"}

// DecideFilterRegistration reads a bean method that returns a
// FilterRegistrationBean it allocates. wrapper is false when the method
// is not that shape (it gets the generic treatment); otherwise reg is
// the decided registration, or nil with the reason it is not decided.
// The setters are applied in code order, so a method with a jump or a
// handler that calls one is refused.
func DecideFilterRegistration(ix *Index, class string, m *classfile.Member) (reg *FilterRegistration, wrapper bool, refusal string) {
	if m.Code == nil || m.Code.Err != nil || !filterRegistrationType(m.Code.ReturnAllocation) {
		return nil, false, ""
	}
	if _, ret := classfile.SplitDescriptor(m.Descriptor); ret != "L"+m.Code.ReturnAllocation+";" {
		return nil, false, ""
	}
	reg, refusal = decideFilterRegistration(ix, class, m)
	return reg, true, refusal
}

func decideFilterRegistration(ix *Index, class string, m *classfile.Member) (*FilterRegistration, string) {
	alloc := m.Code.ReturnAllocation
	reg := &FilterRegistration{Class: class, Method: m.Name}
	refuse := func(format string, args ...any) (*FilterRegistration, string) {
		return nil, "FilterRegistrationBean " + fmt.Sprintf(format, args...)
	}
	var patterns []string
	constructors, setters := 0, 0
	// The filter's own constructor runs before the wrapper's, so the
	// wrapper's is read first.
	for _, ref := range m.Code.Refs {
		if ref.Member.Owner != alloc || ref.Member.Name != "<init>" {
			continue
		}
		constructors++
		if !strings.HasPrefix(ref.Member.Descriptor, "(L"+filterIface+";") || len(ref.Args) == 0 {
			return refuse("is built without a filter allocated in the method")
		}
		filter, ok := ref.Args[0].(classfile.NewObject)
		if !ok {
			return refuse("is built without a filter allocated in the method")
		}
		reg.Filter = filter.Class
		if servlets, ok := ref.Values[len(ref.Values)-1].(classfile.Array); len(ref.Values) > 1 && (!ok || len(servlets.Elems) != 0) {
			return refuse("is built for servlet registration beans: the model does not decide where it runs")
		}
	}
	if constructors != 1 {
		return refuse("is not built by exactly one constructor call")
	}
	for _, ref := range m.Code.Refs {
		if ref.Op == classfile.OpNew && filterRegistrationType(ref.Class) && ref.Class != alloc {
			return refuse("method also allocates a %s", ref.Class)
		}
		if ref.Op == classfile.OpPutstatic || ref.Op == classfile.OpPutfield {
			return refuse("method writes a field")
		}
		if !ref.IsInvoke() {
			continue
		}
		owner, name := ref.Member.Owner, ref.Member.Name
		bad := func(what string) (*FilterRegistration, string) {
			return refuse("%s takes %s the model cannot read (a parameter, a field, a call or a branch)", name, what)
		}
		switch {
		case owner == alloc && name == "<init>":
			// Read above.
		case name == "<init>" && owner == reg.Filter:
			// The filter's own constructor: its code is in the closure.
		case owner == alloc || abstractFilterRegistrationType(owner):
			recv, ok := ref.Recv.(classfile.NewObject)
			if !ok || recv.Class != alloc {
				return refuse("%s is called on a receiver the model cannot identify", name)
			}
			setters++
			switch name + ref.Member.Descriptor {
			case "setOrder(I)V":
				n, ok := ref.Args[0].(int32)
				if !ok {
					return bad("a value")
				}
				reg.Order, reg.OrderSet = n, true
			case "setUrlPatterns(Ljava/util/Collection;)V":
				list, ok := stringElems(ref.Values[0], "list", "set")
				if !ok {
					return bad("patterns")
				}
				patterns = nil
				for _, p := range list {
					if !slices.Contains(patterns, p) {
						patterns = append(patterns, p)
					}
				}
			case "addUrlPatterns([Ljava/lang/String;)V":
				list, ok := stringElems(ref.Values[0], "")
				if !ok {
					return bad("patterns")
				}
				for _, p := range list {
					if !slices.Contains(patterns, p) {
						patterns = append(patterns, p)
					}
				}
			case "setDispatcherTypes(Ljava/util/EnumSet;)V":
				if _, null := ref.Values[0].(classfile.Null); null {
					reg.DispatcherTypes = nil
					break
				}
				types, ok := dispatcherElems(ref.Values[0])
				if !ok {
					return bad("dispatcher types")
				}
				if len(types) == 0 {
					return refuse("setDispatcherTypes is given an empty set, whose meaning the model does not decide")
				}
				reg.DispatcherTypes = types
			case "setDispatcherTypes(Ljakarta/servlet/DispatcherType;[Ljakarta/servlet/DispatcherType;)V":
				types, ok := dispatcherElems(classfile.Array{Elems: []any{ref.Values[0]}})
				rest, ok2 := dispatcherElems(ref.Values[1])
				if !ok || !ok2 {
					return bad("dispatcher types")
				}
				reg.DispatcherTypes = nil
				for _, t := range append(types, rest...) {
					if !slices.Contains(reg.DispatcherTypes, t) {
						reg.DispatcherTypes = append(reg.DispatcherTypes, t)
					}
				}
			default:
				return refuse("calls %s, which the registration model does not decide", name)
			}
		case slices.Contains(pureRegistrationHelpers[owner], name):
			if slices.Contains(ref.Values, nil) {
				return refuse("method calls %s.%s with arguments the model cannot read", owner, name)
			}
		default:
			return refuse("method calls %s.%s, which the registration model does not decide", owner, name)
		}
	}
	if setters > 0 && m.Code.Branches {
		return refuse("setters run under control flow: the model applies them in code order")
	}
	reg.URLPatterns = patterns
	reg.OncePerRequest = ix != nil && ix.IsA(reg.Filter, oncePerRequest)
	if err := reg.Web().Validate(); err != nil {
		return refuse("registration cannot be run: %v", err)
	}
	return reg, ""
}

// stringElems reads a collection of strings (kinds, "" for an array).
func stringElems(v any, kinds ...string) ([]string, bool) {
	var elems []any
	switch c := v.(type) {
	case classfile.Collection:
		if !slices.Contains(kinds, c.Kind) {
			return nil, false
		}
		elems = c.Elems
	case classfile.Array:
		if !slices.Contains(kinds, "") {
			return nil, false
		}
		elems = c.Elems
	default:
		return nil, false
	}
	out := make([]string, len(elems))
	for i, e := range elems {
		s, ok := e.(string)
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

// dispatcherElems reads an EnumSet or array of DispatcherType constants.
func dispatcherElems(v any) ([]string, bool) {
	var elems []any
	switch c := v.(type) {
	case classfile.Collection:
		if c.Kind != "enumset" {
			return nil, false
		}
		elems = c.Elems
	case classfile.Array:
		elems = c.Elems
	default:
		return nil, false
	}
	var out []string
	for _, e := range elems {
		f, ok := e.(classfile.StaticField)
		if !ok || f.Owner != dispatcherTypeName || !slices.Contains(dispatcherTypes, f.Name) {
			return nil, false
		}
		if !slices.Contains(out, f.Name) {
			out = append(out, f.Name)
		}
	}
	return out, true
}
