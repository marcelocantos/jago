// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// The configurations of the independent review (docs/reviews/rt-security),
// recorded by this pack's recorder (testdata/recorder/src/adv, the
// adv.AdvApp application) on every Boot line, built here in the shape
// the translator emits. The Go is adapted from the reviewer's verifier.

// advUsers is adv.AdvUsers.
func advUsers() *security.InMemoryUserDetailsManager {
	b := security.UserWithUsername
	return security.NewInMemoryUserDetailsManager([]security.UserDetails{
		b("user").Password("{noop}password").Roles([]string{"USER"}).Build(),
		b("admin").Password("{noop}adminpw").Roles([]string{"ADMIN", "USER"}).Build(),
		b("bareadmin").Password("{noop}barepw").Authorities([]string{"ADMIN"}).Build(),
		b("empty").Password("{noop}").Roles([]string{"USER"}).Build(),
		b("colon").Password("{noop}pa:ss").Roles([]string{"USER"}).Build(),
		b("colon2").Password("{noop}a:b:c").Roles([]string{"USER"}).Build(),
		b("jürgen").Password("{noop}päss").Roles([]string{"USER"}).Build(),
		b("reader").Password("{noop}readpw").Authorities([]string{"perm:read"}).Build(),
		b("disabled").Password("{noop}dispw").Roles([]string{"USER"}).Disabled(true).Build(),
	})
}

