//go:build jagoreview

package app

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// This is the runtime API shape; the separate ReviewLogin translation probe reports
// whether Java configuration can reach it.
func TestFormRuntime(t *testing.T) {
	dir := os.Getenv("REVIEW_DATA")
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run(line, func(t *testing.T) {
			trusted := map[string]string{"server.forward-headers-strategy": "native", "server.servlet.session.cookie.same-site": "lax", "server.servlet.context-path": "/store"}
			for _, keys := range [][]string{{"server.forward-headers-strategy", "server.servlet.session.cookie.same-site", "server.servlet.context-path"}, {"server.servlet.session.cookie.same-site"}} {
				_, err := web.ConfigFromProperties(line, func(key string) (string, bool) {
					for _, k := range keys {
						if k == key {
							return trusted[k], true
						}
					}
					return "", false
				})
				t.Logf("web startup %v: %v", keys, err)
				if err == nil {
					t.Error("expected the documented web startup refusal")
				}
			}
			f, err := sectest.Load(filepath.Join(dir, "fixtures", "boot-"+line, "review-login.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := security.UseVersion(f.Recorded["spring-security-web"]); err != nil {
				t.Fatal(err)
			}
			user := security.UserWithUsername("user").Password("{noop}password").Roles([]string{"USER"}).Build()
			users := security.NewInMemoryUserDetailsManager([]security.UserDetails{user})
			config, err := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: users, UserDetailsPasswordService: users})
			if err != nil {
				t.Fatal(err)
			}
			h := config.HttpSecurity()
			h.SecurityMatcher([]string{"/a/**"}).AuthorizeHttpRequests(func(r *security.AuthorizeHttpRequestsConfigurer) {
				r.RequestMatchers([]string{"/a/csrf"}).PermitAll().AnyRequest().Authenticated()
			})
			h.FormLogin(func(f *security.FormLoginConfigurer) {
				f.LoginPage("/a/form").LoginProcessingUrl("/a/enter").UsernameParameter("account").PasswordParameter("secret").DefaultSuccessUrlAlways("/a/landing", true).FailureUrl("/a/form?failed").PermitAll()
			})
			h.Logout(func(l *security.LogoutConfigurer) {
				l.LogoutUrl("/a/exit").LogoutSuccessUrl("/a/form?finished").DeleteCookies([]string{"JSESSIONID"}).PermitAll()
			})
			proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []security.SecurityFilterChain{h.Build()}})
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := web.ConfigFromProperties(line, func(k string) (string, bool) {
				if k == "server.error.include-message" || k == "spring.web.error.include-message" {
					return "always", true
				}
				return "", false
			})
			if err != nil {
				t.Fatal(err)
			}
			jdk := jsontest.JDK()
			cfg.JSON, err = json.NewMapper(json.BootDefaults(jdk))
			if err != nil {
				t.Fatal(err)
			}
			cfg.Filter, cfg.Java, cfg.Locale = webjava.Hook(proxy), webjava.Java(), "en-AU"
			app, err := web.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			ctl := &web.Controller{Class: "recorder.Api", Assignable: []string{"recorder.Api", "java.lang.Object"}}
			app.Handle(&web.Route{Controller: ctl, Method: "public java.lang.String recorder.Api.who(org.springframework.web.context.request.ServletWebRequest)", Paths: []string{"/a/**"}, Handler: who})
			app.Handle(&web.Route{Controller: ctl, Method: "public java.util.Map recorder.Api.csrf(org.springframework.security.web.csrf.CsrfToken)", Methods: []string{"GET"}, Paths: []string{"/a/csrf"}, Handler: func(c *web.Ctx) {
				token := webjava.Request(c).GetAttribute("org.springframework.security.web.csrf.CsrfToken").(security.CsrfToken)
				out := jdk.NewMap("java.util.LinkedHashMap")
				jdk.Put(out, "headerName", token.GetHeaderName())
				jdk.Put(out, "parameterName", token.GetParameterName())
				jdk.Put(out, "token", token.GetToken())
				c.Body(json.ObjectType, out)
			}})
			server := httptest.NewServer(app)
			defer server.Close()
			list, err := sectest.ReadList(filepath.Join(dir, "requests", "review-login.txt"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := sectest.Run(server.Listener.Addr().String(), list.For(line[:1]))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(f.Exchange) {
				t.Fatal("exchange count mismatch")
			}
			if err := sectest.Save(filepath.Join(os.Getenv("REVIEW_GO_RECORDS"), "login-"+line+".json"), &sectest.File{Exchange: got}); err != nil {
				t.Fatal(err)
			}
			for i, w := range f.Exchange {
				g := got[i]
				for _, header := range []string{"Content-Length", "Transfer-Encoding"} {
					delete(w.Response.Headers, header)
					delete(g.Response.Headers, header)
				}
				if !reflect.DeepEqual(w.Request, g.Request) || w.Response.Status != g.Response.Status || !bytes.Equal(w.Response.Body, g.Response.Body) || !reflect.DeepEqual(w.Response.Headers, g.Response.Headers) {
					t.Errorf("%s: Spring %d %s Go %d %s", w.Request.ID, w.Response.Status, w.Response.Headers, g.Response.Status, g.Response.Headers)
				}
			}
		})
	}
}
