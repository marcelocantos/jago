// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import "github.com/marcelocantos/jago/rt/java"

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
// and the beans the wiring found, each nil when the application has no
// such bean: the single UserDetailsService, PasswordEncoder and
// AuthenticationProvider beans and the CorsConfigurationSource bean.
// NewConfiguration checks the environment: a property it does not
// implement is refused there, at startup.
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

// DefaultUserDetailsManagerFromBeans is DefaultUserDetailsManager for
// the wiring: encoder is the PasswordEncoder bean or nil.
func DefaultUserDetailsManagerFromBeans(env Env, encoder any) *InMemoryUserDetailsManager {
	e, _ := encoder.(PasswordEncoder)
	return DefaultUserDetailsManager(env, e)
}
