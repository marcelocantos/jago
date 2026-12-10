// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"unicode/utf8"
	"encoding/hex"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// CsrfToken is org.springframework.security.web.csrf.CsrfToken.
type CsrfToken interface {
	GetHeaderName() string
	GetParameterName() string
	GetToken() string
}

// DefaultCsrfToken is the standard CsrfToken.
type DefaultCsrfToken struct {
	java.Object
	headerName, parameterName, token string
}

// NewDefaultCsrfToken is new DefaultCsrfToken(headerName, parameterName, token).
func NewDefaultCsrfToken(headerName, parameterName, token string) *DefaultCsrfToken {
	t := &DefaultCsrfToken{headerName: headerName, parameterName: parameterName, token: token}
	t.SetSelf(t)
	return t
}

func (t *DefaultCsrfToken) GetHeaderName() string    { return t.headerName }
func (t *DefaultCsrfToken) GetParameterName() string { return t.parameterName }
func (t *DefaultCsrfToken) GetToken() string         { return t.token }

// supplierCsrfToken is the token put in the request attributes: it
// loads the real token when first read.
type supplierCsrfToken struct {
	java.Object
	supplier func() CsrfToken
}

func (t *supplierCsrfToken) GetHeaderName() string    { return t.supplier().GetHeaderName() }
func (t *supplierCsrfToken) GetParameterName() string { return t.supplier().GetParameterName() }
func (t *supplierCsrfToken) GetToken() string         { return t.supplier().GetToken() }

// CsrfTokenRepository is org.springframework.security.web.csrf.CsrfTokenRepository.
type CsrfTokenRepository interface {
	GenerateToken(request HttpServletRequest) CsrfToken
	// SaveToken stores the token; a nil token removes it.
	SaveToken(token CsrfToken, request HttpServletRequest, response HttpServletResponse)
	// LoadToken returns the stored token, or nil.
	LoadToken(request HttpServletRequest) CsrfToken
}

// randomUUID is UUID.randomUUID().toString().
func randomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(illegalState("no random source: " + err.Error()))
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// HttpSessionCsrfTokenRepository keeps the token in the session.
type HttpSessionCsrfTokenRepository struct {
	java.Object
	parameterName, headerName, sessionAttributeName string
}

// NewHttpSessionCsrfTokenRepository is `new HttpSessionCsrfTokenRepository()`.
func NewHttpSessionCsrfTokenRepository() *HttpSessionCsrfTokenRepository {
	r := &HttpSessionCsrfTokenRepository{
		parameterName:        "_csrf",
		headerName:           "X-CSRF-TOKEN",
		sessionAttributeName: "org.springframework.security.web.csrf.HttpSessionCsrfTokenRepository.CSRF_TOKEN",
	}
	r.SetSelf(r)
	return r
}

func (r *HttpSessionCsrfTokenRepository) SetParameterName(name string) { r.parameterName = name }
func (r *HttpSessionCsrfTokenRepository) SetHeaderName(name string)    { r.headerName = name }
func (r *HttpSessionCsrfTokenRepository) SetSessionAttributeName(name string) {
	r.sessionAttributeName = name
}

func (r *HttpSessionCsrfTokenRepository) GenerateToken(request HttpServletRequest) CsrfToken {
	return NewDefaultCsrfToken(r.headerName, r.parameterName, randomUUID())
}

func (r *HttpSessionCsrfTokenRepository) SaveToken(token CsrfToken, request HttpServletRequest, response HttpServletResponse) {
	if token == nil {
		if s := request.GetSession(false); s != nil {
			s.RemoveAttribute(r.sessionAttributeName)
		}
		return
	}
	request.GetSession(true).SetAttribute(r.sessionAttributeName, token)
}

func (r *HttpSessionCsrfTokenRepository) LoadToken(request HttpServletRequest) CsrfToken {
	s := request.GetSession(false)
	if s == nil {
		return nil
	}
	t, _ := s.GetAttribute(r.sessionAttributeName).(CsrfToken)
	return t
}

// CookieCsrfTokenRepository keeps the token in a cookie the client
// script can read back.
type CookieCsrfTokenRepository struct {
	java.Object
	parameterName, headerName, cookieName string
	cookiePath, cookieDomain              string
	httpOnly                              bool
	secure                                *bool
	maxAge                                int32
}

