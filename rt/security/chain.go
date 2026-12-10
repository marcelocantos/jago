// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// NotImplementedError is the refusal of a DSL member, option or
// expression this pack does not implement. It is raised while a chain
// is being configured or built, so the service does not start: it
// never runs with weaker protection than the application asked for.
// It is not a Java throwable: no catch block of the application sees it.
type NotImplementedError struct {
	// Member names what was asked for, as Spring names it.
	Member string
}

func (e *NotImplementedError) Error() string {
	return "security: not implemented: " + e.Member
}

func refuse(member string) {
	panic(&NotImplementedError{Member: member})
}

// SecurityFilterChain is org.springframework.security.web.SecurityFilterChain.
type SecurityFilterChain interface {
	Matches(request HttpServletRequest) bool
	GetFilters() []Filter
}

// DefaultSecurityFilterChain is what HttpSecurity.build() returns.
type DefaultSecurityFilterChain struct {
	java.Object
	matcher RequestMatcher
	// matched says what the matcher matches, for a refusal that names
	// the chain.
	matched string
	filters []Filter
	// names are the Spring class names of the filters, in order, for
	// comparison with what the witness boot observed.
	names []string
	// undecided, when not nil, is a filter Spring may or may not have
	// given the chain (S32): NewFilterChainProxy settles it from the
	// chains the real application built. Until then the chain has no
	// filters to give.
	undecided *undecidedFilter
}

// undecidedFilter is an entry of a chain's filters and names, at
// index at, whose filter is built only if Spring's chain has it.
type undecidedFilter struct {
	at    int
	build func() Filter
}

var defaultSecurityFilterChainClass = java.JDKClass("org.springframework.security.web.DefaultSecurityFilterChain")

func (c *DefaultSecurityFilterChain) Class_() *java.Class { return defaultSecurityFilterChainClass }

// Matches is SecurityFilterChain.matches.
func (c *DefaultSecurityFilterChain) Matches(request HttpServletRequest) bool {
	return c.matcher.Matches(request)
}

// GetFilters is SecurityFilterChain.getFilters.
func (c *DefaultSecurityFilterChain) GetFilters() []Filter {
	c.decided()
	return c.filters
}

// FilterClassNames returns the Spring class name of each filter of the
// chain, in order: what `jago witness` reports as security_chains for
// the original application.
func (c *DefaultSecurityFilterChain) FilterClassNames() []string {
	c.decided()
	return append([]string{}, c.names...)
}

// decided refuses to give the filters of a chain that still has an
// undecided one: used outside a FilterChainProxy, such a chain would
// run with or without a CorsFilter by guess.
func (c *DefaultSecurityFilterChain) decided() {
	if c.undecided != nil {
		refuse("the filters of the security filter chain for " + c.matched + " before NewFilterChainProxy has compared it with the chain the " +
			"application built: whether Spring gave it a CorsFilter follows the creation order of the application's beans (S32)")
	}
}

// settle keeps the undecided filter, building it, or drops it.
func (c *DefaultSecurityFilterChain) settle(keep bool) {
	u := c.undecided
	c.undecided = nil
	if keep {
		c.filters[u.at] = u.build()
		return
	}
	c.filters = append(c.filters[:u.at:u.at], c.filters[u.at+1:]...)
	c.names = append(c.names[:u.at:u.at], c.names[u.at+1:]...)
}

// matchesAnyRequest reports a chain with no securityMatcher.
func (c *DefaultSecurityFilterChain) matchesAnyRequest() bool {
	_, ok := c.matcher.(anyRequestMatcher)
	return ok
}

