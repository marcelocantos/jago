// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"fmt"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// Each configuration is the Go the translator would emit for the
// recorder's configuration class of the same name
// (testdata/recorder/src/boot3/java/recorder/config).

type (
	hs  = security.HttpSecurity
	az  = security.AuthorizeHttpRequestsConfigurer
	sfc = security.SecurityFilterChain
)

// world is what a configuration sees: the security configuration bean
// and the application's other beans.
type world struct {
	config *security.Configuration
	users  security.UserDetailsService
	// manager is set by configurations that declare an AuthenticationManager bean.
	manager func() security.AuthenticationManager
	// properties are the container's settings for the profile.
	includeMessage bool
	forwardHeaders bool
}

type configuration struct {
	// beans prepares the ConfigurationArgs; nil uses the shared users.
	beans func(args *security.ConfigurationArgs, w *world)
	// chains builds the SecurityFilterChain beans in bean order.
	chains func(w *world) []sfc
	// noMessage is server.error.include-message=never.
	noMessage      bool
	forwardHeaders bool
	// ignoring are the patterns of the WebSecurityCustomizer's web.ignoring().
	ignoring []string
}

func csrfOff(c *security.CsrfConfigurer)          { c.Disable() }
func basicDefaults(*security.HttpBasicConfigurer) {}
func stateless(s *security.SessionManagementConfigurer) {
	s.SessionCreationPolicy(security.SessionStateless)
}

