// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"strings"
	"sync/atomic"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// adv-reitti is the reviewer's configuration in the shape of the pilot's
// SecurityConfig (adv.config.AdvReittiConfig): form login with a custom
// page and success handler, CSRF in a cookie read by the plain handler
// and re-saved by the application's CsrfCookieFilter, application
// filters placed around the standard ones (one a plain Filter that
// redirects until setup is done), an HTMX-aware entry point, hasAnyRole
// rules, and logout with permitAll and deleteCookies. Recorded on the
// Boot 4 lines. Here it is written as the translator would emit it.

type reittiPassFilter struct {
	security.OncePerRequestFilter
	class *java.Class
}

func newReittiPassFilter(name string) *reittiPassFilter {
	f := &reittiPassFilter{class: java.NewClass("adv.config.AdvReittiConfig$"+name, name, java.KindClass)}
	f.SetSelf(f)
	f.Init0()
	return f
}

func (f *reittiPassFilter) Class_() *java.Class { return f.class }
func (f *reittiPassFilter) DoFilterInternal(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	chain.DoFilter(th, req, res)
}

// reittiTokenFilter is ReittiTokenFilter (X-API-Token or a Bearer token)
// and, with url set, ReittiUrlTokenFilter (?token=).
type reittiTokenFilter struct {
	security.OncePerRequestFilter
	url bool
}

var (
	reittiTokenFilterClass    = java.NewClass("adv.config.AdvReittiConfig$ReittiTokenFilter", "ReittiTokenFilter", java.KindClass)
	reittiUrlTokenFilterClass = java.NewClass("adv.config.AdvReittiConfig$ReittiUrlTokenFilter", "ReittiUrlTokenFilter", java.KindClass)
	reittiSetupFilterClass    = java.NewClass("adv.config.AdvReittiConfig$ReittiSetupFilter", "ReittiSetupFilter", java.KindClass)
	reittiCsrfCookieClass     = java.NewClass("adv.config.AdvReittiConfig$ReittiCsrfCookieFilter", "ReittiCsrfCookieFilter", java.KindClass)
	reittiMagicFilterClass    = java.NewClass("adv.config.AdvReittiConfig$ReittiMagicFilter", "ReittiMagicFilter", java.KindClass)
	reittiSessionValClass     = java.NewClass("adv.config.AdvReittiConfig$ReittiSessionValFilter", "ReittiSessionValFilter", java.KindClass)
	reittiThrottleClass       = java.NewClass("adv.config.AdvReittiConfig$ReittiLoginThrottleFilter", "ReittiLoginThrottleFilter", java.KindClass)
)

func newReittiTokenFilter(url bool) *reittiTokenFilter {
	f := &reittiTokenFilter{url: url}
	f.SetSelf(f)
	f.Init0()
	return f
}

func (f *reittiTokenFilter) Class_() *java.Class {
	if f.url {
		return reittiUrlTokenFilterClass
	}
	return reittiTokenFilterClass
}

func (f *reittiTokenFilter) DoFilterInternal(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	if f.url {
		if req.GetParameter("token") == "valid-url-token" {
			security.GetContext(th).SetAuthentication(security.NewAuthenticatedToken("urluser", nil, security.CommaSeparatedStringToAuthorityList("ROLE_USER")))
		}
	} else {
		tok := req.GetHeader("X-API-Token")
		if tok == java.NullString {
			if auth := req.GetHeader("Authorization"); auth != java.NullString && strings.HasPrefix(auth, "Bearer ") {
				tok = auth[7:]
			}
		}
		if tok == "valid-api-token" || tok == "valid-bearer-token" {
			security.GetContext(th).SetAuthentication(security.NewAuthenticatedToken("tokenuser", nil, security.CommaSeparatedStringToAuthorityList("ROLE_USER")))
		}
	}
	chain.DoFilter(th, req, res)
}

// reittiSetupFilter is ReittiSetupFilter: a plain Filter.
type reittiSetupFilter struct {
	java.Object
	needed *atomic.Bool
}

