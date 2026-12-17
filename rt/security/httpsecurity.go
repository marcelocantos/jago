// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// HttpSecurity is org.springframework.security.config.annotation.web.builders.HttpSecurity:
// the DSL an application's SecurityFilterChain bean method calls. Each
// chain needs its own instance (the bean is a prototype); Build
// returns the chain.
//
// A Customizer<T> is a func(T); Customizer.withDefaults() is
// WithDefaults.
type HttpSecurity struct {
	java.Object
	config *Configuration
	built  bool

	matcher RequestMatcher

	// The configurers, nil when not applied or disabled; order is the
	// order they were first applied in, which decides the order their
	// init steps run in.
	csrf           *CsrfConfigurer
	exception      *ExceptionHandlingConfigurer
	headers        *HeadersConfigurer
	session        *SessionManagementConfigurer
	requestCacheOn bool
	anonymous      *AnonymousConfigurer
	logout         *LogoutConfigurer
	cors           *CorsConfigurer
	basic          *HttpBasicConfigurer
	oauth2         *OAuth2ResourceServerConfigurer
	formLogin      *FormLoginConfigurer
	authorize      *AuthorizeHttpRequestsConfigurer
	legacy         *AuthorizeHttpRequestsConfigurer
	order          []string

	custom []orderedFilter
	orders map[string]int

	providers []AuthenticationProvider
	manager   AuthenticationManager

	// matched says what the chain matches, for a refusal that names it.
	matched string
}

type orderedFilter struct {
	filter Filter
	order  int
	name   string
	// undecided, when set, builds the filter of an entry Spring may or
	// may not have given the chain (S32); filter is then nil.
	undecided func() Filter
}

const corsFilterClass = "org.springframework.web.filter.CorsFilter"

// Customizer is org.springframework.security.config.Customizer: a
// function over a configurer. The DSL's methods take the plain func
// type; a translated lambda arrives as this named type, which is
// assignable to it.
type Customizer[T any] func(T)

// WithDefaults is Customizer.withDefaults().
func WithDefaults[T any]() func(T) { return func(T) {} }

// HttpSecurity returns a new HttpSecurity with the defaults Spring's
// HttpSecurityConfiguration applies: csrf, exceptionHandling, headers,
// sessionManagement, securityContext, requestCache, anonymous,
// servletApi and logout, and then cors when
// ApplicationContext.getBeanNamesForType(UrlBasedCorsConfigurationSource.class)
// finds a bean at that moment (applyCorsIfAvailable, S32). A bean
// declared as UrlBasedCorsConfigurationSource is found from the start.
// One declared as a supertype is found only once something has
// instantiated it, which follows the creation order of every bean of
// the application and is not known here: cors is then applied
// undecided, and NewFilterChainProxy keeps or drops the chain's
// CorsFilter by the chains the real application built, or refuses by
// name. The application's own cors(...) on the chain settles it.
func (c *Configuration) HttpSecurity() *HttpSecurity {
	h := &HttpSecurity{config: c, matcher: AnyRequest(), matched: "any request", orders: map[string]int{}}
	h.SetSelf(h)
	for name, order := range standardFilterOrder {
		h.orders[name] = order
	}
	h.csrf = newCsrfConfigurer(h)
	h.exception = &ExceptionHandlingConfigurer{http: h}
	h.headers = newHeadersConfigurer(h)
	h.session = &SessionManagementConfigurer{http: h, policy: SessionIfRequired}
	h.requestCacheOn = true
	h.anonymous = &AnonymousConfigurer{http: h, principal: "anonymousUser", authorities: []string{"ROLE_ANONYMOUS"}}
	h.logout = newLogoutConfigurer(h)
	h.order = []string{"csrf", "exceptionHandling", "headers", "sessionManagement", "securityContext", "requestCache", "anonymous", "servletApi", "logout"}
	switch {
	case c.args.UrlBasedCorsConfigurationSourceDeclared:
		h.applied("cors")
		h.cors = &CorsConfigurer{http: h}
	case c.args.UrlBasedCorsConfigurationSource:
		h.applied("cors")
		h.cors = &CorsConfigurer{http: h, undecided: true}
	}
	return h
}

func (h *HttpSecurity) mutable() {
	if h.built {
		panic(illegalState("security: this HttpSecurity has already built its chain; each SecurityFilterChain needs its own HttpSecurity (the bean is a prototype)"))
	}
}

func (h *HttpSecurity) applied(name string) {
	for _, n := range h.order {
		if n == name {
			return
		}
	}
	h.order = append(h.order, name)
}

func (h *HttpSecurity) removed(name string) {
	for i, n := range h.order {
		if n == name {
			h.order = append(h.order[:i], h.order[i+1:]...)
			return
		}
	}
}

// And is the deprecated and() of a configurer.
func (h *HttpSecurity) And() *HttpSecurity { return h }

// newPatternMatchers builds the matchers requestMatchers(method,
// patterns...) builds.
func (h *HttpSecurity) newPatternMatchers(method any, patterns []string) []RequestMatcher {
	name := httpMethodName(method)
	out := make([]RequestMatcher, len(patterns))
	for i, p := range patterns {
		var m RequestMatcher
		var err error
		if h.config.antPath {
			// spring.mvc.pathmatch.matching-strategy=ant_path_matcher:
			// requestMatchers builds AntPathRequestMatcher.
			m, err = NewAntPathRequestMatcher(name, p)
		} else {
			m, err = NewPathPatternMatcher(name, p)
		}
		if err != nil {
			panic(illegalArgument(err.Error()))
		}
		out[i] = m
	}
	return out
}

func methodOnlyMatcher(method any) RequestMatcher {
	m, _ := NewAntPathRequestMatcher(httpMethodName(method), "/**")
	return m
}

// SecurityMatcher is securityMatcher(String...).
func (h *HttpSecurity) SecurityMatcher(patterns []string) *HttpSecurity {
	h.mutable()
	h.matcher = OrMatcher(h.newPatternMatchers(nil, patterns))
	h.matched = strings.Join(patterns, ", ")
	return h
}

