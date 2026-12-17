// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/wiring"
)

// What Spring Security's servlet configuration finds in the
// application context decides what it builds: a RoleHierarchy bean
// changes every hasRole, a GrantedAuthorityDefaults bean the role
// prefix, an HttpFirewall bean what requests are rejected. It finds
// them by type, whoever declared them, and the application's own code
// never mentions the lookup. This pack implements a few of those
// lookups; for the rest it builds what Spring builds when no bean of
// the type is there. So a bean of such a type that the application or
// a library declares is refused by name (S33).
//
// contextLookups classifies every type those classes look up, on
// every line (testdata/lookups, read from the jars' bytecode;
// TestEveryContextLookupIsClassified holds this table to it).

type lookupKind int

const (
	// lookupImplemented: the pack does the lookup, or the wiring gives
	// it the beans.
	lookupImplemented lookupKind = iota
	// lookupInfrastructure: the application context's own objects, and
	// beans Spring Security declares for itself; not something another
	// bean of the type can stand in for.
	lookupInfrastructure
	// lookupRefused: the pack builds what Spring builds without such a
	// bean. A bean of the type declared outside Spring's own
	// configuration is refused by name.
	lookupRefused
)

var contextLookups = map[string]lookupKind{
	// Implemented: ConfigurationArgs, the model's beans, or the proxy.
	"org.springframework.security.core.userdetails.UserDetailsService":                                        lookupImplemented,
	"org.springframework.security.core.userdetails.UserDetailsPasswordService":                                lookupImplemented,
	"org.springframework.security.crypto.password.PasswordEncoder":                                            lookupImplemented,
	"org.springframework.security.authentication.AuthenticationProvider":                                      lookupImplemented,
	"org.springframework.security.authentication.AuthenticationManager":                                       lookupImplemented,
	"org.springframework.web.cors.CorsConfigurationSource":                                                    lookupImplemented,
	"org.springframework.web.cors.UrlBasedCorsConfigurationSource":                                            lookupImplemented,
	"org.springframework.web.filter.CorsFilter":                                                               lookupImplemented, // ConfigurationArgs.CorsFilterBean: cors() refuses it
	"org.springframework.security.web.SecurityFilterChain":                                                    lookupImplemented,
	"org.springframework.security.config.annotation.web.configuration.WebSecurityCustomizer":                  lookupImplemented, // FilterChainProxyArgs.Ignoring, held to the application's chains
	"org.springframework.security.config.annotation.web.builders.HttpSecurity":                                lookupImplemented,
	"org.springframework.security.config.annotation.authentication.builders.AuthenticationManagerBuilder":     lookupImplemented,
	"org.springframework.security.config.annotation.authentication.configuration.AuthenticationConfiguration": lookupImplemented,

	// Infrastructure.
	"org.springframework.context.ApplicationContext":                           lookupInfrastructure,
	"org.springframework.beans.factory.ObjectProvider":                         lookupInfrastructure,
	"org.springframework.beans.factory.config.AutowireCapableBeanFactory":      lookupInfrastructure,
	"org.springframework.beans.factory.config.ConfigurableListableBeanFactory": lookupInfrastructure,
	"java.lang.Object":                        lookupInfrastructure, // a type argument
	"java.util.List":                          lookupInfrastructure, // of the beans above
	"jakarta.servlet.http.HttpServletRequest": lookupInfrastructure, // a type argument
	"org.springframework.security.web.access.intercept.RequestAuthorizationContext":              lookupInfrastructure, // a type argument
	"org.springframework.security.config.annotation.web.configurers.ExceptionHandlingConfigurer": lookupInfrastructure, // a configurer of the same HttpSecurity
	"org.springframework.security.config.annotation.web.configurers.LogoutConfigurer":            lookupInfrastructure, // a configurer of the same HttpSecurity
	"org.springframework.security.context.DelegatingApplicationListener":                         lookupInfrastructure, // Spring Security's own bean
	// The classes carrying @EnableWebSecurity: a lookup by annotation.
	"org.springframework.security.config.annotation.authentication.configuration.EnableGlobalAuthentication": lookupInfrastructure,

	// Refused when the application declares one.
	"org.springframework.security.access.hierarchicalroles.RoleHierarchy":                                                       lookupRefused,
	"org.springframework.security.config.core.GrantedAuthorityDefaults":                                                         lookupRefused,
	"org.springframework.security.access.PermissionEvaluator":                                                                   lookupRefused,
	"org.springframework.security.authentication.AuthenticationTrustResolver":                                                   lookupRefused,
	"org.springframework.security.authentication.AuthenticationEventPublisher":                                                  lookupRefused, // Boot's own is ConfigurationArgs.EventPublisher
	"org.springframework.security.authorization.AuthorizationEventPublisher":                                                    lookupRefused,
	"org.springframework.security.authorization.AuthorizationManager":                                                           lookupRefused,
	"org.springframework.security.authorization.AuthorizationManagerFactory":                                                    lookupRefused,
	"org.springframework.security.authentication.password.CompromisedPasswordChecker":                                           lookupRefused,
	"org.springframework.security.config.Customizer":                                                                            lookupRefused, // Security 7 applies Customizer beans to every HttpSecurity
	"org.springframework.security.config.ObjectPostProcessor":                                                                   lookupRefused,
	"org.springframework.security.config.annotation.authentication.configuration.GlobalAuthenticationConfigurerAdapter":         lookupRefused,
	"org.springframework.security.config.annotation.web.WebSecurityConfigurer":                                                  lookupRefused,
	"org.springframework.security.config.observation.SecurityObservationSettings":                                               lookupRefused,
	"org.springframework.security.core.annotation.AnnotationTemplateExpressionDefaults":                                         lookupRefused,
	"org.springframework.security.core.context.SecurityContextHolderStrategy":                                                   lookupRefused,
	"org.springframework.security.core.session.SessionRegistry":                                                                 lookupRefused,
	"org.springframework.security.web.FilterChainProxy$FilterChainDecorator":                                                    lookupRefused,
	"org.springframework.security.web.PortMapper":                                                                               lookupRefused,
	"org.springframework.security.web.PortResolver":                                                                             lookupRefused,
	"org.springframework.security.web.access.AuthorizationManagerWebInvocationPrivilegeEvaluator$HttpServletRequestTransformer": lookupRefused,
	"org.springframework.security.web.firewall.HttpFirewall":                                                                    lookupRefused,
	"org.springframework.security.web.firewall.RequestRejectedHandler":                                                          lookupRefused,
	"org.springframework.security.web.savedrequest.RequestCache":                                                                lookupRefused,
	"org.springframework.security.web.servlet.util.matcher.PathPatternRequestMatcher$Builder":                                   lookupRefused,
	"org.springframework.web.accept.ContentNegotiationStrategy":                                                                 lookupRefused,
	"org.springframework.web.cors.PreFlightRequestHandler":                                                                      lookupRefused,
	"org.springframework.web.servlet.handler.HandlerMappingIntrospector":                                                        lookupRefused,
	"io.micrometer.observation.ObservationRegistry":                                                                             lookupRefused,
}

