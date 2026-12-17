// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
)

// TestChainFilters compares the filters of every chain built here, in
// order, with the list Spring Security logged for the same
// configuration ("Will secure ... with filters: ..."): what `jago
// witness` reports as security_chains.
func TestChainFilters(t *testing.T) {
	names := make([]string, 0, len(configurations))
	for name := range configurations {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, line := range bootLines {
		chainsChecked := 0
		for _, name := range names {
			spring, recorded, err := springChains(name, line)
			if err != nil {
				t.Fatal(err)
			}
			if !recorded {
				continue
			}
			// The chains built, in the proxy's order.
			var want []string
			for _, filters := range spring[len(configurations[name].ignoring):] {
				want = append(want, strings.Join(filters, " "))
			}
			if expected := corsRefused[name]; expected != "" {
				if _, _, err := buildChains(name, line, nil); err == nil || !strings.Contains(err.Error(), expected) {
					t.Fatalf("%s %s: expected the refusal %q, got %v", line.boot, name, expected, err)
				}
				continue
			}
			_, chains, err := buildChains(name, line, nil)
			if expected := boundRefused[line.boot+"/"+name]; expected != "" {
				// Refused on this line's Framework (S28); the chains are
				// still compared, built with the bound check off.
				if err == nil || !strings.Contains(err.Error(), expected) {
					t.Fatalf("%s %s: expected the regex-bound refusal of %s, got %v", line.boot, name, expected, err)
				}
				unbounded := line
				unbounded.framework = "7.0.7"
				_, chains, err = buildChains(name, unbounded, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(chains) != len(want) {
				t.Errorf("%s %s: Spring built %d chains, this built %d", line.boot, name, len(want), len(chains))
				continue
			}
			for i, c := range chains {
				var got []string
				for _, full := range c.(*security.DefaultSecurityFilterChain).FilterClassNames() {
					got = append(got, full[strings.LastIndexAny(full, ".$")+1:])
				}
				if strings.Join(got, " ") != want[i] {
					t.Errorf("%s %s chain %d:\n  spring %s\n  go     %s", line.boot, name, i+1, want[i], strings.Join(got, " "))
				}
				chainsChecked++
			}
		}
		t.Logf("boot-%s: %d chains have Spring's filters in Spring's order", line.boot, chainsChecked)
	}
}

func newTestConfiguration(t *testing.T) *security.Configuration {
	t.Helper()
	if err := security.UseVersion("6.5.11"); err != nil {
		t.Fatal(err)
	}
	config, err := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: users()})
	if err != nil {
		t.Fatal(err)
	}
	return config
}

// thrown runs f and describes what it panicked with: a refusal by name,
// or the Java exception Spring throws for the same mistake.
func thrown(f func()) (what string) {
	defer func() {
		switch r := recover().(type) {
		case nil:
			what = ""
		case *security.NotImplementedError:
			what = "refused: " + r.Member
		default:
			if t := java.Caught(r); t != nil {
				what = t.Class_().GetSimpleName() + ": " + t.GetMessage()
				return
			}
			panic(r)
		}
	}()
	f()
	return ""
}

// TestDefaultDeny holds the pack to its rule: what it does not
// implement, and what Spring itself rejects at startup, stops the
// chain from being built, with the reason. Nothing here may build.
func TestDefaultDeny(t *testing.T) {
	type hs = security.HttpSecurity
	cases := []struct {
		name string
		want string // a substring of the refusal
		run  func(http *hs)
	}{
		{"formLogin without a login page", "refused: formLogin() without loginPage(...)", func(http *hs) {
			http.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().Authenticated() }).
				FormLogin(func(*security.FormLoginConfigurer) {}).Build()
		}},
		{"a session option", "refused: sessionManagement().maximumSessions", func(http *hs) {
			http.SessionManagement(func(s *security.SessionManagementConfigurer) { s.Refuse("maximumSessions") })
			http.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
		}},
		{"a logout option", "refused: logout().deleteCookies", func(http *hs) {
			http.Logout(func(l *security.LogoutConfigurer) { l.Refuse("deleteCookies") })
			http.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
		}},
		{"cors with no source", "refused: cors() without a corsConfigurationSource bean", func(http *hs) {
			http.Cors(func(*security.CorsConfigurer) {}).AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
		}},
		{"an expression outside the subset", "not in the supported subset: the function hasIpAddress()", func(http *hs) {
			http.AuthorizeHttpRequests(func(a *az) {
				a.AnyRequest().Access(security.NewWebExpressionAuthorizationManager("hasIpAddress('10.0.0.0/8')"))
			})
		}},
		{"a pattern with ** in the middle", "'{*...}' or '**' pattern elements should be placed at the start or end of the pattern", func(http *hs) {
			http.AuthorizeHttpRequests(func(a *az) { a.RequestMatchers([]string{"/a/**/b"}).PermitAll() })
		}},
		{"path variables of a rule", "refused: RequestAuthorizationContext.getVariables", func(http *hs) {
			(&security.RequestAuthorizationContext{}).GetVariables()
		}},
		// What Spring rejects at startup.
		{"no headers left", "IllegalStateException: Headers security is enabled, but no headers will be added", func(http *hs) {
			http.Headers(func(h *security.HeadersConfigurer) { h.DefaultsDisabled() })
			http.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
		}},
		{"a rule after anyRequest", "IllegalStateException: Can't configure requestMatchers after anyRequest", func(http *hs) {
			http.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll().RequestMatchers([]string{"/x"}).DenyAll() })
		}},
		{"matchers with no rule", "IllegalStateException: An incomplete mapping was found", func(http *hs) {
			http.AuthorizeHttpRequests(func(a *az) { a.RequestMatchers([]string{"/x"}) }).Build()
		}},
		{"no rules", "IllegalStateException: At least one mapping is required", func(http *hs) {
			http.AuthorizeHttpRequests(func(*az) {}).Build()
		}},
		{"hasRole with the prefix", "IllegalArgumentException: ROLE_ADMIN should not start with ROLE_", func(http *hs) {
			http.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().HasRole("ROLE_ADMIN") })
		}},
		{"a filter placed by an unknown class", "IllegalArgumentException: The Filter class nowhere.Unknown does not have a registered order", func(http *hs) {
			http.AddFilterBefore(newClearFilter(), java.JDKClass("nowhere.Unknown"))
		}},
		{"an HttpSecurity used twice", "IllegalStateException: security: this HttpSecurity has already built its chain", func(http *hs) {
			http.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
			http.Csrf(csrfOff)
		}},
	}
	for _, c := range cases {
		got := thrown(func() { c.run(newTestConfiguration(t).HttpSecurity()) })
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q, got %q", c.name, c.want, got)
		}
	}

	// A chain that can never be reached.
	config := newTestConfiguration(t)
	any1 := config.HttpSecurity().AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() }).Build()
	any2 := config.HttpSecurity().AuthorizeHttpRequests(func(a *az) { a.AnyRequest().DenyAll() }).Build()
	if _, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []sfc{any1, any2}}); err == nil ||
		!strings.Contains(err.Error(), "matches any request has already been configured") {
		t.Errorf("an unreachable chain: got %v", err)
	}
	// The lines that were not recorded.
	for _, v := range []string{"5.7.11", "6.4.2", "7.3.0", "8.0.0", "x"} {
		if err := security.UseVersion(v); err == nil {
			t.Errorf("Spring Security %s: accepted", v)
		}
	}
}

