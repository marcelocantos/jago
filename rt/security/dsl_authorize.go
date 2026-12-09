// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"github.com/marcelocantos/jago/rt/java"
)

// AuthorizeHttpRequestsConfigurer is the registry of
// authorizeHttpRequests(...): request matchers and the rule for each,
// first match wins. The same type serves the deprecated
// authorizeRequests(), whose rules are expressions.
type AuthorizeHttpRequestsConfigurer struct {
	http        *HttpSecurity
	rules       []requestRule
	unmapped    bool // matchers given, rule still missing
	anyRequest  bool
	legacy      bool
	rolePrefix  string
	description string
}

// AuthorizeHttpRequests is authorizeHttpRequests(Customizer).
func (h *HttpSecurity) AuthorizeHttpRequests(customizer func(*AuthorizeHttpRequestsConfigurer)) *HttpSecurity {
	h.mutable()
	if h.authorize == nil {
		h.authorize = &AuthorizeHttpRequestsConfigurer{http: h, rolePrefix: "ROLE_", description: "authorizeHttpRequests"}
		h.applied("authorizeHttpRequests")
	}
	customizer(h.authorize)
	return h
}

// AuthorizeHttpRequestsChained is the deprecated authorizeHttpRequests().
func (h *HttpSecurity) AuthorizeHttpRequestsChained() *AuthorizeHttpRequestsConfigurer {
	h.AuthorizeHttpRequests(func(*AuthorizeHttpRequestsConfigurer) {})
	return h.authorize
}

// AuthorizeRequests is the deprecated authorizeRequests(Customizer)
// (FilterSecurityInterceptor), removed in Spring Security 7.
func (h *HttpSecurity) AuthorizeRequests(customizer func(*AuthorizeHttpRequestsConfigurer)) *HttpSecurity {
	h.mutable()
	if h.config.args.Generation >= Generation7 {
		refuse("authorizeRequests() (removed in Spring Security 7)")
	}
	if h.legacy == nil {
		h.legacy = &AuthorizeHttpRequestsConfigurer{http: h, rolePrefix: "ROLE_", legacy: true, description: "authorizeRequests"}
		h.applied("authorizeRequests")
	}
	customizer(h.legacy)
	return h
}

// AuthorizeRequestsChained is the deprecated authorizeRequests().
func (h *HttpSecurity) AuthorizeRequestsChained() *AuthorizeHttpRequestsConfigurer {
	h.AuthorizeRequests(func(*AuthorizeHttpRequestsConfigurer) {})
	return h.legacy
}

// And is the deprecated and().
func (c *AuthorizeHttpRequestsConfigurer) And() *HttpSecurity { return c.http }

// AuthorizedUrl is the rule being given to one or more matchers.
type AuthorizedUrl struct {
	registry *AuthorizeHttpRequestsConfigurer
	matchers []RequestMatcher
	negate   bool
}

func (c *AuthorizeHttpRequestsConfigurer) start(matchers []RequestMatcher) *AuthorizedUrl {
	if c.anyRequest {
		panic(illegalState("Can't configure requestMatchers after anyRequest"))
	}
	c.unmapped = true
	return &AuthorizedUrl{registry: c, matchers: matchers}
}

// RequestMatchers is requestMatchers(String...).
func (c *AuthorizeHttpRequestsConfigurer) RequestMatchers(patterns []string) *AuthorizedUrl {
	return c.start(c.http.newPatternMatchers(nil, patterns))
}

// RequestMatchersMethod is requestMatchers(HttpMethod, String...) and,
// with no patterns, requestMatchers(HttpMethod).
func (c *AuthorizeHttpRequestsConfigurer) RequestMatchersMethod(method any, patterns []string) *AuthorizedUrl {
	if len(patterns) == 0 {
		return c.start([]RequestMatcher{methodOnlyMatcher(method)})
	}
	return c.start(c.http.newPatternMatchers(method, patterns))
}

// RequestMatchersOf is requestMatchers(RequestMatcher...).
func (c *AuthorizeHttpRequestsConfigurer) RequestMatchersOf(matchers []RequestMatcher) *AuthorizedUrl {
	return c.start(matchers)
}