func (f *reittiSetupFilter) Class_() *java.Class { return reittiSetupFilterClass }
func (f *reittiSetupFilter) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	uri := req.GetRequestURI()
	if strings.Contains(uri, "/setup") || strings.Contains(uri, "/css") || strings.Contains(uri, "/actuator/health") {
		chain.DoFilter(th, req, res)
		return
	}
	if f.needed.Load() {
		res.SendRedirect("/setup")
		return
	}
	chain.DoFilter(th, req, res)
}

// reittiCsrfCookieFilter is ReittiCsrfCookieFilter: it saves the token
// to the cookie when the request's cookie does not carry it.
type reittiCsrfCookieFilter struct {
	security.OncePerRequestFilter
	repo security.CsrfTokenRepository
}

func (f *reittiCsrfCookieFilter) Class_() *java.Class { return reittiCsrfCookieClass }
func (f *reittiCsrfCookieFilter) DoFilterInternal(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	if token, ok := req.GetAttribute("org.springframework.security.web.csrf.CsrfToken").(security.CsrfToken); ok && token != nil {
		value := token.GetToken()
		if value != java.NullString && strings.TrimSpace(value) != "" && value != reittiCookie(req, "XSRF-TOKEN") {
			f.repo.SaveToken(token, req, res)
		}
	}
	chain.DoFilter(th, req, res)
}

// reittiCookie is the Arrays.stream(request.getCookies()) lookup.
func reittiCookie(req security.HttpServletRequest, name string) string {
	raw := req.GetHeader("Cookie")
	if raw == java.NullString {
		return java.NullString
	}
	for _, part := range strings.Split(raw, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && k == name {
			return v
		}
	}
	return java.NullString
}

