// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"github.com/marcelocantos/jago/rt/java"
)

// Form login: FormLoginConfigurer (AbstractAuthenticationFilterConfigurer),
// UsernamePasswordAuthenticationFilter (AbstractAuthenticationProcessingFilter),
// LoginUrlAuthenticationEntryPoint, SavedRequestAwareAuthenticationSuccessHandler
// and SimpleUrlAuthenticationFailureHandler, and the session strategy a
// login runs (ChangeSessionIdAuthenticationStrategy, CsrfAuthenticationStrategy).
// Held to testdata/requests/form.txt and the reviewer's adv-reitti.
//
// The login page Spring generates when the application names none
// (DefaultLoginPageGeneratingFilter) is refused by name.

// AuthenticationSuccessHandler is org.springframework.security.web.authentication.AuthenticationSuccessHandler.
type AuthenticationSuccessHandler interface {
	OnAuthenticationSuccess(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication)
}

// AuthenticationSuccessHandlerFunc adapts a lambda.
type AuthenticationSuccessHandlerFunc func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication)

func (f AuthenticationSuccessHandlerFunc) OnAuthenticationSuccess(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication) {
	f(th, request, response, authentication)
}

// AuthenticationFailureHandler is org.springframework.security.web.authentication.AuthenticationFailureHandler.
type AuthenticationFailureHandler interface {
	OnAuthenticationFailure(th *java.Thread, request HttpServletRequest, response HttpServletResponse, exception *AuthenticationException)
}

// AuthenticationFailureHandlerFunc adapts a lambda.
type AuthenticationFailureHandlerFunc func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, exception *AuthenticationException)

func (f AuthenticationFailureHandlerFunc) OnAuthenticationFailure(th *java.Thread, request HttpServletRequest, response HttpServletResponse, exception *AuthenticationException) {
	f(th, request, response, exception)
}

// FormLoginConfigurer is the formLogin() configurer.
type FormLoginConfigurer struct {
	http               *HttpSecurity
	loginPage          string
	customLoginPage    bool
	loginProcessingURL string
	usernameParameter  string
	passwordParameter  string
	successHandler     AuthenticationSuccessHandler
	defaultTargetURL   string
	alwaysUseDefault   bool
	failureHandler     AuthenticationFailureHandler
	failureURL         string
	permitAll          bool
}

// FormLogin is formLogin(Customizer).
func (h *HttpSecurity) FormLogin(customizer func(*FormLoginConfigurer)) *HttpSecurity {
	h.mutable()
	if h.formLogin == nil {
		h.formLogin = &FormLoginConfigurer{http: h, loginPage: "/login", usernameParameter: "username", passwordParameter: "password", defaultTargetURL: "/"}
		h.applied("formLogin")
	}
	customizer(h.formLogin)
	return h
}

// Disable is formLogin.disable().
func (c *FormLoginConfigurer) Disable() *HttpSecurity {
	c.http.formLogin = nil
	c.http.removed("formLogin")
	return c.http
}

// LoginPage is loginPage(String): a page the application serves.
// As Spring does when it is called, the logout success URL becomes
// loginPage + "?logout" unless the application chose one.
func (c *FormLoginConfigurer) LoginPage(page string) *FormLoginConfigurer {
	c.loginPage = page
	c.customLoginPage = true
	c.updateDefaults()
	return c
}

func (c *FormLoginConfigurer) LoginProcessingUrl(url string) *FormLoginConfigurer {
	c.loginProcessingURL = url
	return c
}

func (c *FormLoginConfigurer) UsernameParameter(name string) *FormLoginConfigurer {
	c.usernameParameter = name
	return c
}

func (c *FormLoginConfigurer) PasswordParameter(name string) *FormLoginConfigurer {
	c.passwordParameter = name
	return c
}

// SuccessHandler is successHandler(AuthenticationSuccessHandler).
func (c *FormLoginConfigurer) SuccessHandler(h AuthenticationSuccessHandler) *FormLoginConfigurer {
	c.successHandler = h
	return c
}

