// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"github.com/marcelocantos/jago/rt/java"
)

// The authentication events Spring Security publishes to the
// application context, which an application's @EventListener methods
// receive (the pilot's login throttle counts failures with them).
// Spring Boot registers DefaultAuthenticationEventPublisher, so the
// AuthenticationManagers Spring builds publish success and failure; a
// login filter publishes InteractiveAuthenticationSuccessEvent, the
// session-fixation strategy SessionFixationProtectionEvent, logout
// LogoutSuccessEvent. Held to the events testdata/requests/form.txt
// records.
//
// ConfigurationArgs.EventPublisher is where they go: the generated
// wiring delivers each to the listeners whose parameter type it is an
// instance of.

// ApplicationEventPublisher is the application context as an event
// publisher.
type ApplicationEventPublisher interface {
	PublishEvent(th *java.Thread, event any)
}

// ApplicationEventPublisherFunc adapts a function.
type ApplicationEventPublisherFunc func(th *java.Thread, event any)

func (f ApplicationEventPublisherFunc) PublishEvent(th *java.Thread, event any) { f(th, event) }

// AbstractAuthenticationEvent is the base of the events: its source is
// the authentication.
type AbstractAuthenticationEvent struct {
	java.Object
	authentication Authentication
	timestamp      int64
}

func (e *AbstractAuthenticationEvent) GetAuthentication() Authentication { return e.authentication }
func (e *AbstractAuthenticationEvent) GetSource() any                    { return e.authentication }
func (e *AbstractAuthenticationEvent) GetTimestamp() int64               { return e.timestamp }
func (e *AbstractAuthenticationEvent) As_AbstractAuthenticationEvent() *AbstractAuthenticationEvent {
	return e
}

// AbstractAuthenticationFailureEvent carries the exception.
type AbstractAuthenticationFailureEvent struct {
	AbstractAuthenticationEvent
	exception *AuthenticationException
}

// GetException is getException(): the thrown object.
func (e *AbstractAuthenticationFailureEvent) GetException() any { return e.exception.Self() }
func (e *AbstractAuthenticationFailureEvent) As_AbstractAuthenticationFailureEvent() *AbstractAuthenticationFailureEvent {
	return e
}

const eventPackage = "org.springframework.security.authentication.event."

var (
	authenticationSuccessEventClass            = java.JDKClass(eventPackage + "AuthenticationSuccessEvent")
	interactiveAuthenticationSuccessEventClass = java.JDKClass(eventPackage + "InteractiveAuthenticationSuccessEvent")
	logoutSuccessEventClass                    = java.JDKClass(eventPackage + "LogoutSuccessEvent")
	sessionFixationProtectionEventClass        = java.JDKClass("org.springframework.security.web.authentication.session.SessionFixationProtectionEvent")
)

// AuthenticationSuccessEvent is published by a ProviderManager.
type AuthenticationSuccessEvent struct{ AbstractAuthenticationEvent }

func (e *AuthenticationSuccessEvent) Class_() *java.Class { return authenticationSuccessEventClass }

// InteractiveAuthenticationSuccessEvent is published by a login filter.
type InteractiveAuthenticationSuccessEvent struct{ AbstractAuthenticationEvent }

func (e *InteractiveAuthenticationSuccessEvent) Class_() *java.Class {
	return interactiveAuthenticationSuccessEventClass
}

// LogoutSuccessEvent is published by logout.
type LogoutSuccessEvent struct{ AbstractAuthenticationEvent }

func (e *LogoutSuccessEvent) Class_() *java.Class { return logoutSuccessEventClass }

// SessionFixationProtectionEvent is published when a login changes the
// session id.
type SessionFixationProtectionEvent struct{ AbstractAuthenticationEvent }

func (e *SessionFixationProtectionEvent) Class_() *java.Class { return sessionFixationProtectionEventClass }

func initEvent[T any](e *T, base *AbstractAuthenticationEvent, a Authentication) *T {
	base.authentication = a
	base.timestamp = java.CurrentTimeMillis()
	base.SetSelf(e)
	return e
}

func newAuthenticationSuccessEvent(a Authentication) *AuthenticationSuccessEvent {
	e := &AuthenticationSuccessEvent{}
	return initEvent(e, &e.AbstractAuthenticationEvent, a)
}

func newInteractiveAuthenticationSuccessEvent(a Authentication) *InteractiveAuthenticationSuccessEvent {
	e := &InteractiveAuthenticationSuccessEvent{}
	return initEvent(e, &e.AbstractAuthenticationEvent, a)
}

func newLogoutSuccessEvent(a Authentication) *LogoutSuccessEvent {
	e := &LogoutSuccessEvent{}
	return initEvent(e, &e.AbstractAuthenticationEvent, a)
}

func newSessionFixationProtectionEvent(a Authentication) *SessionFixationProtectionEvent {
	e := &SessionFixationProtectionEvent{}
	return initEvent(e, &e.AbstractAuthenticationEvent, a)
}

// AuthenticationFailureEvent is one of the failure events; Class_ names
// which, from the exception's class as DefaultAuthenticationEventPublisher
// maps it (by the exact class: a subclass of the mapped exceptions
// publishes nothing).
type AuthenticationFailureEvent struct {
	AbstractAuthenticationFailureEvent
	class *java.Class
}

func (e *AuthenticationFailureEvent) Class_() *java.Class { return e.class }

var failureEvents = map[string]string{
	"org.springframework.security.authentication.BadCredentialsException":                  "AuthenticationFailureBadCredentialsEvent",
	"org.springframework.security.core.userdetails.UsernameNotFoundException":              "AuthenticationFailureBadCredentialsEvent",
	"org.springframework.security.authentication.AccountExpiredException":                  "AuthenticationFailureExpiredEvent",
	"org.springframework.security.authentication.ProviderNotFoundException":                "AuthenticationFailureProviderNotFoundEvent",
	"org.springframework.security.authentication.DisabledException":                        "AuthenticationFailureDisabledEvent",
	"org.springframework.security.authentication.LockedException":                          "AuthenticationFailureLockedEvent",
	"org.springframework.security.authentication.AuthenticationServiceException":           "AuthenticationFailureServiceExceptionEvent",
	"org.springframework.security.authentication.CredentialsExpiredException":              "AuthenticationFailureCredentialsExpiredEvent",
	"org.springframework.security.authentication.InternalAuthenticationServiceException":   "AuthenticationFailureServiceExceptionEvent",
	"org.springframework.security.oauth2.server.resource.InvalidBearerTokenException":       "AuthenticationFailureBadCredentialsEvent",
	"org.springframework.security.authentication.InsufficientAuthenticationException":     "",
}

// newFailureEvent is DefaultAuthenticationEventPublisher's mapping; nil
// when the exception's class has none.
func newFailureEvent(ex isAuthenticationException, a Authentication) *AuthenticationFailureEvent {
	name := failureEvents[java.GetClass(ex.Self()).GetName()]
	if name == "" {
		return nil
	}
	e := &AuthenticationFailureEvent{class: java.JDKClass(eventPackage + name)}
	e.exception = ex.As_AuthenticationException()
	return initEvent(e, &e.AbstractAuthenticationEvent, a)
}

// publishEvent sends an event to the application's publisher, if it
// gave one.
func (c *Configuration) publishEvent(th *java.Thread, event any) {
	if c != nil && c.args.EventPublisher != nil {
		c.args.EventPublisher.PublishEvent(th, event)
	}
}