// TestExpressionSubset holds the expression compiler to its subset:
// each of these is refused when compiled, naming the construct.
func TestExpressionSubset(t *testing.T) {
	method := &security.ExpressionArgs{Method: true}
	cases := []struct {
		expr string
		args *security.ExpressionArgs
		want string
	}{
		{"hasPermission(#id, 'read')", method, "the function hasPermission()"},
		{"hasIpAddress('10.0.0.1')", nil, "the function hasIpAddress()"},
		{"#name == authentication.name", nil, "the variable #name"},
		{"@guard.check(#id)", method, "the bean reference @guard.check(...)"},
		{"authentication.name.equals(#name)", method, "the method call .equals(...)"},
		{"authentication.authorities", method, "authentication.authorities"},
		{"principal.id == #id", method, "the property .id of an application object"},
		{"returnObject.owner == authentication.name", method, "returnObject"},
		{"#root.authentication", method, "#root"},
		{"T(java.lang.Math).random() > 0.5", method, "the function T()"},
		{"#list.?[owner == 'x']", method, "the character"},
		{"hasRole(1)", method, "an argument of hasRole() that is not a string literal"},
		{"hasRole(@roles.pick())", method, "the bean reference @roles.pick(...)"},
		{"hasRole(@roles.ADMIN)", nil, "the bean reference @roles"},
		{"#a + #b == 3", method, "the character"},
		{"#name matches '[a-z]+'", method, "unexpected"},
		{"request.remoteAddr == '127.0.0.1'", nil, "the name request"},
		{"hasRole('A'", nil, "hasRole()"},
		{"", nil, "an incomplete expression"},
	}
	for _, c := range cases {
		_, err := security.CompileExpression(c.expr, c.args)
		if err == nil {
			t.Errorf("%q: compiled", c.expr)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: want a refusal naming %q, got %v", c.expr, c.want, err)
		}
	}
	// Method annotations that are not implemented.
	if _, err := security.NewMethodRule(&security.MethodRuleArgs{Method: "m", PreFilter: "filterObject.owner == authentication.name"}); err == nil {
		t.Error("@PreFilter: accepted")
	}
}

// keysEnv is an environment that can list its keys, as rt/config's can.
type keysEnv map[string]string

