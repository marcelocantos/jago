// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package webjava_test

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// The seam between the web pack and the security pack, end to end:
// rt/security's filter chain runs in rt/web's filter hook, in front of
// the security recorder's controller registered as rt/web routes, and
// the exchanges rt/security recorded from real Spring Boot
// (rt/security/testdata) are replayed through rt/web's own container:
// its sessions, its sendError and error dispatch, Boot's error body.
//
// The two security configurations and the helpers below are copies of
// the ones in rt/security's tests (configs_test.go, app_test.go), which
// a test of another package cannot import.

type (
	hs  = security.HttpSecurity
	az  = security.AuthorizeHttpRequestsConfigurer
	sfc = security.SecurityFilterChain
)

type world struct {
	config *security.Configuration
	users  security.UserDetailsService
}

func csrfOff(c *security.CsrfConfigurer)          { c.Disable() }
func basicDefaults(*security.HttpBasicConfigurer) {}

var usernamePasswordAuthenticationFilter = java.JDKClass("org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter")

var configurations = map[string]func(w *world) []sfc{
	"basic": func(w *world) []sfc {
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
	},
	"extra": func(w *world) []sfc {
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
	},
}

func simpleName(x any) string {
	if x == nil {
		return "null"
	}
	return java.GetClass(x).GetSimpleName()
}

// describe is Api.describe.
func describe(a security.Authentication) string {
	if a == nil {
		return "auth=none"
	}
	var names []string
	for it := a.GetAuthorities().Iterator(); it.HasNext(); {
		names = append(names, it.Next().(security.GrantedAuthority).GetAuthority())
	}
	sort.Strings(names)
	return "name=" + a.GetName() + " type=" + simpleName(a) + " authenticated=" + java.BooleanToString(a.IsAuthenticated()) +
		" principal=" + simpleName(a.GetPrincipal()) + " details=" + simpleName(a.GetDetails()) +
		" authorities=[" + strings.Join(names, ", ") + "]"
}

// tokenFilter is recorder.TokenFilter: an application class that
// extends OncePerRequestFilter.
type tokenFilter struct {
	security.OncePerRequestFilter
	users security.UserDetailsService
}

var tokenFilterClass = java.NewClass("recorder.TokenFilter", "TokenFilter", java.KindClass)

func newTokenFilter(users security.UserDetailsService) *tokenFilter {
	f := &tokenFilter{users: users}
	f.SetSelf(f)
	f.Init0()
	return f
}

func (f *tokenFilter) Class_() *java.Class { return tokenFilterClass }

func (f *tokenFilter) DoFilterInternal(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, chain security.FilterChain) {
	header := request.GetHeader("Authorization")
	if header != java.NullString && strings.HasPrefix(header, "Bearer ") {
		token := header[7:]
		switch token {
		case "bad":
			response.SendError(401, "bad token")
			return
		case "written":
			response.SetStatus(401)
			response.SetContentType("application/json")
			response.GetWriter().Write(`{"error":"token"}`)
			return
		case "throw":
			panic(java.New1((*security.BadCredentialsException).InitM, "token rejected"))
		}
		var auth *security.UsernamePasswordAuthenticationToken
		if strings.HasPrefix(token, "u:") {
			user := f.users.LoadUserByUsername(th, token[2:])
			auth = security.NewAuthenticatedToken(user, nil, user.GetAuthorities())
		} else {
			parts := strings.Split(token, "|")
			authorities := ""
			if len(parts) > 1 {
				authorities = parts[1]
			}
			auth = security.NewAuthenticatedToken(parts[0], nil, security.CommaSeparatedStringToAuthorityList(authorities))
		}
		auth.SetDetails(security.BuildDetails(request))
		security.GetContext(th).SetAuthentication(auth)
	}
	chain.DoFilter(th, request, response)
}

const adminHash = "$2y$10$jrqP5m89PYLRyNVkhuPaYeZq3yWQqhPswlWN2d3dPpYHugwkjbBaC"
const opsHash = "$2y$04$GOuhU1aghFREbCk1B/51qOERYEI2i9bRcqifKEHjxHLZYwnTnIn8i"

