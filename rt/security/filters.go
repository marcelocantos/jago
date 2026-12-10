// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// The standard filters, in the order FilterOrderRegistration gives
// them. An application filter is placed relative to these classes
// (addFilterBefore, addFilterAfter, addFilterAt); the classes that
// this pack does not implement keep their place in the order so that
// placement relative to them is still right.
var standardFilterOrder = func() map[string]int {
	names := []string{
		"org.springframework.security.web.session.DisableEncodeUrlFilter",
		"org.springframework.security.web.session.ForceEagerSessionCreationFilter",
		"org.springframework.security.web.access.channel.ChannelProcessingFilter",
		"org.springframework.security.web.transport.HttpsRedirectFilter",
		"",
		"org.springframework.security.web.context.request.async.WebAsyncManagerIntegrationFilter",
		"org.springframework.security.web.context.SecurityContextHolderFilter",
		"org.springframework.security.web.context.SecurityContextPersistenceFilter",
		"org.springframework.security.web.header.HeaderWriterFilter",
		"org.springframework.web.filter.CorsFilter",
		"org.springframework.security.web.csrf.CsrfFilter",
		"org.springframework.security.web.authentication.logout.LogoutFilter",
		"org.springframework.security.oauth2.client.web.OAuth2AuthorizationRequestRedirectFilter",
		"org.springframework.security.saml2.provider.service.web.Saml2WebSsoAuthenticationRequestFilter",
		"org.springframework.security.web.authentication.ott.GenerateOneTimeTokenFilter",
		"org.springframework.security.web.authentication.preauth.x509.X509AuthenticationFilter",
		"org.springframework.security.web.authentication.preauth.AbstractPreAuthenticatedProcessingFilter",
		"org.springframework.security.cas.web.CasAuthenticationFilter",
		"org.springframework.security.oauth2.client.web.OAuth2LoginAuthenticationFilter",
		"org.springframework.security.saml2.provider.service.web.authentication.Saml2WebSsoAuthenticationFilter",
		"org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter",
		"org.springframework.security.web.authentication.ott.OneTimeTokenAuthenticationFilter",
		"",
		"org.springframework.security.web.authentication.ui.DefaultResourcesFilter",
		"org.springframework.security.web.authentication.ui.DefaultLoginPageGeneratingFilter",
		"org.springframework.security.web.authentication.ui.DefaultLogoutPageGeneratingFilter",
		"org.springframework.security.web.authentication.ui.DefaultOneTimeTokenSubmitPageGeneratingFilter",
		"org.springframework.security.web.session.ConcurrentSessionFilter",
		"org.springframework.security.web.authentication.www.DigestAuthenticationFilter",
		"org.springframework.security.oauth2.server.resource.web.authentication.BearerTokenAuthenticationFilter",
		"org.springframework.security.web.authentication.www.BasicAuthenticationFilter",
		"org.springframework.security.web.authentication.AuthenticationFilter",
		"org.springframework.security.web.savedrequest.RequestCacheAwareFilter",
		"org.springframework.security.web.servletapi.SecurityContextHolderAwareRequestFilter",
		"org.springframework.security.web.jaasapi.JaasApiIntegrationFilter",
		"org.springframework.security.web.authentication.rememberme.RememberMeAuthenticationFilter",
		"org.springframework.security.web.authentication.AnonymousAuthenticationFilter",
		"org.springframework.security.oauth2.client.web.OAuth2AuthorizationCodeGrantFilter",
		"org.springframework.security.web.session.SessionManagementFilter",
		"org.springframework.security.web.access.ExceptionTranslationFilter",
		"org.springframework.security.web.access.intercept.FilterSecurityInterceptor",
		"org.springframework.security.web.access.intercept.AuthorizationFilter",
		"org.springframework.security.web.authentication.switchuser.SwitchUserFilter",
	}
	order := map[string]int{}
	for i, n := range names {
		if n != "" {
			order[n] = (i + 1) * 100
		}
	}
	return order
}()

const securityPackage = "org.springframework.security.web."