// DefaultSuccessUrl is defaultSuccessUrl(String).
func (c *FormLoginConfigurer) DefaultSuccessUrl(url string) *FormLoginConfigurer {
	return c.DefaultSuccessUrlAlways(url, false)
}

// DefaultSuccessUrlAlways is defaultSuccessUrl(String, boolean).
func (c *FormLoginConfigurer) DefaultSuccessUrlAlways(url string, always bool) *FormLoginConfigurer {
	c.defaultTargetURL, c.alwaysUseDefault = url, always
	c.successHandler = nil
	return c
}

// FailureUrl is failureUrl(String).
func (c *FormLoginConfigurer) FailureUrl(url string) *FormLoginConfigurer {
	c.failureHandler, c.failureURL = nil, url
	return c
}

// FailureHandler is failureHandler(AuthenticationFailureHandler).
func (c *FormLoginConfigurer) FailureHandler(h AuthenticationFailureHandler) *FormLoginConfigurer {
	c.failureHandler, c.failureURL = h, ""
	return c
}

// PermitAll is permitAll(): the login page, the processing URL and the
// failure URL are permitted to all when the chain is built.
func (c *FormLoginConfigurer) PermitAll() *FormLoginConfigurer { c.permitAll = true; return c }

// PermitAllFlag is permitAll(boolean).
func (c *FormLoginConfigurer) PermitAllFlag(v bool) *FormLoginConfigurer { c.permitAll = v; return c }

// updateDefaults is updateAuthenticationDefaults.
func (c *FormLoginConfigurer) updateDefaults() {
	if c.loginProcessingURL == "" {
		c.loginProcessingURL = c.loginPage
	}
	if c.failureHandler == nil && c.failureURL == "" {
		c.failureURL = c.loginPage + "?error"
	}
	if l := c.http.logout; l != nil && !l.customSuccess {
		l.successURL = c.loginPage + "?logout"
	}
}

// init is the configurer's init: defaults, permitAll, and the entry
// point registered for browsers.
func (c *FormLoginConfigurer) init() {
	if !c.customLoginPage {
		refuse("formLogin() without loginPage(...) (the login page Spring Security generates)")
	}
	c.updateDefaults()
	if c.permitAll {
		registry := c.http.permitAllRegistry()
		for _, url := range []string{c.loginPage, c.loginProcessingURL, c.failureURL} {
			if url != "" {
				registry.rules = append([]requestRule{{matcher: exactURLMatcher(url), manager: permitAllManager}}, registry.rules...)
			}
		}
	}
}

// entryPoint is the LoginUrlAuthenticationEntryPoint of the login page.
func (c *FormLoginConfigurer) entryPoint() AuthenticationEntryPoint {
	return NewLoginUrlAuthenticationEntryPoint(c.loginPage)
}

// entryPointMatcher is getAuthenticationEntryPointMatcher: not an
// XMLHttpRequest, and a browser's media types.
func formEntryPointMatcher() RequestMatcher {
	media := &mediaTypeMatcher{ignoreAll: true, matching: []mediaType{
		mt("application/xhtml+xml"), mt("image/*"), mt("text/html"), mt("text/plain"),
	}}
	return AndMatcher([]RequestMatcher{NotMatcher(xRequestedWith), media})
}

// LoginUrlAuthenticationEntryPoint redirects to the login page.
type LoginUrlAuthenticationEntryPoint struct {
	java.Object
	loginFormURL string
}

// NewLoginUrlAuthenticationEntryPoint is `new LoginUrlAuthenticationEntryPoint(loginFormUrl)`.
func NewLoginUrlAuthenticationEntryPoint(loginFormURL string) *LoginUrlAuthenticationEntryPoint {
	e := &LoginUrlAuthenticationEntryPoint{loginFormURL: loginFormURL}
	e.SetSelf(e)
	return e
}