// springOwnBean reports a bean declared by Spring itself (Spring
// Framework, Spring Security, Spring Boot's auto-configuration): the
// recordings are of applications that have those, and the build asks
// about the ones that are not modelled (the generator's participants).
func springOwnBean(c *wiring.Candidate) bool {
	if strings.HasPrefix(c.Source, "org/springframework/") {
		return true
	}
	// The witness records a bean Spring registered when the definition
	// names no factory. Its source is then jago/witness, and its type
	// is Spring's class. An application bean of a looked-up type has
	// the application's class.
	return c.Presence && strings.HasPrefix(c.Type, "org/springframework/")
}

// refuseUnmodelledLookups refuses a bean, declared outside Spring's
// own configuration, of a type Spring Security looks up and this pack
// does not implement.
func refuseUnmodelledLookups(k *wiring.Container) error {
	var types []string
	for typ, kind := range contextLookups {
		if kind == lookupRefused {
			types = append(types, typ)
		}
	}
	sort.Strings(types)
	for _, typ := range types {
		internal := strings.ReplaceAll(typ, ".", "/")
		cand, err := k.Select(internal, "", "")
		switch {
		case err != nil:
			// Several beans of the type: at least one is not Spring's
			// single own.
			return &NotImplementedError{Member: fmt.Sprintf("beans of type %s: Spring Security looks the type up in the application context, and this pack implements only "+
				"what it does without such a bean (%v)", typ, err)}
		case cand != nil && !springOwnBean(cand):
			return &NotImplementedError{Member: fmt.Sprintf("the bean %s of type %s, declared by %s: Spring Security looks the type up in the application context, and this pack "+
				"implements only what it does without such a bean", cand.Name, typ, strings.ReplaceAll(cand.Source, "/", "."))}
		}
	}
	return nil
}
