// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/wiring"
)

// AuthenticationPrincipal is what Spring's argument resolver gives a
// handler parameter annotated @AuthenticationPrincipal: the principal
// of the current authentication, or nil when there is none. The
// generated handler adapter casts it to the parameter's type and
// passes null when it is not of that type, as the resolver does.
func AuthenticationPrincipal(th *java.Thread) any {
	a := currentAuthentication(th)
	if a == nil {
		return nil
	}
	return a.GetPrincipal()
}

// CurrentAuthentication is what Spring gives a handler parameter of
// type Authentication (or Principal): the current authentication, nil
// when there is none.
func CurrentAuthentication(th *java.Thread) Authentication {
	return currentAuthentication(th)
}

// WebAuthenticationDetailsSource is the class of that name; its only
// use is buildDetails, which is BuildDetails.
type WebAuthenticationDetailsSource struct{ java.Object }

// NewWebAuthenticationDetailsSource is `new WebAuthenticationDetailsSource()`.
func NewWebAuthenticationDetailsSource() *WebAuthenticationDetailsSource {
	s := &WebAuthenticationDetailsSource{}
	s.SetSelf(s)
	return s
}

// StringList reads a Java List<String> (null allowed) into the slice
// the CORS setters take; nil stays nil.
func StringList(list java.Collection) []string {
	if list == nil {
		return nil
	}
	out := []string{}
	for it := list.Iterator(); it.HasNext(); {
		out = append(out, java.AStr(it.Next()))
	}
	return out
}

// HttpMethodValueOf is HttpMethod.valueOf(String): the method's name.
func HttpMethodValueOf(method string) string {
	if method == java.NullString {
		panic(illegalArgument("Method must not be null"))
	}
	return method
}

// HttpMethodName is the name of an org.springframework.http.HttpMethod
// as the web pack represents it, or of a String.
func HttpMethodName(method any) string { return httpMethodName(method) }

// ConfigurationFromBeans fills ConfigurationArgs from the environment
// and beans found by hand, each nil when the application has no such
// bean: the single UserDetailsService, PasswordEncoder and
// AuthenticationProvider beans, and the bean named
// corsConfigurationSource. It cannot know how a bean is declared, so a
// CORS source that is an UrlBasedCorsConfigurationSource is taken as
// declared by a supertype, which leaves the chains' CorsFilter to the
// chains the application built (S32); set
// UrlBasedCorsConfigurationSourceDeclared on the result otherwise.
// Generated wiring uses NewConfigurationFromContext. NewConfiguration
// checks the environment: a property it does not implement is refused
// there, at startup.
func ConfigurationFromBeans(env Env, users, encoder, provider, cors any) *ConfigurationArgs {
	args := &ConfigurationArgs{Env: env}
	if u, ok := users.(UserDetailsService); ok {
		args.UserDetailsService = u
	}
	if s, ok := users.(UserDetailsPasswordService); ok {
		args.UserDetailsPasswordService = s
	}
	if e, ok := encoder.(PasswordEncoder); ok {
		args.PasswordEncoder = e
	}
	if p, ok := provider.(AuthenticationProvider); ok {
		args.AuthenticationProviders = []AuthenticationProvider{p}
	}
	if c, ok := cors.(CorsConfigurationSource); ok {
		args.CorsConfigurationSource = c
		_, args.UrlBasedCorsConfigurationSource = cors.(*UrlBasedCorsConfigurationSource)
	}
	return args
}

// The types Spring Security looks up in the application context.
const (
	userDetailsServiceType              = "org/springframework/security/core/userdetails/UserDetailsService"
	passwordEncoderType                 = "org/springframework/security/crypto/password/PasswordEncoder"
	authenticationProviderType          = "org/springframework/security/authentication/AuthenticationProvider"
	corsConfigurationSourceType         = "org/springframework/web/cors/CorsConfigurationSource"
	urlBasedCorsConfigurationSourceType = "org/springframework/web/cors/UrlBasedCorsConfigurationSource"
	corsFilterType                      = "org/springframework/web/filter/CorsFilter"
	corsConfigurationSourceBean         = "corsConfigurationSource"
	corsFilterBean                      = "corsFilter"
)

// NewConfigurationFromContext is NewConfiguration for generated
// wiring: it does in the wiring container the bean lookups Spring
// Security does in the application context. The single
// UserDetailsService, PasswordEncoder and AuthenticationProvider beans
// are found by type. The CORS source is the bean named
// corsConfigurationSource, as CorsConfigurer asks for it by that name;
// whether a bean is declared as UrlBasedCorsConfigurationSource, under
// any name, is read from the bean definitions, as Spring's lookup by
// type reads it before anything is instantiated (S32); and a bean
// named corsFilter, which Spring would use as a chain's CorsFilter, is
// noted so that cors() can refuse it. A bean of any other type Spring
// Security looks up, declared by the application or a library, is
// refused by name (S33).
func NewConfigurationFromContext(env Env, k *wiring.Container) (*Configuration, error) {
	if err := refuseUnmodelledLookups(k); err != nil {
		return nil, err
	}
	byType := func(typ string) (any, error) { return k.Get(typ, "", "", true) }
	users, err := byType(userDetailsServiceType)
	if err != nil {
		return nil, err
	}
	encoder, err := byType(passwordEncoderType)
	if err != nil {
		return nil, err
	}
	provider, err := byType(authenticationProviderType)
	if err != nil {
		return nil, err
	}
	// Select with a qualifier keeps the candidates of that bean name.
	var cors any
	named, err := k.Select(corsConfigurationSourceType, "", corsConfigurationSourceBean)
	if err != nil {
		return nil, err
	}
	if named != nil {
		if cors, err = k.Build(named, "the bean named "+corsConfigurationSourceBean); err != nil {
			return nil, err
		}
	}
	args := ConfigurationFromBeans(env, users, encoder, provider, cors)
	// More than one bean declared so is an error of Select and still
	// means the lookup by type finds one.
	declared, err := k.Select(urlBasedCorsConfigurationSourceType, "", "")
	args.UrlBasedCorsConfigurationSourceDeclared = declared != nil || err != nil
	filter, err := k.Select(corsFilterType, "", corsFilterBean)
	args.CorsFilterBean = filter != nil || err != nil
	return NewConfiguration(args)
}

// DefaultUserDetailsManagerFromBeans is DefaultUserDetailsManager for
// the wiring: encoder is the PasswordEncoder bean or nil.
func DefaultUserDetailsManagerFromBeans(env Env, encoder any) *InMemoryUserDetailsManager {
	e, _ := encoder.(PasswordEncoder)
	return DefaultUserDetailsManager(env, e)
}