// Commence redirects: Spring Security 6 builds the absolute URL itself
// (favorRelativeUris false); 7 passes the context-relative one, which
// the container makes absolute or not.
func (e *LoginUrlAuthenticationEntryPoint) Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AuthenticationException) {
	url := e.loginFormURL
	if !isAbsoluteURL(url) && line().major < 7 {
		url = absoluteURL(request, orEmpty(request.GetContextPath())+url)
		response.SendRedirect(url)
		return
	}
	sendRedirect(request, response, url)
}

// absoluteURL is RedirectUrlBuilder over the request's scheme, server
// name and port.
func absoluteURL(request HttpServletRequest, path string) string {
	scheme := request.GetScheme()
	port := request.GetServerPort()
	url := scheme + "://" + request.GetServerName()
	if !(scheme == "http" && port == 80) && !(scheme == "https" && port == 443) {
		url += ":" + java.IntToString(port)
	}
	return url + path
}

// isAbsoluteURL is UrlUtils.isAbsoluteUrl: a scheme followed by "://".
func isAbsoluteURL(url string) bool {
	return absoluteURLPattern.Matcher(url).Matches()
}

var absoluteURLPattern = java.PatternCompileFlags(`\A[a-z0-9.+-]+://.*`, java.PatternCaseInsensitive)

// sendRedirect is DefaultRedirectStrategy.sendRedirect: a relative URL
// is put under the context path; the container makes it absolute.
func sendRedirect(request HttpServletRequest, response HttpServletResponse, url string) {
	if !isAbsoluteURL(url) {
		url = orEmpty(request.GetContextPath()) + url
	}
	response.SendRedirect(url)
}

const (
	authenticationExceptionAttribute = "SPRING_SECURITY_LAST_EXCEPTION"
)

// usernamePasswordFilter is UsernamePasswordAuthenticationFilter.
type usernamePasswordFilter struct {
	matcher            RequestMatcher
	usernameParameter  string
	passwordParameter  string
	manager            AuthenticationManager
	fixation, csrf     bool
	csrfConfigurer     *CsrfConfigurer
	repository         *contextRepository
	success            AuthenticationSuccessHandler
	failure            AuthenticationFailureHandler
	publish            func(th *java.Thread, event any)
}

func (f *usernamePasswordFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	if !f.matcher.Matches(request) {
		chain.DoFilter(th, request, response)
		return
	}
	var result Authentication
	failed := attempt(func() {
		if request.GetMethod() != "POST" {
			panic(java.New1((*AuthenticationServiceException).InitM, "Authentication method not supported: "+request.GetMethod()))
		}
		username := request.GetParameter(f.usernameParameter)
		if username == java.NullString {
			username = ""
		} else {
			username = java.StringTrim(username)
		}
		password := request.GetParameter(f.passwordParameter)
		if password == java.NullString {
			password = ""
		}
		token := NewUsernamePasswordAuthenticationToken(username, password)
		token.SetDetails(BuildDetails(request))
		result = f.manager.Authenticate(th, token)
		// The session strategy: a new session id for a session the
		// client already had, then the CSRF token renewed.
		if f.fixation && request.GetSession(false) != nil && request.IsRequestedSessionIdValid() {
			request.ChangeSessionId()
			f.publishEvent(th, newSessionFixationProtectionEvent(result))
		}
		if f.csrf && f.csrfConfigurer.repository.LoadToken(request) != nil {
			f.csrfConfigurer.repository.SaveToken(nil, request, response)
			deferred := &deferredCsrfToken{repository: f.csrfConfigurer.repository, request: request, response: response}
			f.csrfConfigurer.handler.Handle(request, response, deferred.get)
		}
	})
	if failed != nil {
		ClearContext(th)
		f.failure.OnAuthenticationFailure(th, request, response, failed.As_AuthenticationException())
		return
	}
	context := NewSecurityContext()
	context.SetAuthentication(result)
	SetContext(th, context)
	f.repository.save(context, request)
	f.publishEvent(th, newInteractiveAuthenticationSuccessEvent(result))
	f.success.OnAuthenticationSuccess(th, request, response, result)
}