// SecurityMatcherOf is securityMatcher(RequestMatcher).
func (h *HttpSecurity) SecurityMatcherOf(matcher RequestMatcher) *HttpSecurity {
	h.mutable()
	h.matcher = matcher
	h.matched = "a request matcher of the application's"
	return h
}

// RequestMatcherConfigurer is the registry of securityMatchers(...).
type RequestMatcherConfigurer struct {
	http     *HttpSecurity
	matchers []RequestMatcher
}

func (c *RequestMatcherConfigurer) RequestMatchers(patterns []string) *RequestMatcherConfigurer {
	c.matchers = append(c.matchers, c.http.newPatternMatchers(nil, patterns)...)
	return c
}

func (c *RequestMatcherConfigurer) RequestMatchersMethod(method any, patterns []string) *RequestMatcherConfigurer {
	if len(patterns) == 0 {
		c.matchers = append(c.matchers, methodOnlyMatcher(method))
		return c
	}
	c.matchers = append(c.matchers, c.http.newPatternMatchers(method, patterns)...)
	return c
}

func (c *RequestMatcherConfigurer) RequestMatchersOf(matchers []RequestMatcher) *RequestMatcherConfigurer {
	c.matchers = append(c.matchers, matchers...)
	return c
}

func (c *RequestMatcherConfigurer) AnyRequest() *RequestMatcherConfigurer {
	c.matchers = append(c.matchers, AnyRequest())
	return c
}

// And is the deprecated and().
func (c *RequestMatcherConfigurer) And() *HttpSecurity { return c.http }

// SecurityMatchers is securityMatchers(Customizer).
func (h *HttpSecurity) SecurityMatchers(customizer func(*RequestMatcherConfigurer)) *HttpSecurity {
	h.mutable()
	c := &RequestMatcherConfigurer{http: h}
	customizer(c)
	h.matcher = OrMatcher(c.matchers)
	h.matched = "the application's securityMatchers"
	return h
}

// AuthenticationProvider is authenticationProvider(provider).
func (h *HttpSecurity) AuthenticationProvider(provider AuthenticationProvider) *HttpSecurity {
	h.mutable()
	h.providers = append(h.providers, provider)
	return h
}

// UserDetailsService is userDetailsService(service): a
// DaoAuthenticationProvider over it for this chain.
func (h *HttpSecurity) UserDetailsService(users UserDetailsService) *HttpSecurity {
	h.mutable()
	provider := NewDaoAuthenticationProvider(users)
	provider.SetPasswordEncoder(h.config.lazyPasswordEncoder())
	h.providers = append(h.providers, provider)
	return h
}

// AuthenticationManager is authenticationManager(manager).
func (h *HttpSecurity) AuthenticationManager(manager AuthenticationManager) *HttpSecurity {
	h.mutable()
	if manager == nil {
		panic(illegalArgument("authenticationManager cannot be null"))
	}
	h.manager = manager
	return h
}

// The filter classes application filters are placed relative to.
func filterClassName(class *java.Class) string {
	if class == nil {
		panic(illegalArgument("security: a filter class is null"))
	}
	return class.GetName()
}

func (h *HttpSecurity) addFilterAtOffset(filter Filter, offset int, registered *java.Class) *HttpSecurity {
	h.mutable()
	order, ok := h.orders[filterClassName(registered)]
	if !ok {
		panic(illegalArgument("The Filter class " + registered.GetName() + " does not have a registered order"))
	}
	name := java.GetClass(filter).GetName()
	h.custom = append(h.custom, orderedFilter{filter: filter, order: order + offset, name: name})
	if _, has := h.orders[name]; !has {
		h.orders[name] = order + offset
	}
	return h
}

// AddFilterBefore is addFilterBefore(filter, beforeFilter).
func (h *HttpSecurity) AddFilterBefore(filter Filter, before *java.Class) *HttpSecurity {
	return h.addFilterAtOffset(filter, -1, before)
}

// AddFilterAfter is addFilterAfter(filter, afterFilter).
func (h *HttpSecurity) AddFilterAfter(filter Filter, after *java.Class) *HttpSecurity {
	return h.addFilterAtOffset(filter, 1, after)
}

// AddFilterAt is addFilterAt(filter, atFilter).
func (h *HttpSecurity) AddFilterAt(filter Filter, at *java.Class) *HttpSecurity {
	return h.addFilterAtOffset(filter, 0, at)
}

// AddFilter is addFilter(filter): only for a filter whose class has a
// registered order, which no application filter of this pack's has.
func (h *HttpSecurity) AddFilter(filter Filter) *HttpSecurity {
	h.mutable()
	name := java.GetClass(filter).GetName()
	order, ok := h.orders[name]
	if !ok {
		panic(illegalArgument("The Filter class " + name + " does not have a registered order and cannot be added without a specified order. Consider using addFilterBefore or addFilterAfter instead."))
	}
	h.custom = append(h.custom, orderedFilter{filter: filter, order: order, name: name})
	return h
}

