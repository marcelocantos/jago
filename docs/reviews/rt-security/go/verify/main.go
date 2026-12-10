package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

type (
	az  = security.AuthorizeHttpRequestsConfigurer
	sfc = security.SecurityFilterChain
)

type bootSpec struct {
	boot     string
	major    string
	security string
}

var bootSpecs = []bootSpec{
	{boot: "3.5", major: "3", security: "6.5.11"},
	{boot: "4.0", major: "4", security: "7.0.2"},
}

type diffRecord struct {
	Boot     string
	Config   string
	Severity string // CRITICAL_ADMIT, OVER_DENY, STATUS_DIFF, HEADER_COOKIE_BODY, SQL_DIFF, CHAIN_DIFF
	ReqID    string
	Method   string
	Path     string
	Headers  string
	Spring   string
	Go       string
	Detail   string
}

var allDiffs []diffRecord

func addDiff(d diffRecord) {
	allDiffs = append(allDiffs, d)
}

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

func simpleName(x any) string {
	if x == nil {
		return "null"
	}
	return java.GetClass(x).GetSimpleName()
}

func describeAuth(a security.Authentication) string {
	if a == nil {
		return "auth=none"
	}
	var names []string
	for it := a.GetAuthorities().Iterator(); it.HasNext(); {
		names = append(names, it.Next().(security.GrantedAuthority).GetAuthority())
	}
	sort.Strings(names)
	return "name=" + a.GetName() + " type=" + simpleName(a) + " authenticated=" + java.BooleanToString(a.IsAuthenticated()) +
		" principal=" + simpleName(a.GetPrincipal()) + " authorities=[" + strings.Join(names, ", ") + "]"
}

type advRoles struct {
	ADMIN, BARE, USER string
}

var advRolesBean = &advRoles{ADMIN: "ROLE_ADMIN", BARE: "ADMIN", USER: "USER"}

type advItemMeta struct{ owner string }
type advItem struct {
	meta  *advItemMeta
	owner string
	level int32
}

type advMethodProxy struct {
	rules map[string]*security.MethodRule
}

func mustRule(args *security.MethodRuleArgs) *security.MethodRule {
	r, err := security.NewMethodRule(args)
	if err != nil {
		panic(err)
	}
	return r
}

func newAdvMethodProxy() *advMethodProxy {
	return &advMethodProxy{rules: map[string]*security.MethodRule{
		"preHasRoleAdmin":         mustRule(&security.MethodRuleArgs{Method: "preHasRoleAdmin", PreAuthorize: "hasRole('ADMIN')"}),
		"preHasRolePrefixed":      mustRule(&security.MethodRuleArgs{Method: "preHasRolePrefixed", PreAuthorize: "hasRole('ROLE_ADMIN')"}),
		"preHasAuthBare":          mustRule(&security.MethodRuleArgs{Method: "preHasAuthBare", PreAuthorize: "hasAuthority('ADMIN')"}),
		"preHasAuthPrefixed":      mustRule(&security.MethodRuleArgs{Method: "preHasAuthPrefixed", PreAuthorize: "hasAuthority('ROLE_ADMIN')"}),
		"preUserNotAdmin":         mustRule(&security.MethodRuleArgs{Method: "preUserNotAdmin", PreAuthorize: "hasRole('USER') and not hasRole('ADMIN')"}),
		"preAdminOrReadNotAnon":   mustRule(&security.MethodRuleArgs{Method: "preAdminOrReadNotAnon", PreAuthorize: "(hasRole('ADMIN') or hasAuthority('perm:read')) and not isAnonymous()"}),
		"preArgOwner":             mustRule(&security.MethodRuleArgs{Method: "preArgOwner", PreAuthorize: "#owner == authentication.name"}),
		"preNestedProp":           mustRule(&security.MethodRuleArgs{Method: "preNestedProp", PreAuthorize: "#item.meta.owner == authentication.name and #item.level >= 5"}),
		"preBeanRolePrefixed":     mustRule(&security.MethodRuleArgs{Method: "preBeanRolePrefixed", PreAuthorize: "hasRole(@advRoles.ADMIN)"}),
		"preBeanRoleBare":         mustRule(&security.MethodRuleArgs{Method: "preBeanRoleBare", PreAuthorize: "hasRole(@advRoles.BARE)"}),
		"preBeanRoleUser":         mustRule(&security.MethodRuleArgs{Method: "preBeanRoleUser", PreAuthorize: "hasRole(@advRoles.USER)"}),
		"postOwner":               mustRule(&security.MethodRuleArgs{Method: "postOwner", PostAuthorize: "returnObject.owner == authentication.name"}),
		"jsrRolesAllowedBare":     mustRule(&security.MethodRuleArgs{Method: "jsrRolesAllowedBare", RolesAllowed: []string{"ADMIN"}}),
		"jsrRolesAllowedPrefixed": mustRule(&security.MethodRuleArgs{Method: "jsrRolesAllowedPrefixed", RolesAllowed: []string{"ROLE_ADMIN"}}),
		"securedBare":             mustRule(&security.MethodRuleArgs{Method: "securedBare", Secured: []string{"ADMIN"}}),
		"securedPrefixed":         mustRule(&security.MethodRuleArgs{Method: "securedPrefixed", Secured: []string{"ROLE_ADMIN"}}),
		"jsrPermit":               mustRule(&security.MethodRuleArgs{Method: "jsrPermit", PermitAll: true}),
		"jsrDeny":                 mustRule(&security.MethodRuleArgs{Method: "jsrDeny", DenyAll: true}),
	}}
}