func init() {
	configurations["adv-reitti"] = configuration{
		sameSite: "Lax",
		env:      mapEnv{"spring.security.filter.dispatcher-types": "request,error,forward,include"},
		beans: func(args *security.ConfigurationArgs, w *world) {
			encoder := security.NewBCryptPasswordEncoder(nil)
			b := security.UserWithUsername
			users := security.NewInMemoryUserDetailsManager([]security.UserDetails{
				b("admin").Password(encoder.Encode("adminpw")).Roles([]string{"ADMIN"}).Build(),
				b("user").Password(encoder.Encode("userpw")).Roles([]string{"USER"}).Build(),
				b("live").Password(encoder.Encode("livepw")).Roles([]string{"ONLY_LIVE"}).Build(),
				b("memview").Password(encoder.Encode("mempw")).Roles([]string{"MEMORY_VIEW_ONLY"}).Build(),
			})
			args.UserDetailsService, args.UserDetailsPasswordService, args.PasswordEncoder = users, users, encoder
			w.users = users
		},
		handler: func(w *world) func(*java.Thread, security.HttpServletRequest, security.HttpServletResponse) {
			return reittiState.handle
		},
		chains: func(w *world) []sfc {
			needed := &atomic.Bool{}
			needed.Store(true)
			reittiState = &reittiApp{line: w.line, needed: needed}
			repo := security.CookieCsrfTokenRepositoryWithHttpOnlyFalse()
			tokenAuthenticated := security.RequestMatcherFunc(func(r security.HttpServletRequest) bool {
				if v := r.GetHeader("X-API-Token"); v != java.NullString && !java.StringIsBlank(v) {
					return true
				}
				if v := r.GetHeader("Authorization"); v != java.NullString && !java.StringIsBlank(v) {
					return true
				}
				t := r.GetParameter("token")
				if t == java.NullString || java.StringIsBlank(t) {
					return false
				}
				return strings.HasPrefix(r.GetRequestURI()[len(r.GetContextPath()):], "/api/")
			})
			sessionVal, magic := newReittiPassFilter("ReittiSessionValFilter"), newReittiPassFilter("ReittiMagicFilter")
			http := w.config.HttpSecurity()
			http.AuthorizeHttpRequests(func(auth *az) {
				auth.RequestMatchers([]string{"/login", "/access", "/error"}).PermitAll().
					RequestMatchers([]string{"/css/**", "/setup/**", "/actuator/health"}).PermitAll().
					RequestMatchers([]string{"/api/v1/reitti-integration/notify/**"}).PermitAll().
					RequestMatchers([]string{"/"}).HasAnyRole([]string{"ADMIN", "USER", "FULL_ACCESS", "ONLY_LIVE"}).
					RequestMatchersMethod("GET", []string{"/api/v1/visits/**"}).HasAnyRole([]string{"ADMIN", "USER", "FULL_ACCESS", "ONLY_LIVE"}).
					RequestMatchers([]string{"/settings/logging", "/settings/logging/**"}).HasRole("ADMIN").
					RequestMatchers([]string{"/settings/**"}).HasAnyRole([]string{"ADMIN", "USER"}).
					RequestMatchersMethod("POST", []string{"/memories", "/memories/*"}).HasAnyRole([]string{"ADMIN", "USER"}).
					RequestMatchersMethod("DELETE", []string{"/memories/*"}).HasAnyRole([]string{"ADMIN", "USER"}).
					RequestMatchers([]string{"/memories/{id}", "/memories/fragments/empty"}).HasAnyRole([]string{"ADMIN", "USER", "MEMORY_VIEW_ONLY"}).
					RequestMatchers([]string{"/api/v1/tiles/**"}).Authenticated().
					AnyRequest().HasAnyRole([]string{"ADMIN", "USER"})
			}).
				AddFilterBefore(sessionVal, authorizationFilterClass).
				AddFilterBefore(magic, reittiSessionValClass).
				AddFilterBefore(newReittiTokenFilter(false), reittiMagicFilterClass).
				AddFilterBefore(newReittiTokenFilter(true), reittiTokenFilterClass).
				AddFilterBefore(&reittiSetupFilter{needed: needed}, reittiSessionValClass).
				AddFilterBefore(newReittiPassFilter("ReittiLoginThrottleFilter"), usernamePasswordAuthenticationFilter).
				AddFilterAfter(newReittiCsrfCookieFilter(repo), csrfFilterClass).
				Csrf(func(c *security.CsrfConfigurer) {
					c.CsrfTokenRepository(repo).
						CsrfTokenRequestHandler(security.NewCsrfTokenRequestAttributeHandler()).
						IgnoringRequestMatchersOf([]security.RequestMatcher{tokenAuthenticated,
							security.PathPatternRequestMatcherWithDefaults().Matcher("/api/v1/reitti-integration/notify/**")})
				}).
				FormLogin(func(f *security.FormLoginConfigurer) {
					f.LoginPage("/login").SuccessHandler(security.AuthenticationSuccessHandlerFunc(
						func(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, a security.Authentication) {
							res.SendRedirect("/")
						}))
				}).
				ExceptionHandling(func(e *security.ExceptionHandlingConfigurer) {
					e.AuthenticationEntryPoint(security.AuthenticationEntryPointFunc(func(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, ex *security.AuthenticationException) {
						switch {
						case req.GetHeader("HX-Request") == "true":
							res.SetHeader("HX-Redirect", "/login")
							res.SetStatus(401)
						case strings.HasPrefix(req.GetRequestURI(), "/api/"):
							res.SendError(401, "Unauthorized")
						default:
							res.SendRedirect("/login")
						}
					}))
				}).
				Logout(func(l *security.LogoutConfigurer) {
					l.DeleteCookies([]string{"JSESSIONID", "remember-me", "XSRF-TOKEN"}).PermitAll()
				})
			return []sfc{http.Build()}
		},
	}
	_ = reittiThrottleClass
}

func newReittiCsrfCookieFilter(repo security.CsrfTokenRepository) *reittiCsrfCookieFilter {
	f := &reittiCsrfCookieFilter{repo: repo}
	f.SetSelf(f)
	f.Init0()
	return f
}

// reittiState is the application of the configuration last built (the
// replay builds one at a time).
var reittiState *reittiApp

// reittiApp is AdvApi with the SetupController.
type reittiApp struct {
	line   bootLine
	needed *atomic.Bool
}

func (a *reittiApp) handle(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse) {
	if req.GetMethod() == "POST" && req.GetServletPath() == "/setup/complete" {
		a.needed.Store(false)
		sectest.Output(req).WriteBody("text/plain;charset=UTF-8", "setup-completed")
		return
	}
	(&advApi{line: a.line, service: newAdvMethodService()}).handle(th, req, res)
}

var csrfFilterClass = java.JDKClass("org.springframework.security.web.csrf.CsrfFilter")
