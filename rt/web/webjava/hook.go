// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package webjava

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
)

// Registration is how a servlet filter is registered with the
// container (Boot's FilterRegistrationBean): the dispatcher types it
// runs for, its order among the filters, the URL patterns it is mapped
// to. A nil Registration is a filter registered with Boot's defaults:
// order 0 (the filters keep the order they are given in), "/*", and the
// dispatcher types of AbstractFilterRegistrationBean when none is
// selected: REQUEST for a filter, every type for a filter that extends
// OncePerRequestFilter (which then decides for itself, by
// shouldNotFilterErrorDispatch and shouldNotFilterAsyncDispatch, whether
// to run on an error or an async dispatch).
type Registration struct {
	// Order is FilterRegistrationBean.getOrder: lower runs first, and
	// equal orders keep the order the filters were given in.
	Order int32
	// DispatcherTypes are the dispatcher types the filter is mapped
	// for ("REQUEST", "ERROR", "FORWARD", "INCLUDE", "ASYNC"); empty
	// means what Boot does when none is selected: REQUEST, or every type
	// for a filter that extends OncePerRequestFilter
	// (AbstractFilterRegistrationBean.configure). Boot's registration of
	// springSecurityFilterChain names its types (RegistrationOf).
	DispatcherTypes []string
	// URLPatterns are servlet URL patterns (Servlet 6 section 12.2):
	// "/*", "/a/b/*", "*.ext", "/exact", "/" and "" (the root); empty
	// means "/*".
	URLPatterns []string
}

// RegistrationOf is the registration rt/security returns for its
// filter chain proxy (spring.security.filter.order and
// dispatcher-types), with the URL patterns Boot maps it to ("/*").
func RegistrationOf(r *security.FilterRegistration, urlPatterns ...string) *Registration {
	if r == nil {
		return nil
	}
	return &Registration{Order: r.Order, DispatcherTypes: append([]string{}, r.DispatcherTypes...), URLPatterns: urlPatterns}
}

// Registered is a servlet filter with its registration.
type Registered struct {
	Filter       security.Filter
	Registration *Registration
}

// oncePerRequest is a filter that extends OncePerRequestFilter in the
// application (the embedded security.OncePerRequestFilter gives it the
// cast).
type oncePerRequest interface {
	As_OncePerRequestFilter() *security.OncePerRequestFilter
}

// HookRegistered runs servlet filters in front of rt/web's dispatcher
// as the container would: in registration order, each for the
// dispatcher types and URL patterns it is registered for. A
// registration it cannot represent is an error naming it: an unknown
// dispatcher type, a URL pattern that is not a servlet mapping. The
// request and response the last filter passes on reach the dispatcher,
// and the controller (Request, Response).
func HookRegistered(regs ...Registered) (web.FilterHook, error) {
	type entry struct {
		filter security.Filter
		order  int32
		types  map[string]bool
		urls   []string
	}
	entries := make([]entry, len(regs))
	for i, r := range regs {
		e := entry{filter: r.Filter}
		if _, once := r.Filter.(oncePerRequest); !once {
			// Boot's default for a filter with no dispatcher types selected.
			e.types = map[string]bool{web.DispatchRequest: true}
		}
		if reg := r.Registration; reg != nil {
			if err := reg.Validate(); err != nil {
				return nil, err
			}
			e.order = reg.Order
			if len(reg.DispatcherTypes) > 0 {
				// Selected: exactly these, whatever the filter's class.
				e.types = map[string]bool{}
				for _, t := range reg.DispatcherTypes {
					e.types[dispatcherName(t)] = true
				}
			}
			e.urls = reg.URLPatterns
		}
		entries[i] = e
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
	return func(th any, rq *web.ServletRequest, rs *web.ServletResponse, next func(request, response any)) {
		thread := th.(*java.Thread)
		dispatch, path := rq.GetDispatcherType(), rq.GetServletPath()
		var run func(i int, q security.HttpServletRequest, s security.HttpServletResponse)
		run = func(i int, q security.HttpServletRequest, s security.HttpServletResponse) {
			for i < len(entries) {
				e := entries[i]
				if (e.types == nil || e.types[dispatch]) && matchesAny(e.urls, path) {
					break
				}
				i++
			}
			if i == len(entries) {
				// The dispatcher is handed the wrappers, not the adapters
				// that make rt/web's own objects satisfy rt/security's.
				var in, out any = q, s
				if r, ok := q.(request); ok {
					in = r.ServletRequest
				}
				if r, ok := s.(response); ok {
					out = r.ServletResponse
				}
				next(in, out)
				return
			}
			entries[i].filter.DoFilter(thread, q, s, security.FilterChainFunc(func(_ *java.Thread, q security.HttpServletRequest, s security.HttpServletResponse) {
				run(i+1, q, s)
			}))
		}
		run(0, request{rq}, response{rs})
	}, nil
}

// Validate reports why the registration cannot be run: a dispatcher
// type the container does not have, or a URL pattern that is not a
// servlet mapping. HookRegistered refuses with the same error, so a
// caller that has decided a registration (rather than run it) can ask
// first.
func (r *Registration) Validate() error {
	for _, t := range r.DispatcherTypes {
		switch dispatcherName(t) {
		case web.DispatchRequest, web.DispatchError, "FORWARD", "INCLUDE", "ASYNC":
		default:
			return fmt.Errorf("webjava: not implemented: the dispatcher type %q of a filter registration", t)
		}
	}
	for _, p := range r.URLPatterns {
		if err := checkURLPattern(p); err != nil {
			return err
		}
	}
	return nil
}

func dispatcherName(t string) string { return strings.ToUpper(strings.ReplaceAll(t, "-", "_")) }

// checkURLPattern accepts what Servlet 6 allows as a mapping.
func checkURLPattern(p string) error {
	switch {
	case p == "", p == "/", p == "/*":
		return nil
	case strings.HasPrefix(p, "*.") && !strings.ContainsAny(p[2:], "/*"):
		return nil
	case strings.HasPrefix(p, "/") && !strings.Contains(strings.TrimSuffix(p, "/*"), "*"):
		return nil
	}
	return fmt.Errorf("webjava: not implemented: the URL pattern %q of a filter registration is not a servlet mapping", p)
}

// matchesAny reports whether the servlet path is mapped by one of the
// patterns; no patterns map everything ("/*").
func matchesAny(patterns []string, path string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		if matchURLPattern(p, path) {
			return true
		}
	}
	return false
}

// matchURLPattern is the servlet container's matching of a path
// against one URL pattern of a filter mapping (a filter is mapped to
// every path a pattern selects; the default-servlet pattern "/" selects
// every path no other servlet takes, which for a Spring Boot
// application is all of them).
func matchURLPattern(pattern, path string) bool {
	switch {
	case pattern == "/*" || pattern == "/":
		return true
	case pattern == "":
		return path == "/" || path == ""
	case strings.HasPrefix(pattern, "*."):
		i := strings.LastIndexByte(path, '/')
		last := path[i+1:]
		j := strings.LastIndexByte(last, '.')
		return j >= 0 && last[j:] == pattern[1:]
	case strings.HasSuffix(pattern, "/*"):
		prefix := strings.TrimSuffix(pattern, "/*")
		return path == prefix || strings.HasPrefix(path, prefix+"/")
	}
	return path == pattern
}