// describeAdv is AdvApi.describe.
func describeAdv(a security.Authentication) string {
	if a == nil {
		return "auth=none"
	}
	var names []string
	for it := a.GetAuthorities().Iterator(); it.HasNext(); {
		names = append(names, it.Next().(security.GrantedAuthority).GetAuthority())
	}
	sortStrings(names)
	return "name=" + a.GetName() + " type=" + simpleName(a) + " authenticated=" + java.BooleanToString(a.IsAuthenticated()) +
		" principal=" + simpleName(a.GetPrincipal()) + " authorities=[" + strings.Join(names, ", ") + "]"
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// advRoles is the adv.AdvRoles bean.
var advRoles = map[string]string{"ADMIN": "ROLE_ADMIN", "BARE": "ADMIN", "USER": "USER"}

func mustRule(args *security.MethodRuleArgs) *security.MethodRule {
	r, err := security.NewMethodRule(args)
	if err != nil {
		panic(err)
	}
	return r
}

// advMethodService is adv.AdvMethodService behind its proxy.
type advMethodService struct {
	rules map[string]*security.MethodRule
}

func newAdvMethodService() *advMethodService {
	r := func(name string, args security.MethodRuleArgs) (string, *security.MethodRule) {
		args.Method = "AdvMethodService." + name
		return name, mustRule(&args)
	}
	s := &advMethodService{rules: map[string]*security.MethodRule{}}
	for _, kv := range []struct {
		name string
		args security.MethodRuleArgs
	}{
		{"preHasRoleAdmin", security.MethodRuleArgs{PreAuthorize: "hasRole('ADMIN')"}},
		{"preHasRolePrefixed", security.MethodRuleArgs{PreAuthorize: "hasRole('ROLE_ADMIN')"}},
		{"preHasAuthBare", security.MethodRuleArgs{PreAuthorize: "hasAuthority('ADMIN')"}},
		{"preHasAuthPrefixed", security.MethodRuleArgs{PreAuthorize: "hasAuthority('ROLE_ADMIN')"}},
		{"preUserNotAdmin", security.MethodRuleArgs{PreAuthorize: "hasRole('USER') and not hasRole('ADMIN')"}},
		{"preAdminOrReadNotAnon", security.MethodRuleArgs{PreAuthorize: "(hasRole('ADMIN') or hasAuthority('perm:read')) and not isAnonymous()"}},
		{"preArgOwner", security.MethodRuleArgs{PreAuthorize: "#owner == authentication.name"}},
		{"preNestedProp", security.MethodRuleArgs{PreAuthorize: "#item.meta.owner == authentication.name and #item.level >= 5"}},
		{"preBeanRolePrefixed", security.MethodRuleArgs{PreAuthorize: "hasRole(@advRoles.ADMIN)"}},
		{"preBeanRoleBare", security.MethodRuleArgs{PreAuthorize: "hasRole(@advRoles.BARE)"}},
		{"preBeanRoleUser", security.MethodRuleArgs{PreAuthorize: "hasRole(@advRoles.USER)"}},
		{"postOwner", security.MethodRuleArgs{PostAuthorize: "returnObject.owner == authentication.name"}},
		{"jsrRolesAllowedBare", security.MethodRuleArgs{RolesAllowed: []string{"ADMIN"}}},
		{"jsrRolesAllowedPrefixed", security.MethodRuleArgs{RolesAllowed: []string{"ROLE_ADMIN"}}},
		{"securedBare", security.MethodRuleArgs{Secured: []string{"ADMIN"}}},
		{"securedPrefixed", security.MethodRuleArgs{Secured: []string{"ROLE_ADMIN"}}},
		{"jsrPermit", security.MethodRuleArgs{PermitAll: true}},
		{"jsrDeny", security.MethodRuleArgs{DenyAll: true}},
	} {
		name, rule := r(kv.name, kv.args)
		s.rules[name] = rule
	}
	return s
}

func (s *advMethodService) call(th *java.Thread, name, owner string, level int32) string {
	switch name {
	case "preHasRoleAdmin", "preHasRolePrefixed", "preHasAuthBare", "preHasAuthPrefixed",
		"preUserNotAdmin", "preAdminOrReadNotAnon", "jsrRolesAllowedBare", "jsrRolesAllowedPrefixed",
		"securedBare", "securedPrefixed", "jsrPermit", "jsrDeny":
		s.rules[name].Before(th, nil)
		return "ok:" + name
	case "preArgOwner":
		s.rules[name].Before(th, func(path string) any { return java.SAny(owner) })
		return "ok:preArgOwner:" + owner
	case "preNestedProp":
		s.rules[name].Before(th, func(path string) any {
			if path == "item.level" {
				v := level
				return &v
			}
			return java.SAny(owner)
		})
		return "ok:preNestedProp:" + owner + ":" + strconv.Itoa(int(level))
	case "preBeanRolePrefixed", "preBeanRoleBare", "preBeanRoleUser":
		s.rules[name].Before(th, func(path string) any { return java.SAny(advRoles[strings.TrimPrefix(path, "@advRoles.")]) })
		return "ok:" + name
	case "postOwner":
		s.rules[name].After(th, func(path string) any { return java.SAny(owner) })
		return owner
	}
	return "unknown:" + name
}

// advApi is adv.AdvApi (and, for adv-method-advice, adv.AdvAdvice).
type advApi struct {
	line    bootLine
	advice  bool
	service *advMethodService
}

func (a *advApi) handle(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse) {
	out := sectest.Output(req)
	if a.advice {
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			t := java.Caught(r)
			if t == nil {
				panic(r)
			}
			url := req.GetScheme() + "://" + req.GetServerName() + req.GetRequestURI()
			stamp := time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")
			title := java.GetClass(t.Self()).GetSimpleName()
			var body string
			if a.line.major == "3" {
				body = fmt.Sprintf(`{"type":%q,"title":%q,"status":500,"detail":"caught by advice","instance":%q,"timestamp":"%s"}`,
					url, title, req.GetRequestURI(), stamp)
			} else if a.line.boot == "4.2" {
				// Spring Framework 7.1 leaves ProblemDetail's instance unset.
				body = fmt.Sprintf(`{"detail":"caught by advice","status":500,"title":%q,"type":%q,"timestamp":"%s"}`, title, url, stamp)
			} else {
				body = fmt.Sprintf(`{"detail":"caught by advice","instance":%q,"status":500,"title":%q,"type":%q,"timestamp":"%s"}`,
					req.GetRequestURI(), title, url, stamp)
			}
			res.SetStatus(500)
			out.WriteBody("application/problem+json", body)
		}()
	}
	path := req.GetServletPath()
	method := req.GetMethod()
	text := func(s string) { out.WriteBody("text/plain;charset=UTF-8", s) }
	auth := security.GetContext(th).GetAuthentication()
	get := method == "GET" || method == "HEAD"
	switch {
	case get && (path == "/csrf" || oneSegment(path, "/csrf")):
		tok := req.GetAttribute("org.springframework.security.web.csrf.CsrfToken").(security.CsrfToken)
		body, _ := json.Marshal(struct {
			HeaderName    string `json:"headerName"`
			ParameterName string `json:"parameterName"`
			Token         string `json:"token"`
		}{tok.GetHeaderName(), tok.GetParameterName(), tok.GetToken()})
		out.WriteBody("application/json", string(body))
	case get && (path == "/mk" || oneSegment(path, "/mk")):
		req.GetSession(true)
		text("session " + describeAdv(auth))
	case get && path == "/hdr/cached":
		res.SetHeader("Cache-Control", "max-age=60")
		res.SetHeader("X-Frame-Options", "CUSTOM")
		text("cached")
	case get && path == "/hdr/notmod":
		res.SetStatus(304)
	case get && strings.HasPrefix(path, "/method/") && !strings.Contains(path[8:], "/"):
		owner := ""
		if v := req.GetParameter("owner"); v != java.NullString {
			owner = v
		}
		var level int32
		if v := req.GetParameter("level"); v != java.NullString && v != "" {
			n, _ := strconv.Atoi(v)
			level = int32(n)
		}
		text(a.service.call(th, path[8:], owner, level))
	case method == "OPTIONS":
		if a.line.boot == "4.2" {
			res.SetHeader("Allow", "GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS,QUERY")
			res.SetHeader("Accept-Patch", "")
			res.SetHeader("Accept-Query", "")
		} else {
			res.SetHeader("Allow", "GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS")
			res.SetHeader("Accept-Patch", "")
		}
	default:
		// Spring MVC's protection against reflected file download.
		last := path[strings.LastIndexByte(path, '/')+1:]
		if i := strings.LastIndexByte(last, '.'); i >= 0 && strings.TrimSpace(last[i+1:]) != "" && !safeExtensions[strings.ToLower(last[i+1:])] {
			res.SetHeader("Content-Disposition", "inline;filename=f.txt")
		}
		text(method + " " + req.GetRequestURI() + " " + describeAdv(auth))
	}
}

