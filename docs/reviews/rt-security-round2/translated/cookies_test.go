//go:build jagoreview

package app

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

func TestContextCookie(t *testing.T) {
	data := os.Getenv("REVIEW_DATA")
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run(line, func(t *testing.T) {
			f, err := sectest.Load(filepath.Join(data, "fixtures", "boot-"+line, "review-cookie.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := security.UseVersion(f.Recorded["spring-security-web"]); err != nil {
				t.Fatal(err)
			}
			config, err := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: security.NewInMemoryUserDetailsManager(nil)})
			if err != nil {
				t.Fatal(err)
			}
			proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains(config)})
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := web.ConfigFromProperties(line, func(k string) (string, bool) {
				if k == "server.servlet.context-path" {
					return "/store", true
				}
				return "", false
			})
			if err != nil {
				t.Fatal(err)
			}
			cfg.JSON, err = json.NewMapper(json.BootDefaults(jsontest.JDK()))
			if err != nil {
				t.Fatal(err)
			}
			cfg.Filter, cfg.Java = webjava.Hook(proxy), webjava.Java()
			app, err := web.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			app.Handle(&web.Route{Controller: &web.Controller{Class: "recorder.Api", Assignable: []string{"recorder.Api", "java.lang.Object"}}, Method: "public java.lang.String recorder.Api.session(org.springframework.web.context.request.ServletWebRequest)", Methods: []string{"GET"}, Paths: []string{"/{p}/session/create"}, Handler: func(c *web.Ctx) {
				webjava.Request(c).GetSession(true)
				if security.CurrentAuthentication(c.Thread.(*java.Thread)) != nil {
					t.Error("unexpected authentication on a path outside the chains")
				}
				c.Text("session auth=none")
			}})
			server := httptest.NewServer(app)
			defer server.Close()
			list, err := sectest.ReadList(filepath.Join(data, "requests", "review-cookie.txt"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := sectest.Run(server.Listener.Addr().String(), list.For(line[:1]))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(f.Exchange) {
				t.Fatal("response count differs")
			}
			if err := sectest.Save(filepath.Join(os.Getenv("REVIEW_GO_RECORDS"), "cookie-"+line+".json"), &sectest.File{Exchange: got}); err != nil {
				t.Fatal(err)
			}
			for i, w := range f.Exchange {
				g := got[i]
				for _, h := range []string{"Content-Length", "Transfer-Encoding"} {
					delete(g.Response.Headers, h)
					delete(w.Response.Headers, h)
				}
				if !reflect.DeepEqual(w.Request, g.Request) || w.Response.Status != g.Response.Status || !reflect.DeepEqual(w.Response.Headers, g.Response.Headers) || !bytes.Equal(w.Response.Body, g.Response.Body) {
					t.Errorf("%s: Set-Cookie Spring %v Go %v", w.Request.ID, w.Response.Headers["Set-Cookie"], g.Response.Headers["Set-Cookie"])
				}
			}
		})
	}
}