func (f *usernamePasswordFilter) publishEvent(th *java.Thread, event any) {
	if f.publish != nil {
		f.publish(th, event)
	}
}

// savedRequestAwareSuccessHandler is SavedRequestAwareAuthenticationSuccessHandler.
type savedRequestAwareSuccessHandler struct {
	java.Object
	cache            *requestCache
	defaultTargetURL string
	alwaysUseDefault bool
}

func (h *savedRequestAwareSuccessHandler) OnAuthenticationSuccess(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authentication Authentication) {
	if !h.alwaysUseDefault && h.cache != nil {
		if s := request.GetSession(false); s != nil {
			if saved, ok := s.GetAttribute(savedRequestAttribute).(*savedRequest); ok && saved != nil {
				s.RemoveAttribute(authenticationExceptionAttribute)
				sendRedirect(request, response, saved.redirectURL)
				return
			}
		}
	}
	// SimpleUrlAuthenticationSuccessHandler.
	if h.alwaysUseDefault && h.cache != nil {
		if s := request.GetSession(false); s != nil {
			s.RemoveAttribute(savedRequestAttribute)
		}
	}
	if !response.IsCommitted() {
		sendRedirect(request, response, h.defaultTargetURL)
	}
	if s := request.GetSession(false); s != nil {
		s.RemoveAttribute(authenticationExceptionAttribute)
	}
}

// urlFailureHandler is SimpleUrlAuthenticationFailureHandler with a URL:
// the exception kept in the session, then the redirect.
type urlFailureHandler struct {
	java.Object
	url string
}

func (h *urlFailureHandler) OnAuthenticationFailure(th *java.Thread, request HttpServletRequest, response HttpServletResponse, exception *AuthenticationException) {
	request.GetSession(true).SetAttribute(authenticationExceptionAttribute, exception.Self())
	sendRedirect(request, response, h.url)
}

// build is the configurer's configure: the filter.
func (c *FormLoginConfigurer) build(manager AuthenticationManager, cache *requestCache, repository *contextRepository) Filter {
	matcher, err := NewPathPatternMatcher("POST", c.loginProcessingURL)
	if err != nil {
		panic(illegalArgument(err.Error()))
	}
	if line().major < 7 {
		matcher, err = NewAntPathRequestMatcher("POST", c.loginProcessingURL)
		if err != nil {
			panic(illegalArgument(err.Error()))
		}
	}
	success := c.successHandler
	if success == nil {
		success = &savedRequestAwareSuccessHandler{cache: cache, defaultTargetURL: c.defaultTargetURL, alwaysUseDefault: c.alwaysUseDefault}
	}
	failure := c.failureHandler
	if failure == nil {
		failure = &urlFailureHandler{url: c.failureURL}
	}
	if manager == nil {
		panic(illegalArgument("authenticationManager must be specified"))
	}
	h := c.http
	sessionOn := h.session != nil && h.session.policy != SessionStateless
	return &usernamePasswordFilter{
		matcher: matcher, usernameParameter: c.usernameParameter, passwordParameter: c.passwordParameter,
		manager: manager, fixation: sessionOn, csrf: h.csrf != nil && h.session != nil, csrfConfigurer: h.csrf,
		repository: repository, success: success, failure: failure, publish: h.config.publishEvent,
	}
}

// permitAllRegistry is the authorization registry PermitAllSupport adds
// to: authorizeHttpRequests, or under Spring Security 6 the deprecated
// authorizeRequests.
func (h *HttpSecurity) permitAllRegistry() *AuthorizeHttpRequestsConfigurer {
	switch {
	case line().authorizeRequests && (h.authorize == nil) == (h.legacy == nil):
		panic(illegalState("permitAll only works with either HttpSecurity.authorizeRequests() or HttpSecurity.authorizeHttpRequests(). " +
			"Please define one or the other but not both."))
	case h.authorize != nil:
		return h.authorize
	case h.legacy != nil:
		return h.legacy
	}
	panic(illegalState("permitAll only works with HttpSecurity.authorizeHttpRequests(). Please define one."))
}
