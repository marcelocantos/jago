// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// AuthenticationEntryPoint is org.springframework.security.web.AuthenticationEntryPoint.
// The exception argument is the AuthenticationException part of
// whatever was thrown; its Self() is the most-derived object.
type AuthenticationEntryPoint interface {
	Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authException *AuthenticationException)
}

// AuthenticationEntryPointFunc adapts a function (a lambda) to AuthenticationEntryPoint.
type AuthenticationEntryPointFunc func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, authException *AuthenticationException)

func (f AuthenticationEntryPointFunc) Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AuthenticationException) {
	f(th, request, response, ex)
}

// AccessDeniedHandler is org.springframework.security.web.access.AccessDeniedHandler.
type AccessDeniedHandler interface {
	Handle(th *java.Thread, request HttpServletRequest, response HttpServletResponse, accessDeniedException *AccessDeniedException)
}

// AccessDeniedHandlerFunc adapts a function (a lambda) to AccessDeniedHandler.
type AccessDeniedHandlerFunc func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, accessDeniedException *AccessDeniedException)

func (f AccessDeniedHandlerFunc) Handle(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AccessDeniedException) {
	f(th, request, response, ex)
}

// Http403ForbiddenEntryPoint is the entry point of a chain with no
// authentication mechanism.
type Http403ForbiddenEntryPoint struct{ java.Object }

// NewHttp403ForbiddenEntryPoint is `new Http403ForbiddenEntryPoint()`.
func NewHttp403ForbiddenEntryPoint() *Http403ForbiddenEntryPoint {
	e := &Http403ForbiddenEntryPoint{}
	e.SetSelf(e)
	return e
}

func (e *Http403ForbiddenEntryPoint) Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AuthenticationException) {
	response.SendError(403, "Forbidden")
}

// BasicAuthenticationEntryPoint asks for HTTP Basic credentials.
type BasicAuthenticationEntryPoint struct {
	java.Object
	realm string
}

// NewBasicAuthenticationEntryPoint is `new BasicAuthenticationEntryPoint()`;
// the application sets the realm.
func NewBasicAuthenticationEntryPoint() *BasicAuthenticationEntryPoint {
	e := &BasicAuthenticationEntryPoint{realm: java.NullString}
	e.SetSelf(e)
	return e
}

func (e *BasicAuthenticationEntryPoint) SetRealmName(realm string) { e.realm = realm }
func (e *BasicAuthenticationEntryPoint) GetRealmName() string      { return e.realm }

// AfterPropertiesSet is InitializingBean.afterPropertiesSet.
func (e *BasicAuthenticationEntryPoint) AfterPropertiesSet() {
	if e.realm == java.NullString || strings.TrimSpace(e.realm) == "" {
		panic(illegalArgument("realmName must be specified"))
	}
}

func (e *BasicAuthenticationEntryPoint) Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AuthenticationException) {
	response.SetHeader("WWW-Authenticate", "Basic realm=\""+java.Str(java.SAny(e.realm))+"\"")
	response.SendError(401, "Unauthorized")
}

// HttpStatusEntryPoint answers with a bare status.
type HttpStatusEntryPoint struct {
	java.Object
	status int32
}

// NewHttpStatusEntryPoint is new HttpStatusEntryPoint(HttpStatus); the
// argument is the status as the web pack represents it, or its number.
func NewHttpStatusEntryPoint(status any) *HttpStatusEntryPoint {
	e := &HttpStatusEntryPoint{status: httpStatusValue(status)}
	e.SetSelf(e)
	return e
}

func (e *HttpStatusEntryPoint) Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AuthenticationException) {
	response.SetStatus(e.status)
}

// httpStatusValue reads an org.springframework.http.HttpStatus.
func httpStatusValue(status any) int32 {
	switch v := status.(type) {
	case int32:
		return v
	case int:
		return int32(v)
	case *int32:
		return *v
	case interface{ Value() int32 }:
		return v.Value()
	}
	panic(illegalArgument("httpStatus cannot be null"))
}

// matchedEntryPoint is one entry of a DelegatingAuthenticationEntryPoint.
type matchedEntryPoint struct {
	matcher    RequestMatcher
	entryPoint AuthenticationEntryPoint
}

// delegatingEntryPoint is DelegatingAuthenticationEntryPoint.
type delegatingEntryPoint struct {
	entries  []matchedEntryPoint
	fallback AuthenticationEntryPoint
}