var configurations = map[string]configuration{
	"basic": {chains: func(w *world) []sfc {
		http := w.config.HttpSecurity()
		http.Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/public/**", "/error"}).PermitAll().
					RequestMatchersMethod("DELETE", []string{"/api/**"}).HasRole("ADMIN").
					RequestMatchersMethod("POST", []string{"/api/items"}).HasAuthority("perm:write").
					RequestMatchersMethod("OPTIONS", nil).PermitAll().
					RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
					RequestMatchers([]string{"/user/**"}).HasAnyRole([]string{"USER", "STAFF"}).
					RequestMatchers([]string{"/a/deny/**"}).DenyAll().
					RequestMatchers([]string{"/a/authority"}).HasAnyAuthority([]string{"perm:read", "perm:write"}).
					RequestMatchers([]string{"/a/exact"}).HasRole("ADMIN").
					RequestMatchers([]string{"/a/full/**"}).FullyAuthenticated().
					RequestMatchers([]string{"/a/anon"}).Anonymous().
					RequestMatchers([]string{"/a/expr/**"}).
					Access(security.NewWebExpressionAuthorizationManager("hasRole('ADMIN') or hasAuthority('perm:read')")).
					RequestMatchers([]string{"/a/files/*.json"}).PermitAll().
					RequestMatchers([]string{"/a/item/{id}"}).PermitAll().
					RequestMatchers([]string{"/a/Case"}).PermitAll().
					RequestMatchers([]string{"/a/one/*/end"}).PermitAll().
					RequestMatchers([]string{"/missing/open/**"}).PermitAll().
					AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		return []sfc{http.Build()}
	}},
	"basic-noerror": {noMessage: true, chains: func(w *world) []sfc {
		http := w.config.HttpSecurity()
		http.Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/public/**", "/missing/open/**"}).PermitAll().
					RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
					AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		return []sfc{http.Build()}
	}},
	"stateless": {chains: func(w *world) []sfc {
		http := w.config.HttpSecurity()
		http.Csrf(csrfOff).
			SessionManagement(stateless).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/public/**", "/error"}).PermitAll().
					RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
					AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		return []sfc{http.Build()}
	}},
	"no-entry-point": {chains: func(w *world) []sfc {
		http := w.config.HttpSecurity()
		http.Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/public/**", "/error"}).PermitAll().AnyRequest().Authenticated()
			})
		return []sfc{http.Build()}
	}},
	"default-user": {
		beans: func(args *security.ConfigurationArgs, w *world) {
			// Boot's UserDetailsServiceAutoConfiguration bean.
			manager := security.DefaultUserDetailsManager(mapEnv{
				"spring.security.user.name": "boot", "spring.security.user.password": "bootpw", "spring.security.user.roles": "USER,OPS",
			}, nil)
			args.UserDetailsService, args.UserDetailsPasswordService = manager, manager
		},
		chains: func(w *world) []sfc {
			http := w.config.HttpSecurity()
			http.Csrf(csrfOff).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/public/**", "/error"}).PermitAll().
						RequestMatchers([]string{"/admin/**"}).HasRole("OPS").
						AnyRequest().Authenticated()
				}).
				HttpBasic(basicDefaults)
			return []sfc{http.Build()}
		},
	},
	"sessions": {chains: func(w *world) []sfc {
		policy := func(prefix string, p *security.SessionCreationPolicy) sfc {
			http := w.config.HttpSecurity()
			http.SecurityMatcher([]string{prefix + "/**"}).
				Csrf(csrfOff).
				SessionManagement(func(s *security.SessionManagementConfigurer) { s.SessionCreationPolicy(p) }).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{prefix + "/open/**"}).PermitAll().AnyRequest().Authenticated()
				}).
				HttpBasic(basicDefaults)
			return http.Build()
		}
		return []sfc{
			policy("/a", security.SessionAlways), policy("/b", security.SessionIfRequired),
			policy("/c", security.SessionNever), policy("/d", security.SessionStateless),
		}
	}},
	"csrf-session": {chains: func(w *world) []sfc {
		http := w.config.HttpSecurity()
		http.AuthorizeHttpRequests(func(auth *az) {
			auth.RequestMatchers([]string{"/public/**", "/error", "/csrf"}).PermitAll().AnyRequest().Authenticated()
		}).HttpBasic(basicDefaults)
		return []sfc{http.Build()}
	}},
	"csrf-cookie": {chains: func(w *world) []sfc {
		a := w.config.HttpSecurity()
		a.SecurityMatcher([]string{"/a/**"}).
			Csrf(func(c *security.CsrfConfigurer) {
				c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse())
			}).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/a/open/**", "/a/csrf"}).PermitAll().AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		b := w.config.HttpSecurity()
		b.SecurityMatcher([]string{"/b/**"}).
			Csrf(func(c *security.CsrfConfigurer) {
				c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse()).
					CsrfTokenRequestHandler(security.NewCsrfTokenRequestAttributeHandler())
			}).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/b/open/**", "/b/csrf"}).PermitAll().AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		c := w.config.HttpSecurity()
		c.SecurityMatcher([]string{"/c/**"}).
			Csrf(func(c *security.CsrfConfigurer) { c.IgnoringRequestMatchers([]string{"/c/hook/**"}) }).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/c/open/**", "/c/hook/**", "/c/csrf"}).PermitAll().AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		d := w.config.HttpSecurity()
		d.SecurityMatcher([]string{"/d/**"}).
			Csrf(func(c *security.CsrfConfigurer) { c.CsrfTokenRepository(security.NewCookieCsrfTokenRepository()) }).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().PermitAll() })
		return []sfc{a.Build(), b.Build(), c.Build(), d.Build()}
	}},
	"handlers": {chains: func(w *world) []sfc {
		a := w.config.HttpSecurity()
		a.SecurityMatcher([]string{"/a/**"}).
			Csrf(csrfOff).
			ExceptionHandling(func(ex *security.ExceptionHandlingConfigurer) {
				ex.AuthenticationEntryPoint(&jsonEntryPoint{label: "a"}).AccessDeniedHandler(&jsonDeniedHandler{label: "a"})
			}).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/a/admin/**"}).HasRole("ADMIN").AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		b := w.config.HttpSecurity()
		b.SecurityMatcher([]string{"/b/**"}).
			Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/b/admin/**"}).HasRole("ADMIN").AnyRequest().Authenticated()
			}).
			HttpBasic(func(basic *security.HttpBasicConfigurer) { basic.AuthenticationEntryPoint(&jsonEntryPoint{label: "b"}) })
		c := w.config.HttpSecurity()
		c.SecurityMatcher([]string{"/c/**"}).
			Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
			HttpBasic(func(basic *security.HttpBasicConfigurer) { basic.RealmName(`My "Realm"`) })
		d := w.config.HttpSecurity()
		d.SecurityMatcher([]string{"/d/**"}).
			Csrf(csrfOff).
			ExceptionHandling(func(ex *security.ExceptionHandlingConfigurer) {
				ex.AuthenticationEntryPoint(security.NewHttpStatusEntryPoint(int32(401))).
					AccessDeniedHandler(security.AccessDeniedHandlerFunc(func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, denied *security.AccessDeniedException) {
						response.SetStatus(403)
					}))
			}).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/d/admin/**"}).HasRole("ADMIN").AnyRequest().Authenticated()
			}).
			AddFilterBefore(newTokenFilter(w.users), usernamePasswordAuthenticationFilter)
		entryPoint := security.NewBasicAuthenticationEntryPoint()
		entryPoint.SetRealmName("explicit")
		e := w.config.HttpSecurity()
		e.SecurityMatcher([]string{"/e/**"}).
			Csrf(csrfOff).
			ExceptionHandling(func(ex *security.ExceptionHandlingConfigurer) { ex.AuthenticationEntryPoint(entryPoint) }).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/e/admin/**"}).HasRole("ADMIN").AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		return []sfc{a.Build(), b.Build(), c.Build(), d.Build(), e.Build()}
	}},
	"extra": {chains: func(w *world) []sfc {
		a := w.config.HttpSecurity()
		a.SecurityMatcher([]string{"/a/**", "/logout"}).
			Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/a/item/{id:\\d+}"}).PermitAll().
					RequestMatchers([]string{"/a/pair/{x}-{y}"}).PermitAll().
					RequestMatchers([]string{"/a/star/*"}).PermitAll().
					RequestMatchers([]string{"/a/q?"}).PermitAll().
					RequestMatchers([]string{"/a/pre*fix/x"}).PermitAll().
					RequestMatchers([]string{"/a/lambda/**"}).Access(security.AuthorizationManagerFunc(
					func(th *java.Thread, authentication func() security.Authentication, context any) *security.AuthorizationDecision {
						request := context.(*security.RequestAuthorizationContext).GetRequest()
						return security.NewAuthorizationDecision(request.GetHeader("X-Let-In") != java.NullString)
					})).
					RequestMatchers([]string{"/a/anonrole/**"}).HasAuthority("ROLE_ANONYMOUS").
					RequestMatchers([]string{"/a/notadmin/**"}).Not().HasRole("ADMIN").
					AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		b := w.config.HttpSecurity()
		b.SecurityMatcher([]string{"/b/**"}).
			SessionManagement(func(s *security.SessionManagementConfigurer) {
				s.SessionCreationPolicy(security.SessionIfRequired)
			}).
			Logout(func(l *security.LogoutConfigurer) {
				l.LogoutUrl("/b/signout").LogoutSuccessHandler(security.LogoutSuccessHandlerFunc(
					func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, authentication security.Authentication) {
						response.SetStatus(200)
						name := "nobody"
						if authentication != nil {
							name = authentication.GetName()
						}
						response.GetWriter().Write("bye " + name)
					}))
			}).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/b/open/**", "/b/csrf"}).PermitAll().AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		c := w.config.HttpSecurity()
		c.SecurityMatcher([]string{"/c/**"}).
			Csrf(csrfOff).
			Logout(func(l *security.LogoutConfigurer) { l.Disable() }).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
			HttpBasic(basicDefaults)
		d := w.config.HttpSecurity()
		d.SecurityMatcher([]string{"/d/**"}).
			Csrf(csrfOff).
			Logout(func(l *security.LogoutConfigurer) { l.LogoutUrl("/d/out").LogoutSuccessUrl("/d/open/bye").PermitAll() }).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/d/open/**"}).PermitAll().AnyRequest().Authenticated()
			}).
			AddFilterBefore(newTokenFilter(w.users), usernamePasswordAuthenticationFilter)
		e := w.config.HttpSecurity()
		e.SecurityMatcher([]string{"/e/**"}).
			Csrf(csrfOff).
			RequestCacheDisable().
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
			HttpBasic(basicDefaults)
		return []sfc{a.Build(), b.Build(), c.Build(), d.Build(), e.Build()}
	}},
	"options": {forwardHeaders: false, ignoring: []string{"/f/ignored/**"}, chains: func(w *world) []sfc {
		local := func() *security.InMemoryUserDetailsManager {
			return security.NewInMemoryUserDetailsManager([]security.UserDetails{
				security.UserWithUsername("local").Password("{noop}pw").Roles([]string{"LOCAL"}).Build(),
			})
		}
		hasHeader := func(name string) security.RequestMatcher {
			return security.RequestMatcherFunc(func(r security.HttpServletRequest) bool { return r.GetHeader(name) != java.NullString })
		}
		tokens := security.NewCookieCsrfTokenRepository()
		tokens.SetCookieName("TOK")
		tokens.SetHeaderName("X-TOK")
		tokens.SetParameterName("tok")
		tokens.SetCookiePath("/a")
		a := w.config.HttpSecurity()
		a.SecurityMatcherOf(security.RequestMatcherFunc(func(r security.HttpServletRequest) bool {
			return java.StringStartsWith(r.GetRequestURI(), "/a/")
		})).
			Csrf(func(c *security.CsrfConfigurer) {
				c.CsrfTokenRepository(tokens).RequireCsrfProtectionMatcher(hasHeader("X-Protect"))
			}).
			ExceptionHandling(func(ex *security.ExceptionHandlingConfigurer) {
				ex.DefaultAuthenticationEntryPointFor(security.NewHttpStatusEntryPoint(int32(418)), hasHeader("X-Tea"))
			}).
			Headers(func(h *security.HeadersConfigurer) {
				h.HttpStrictTransportSecurity(func(s *security.HstsConfig) { s.Preload(true) }).
					CrossOriginOpenerPolicy(func(p *security.CrossOriginPolicyConfig) { p.Policy("SAME_ORIGIN") }).
					CrossOriginEmbedderPolicy(func(p *security.CrossOriginPolicyConfig) { p.Policy("REQUIRE_CORP") }).
					CrossOriginResourcePolicy(func(p *security.CrossOriginPolicyConfig) { p.Policy("SAME_SITE") })
			}).
			Anonymous(func(an *security.AnonymousConfigurer) { an.Key("a-key") }).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/a/open/**", "/a/csrf"}).PermitAll().AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		b := w.config.HttpSecurity()
		b.SecurityMatcher([]string{"/b/**"}).
			Csrf(csrfOff).
			UserDetailsService(local()).
			Logout(func(l *security.LogoutConfigurer) {
				l.LogoutRequestMatcher(security.RequestMatcherFunc(func(r security.HttpServletRequest) bool {
					return java.StringEndsWith(r.GetRequestURI(), "/b/bye")
				})).
					AddLogoutHandler(security.LogoutHandlerFunc(func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, authentication security.Authentication) {
						name := "nobody"
						if authentication != nil {
							name = authentication.GetName()
						}
						response.AddHeader("X-Logout", name)
					})).
					InvalidateHttpSession(false).
					ClearAuthentication(false)
			}).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/b/open/**"}).PermitAll().AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		sessionTokens := security.NewHttpSessionCsrfTokenRepository()
		sessionTokens.SetHeaderName("X-C")
		sessionTokens.SetParameterName("c")
		sessionTokens.SetSessionAttributeName("CTOK")
		c := w.config.HttpSecurity()
		c.SecurityMatcher([]string{"/c/**"}).
			Csrf(func(cs *security.CsrfConfigurer) { cs.CsrfTokenRepository(sessionTokens) }).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().PermitAll() })
		provider := security.NewDaoAuthenticationProvider(w.users)
		provider.SetHideUserNotFoundExceptions(false)
		d := w.config.HttpSecurity()
		d.SecurityMatcher([]string{"/d/**"}).
			Csrf(csrfOff).
			AuthenticationManager(security.NewProviderManager([]security.AuthenticationProvider{provider}, nil)).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
			HttpBasic(func(basic *security.HttpBasicConfigurer) { basic.AuthenticationEntryPoint(&jsonEntryPoint{label: "d"}) })
		e := w.config.HttpSecurity()
		e.SecurityMatcher([]string{"/e/**"}).
			Csrf(csrfOff).
			AuthenticationProvider(security.NewDaoAuthenticationProvider(local())).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
			HttpBasic(func(basic *security.HttpBasicConfigurer) { basic.AuthenticationEntryPoint(&jsonEntryPoint{label: "e"}) })
		f := w.config.HttpSecurity()
		f.SecurityMatcher([]string{"/f/**"}).
			Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
			HttpBasic(basicDefaults)
		return []sfc{a.Build(), b.Build(), c.Build(), d.Build(), e.Build(), f.Build()}
	}},
	"chains":         {chains: func(w *world) []sfc { return chainsConfig(w, false) }},
	"chains-default": {chains: func(w *world) []sfc { return chainsConfig(w, true) }},
	"token": {
		beans: func(args *security.ConfigurationArgs, w *world) {
			u := users()
			args.UserDetailsService, args.UserDetailsPasswordService = u, u
			w.users = u
			// @Bean AuthenticationManager authenticationManager(AuthenticationConfiguration c) { return c.getAuthenticationManager(); }
			w.manager = func() security.AuthenticationManager { return w.config.GetAuthenticationManager() }
		},
		chains: func(w *world) []sfc {
			http := w.config.HttpSecurity()
			http.Csrf(csrfOff).
				SessionManagement(stateless).
				ExceptionHandling(func(ex *security.ExceptionHandlingConfigurer) {
					ex.AuthenticationEntryPoint(&jsonEntryPoint{label: "token"}).AccessDeniedHandler(&jsonDeniedHandler{label: "token"})
				}).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/public/**", "/error"}).PermitAll().
						RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
						AnyRequest().Authenticated()
				}).
				AddFilterBefore(newTokenFilter(w.users), usernamePasswordAuthenticationFilter).
				AddFilterAfter(newClearFilter(), tokenFilterClass).
				AddFilterBefore(newTraceFilter("before-context"), securityContextHolderFilterClass).
				AddFilterAfter(newTraceFilter("after-headers"), headerWriterFilterClass).
				AddFilterAt(newTraceFilter("at-basic"), basicAuthenticationFilterClass).
				AddFilterAfter(newTraceFilter("after-authorization"), authorizationFilterClass)
			return []sfc{http.Build()}
		},
	},
	"anonymous": {chains: func(w *world) []sfc {
		a := w.config.HttpSecurity()
		a.SecurityMatcher([]string{"/a/**"}).
			Csrf(csrfOff).
			Anonymous(func(an *security.AnonymousConfigurer) { an.Disable() }).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/a/open/**"}).PermitAll().
					RequestMatchers([]string{"/a/anon/**"}).Anonymous().
					AnyRequest().Authenticated()
			})
		b := w.config.HttpSecurity()
		b.SecurityMatcher([]string{"/b/**"}).
			Csrf(csrfOff).
			Anonymous(func(an *security.AnonymousConfigurer) { an.Principal("guest").Authorities([]string{"ROLE_GUEST"}) }).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/b/guest/**"}).HasRole("GUEST").
					RequestMatchers([]string{"/b/anon/**"}).Anonymous().
					RequestMatchers([]string{"/b/open/**"}).PermitAll().
					AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		c := w.config.HttpSecurity()
		c.SecurityMatcher([]string{"/c/**"}).
			Csrf(csrfOff).
			Anonymous(func(an *security.AnonymousConfigurer) { an.Disable() }).
			AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/c/open/**"}).PermitAll().
					RequestMatchers([]string{"/c/admin/**"}).HasRole("ADMIN").
					AnyRequest().Authenticated()
			}).
			HttpBasic(basicDefaults)
		return []sfc{a.Build(), b.Build(), c.Build()}
	}},
	"headers": {forwardHeaders: true, chains: func(w *world) []sfc {
		open := func(prefix string) *hs {
			http := w.config.HttpSecurity()
			return http.SecurityMatcher([]string{prefix + "/**"}).
				Csrf(csrfOff).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{prefix + "/secret/**"}).Authenticated().AnyRequest().PermitAll()
				}).
				HttpBasic(basicDefaults)
		}
		type hc = security.HeadersConfigurer
		return []sfc{
			open("/a").Build(),
			open("/b").Headers(func(h *hc) { h.Disable() }).Build(),
			open("/c").Headers(func(h *hc) {
				h.FrameOptions(func(f *security.FrameOptionsConfig) { f.SameOrigin() }).
					ContentSecurityPolicy(func(c *security.ContentSecurityPolicyConfig) {
						c.PolicyDirectives("default-src 'self'; frame-ancestors 'none'")
					}).
					ReferrerPolicy(func(r *security.ReferrerPolicyConfig) { r.Policy("SAME_ORIGIN") }).
					PermissionsPolicyHeader(func(p *security.PermissionsPolicyConfig) { p.Policy("geolocation=(self)") }).
					XssProtection(func(x *security.XXssConfig) { x.HeaderValue("ENABLED_MODE_BLOCK") }).
					HttpStrictTransportSecurity(func(s *security.HstsConfig) { s.IncludeSubDomains(false).MaxAgeInSeconds(600) })
			}).Build(),
			open("/d").Headers(func(h *hc) {
				h.CacheControl(func(c *security.CacheControlConfig) { c.Disable() }).
					ContentTypeOptions(func(o *security.ContentTypeOptionsConfig) { o.Disable() }).
					XssProtection(func(x *security.XXssConfig) { x.Disable() }).
					HttpStrictTransportSecurity(func(s *security.HstsConfig) { s.Disable() })
			}).Build(),
			open("/e").Headers(func(h *hc) {
				h.DefaultsDisabled().
					CacheControl(func(*security.CacheControlConfig) {}).
					AddStaticHeader("X-Custom", []string{"one", "two"})
			}).Build(),
			open("/f").Headers(func(h *hc) {
				h.ContentSecurityPolicy(func(c *security.ContentSecurityPolicyConfig) {
					c.PolicyDirectives("script-src 'self'").ReportOnly()
				}).
					CrossOriginOpenerPolicy(func(*security.CrossOriginPolicyConfig) {}).
					FrameOptions(func(f *security.FrameOptionsConfig) { f.Deny() })
			}).Build(),
		}
	}},
	"cors": {
		beans: func(args *security.ConfigurationArgs, w *world) {
			u := users()
			args.UserDetailsService, args.UserDetailsPasswordService = u, u
			yes, maxAge := true, int64(3600)
			api := security.NewCorsConfiguration()
			api.SetAllowedOrigins([]string{"https://app.example", "https://other.example"})
			api.SetAllowedMethods([]string{"GET", "POST", "PUT"})
			api.SetAllowedHeaders([]string{"Content-Type", "Authorization"})
			api.SetExposedHeaders([]string{"X-Total", "X-Page"})
			api.SetAllowCredentials(&yes)
			api.SetMaxAge(&maxAge)
			open := security.NewCorsConfiguration()
			open.SetAllowedOriginPatterns([]string{"https://*.example.org"})
			open.ApplyPermitDefaultValues()
			any := security.NewCorsConfiguration()
			any.SetAllowedOrigins([]string{"*"})
			any.SetAllowedMethods([]string{"*"})
			any.SetAllowedHeaders([]string{"*"})
			source := security.NewUrlBasedCorsConfigurationSource()
			source.RegisterCorsConfiguration("/api/**", api)
			source.RegisterCorsConfiguration("/public/**", open)
			source.RegisterCorsConfiguration("/a/**", any)
			args.CorsConfigurationSource = source
			args.UrlBasedCorsConfigurationSource = true
		},
		chains: func(w *world) []sfc {
			http := w.config.HttpSecurity()
			http.Cors(func(*security.CorsConfigurer) {}).
				Csrf(csrfOff).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/public/**", "/error"}).PermitAll().AnyRequest().Authenticated()
				}).
				HttpBasic(basicDefaults)
			return []sfc{http.Build()}
		},
	},
	"method": {chains: func(w *world) []sfc {
		http := w.config.HttpSecurity()
		http.Csrf(csrfOff).
			AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().PermitAll() }).
			HttpBasic(basicDefaults)
		return []sfc{http.Build()}
	}},
	"legacy": {chains: func(w *world) []sfc {
		http := w.config.HttpSecurity()
		http.CsrfChained().Disable().
			SessionManagementChained().SessionCreationPolicy(security.SessionStateless).
			And().
			AuthorizeRequestsChained().
			RequestMatchers([]string{"/public/**", "/error"}).PermitAll().
			RequestMatchersMethod("DELETE", []string{"/api/**"}).HasRole("ADMIN").
			RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
			RequestMatchers([]string{"/user/**"}).HasAnyAuthority([]string{"ROLE_USER", "perm:read"}).
			RequestMatchers([]string{"/a/expr/**"}).AccessExpression("hasRole('ADMIN') or hasAuthority('perm:read')").
			RequestMatchers([]string{"/a/anon"}).Anonymous().
			RequestMatchers([]string{"/a/deny/**"}).DenyAll().
			AnyRequest().Authenticated().
			And().
			HttpBasicChained()
		return []sfc{http.Build()}
	}},
	"userdetails": {
		beans: func(args *security.ConfigurationArgs, w *world) {
			service := newAppUserDetailsService()
			encoder := security.NewBCryptPasswordEncoder(nil)
			provider := security.NewDaoAuthenticationProvider(nil)
			provider.SetUserDetailsService(service)
			provider.SetPasswordEncoder(encoder)
			manager := security.NewProviderManager([]security.AuthenticationProvider{provider}, nil)
			args.UserDetailsService, args.PasswordEncoder = service, encoder
			args.AuthenticationProviders = []security.AuthenticationProvider{provider}
			args.AuthenticationManager = func() security.AuthenticationManager { return manager }
			w.users = service
			w.manager = func() security.AuthenticationManager { return manager }
		},
		chains: func(w *world) []sfc {
			http := w.config.HttpSecurity()
			http.Csrf(csrfOff).
				AuthenticationProvider(w.config.Providers()[0]).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/public/**", "/error"}).PermitAll().
						RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
						AnyRequest().Authenticated()
				}).
				HttpBasic(func(basic *security.HttpBasicConfigurer) {
					basic.AuthenticationEntryPoint(&jsonEntryPoint{label: "userdetails"})
				})
			return []sfc{http.Build()}
		},
	},
}

func chainsConfig(w *world, withDefault bool) []sfc {
	api := w.config.HttpSecurity()
	api.SecurityMatcher([]string{"/api/**"}).
		Csrf(csrfOff).
		SessionManagement(stateless).
		AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
		HttpBasic(func(basic *security.HttpBasicConfigurer) { basic.RealmName("api") })
	shadowed := w.config.HttpSecurity()
	shadowed.SecurityMatcher([]string{"/api/special/**", "/admin/**", "/user/**"}).
		Csrf(csrfOff).
		AuthorizeHttpRequests(func(auth *az) {
			auth.RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
				RequestMatchers([]string{"/api/special/**"}).PermitAll().
				AnyRequest().Authenticated()
		}).
		HttpBasic(func(basic *security.HttpBasicConfigurer) { basic.RealmName("admin") })
	registry := w.config.HttpSecurity()
	registry.SecurityMatchers(func(m *security.RequestMatcherConfigurer) {
		m.RequestMatchers([]string{"/a/**", "/b/**"}).RequestMatchersMethod("DELETE", []string{"/c/**"})
	}).
		Csrf(csrfOff).
		AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().DenyAll() })
	chains := []sfc{api.Build(), shadowed.Build(), registry.Build()}
	if withDefault {
		rest := w.config.HttpSecurity()
		rest.Csrf(csrfOff).AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().PermitAll() })
		chains = append(chains, rest.Build())
	}
	return chains
}

type mapEnv map[string]string

func (m mapEnv) Get(key string) (string, bool) {
	v, ok := m[key]
	return v, ok
}

// buildConfiguration wires one configuration into a container, as the
// generated main.go wires an application: beans, then the chains in
// bean order into the FilterChainProxy, which the container runs
// before dispatch.
// bootLine is one recorded Spring Boot line and the Spring Security
// version it ships.
type bootLine struct {
	boot, major, security string
}

var bootLines = []bootLine{
	{boot: "3.5", major: "3", security: "6.5.11"},
	{boot: "4.0", major: "4", security: "7.0.2"},
	{boot: "4.2", major: "4", security: "7.2.0"},
}

func buildConfiguration(name string, line bootLine) (container *sectest.Container, err error) {
	container, _, err = buildChains(name, line)
	return container, err
}

func buildChains(name string, line bootLine) (container *sectest.Container, chains []sfc, err error) {
	if err := security.UseVersion(line.security); err != nil {
		return nil, nil, err
	}
	c, ok := configurations[name]
	if !ok {
		return nil, nil, fmt.Errorf("no configuration %s", name)
	}
	defer func() {
		if r := recover(); r != nil {
			if refusal, ok := r.(*security.NotImplementedError); ok {
				container, chains, err = nil, nil, refusal
				return
			}
			panic(r)
		}
	}()
	w := &world{}
	args := &security.ConfigurationArgs{}
	if c.beans != nil {
		c.beans(args, w)
	} else {
		u := users()
		args.UserDetailsService, args.UserDetailsPasswordService = u, u
		w.users = u
	}
	w.config, err = security.NewConfiguration(args)
	if err != nil {
		return nil, nil, err
	}
	chains = c.chains(w)
	var ignoring []security.RequestMatcher
	for _, pattern := range c.ignoring {
		m, err := security.NewPathPatternMatcher("", pattern)
		if err != nil {
			return nil, nil, err
		}
		ignoring = append(ignoring, m)
	}
	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains, Ignoring: ignoring})
	if err != nil {
		return nil, nil, err
	}
	secured, err := newSecuredService()
	if err != nil {
		return nil, nil, err
	}
	app := &api{secured: secured, manager: w.manager, boot: line.boot}
	return &sectest.Container{
		Filter: proxy, Handler: app.handle, IncludeMessage: !c.noMessage, ForwardHeaders: c.forwardHeaders,
		Tomcat11: line.major == "4", Boot4: line.major == "4", RelativeRedirects: line.boot == "4.2",
	}, chains, nil
}
