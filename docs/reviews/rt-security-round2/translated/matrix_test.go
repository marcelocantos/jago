//go:build jagoreview

package app

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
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

func chains(config *security.Configuration) []security.SecurityFilterChain {
	c := New_ReviewChains()
	factories := []func(*security.HttpSecurity) security.SecurityFilterChain{
		c.openDefaults, c.openFrame, c.openCsp, c.openReferrer, c.openPermissions,
		c.signedDefaults, c.signedFrame, c.signedCsp, c.signedReferrer, c.signedPermissions,
		c.userDefaults, c.userFrame, c.userCsp, c.userReferrer, c.userPermissions,
		c.staffDefaults, c.staffFrame, c.staffCsp, c.staffReferrer, c.staffPermissions,
		c.readDefaults, c.readFrame, c.readCsp, c.readReferrer, c.readPermissions,
	}
	var result []security.SecurityFilterChain
	for _, build := range factories {
		result = append(result, build(config.HttpSecurity()))
	}
	return result
}

// who mirrors the recorder's Api.who. The response commits the resulting identity.
func who(c *web.Ctx) {
	request := webjava.Request(c)
	a := security.GetContext(c.Thread.(*java.Thread)).GetAuthentication()
	description := "auth=none"
	if a != nil {
		var roles []string
		for it := a.GetAuthorities().Iterator(); it.HasNext(); {
			roles = append(roles, it.Next().(security.GrantedAuthority).GetAuthority())
		}
		sort.Strings(roles)
		simple := func(value any) string {
			if value == nil {
				return "null"
			}
			return java.GetClass(value).GetSimpleName()
		}
		description = fmt.Sprintf("name=%s type=%s authenticated=%t principal=%s details=%s authorities=[%s]",
			a.GetName(), simple(a), a.IsAuthenticated(), simple(a.GetPrincipal()), simple(a.GetDetails()), strings.Join(roles, ", "))
	}
	c.Text(request.GetMethod() + " " + request.GetRequestURI() + " " + description)
}

func TestMatrix(t *testing.T) {
	data := os.Getenv("REVIEW_DATA")
	if data == "" {
		t.Fatal("set REVIEW_DATA to the recorder data directory")
	}
	list, err := sectest.ReadList(filepath.Join(data, "requests", "review-matrix.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, boot := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run(boot, func(t *testing.T) {
			record, err := sectest.Load(filepath.Join(data, "fixtures", "boot-"+boot, "review-matrix.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := security.UseVersion(record.Recorded["spring-security-web"]); err != nil {
				t.Fatal(err)
			}
			b := security.UserWithUsername
			users := security.NewInMemoryUserDetailsManager([]security.UserDetails{
				b("user").Password("{noop}password").Roles([]string{"USER"}).Build(),
				b("staff").Password("{noop}staff").Authorities([]string{"ROLE_STAFF", "perm:read"}).Build(),
				b("admin").Password("{bcrypt}$2y$10$jrqP5m89PYLRyNVkhuPaYeZq3yWQqhPswlWN2d3dPpYHugwkjbBaC").Roles([]string{"ADMIN", "USER"}).Build(),
			})
			config, err := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: users, UserDetailsPasswordService: users})
			if err != nil {
				t.Fatal(err)
			}
			proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains(config)})
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := web.ConfigFromProperties(boot, func(k string) (string, bool) {
				if k == "server.error.include-message" || k == "spring.web.error.include-message" {
					return "always", true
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
			cfg.Java, cfg.Filter, cfg.Locale = webjava.Java(), webjava.Hook(proxy), "en-AU"
			app, err := web.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			app.Handle(&web.Route{Method: "public java.lang.String recorder.Api.who(org.springframework.web.context.request.ServletWebRequest)", Controller: &web.Controller{Class: "recorder.Api", Assignable: []string{"recorder.Api", "java.lang.Object"}}, Paths: []string{"/api/**"}, Handler: who})
			server := httptest.NewServer(app)
			defer server.Close()
			requests := list.For(boot[:1])
			got, err := sectest.Run(server.Listener.Addr().String(), requests)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 400 || len(got) != len(record.Exchange) {
				t.Fatalf("JVM=%d Go=%d", len(record.Exchange), len(got))
			}
			if out := os.Getenv("REVIEW_GO_RECORDS"); out != "" {
				if err := sectest.Save(filepath.Join(out, "go-"+boot+".json"), &sectest.File{Exchange: got}); err != nil {
					t.Fatal(err)
				}
			}
			count := 0
			for i, want := range record.Exchange {
				if want.Request.ID != requests[i].ID || !reflect.DeepEqual(want.Request, got[i].Request) {
					t.Fatalf("request identity at %d", i)
				}
				w, g := want.Response, got[i].Response
				for _, key := range []string{"Content-Length", "Transfer-Encoding"} {
					delete(w.Headers, key)
					delete(g.Headers, key)
				}
				if w.Status != g.Status || !bytes.Equal(w.Body, g.Body) || !reflect.DeepEqual(w.Headers, g.Headers) {
					count++
					if count <= 3 {
						t.Logf("%s Spring %d %s %q Go %d %s %q", requests[i].ID, w.Status, w.Body, w.Headers, g.Status, g.Body, g.Headers)
					}
				}
			}
			t.Logf("MATCH=%d MISMATCH=%d", len(got)-count, count)
			if count > 0 {
				t.Fail()
			}
		})
	}
}