func (p *advMethodProxy) call(th *java.Thread, name, owner string, level int32) string {
	switch name {
	case "preHasRoleAdmin", "preHasRolePrefixed", "preHasAuthBare", "preHasAuthPrefixed",
		"preUserNotAdmin", "preAdminOrReadNotAnon", "jsrRolesAllowedBare", "jsrRolesAllowedPrefixed",
		"securedBare", "securedPrefixed", "jsrPermit", "jsrDeny":
		p.rules[name].Before(th, nil)
		return "ok:" + name
	case "preArgOwner":
		p.rules[name].Before(th, func(path string) any {
			if path == "owner" {
				return java.SAny(owner)
			}
			panic("bad path " + path)
		})
		return "ok:preArgOwner:" + owner
	case "preNestedProp":
		it := &advItem{meta: &advItemMeta{owner: owner}, owner: owner, level: level}
		p.rules[name].Before(th, func(path string) any {
			switch path {
			case "item.meta.owner":
				return java.SAny(it.meta.owner)
			case "item.level":
				v := it.level
				return &v
			}
			panic("bad path " + path)
		})
		return fmt.Sprintf("ok:preNestedProp:%s:%d", it.owner, it.level)
	case "preBeanRolePrefixed":
		p.rules[name].Before(th, func(path string) any {
			if path == "@advRoles.ADMIN" {
				return java.SAny(advRolesBean.ADMIN)
			}
			panic("bad path " + path)
		})
		return "ok:preBeanRolePrefixed"
	case "preBeanRoleBare":
		p.rules[name].Before(th, func(path string) any {
			if path == "@advRoles.BARE" {
				return java.SAny(advRolesBean.BARE)
			}
			panic("bad path " + path)
		})
		return "ok:preBeanRoleBare"
	case "preBeanRoleUser":
		p.rules[name].Before(th, func(path string) any {
			if path == "@advRoles.USER" {
				return java.SAny(advRolesBean.USER)
			}
			panic("bad path " + path)
		})
		return "ok:preBeanRoleUser"
	case "postOwner":
		it := &advItem{meta: &advItemMeta{owner: owner}, owner: owner, level: 1}
		p.rules[name].After(th, func(path string) any {
			if path == "returnObject.owner" {
				return java.SAny(it.owner)
			}
			panic("bad path " + path)
		})
		return it.owner
	}
	return "unknown:" + name
}

type advHandler struct {
	boot   string
	advice bool
	method *advMethodProxy
}

func (a *advHandler) handle(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse) {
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
			if a.boot == "3.5" {
				body = fmt.Sprintf(`{"type":%q,"title":%q,"status":500,"detail":"caught by advice","instance":%q,"timestamp":"%s"}`,
					url, title, req.GetRequestURI(), stamp)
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

	// CSRF endpoint
	if (path == "/csrf" || strings.HasSuffix(path, "/csrf")) && strings.Count(path, "/") <= 2 && method == "GET" {
		tok := req.GetAttribute("org.springframework.security.web.csrf.CsrfToken").(security.CsrfToken)
		body, _ := json.Marshal(struct {
			HeaderName    string `json:"headerName"`
			ParameterName string `json:"parameterName"`
			Token         string `json:"token"`
		}{tok.GetHeaderName(), tok.GetParameterName(), tok.GetToken()})
		out.WriteBody("application/json", string(body))
		return
	}
	// Session creation endpoint
	if (path == "/mk" || strings.HasSuffix(path, "/mk")) && strings.Count(path, "/") <= 2 && method == "GET" {
		req.GetSession(true)
		text("session " + describeAuth(auth))
		return
	}
	if path == "/hdr/cached" && method == "GET" {
		res.SetHeader("Cache-Control", "max-age=60")
		res.SetHeader("X-Frame-Options", "CUSTOM")
		text("cached")
		return
	}
	if path == "/hdr/notmod" && method == "GET" {
		res.SetStatus(304)
		return
	}
	if strings.HasPrefix(path, "/method/") && method == "GET" {
		name := strings.TrimPrefix(path, "/method/")
		owner := ""
		if v := req.GetParameter("owner"); v != java.NullString {
			owner = v
		}
		var lvl int32
		if v := req.GetParameter("level"); v != java.NullString && v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				lvl = int32(n)
			}
		}
		text(a.method.call(th, name, owner, lvl))
		return
	}
	if method == "OPTIONS" {
		res.SetHeader("Allow", "GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS")
		res.SetHeader("Accept-Patch", "")
		return
	}
	text(method + " " + req.GetRequestURI() + " " + describeAuth(auth))
}