// users is recorder.Users.
func users() *security.InMemoryUserDetailsManager {
	b := security.UserWithUsername
	return security.NewInMemoryUserDetailsManager([]security.UserDetails{
		b("user").Password("{noop}password").Roles([]string{"USER"}).Build(),
		b("admin").Password("{bcrypt}" + adminHash).Roles([]string{"ADMIN", "USER"}).Build(),
		b("staff").Password("{noop}staff").Authorities([]string{"ROLE_STAFF", "perm:read"}).Build(),
		b("writer").Password("{noop}writer").Authorities([]string{"perm:write"}).Build(),
		b("locked").Password("{noop}locked").Roles([]string{"USER"}).AccountLocked(true).Build(),
		b("disabled").Password("{noop}disabled").Roles([]string{"USER"}).Disabled(true).Build(),
		b("expired").Password("{noop}expired").Roles([]string{"USER"}).AccountExpired(true).Build(),
		b("stale").Password("{noop}stale").Roles([]string{"USER"}).CredentialsExpired(true).Build(),
		b("colon").Password("{noop}pa:ss").Roles([]string{"USER"}).Build(),
		b("jürgen").Password("{noop}päss").Roles([]string{"USER"}).Build(),
		b("nohash").Password("plain").Roles([]string{"USER"}).Build(),
	})
}

// ---- the security recorder's controller (recorder.Api), as rt/web routes

func thread(c *web.Ctx) *java.Thread { return c.Thread.(*java.Thread) }

func current(c *web.Ctx) security.Authentication {
	return security.GetContext(thread(c)).GetAuthentication()
}

var apiController = &web.Controller{Class: "recorder.Api", Assignable: []string{"recorder.Api", "java.lang.Object"}}

func register(app *web.App, jdk *json.JDK) {
	route := func(method string, paths []string, methods []string, handler func(c *web.Ctx)) {
		app.Handle(&web.Route{
			Method: "public java.lang.String recorder.Api." + method, Controller: apiController,
			Methods: methods, Paths: paths, Handler: handler,
		})
	}
	get := []string{"GET"}
	route("who(org.springframework.web.context.request.ServletWebRequest)",
		[]string{"/", "/public/**", "/api/**", "/admin/**", "/user/**", "/a/**", "/b/**", "/c/**", "/d/**", "/e/**", "/f/**"}, nil,
		func(c *web.Ctx) {
			request := webjava.Request(c)
			c.Text(request.GetMethod() + " " + request.GetRequestURI() + " " + describe(current(c)))
		})
	route("session(org.springframework.web.context.request.ServletWebRequest)", []string{"/session/create", "/{p}/session/create"}, get,
		func(c *web.Ctx) {
			webjava.Request(c).GetSession(true)
			c.Text("session " + describe(current(c)))
		})
	route("csrf(org.springframework.security.web.csrf.CsrfToken)", []string{"/csrf", "/{p}/csrf"}, get,
		func(c *web.Ctx) {
			token := webjava.Request(c).GetAttribute("org.springframework.security.web.csrf.CsrfToken").(security.CsrfToken)
			out := jdk.NewMap("java.util.LinkedHashMap")
			jdk.Put(out, "headerName", token.GetHeaderName())
			jdk.Put(out, "parameterName", token.GetParameterName())
			jdk.Put(out, "token", token.GetToken())
			c.Body(json.ObjectType, out)
		})
	route("cached()", []string{"/public/cached", "/{p}/cached"}, get,
		func(c *web.Ctx) { c.Entity(web.EntityStatus(200).CacheControl("max-age=60").Body("cached"), nil) })
	route("principal(org.springframework.security.core.userdetails.UserDetails)", []string{"/public/principal", "/{p}/principal"}, get,
		func(c *web.Ctx) {
			name := "none"
			if user, ok := security.AuthenticationPrincipal(thread(c)).(security.UserDetails); ok && user != nil {
				name = user.GetUsername()
			}
			c.Text("principal " + name)
		})
	route("throwDenied()", []string{"/public/throw/denied"}, get,
		func(*web.Ctx) { panic(java.New1((*security.AccessDeniedException).InitM, "denied by the application")) })
	route("throwAuth()", []string{"/public/throw/auth"}, get,
		func(*web.Ctx) {
			panic(java.New1((*security.BadCredentialsException).InitM, "rejected by the application"))
		})
}