func (e keysEnv) Get(key string) (string, bool) { v, ok := e[key]; return v, ok }
func (e keysEnv) Keys() []string {
	var out []string
	for k := range e {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestEnvironment holds NewConfiguration to the properties that change
// what Spring Security does: each is honoured or refused by name at
// startup, never ignored.
func TestEnvironment(t *testing.T) {
	if err := security.UseVersion("7.1.2"); err != nil {
		t.Fatal(err)
	}
	refused := []keysEnv{
		{"spring.security.filter.order": "10"},
		{"spring.security.oauth2.resourceserver.jwt.issuer-uri": "https://idp.example"},
		{"spring.security.saml2.relyingparty.registration.x.entity-id": "y"},
		{"spring.security.oauth2.client.registration.x.client-id": "y"},
		{"spring.mvc.pathmatch.matching-strategy": "regex"},
		{"spring.mvc.servlet.path": "/api"},
		{"server.servlet.session.tracking-modes": "cookie,url"},
	}
	for _, env := range refused {
		_, err := security.NewConfiguration(&security.ConfigurationArgs{Env: env})
		var refusal *security.NotImplementedError
		if !errors.As(err, &refusal) {
			t.Errorf("%v: want a refusal by name, got %v", env, err)
		}
	}
	if _, err := security.NewConfiguration(&security.ConfigurationArgs{Env: keysEnv{"spring.security.filter.dispatcher-types": "request,bogus"}, FilterRegistrationApplied: true}); err == nil {
		t.Error("an unknown dispatcher type was accepted")
	}
	// A narrower dispatcher set is refused by name unless the wiring
	// applies the registration (round 2: the generated service ignored it).
	for _, env := range []keysEnv{
		{"spring.security.filter.dispatcher-types": "request,error,forward,include"},
		{"spring.security.filter.dispatcher-types[0]": "REQUEST"},
	} {
		_, err := security.NewConfiguration(&security.ConfigurationArgs{Env: env})
		var refusal *security.NotImplementedError
		if !errors.As(err, &refusal) || !strings.Contains(err.Error(), "spring.security.filter.dispatcher-types") {
			t.Errorf("%v without FilterRegistrationApplied: want a refusal naming the property, got %v", env, err)
		}
	}
	// Listeners for authentication events need a publisher.
	_, err := security.NewConfiguration(&security.ConfigurationArgs{AuthenticationEventListeners: []string{"LoginAttemptService.onSuccess(AuthenticationSuccessEvent)"}})
	var refusal *security.NotImplementedError
	if !errors.As(err, &refusal) || !strings.Contains(err.Error(), "LoginAttemptService.onSuccess") {
		t.Errorf("an event listener without a publisher: want a refusal naming it, got %v", err)
	}
	if _, err := security.NewConfiguration(&security.ConfigurationArgs{AuthenticationEventListeners: []string{"L.on(E)"},
		EventPublisher: security.ApplicationEventPublisherFunc(func(*java.Thread, any) {})}); err != nil {
		t.Errorf("an event listener with a publisher: %v", err)
	}
	accepted := []struct {
		env   keysEnv
		types string
	}{
		{keysEnv{}, "FORWARD INCLUDE REQUEST ASYNC ERROR"},
		{keysEnv{"spring.security.filter.dispatcher-types": "request,error,forward,include"}, "FORWARD INCLUDE REQUEST ERROR"},
		{keysEnv{"spring.security.filter.dispatcher-types[0]": "REQUEST"}, "REQUEST"},
		{keysEnv{"spring.security.user.name": "u", "spring.security.user.roles": "A", "spring.security.filter.order": "-100",
			"spring.mvc.pathmatch.matching-strategy": "path_pattern_parser"}, "FORWARD INCLUDE REQUEST ASYNC ERROR"},
		{keysEnv{"spring.mvc.pathmatch.matching-strategy": "ant_path_matcher"}, "FORWARD INCLUDE REQUEST ASYNC ERROR"},
		{keysEnv{"spring.mvc.pathmatch.matching-strategy": "ANT-PATH-MATCHER"}, "FORWARD INCLUDE REQUEST ASYNC ERROR"},
	}
	for _, c := range accepted {
		config, err := security.NewConfiguration(&security.ConfigurationArgs{Env: c.env, FilterRegistrationApplied: true})
		if err != nil {
			t.Errorf("%v: %v", c.env, err)
			continue
		}
		if got := strings.Join(config.FilterRegistration().DispatcherTypes, " "); got != c.types {
			t.Errorf("%v: dispatcher types %s, want %s", c.env, got, c.types)
		}
	}
}

// TestRefusedWhenConfigured: what is refused is refused when the bean is
// configured, at startup, not when the first request needs it.
func TestRefusedWhenConfigured(t *testing.T) {
	if got := thrown(func() { security.NewCookieCsrfTokenRepository().SetCookieMaxAge(3600) }); !strings.Contains(got, "setCookieMaxAge") {
		t.Errorf("SetCookieMaxAge(3600): %s", got)
	}
	config := newTestConfiguration(t)
	got := thrown(func() {
		http := config.HttpSecurity()
		http.Logout(func(l *security.LogoutConfigurer) { l.PermitAll() }).Build()
	})
	if !strings.Contains(got, "permitAll only works with") {
		t.Errorf("logout().permitAll() without authorizeHttpRequests: %s", got)
	}
}