func buildAdvConfig(name string, spec bootSpec, pg *harness.Postgres) (*sectest.Container, []sfc, error) {
	if err := security.UseVersion(spec.security); err != nil {
		return nil, nil, err
	}
	csrfOff := func(c *security.CsrfConfigurer) { c.Disable() }
	basicDef := security.WithDefaults[*security.HttpBasicConfigurer]()
	var args *security.ConfigurationArgs
	if name == "adv-jdbc" {
		args = &security.ConfigurationArgs{
			PasswordEncoder: security.CreateDelegatingPasswordEncoder(),
		}
	} else {
		u := advUsers()
		args = &security.ConfigurationArgs{
			UserDetailsService:         u,
			UserDetailsPasswordService: u,
		}
	}
	if name == "adv-cors" {
		src := security.NewUrlBasedCorsConfigurationSource()
		strict := security.NewCorsConfiguration()
		strict.SetAllowedOrigins([]string{"https://good.example"})
		strict.SetAllowedMethods([]string{"GET", "POST"})
		strict.SetAllowedHeaders([]string{"X-Allowed", "Authorization"})
		strict.SetExposedHeaders([]string{"X-Exposed"})
		t := true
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
		args.UrlBasedCorsConfigurationSource = true
	}

	cfg, err := security.NewConfiguration(args)
	if err != nil {
		return nil, nil, err
	}

	var chains []sfc
	ctxPath := ""
	forwardHeaders := false
	advice := false

	switch name {
	case "adv-rules":
		h := cfg.HttpSecurity()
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
					RequestMatchers([]string{"/slash/num/{id:\\d+}"}).PermitAll().
					RequestMatchers([]string{"/slash/MixedCase"}).HasRole("ADMIN").
					RequestMatchers([]string{"/slash/rest/{*tail}"}).PermitAll().
					AnyRequest().DenyAll()
			}).
			HttpBasic(basicDef)
		chains = []sfc{h.Build()}

	case "adv-context":
		ctxPath = "/appctx"
		h := cfg.HttpSecurity()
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
		chains = []sfc{h.Build()}

	case "adv-chains":
		c1 := cfg.HttpSecurity()
		c1.SecurityMatcher([]string{"/loose/**"}).Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).HttpBasic(basicDef)
		c2 := cfg.HttpSecurity()
		c2.SecurityMatcher([]string{"/loose/secret/**"}).Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) { a.AnyRequest().DenyAll() }).HttpBasic(basicDef)
		c3 := cfg.HttpSecurity()
		c3.SecurityMatcher([]string{"/strict/secret/**"}).Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) { a.AnyRequest().HasRole("ADMIN") }).HttpBasic(basicDef)
		c4 := cfg.HttpSecurity()
		c4.SecurityMatcher([]string{"/strict/**"}).Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).HttpBasic(basicDef)
		c5 := cfg.HttpSecurity()
		c5.SecurityMatchers(func(m *security.RequestMatcherConfigurer) {
			m.RequestMatchersMethod("POST", []string{"/only-post/**"})
		}).Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) { a.AnyRequest().HasRole("ADMIN") }).HttpBasic(basicDef)
		chains = []sfc{c1.Build(), c2.Build(), c3.Build(), c4.Build(), c5.Build()}

	case "adv-basic":
		c1 := cfg.HttpSecurity()
		c1.SecurityMatcher([]string{"/stateless/**"}).Csrf(csrfOff).
			SessionManagement(func(s *security.SessionManagementConfigurer) { s.SessionCreationPolicy(security.SessionStateless) }).
			AuthorizeHttpRequests(func(a *az) { a.AnyRequest().Authenticated() }).
			HttpBasic(func(b *security.HttpBasicConfigurer) { b.RealmName("StatelessRealm") })
		c2 := cfg.HttpSecurity()
		c2.Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) { a.RequestMatchers([]string{"/error"}).PermitAll().AnyRequest().Authenticated() }).
			HttpBasic(basicDef)
		chains = []sfc{c1.Build(), c2.Build()}

	case "adv-sessions":
		mk := func(prefix string, pol *security.SessionCreationPolicy) sfc {
			h := cfg.HttpSecurity()
			h.SecurityMatcher([]string{prefix + "/**"}).Csrf(csrfOff).
				SessionManagement(func(s *security.SessionManagementConfigurer) { s.SessionCreationPolicy(pol) }).
				AuthorizeHttpRequests(func(a *az) {
					a.RequestMatchers([]string{prefix + "/open/**", prefix + "/mk"}).PermitAll().AnyRequest().Authenticated()
				}).
				HttpBasic(basicDef)
			return h.Build()
		}
		chains = []sfc{
			mk("/pol-always", security.SessionAlways),
			mk("/pol-ifreq", security.SessionIfRequired),
			mk("/pol-never", security.SessionNever),
			mk("/pol-stateless", security.SessionStateless),
		}

	case "adv-csrf-session":
		c1 := cfg.HttpSecurity()
		c1.SecurityMatcher([]string{"/sess/**"}).
			SessionManagement(func(s *security.SessionManagementConfigurer) { s.SessionCreationPolicy(security.SessionIfRequired) }).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/sess/csrf", "/sess/open/**"}).PermitAll().AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		c2 := cfg.HttpSecurity()
		c2.AuthorizeHttpRequests(func(a *az) {
			a.RequestMatchers([]string{"/error", "/csrf", "/open/**"}).PermitAll().AnyRequest().Authenticated()
		}).HttpBasic(basicDef)
		chains = []sfc{c1.Build(), c2.Build()}

	case "adv-csrf-cookie":
		c1 := cfg.HttpSecurity()
		c1.SecurityMatcher([]string{"/xor/**"}).
			Csrf(func(c *security.CsrfConfigurer) {
				c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse()).
					IgnoringRequestMatchers([]string{"/xor/hook/**"})
			}).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/xor/csrf", "/xor/open/**", "/xor/hook/**"}).PermitAll().AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		c2 := cfg.HttpSecurity()
		c2.SecurityMatcher([]string{"/plain/**"}).
			Csrf(func(c *security.CsrfConfigurer) {
				c.CsrfTokenRepository(security.CookieCsrfTokenRepositoryWithHttpOnlyFalse()).
					CsrfTokenRequestHandler(security.NewCsrfTokenRequestAttributeHandler())
			}).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/plain/csrf", "/plain/open/**"}).PermitAll().AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		chains = []sfc{c1.Build(), c2.Build()}

	case "adv-cors":
		h := cfg.HttpSecurity()
		h.Csrf(csrfOff).
			Cors(security.WithDefaults[*security.CorsConfigurer]()).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/error", "/cors/open/**", "/cors/pattern/**", "/cors/null/**", "/cors/none-open/**"}).PermitAll().
					AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		chains = []sfc{h.Build()}

	case "adv-method", "adv-method-advice":
		advice = name == "adv-method-advice"
		h := cfg.HttpSecurity()
		h.Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/error", "/method/**"}).PermitAll().
					RequestMatchers([]string{"/guarded/**"}).HasRole("ADMIN").
					AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		chains = []sfc{h.Build()}

	case "adv-logout":
		c1 := cfg.HttpSecurity()
		c1.SecurityMatcher([]string{"/keep/**"}).
			SessionManagement(func(s *security.SessionManagementConfigurer) { s.SessionCreationPolicy(security.SessionIfRequired) }).
			Logout(func(l *security.LogoutConfigurer) {
				l.LogoutUrl("/keep/out").LogoutSuccessUrl("/keep/done").InvalidateHttpSession(false).ClearAuthentication(false).PermitAll()
			}).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/keep/csrf"}).PermitAll().AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		c2 := cfg.HttpSecurity()
		c2.Csrf(csrfOff).
			SessionManagement(func(s *security.SessionManagementConfigurer) { s.SessionCreationPolicy(security.SessionIfRequired) }).
			Logout(func(l *security.LogoutConfigurer) {
				l.LogoutUrl("/signout").LogoutSuccessUrl("/after-logout").PermitAll()
			}).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/error"}).PermitAll().AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		chains = []sfc{c1.Build(), c2.Build()}

	case "adv-headers":
		forwardHeaders = true
		h := cfg.HttpSecurity()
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
		chains = []sfc{h.Build()}

	case "adv-jdbc":
		ds, err := jdbc.NewDataSource(jdbctest.Env{
			"spring.datasource.url":      pg.JDBCURL(),
			"spring.datasource.username": pg.User,
			"spring.datasource.password": pg.Password,
		})
		if err != nil {
			return nil, nil, err
		}
		cfg.AuthenticationManagerBuilder().JdbcAuthentication().
			DataSource(ds).
			UsersByUsernameQuery("select uname, pwd, active from sec_users where uname = ?").
			AuthoritiesByUsernameQuery("select uname, auth from sec_auths where uname = ?")
		h := cfg.HttpSecurity()
		h.Csrf(csrfOff).
			AuthorizeHttpRequests(func(a *az) {
				a.RequestMatchers([]string{"/error"}).PermitAll().
					RequestMatchers([]string{"/admin/**"}).HasRole("ADMIN").
					RequestMatchers([]string{"/perm/**"}).HasAuthority("perm:read").
					AnyRequest().Authenticated()
			}).HttpBasic(basicDef)
		chains = []sfc{h.Build()}
	}

	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains})
	if err != nil {
		return nil, nil, err
	}
	handler := &advHandler{boot: spec.boot, advice: advice, method: newAdvMethodProxy()}
	container := &sectest.Container{
		Filter:         proxy,
		Handler:        handler.handle,
		IncludeMessage: true,
		ForwardHeaders: forwardHeaders,
		Tomcat11:       spec.major == "4",
		Boot4:          spec.major == "4",
		ContextPath:    ctxPath,
	}
	return container, chains, nil
}

func startReviewDB(ctx context.Context) (*harness.Postgres, *sectest.Hooks, error) {
	harness.ExtraLabels = []string{"jago-review-security"}
	pg, err := harness.StartPostgres(ctx)
	if err != nil {
		return nil, nil, err
	}
	conn, err := pg.Connect(ctx, "jago-review-verify-setup")
	if err != nil {
		pg.Close()
		return nil, nil, err
	}
	defer conn.Close(ctx)
	for _, name := range []string{"schema.sql", "data.sql"} {
		sqlBytes, err := os.ReadFile(filepath.Join("docs/reviews/rt-security/jdbc", name))
		if err != nil {
			pg.Close()
			return nil, nil, err
		}
		if _, err := conn.Exec(ctx, string(sqlBytes)).ReadAll(); err != nil {
			pg.Close()
			return nil, nil, err
		}
	}
	hooks := &sectest.Hooks{
		Before: func(*sectest.Request) error {
			c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return pg.Begin(c)
		},
		After: func(e *sectest.Exchange) error {
			c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			tr, err := pg.End(c)
			if err != nil {
				return err
			}
			for _, entry := range tr.Entries {
				e.SQL = append(e.SQL, sectest.Statement{Conn: entry.Conn, SQL: entry.SQL, Parameters: entry.Parameters, Simple: entry.Simple})
			}
			return nil
		},
	}
	return pg, hooks, nil
}

var framingHeaders = map[string]bool{"Content-Length": true, "Transfer-Encoding": true}

func stripFraming(h map[string][]string) map[string][]string {
	out := map[string][]string{}
	for k, v := range h {
		if !framingHeaders[k] {
			out[k] = v
		}
	}
	return out
}

func containerPage(body []byte) bool {
	return bytes.HasPrefix(body, []byte("<!doctype html><html lang=\"en\"><head><title>HTTP Status"))
}

func fmtHeaders(h map[string][]string) string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%q ", k, h[k])
	}
	return strings.TrimSpace(b.String())
}

func fmtReqHeaders(hs [][2]string) string {
	var parts []string
	for _, h := range hs {
		parts = append(parts, h[0]+": "+h[1])
	}
	return strings.Join(parts, "; ")
}

func verifyHTTP() error {
	reqPaths, err := filepath.Glob("docs/reviews/rt-security/requests/adv-*.txt")
	if err != nil {
		return err
	}
	sort.Strings(reqPaths)

	for _, spec := range bootSpecs {
		fmt.Printf("\n=== VERIFYING HTTP ON BOOT %s (Spring Security %s) ===\n", spec.boot, spec.security)
		totalEx, totalMatch, totalTomcat := 0, 0, 0
		for _, rp := range reqPaths {
			name := strings.TrimSuffix(filepath.Base(rp), ".txt")
			fixPath := filepath.Join("docs/reviews/rt-security/recordings", "boot-"+spec.boot, name+".json")
			fixture, err := sectest.Load(fixPath)
			if err != nil {
				return fmt.Errorf("load %s: %w", fixPath, err)
			}
			list, err := sectest.ReadList(rp)
			if err != nil {
				return err
			}
			reqs := list.For(spec.major)
			if len(reqs) != len(fixture.Exchange) {
				return fmt.Errorf("%s/%s: req count %d != fixture %d", spec.boot, name, len(reqs), len(fixture.Exchange))
			}

			var pg *harness.Postgres
			var hooks *sectest.Hooks
			if name == "adv-jdbc" {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				pg, hooks, err = startReviewDB(ctx)
				cancel()
				if err != nil {
					return err
				}
			}

			container, chains, err := buildAdvConfig(name, spec, pg)
			if err != nil {
				if pg != nil {
					pg.Close()
				}
				return fmt.Errorf("build %s/%s: %w", spec.boot, name, err)
			}

			// Compare chain filters
			chainData, _ := os.ReadFile(filepath.Join("docs/reviews/rt-security/recordings", "boot-"+spec.boot, name+".chains.txt"))
			wantChains := []string{}
			if trimmed := strings.TrimSpace(string(chainData)); trimmed != "" {
				wantChains = strings.Split(trimmed, "\n")
			}
			if len(chains) != len(wantChains) {
				addDiff(diffRecord{Boot: spec.boot, Config: name, Severity: "CHAIN_DIFF", Detail: fmt.Sprintf("spring %d chains, go %d chains", len(wantChains), len(chains))})
			} else {
				for i, c := range chains {
					var got []string
					for _, full := range c.(*security.DefaultSecurityFilterChain).FilterClassNames() {
						got = append(got, full[strings.LastIndexByte(full, '.')+1:])
					}
					if strings.Join(got, " ") != wantChains[i] {
						addDiff(diffRecord{Boot: spec.boot, Config: name, Severity: "CHAIN_DIFF",
							Spring: wantChains[i], Go: strings.Join(got, " "), Detail: fmt.Sprintf("chain %d filter list differs", i+1)})
					}
				}
			}

			srv := httptest.NewServer(container)
			got, runErr := sectest.RunWith(srv.Listener.Addr().String(), reqs, hooks)
			srv.Close()
			if pg != nil {
				pg.Close()
			}
			if runErr != nil {
				addDiff(diffRecord{Boot: spec.boot, Config: name, Severity: "RUN_ERROR", Detail: runErr.Error()})
				fmt.Printf("  %-18s RUN ERROR: %v\n", name, runErr)
				continue
			}

			cfgDiffs := 0
			for i, want := range fixture.Exchange {
				totalEx++
				r := &reqs[i]
				g := &got[i]
				if containerPage(want.Response.Body) {
					totalTomcat++
					if g.Response.Status < 400 {
						cfgDiffs++
						addDiff(diffRecord{
							Boot: spec.boot, Config: name, Severity: "CRITICAL_ADMIT",
							ReqID: r.ID, Method: r.Method, Path: r.Path, Headers: fmtReqHeaders(r.Headers),
							Spring: fmt.Sprintf("Tomcat container page %d", want.Response.Status),
							Go:     fmt.Sprintf("%d body=%q", g.Response.Status, string(g.Response.Body)),
							Detail: "Go ADMITTED request that Tomcat refused before filters",
						})
					} else {
						totalMatch++
					}
					continue
				}

				statusDiff := g.Response.Status != want.Response.Status
				wh, gh := stripFraming(want.Response.Headers), stripFraming(g.Response.Headers)
				hdrDiff := !reflect.DeepEqual(wh, gh)
				bodyDiff := !bytes.Equal(want.Response.Body, g.Response.Body)
				sqlDiff := name == "adv-jdbc" && !reflect.DeepEqual(want.SQL, g.SQL)

				if !statusDiff && !hdrDiff && !bodyDiff && !sqlDiff {
					totalMatch++
					continue
				}
				cfgDiffs++

				sev := "HEADER_COOKIE_BODY"
				if statusDiff {
					if want.Response.Status >= 400 && g.Response.Status < 400 {
						sev = "CRITICAL_ADMIT"
					} else if want.Response.Status < 400 && g.Response.Status >= 400 {
						sev = "OVER_DENY"
					} else {
						sev = "STATUS_DIFF"
					}
				} else if sqlDiff {
					sev = "SQL_DIFF"
				}

				var detail []string
				if statusDiff {
					detail = append(detail, fmt.Sprintf("status spring=%d go=%d", want.Response.Status, g.Response.Status))
				}
				if hdrDiff {
					wd, gd := map[string][]string{}, map[string][]string{}
					for k, v := range wh {
						if !reflect.DeepEqual(gh[k], v) {
							wd[k] = v
						}
					}
					for k, v := range gh {
						if !reflect.DeepEqual(wh[k], v) {
							gd[k] = v
						}
					}
					detail = append(detail, fmt.Sprintf("headers spring=[%s] go=[%s]", fmtHeaders(wd), fmtHeaders(gd)))
				}
				if bodyDiff {
					detail = append(detail, fmt.Sprintf("body spring=%.140q go=%.140q", want.Response.Body, g.Response.Body))
				}
				if sqlDiff {
					detail = append(detail, fmt.Sprintf("sql spring=%+v go=%+v", want.SQL, g.SQL))
				}
				addDiff(diffRecord{
					Boot: spec.boot, Config: name, Severity: sev,
					ReqID: r.ID, Method: r.Method, Path: r.Path, Headers: fmtReqHeaders(r.Headers),
					Spring: fmt.Sprintf("%d", want.Response.Status), Go: fmt.Sprintf("%d", g.Response.Status),
					Detail: strings.Join(detail, " | "),
				})
			}
			fmt.Printf("  %-18s %d exchanges, %d diffs\n", name, len(fixture.Exchange), cfgDiffs)
		}
		fmt.Printf("[boot-%s] total=%d matched=%d tomcat-refused=%d\n", spec.boot, totalEx, totalMatch, totalTomcat)
	}
	return nil
}

// --- Password encoder differential check ---
type encCase struct {
	Op       string  `json:"op"`
	Encoder  string  `json:"encoder"`
	Password *string `json:"password"`
	Stored   *string `json:"stored"`
	Result   string  `json:"result"`
}

func outcome(f func() string) (result string) {
	defer func() {
		if r := recover(); r != nil {
			t := java.Caught(r)
			if t == nil {
				panic(r)
			}
			msg := "null"
			if m := t.GetMessage(); m != java.NullString {
				msg = m
			}
			result = "error: " + t.Class_().GetName() + ": " + msg
		}
	}()
	return f()
}

func shape(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '+', c == '/', c == '.':
			b.WriteByte('x')
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

func verifyEncoders() error {
	encoders := map[string]security.PasswordEncoder{
		"bcrypt":        security.NewBCryptPasswordEncoder(nil),
		"bcrypt($2a,4)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2a", Strength: 4}),
		"bcrypt($2b,5)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2b", Strength: 5}),
		"bcrypt($2y,6)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2y", Strength: 6}),
		"delegating":    security.CreateDelegatingPasswordEncoder(),
		"noop":          security.NoOpPasswordEncoderInstance(),
		"pbkdf2(v5_8)":  security.Pbkdf2DefaultsForSpringSecurity_v5_8(),
		"pbkdf2(v5_5)":  security.Pbkdf2DefaultsForSpringSecurity_v5_5(),
		"scrypt(v5_8)":  security.SCryptDefaultsForSpringSecurity_v5_8(),
		"scrypt(v4_1)":  security.SCryptDefaultsForSpringSecurity_v4_1(),
		"argon2(v5_8)":  security.Argon2DefaultsForSpringSecurity_v5_8(),
		"argon2(v5_2)":  security.Argon2DefaultsForSpringSecurity_v5_2(),
		"sha256":        security.NewStandardPasswordEncoder(),
		"MD5":           security.NewMessageDigestPasswordEncoder("MD5"),
		"SHA-256":       security.NewMessageDigestPasswordEncoder("SHA-256"),
		"ldap":          security.NewLdapShaPasswordEncoder(),
	}
	for _, spec := range bootSpecs {
		path := filepath.Join("docs/reviews/rt-security/recordings", "boot-"+spec.boot, "adv-encoders.jsonl")
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		total, diffs := 0, 0
		for line := 1; sc.Scan(); line++ {
			var c encCase
			if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
				f.Close()
				return err
			}
			total++
			pw := ""
			if c.Password != nil {
				pw = *c.Password
			}
			st := java.NullString
			if c.Stored != nil {
				st = *c.Stored
			}
			var got string
			want := c.Result
			switch c.Op {
			case "encode":
				enc := encoders[c.Encoder]
				got = outcome(func() string { return enc.Encode(pw) })
				if !strings.HasPrefix(want, "error: ") && !strings.HasPrefix(got, "error: ") && c.Encoder != "noop" {
					got, want = shape(got), shape(want)
				}
			case "matches":
				enc := encoders[c.Encoder]
				got = outcome(func() string { return fmt.Sprint(enc.Matches(pw, st)) })
			case "hashpw":
				got = outcome(func() string { return security.BCryptHashpw(pw, st) })
			case "checkpw":
				got = outcome(func() string { return fmt.Sprint(security.BCryptCheckpw(pw, st)) })
			case "spring-matches-go":
				// Spring itself checked Go's hash for right password: must be "true"!
				got = "true"
			case "spring-matches-go-wrong":
				// Spring itself checked Go's hash for wrong password: must be "false"!
				got = "false"
			}
			if got != want {
				diffs++
				sev := "ENCODER_DIFF"
				if (c.Op == "matches" || c.Op == "checkpw") && want == "false" && got == "true" {
					sev = "CRITICAL_ADMIT"
				}
				addDiff(diffRecord{
					Boot: spec.boot, Config: "adv-encoders", Severity: sev,
					ReqID: fmt.Sprintf("line:%d", line), Method: c.Op, Path: c.Encoder,
					Spring: want, Go: got, Detail: fmt.Sprintf("pwLen=%d stored=%.60q", len(pw), st),
				})
			}
		}
		f.Close()
		fmt.Printf("[boot-%s] adv-encoders: %d cases, %d diffs\n", spec.boot, total, diffs)
	}
	return nil
}

// --- Step 4: Refusals and silent acceptances ---
func checkRefusals() {
	fmt.Println("\n=== CHECKING REFUSALS & SILENT ACCEPTANCES ===")
	// 1. Unsupported versions
	for _, v := range []string{"", "5.8.0", "6.0.0", "6.4.9", "7.1.0", "7.3.0", "8.0.0", "abc"} {
		err := security.UseVersion(v)
		fmt.Printf("  UseVersion(%q) -> err=%v\n", v, err)
	}
	// Reset valid version
	_ = security.UseVersion("7.0.2")

	catch := func(name string, f func()) {
		defer func() {
			r := recover()
			if r == nil {
				fmt.Printf("  [SILENT ACCEPT!] %s did NOT panic or error\n", name)
				return
			}
			switch v := r.(type) {
			case *security.NotImplementedError:
				fmt.Printf("  [REFUSED] %s -> NotImplementedError: %s\n", name, v.Member)
			default:
				if t := java.Caught(r); t != nil {
					fmt.Printf("  [JAVA EX] %s -> %s: %s\n", name, t.Class_().GetSimpleName(), t.GetMessage())
				} else {
					fmt.Printf("  [PANIC] %s -> %v\n", name, r)
				}
			}
		}()
		f()
	}

	cfg, _ := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: advUsers()})
	// Boot default chain
	if _, err := security.BootDefaultSecurityFilterChain(cfg.HttpSecurity()); err != nil {
		fmt.Printf("  [REFUSED] BootDefaultSecurityFilterChain -> %v\n", err)
	} else {
		fmt.Printf("  [SILENT ACCEPT!] BootDefaultSecurityFilterChain succeeded\n")
	}

	// authorizeRequests on 7.0 (removed in Security 7)
	catch("authorizeRequests on 7.0", func() {
		cfg.HttpSecurity().AuthorizeRequests(func(a *az) { a.AnyRequest().Authenticated() }).Build()
	})
	// CSP {nonce} on 7.2
	_ = security.UseVersion("7.2.0")
	catch("CSP {nonce} on 7.2", func() {
		cfg.HttpSecurity().Headers(func(h *security.HeadersConfigurer) {
			h.ContentSecurityPolicy(func(c *security.ContentSecurityPolicyConfig) { c.PolicyDirectives("script-src 'nonce-{nonce}'") })
		}).AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
	})
	// CSP {nonce} on 7.0 (Wait: does 7.0 refuse {nonce} or silently accept it?!)
	_ = security.UseVersion("7.0.2")
	catch("CSP {nonce} on 7.0", func() {
		cfg.HttpSecurity().Headers(func(h *security.HeadersConfigurer) {
			h.ContentSecurityPolicy(func(c *security.ContentSecurityPolicyConfig) { c.PolicyDirectives("script-src 'nonce-{nonce}'") })
		}).AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
	})

	// Cookie with positive Max-Age
	catch("CookieCsrfTokenRepository.SetCookieMaxAge(3600) at config time", func() {
		r := security.NewCookieCsrfTokenRepository()
		r.SetCookieMaxAge(3600)
	})

	// SessionManagement: refuse then disable vs refuse
	catch("sessionManagement().Refuse(sessionFixation)", func() {
		cfg.HttpSecurity().SessionManagement(func(s *security.SessionManagementConfigurer) {
			s.Refuse("sessionFixation")
		}).AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
	})

	// jdbcAuthentication().Refuse("withDefaultSchema") & Refuse("withUser")
	catch("jdbcAuthentication().Refuse(withDefaultSchema)", func() {
		c2, _ := security.NewConfiguration(&security.ConfigurationArgs{})
		c2.AuthenticationManagerBuilder().JdbcAuthentication().Refuse("withDefaultSchema")
		c2.GetAuthenticationManager()
	})
	catch("jdbcAuthentication().Refuse(withUser)", func() {
		c2, _ := security.NewConfiguration(&security.ConfigurationArgs{})
		c2.AuthenticationManagerBuilder().JdbcAuthentication().Refuse("withUser")
		c2.GetAuthenticationManager()
	})

	// ConfigurationFromBeans with arbitrary spring.security.* properties!
	env := mapEnv{
		"spring.security.filter.order":               "10",
		"spring.security.filter.dispatcher-types":    "REQUEST",
		"spring.security.oauth2.resourceserver.jwt.issuer-uri": "https://idp.example",
		"spring.security.saml2.relyingparty.registration.x":    "y",
		"spring.mvc.pathmatch.matching-strategy":     "ant_path_matcher",
	}
	ca := security.ConfigurationFromBeans(env, advUsers(), nil, nil, nil)
	c3, err := security.NewConfiguration(ca)
	fmt.Printf("  [CHECK] ConfigurationFromBeans with unsupported spring.security.* / pathmatch props -> err=%v, cfg!=nil:%v\n", err, c3 != nil)

	// LogoutConfigurer.PermitAll() with authenticated()
	catch("LogoutConfigurer.PermitAll() build", func() {
		cfg.HttpSecurity().Logout(func(l *security.LogoutConfigurer) {
			l.LogoutUrl("/out").LogoutSuccessUrl("/bye").PermitAll()
		}).AuthorizeHttpRequests(func(a *az) { a.AnyRequest().Authenticated() }).Build()
	})

	// Multiple chains: non-anyRequest before anyRequest vs anyRequest before specific
	cA := cfg.HttpSecurity().AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
	cB := cfg.HttpSecurity().SecurityMatcher([]string{"/x/**"}).AuthorizeHttpRequests(func(a *az) { a.AnyRequest().DenyAll() }).Build()
	_, pErr := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []sfc{cA, cB}})
	fmt.Printf("  [CHECK] AnyRequest chain before specific chain -> err=%v\n", pErr)

	// HttpSecurity with NO authorizeHttpRequests at all!
	catch("HttpSecurity with no authorizeHttpRequests", func() {
		cfg.HttpSecurity().HttpBasic(security.WithDefaults[*security.HttpBasicConfigurer]()).Build()
	})

	// Path pattern with regex lookahead Go RE2 cannot express
	catch("PathPattern with Java regex lookahead (?=)", func() {
		cfg.HttpSecurity().AuthorizeHttpRequests(func(a *az) {
			a.RequestMatchers([]string{"/a/{id:(?!admin).+}"}).PermitAll()
		}).Build()
	})

	// PostFilter refusal
	if _, err := security.NewMethodRule(&security.MethodRuleArgs{Method: "m", PostFilter: "filterObject.ok"}); err != nil {
		fmt.Printf("  [REFUSED] @PostFilter -> %v\n", err)
	} else {
		fmt.Printf("  [SILENT ACCEPT!] @PostFilter accepted\n")
	}
}

type mapEnv map[string]string

func (m mapEnv) Get(k string) (string, bool) { v, ok := m[k]; return v, ok }

// --- Step 5: Translate & build maker's probe + our own AdvDslProbe ---
func verifyProbe(label, srcDir, pkgPrefix string) error {
	fmt.Printf("\n=== TRANSLATE & BUILD PROBE: %s (%s) ===\n", label, srcDir)
	lib, err := sectest.RecorderLib("rt/security/testdata/recorder", "4.0.2")
	if err != nil {
		return err
	}
	jars, err := filepath.Glob(filepath.Join(lib, "*.jar"))
	if err != nil {
		return err
	}
	var cp []string
	for _, j := range jars {
		if filepath.Base(j) != "recorder.jar" {
			cp = append(cp, j)
		}
	}
	rootOut, err := os.MkdirTemp("", "jago-review-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(rootOut)
	treesDir := filepath.Join(rootOut, "trees")
	javacDir := filepath.Join(rootOut, "javac")
	sum, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{srcDir}, Classpath: cp, OutDir: treesDir, WorkDir: javacDir,
	})
	if err != nil {
		return fmt.Errorf("frontend.Export: %w", err)
	}
	if len(sum.Unresolved) > 0 {
		fmt.Printf("  UNRESOLVED: %v\n", sum.Unresolved)
	}
	units, err := frontend.Load(treesDir)
	if err != nil {
		return err
	}
	app, err := appjar.Load(filepath.Join(javacDir, "classes"), cp)
	if err != nil {
		return err
	}
	m := model.Build(app, units)
	pm, err := packs.LoadModel()
	if err != nil {
		return err
	}
	var classes []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, pkgPrefix) && m.Classes[n].Tree != nil {
			classes = append(classes, n)
		}
	}
	sort.Strings(classes)
	args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Package: "app", Classes: classes}
	res, err := translate.Translate(args)
	if err != nil {
		return fmt.Errorf("translate: %w", err)
	}
	fmt.Printf("  translated %d classes -> %d files, %d translate diagnostics\n", len(classes), len(res.Files), len(res.Diagnostics))
	for _, d := range res.Diagnostics {
		fmt.Printf("    [TRANSLATE DIAG] %s:%d %s.%s: %s: %s\n", d.File, d.Line, d.Class, d.Method, d.Kind, d.Message)
	}
	buildDir := filepath.Join(rootOut, "gobuild")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return err
	}
	diags, err := translate.CheckBuild(args, res, ".", buildDir)
	if err != nil {
		return fmt.Errorf("CheckBuild: %w", err)
	}
	fmt.Printf("  go build diagnostics: %d\n", len(diags))
	for _, d := range diags {
		fmt.Printf("    [BUILD DIAG] %s:%d %s.%s: %s\n", d.File, d.Line, d.Class, d.Method, d.Message)
	}
	return nil
}

func main() {
	onlyProbes := flag.Bool("only-probes", false, "run only translator probes")
	flag.Parse()
	if *onlyProbes {
		if err := verifyProbe("maker-probe", "rt/security/testdata/probe/src", "probe/"); err != nil {
			fmt.Fprintf(os.Stderr, "maker-probe error: %v\n", err)
		}
		if err := verifyProbe("reviewer-adv-probe", "docs/reviews/rt-security/probe/src", "advprobe/"); err != nil {
			fmt.Fprintf(os.Stderr, "reviewer-adv-probe error: %v\n", err)
		}
		if err := verifyProbe("reviewer-missing-models-probe", "docs/reviews/rt-security/probe-missing/src", "missingprobe/"); err != nil {
			fmt.Fprintf(os.Stderr, "reviewer-missing-models-probe error: %v\n", err)
		}
		return
	}
	// First check what happens if UseVersion is NEVER called (must be tested BEFORE any UseVersion call!)
	fmt.Println("=== CHECKING BEHAVIOR WHEN UseVersion IS NEVER CALLED ===")
	if _, err := security.NewConfiguration(&security.ConfigurationArgs{}); err != nil {
		fmt.Printf("  [REFUSED] NewConfiguration without UseVersion -> %v\n", err)
	} else {
		fmt.Printf("  [SILENT ACCEPT!] NewConfiguration succeeded without UseVersion\n")
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				if t := java.Caught(r); t != nil {
					fmt.Printf("  [REFUSED] BasicAuthenticationEntryPoint.Commence without UseVersion -> %s: %s\n", t.Class_().GetSimpleName(), t.GetMessage())
				} else {
					fmt.Printf("  [REFUSED] panic: %v\n", r)
				}
			}
		}()
		ep := security.NewBasicAuthenticationEntryPoint()
		ep.SetRealmName("R")
		// Calling Commence without UseVersion calls line() -> panics!
		ep.Commence(java.NewThread(context.Background(), "t"), nil, nil, nil)
	}()

	if err := verifyHTTP(); err != nil {
		fmt.Fprintf(os.Stderr, "verifyHTTP error: %v\n", err)
		os.Exit(1)
	}
	if err := verifyEncoders(); err != nil {
		fmt.Fprintf(os.Stderr, "verifyEncoders error: %v\n", err)
		os.Exit(1)
	}
	checkRefusals()

	if err := verifyProbe("maker-probe", "rt/security/testdata/probe/src", "probe/"); err != nil {
		fmt.Fprintf(os.Stderr, "maker-probe error: %v\n", err)
	}
	if err := verifyProbe("reviewer-adv-probe", "docs/reviews/rt-security/probe/src", "advprobe/"); err != nil {
		fmt.Fprintf(os.Stderr, "reviewer-adv-probe error: %v\n", err)
	}
	if err := verifyProbe("reviewer-missing-models-probe", "docs/reviews/rt-security/probe-missing/src", "missingprobe/"); err != nil {
		fmt.Fprintf(os.Stderr, "reviewer-missing-models-probe error: %v\n", err)
	}

	fmt.Printf("\n=== SUMMARY OF ALL DISAGREEMENTS (%d total) ===\n", len(allDiffs))
	order := map[string]int{"CRITICAL_ADMIT": 0, "OVER_DENY": 1, "STATUS_DIFF": 2, "SQL_DIFF": 3, "CHAIN_DIFF": 4, "ENCODER_DIFF": 5, "HEADER_COOKIE_BODY": 6, "RUN_ERROR": 7}
	sort.SliceStable(allDiffs, func(i, j int) bool { return order[allDiffs[i].Severity] < order[allDiffs[j].Severity] })
	for _, d := range allDiffs {
		fmt.Printf("[%s] boot-%s %-18s %s %s %s (%s)\n  spring=%s go=%s\n  %s\n",
			d.Severity, d.Boot, d.Config, d.ReqID, d.Method, d.Path, d.Headers, d.Spring, d.Go, d.Detail)
	}
}