const csrfTokenRemovedAttribute = "org.springframework.security.web.csrf.CookieCsrfTokenRepository.REMOVED"

// NewCookieCsrfTokenRepository is `new CookieCsrfTokenRepository()`.
func NewCookieCsrfTokenRepository() *CookieCsrfTokenRepository {
	r := &CookieCsrfTokenRepository{parameterName: "_csrf", headerName: "X-XSRF-TOKEN", cookieName: "XSRF-TOKEN", httpOnly: true, maxAge: -1}
	r.SetSelf(r)
	return r
}

// CookieCsrfTokenRepositoryWithHttpOnlyFalse is CookieCsrfTokenRepository.withHttpOnlyFalse().
func CookieCsrfTokenRepositoryWithHttpOnlyFalse() *CookieCsrfTokenRepository {
	r := NewCookieCsrfTokenRepository()
	r.httpOnly = false
	return r
}

func (r *CookieCsrfTokenRepository) SetParameterName(name string) { r.parameterName = name }
func (r *CookieCsrfTokenRepository) SetHeaderName(name string)    { r.headerName = name }
func (r *CookieCsrfTokenRepository) SetCookieName(name string)    { r.cookieName = name }
func (r *CookieCsrfTokenRepository) SetCookiePath(path string)    { r.cookiePath = orEmpty(path) }
func (r *CookieCsrfTokenRepository) SetCookieDomain(d string)     { r.cookieDomain = orEmpty(d) }
func (r *CookieCsrfTokenRepository) SetCookieHttpOnly(v bool)     { r.httpOnly = v }
func (r *CookieCsrfTokenRepository) SetSecure(v bool)             { r.secure = &v }
func (r *CookieCsrfTokenRepository) SetCookieMaxAge(seconds int32) {
	if seconds == 0 {
		panic(illegalArgument("cookieMaxAge cannot be zero"))
	}
	if seconds > 0 {
		// Refused when the bean is configured, at startup, not when the
		// first token is saved.
		refuse("CookieCsrfTokenRepository.setCookieMaxAge with a positive value (the cookie's Expires depends on the clock)")
	}
	r.maxAge = seconds
}

func (r *CookieCsrfTokenRepository) GenerateToken(request HttpServletRequest) CsrfToken {
	return NewDefaultCsrfToken(r.headerName, r.parameterName, randomUUID())
}

func (r *CookieCsrfTokenRepository) SaveToken(token CsrfToken, request HttpServletRequest, response HttpServletResponse) {
	value := ""
	maxAge := int32(0)
	if token != nil {
		value, maxAge = token.GetToken(), r.maxAge
	}
	secure := request.IsSecure()
	if r.secure != nil {
		secure = *r.secure
	}
	path := r.cookiePath
	if path == "" {
		path = orEmpty(request.GetContextPath())
		if path == "" {
			path = "/"
		}
	}
	// response.addCookie: the container renders it.
	addServletCookie(response, &cookieArgs{
		name: r.cookieName, value: value, maxAge: maxAge, domain: r.cookieDomain, path: path, secure: secure, httpOnly: r.httpOnly,
	})
	if value == "" {
		request.SetAttribute(csrfTokenRemovedAttribute, true)
	} else {
		request.RemoveAttribute(csrfTokenRemovedAttribute)
	}
}

func (r *CookieCsrfTokenRepository) LoadToken(request HttpServletRequest) CsrfToken {
	if request.GetAttribute(csrfTokenRemovedAttribute) == true {
		return nil
	}
	value, ok := cookieValue(request, r.cookieName)
	if !ok || value == "" {
		return nil
	}
	return NewDefaultCsrfToken(r.headerName, r.parameterName, value)
}

type cookieArgs struct {
	name, value, domain, path string
	// maxAge is the servlet cookie's: negative means a session cookie.
	maxAge           int32
	secure, httpOnly bool
}