func (d *delegatingEntryPoint) Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AuthenticationException) {
	for _, e := range d.entries {
		if e.matcher.Matches(request) {
			e.entryPoint.Commence(th, request, response, ex)
			return
		}
	}
	d.fallback.Commence(th, request, response, ex)
}

// AccessDeniedHandlerImpl is the default denied handler: 403 through
// the container's error handling.
type AccessDeniedHandlerImpl struct{ java.Object }

// NewAccessDeniedHandlerImpl is `new AccessDeniedHandlerImpl()`.
func NewAccessDeniedHandlerImpl() *AccessDeniedHandlerImpl {
	h := &AccessDeniedHandlerImpl{}
	h.SetSelf(h)
	return h
}

func (h *AccessDeniedHandlerImpl) Handle(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AccessDeniedException) {
	if response.IsCommitted() {
		return
	}
	response.SendError(403, "Forbidden")
}

// servletException stands for jakarta.servlet.ServletException where
// this pack throws one.
type servletException struct{ java.Exception }

var servletExceptionClass = java.JDKClass("jakarta.servlet.ServletException")

func (e *servletException) As_ServletException() *servletException { return e }
func (e *servletException) Class_() *java.Class                    { return servletExceptionClass }

// savedRequestAttribute is the session attribute of HttpSessionRequestCache.
const savedRequestAttribute = "SPRING_SECURITY_SAVED_REQUEST"

// savedRequest is what DefaultSavedRequest keeps that this pack uses.
type savedRequest struct {
	method      string
	requestURI  string
	queryString string
	redirectURL string
}

// requestCache is HttpSessionRequestCache, or NullRequestCache when
// matcher is nil.
type requestCache struct {
	matcher RequestMatcher
}

func (c *requestCache) saveRequest(request HttpServletRequest) {
	if c == nil || c.matcher == nil || !c.matcher.Matches(request) {
		return
	}
	query, hasQuery := str(request.GetQueryString())
	redirect := fullRequestURL(request)
	// The redirect after a login carries the "continue" marker.
	if hasQuery && query != "" {
		redirect += "&continue"
	} else {
		redirect += "?continue"
	}
	request.GetSession(true).SetAttribute(savedRequestAttribute, &savedRequest{
		method: request.GetMethod(), requestURI: request.GetRequestURI(), queryString: orEmpty(request.GetQueryString()), redirectURL: redirect,
	})
}

// matchingRequest is HttpSessionRequestCache.getMatchingRequest as far
// as its effect on the session goes: a request that carries the
// "continue" parameter and matches the saved one removes it.
func (c *requestCache) matchingRequest(request HttpServletRequest) {
	if c == nil || c.matcher == nil {
		return
	}
	query, ok := str(request.GetQueryString())
	if !ok || strings.TrimSpace(query) == "" || !queryHasParameter(query, "continue") {
		return
	}
	session := request.GetSession(false)
	if session == nil {
		return
	}
	saved, _ := session.GetAttribute(savedRequestAttribute).(*savedRequest)
	if saved == nil {
		return
	}
	if saved.method == request.GetMethod() && saved.requestURI == request.GetRequestURI() {
		session.RemoveAttribute(savedRequestAttribute)
	}
}

func queryHasParameter(query, name string) bool {
	for _, pair := range strings.Split(query, "&") {
		k, _, _ := strings.Cut(pair, "=")
		if k == name {
			return true
		}
	}
	return false
}

// fullRequestURL is UrlUtils.buildFullRequestUrl.
func fullRequestURL(request HttpServletRequest) string {
	scheme := strings.ToLower(request.GetScheme())
	port := request.GetServerPort()
	url := scheme + "://" + request.GetServerName()
	if !(scheme == "http" && port == 80) && !(scheme == "https" && port == 443) {
		url += ":" + java.IntToString(port)
	}
	url += request.GetRequestURI()
	if q, ok := str(request.GetQueryString()); ok {
		url += "?" + q
	}
	return url
}

// baseURL is the scheme, host and port of the request, for redirects.
func baseURL(request HttpServletRequest) string {
	scheme := strings.ToLower(request.GetScheme())
	port := request.GetServerPort()
	url := scheme + "://" + request.GetServerName()
	if !(scheme == "http" && port == 80) && !(scheme == "https" && port == 443) {
		url += ":" + java.IntToString(port)
	}
	return url + orEmpty(request.GetContextPath())
}
