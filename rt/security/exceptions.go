// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import "github.com/marcelocantos/jago/rt/java"

// Spring Security's exceptions. Each is a Java class as the encoding
// has them: a struct that embeds its superclass, with an As_X method
// for instanceof and catch. Translated code constructs them with
// java.New1((*security.BadCredentialsException).InitM, msg) and throws
// with panic; this pack does the same.

// AuthenticationException is org.springframework.security.core.AuthenticationException.
type AuthenticationException struct {
	java.RuntimeException
	request Authentication
}

var authenticationExceptionClass = java.JDKClass("org.springframework.security.core.AuthenticationException")

func (e *AuthenticationException) As_AuthenticationException() *AuthenticationException { return e }
func (e *AuthenticationException) Class_() *java.Class                                  { return authenticationExceptionClass }

// GetAuthenticationRequest is AuthenticationException.getAuthenticationRequest.
func (e *AuthenticationException) GetAuthenticationRequest() Authentication { return e.request }

// SetAuthenticationRequest is AuthenticationException.setAuthenticationRequest.
func (e *AuthenticationException) SetAuthenticationRequest(a Authentication) { e.request = a }

// isAuthenticationException is the instanceof test.
type isAuthenticationException interface {
	java.Throwable
	As_AuthenticationException() *AuthenticationException
}

type BadCredentialsException struct{ AuthenticationException }

var badCredentialsExceptionClass = java.JDKClass("org.springframework.security.authentication.BadCredentialsException")

func (e *BadCredentialsException) As_BadCredentialsException() *BadCredentialsException { return e }
func (e *BadCredentialsException) Class_() *java.Class                                  { return badCredentialsExceptionClass }

type UsernameNotFoundException struct{ AuthenticationException }

var usernameNotFoundExceptionClass = java.JDKClass("org.springframework.security.core.userdetails.UsernameNotFoundException")

func (e *UsernameNotFoundException) As_UsernameNotFoundException() *UsernameNotFoundException {
	return e
}
func (e *UsernameNotFoundException) Class_() *java.Class { return usernameNotFoundExceptionClass }

type AccountStatusException struct{ AuthenticationException }

var accountStatusExceptionClass = java.JDKClass("org.springframework.security.authentication.AccountStatusException")

func (e *AccountStatusException) As_AccountStatusException() *AccountStatusException { return e }
func (e *AccountStatusException) Class_() *java.Class                                { return accountStatusExceptionClass }

type LockedException struct{ AccountStatusException }

var lockedExceptionClass = java.JDKClass("org.springframework.security.authentication.LockedException")

func (e *LockedException) As_LockedException() *LockedException { return e }
func (e *LockedException) Class_() *java.Class                  { return lockedExceptionClass }

type DisabledException struct{ AccountStatusException }

var disabledExceptionClass = java.JDKClass("org.springframework.security.authentication.DisabledException")

func (e *DisabledException) As_DisabledException() *DisabledException { return e }
func (e *DisabledException) Class_() *java.Class                      { return disabledExceptionClass }

type AccountExpiredException struct{ AccountStatusException }

var accountExpiredExceptionClass = java.JDKClass("org.springframework.security.authentication.AccountExpiredException")

func (e *AccountExpiredException) As_AccountExpiredException() *AccountExpiredException { return e }
func (e *AccountExpiredException) Class_() *java.Class                                  { return accountExpiredExceptionClass }

type CredentialsExpiredException struct{ AccountStatusException }

var credentialsExpiredExceptionClass = java.JDKClass("org.springframework.security.authentication.CredentialsExpiredException")

func (e *CredentialsExpiredException) As_CredentialsExpiredException() *CredentialsExpiredException {
	return e
}
func (e *CredentialsExpiredException) Class_() *java.Class { return credentialsExpiredExceptionClass }

type InsufficientAuthenticationException struct{ AuthenticationException }

var insufficientAuthenticationExceptionClass = java.JDKClass("org.springframework.security.authentication.InsufficientAuthenticationException")

func (e *InsufficientAuthenticationException) As_InsufficientAuthenticationException() *InsufficientAuthenticationException {
	return e
}
func (e *InsufficientAuthenticationException) Class_() *java.Class {
	return insufficientAuthenticationExceptionClass
}

type AuthenticationCredentialsNotFoundException struct{ AuthenticationException }

var authenticationCredentialsNotFoundExceptionClass = java.JDKClass("org.springframework.security.authentication.AuthenticationCredentialsNotFoundException")

func (e *AuthenticationCredentialsNotFoundException) As_AuthenticationCredentialsNotFoundException() *AuthenticationCredentialsNotFoundException {
	return e
}
func (e *AuthenticationCredentialsNotFoundException) Class_() *java.Class {
	return authenticationCredentialsNotFoundExceptionClass
}

type AuthenticationServiceException struct{ AuthenticationException }

var authenticationServiceExceptionClass = java.JDKClass("org.springframework.security.authentication.AuthenticationServiceException")

func (e *AuthenticationServiceException) As_AuthenticationServiceException() *AuthenticationServiceException {
	return e
}
func (e *AuthenticationServiceException) Class_() *java.Class {
	return authenticationServiceExceptionClass
}

