// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package security reproduces Spring Security's servlet behaviour for
// the surface REST services use: the filter chain the HttpSecurity DSL
// builds, authentication, authorization, CSRF, CORS, the security
// response headers, session policies, method security, and the exact
// responses Spring gives a denied request. It is held to fixtures
// recorded from real Spring Security (testdata/fixtures); README.md
// says what is implemented and what is refused by name.
//
// The rule of the pack is default-deny: a DSL member, configurer
// option or expression it does not implement fails the build of the
// chain, at startup, naming the member. Nothing runs with weaker
// protection than the application configured.
package security

import (
	"sort"
	"time"

	"github.com/marcelocantos/jago/rt/java"
)

// GrantedAuthority is org.springframework.security.core.GrantedAuthority.
type GrantedAuthority interface {
	GetAuthority() string
}

// SimpleGrantedAuthority is the standard GrantedAuthority.
type SimpleGrantedAuthority struct {
	java.Object
	role string
}

var simpleGrantedAuthorityClass = java.JDKClass("org.springframework.security.core.authority.SimpleGrantedAuthority")

// Init is SimpleGrantedAuthority(String).
func (a *SimpleGrantedAuthority) Init(role string) {
	if role == java.NullString || java.StringIsBlank(role) {
		panic(illegalArgument("A granted authority textual representation is required"))
	}
	a.role = role
}

// NewSimpleGrantedAuthority is `new SimpleGrantedAuthority(role)`.
func NewSimpleGrantedAuthority(role string) *SimpleGrantedAuthority {
	return java.New1((*SimpleGrantedAuthority).Init, role)
}

func (a *SimpleGrantedAuthority) As_SimpleGrantedAuthority() *SimpleGrantedAuthority { return a }
func (a *SimpleGrantedAuthority) Class_() *java.Class                                { return simpleGrantedAuthorityClass }
func (a *SimpleGrantedAuthority) GetAuthority() string                               { return a.role }
func (a *SimpleGrantedAuthority) ToString() string                                   { return a.role }
func (a *SimpleGrantedAuthority) HashCode() int32                                    { return java.StringHashCode(a.role) }
func (a *SimpleGrantedAuthority) Equals(o any) bool {
	other, ok := o.(*SimpleGrantedAuthority)
	return ok && other.role == a.role
}

// FactorGrantedAuthority is the authority Spring Security 7 adds to an
// authentication for each factor that was presented
// (org.springframework.security.core.authority.FactorGrantedAuthority).
type FactorGrantedAuthority struct {
	java.Object
	authority string
	issuedAt  time.Time
}

var factorGrantedAuthorityClass = java.JDKClass("org.springframework.security.core.authority.FactorGrantedAuthority")

// NewFactorGrantedAuthority is FactorGrantedAuthority.fromAuthority(authority).
func NewFactorGrantedAuthority(authority string) *FactorGrantedAuthority {
	a := &FactorGrantedAuthority{authority: authority, issuedAt: time.Now()}
	a.SetSelf(a)
	return a
}

func (a *FactorGrantedAuthority) Class_() *java.Class  { return factorGrantedAuthorityClass }
func (a *FactorGrantedAuthority) GetAuthority() string { return a.authority }
func (a *FactorGrantedAuthority) ToString() string     { return a.authority }

// AuthorityList is AuthorityUtils.createAuthorityList(String...).
func AuthorityList(authorities []string) java.List {
	out := make([]any, len(authorities))
	for i, a := range authorities {
		out[i] = NewSimpleGrantedAuthority(a)
	}
	l := java.NewArrayList()
	for _, a := range out {
		l.Add(a)
	}
	return l
}

// CommaSeparatedStringToAuthorityList is the AuthorityUtils method:
// the string is split on commas, the pieces trimmed, empty ones dropped.
func CommaSeparatedStringToAuthorityList(s string) java.List {
	var names []string
	for _, part := range splitCommas(orEmpty(s)) {
		names = append(names, part)
	}
	return AuthorityList(names)
}

// AuthorityListToSet is AuthorityUtils.authorityListToSet: the
// authority strings.
func AuthorityListToSet(authorities java.Collection) []string { return authorityNames(authorities) }

// authorityNames reads the authority strings of a Java collection of
// GrantedAuthority.
func authorityNames(c java.Iterable) []string {
	if c == nil {
		return nil
	}
	var out []string
	for it := c.Iterator(); it.HasNext(); {
		g, ok := it.Next().(GrantedAuthority)
		if !ok {
			panic(illegalArgument("Authorities collection cannot contain any null elements"))
		}
		out = append(out, g.GetAuthority())
	}
	return out
}