// FilterChainProxyArgs are the chains of an application, in the order
// Spring would consult them (the order of their beans: @Order, then
// registration order).
type FilterChainProxyArgs struct {
	Chains []SecurityFilterChain
	// Ignoring are the WebSecurityCustomizer's web.ignoring() matchers:
	// requests that match get no security filters at all.
	Ignoring []RequestMatcher
	// SpringChains are the chains of the real application's
	// FilterChainProxy, in its order, each the class names of its
	// filters (qualified or simple): the witness's security_chains. The
	// proxy is refused by name unless every chain here has exactly the
	// filters Spring gave it: the pack derives a chain's filters from
	// the configuration it is shown, and what it is not shown (a bean
	// instantiated early, a bean of a type it does not model) changes
	// them in the real application. A chain whose CorsFilter depends on
	// Spring's bean creation order (S32) takes it from them. Spring
	// holds a chain without filters for each web.ignoring() matcher,
	// before the others.
	SpringChains [][]string
	// Unwitnessed says there is no real application to compare with (a
	// test or a tool that builds chains by hand): SpringChains is not
	// required, and a chain that needs them is still refused. Generated
	// wiring never sets it.
	Unwitnessed bool
}

// FilterChainProxy is springSecurityFilterChain: the servlet filter
// that applies the firewall, selects the first chain that matches the
// request and runs its filters. The container calls it for request and
// error dispatches (Spring Boot registers it for REQUEST, ERROR and
// ASYNC).
type FilterChainProxy struct {
	java.Object
	chains   []SecurityFilterChain
	ignoring []RequestMatcher
}

const filterChainProxyApplied = "org.springframework.security.web.FilterChainProxy.APPLIED"

// NewFilterChainProxy builds the proxy. It refuses a chain that can
// never be reached, as Spring does at startup.
func NewFilterChainProxy(args *FilterChainProxyArgs) (proxy *FilterChainProxy, err error) {
	// Building an undecided filter can refuse by name.
	defer func() {
		if r := recover(); r != nil {
			refusal, ok := r.(*NotImplementedError)
			if !ok {
				panic(r)
			}
			proxy, err = nil, refusal
		}
	}()
	for i, c := range args.Chains {
		if c == nil {
			return nil, fmt.Errorf("security: filter chain %d is null", i)
		}
		if d, ok := c.(*DefaultSecurityFilterChain); ok && d.matchesAnyRequest() && i < len(args.Chains)-1 {
			return nil, fmt.Errorf("security: a filter chain that matches any request has already been configured, " +
				"which means that the chains after it will never get invoked; use securityMatcher so that only " +
				"one chain matches any request and publish it last")
		}
	}
	spring := args.SpringChains
	switch {
	case spring != nil && args.Unwitnessed:
		return nil, fmt.Errorf("security: FilterChainProxyArgs has both SpringChains and Unwitnessed")
	case spring == nil && !args.Unwitnessed:
		return nil, &NotImplementedError{Member: "the security filter chains without the chains the application built (FilterChainProxyArgs.SpringChains, " +
			"the witness's security_chains): the filters of a chain are compared with Spring's before any request is served (S32)"}
	case spring != nil:
		// WebSecurity.performBuild adds the ignored matchers' chains first.
		for range args.Ignoring {
			if len(spring) == 0 || len(spring[0]) != 0 {
				return nil, &NotImplementedError{Member: fmt.Sprintf("the security filter chains: this configuration has %d web.ignoring() matchers, and the application's "+
					"FilterChainProxy does not begin with as many chains without filters", len(args.Ignoring))}
			}
			spring = spring[1:]
		}
		if len(spring) != len(args.Chains) {
			return nil, &NotImplementedError{Member: fmt.Sprintf("the security filter chains: the application built %d, this configuration builds %d", len(spring), len(args.Chains))}
		}
	}
	for i, c := range args.Chains {
		d, ok := c.(*DefaultSecurityFilterChain)
		if !ok {
			if spring != nil {
				return nil, &NotImplementedError{Member: fmt.Sprintf("security filter chain %d: not a DefaultSecurityFilterChain, so its filters cannot be compared with the application's", i+1)}
			}
			continue
		}
		if d.undecided != nil {
			if spring == nil {
				return nil, &NotImplementedError{Member: fmt.Sprintf("security filter chain %d (%s): whether Spring's HttpSecurityConfiguration gave it a CorsFilter "+
					"depends on whether an UrlBasedCorsConfigurationSource bean declared as a supertype had been instantiated when the chain's HttpSecurity was created, "+
					"which follows the creation order of the application's beans; it is taken from the chains the application built "+
					"(FilterChainProxyArgs.SpringChains), and there are none (S32)", i+1, d.matched)}
			}
			d.settle(sameFilterNames(d.names, spring[i]))
		}
		if spring != nil && !sameFilterNames(d.names, spring[i]) {
			return nil, &NotImplementedError{Member: fmt.Sprintf("security filter chain %d (%s): the application built it with the filters %v, this configuration with %v",
				i+1, d.matched, simpleNames(spring[i]), simpleNames(d.names))}
		}
	}
	p := &FilterChainProxy{chains: args.Chains, ignoring: args.Ignoring}
	p.SetSelf(p)
	return p, nil
}