// passFilter is a filter with no behaviour this pack reproduces
// (DisableEncodeUrlFilter, WebAsyncManagerIntegrationFilter,
// SecurityContextHolderAwareRequestFilter): it keeps its place in the
// chain and its name in FilterClassNames.
type passFilter struct{}

func (passFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	chain.DoFilter(th, request, response)
}

// forceEagerSessionFilter is ForceEagerSessionCreationFilter.
type forceEagerSessionFilter struct{}

func (forceEagerSessionFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	oncePerRequest(th, request, response, chain, &onceArgs{
		name: securityPackage + "session.ForceEagerSessionCreationFilter",
		filter: func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
			request.GetSession(true)
			chain.DoFilter(th, request, response)
		},
	})
}

// contextRepository is SecurityContextRepository as this pack
// configures it: the request attribute always, the session when the
// policy allows.
type contextRepository struct {
	// session reads and writes the HTTP session.
	session bool
	// allowSessionCreation lets saving create the session.
	allowSessionCreation bool
}

const (
	requestContextAttribute = "org.springframework.security.web.context.RequestAttributeSecurityContextRepository.SPRING_SECURITY_CONTEXT"
	sessionContextAttribute = "SPRING_SECURITY_CONTEXT"
)

// deferred is DelegatingSecurityContextRepository.loadDeferredContext
// over the session repository, then the request-attribute repository:
// each is read only when the context is first asked for.
func (r *contextRepository) deferred(request HttpServletRequest) func() SecurityContext {
	var loaded SecurityContext
	return func() SecurityContext {
		if loaded != nil {
			return loaded
		}
		if r.session {
			if s := request.GetSession(false); s != nil {
				if ctx, ok := s.GetAttribute(sessionContextAttribute).(SecurityContext); ok && ctx != nil {
					loaded = ctx
					return loaded
				}
			}
		}
		if ctx, ok := request.GetAttribute(requestContextAttribute).(SecurityContext); ok && ctx != nil {
			loaded = ctx
			return loaded
		}
		loaded = NewSecurityContext()
		return loaded
	}
}

// save is DelegatingSecurityContextRepository.saveContext.
func (r *contextRepository) save(context SecurityContext, request HttpServletRequest) {
	if r.session {
		if context.GetAuthentication() == nil {
			if s := request.GetSession(false); s != nil {
				s.RemoveAttribute(sessionContextAttribute)
			}
		} else if s := request.GetSession(r.allowSessionCreation); s != nil {
			s.SetAttribute(sessionContextAttribute, context)
		}
	}
	request.SetAttribute(requestContextAttribute, context)
}

// securityContextHolderFilter is SecurityContextHolderFilter.
type securityContextHolderFilter struct {
	repository *contextRepository
}

const contextHolderFilterApplied = securityPackage + "context.SecurityContextHolderFilter.APPLIED"

func (f *securityContextHolderFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	if request.GetAttribute(contextHolderFilterApplied) != nil {
		chain.DoFilter(th, request, response)
		return
	}
	request.SetAttribute(contextHolderFilterApplied, true)
	defer func() {
		ClearContext(th)
		request.RemoveAttribute(contextHolderFilterApplied)
	}()
	setDeferredContext(th, f.repository.deferred(request))
	chain.DoFilter(th, request, response)
}

// headerWriter writes one group of response headers.
type headerWriter func(request HttpServletRequest, response HttpServletResponse)

// staticHeader is StaticHeadersWriter for one header: written unless
// the response already has it.
func staticHeader(name string, values ...string) headerWriter {
	return func(request HttpServletRequest, response HttpServletResponse) {
		if response.ContainsHeader(name) {
			return
		}
		for _, v := range values {
			response.AddHeader(name, v)
		}
	}
}

// cacheControlWriter is CacheControlHeadersWriter.
func cacheControlWriter(request HttpServletRequest, response HttpServletResponse) {
	if response.ContainsHeader("Cache-Control") || response.ContainsHeader("Expires") || response.ContainsHeader("Pragma") || response.GetStatus() == 304 {
		return
	}
	response.SetHeader("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate")
	response.SetHeader("Pragma", "no-cache")
	response.SetHeader("Expires", "0")
}