func grantedAuthorities(c java.Iterable) []GrantedAuthority {
	if c == nil {
		return nil
	}
	var out []GrantedAuthority
	for it := c.Iterator(); it.HasNext(); {
		g, ok := it.Next().(GrantedAuthority)
		if !ok {
			panic(illegalArgument("Authorities collection cannot contain any null elements"))
		}
		out = append(out, g)
	}
	return out
}

func authorityCollection(gs []GrantedAuthority) java.List {
	elems := make([]any, len(gs))
	for i, g := range gs {
		elems[i] = g
	}
	l := java.NewArrayList()
	for _, e := range elems {
		l.Add(e)
	}
	return java.CollectionsUnmodifiableList(l)
}

// Authentication is org.springframework.security.core.Authentication.
type Authentication interface {
	GetName() string
	GetAuthorities() java.Collection
	GetCredentials() any
	GetDetails() any
	GetPrincipal() any
	IsAuthenticated() bool
	SetAuthenticated(isAuthenticated bool)
}

// AbstractAuthenticationToken is the base class of the tokens.
// Application token classes embed it.
type AbstractAuthenticationToken struct {
	java.Object
	authorities   java.List
	details       any
	authenticated bool
}

// InitAuthorities is AbstractAuthenticationToken(Collection).
func (t *AbstractAuthenticationToken) InitAuthorities(authorities java.Collection) {
	if authorities == nil {
		t.authorities = authorityCollection(nil)
		return
	}
	t.authorities = authorityCollection(grantedAuthorities(authorities))
}

func (t *AbstractAuthenticationToken) As_AbstractAuthenticationToken() *AbstractAuthenticationToken {
	return t
}

// GetAuthorities is Authentication.getAuthorities.
func (t *AbstractAuthenticationToken) GetAuthorities() java.Collection { return t.authorities }

// GetName is AbstractAuthenticationToken.getName: the username of a
// UserDetails principal, the name of a Principal, the principal's
// string form otherwise.
func (t *AbstractAuthenticationToken) GetName() string {
	p := t.Self().(Authentication).GetPrincipal()
	switch v := p.(type) {
	case nil:
		return ""
	case UserDetails:
		return v.GetUsername()
	case interface{ GetName() string }:
		return v.GetName()
	}
	return java.ToString(p)
}

func (t *AbstractAuthenticationToken) IsAuthenticated() bool   { return t.authenticated }
func (t *AbstractAuthenticationToken) SetAuthenticated(v bool) { t.authenticated = v }
func (t *AbstractAuthenticationToken) GetDetails() any         { return t.details }
func (t *AbstractAuthenticationToken) SetDetails(details any)  { t.details = details }
func (t *AbstractAuthenticationToken) eraseSecret(x any) {
	if c, ok := x.(interface{ EraseCredentials() }); ok {
		c.EraseCredentials()
	}
}

// EraseCredentials is CredentialsContainer.eraseCredentials.
func (t *AbstractAuthenticationToken) EraseCredentials() {
	self := t.Self().(Authentication)
	t.eraseSecret(self.GetCredentials())
	t.eraseSecret(self.GetPrincipal())
	t.eraseSecret(t.details)
}

// UsernamePasswordAuthenticationToken is the token of a username and
// password, before and after authentication.
type UsernamePasswordAuthenticationToken struct {
	AbstractAuthenticationToken
	principal   any
	credentials any
}

var usernamePasswordAuthenticationTokenClass = java.JDKClass("org.springframework.security.authentication.UsernamePasswordAuthenticationToken")

// Init2 is UsernamePasswordAuthenticationToken(principal, credentials): not authenticated.
func (t *UsernamePasswordAuthenticationToken) Init2(principal, credentials any) {
	t.InitAuthorities(nil)
	t.principal, t.credentials = principal, credentials
	t.authenticated = false
}

// Init3 is UsernamePasswordAuthenticationToken(principal, credentials, authorities): authenticated.
func (t *UsernamePasswordAuthenticationToken) Init3(principal, credentials any, authorities java.Collection) {
	t.InitAuthorities(authorities)
	t.principal, t.credentials = principal, credentials
	t.authenticated = true
}

// NewUsernamePasswordAuthenticationToken is the two-argument
// constructor and UsernamePasswordAuthenticationToken.unauthenticated.
func NewUsernamePasswordAuthenticationToken(principal, credentials any) *UsernamePasswordAuthenticationToken {
	return java.New2((*UsernamePasswordAuthenticationToken).Init2, principal, credentials)
}

// NewAuthenticatedToken is the three-argument constructor and
// UsernamePasswordAuthenticationToken.authenticated.
func NewAuthenticatedToken(principal, credentials any, authorities java.Collection) *UsernamePasswordAuthenticationToken {
	return java.New3((*UsernamePasswordAuthenticationToken).Init3, principal, credentials, authorities)
}