// Build is HttpSecurity.build(): the configurers initialise in the
// order they were applied, then contribute their filters, and the
// filters are sorted into the standard order.
func (h *HttpSecurity) Build() *DefaultSecurityFilterChain {
	h.mutable()
	h.built = true

	// init: shared objects and default entry points.
	stateless := h.session != nil && h.session.policy == SessionStateless
	repository := &contextRepository{session: !stateless}
	if h.session != nil {
		repository.allowSessionCreation = h.session.policy == SessionAlways || h.session.policy == SessionIfRequired
	} else {
		repository.allowSessionCreation = true
	}
	var cache *requestCache
	if h.requestCacheOn && !stateless {
		cache = &requestCache{matcher: h.savedRequestMatcher()}
	}
	// init, in the order the configurers were applied.
	var entryPoints []matchedEntryPoint
	for _, name := range h.order {
		switch {
		case name == "httpBasic" && h.basic != nil:
			entryPoints = append(entryPoints, matchedEntryPoint{matcher: basicPreferredMatcher(), entryPoint: h.basic.entryPoint()})
		case name == "oauth2ResourceServer" && h.oauth2 != nil:
			h.oauth2.prepare()
			entryPoints = append(entryPoints, matchedEntryPoint{matcher: bearerPreferredMatcher(), entryPoint: NewBearerTokenAuthenticationEntryPoint()})
		case name == "formLogin" && h.formLogin != nil:
			h.formLogin.init()
			entryPoints = append(entryPoints, matchedEntryPoint{matcher: formEntryPointMatcher(), entryPoint: h.formLogin.entryPoint()})
		}
	}

	if h.logout != nil && h.logout.permitAll {
		h.logout.grantPermitAll()
	}

	// beforeConfigure: the chain's AuthenticationManager.
	manager := h.manager
	if manager == nil {
		parent := h.config.GetAuthenticationManager()
		switch {
		case len(h.providers) > 0:
			manager = h.config.publishing(NewProviderManager(h.providers, parent))
		case parent != nil:
			manager = h.config.publishing(NewProviderManager(nil, parent))
		}
	}

	entryPoint, accessDenied := h.exceptionHandlers(entryPoints)

	// configure: each configurer's filters.
	filters := append([]orderedFilter{}, h.custom...)
	add := func(class string, f Filter) {
		filters = append(filters, orderedFilter{filter: f, order: standardFilterOrder[class], name: class})
	}
	add(securityPackage+"context.request.async.WebAsyncManagerIntegrationFilter", passFilter{})
	for _, name := range h.order {
		switch name {
		case "csrf":
			if h.csrf != nil {
				add(securityPackage+"csrf.CsrfFilter", h.csrf.build(accessDenied))
			}
		case "exceptionHandling":
			if h.exception != nil {
				add(securityPackage+"access.ExceptionTranslationFilter",
					&exceptionTranslationFilter{entryPoint: entryPoint, accessDenied: accessDenied, cache: cache})
			}
		case "headers":
			if h.headers != nil {
				add(securityPackage+"header.HeaderWriterFilter", h.headers.build())
				if h.headers.csp != nil && line().cspNonceFilter {
					// Spring Security 7.2 puts a nonce generator in front of
					// the header writer; it only matters to a policy that
					// uses the {nonce} placeholder, which is refused.
					if strings.Contains(h.headers.csp.directives, "{nonce}") {
						refuse("a Content-Security-Policy with the {nonce} placeholder")
					}
					filters = append(filters, orderedFilter{
						filter: passFilter{}, order: standardFilterOrder[securityPackage+"header.HeaderWriterFilter"] - 1,
						name: securityPackage + "header.ContentSecurityPolicyNonceGeneratingFilter",
					})
				}
			}
		case "sessionManagement":
			if h.session != nil {
				h.session.check()
				add(securityPackage+"session.DisableEncodeUrlFilter", passFilter{})
				if h.session.policy == SessionAlways {
					add(securityPackage+"session.ForceEagerSessionCreationFilter", forceEagerSessionFilter{})
				}
				if h.session.explicit {
					add(securityPackage+"session.SessionManagementFilter",
						&sessionManagementFilter{repository: repository, stateless: stateless, csrf: h.csrf})
				}
			}
		case "securityContext":
			add(securityPackage+"context.SecurityContextHolderFilter", &securityContextHolderFilter{repository: repository})
		case "requestCache":
			if h.requestCacheOn {
				add(securityPackage+"savedrequest.RequestCacheAwareFilter", &requestCacheAwareFilter{cache: cache})
			}
		case "anonymous":
			if h.anonymous != nil {
				add(securityPackage+"authentication.AnonymousAuthenticationFilter", h.anonymous.build())
			}
		case "servletApi":
			add(securityPackage+"servletapi.SecurityContextHolderAwareRequestFilter", passFilter{})
		case "logout":
			if h.logout != nil {
				add(securityPackage+"authentication.logout.LogoutFilter", h.logout.build(repository))
			}
		case "cors":
			switch {
			case h.cors == nil:
			case h.cors.undecided:
				filters = append(filters, orderedFilter{order: standardFilterOrder[corsFilterClass], name: corsFilterClass, undecided: h.cors.build})
			default:
				add(corsFilterClass, h.cors.build())
			}
		case "formLogin":
			if h.formLogin != nil {
				add(securityPackage+"authentication.UsernamePasswordAuthenticationFilter", h.formLogin.build(manager, cache, repository))
			}
		case "httpBasic":
			if h.basic != nil {
				if manager == nil {
					panic(illegalArgument("authenticationManager cannot be null"))
				}
				add(securityPackage+"authentication.www.BasicAuthenticationFilter", &basicAuthenticationFilter{
					manager: manager, entryPoint: h.basic.entryPoint(), repository: &contextRepository{},
				})
			}
		case "oauth2ResourceServer":
			if h.oauth2 != nil && h.oauth2.jwt {
				// The class is not under org.springframework.security.web.
				// S32 compares this name with the witness's chain.
				add(bearerFilterClass, &bearerAuthenticationFilter{
					key: h.config.jwtKey, entryPoint: NewBearerTokenAuthenticationEntryPoint(),
				})
				// OAuth2ResourceServerConfigurer.configure adds
				// AuthenticationFilter when dPoPAuthenticationAvailable
				// is true, immediately after the bearer filter.
				if dpopAuthenticationAvailable {
					add(authenticationFilterClass, dpopAuthenticationFilter{})
				}
			}
		case "authorizeHttpRequests":
			if h.authorize != nil {
				add(securityPackage+"access.intercept.AuthorizationFilter",
					&authorizationFilter{manager: h.authorize.build(), deniedMessage: "Access Denied"})
			}
		case "authorizeRequests":
			if h.legacy != nil {
				add(securityPackage+"access.intercept.FilterSecurityInterceptor",
					&authorizationFilter{manager: h.legacy.build(), deniedMessage: "Access is denied", legacy: true})
			}
		}
	}
	sort.SliceStable(filters, func(i, j int) bool { return filters[i].order < filters[j].order })
	chain := &DefaultSecurityFilterChain{matcher: h.matcher, matched: h.matched}
	chain.SetSelf(chain)
	for i, f := range filters {
		if f.undecided != nil {
			chain.undecided = &undecidedFilter{at: i, build: f.undecided}
		}
		chain.filters = append(chain.filters, f.filter)
		chain.names = append(chain.names, f.name)
	}
	return chain
}