// AnyRequest is anyRequest().
func (c *AuthorizeHttpRequestsConfigurer) AnyRequest() *AuthorizedUrl {
	if c.anyRequest {
		panic(illegalState("Can't configure anyRequest after itself"))
	}
	u := c.start([]RequestMatcher{AnyRequest()})
	c.anyRequest = true
	return u
}

func (u *AuthorizedUrl) rule(manager AuthorizationManager) *AuthorizeHttpRequestsConfigurer {
	if u.negate {
		inner := manager
		manager = AuthorizationManagerFunc(func(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision {
			d := inner.Check(th, authentication, object)
			if d == nil {
				return nil
			}
			return NewAuthorizationDecision(!d.IsGranted())
		})
	}
	for _, m := range u.matchers {
		u.registry.rules = append(u.registry.rules, requestRule{matcher: m, manager: manager})
	}
	u.registry.unmapped = false
	return u.registry
}

// Not is authorizedUrl.not().
func (u *AuthorizedUrl) Not() *AuthorizedUrl { u.negate = true; return u }

func (u *AuthorizedUrl) PermitAll() *AuthorizeHttpRequestsConfigurer { return u.rule(permitAllManager) }
func (u *AuthorizedUrl) DenyAll() *AuthorizeHttpRequestsConfigurer   { return u.rule(denyAllManager) }
func (u *AuthorizedUrl) Authenticated() *AuthorizeHttpRequestsConfigurer {
	return u.rule(authenticatedManager)
}
func (u *AuthorizedUrl) FullyAuthenticated() *AuthorizeHttpRequestsConfigurer {
	return u.rule(fullyAuthenticatedManager)
}
func (u *AuthorizedUrl) RememberMe() *AuthorizeHttpRequestsConfigurer {
	return u.rule(rememberMeManager)
}
func (u *AuthorizedUrl) Anonymous() *AuthorizeHttpRequestsConfigurer { return u.rule(anonymousManager) }

// HasRole is hasRole(role).
func (u *AuthorizedUrl) HasRole(role string) *AuthorizeHttpRequestsConfigurer {
	return u.rule(HasAnyRoleManager(u.registry.rolePrefix, []string{role}))
}

// HasAnyRole is hasAnyRole(roles...).
func (u *AuthorizedUrl) HasAnyRole(roles []string) *AuthorizeHttpRequestsConfigurer {
	return u.rule(HasAnyRoleManager(u.registry.rolePrefix, roles))
}

// HasAuthority is hasAuthority(authority).
func (u *AuthorizedUrl) HasAuthority(authority string) *AuthorizeHttpRequestsConfigurer {
	return u.rule(HasAnyAuthorityManager([]string{authority}))
}

// HasAnyAuthority is hasAnyAuthority(authorities...).
func (u *AuthorizedUrl) HasAnyAuthority(authorities []string) *AuthorizeHttpRequestsConfigurer {
	return u.rule(HasAnyAuthorityManager(authorities))
}

// Access is access(AuthorizationManager).
func (u *AuthorizedUrl) Access(manager AuthorizationManager) *AuthorizeHttpRequestsConfigurer {
	if manager == nil {
		panic(illegalArgument("manager cannot be null"))
	}
	return u.rule(manager)
}

// AccessExpression is the deprecated authorizeRequests' access(String):
// a web security expression, compiled now; an expression outside the
// supported subset is refused by name.
func (u *AuthorizedUrl) AccessExpression(expression string) *AuthorizeHttpRequestsConfigurer {
	return u.rule(NewWebExpressionAuthorizationManager(expression))
}

func (c *AuthorizeHttpRequestsConfigurer) build() AuthorizationManager {
	if c.unmapped {
		panic(illegalState("An incomplete mapping was found for " + c.description + ". Try completing it with something like requestUrls().<something>.hasRole('USER')"))
	}
	if len(c.rules) == 0 {
		panic(illegalState("At least one mapping is required (for example, authorizeHttpRequests().anyRequest().authenticated())"))
	}
	return &requestRulesManager{rules: c.rules}
}