// build wires one security configuration in front of the controller,
// as a generated main does.
func build(t *testing.T, name string) *web.App {
	t.Helper()
	if err := security.UseVersion("6.5.11"); err != nil {
		t.Fatal(err)
	}
	u := users()
	config, err := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: u, UserDetailsPasswordService: u})
	if err != nil {
		t.Fatal(err)
	}
	chains := configurations[name](&world{config: config, users: u})
	// The proxy holds each chain to the filters Spring built it with,
	// from the security pack's recording of the same configuration.
	spring, err := sectest.ReadChains(filepath.Join("..", "..", "security", "testdata", "fixtures", "boot-3.5", name+".chains.txt"))
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains, SpringChains: spring})
	if err != nil {
		t.Fatal(err)
	}
	jdk := jsontest.JDK()
	mapper, err := json.NewMapper(json.BootDefaults(jdk))
	if err != nil {
		t.Fatal(err)
	}
	// The security recorder runs with server.error.include-message=always.
	cfg, err := web.ConfigFromProperties("3.5", func(key string) (string, bool) {
		if key == "server.error.include-message" {
			return "always", true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.JSON, cfg.Java, cfg.Filter = mapper, webjava.Java(), webjava.Hook(proxy)
	// The security recordings were made on a JVM whose default locale is en-AU.
	cfg.Locale = "en-AU"
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	register(app, jdk)
	return app
}

var transfer = map[string]bool{"Content-Length": true, "Transfer-Encoding": true}

func comparable(h map[string][]string) map[string][]string {
	out := map[string][]string{}
	for k, v := range h {
		if !transfer[k] {
			out[k] = v
		}
	}
	return out
}

// TestSecuritySeam replays rt/security's Boot 3.5 recordings of two
// configurations, every exchange compared in full, the error bodies
// Boot's error controller negotiates included.
func TestSecuritySeam(t *testing.T) {
	const fixtures = "../../security/testdata"
	for _, name := range []string{"basic", "extra"} {
		t.Run(name, func(t *testing.T) {
			fixture, err := sectest.Load(filepath.Join(fixtures, "fixtures", "boot-3.5", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			list, err := sectest.ReadList(filepath.Join(fixtures, "requests", name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			requests := list.For("3")
			if len(requests) != len(fixture.Exchange) {
				t.Fatalf("the request list has %d requests and the fixture %d exchanges", len(requests), len(fixture.Exchange))
			}
			server := httptest.NewServer(build(t, name))
			defer server.Close()
			got, err := sectest.Run(server.Listener.Addr().String(), requests)
			if err != nil {
				t.Fatal(err)
			}
			differ, negotiated, goServer := 0, 0, 0
			for i, want := range fixture.Exchange {
				var diffs []string
				if refusedByGo(&requests[i], &got[i].Response) {
					// Declared residue: Go's HTTP server answers a request
					// line it cannot parse (a malformed escape, CONNECT with
					// a path) before any handler runs, where Tomcat answers
					// with its error page. Both refuse the request.
					goServer++
					if want.Response.Status < 400 {
						t.Errorf("%s: Go's server refused a request Spring served (%d)", requests[i].ID, want.Response.Status)
					}
					continue
				}
				if got[i].Response.Status != want.Response.Status {
					diffs = append(diffs, fmt.Sprintf("status: spring %d, go %d", want.Response.Status, got[i].Response.Status))
				}
				if requests[i].WebBody {
					negotiated++
				}
				if wh, gh := comparable(want.Response.Headers), comparable(got[i].Response.Headers); !reflect.DeepEqual(wh, gh) {
					for k := range wh {
						if !reflect.DeepEqual(wh[k], gh[k]) {
							diffs = append(diffs, fmt.Sprintf("header %s: spring %q, go %q", k, wh[k], gh[k]))
						}
					}
					for k := range gh {
						if _, ok := wh[k]; !ok {
							diffs = append(diffs, fmt.Sprintf("header %s: spring none, go %q", k, gh[k]))
						}
					}
				}
				if !bytes.Equal(got[i].Response.Body, want.Response.Body) {
					diffs = append(diffs, fmt.Sprintf("body: spring %.200q | go %.200q", want.Response.Body, got[i].Response.Body))
				}
				if len(diffs) > 0 {
					differ++
					r := &requests[i]
					t.Errorf("%s %s %s %v\n  %s", r.ID, r.Method, r.Path, r.Headers, strings.Join(diffs, "\n  "))
				}
			}
			t.Logf("%s: %d exchanges, %d differ; %d carry the error body Boot negotiates from Accept; %d were refused by Go's HTTP server itself",
				name, len(fixture.Exchange), differ, negotiated, goServer)
		})
	}
}

// refusedByGo recognises the answer net/http gives for a request line
// it rejects before calling the handler.
func refusedByGo(r *sectest.Request, got *sectest.Response) bool {
	if got.Status != 400 {
		return false
	}
	return r.Method == "CONNECT" || string(got.Body) == "400 Bad Request"
}