// hstsWriter is HstsHeaderWriter: only for secure requests.
func hstsWriter(maxAge int64, includeSubDomains, preload bool) headerWriter {
	value := "max-age=" + java.LongToString(maxAge)
	if includeSubDomains {
		value += " ; includeSubDomains"
	}
	if preload {
		value += " ; preload"
	}
	return func(request HttpServletRequest, response HttpServletResponse) {
		if request.IsSecure() && !response.ContainsHeader("Strict-Transport-Security") {
			response.SetHeader("Strict-Transport-Security", value)
		}
	}
}

// headerWriterFilter is HeaderWriterFilter: the headers are written
// when the response is about to be committed (sendError, sendRedirect,
// a flush) and otherwise at the end of the filter, so a handler's own
// headers win.
type headerWriterFilter struct {
	writers []headerWriter
}

// headerWriterResponse is HeaderWriterFilter.HeaderWriterResponse.
type headerWriterResponse struct {
	HttpServletResponse
	request HttpServletRequest
	writers []headerWriter
	written bool
}

func (r *headerWriterResponse) wrapped() HttpServletResponse { return r.HttpServletResponse }

func (r *headerWriterResponse) writeHeaders() {
	if r.written {
		return
	}
	r.written = true
	for _, w := range r.writers {
		w(r.request, r.HttpServletResponse)
	}
}

func (r *headerWriterResponse) SendError(sc int32, message string) {
	r.writeHeaders()
	r.HttpServletResponse.SendError(sc, message)
}

func (r *headerWriterResponse) SendRedirect(location string) {
	r.writeHeaders()
	r.HttpServletResponse.SendRedirect(location)
}

func (r *headerWriterResponse) GetWriter() PrintWriter {
	return &flushWatcher{PrintWriter: r.HttpServletResponse.GetWriter(), before: r.writeHeaders}
}

// flushWatcher runs before ahead of a flush, which commits.
type flushWatcher struct {
	PrintWriter
	before func()
}

func (w *flushWatcher) Flush() {
	w.before()
	w.PrintWriter.Flush()
}

func (f *headerWriterFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	oncePerRequest(th, request, response, chain, &onceArgs{
		name: securityPackage + "header.HeaderWriterFilter",
		filter: func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
			wrapped := &headerWriterResponse{HttpServletResponse: response, request: request, writers: f.writers}
			defer wrapped.writeHeaders()
			chain.DoFilter(th, request, wrapped)
		},
	})
}

// logoutFilter is LogoutFilter with SecurityContextLogoutHandler and
// the configured success handler.
type logoutFilter struct {
	matcher  RequestMatcher
	handlers []LogoutHandler
	success  LogoutSuccessHandler
}

// LogoutHandler is org.springframework.security.web.authentication.logout.LogoutHandler.
type LogoutHandler interface {
	Logout(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication)
}

// LogoutHandlerFunc adapts a function (a lambda) to LogoutHandler.
type LogoutHandlerFunc func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication)

func (f LogoutHandlerFunc) Logout(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
	f(th, request, response, a)
}

// LogoutSuccessHandler is org.springframework.security.web.authentication.logout.LogoutSuccessHandler.
type LogoutSuccessHandler interface {
	OnLogoutSuccess(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication)
}

// LogoutSuccessHandlerFunc adapts a function (a lambda) to LogoutSuccessHandler.
type LogoutSuccessHandlerFunc func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication)

func (f LogoutSuccessHandlerFunc) OnLogoutSuccess(th *java.Thread, request HttpServletRequest, response HttpServletResponse, a Authentication) {
	f(th, request, response, a)
}

func (f *logoutFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	if !f.matcher.Matches(request) {
		chain.DoFilter(th, request, response)
		return
	}
	auth := currentAuthentication(th)
	for _, h := range f.handlers {
		h.Logout(th, request, response, auth)
	}
	f.success.OnLogoutSuccess(th, request, response, auth)
}

// basicAuthenticationFilter is BasicAuthenticationFilter.
type basicAuthenticationFilter struct {
	manager    AuthenticationManager
	entryPoint AuthenticationEntryPoint
	// repository is where a successful authentication is saved: the
	// request attribute unless the application gave httpBasic a
	// SecurityContextRepository.
	repository *contextRepository
}