// servletCookie renders a cookie as the servlet container (Tomcat's
// RFC 6265 processor) writes one given to response.addCookie, for a
// container that does not implement CookieAdder: Tomcat 10.1 (Spring
// Boot 3) writes Max-Age then Expires, Tomcat 11 (Boot 4) Expires and
// Max-Age only when positive.
func servletCookie(c *cookieArgs) string {
	var b strings.Builder
	b.WriteString(c.name + "=" + c.value)
	if c.maxAge > 0 {
		refuse("a cookie with a positive Max-Age (its Expires attribute depends on the clock)")
	}
	if c.maxAge == 0 {
		if line().major < 7 {
			b.WriteString("; Max-Age=0")
		}
		b.WriteString("; Expires=Thu, 01 Jan 1970 00:00:10 GMT")
	}
	if c.domain != "" {
		b.WriteString("; Domain=" + c.domain)
	}
	if c.path != "" {
		b.WriteString("; Path=" + c.path)
	}
	if c.secure {
		b.WriteString("; Secure")
	}
	if c.httpOnly {
		b.WriteString("; HttpOnly")
	}
	return b.String()
}

// deferredCsrfToken is RepositoryDeferredCsrfToken: the token is
// loaded, or generated and saved, when first asked for.
type deferredCsrfToken struct {
	repository CsrfTokenRepository
	request    HttpServletRequest
	response   HttpServletResponse
	token      CsrfToken
	generated  bool
}

func (d *deferredCsrfToken) get() CsrfToken {
	if d.token != nil {
		return d.token
	}
	d.token = d.repository.LoadToken(d.request)
	d.generated = d.token == nil
	if d.generated {
		d.token = d.repository.GenerateToken(d.request)
		d.repository.SaveToken(d.token, d.request, d.response)
	}
	return d.token
}

func (d *deferredCsrfToken) isGenerated() bool {
	d.get()
	return d.generated
}

// CsrfTokenRequestHandler is org.springframework.security.web.csrf.CsrfTokenRequestHandler.
type CsrfTokenRequestHandler interface {
	// Handle makes the token available to the application as request
	// attributes; token loads it on demand.
	Handle(request HttpServletRequest, response HttpServletResponse, token func() CsrfToken)
	// ResolveCsrfTokenValue reads the token value the client sent, or
	// null (java.NullString).
	ResolveCsrfTokenValue(request HttpServletRequest, token CsrfToken) string
}

// CsrfTokenRequestAttributeHandler exposes the token as it is stored
// and reads the client's value from the header or the parameter.
type CsrfTokenRequestAttributeHandler struct {
	java.Object
	attributeName string
}

// NewCsrfTokenRequestAttributeHandler is `new CsrfTokenRequestAttributeHandler()`.
func NewCsrfTokenRequestAttributeHandler() *CsrfTokenRequestAttributeHandler {
	h := &CsrfTokenRequestAttributeHandler{attributeName: "_csrf"}
	h.SetSelf(h)
	return h
}

// SetCsrfRequestAttributeName is the setter; null means "the token's
// parameter name", which loads the token on every request.
func (h *CsrfTokenRequestAttributeHandler) SetCsrfRequestAttributeName(name string) {
	h.attributeName = name
}

const csrfTokenAttribute = "org.springframework.security.web.csrf.CsrfToken"

func (h *CsrfTokenRequestAttributeHandler) Handle(request HttpServletRequest, response HttpServletResponse, token func() CsrfToken) {
	t := &supplierCsrfToken{supplier: token}
	t.SetSelf(t)
	request.SetAttribute(csrfTokenAttribute, t)
	name := h.attributeName
	if name == java.NullString {
		name = t.GetParameterName()
	}
	request.SetAttribute(name, t)
}

func (h *CsrfTokenRequestAttributeHandler) ResolveCsrfTokenValue(request HttpServletRequest, token CsrfToken) string {
	if v, ok := header(request, token.GetHeaderName()); ok {
		return v
	}
	return request.GetParameter(token.GetParameterName())
}

// XorCsrfTokenRequestAttributeHandler is the default handler of
// Spring Security 6: the token the application sees is the stored
// token XORed with random bytes (protection against BREACH), and the
// value the client sends must be such a masked token.
type XorCsrfTokenRequestAttributeHandler struct {
	CsrfTokenRequestAttributeHandler
}

// NewXorCsrfTokenRequestAttributeHandler is `new XorCsrfTokenRequestAttributeHandler()`.
func NewXorCsrfTokenRequestAttributeHandler() *XorCsrfTokenRequestAttributeHandler {
	h := &XorCsrfTokenRequestAttributeHandler{}
	h.attributeName = "_csrf"
	h.SetSelf(h)
	return h
}

