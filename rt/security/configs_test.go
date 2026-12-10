// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
	// db is the configuration's database, when it has one.
	db *sectest.Database
	// line is the Boot line being replayed.
	line bootLine
	// beanFilter is FormConfig.BeanFilter.
	beanFilter security.Filter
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
	// handler is the application behind the filters; nil is the
	// recorder's Api.
	handler func(w *world) func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse)
	// contextPath is server.servlet.context-path.
	contextPath string
	// database names the schema and data the configuration's
	// PostgreSQL holds (sectest.DatabaseSet); "" for none.
	database string
	// sameSite is server.servlet.session.cookie.same-site.
	sameSite string
	// events: the application listens to the authentication events.
	events bool
	// env are the application's properties that NewConfiguration reads.
	env mapEnv
	// servletFilters are the application's Filter beans (servlet
	// filters of their own besides any place in a chain).
	servletFilters func(w *world) []security.Filter
	// built says where the chains Spring built, in the order it built
	// them (the recorded .chains.txt), stand in the FilterChainProxy:
	// built[i] is the place of the i-th built chain. Nil when Spring
	// built them in the proxy's order.
	built []int
}

// springChains are the chains of the recorded application's
// FilterChainProxy, in its order (what the witness reports as
// security_chains), from the configuration's .chains.txt: a chain
// without filters for each web.ignoring() matcher, then the built
// chains. ok is false when the line has no recording of the
// configuration.
func springChains(name string, line bootLine) (chains [][]string, ok bool, err error) {
	path := filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".chains.txt")
	if _, err := os.Stat(path); err != nil {
		return nil, false, nil
	}
	built, err := sectest.ReadChains(path)
	if err != nil {
		return nil, false, err
	}
	c := configurations[name]
	ordered := make([][]string, len(built))
	for i, filters := range built {
		at := i
		if c.built != nil {
			if len(c.built) != len(built) {
				return nil, false, fmt.Errorf("%s %s: %d chains recorded, %d placed", line.boot, name, len(built), len(c.built))
			}
			at = c.built[i]
		}
		ordered[at] = filters
	}
	for range c.ignoring {
		chains = append(chains, []string{})
	}
	return append(chains, ordered...), true, nil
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
	"form": {
		sameSite: "Lax", events: true,
		env:            mapEnv{"spring.security.filter.dispatcher-types": "request,error,forward,include"},
		servletFilters: func(w *world) []security.Filter { return []security.Filter{w.beanFilter} },
		chains: func(w *world) []sfc {
			w.beanFilter = &beanFilter{}
			a := w.config.HttpSecurity()
			a.SecurityMatcher([]string{"/a/**"}).
				Csrf(func(c *security.CsrfConfigurer) {
					c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse()).
						CsrfTokenRequestHandler(security.NewCsrfTokenRequestAttributeHandler())
				}).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/a/csrf", "/a/open/**"}).PermitAll().
						RequestMatchers([]string{"/a/admin/**"}).HasAnyRole([]string{"ADMIN", "STAFF"}).
						RequestMatchers([]string{"/a/user/**"}).HasRole("USER").
						AnyRequest().Authenticated()
				}).
				FormLogin(func(f *security.FormLoginConfigurer) { f.LoginPage("/a/login").PermitAll() }).
				Logout(func(l *security.LogoutConfigurer) {
					l.LogoutUrl("/a/logout").DeleteCookies([]string{"JSESSIONID", "XSRF-TOKEN"}).PermitAll()
				}).
				AddFilterBefore(w.beanFilter, authorizationFilterClass)
			b := w.config.HttpSecurity()
			b.SecurityMatcher([]string{"/b/**"}).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/b/csrf", "/b/signin"}).PermitAll().AnyRequest().Authenticated()
				}).
				FormLogin(func(f *security.FormLoginConfigurer) {
					f.LoginPage("/b/signin").LoginProcessingUrl("/b/do-login").UsernameParameter("u").PasswordParameter("p").
						DefaultSuccessUrlAlways("/b/home", true).FailureUrl("/b/signin?bad")
				})
			c := w.config.HttpSecurity()
			c.SecurityMatcher([]string{"/c/**"}).
				Csrf(csrfOff).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/c/login"}).PermitAll().
						RequestMatchers([]string{"/c/admin/**"}).HasRole("ADMIN").
						AnyRequest().HasAnyRole([]string{"ADMIN", "USER"})
				}).
				FormLogin(func(f *security.FormLoginConfigurer) {
					f.LoginPage("/c/login").
						SuccessHandler(security.AuthenticationSuccessHandlerFunc(func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, a security.Authentication) {
							response.SendRedirect("/c/landing")
						})).
						FailureHandler(security.AuthenticationFailureHandlerFunc(func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, ex *security.AuthenticationException) {
							response.SetStatus(401)
							response.SetContentType("text/plain")
							response.GetWriter().Write("failed " + java.GetClass(ex.Self()).GetSimpleName())
						}))
				}).
				ExceptionHandling(func(e *security.ExceptionHandlingConfigurer) {
					e.AuthenticationEntryPoint(security.AuthenticationEntryPointFunc(func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, ex *security.AuthenticationException) {
						switch {
						case request.GetHeader("HX-Request") == "true":
							response.SetHeader("HX-Redirect", "/c/login")
							response.SetStatus(401)
						case strings.HasPrefix(request.GetRequestURI(), "/c/api/"):
							response.SendError(401, "Unauthorized")
						default:
							response.SendRedirect("/c/login")
						}
					}))
				}).
				Logout(func(l *security.LogoutConfigurer) { l.LogoutUrl("/c/logout").PermitAll() })
			rest := w.config.HttpSecurity()
			rest.Csrf(csrfOff).AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().PermitAll() })
			return []sfc{a.Build(), b.Build(), c.Build(), rest.Build()}
		},
	},
	"text": {
		beans: func(args *security.ConfigurationArgs, w *world) {
			b := security.UserWithUsername
			u := security.NewInMemoryUserDetailsManager([]security.UserDetails{
				b("admin").Password("{noop}adminpw").Roles([]string{"ADMIN", "USER"}).Build(),
				b("jürgen").Password("{noop}päss").Roles([]string{"USER"}).Build(),
				b("straße").Password("{noop}x").Roles([]string{"USER"}).Build(),
				b("r\uFFFD").Password("{noop}x").Roles([]string{"USER"}).Build(),
				b("r\uFFFD\uFFFD").Password("{noop}x").Roles([]string{"USER"}).Build(),
				b("r\uFFFD\uFFFD\uFFFD").Password("{noop}x").Roles([]string{"USER"}).Build(),
				b("p\uFFFD").Password("{noop}\uFFFD").Roles([]string{"USER"}).Build(),
				b("editeur").Password("{noop}x").Authorities([]string{"ROLE_ÉDITEUR"}).Build(),
				b("editeur2").Password("{noop}x").Authorities([]string{"ROLE_éditeur"}).Build(),
				b("emoji").Password("{noop}\U0001F600").Roles([]string{"USER"}).Build(),
			})
			args.UserDetailsService, args.UserDetailsPasswordService = u, u
			w.users = u
		},
		chains: func(w *world) []sfc {
			f := w.config.HttpSecurity()
			f.SecurityMatcher([]string{"/f/**"}).
				Csrf(func(c *security.CsrfConfigurer) {
					c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse())
				}).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/f/csrf", "/f/open/**"}).PermitAll().AnyRequest().Authenticated()
				}).
				HttpBasic(basicDefaults)
			e := w.config.HttpSecurity()
			e.Csrf(csrfOff).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/error"}).PermitAll().
						RequestMatchers([]string{"/e/q?"}).PermitAll().
						RequestMatchers([]string{"/e/p/q?"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/p/**"}).PermitAll().
						RequestMatchers([]string{"/e/two/q??"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/two/**"}).PermitAll().
						RequestMatchers([]string{"/e/re/q?x*"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/re/**"}).PermitAll().
						RequestMatchers([]string{"/e/cap/{id:.}"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/cap/**"}).PermitAll().
						RequestMatchers([]string{"/e/ci/{id:(?i)k}"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/ci/**"}).PermitAll().
						RequestMatchers([]string{`/e/cls/{id:\w+}`}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/cls/**"}).PermitAll().
						RequestMatchers([]string{"/e/dot/{id:a.b}"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/dot/**"}).PermitAll().
						RequestMatchers([]string{"/e/look/{id:(?!adm).+}"}).PermitAll().
						RequestMatchers([]string{"/e/look/**"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/lit/café"}).HasRole("ADMIN").
						RequestMatchers([]string{"/e/lit/**"}).PermitAll().
						RequestMatchers([]string{"/e/role/**"}).HasRole("ÉDITEUR").
						RequestMatchers([]string{"/e/open/**"}).PermitAll().
						AnyRequest().Authenticated()
				}).
				HttpBasic(basicDefaults)
			return []sfc{f.Build(), e.Build()}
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

// Keys lists the properties, as rt/config's Environment does.
func (m mapEnv) Keys() []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// buildConfiguration wires one configuration into a container, as the
// generated main.go wires an application: beans, then the chains in
// bean order into the FilterChainProxy, which the container runs
// before dispatch.
// bootLine is one recorded Spring Boot line and the Spring Security
// version it ships.
type bootLine struct {
	boot, major, security string
	// framework is the Spring Framework (spring-webmvc) the line was
	// recorded with: whether its path matchers bound their regex work
	// (S28). TestBootLinesMatchFixtures holds it to RECORDED.txt.
	framework string
}

var bootLines = []bootLine{
	{boot: "3.5", major: "3", security: "6.5.11", framework: "6.2.19"},
	{boot: "4.0", major: "4", security: "7.0.2", framework: "7.0.3"},
	{boot: "4.1", major: "4", security: "7.1.2", framework: "7.0.10"},
	{boot: "4.2", major: "4", security: "7.2.0", framework: "7.1.0"},
}

// useLine selects a recorded line's Spring Security and Spring
// Framework versions.
func useLine(line bootLine) error {
	if err := security.UseVersion(line.security); err != nil {
		return err
	}
	return security.UseFrameworkVersion(line.framework)
}

func buildConfiguration(name string, line bootLine, db *sectest.Database) (container *sectest.Container, err error) {
	container, _, err = buildChains(name, line, db)
	return container, err
}

func buildChains(name string, line bootLine, db *sectest.Database) (container *sectest.Container, chains []sfc, err error) {
	if err := useLine(line); err != nil {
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
	w := &world{db: db, line: line}
	args := &security.ConfigurationArgs{}
	if c.beans != nil {
		c.beans(args, w)
	} else {
		u := users()
		args.UserDetailsService, args.UserDetailsPasswordService = u, u
		w.users = u
	}
	var events *eventLog
	if c.events {
		events = &eventLog{}
		args.EventPublisher = events
	}
	// The test container runs the proxy for the registration's
	// dispatcher types only.
	args.FilterRegistrationApplied = true
	if c.env != nil {
		args.Env = c.env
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
	// The proxy holds every chain to what the recorded application
	// built, as generated wiring does with the witness's chains.
	spring, recorded, err := springChains(name, line)
	if err != nil {
		return nil, nil, err
	}
	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains, Ignoring: ignoring, SpringChains: spring, Unwitnessed: !recorded})
	if err != nil {
		return nil, nil, err
	}
	secured, err := newSecuredService()
	if err != nil {
		return nil, nil, err
	}
	app := &api{secured: secured, manager: w.manager, boot: line.boot, events: events}
	var servletFilters []security.Filter
	if c.servletFilters != nil {
		servletFilters = c.servletFilters(w)
	}
	handler := app.handle
	if c.handler != nil {
		handler = c.handler(w)
	}
	return &sectest.Container{
		Filter: proxy, Handler: handler, IncludeMessage: !c.noMessage, ForwardHeaders: c.forwardHeaders,
		Tomcat11: line.major == "4", Boot4: line.major == "4", RelativeRedirects: line.boot == "4.2",
		ContextPath: c.contextPath, SessionCookieSameSite: c.sameSite, Registration: w.config.FilterRegistration(),
		ServletFilters: servletFilters,
	}, chains, nil
}

// beanFilter is FormConfig.BeanFilter: a plain Filter bean.
type beanFilter struct{ java.Object }

var beanFilterClass = java.NewClass("recorder.config.FormConfig$BeanFilter", "BeanFilter", java.KindClass)

func (f *beanFilter) Class_() *java.Class { return beanFilterClass }
func (f *beanFilter) DoFilter(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, chain security.FilterChain) {
	response.AddHeader("X-Bean-Filter", request.GetDispatcherType())
	chain.DoFilter(th, request, response)
}