// savedRequestMatcher is RequestCacheConfigurer.createDefaultSavedRequestMatcher.
func (h *HttpSecurity) savedRequestMatcher() RequestMatcher {
	json := &mediaTypeMatcher{matching: []mediaType{mt("application/json")}, ignoreAll: true}
	multipart := &mediaTypeMatcher{matching: []mediaType{mt("multipart/form-data")}, ignoreAll: true}
	eventStream := &mediaTypeMatcher{matching: []mediaType{mt("text/event-stream")}, ignoreAll: true}
	matchers := []RequestMatcher{
		NotMatcher(json),
		NotMatcher(xRequestedWith),
		NotMatcher(multipart),
		NotMatcher(eventStream),
	}
	if line().faviconNotSaved {
		matchers = append([]RequestMatcher{NotMatcher(RequestMatcherFunc(func(r HttpServletRequest) bool {
			return antMatch("/**/favicon.*", servletLookupPath(r))
		}))}, matchers...)
	}
	if h.csrf != nil {
		get := RequestMatcherFunc(func(r HttpServletRequest) bool { return r.GetMethod() == "GET" })
		matchers = append([]RequestMatcher{get}, matchers...)
	}
	return AndMatcher(matchers)
}

// bearerPreferredMatcher is the matcher OAuth2ResourceServerConfigurer
// registers its entry point for: a request that carries a bearer
// token, or the same media types HttpBasicConfigurer prefers. When
// this is the chain's only authentication mechanism, Spring uses the
// entry point for every authentication failure (one default mapping),
// which is what FACT does: a missing token on an authenticated route
// is 401 with "WWW-Authenticate: Bearer".
func bearerPreferredMatcher() RequestMatcher {
	bearer := RequestMatcherFunc(func(r HttpServletRequest) (ok bool) {
		defer func() {
			if rec := recover(); rec != nil {
				if java.Caught(rec) != nil {
					ok = false
					return
				}
				panic(rec)
			}
		}()
		_, ok = resolveBearer(r)
		return ok
	})
	return OrMatcher([]RequestMatcher{bearer, basicPreferredMatcher()})
}

// basicPreferredMatcher is the matcher HttpBasicConfigurer registers
// its entry point for.
func basicPreferredMatcher() RequestMatcher {
	rest := &mediaTypeMatcher{ignoreAll: true, matching: []mediaType{
		mt("application/atom+xml"), mt("application/x-www-form-urlencoded"), mt("application/json"),
		mt("application/octet-stream"), mt("application/xml"), mt("multipart/form-data"), mt("text/xml"),
	}}
	all := &mediaTypeMatcher{matching: []mediaType{mediaAll}, useEquals: true}
	notHTML := NotMatcher(&mediaTypeMatcher{matching: []mediaType{mt("text/html")}})
	return OrMatcher([]RequestMatcher{xRequestedWith, AndMatcher([]RequestMatcher{notHTML, rest}), all})
}

// exceptionHandlers is ExceptionHandlingConfigurer's choice of entry
// point and denied handler.
func (h *HttpSecurity) exceptionHandlers(defaults []matchedEntryPoint) (AuthenticationEntryPoint, AccessDeniedHandler) {
	var entryPoint AuthenticationEntryPoint
	var denied AccessDeniedHandler
	if h.exception != nil {
		entryPoint, denied = h.exception.entryPoint, h.exception.accessDenied
		defaults = append(append([]matchedEntryPoint{}, h.exception.defaults...), defaults...)
	}
	if entryPoint == nil {
		switch len(defaults) {
		case 0:
			entryPoint = NewHttp403ForbiddenEntryPoint()
		case 1:
			entryPoint = defaults[0].entryPoint
		default:
			entryPoint = &delegatingEntryPoint{entries: defaults, fallback: defaults[0].entryPoint}
		}
	}
	if denied == nil {
		denied = NewAccessDeniedHandlerImpl()
	}
	return entryPoint, denied
}

// CsrfConfigurer is the csrf() configurer.
type CsrfConfigurer struct {
	http       *HttpSecurity
	repository CsrfTokenRepository
	handler    CsrfTokenRequestHandler
	ignored    []RequestMatcher
	require    RequestMatcher
}

func newCsrfConfigurer(h *HttpSecurity) *CsrfConfigurer {
	return &CsrfConfigurer{http: h, repository: NewHttpSessionCsrfTokenRepository(), handler: NewXorCsrfTokenRequestAttributeHandler()}
}

// Csrf is csrf(Customizer).
func (h *HttpSecurity) Csrf(customizer func(*CsrfConfigurer)) *HttpSecurity {
	h.mutable()
	if h.csrf == nil {
		h.csrf = newCsrfConfigurer(h)
		h.applied("csrf")
	}
	customizer(h.csrf)
	return h
}

// CsrfChained is the deprecated csrf() without arguments.
func (h *HttpSecurity) CsrfChained() *CsrfConfigurer {
	h.Csrf(func(*CsrfConfigurer) {})
	return h.csrf
}

// Disable is csrf.disable().
func (c *CsrfConfigurer) Disable() *HttpSecurity {
	c.http.csrf = nil
	c.http.removed("csrf")
	return c.http
}

// And is the deprecated and().
func (c *CsrfConfigurer) And() *HttpSecurity { return c.http }

// CsrfTokenRepository is csrfTokenRepository(repository).
func (c *CsrfConfigurer) CsrfTokenRepository(repository CsrfTokenRepository) *CsrfConfigurer {
	if repository == nil {
		panic(illegalArgument("csrfTokenRepository cannot be null"))
	}
	c.repository = repository
	return c
}

// CsrfTokenRequestHandler is csrfTokenRequestHandler(handler).
func (c *CsrfConfigurer) CsrfTokenRequestHandler(handler CsrfTokenRequestHandler) *CsrfConfigurer {
	if handler == nil {
		panic(illegalArgument("requestHandler cannot be null"))
	}
	c.handler = handler
	return c
}