func advHandler(advice bool) func(w *world) func(*java.Thread, security.HttpServletRequest, security.HttpServletResponse) {
	return func(w *world) func(*java.Thread, security.HttpServletRequest, security.HttpServletResponse) {
		return (&advApi{line: w.line, advice: advice, service: newAdvMethodService()}).handle
	}
}

func advBeans(args *security.ConfigurationArgs, w *world) {
	u := advUsers()
	args.UserDetailsService, args.UserDetailsPasswordService = u, u
	w.users = u
}

var basicDef = security.WithDefaults[*security.HttpBasicConfigurer]()

func policy(p *security.SessionCreationPolicy) func(*security.SessionManagementConfigurer) {
	return func(s *security.SessionManagementConfigurer) { s.SessionCreationPolicy(p) }
}

func init() {
	adv := map[string]configuration{
		"adv-rules": {chains: func(w *world) []sfc {
			h := w.config.HttpSecurity()
			h.Csrf(csrfOff).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/error"}).PermitAll().
						RequestMatchers([]string{"/overlap/open/**"}).PermitAll().
						RequestMatchers([]string{"/overlap/open/secret"}).HasRole("ADMIN").
						RequestMatchers([]string{"/overlap/tight/secret"}).HasRole("ADMIN").
						RequestMatchers([]string{"/overlap/tight/**"}).PermitAll().
						RequestMatchersMethod("POST", []string{"/mpath/**"}).HasRole("ADMIN").
						RequestMatchersMethod("GET", []string{"/mpath/**"}).PermitAll().
						RequestMatchersMethod("PUT", nil).HasRole("ADMIN").
						RequestMatchersMethod("PATCH", nil).DenyAll().
						RequestMatchers([]string{"/slash/exact"}).HasRole("ADMIN").
						RequestMatchers([]string{"/slash/dir/"}).HasRole("ADMIN").
						RequestMatchers([]string{"/slash/star/*"}).PermitAll().
						RequestMatchers([]string{"/slash/prefix*"}).PermitAll().
						RequestMatchers([]string{"/slash/q?"}).PermitAll().
						RequestMatchers([]string{"/slash/protect/q?"}).HasRole("ADMIN").
						RequestMatchers([]string{"/slash/protect/**"}).PermitAll().
						RequestMatchers([]string{"/slash/var/{id}"}).PermitAll().
						RequestMatchers([]string{`/slash/num/{id:\d+}`}).PermitAll().
						RequestMatchers([]string{"/slash/MixedCase"}).HasRole("ADMIN").
						RequestMatchers([]string{"/slash/rest/{*tail}"}).PermitAll().
						AnyRequest().DenyAll()
				}).
				HttpBasic(basicDef)
			return []sfc{h.Build()}
		}},
		"adv-context": {contextPath: "/appctx", chains: func(w *world) []sfc {
			h := w.config.HttpSecurity()
			h.Csrf(csrfOff).
				AuthorizeHttpRequests(func(auth *az) {
					auth.RequestMatchers([]string{"/error", "/public/**"}).PermitAll().
						RequestMatchers([]string{"/admin/exact"}).HasRole("ADMIN").
						RequestMatchers([]string{"/admin/dir/"}).HasRole("ADMIN").
						AnyRequest().Authenticated()
				}).
				Logout(func(l *security.LogoutConfigurer) {
					l.LogoutUrl("/signout").LogoutSuccessUrl("/public/bye").PermitAll()
				}).
				HttpBasic(basicDef)
			return []sfc{h.Build()}
		}},
		"adv-chains": {chains: func(w *world) []sfc {
			c1 := w.config.HttpSecurity()
			c1.SecurityMatcher([]string{"/loose/**"}).Csrf(csrfOff).
				AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).HttpBasic(basicDef)
			c2 := w.config.HttpSecurity()
			c2.SecurityMatcher([]string{"/loose/secret/**"}).Csrf(csrfOff).
				AuthorizeHttpRequests(func(a *az) { a.AnyRequest().DenyAll() }).HttpBasic(basicDef)
			c3 := w.config.HttpSecurity()
			c3.SecurityMatcher([]string{"/strict/secret/**"}).Csrf(csrfOff).
				AuthorizeHttpRequests(func(a *az) { a.AnyRequest().HasRole("ADMIN") }).HttpBasic(basicDef)
			c4 := w.config.HttpSecurity()
			c4.SecurityMatcher([]string{"/strict/**"}).Csrf(csrfOff).
				AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).HttpBasic(basicDef)
			c5 := w.config.HttpSecurity()
			c5.SecurityMatchers(func(m *security.RequestMatcherConfigurer) {
				m.RequestMatchersMethod("POST", []string{"/only-post/**"})
			}).Csrf(csrfOff).
				AuthorizeHttpRequests(func(a *az) { a.AnyRequest().HasRole("ADMIN") }).HttpBasic(basicDef)
			return []sfc{c1.Build(), c2.Build(), c3.Build(), c4.Build(), c5.Build()}
		}},
		"adv-basic": {chains: func(w *world) []sfc {
			c1 := w.config.HttpSecurity()
			c1.SecurityMatcher([]string{"/stateless/**"}).Csrf(csrfOff).
				SessionManagement(policy(security.SessionStateless)).
				AuthorizeHttpRequests(func(a *az) { a.AnyRequest().Authenticated() }).
				HttpBasic(func(b *security.HttpBasicConfigurer) { b.RealmName("StatelessRealm") })
			c2 := w.config.HttpSecurity()
			c2.Csrf(csrfOff).
				AuthorizeHttpRequests(func(a *az) { a.RequestMatchers([]string{"/error"}).PermitAll().AnyRequest().Authenticated() }).
				HttpBasic(basicDef)
			return []sfc{c1.Build(), c2.Build()}
		}},
		"adv-sessions": {chains: func(w *world) []sfc {
			mk := func(prefix string, p *security.SessionCreationPolicy) sfc {
				h := w.config.HttpSecurity()
				h.SecurityMatcher([]string{prefix + "/**"}).Csrf(csrfOff).
					SessionManagement(policy(p)).
					AuthorizeHttpRequests(func(a *az) {
						a.RequestMatchers([]string{prefix + "/open/**", prefix + "/mk"}).PermitAll().AnyRequest().Authenticated()
					}).
					HttpBasic(basicDef)
				return h.Build()
			}
			return []sfc{
				mk("/pol-always", security.SessionAlways), mk("/pol-ifreq", security.SessionIfRequired),
				mk("/pol-never", security.SessionNever), mk("/pol-stateless", security.SessionStateless),
			}
		}},
		"adv-csrf-session": {chains: func(w *world) []sfc {
			c1 := w.config.HttpSecurity()
			c1.SecurityMatcher([]string{"/sess/**"}).
				SessionManagement(policy(security.SessionIfRequired)).
				AuthorizeHttpRequests(func(a *az) {
					a.RequestMatchers([]string{"/sess/csrf", "/sess/open/**"}).PermitAll().AnyRequest().Authenticated()
				}).HttpBasic(basicDef)
			c2 := w.config.HttpSecurity()
			c2.AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/error", "/csrf", "/open/**"}).PermitAll().AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
			return []sfc{c1.Build(), c2.Build()}
		}},
		"adv-csrf-cookie": {chains: func(w *world) []sfc {
			c1 := w.config.HttpSecurity()
			c1.SecurityMatcher([]string{"/xor/**"}).
				Csrf(func(c *security.CsrfConfigurer) {
					c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse()).
						IgnoringRequestMatchers([]string{"/xor/hook/**"})
				}).
				AuthorizeHttpRequests(func(a *az) {
					a.RequestMatchers([]string{"/xor/csrf", "/xor/open/**", "/xor/hook/**"}).PermitAll().AnyRequest().Authenticated()
				}).HttpBasic(basicDef)
			c2 := w.config.HttpSecurity()
			c2.SecurityMatcher([]string{"/plain/**"}).
				Csrf(func(c *security.CsrfConfigurer) {
					c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse()).
						CsrfTokenRequestHandler(security.NewCsrfTokenRequestAttributeHandler())
				}).
				AuthorizeHttpRequests(func(a *az) {
					a.RequestMatchers([]string{"/plain/csrf", "/plain/open/**"}).PermitAll().AnyRequest().Authenticated()
				}).HttpBasic(basicDef)
			return []sfc{c1.Build(), c2.Build()}
		}},
		"adv-cors": {
			beans: func(args *security.ConfigurationArgs, w *world) {
				advBeans(args, w)
				src := security.NewUrlBasedCorsConfigurationSource()
				t := true
				strict := security.NewCorsConfiguration()
				strict.SetAllowedOrigins([]string{"https://good.example"})
				strict.SetAllowedMethods([]string{"GET", "POST"})
				strict.SetAllowedHeaders([]string{"X-Allowed", "Authorization"})
				strict.SetExposedHeaders([]string{"X-Exposed"})
				strict.SetAllowCredentials(&t)
				m300 := int64(300)
				strict.SetMaxAge(&m300)
				src.RegisterCorsConfiguration("/cors/strict/**", strict)
				src.RegisterCorsConfiguration("/cors/open/**", strict)
				pat := security.NewCorsConfiguration()
				pat.SetAllowedOriginPatterns([]string{"https://*.app.example:[8443,9443]"})
				pat.SetAllowedMethods([]string{"GET", "PUT"})
				pat.SetAllowedHeaders([]string{"X-One"})
				pat.SetAllowCredentials(&t)
				src.RegisterCorsConfiguration("/cors/pattern/**", pat)
				nullCfg := security.NewCorsConfiguration()
				nullCfg.SetAllowedOrigins([]string{"null"})
				nullCfg.SetAllowedMethods([]string{"GET"})
				src.RegisterCorsConfiguration("/cors/null/**", nullCfg)
				args.CorsConfigurationSource = src
				// AdvConfigs declares it UrlBasedCorsConfigurationSource.
				args.UrlBasedCorsConfigurationSource, args.UrlBasedCorsConfigurationSourceDeclared = true, true
			},
			chains: func(w *world) []sfc {
				h := w.config.HttpSecurity()
				h.Csrf(csrfOff).
					Cors(security.WithDefaults[*security.CorsConfigurer]()).
					AuthorizeHttpRequests(func(a *az) {
						a.RequestMatchers([]string{"/error", "/cors/open/**", "/cors/pattern/**", "/cors/null/**", "/cors/none-open/**"}).PermitAll().
							AnyRequest().Authenticated()
					}).HttpBasic(basicDef)
				return []sfc{h.Build()}
			},
		},
		"adv-method":        {handler: advHandler(false), chains: advMethodChain},
		"adv-method-advice": {handler: advHandler(true), chains: advMethodChain},
		"adv-logout": {chains: func(w *world) []sfc {
			c1 := w.config.HttpSecurity()
			c1.SecurityMatcher([]string{"/keep/**"}).
				SessionManagement(policy(security.SessionIfRequired)).
				Logout(func(l *security.LogoutConfigurer) {
					l.LogoutUrl("/keep/out").LogoutSuccessUrl("/keep/done").InvalidateHttpSession(false).ClearAuthentication(false).PermitAll()
				}).
				AuthorizeHttpRequests(func(a *az) {
					a.RequestMatchers([]string{"/keep/csrf"}).PermitAll().AnyRequest().Authenticated()
				}).HttpBasic(basicDef)
			c2 := w.config.HttpSecurity()
			c2.Csrf(csrfOff).
				SessionManagement(policy(security.SessionIfRequired)).
				Logout(func(l *security.LogoutConfigurer) {
					l.LogoutUrl("/signout").LogoutSuccessUrl("/after-logout").PermitAll()
				}).
				AuthorizeHttpRequests(func(a *az) {
					a.RequestMatchers([]string{"/error"}).PermitAll().AnyRequest().Authenticated()
				}).HttpBasic(basicDef)
			return []sfc{c1.Build(), c2.Build()}
		}},
		"adv-headers": {forwardHeaders: true, chains: func(w *world) []sfc {
			h := w.config.HttpSecurity()
			h.AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/error", "/hdr/**"}).PermitAll().AnyRequest().Authenticated()
			}).
				HttpBasic(basicDef).
				Csrf(csrfOff).
				Headers(func(hc *security.HeadersConfigurer) {
					hc.DefaultsDisabled().
						ContentTypeOptions(security.WithDefaults[*security.ContentTypeOptionsConfig]()).
						CacheControl(security.WithDefaults[*security.CacheControlConfig]()).
						FrameOptions(func(f *security.FrameOptionsConfig) { f.Deny() }).
						HttpStrictTransportSecurity(func(s *security.HstsConfig) { s.MaxAgeInSeconds(3600).IncludeSubDomains(false).Preload(true) }).
						ContentSecurityPolicy(func(c *security.ContentSecurityPolicyConfig) { c.PolicyDirectives("default-src 'none'").ReportOnly() }).
						ReferrerPolicy(func(r *security.ReferrerPolicyConfig) { r.Policy("STRICT_ORIGIN_WHEN_CROSS_ORIGIN") }).
						PermissionsPolicyHeader(func(p *security.PermissionsPolicyConfig) { p.Policy("geolocation=()") }).
						CrossOriginOpenerPolicy(func(c *security.CrossOriginPolicyConfig) { c.Policy("SAME_ORIGIN") }).
						CrossOriginEmbedderPolicy(func(c *security.CrossOriginPolicyConfig) { c.Policy("REQUIRE_CORP") }).
						CrossOriginResourcePolicy(func(c *security.CrossOriginPolicyConfig) { c.Policy("SAME_SITE") })
				}).
				Headers(func(hc *security.HeadersConfigurer) {
					hc.FrameOptions(func(f *security.FrameOptionsConfig) { f.SameOrigin() })
				})
			return []sfc{h.Build()}
		}},
		"adv-jdbc": {
			database: "adv-jdbc",
			beans: func(args *security.ConfigurationArgs, w *world) {
				// @Bean PasswordEncoder passwordEncoder() { return createDelegatingPasswordEncoder(); }
				args.PasswordEncoder = security.CreateDelegatingPasswordEncoder()
			},
			chains: func(w *world) []sfc {
				url, user, password := "jdbc:postgresql://127.0.0.1:1/none", "none", "none"
				if w.db != nil {
					url, user, password = w.db.JDBCURL(), w.db.User, w.db.Password
				}
				ds, err := jdbc.NewDataSource(jdbctest.Env{
					"spring.datasource.url": url, "spring.datasource.username": user, "spring.datasource.password": password,
				})
				if err != nil {
					panic(err)
				}
				if w.db != nil {
					w.db.OnClose(func() { ds.Close() })
				}
				w.config.AuthenticationManagerBuilder().JdbcAuthentication().
					DataSource(ds).
					UsersByUsernameQuery("select uname, pwd, active from sec_users where uname = ?").
					AuthoritiesByUsernameQuery("select uname, auth from sec_auths where uname = ?")
				h := w.config.HttpSecurity()
				h.Csrf(csrfOff).
					AuthorizeHttpRequests(func(a *az) {
						a.RequestMatchers([]string{"/error"}).PermitAll().
							RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
							RequestMatchers([]string{"/perm/**"}).HasAuthority("perm:read").
							AnyRequest().Authenticated()
					}).HttpBasic(basicDef)
				return []sfc{h.Build()}
			},
		},
	}
	for name, c := range adv {
		if c.beans == nil {
			c.beans = advBeans
		} else if name != "adv-cors" && name != "adv-jdbc" {
			panic(name)
		}
		if c.handler == nil {
			c.handler = advHandler(false)
		}
		configurations[name] = c
	}
}

func advMethodChain(w *world) []sfc {
	h := w.config.HttpSecurity()
	h.Csrf(csrfOff).
		AuthorizeHttpRequests(func(a *az) {
			a.RequestMatchers([]string{"/error", "/method/**"}).PermitAll().
				RequestMatchers([]string{"/guarded/**"}).HasRole("ADMIN").
				AnyRequest().Authenticated()
		}).HttpBasic(basicDef)
	return []sfc{h.Build()}
}