func (t *UsernamePasswordAuthenticationToken) As_UsernamePasswordAuthenticationToken() *UsernamePasswordAuthenticationToken {
	return t
}
func (t *UsernamePasswordAuthenticationToken) Class_() *java.Class {
	return usernamePasswordAuthenticationTokenClass
}
func (t *UsernamePasswordAuthenticationToken) GetPrincipal() any   { return t.principal }
func (t *UsernamePasswordAuthenticationToken) GetCredentials() any { return t.credentials }

// SetAuthenticated refuses to mark the token trusted, as Spring does.
func (t *UsernamePasswordAuthenticationToken) SetAuthenticated(v bool) {
	if v {
		panic(illegalArgument("Cannot set this token to trusted - use constructor which takes a GrantedAuthority list instead"))
	}
	t.authenticated = false
}

// EraseCredentials also forgets the credentials.
func (t *UsernamePasswordAuthenticationToken) EraseCredentials() {
	t.AbstractAuthenticationToken.EraseCredentials()
	t.credentials = nil
}

// isUsernamePasswordToken is the instanceof test.
type isUsernamePasswordToken interface {
	As_UsernamePasswordAuthenticationToken() *UsernamePasswordAuthenticationToken
}

// AnonymousAuthenticationToken is what AnonymousAuthenticationFilter
// puts in an empty context.
type AnonymousAuthenticationToken struct {
	AbstractAuthenticationToken
	keyHash   int32
	principal any
}

var anonymousAuthenticationTokenClass = java.JDKClass("org.springframework.security.authentication.AnonymousAuthenticationToken")

// Init3 is AnonymousAuthenticationToken(key, principal, authorities).
func (t *AnonymousAuthenticationToken) Init3(key string, principal any, authorities java.Collection) {
	if key == java.NullString || key == "" {
		panic(illegalArgument("key cannot be null or empty"))
	}
	if principal == nil || principal == "" {
		panic(illegalArgument("principal cannot be null or empty"))
	}
	if authorities == nil || authorities.IsEmpty() {
		panic(illegalArgument("authorities cannot be null or empty"))
	}
	t.InitAuthorities(authorities)
	t.keyHash = java.StringHashCode(key)
	t.principal = principal
	t.authenticated = true
}

// NewAnonymousAuthenticationToken is the constructor.
func NewAnonymousAuthenticationToken(key string, principal any, authorities java.Collection) *AnonymousAuthenticationToken {
	return java.New3((*AnonymousAuthenticationToken).Init3, key, principal, authorities)
}

func (t *AnonymousAuthenticationToken) As_AnonymousAuthenticationToken() *AnonymousAuthenticationToken {
	return t
}
func (t *AnonymousAuthenticationToken) Class_() *java.Class { return anonymousAuthenticationTokenClass }
func (t *AnonymousAuthenticationToken) GetPrincipal() any   { return t.principal }
func (t *AnonymousAuthenticationToken) GetCredentials() any { return "" }
func (t *AnonymousAuthenticationToken) GetKeyHash() int32   { return t.keyHash }

type isAnonymousToken interface {
	As_AnonymousAuthenticationToken() *AnonymousAuthenticationToken
}

// isRememberMeToken is the instanceof test for a class this pack does
// not have; an application's own subclass would carry the method.
type isRememberMeToken interface{ As_RememberMeAuthenticationToken() any }

// The AuthenticationTrustResolverImpl tests.

func isAnonymous(a Authentication) bool {
	if a == nil {
		return false
	}
	_, ok := a.(isAnonymousToken)
	return ok
}

func isRememberMe(a Authentication) bool {
	if a == nil {
		return false
	}
	_, ok := a.(isRememberMeToken)
	return ok
}

func isFullyAuthenticated(a Authentication) bool {
	return a != nil && a.IsAuthenticated() && !isAnonymous(a) && !isRememberMe(a)
}

func isAuthenticated(a Authentication) bool {
	return a != nil && a.IsAuthenticated() && !isAnonymous(a)
}

// WebAuthenticationDetails is what WebAuthenticationDetailsSource
// records about a request.
type WebAuthenticationDetails struct {
	java.Object
	remoteAddress string
	sessionID     string
}

var webAuthenticationDetailsClass = java.JDKClass("org.springframework.security.web.authentication.WebAuthenticationDetails")

// BuildDetails is new WebAuthenticationDetailsSource().buildDetails(request).
func BuildDetails(request HttpServletRequest) *WebAuthenticationDetails {
	d := &WebAuthenticationDetails{remoteAddress: request.GetRemoteAddr(), sessionID: java.NullString}
	d.SetSelf(d)
	if s := request.GetSession(false); s != nil {
		d.sessionID = s.GetId()
	}
	return d
}