// IgnoringRequestMatchers is ignoringRequestMatchers(String...).
func (c *CsrfConfigurer) IgnoringRequestMatchers(patterns []string) *CsrfConfigurer {
	c.ignored = append(c.ignored, c.http.newPatternMatchers(nil, patterns)...)
	return c
}

// IgnoringRequestMatchersOf is ignoringRequestMatchers(RequestMatcher...).
func (c *CsrfConfigurer) IgnoringRequestMatchersOf(matchers []RequestMatcher) *CsrfConfigurer {
	c.ignored = append(c.ignored, matchers...)
	return c
}

// RequireCsrfProtectionMatcher is requireCsrfProtectionMatcher(matcher).
func (c *CsrfConfigurer) RequireCsrfProtectionMatcher(matcher RequestMatcher) *CsrfConfigurer {
	if matcher == nil {
		panic(illegalArgument("requireCsrfProtectionMatcher cannot be null"))
	}
	c.require = matcher
	return c
}

func (c *CsrfConfigurer) build(accessDenied AccessDeniedHandler) Filter {
	require := c.require
	if require == nil {
		require = RequestMatcherFunc(func(r HttpServletRequest) bool { return !csrfAllowedMethods[r.GetMethod()] })
	}
	if len(c.ignored) > 0 {
		require = AndMatcher([]RequestMatcher{require, NotMatcher(OrMatcher(c.ignored))})
	}
	return &csrfFilter{repository: c.repository, handler: c.handler, requireProtection: require, accessDenied: accessDenied}
}

// ExceptionHandlingConfigurer is the exceptionHandling() configurer.
type ExceptionHandlingConfigurer struct {
	http         *HttpSecurity
	entryPoint   AuthenticationEntryPoint
	accessDenied AccessDeniedHandler
	defaults     []matchedEntryPoint
}

// ExceptionHandling is exceptionHandling(Customizer).
func (h *HttpSecurity) ExceptionHandling(customizer func(*ExceptionHandlingConfigurer)) *HttpSecurity {
	h.mutable()
	if h.exception == nil {
		h.exception = &ExceptionHandlingConfigurer{http: h}
		h.applied("exceptionHandling")
	}
	customizer(h.exception)
	return h
}

// ExceptionHandlingChained is the deprecated exceptionHandling().
func (h *HttpSecurity) ExceptionHandlingChained() *ExceptionHandlingConfigurer {
	h.ExceptionHandling(func(*ExceptionHandlingConfigurer) {})
	return h.exception
}

func (c *ExceptionHandlingConfigurer) And() *HttpSecurity { return c.http }

// AuthenticationEntryPoint is authenticationEntryPoint(entryPoint).
func (c *ExceptionHandlingConfigurer) AuthenticationEntryPoint(entryPoint AuthenticationEntryPoint) *ExceptionHandlingConfigurer {
	c.entryPoint = entryPoint
	return c
}

// AccessDeniedHandler is accessDeniedHandler(handler).
func (c *ExceptionHandlingConfigurer) AccessDeniedHandler(handler AccessDeniedHandler) *ExceptionHandlingConfigurer {
	c.accessDenied = handler
	return c
}

// DefaultAuthenticationEntryPointFor is defaultAuthenticationEntryPointFor(entryPoint, matcher).
func (c *ExceptionHandlingConfigurer) DefaultAuthenticationEntryPointFor(entryPoint AuthenticationEntryPoint, matcher RequestMatcher) *ExceptionHandlingConfigurer {
	c.defaults = append(c.defaults, matchedEntryPoint{matcher: matcher, entryPoint: entryPoint})
	return c
}

// Disable is exceptionHandling.disable().
func (c *ExceptionHandlingConfigurer) Disable() *HttpSecurity {
	c.http.exception = nil
	c.http.removed("exceptionHandling")
	return c.http
}

// SessionCreationPolicy is org.springframework.security.config.http.SessionCreationPolicy.
type SessionCreationPolicy struct {
	java.Object
	name string
}

func newPolicy(name string) *SessionCreationPolicy {
	p := &SessionCreationPolicy{name: name}
	p.SetSelf(p)
	return p
}

// The four policies.
var (
	SessionAlways     = newPolicy("ALWAYS")
	SessionNever      = newPolicy("NEVER")
	SessionIfRequired = newPolicy("IF_REQUIRED")
	SessionStateless  = newPolicy("STATELESS")
)

func (p *SessionCreationPolicy) Name() string     { return p.name }
func (p *SessionCreationPolicy) ToString() string { return p.name }

// SessionManagementConfigurer is the sessionManagement() configurer.
type SessionManagementConfigurer struct {
	http   *HttpSecurity
	policy *SessionCreationPolicy
	// explicit records that the application set a session option, which
	// is what makes Spring add the SessionManagementFilter.
	explicit bool
	refused  string
}

// SessionManagement is sessionManagement(Customizer).
func (h *HttpSecurity) SessionManagement(customizer func(*SessionManagementConfigurer)) *HttpSecurity {
	h.mutable()
	if h.session == nil {
		h.session = &SessionManagementConfigurer{http: h, policy: SessionIfRequired}
		h.applied("sessionManagement")
	}
	customizer(h.session)
	return h
}

// SessionManagementChained is the deprecated sessionManagement().
func (h *HttpSecurity) SessionManagementChained() *SessionManagementConfigurer {
	h.SessionManagement(func(*SessionManagementConfigurer) {})
	return h.session
}

func (c *SessionManagementConfigurer) And() *HttpSecurity { return c.http }

// SessionCreationPolicy is sessionCreationPolicy(policy).
func (c *SessionManagementConfigurer) SessionCreationPolicy(policy *SessionCreationPolicy) *SessionManagementConfigurer {
	if policy == nil {
		panic(illegalArgument("sessionCreationPolicy cannot be null"))
	}
	c.policy = policy
	c.explicit = true
	return c
}

// RequireExplicitAuthenticationStrategy is the setter of that name:
// false adds the SessionManagementFilter.
func (c *SessionManagementConfigurer) RequireExplicitAuthenticationStrategy(v bool) *SessionManagementConfigurer {
	c.explicit = !v
	return c
}