func simpleNames(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n[strings.LastIndexAny(n, ".$")+1:]
	}
	return out
}

func sameFilterNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	sa, sb := simpleNames(a), simpleNames(b)
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}

// filtersFor is FilterChainProxy.getFilters: the first matching chain.
func (p *FilterChainProxy) filtersFor(request HttpServletRequest) []Filter {
	for _, m := range p.ignoring {
		if m.Matches(request) {
			return nil
		}
	}
	for _, c := range p.chains {
		if c.Matches(request) {
			return c.GetFilters()
		}
	}
	return nil
}

// DoFilter is FilterChainProxy.doFilter.
func (p *FilterChainProxy) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	if request.GetAttribute(filterChainProxyApplied) != nil {
		p.doFilterInternal(th, request, response, chain)
		return
	}
	request.SetAttribute(filterChainProxyApplied, true)
	defer func() {
		ClearContext(th)
		request.RemoveAttribute(filterChainProxyApplied)
	}()
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		t := java.Caught(r)
		if t == nil {
			panic(r)
		}
		rejected, ok := firstOf[isRequestRejectedException](causeChain(t))
		if !ok {
			panic(r)
		}
		_ = rejected
		// HttpStatusRequestRejectedHandler.
		response.SendError(400, java.NullString)
	}()
	p.doFilterInternal(th, request, response, chain)
}

func (p *FilterChainProxy) doFilterInternal(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	firewallCheck(request)
	firewalled := &firewalledRequest{request}
	guarded := &firewalledResponse{response}
	filters := p.filtersFor(firewalled)
	virtualChain(filters, chain).DoFilter(th, firewalled, guarded)
}

// virtualChain runs the filters in order and then the rest of the
// container's chain.
func virtualChain(filters []Filter, rest FilterChain) FilterChain {
	var at func(i int) FilterChain
	at = func(i int) FilterChain {
		return FilterChainFunc(func(th *java.Thread, request HttpServletRequest, response HttpServletResponse) {
			if i == len(filters) {
				rest.DoFilter(th, request, response)
				return
			}
			filters[i].DoFilter(th, request, response, at(i+1))
		})
	}
	return at(0)
}

// firewalledResponse is FirewalledResponse: a header or redirect that
// carries a line break is refused.
type firewalledResponse struct {
	HttpServletResponse
}

func (f *firewalledResponse) wrapped() HttpServletResponse { return f.HttpServletResponse }

func checkCRLF(name, value string) {
	if strings.ContainsAny(value, "\r\n") {
		panic(illegalArgument("Invalid characters (CR/LF) in header " + name))
	}
}

func (f *firewalledResponse) SetHeader(name, value string) {
	checkCRLF(name, name)
	checkCRLF(name, value)
	f.HttpServletResponse.SetHeader(name, value)
}

func (f *firewalledResponse) AddHeader(name, value string) {
	checkCRLF(name, name)
	checkCRLF(name, value)
	f.HttpServletResponse.AddHeader(name, value)
}