func (f *basicAuthenticationFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	oncePerRequest(th, request, response, chain, &onceArgs{
		name:   securityPackage + "authentication.www.BasicAuthenticationFilter",
		filter: f.doFilterInternal,
	})
}

// basicCredentials is BasicAuthenticationConverter.convert: nil when
// the request carries no Basic credentials; it panics with
// BadCredentialsException when they are malformed.
func basicCredentials(request HttpServletRequest) *UsernamePasswordAuthenticationToken {
	h, ok := header(request, "Authorization")
	if !ok {
		return nil
	}
	h = java.StringTrim(h)
	if !startsWithIgnoreCase(h, "Basic") {
		return nil
	}
	if equalsIgnoreCase(h, "Basic") {
		panic(newBadCredentials("Empty basic authentication token"))
	}
	// header.substring(6).getBytes(UTF_8), base64-decoded, then
	// new String(decoded, UTF_8): the JDK's decoder, malformed bytes
	// replaced as the JVM replaces them.
	decoded, msg := base64DecodeStrict(string(utf8GetBytes(java.StringSubstringFrom(h, 6))))
	if msg != "" {
		panic(newBadCredentials("Failed to decode basic authentication token"))
	}
	token := decodeUTF8(decoded)
	delim := strings.IndexByte(token, ':')
	if delim == -1 {
		panic(newBadCredentials("Invalid basic authentication token"))
	}
	result := NewUsernamePasswordAuthenticationToken(token[:delim], token[delim+1:])
	result.SetDetails(BuildDetails(request))
	return result
}

func (f *basicAuthenticationFilter) doFilterInternal(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	failed := attempt(func() {
		authRequest := basicCredentials(request)
		if authRequest == nil {
			return
		}
		username := authRequest.GetName()
		existing := currentAuthentication(th)
		required := existing == nil || existing.GetName() != username || !existing.IsAuthenticated() || isAnonymous(existing)
		if required {
			result := f.manager.Authenticate(th, authRequest)
			context := NewSecurityContext()
			context.SetAuthentication(result)
			SetContext(th, context)
			f.repository.save(context, request)
		}
	})
	if failed != nil {
		ClearContext(th)
		f.entryPoint.Commence(th, request, response, failed.As_AuthenticationException())
		return
	}
	chain.DoFilter(th, request, response)
}

// requestCacheAwareFilter is RequestCacheAwareFilter.
type requestCacheAwareFilter struct {
	cache *requestCache
}

func (f *requestCacheAwareFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	f.cache.matchingRequest(request)
	chain.DoFilter(th, request, response)
}

// anonymousAuthenticationFilter is AnonymousAuthenticationFilter: an
// empty context gets an anonymous token, decided when the context is
// first read.
type anonymousAuthenticationFilter struct {
	key         string
	principal   any
	authorities java.List
}

func (f *anonymousAuthenticationFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	current := deferredContext(th)
	var resolved SecurityContext
	setDeferredContext(th, func() SecurityContext {
		if resolved != nil {
			return resolved
		}
		ctx := current()
		if ctx.GetAuthentication() != nil {
			resolved = ctx
			return resolved
		}
		token := NewAnonymousAuthenticationToken(f.key, f.principal, f.authorities)
		token.SetDetails(BuildDetails(request))
		anonymous := NewSecurityContext()
		anonymous.SetAuthentication(token)
		resolved = anonymous
		return resolved
	})
	chain.DoFilter(th, request, response)
}

// sessionManagementFilter is SessionManagementFilter, which a chain has
// only when the application set a session option explicitly (calling
// sessionCreationPolicy is enough). An authentication made during the
// request and not yet in the session gets the session-fixation
// protection (a new session id when the client's session is valid),
// the CSRF token is renewed, and the context is saved to the session
// when the policy allows one.
type sessionManagementFilter struct {
	repository *contextRepository
	stateless  bool
	csrf       *CsrfConfigurer
}

const sessionManagementFilterApplied = "__spring_security_session_mgmt_filter_applied"