// Refuse records an option of sessionManagement this pack does not
// implement (maximumSessions, sessionFixation, invalidSessionUrl,
// sessionAuthenticationStrategy, ...): the chain will not build.
func (c *SessionManagementConfigurer) Refuse(option string) *SessionManagementConfigurer {
	c.refused = option
	return c
}

func (c *SessionManagementConfigurer) check() {
	if c.refused != "" {
		refuse("sessionManagement()." + c.refused)
	}
}

// Disable is sessionManagement.disable().
func (c *SessionManagementConfigurer) Disable() *HttpSecurity {
	c.http.session = nil
	c.http.removed("sessionManagement")
	return c.http
}

// AnonymousConfigurer is the anonymous() configurer.
type AnonymousConfigurer struct {
	http        *HttpSecurity
	key         string
	principal   any
	authorities []string
}

// Anonymous is anonymous(Customizer).
func (h *HttpSecurity) Anonymous(customizer func(*AnonymousConfigurer)) *HttpSecurity {
	h.mutable()
	if h.anonymous == nil {
		h.anonymous = &AnonymousConfigurer{http: h, principal: "anonymousUser", authorities: []string{"ROLE_ANONYMOUS"}}
		h.applied("anonymous")
	}
	customizer(h.anonymous)
	return h
}

func (c *AnonymousConfigurer) And() *HttpSecurity { return c.http }

// Disable is anonymous.disable().
func (c *AnonymousConfigurer) Disable() *HttpSecurity {
	c.http.anonymous = nil
	c.http.removed("anonymous")
	return c.http
}

// Key is anonymous.key(key).
func (c *AnonymousConfigurer) Key(key string) *AnonymousConfigurer { c.key = key; return c }

// Principal is anonymous.principal(principal).
func (c *AnonymousConfigurer) Principal(principal any) *AnonymousConfigurer {
	c.principal = principal
	return c
}

// Authorities is anonymous.authorities(String...).
func (c *AnonymousConfigurer) Authorities(authorities []string) *AnonymousConfigurer {
	c.authorities = authorities
	return c
}

func (c *AnonymousConfigurer) build() Filter {
	key := c.key
	if key == "" || key == java.NullString {
		key = c.http.config.anonymousKey
	}
	if len(c.authorities) == 0 {
		panic(illegalArgument("authorities cannot be null or empty"))
	}
	return &anonymousAuthenticationFilter{key: key, principal: c.principal, authorities: AuthorityList(c.authorities)}
}

// OAuth2ResourceServerConfigurer is oauth2ResourceServer().
// opaqueToken stays unmodelled: a chain that calls it does not convert.
type OAuth2ResourceServerConfigurer struct {
	http *HttpSecurity
	jwt  bool
}

// JwtConfigurer is the jwt() configurer. jwkSetUri and a remote fetch
// stay unmodelled; the decoder is the public-key one.
type JwtConfigurer struct {
	http *HttpSecurity
}

// OAuth2ResourceServer is oauth2ResourceServer(Customizer).
func (h *HttpSecurity) OAuth2ResourceServer(customizer func(*OAuth2ResourceServerConfigurer)) *HttpSecurity {
	h.mutable()
	if h.oauth2 == nil {
		h.oauth2 = &OAuth2ResourceServerConfigurer{http: h}
		h.applied("oauth2ResourceServer")
	}
	if customizer != nil {
		customizer(h.oauth2)
	}
	return h
}

// Jwt is oauth2ResourceServer.jwt(Customizer).
func (c *OAuth2ResourceServerConfigurer) Jwt(customizer func(*JwtConfigurer)) *OAuth2ResourceServerConfigurer {
	c.jwt = true
	if customizer != nil {
		customizer(&JwtConfigurer{http: c.http})
	}
	return c
}

// prepare is the configurer's validateConfiguration, run while the
// chain is built.
func (c *OAuth2ResourceServerConfigurer) prepare() {
	if !c.jwt {
		panic(illegalState("Jwt and Opaque Token are the only supported formats for bearer tokens in Spring Security and neither was found. Make sure to configure JWT via http.oauth2ResourceServer().jwt() or Opaque Tokens via http.oauth2ResourceServer().opaqueToken()."))
	}
	if c.http.config.jwtKey == nil {
		panic(&NotImplementedError{Member: "oauth2ResourceServer().jwt() without spring.security.oauth2.resourceserver.jwt.public-key-location (a file: RSA key); a remote jwk-set-uri is not implemented"})
	}
}

// HttpBasicConfigurer is the httpBasic() configurer.
type HttpBasicConfigurer struct {
	http   *HttpSecurity
	realm  string
	custom AuthenticationEntryPoint
}

// HttpBasic is httpBasic(Customizer).
func (h *HttpSecurity) HttpBasic(customizer func(*HttpBasicConfigurer)) *HttpSecurity {
	h.mutable()
	if h.basic == nil {
		h.basic = &HttpBasicConfigurer{http: h, realm: "Realm"}
		h.applied("httpBasic")
	}
	customizer(h.basic)
	return h
}

// HttpBasicChained is the deprecated httpBasic().
func (h *HttpSecurity) HttpBasicChained() *HttpBasicConfigurer {
	h.HttpBasic(func(*HttpBasicConfigurer) {})
	return h.basic
}

func (c *HttpBasicConfigurer) And() *HttpSecurity { return c.http }

// Disable is httpBasic.disable().
func (c *HttpBasicConfigurer) Disable() *HttpSecurity {
	c.http.basic = nil
	c.http.removed("httpBasic")
	return c.http
}

// RealmName is httpBasic.realmName(realm).
func (c *HttpBasicConfigurer) RealmName(realm string) *HttpBasicConfigurer {
	c.realm = realm
	return c
}

// AuthenticationEntryPoint is httpBasic.authenticationEntryPoint(entryPoint).
func (c *HttpBasicConfigurer) AuthenticationEntryPoint(entryPoint AuthenticationEntryPoint) *HttpBasicConfigurer {
	c.custom = entryPoint
	return c
}