type InternalAuthenticationServiceException struct{ AuthenticationServiceException }

var internalAuthenticationServiceExceptionClass = java.JDKClass("org.springframework.security.authentication.InternalAuthenticationServiceException")

func (e *InternalAuthenticationServiceException) As_InternalAuthenticationServiceException() *InternalAuthenticationServiceException {
	return e
}
func (e *InternalAuthenticationServiceException) Class_() *java.Class {
	return internalAuthenticationServiceExceptionClass
}

type ProviderNotFoundException struct{ AuthenticationException }

var providerNotFoundExceptionClass = java.JDKClass("org.springframework.security.authentication.ProviderNotFoundException")

func (e *ProviderNotFoundException) As_ProviderNotFoundException() *ProviderNotFoundException {
	return e
}
func (e *ProviderNotFoundException) Class_() *java.Class { return providerNotFoundExceptionClass }

// AccessDeniedException is org.springframework.security.access.AccessDeniedException.
type AccessDeniedException struct{ java.RuntimeException }

var accessDeniedExceptionClass = java.JDKClass("org.springframework.security.access.AccessDeniedException")

func (e *AccessDeniedException) As_AccessDeniedException() *AccessDeniedException { return e }
func (e *AccessDeniedException) Class_() *java.Class                              { return accessDeniedExceptionClass }

type isAccessDeniedException interface {
	java.Throwable
	As_AccessDeniedException() *AccessDeniedException
}

// AuthorizationDeniedException is what an authorization manager's
// denial becomes (Spring Security 6.3 and later).
type AuthorizationDeniedException struct{ AccessDeniedException }

var authorizationDeniedExceptionClass = java.JDKClass("org.springframework.security.authorization.AuthorizationDeniedException")

func (e *AuthorizationDeniedException) As_AuthorizationDeniedException() *AuthorizationDeniedException {
	return e
}
func (e *AuthorizationDeniedException) Class_() *java.Class { return authorizationDeniedExceptionClass }

type CsrfException struct{ AccessDeniedException }

var csrfExceptionClass = java.JDKClass("org.springframework.security.web.csrf.CsrfException")

func (e *CsrfException) As_CsrfException() *CsrfException { return e }
func (e *CsrfException) Class_() *java.Class              { return csrfExceptionClass }

type InvalidCsrfTokenException struct{ CsrfException }

var invalidCsrfTokenExceptionClass = java.JDKClass("org.springframework.security.web.csrf.InvalidCsrfTokenException")

func (e *InvalidCsrfTokenException) As_InvalidCsrfTokenException() *InvalidCsrfTokenException {
	return e
}
func (e *InvalidCsrfTokenException) Class_() *java.Class { return invalidCsrfTokenExceptionClass }

type MissingCsrfTokenException struct{ CsrfException }

var missingCsrfTokenExceptionClass = java.JDKClass("org.springframework.security.web.csrf.MissingCsrfTokenException")

func (e *MissingCsrfTokenException) As_MissingCsrfTokenException() *MissingCsrfTokenException {
	return e
}
func (e *MissingCsrfTokenException) Class_() *java.Class { return missingCsrfTokenExceptionClass }

// RequestRejectedException is the firewall's refusal.
type RequestRejectedException struct{ java.RuntimeException }

var requestRejectedExceptionClass = java.JDKClass("org.springframework.security.web.firewall.RequestRejectedException")

func (e *RequestRejectedException) As_RequestRejectedException() *RequestRejectedException { return e }
func (e *RequestRejectedException) Class_() *java.Class                                    { return requestRejectedExceptionClass }

type isRequestRejectedException interface {
	java.Throwable
	As_RequestRejectedException() *RequestRejectedException
}

func newBadCredentials(msg string) *BadCredentialsException {
	return java.New1((*BadCredentialsException).InitM, msg)
}

func newAccessDenied(msg string) *AccessDeniedException {
	return java.New1((*AccessDeniedException).InitM, msg)
}

func newAuthorizationDenied(msg string) *AuthorizationDeniedException {
	return java.New1((*AuthorizationDeniedException).InitM, msg)
}

func newInsufficientAuthentication(msg string) *InsufficientAuthenticationException {
	return java.New1((*InsufficientAuthenticationException).InitM, msg)
}

func newRequestRejected(msg string) *RequestRejectedException {
	return java.New1((*RequestRejectedException).InitM, msg)
}

func illegalArgument(msg string) *java.IllegalArgumentException {
	return java.NewIllegalArgumentException(msg)
}

func illegalState(msg string) *java.IllegalStateException {
	return java.NewIllegalStateException(msg)
}

// causeChain is ThrowableAnalyzer.determineCauseChain: the throwable
// and its causes, outermost first.
func causeChain(t java.Throwable) []java.Throwable {
	var chain []java.Throwable
	seen := map[any]bool{}
	for t != nil && !seen[t.Self()] {
		seen[t.Self()] = true
		chain = append(chain, t)
		t = t.GetCause()
	}
	return chain
}

// firstOf returns the first throwable of the chain that is a T.
func firstOf[T any](chain []java.Throwable) (T, bool) {
	for _, t := range chain {
		if x, ok := t.Self().(T); ok {
			return x, true
		}
	}
	var zero T
	return zero, false
}