func (f *firewalledResponse) SendRedirect(location string) {
	checkCRLF("Location", location)
	f.HttpServletResponse.SendRedirect(location)
}

// GenericFilterBean is org.springframework.web.filter.GenericFilterBean,
// for application filters that extend it. The application class
// declares DoFilter.
type GenericFilterBean struct {
	java.Object
	beanName string
}

// Init0 is the no-argument constructor.
func (f *GenericFilterBean) Init0() { f.beanName = java.NullString }

// SetBeanName is BeanNameAware.setBeanName: the generator calls it for
// a filter that is a bean.
func (f *GenericFilterBean) SetBeanName(name string) { f.beanName = name }

// OncePerRequestFilter is org.springframework.web.filter.OncePerRequestFilter,
// for application filters that extend it. The application class
// declares DoFilterInternal and may override the ShouldNotFilter
// methods.
type OncePerRequestFilter struct {
	GenericFilterBean
}

// As_OncePerRequestFilter is the cast of an application filter to
// OncePerRequestFilter.
func (f *OncePerRequestFilter) As_OncePerRequestFilter() *OncePerRequestFilter { return f }

// oncePerRequestHooks are the methods the base class calls on the
// most-derived object.
type oncePerRequestHooks interface {
	DoFilterInternal(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain)
	ShouldNotFilter(request HttpServletRequest) bool
	ShouldNotFilterAsyncDispatch() bool
	ShouldNotFilterErrorDispatch() bool
}

// ShouldNotFilter is the default: every request is filtered.
func (f *OncePerRequestFilter) ShouldNotFilter(request HttpServletRequest) bool { return false }

// ShouldNotFilterAsyncDispatch is the default: true.
func (f *OncePerRequestFilter) ShouldNotFilterAsyncDispatch() bool { return true }

// ShouldNotFilterErrorDispatch is the default: true.
func (f *OncePerRequestFilter) ShouldNotFilterErrorDispatch() bool { return true }

// DoFilter is OncePerRequestFilter.doFilter.
func (f *OncePerRequestFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	self, ok := f.Self().(oncePerRequestHooks)
	if !ok {
		panic(illegalState("security: " + java.GetClass(f.Self()).GetName() + " extends OncePerRequestFilter but has no DoFilterInternal"))
	}
	name := f.beanName
	if name == "" || name == java.NullString {
		name = java.GetClass(f.Self()).GetName()
	}
	oncePerRequest(th, request, response, chain, &onceArgs{
		name:             name,
		filter:           self.DoFilterInternal,
		shouldNotFilter:  self.ShouldNotFilter,
		filterErrorAgain: !self.ShouldNotFilterErrorDispatch(),
		filterAsyncAgain: !self.ShouldNotFilterAsyncDispatch(),
	})
}

type onceArgs struct {
	// name is the filter name; the already-filtered attribute is name + ".FILTERED".
	name             string
	filter           func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain)
	shouldNotFilter  func(request HttpServletRequest) bool
	filterErrorAgain bool
	filterAsyncAgain bool
}

// oncePerRequest is OncePerRequestFilter.doFilter.
func oncePerRequest(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain, args *onceArgs) {
	attr := args.name + ".FILTERED"
	already := request.GetAttribute(attr) != nil
	skip := request.GetDispatcherType() == DispatchAsync && !args.filterAsyncAgain ||
		request.GetAttribute(ErrorRequestURIAttribute) != nil && !args.filterErrorAgain
	if skip || args.shouldNotFilter != nil && args.shouldNotFilter(request) {
		chain.DoFilter(th, request, response)
		return
	}
	if already {
		// A nested error dispatch: the default is to pass it on.
		chain.DoFilter(th, request, response)
		return
	}
	request.SetAttribute(attr, true)
	defer request.RemoveAttribute(attr)
	args.filter(th, request, response, chain)
}