// entryPoint is the entry point of the Basic filter and the default
// registered with exceptionHandling: the application's, or a bare 401
// for an XMLHttpRequest and the Basic challenge otherwise.
func (c *HttpBasicConfigurer) entryPoint() AuthenticationEntryPoint {
	if c.custom != nil {
		return c.custom
	}
	basic := NewBasicAuthenticationEntryPoint()
	basic.SetRealmName(c.realm)
	return &delegatingEntryPoint{
		entries:  []matchedEntryPoint{{matcher: xRequestedWith, entryPoint: NewHttpStatusEntryPoint(int32(401))}},
		fallback: basic,
	}
}

// CorsConfigurer is the cors() configurer.
type CorsConfigurer struct {
	http   *HttpSecurity
	source CorsConfigurationSource
	// undecided: whether Spring applied cors() when it created the
	// HttpSecurity is not known here (S32).
	undecided bool
}

// Cors is cors(Customizer). After the application's own call the
// chain has cors whatever Spring applied by itself.
func (h *HttpSecurity) Cors(customizer func(*CorsConfigurer)) *HttpSecurity {
	h.mutable()
	if h.cors == nil {
		h.cors = &CorsConfigurer{http: h}
		h.applied("cors")
	}
	h.cors.undecided = false
	customizer(h.cors)
	return h
}

// CorsChained is the deprecated cors().
func (h *HttpSecurity) CorsChained() *CorsConfigurer {
	h.Cors(func(*CorsConfigurer) {})
	return h.cors
}

func (c *CorsConfigurer) And() *HttpSecurity { return c.http }

// Disable is cors.disable().
func (c *CorsConfigurer) Disable() *HttpSecurity {
	c.http.cors = nil
	c.http.removed("cors")
	return c.http
}

// ConfigurationSource is cors.configurationSource(source).
func (c *CorsConfigurer) ConfigurationSource(source CorsConfigurationSource) *CorsConfigurer {
	c.source = source
	return c
}

func (c *CorsConfigurer) build() Filter {
	source := c.source
	if source == nil {
		// CorsConfigurer.getCorsFilter: the bean named corsFilter, then
		// the bean named corsConfigurationSource, then Spring MVC's.
		if c.http.config.args.CorsFilterBean {
			refuse("cors() without a source of its own in an application with a bean named corsFilter: Spring uses that bean as the chain's CorsFilter")
		}
		source = c.http.config.args.CorsConfigurationSource
	}
	if source == nil {
		if !c.http.config.args.MvcCorsConfigurationEmpty {
			refuse("cors() without a corsConfigurationSource bean: Spring falls back to Spring MVC's CORS configuration (@CrossOrigin, addCorsMappings)")
		}
		source = CorsConfigurationSourceFunc(func(HttpServletRequest) *CorsConfiguration { return nil })
	}
	return &corsFilter{source: source}
}

// LogoutConfigurer is the logout() configurer.
type LogoutConfigurer struct {
	http              *HttpSecurity
	logoutURL         string
	successURL        string
	successHandler    LogoutSuccessHandler
	matcher           RequestMatcher
	handlers          []LogoutHandler
	invalidateSession bool
	clearAuth         bool
	permitAll         bool
	// customSuccess: the application chose the success URL or handler,
	// so form login does not set it.
	customSuccess bool
	// deleteCookies are the cookies logout clears (CookieClearingLogoutHandler).
	deleteCookies []string
	refused       string
}

func newLogoutConfigurer(h *HttpSecurity) *LogoutConfigurer {
	return &LogoutConfigurer{http: h, logoutURL: "/logout", successURL: "/login?logout", invalidateSession: true, clearAuth: true}
}

// Logout is logout(Customizer).
func (h *HttpSecurity) Logout(customizer func(*LogoutConfigurer)) *HttpSecurity {
	h.mutable()
	if h.logout == nil {
		h.logout = newLogoutConfigurer(h)
		h.applied("logout")
	}
	customizer(h.logout)
	return h
}

func (c *LogoutConfigurer) And() *HttpSecurity { return c.http }

// Disable is logout.disable().
func (c *LogoutConfigurer) Disable() *HttpSecurity {
	c.http.logout = nil
	c.http.removed("logout")
	return c.http
}

func (c *LogoutConfigurer) LogoutUrl(url string) *LogoutConfigurer {
	c.logoutURL = url
	c.matcher = nil
	return c
}
func (c *LogoutConfigurer) LogoutRequestMatcher(m RequestMatcher) *LogoutConfigurer {
	c.matcher = m
	return c
}
func (c *LogoutConfigurer) LogoutSuccessUrl(url string) *LogoutConfigurer {
	c.successURL = url
	c.customSuccess = true
	return c
}
func (c *LogoutConfigurer) LogoutSuccessHandler(h LogoutSuccessHandler) *LogoutConfigurer {
	c.successHandler = h
	c.customSuccess = true
	return c
}

// DeleteCookies is deleteCookies(String...): a CookieClearingLogoutHandler
// added where the call is, among the application's handlers.
func (c *LogoutConfigurer) DeleteCookies(names []string) *LogoutConfigurer {
	cookies := append([]string(nil), names...)
	c.handlers = append(c.handlers, LogoutHandlerFunc(func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
		path := orEmpty(request.GetContextPath())
		if path == "" {
			path = "/"
		}
		for _, name := range cookies {
			addServletCookie(response, &cookieArgs{name: name, value: "", maxAge: 0, path: path, secure: request.IsSecure()})
		}
	}))
	return c
}
func (c *LogoutConfigurer) AddLogoutHandler(h LogoutHandler) *LogoutConfigurer {
	c.handlers = append(c.handlers, h)
	return c
}
func (c *LogoutConfigurer) InvalidateHttpSession(v bool) *LogoutConfigurer {
	c.invalidateSession = v
	return c
}
func (c *LogoutConfigurer) ClearAuthentication(v bool) *LogoutConfigurer { c.clearAuth = v; return c }

// PermitAll is logout.permitAll(): when the chain is built
// (LogoutConfigurer.init), the logout success URL and the logout
// request matcher are put first in the authorization rules, permitted
// to all (PermitAllSupport).
func (c *LogoutConfigurer) PermitAll() *LogoutConfigurer { c.permitAll = true; return c }

// PermitAllFlag is logout.permitAll(boolean).
func (c *LogoutConfigurer) PermitAllFlag(v bool) *LogoutConfigurer { c.permitAll = v; return c }

