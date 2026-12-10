// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// AuthorizationDecision is org.springframework.security.authorization.AuthorizationDecision.
type AuthorizationDecision struct {
	java.Object
	granted bool
}

// NewAuthorizationDecision is new AuthorizationDecision(granted).
func NewAuthorizationDecision(granted bool) *AuthorizationDecision {
	d := &AuthorizationDecision{granted: granted}
	d.SetSelf(d)
	return d
}

// IsGranted is AuthorizationDecision.isGranted.
func (d *AuthorizationDecision) IsGranted() bool { return d.granted }

// AuthorizationManager is org.springframework.security.authorization.AuthorizationManager:
// the authentication is supplied lazily, so a rule that permits
// everyone never asks for it. A nil decision abstains.
type AuthorizationManager interface {
	Check(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision
}

// AuthorizationManagerFunc adapts a function (a lambda) to AuthorizationManager.
type AuthorizationManagerFunc func(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision

func (f AuthorizationManagerFunc) Check(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision {
	return f(th, authentication, object)
}

// RequestAuthorizationContext is what a request rule's manager is
// given: the request and the variables of the matched pattern.
type RequestAuthorizationContext struct {
	java.Object
	request HttpServletRequest
}

// GetRequest is RequestAuthorizationContext.getRequest.
func (c *RequestAuthorizationContext) GetRequest() HttpServletRequest { return c.request }

// GetVariables is RequestAuthorizationContext.getVariables: the path
// variables of the matched pattern are not extracted by this pack.
func (c *RequestAuthorizationContext) GetVariables() java.Map {
	refuse("RequestAuthorizationContext.getVariables (path variables in an authorization rule)")
	return nil
}

// AuthorizationResult is org.springframework.security.authorization.AuthorizationResult.
type AuthorizationResult interface {
	IsGranted() bool
}

// AuthorizeFunc adapts a translated lambda for AuthorizationManager
// under Spring Security 7, whose functional method is
// authorize(Supplier<Authentication>, T): the supplier and the object
// arrive erased, as the translator emits them.
type AuthorizeFunc func(th *java.Thread, authentication java.Supplier, object any) AuthorizationResult

func (f AuthorizeFunc) Check(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision {
	result := f(th, func() any { return authenticationValue(authentication()) }, object)
	if result == nil {
		return nil
	}
	if d, ok := result.(*AuthorizationDecision); ok {
		return d
	}
	return NewAuthorizationDecision(result.IsGranted())
}

// CheckFunc is the same for Spring Security 6, whose functional method
// is check(Supplier<Authentication>, T).
type CheckFunc func(th *java.Thread, authentication java.Supplier, object any) *AuthorizationDecision

func (f CheckFunc) Check(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision {
	return f(th, func() any { return authenticationValue(authentication()) }, object)
}

func decisionManager(test func(a Authentication) bool) AuthorizationManager {
	return AuthorizationManagerFunc(func(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision {
		return NewAuthorizationDecision(test(authentication()))
	})
}

var (
	permitAllManager = AuthorizationManagerFunc(func(*java.Thread, func() Authentication, any) *AuthorizationDecision {
		return NewAuthorizationDecision(true)
	})
	denyAllManager = AuthorizationManagerFunc(func(*java.Thread, func() Authentication, any) *AuthorizationDecision {
		return NewAuthorizationDecision(false)
	})
	// AuthenticatedAuthorizationManager's four strategies.
	authenticatedManager      = decisionManager(isAuthenticated)
	fullyAuthenticatedManager = decisionManager(isFullyAuthenticated)
	rememberMeManager         = decisionManager(isRememberMe)
	anonymousManager          = decisionManager(isAnonymous)
)

// hasAnyAuthorityName is AuthoritiesAuthorizationManager.isGranted:
// the authentication is authenticated and holds one of the authorities.
func hasAnyAuthorityName(a Authentication, authorities []string) bool {
	if a == nil || !a.IsAuthenticated() {
		return false
	}
	for _, held := range authorityNames(a.GetAuthorities()) {
		for _, want := range authorities {
			if held == want {
				return true
			}
		}
	}
	return false
}

// HasAnyAuthorityManager is AuthorityAuthorizationManager.hasAnyAuthority.
func HasAnyAuthorityManager(authorities []string) AuthorizationManager {
	if len(authorities) == 0 {
		panic(illegalArgument("authorities cannot be empty"))
	}
	for _, a := range authorities {
		if a == java.NullString {
			panic(illegalArgument("authorities cannot contain null values"))
		}
	}
	return decisionManager(func(a Authentication) bool { return hasAnyAuthorityName(a, authorities) })
}

// HasAnyRoleManager is AuthorityAuthorizationManager.hasAnyRole with a
// role prefix.
func HasAnyRoleManager(rolePrefix string, roles []string) AuthorizationManager {
	if len(roles) == 0 {
		panic(illegalArgument("roles cannot be empty"))
	}
	return HasAnyAuthorityManager(rolesToAuthorities(rolePrefix, roles))
}

func rolesToAuthorities(rolePrefix string, roles []string) []string {
	out := make([]string, len(roles))
	for i, r := range roles {
		if r == java.NullString {
			panic(illegalArgument("roles cannot contain null values"))
		}
		if rolePrefix != "" && strings.HasPrefix(r, rolePrefix) {
			panic(illegalArgument(r + " should not start with " + rolePrefix + " since " + rolePrefix +
				" is automatically prepended when using hasRole. Consider using hasAuthority instead."))
		}
		out[i] = rolePrefix + r
	}
	return out
}

// requestRule is one mapping of RequestMatcherDelegatingAuthorizationManager.
type requestRule struct {
	matcher RequestMatcher
	manager AuthorizationManager
}

// requestRulesManager is RequestMatcherDelegatingAuthorizationManager:
// the first rule whose matcher matches decides; no match denies.
type requestRulesManager struct {
	rules []requestRule
}

func (m *requestRulesManager) Check(th *java.Thread, authentication func() Authentication, object any) *AuthorizationDecision {
	request := object.(*RequestAuthorizationContext).request
	for _, r := range m.rules {
		if r.matcher.Matches(request) {
			return r.manager.Check(th, authentication, object)
		}
	}
	return NewAuthorizationDecision(false)
}