func (f *sessionManagementFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	if request.GetAttribute(sessionManagementFilterApplied) != nil {
		chain.DoFilter(th, request, response)
		return
	}
	request.SetAttribute(sessionManagementFilterApplied, true)
	contains := false
	if !f.stateless {
		if s := request.GetSession(false); s != nil {
			contains = s.GetAttribute(sessionContextAttribute) != nil
		}
	}
	if !contains {
		context := GetContext(th)
		if isAuthenticated(context.GetAuthentication()) {
			// ChangeSessionIdAuthenticationStrategy.
			if request.GetSession(false) != nil && request.IsRequestedSessionIdValid() {
				request.ChangeSessionId()
			}
			// CsrfAuthenticationStrategy.
			if f.csrf != nil && f.csrf.repository.LoadToken(request) != nil {
				f.csrf.repository.SaveToken(nil, request, response)
				deferred := &deferredCsrfToken{repository: f.csrf.repository, request: request, response: response}
				f.csrf.handler.Handle(request, response, deferred.get)
			}
			if !f.stateless {
				if s := request.GetSession(f.repository.allowSessionCreation); s != nil {
					s.SetAttribute(sessionContextAttribute, context)
				}
			}
		}
	}
	chain.DoFilter(th, request, response)
}

// exceptionTranslationFilter is ExceptionTranslationFilter.
type exceptionTranslationFilter struct {
	entryPoint   AuthenticationEntryPoint
	accessDenied AccessDeniedHandler
	cache        *requestCache
}

func (f *exceptionTranslationFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		t := java.Caught(r)
		if t == nil {
			panic(r)
		}
		chainOf := causeChain(t)
		var authEx isAuthenticationException
		var deniedEx isAccessDeniedException
		if a, ok := firstOf[isAuthenticationException](chainOf); ok {
			authEx = a
		} else if d, ok := firstOf[isAccessDeniedException](chainOf); ok {
			deniedEx = d
		} else {
			panic(r)
		}
		if response.IsCommitted() {
			panic(java.New2((*servletException).InitMC,
				"Unable to handle the Spring Security Exception because the response is already committed.", t))
		}
		if authEx != nil {
			f.startAuthentication(th, request, response, authEx.As_AuthenticationException())
			return
		}
		auth := currentAuthentication(th)
		if isAnonymous(auth) || isRememberMe(auth) {
			f.startAuthentication(th, request, response,
				&newInsufficientAuthentication("Full authentication is required to access this resource").AuthenticationException)
			return
		}
		f.accessDenied.Handle(th, request, response, deniedEx.As_AccessDeniedException())
	}()
	chain.DoFilter(th, request, response)
}

func (f *exceptionTranslationFilter) startAuthentication(th *java.Thread, request HttpServletRequest, response HttpServletResponse, reason *AuthenticationException) {
	SetContext(th, NewSecurityContext())
	f.cache.saveRequest(request)
	f.entryPoint.Commence(th, request, response, reason)
}

// authorizationFilter is AuthorizationFilter.
type authorizationFilter struct {
	manager AuthorizationManager
	// deniedMessage is the message of the exception a denial raises.
	deniedMessage string
	// legacy marks FilterSecurityInterceptor (authorizeRequests).
	legacy bool
}

const authorizationFilterApplied = securityPackage + "access.intercept.AuthorizationFilter.APPLIED"

func (f *authorizationFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	request.SetAttribute(authorizationFilterApplied, true)
	defer request.RemoveAttribute(authorizationFilterApplied)
	decision := f.manager.Check(th, func() Authentication {
		a := currentAuthentication(th)
		if a == nil {
			panic(java.New1((*AuthenticationCredentialsNotFoundException).InitM,
				"An Authentication object was not found in the SecurityContext"))
		}
		return a
	}, &RequestAuthorizationContext{request: request})
	if decision != nil && !decision.IsGranted() {
		if f.legacy {
			panic(newAccessDenied(f.deniedMessage))
		}
		panic(newAuthorizationDenied(f.deniedMessage))
	}
	chain.DoFilter(th, request, response)
}