// grantPermitAll is LogoutConfigurer.init with permitAll: PermitAllSupport
// adds, each first, an exact-URL matcher of the success URL and then
// the logout request matcher.
func (c *LogoutConfigurer) grantPermitAll() {
	registry := c.http.permitAllRegistry()
	for _, m := range []RequestMatcher{exactURLMatcher(c.successURL), c.requestMatcher()} {
		registry.rules = append([]requestRule{{matcher: m, manager: permitAllManager}}, registry.rules...)
	}
}

// exactURLMatcher is PermitAllSupport.ExactUrlRequestMatcher: the
// request URI with its query string, against the URL under the context
// path.
func exactURLMatcher(url string) RequestMatcher {
	return RequestMatcherFunc(func(request HttpServletRequest) bool {
		uri := request.GetRequestURI()
		if q := request.GetQueryString(); q != java.NullString {
			uri += "?" + q
		}
		cp := orEmpty(request.GetContextPath())
		return uri == cp+url
	})
}

// requestMatcher is getLogoutRequestMatcher(http): the matcher the
// application gave, else the logout URL by POST when CSRF protection is
// on, and by GET, POST, PUT or DELETE when it is off.
func (c *LogoutConfigurer) requestMatcher() RequestMatcher {
	if c.matcher != nil {
		return c.matcher
	}
	methods := []string{"GET", "POST", "PUT", "DELETE"}
	if c.http.csrf != nil {
		methods = []string{"POST"}
	}
	var ms []RequestMatcher
	for _, m := range methods {
		pm, err := NewPathPatternMatcher(m, c.logoutURL)
		if err != nil {
			panic(illegalArgument(err.Error()))
		}
		ms = append(ms, pm)
	}
	c.matcher = OrMatcher(ms)
	return c.matcher
}

// Refuse records a logout option this pack does not implement
// (deleteCookies, ...): the chain will not build.
func (c *LogoutConfigurer) Refuse(option string) *LogoutConfigurer { c.refused = option; return c }

func (c *LogoutConfigurer) build(repository *contextRepository) Filter {
	if c.refused != "" {
		refuse("logout()." + c.refused)
	}
	matcher := c.requestMatcher()
	handlers := append([]LogoutHandler{}, c.handlers...)
	if c.http.csrf != nil {
		repo := c.http.csrf.repository
		handlers = append(handlers, LogoutHandlerFunc(func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
			repo.SaveToken(nil, request, response)
		}))
	}
	invalidate, clearAuth := c.invalidateSession, c.clearAuth
	handlers = append(handlers, LogoutHandlerFunc(func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
		// SecurityContextLogoutHandler.
		if invalidate {
			if s := request.GetSession(false); s != nil {
				s.Invalidate()
			}
		}
		context := GetContext(th)
		ClearContext(th)
		if clearAuth {
			context.SetAuthentication(nil)
		}
		repository.save(NewSecurityContext(), request)
	}))
	// LogoutSuccessEventPublishingLogoutHandler.
	config := c.http.config
	handlers = append(handlers, LogoutHandlerFunc(func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
		if a != nil {
			config.publishEvent(th, newLogoutSuccessEvent(a))
		}
	}))
	success := c.successHandler
	if success == nil {
		successURL := c.successURL
		redirect := LogoutSuccessHandlerFunc(func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
			if response.IsCommitted() {
				return
			}
			response.SendRedirect(orEmpty(request.GetContextPath()) + successURL)
		})
		success = redirect
		if c.http.basic != nil {
			// HttpBasicConfigurer registers a 204 for clients that are not browsers.
			preferred := basicPreferredMatcher()
			success = LogoutSuccessHandlerFunc(func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
				if preferred.Matches(request) {
					response.SetStatus(204)
					return
				}
				redirect(th, request, response, a)
			})
		}
	}
	return &logoutFilter{matcher: matcher, handlers: handlers, success: success}
}

// RequestCacheConfigurer is requestCache()'s configurer: disabling it is
// implemented; another RequestCache is refused by name.
type RequestCacheConfigurer struct{ http *HttpSecurity }

// RequestCache is requestCache(Customizer).
func (h *HttpSecurity) RequestCache(customizer func(*RequestCacheConfigurer)) *HttpSecurity {
	h.mutable()
	customizer(&RequestCacheConfigurer{http: h})
	return h
}

// Disable is requestCache.disable().
func (c *RequestCacheConfigurer) Disable() *HttpSecurity { return c.http.RequestCacheDisable() }

// SetRequestCache is requestCache.requestCache(RequestCache): refused.
func (c *RequestCacheConfigurer) SetRequestCache(any) *RequestCacheConfigurer {
	refuse("requestCache().requestCache(RequestCache)")
	return c
}

// RequestCacheDisable is requestCache(RequestCacheConfigurer::disable).
func (h *HttpSecurity) RequestCacheDisable() *HttpSecurity {
	h.mutable()
	h.requestCacheOn = false
	h.removed("requestCache")
	return h
}

// BootDefaultSecurityFilterChain is the chain of Spring Boot's
// SecurityFilterChainConfiguration, used when the application declares
// no SecurityFilterChain: every request authenticated, form login and
// HTTP Basic. Its form login has the generated login page, which is not
// implemented, so this refuses.
func BootDefaultSecurityFilterChain(http *HttpSecurity) (chain *DefaultSecurityFilterChain, err error) {
	defer func() {
		if r := recover(); r != nil {
			refusal, ok := r.(*NotImplementedError)
			if !ok {
				panic(r)
			}
			err = refusal
		}
	}()
	http.AuthorizeHttpRequests(func(auth *AuthorizeHttpRequestsConfigurer) { auth.AnyRequest().Authenticated() })
	http.FormLogin(func(*FormLoginConfigurer) {})
	http.HttpBasic(func(*HttpBasicConfigurer) {})
	return http.Build(), nil
}

// AbstractHttpConfigurer is what the configurers have in common for a
// method reference: http.csrf(AbstractHttpConfigurer::disable).
type AbstractHttpConfigurer interface {
	Disable() *HttpSecurity
}