func (d *WebAuthenticationDetails) Class_() *java.Class      { return webAuthenticationDetailsClass }
func (d *WebAuthenticationDetails) GetRemoteAddress() string { return d.remoteAddress }
func (d *WebAuthenticationDetails) GetSessionId() string     { return d.sessionID }
func (d *WebAuthenticationDetails) ToString() string {
	return "WebAuthenticationDetails [RemoteIpAddress=" + d.remoteAddress + ", SessionId=" + java.Str(java.SAny(d.sessionID)) + "]"
}

// SecurityContext is org.springframework.security.core.context.SecurityContext.
type SecurityContext interface {
	GetAuthentication() Authentication
	SetAuthentication(authentication Authentication)
}

// SecurityContextImpl is the standard SecurityContext.
type SecurityContextImpl struct {
	java.Object
	authentication Authentication
}

var securityContextImplClass = java.JDKClass("org.springframework.security.core.context.SecurityContextImpl")

// NewSecurityContext is SecurityContextHolder.createEmptyContext and
// `new SecurityContextImpl()`.
func NewSecurityContext() *SecurityContextImpl {
	c := &SecurityContextImpl{}
	c.SetSelf(c)
	return c
}

// NewSecurityContextOf is `new SecurityContextImpl(authentication)`.
func NewSecurityContextOf(a Authentication) *SecurityContextImpl {
	c := NewSecurityContext()
	c.authentication = a
	return c
}

func (c *SecurityContextImpl) Class_() *java.Class                { return securityContextImplClass }
func (c *SecurityContextImpl) GetAuthentication() Authentication  { return c.authentication }
func (c *SecurityContextImpl) SetAuthentication(a Authentication) { c.authentication = a }

// holderKey is the logical thread's slot for the SecurityContextHolder.
type holderKey struct{}

// holder is what ThreadLocalSecurityContextHolderStrategy keeps per
// thread: a supplier, so a context stored in the session is not read
// until something asks for it.
type holder struct {
	supplier func() SecurityContext
}

func threadOf(th *java.Thread) *java.Thread {
	if th == nil {
		panic("security: the SecurityContextHolder was used without a logical thread")
	}
	return th
}

func deferredContext(th *java.Thread) func() SecurityContext {
	h, _ := threadOf(th).Get(holderKey{}).(*holder)
	if h == nil {
		ctx := SecurityContext(NewSecurityContext())
		h = &holder{supplier: func() SecurityContext { return ctx }}
		th.Set(holderKey{}, h)
	}
	return h.supplier
}

// GetContext is SecurityContextHolder.getContext().
func GetContext(th *java.Thread) SecurityContext { return deferredContext(th)() }

// SetContext is SecurityContextHolder.setContext(context).
func SetContext(th *java.Thread, context SecurityContext) {
	if context == nil {
		panic(illegalArgument("Only non-null SecurityContext instances are permitted"))
	}
	threadOf(th).Set(holderKey{}, &holder{supplier: func() SecurityContext { return context }})
}

// ClearContext is SecurityContextHolder.clearContext().
func ClearContext(th *java.Thread) { threadOf(th).Remove(holderKey{}) }

// CreateEmptyContext is SecurityContextHolder.createEmptyContext().
func CreateEmptyContext() SecurityContext { return NewSecurityContext() }

func setDeferredContext(th *java.Thread, supplier func() SecurityContext) {
	threadOf(th).Set(holderKey{}, &holder{supplier: func() SecurityContext {
		if c := supplier(); c != nil {
			return c
		}
		return NewSecurityContext()
	}})
}

// currentAuthentication is SecurityContextHolder.getContext().getAuthentication().
func currentAuthentication(th *java.Thread) Authentication {
	return GetContext(th).GetAuthentication()
}

func splitCommas(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			part := s[start:i]
			for len(part) > 0 && (part[0] == ' ' || part[0] == '\t') {
				part = part[1:]
			}
			for len(part) > 0 && (part[len(part)-1] == ' ' || part[len(part)-1] == '\t') {
				part = part[:len(part)-1]
			}
			if part != "" {
				out = append(out, part)
			}
			start = i + 1
		}
	}
	return out
}

func sortedAuthorities(gs []GrantedAuthority) []GrantedAuthority {
	out := append([]GrantedAuthority{}, gs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].GetAuthority() < out[j].GetAuthority() })
	// A SortedSet: equal authorities collapse.
	dedup := out[:0]
	for i, g := range out {
		if i == 0 || g.GetAuthority() != out[i-1].GetAuthority() {
			dedup = append(dedup, g)
		}
	}
	return dedup
}