func (h *XorCsrfTokenRequestAttributeHandler) Handle(request HttpServletRequest, response HttpServletResponse, token func() CsrfToken) {
	var masked CsrfToken
	h.CsrfTokenRequestAttributeHandler.Handle(request, response, func() CsrfToken {
		if masked == nil {
			t := token()
			masked = NewDefaultCsrfToken(t.GetHeaderName(), t.GetParameterName(), xorMask(t.GetToken()))
		}
		return masked
	})
}

func (h *XorCsrfTokenRequestAttributeHandler) ResolveCsrfTokenValue(request HttpServletRequest, token CsrfToken) string {
	actual := h.CsrfTokenRequestAttributeHandler.ResolveCsrfTokenValue(request, token)
	if actual == java.NullString {
		return java.NullString
	}
	return xorUnmask(actual, token.GetToken())
}

func xorMask(token string) string {
	tokenBytes := springUtf8Encode(token)
	random := randomBytes(len(tokenBytes))
	combined := make([]byte, 0, 2*len(tokenBytes))
	combined = append(combined, random...)
	for i, b := range tokenBytes {
		combined = append(combined, b^random[i])
	}
	return base64.URLEncoding.EncodeToString(combined)
}

// xorUnmask is XorCsrfTokenRequestAttributeHandler.getTokenValue: null
// when the value is not a masked token of the right size.
func xorUnmask(actual, token string) string {
	decoded, ok := javaBase64URLDecode(actual)
	if !ok {
		return java.NullString
	}
	size := len(springUtf8Encode(token))
	if len(decoded) != size*2 {
		return java.NullString
	}
	out := make([]byte, size)
	for i := 0; i < size; i++ {
		out[i] = decoded[i] ^ decoded[size+i]
	}
	// Utf8.decode reports malformed input: the request fails (500).
	if !utf8.Valid(out) {
		panic(illegalArgument("Decoding failed"))
	}
	return string(out)
}

// javaBase64URLDecode is Base64.getUrlDecoder().decode.
func javaBase64URLDecode(s string) ([]byte, bool) {
	std := strings.NewReplacer("-", "+", "_", "/", "+", "\x00", "/", "\x00").Replace(s)
	out, msg := base64DecodeStrict(std)
	return out, msg == ""
}

func constantTimeEquals(expected, actual string) bool {
	if actual == java.NullString || expected == java.NullString {
		return expected == actual
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) == 1
}

var csrfAllowedMethods = map[string]bool{"GET": true, "HEAD": true, "TRACE": true, "OPTIONS": true}

// csrfFilter is CsrfFilter.
type csrfFilter struct {
	repository CsrfTokenRepository
	handler    CsrfTokenRequestHandler
	// requireProtection says which requests must carry the token.
	requireProtection RequestMatcher
	accessDenied      AccessDeniedHandler
}

func (f *csrfFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	oncePerRequest(th, request, response, chain, &onceArgs{
		name: "org.springframework.security.web.csrf.CsrfFilter",
		// A request marked by CsrfFilter.skipRequest is passed on.
		shouldNotFilter: func(r HttpServletRequest) bool {
			return r.GetAttribute("SHOULD_NOT_FILTERorg.springframework.security.web.csrf.CsrfFilter") == true
		},
		filter: f.doFilterInternal,
	})
}

func (f *csrfFilter) doFilterInternal(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	deferred := &deferredCsrfToken{repository: f.repository, request: request, response: response}
	request.SetAttribute("org.springframework.security.web.csrf.DeferredCsrfToken", deferred)
	f.handler.Handle(request, response, deferred.get)
	if !f.requireProtection.Matches(request) {
		chain.DoFilter(th, request, response)
		return
	}
	token := deferred.get()
	actual := f.handler.ResolveCsrfTokenValue(request, token)
	if !constantTimeEquals(token.GetToken(), actual) {
		var ex isAccessDeniedException
		if deferred.isGenerated() {
			ex = java.New1((*MissingCsrfTokenException).InitM,
				"Could not verify the provided CSRF token because no token was found to compare.")
		} else {
			ex = java.New1((*InvalidCsrfTokenException).InitM,
				"Invalid CSRF Token '"+java.Str(java.SAny(actual))+"' was found on the request parameter '"+
					token.GetParameterName()+"' or header '"+token.GetHeaderName()+"'.")
		}
		f.accessDenied.Handle(th, request, response, ex.As_AccessDeniedException())
		return
	}
	chain.DoFilter(th, request, response)
}
