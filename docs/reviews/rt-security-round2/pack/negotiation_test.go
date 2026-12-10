//go:build jagoreview

package security_test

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

// Spring and Go both use their actual error controller. Every request asks
// for a protected resource anonymously, so no application handler is needed.
func TestReviewNegotiation(t *testing.T) {
	dir := os.Getenv("REVIEW_DATA")
	for _, line := range bootLines {
		t.Run(line.boot, func(t *testing.T) {
			f, err := sectest.Load(filepath.Join(dir, "fixtures", "boot-"+line.boot, "adv-basic.json"))
			if err != nil {
				t.Fatal(err)
			}
			_, chains, err := buildChains("adv-basic", line, nil)
			if err != nil {
				t.Fatal(err)
			}
			proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains})
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := web.ConfigFromProperties(line.boot, func(k string) (string, bool) {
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
			cfg.Filter, cfg.Java, cfg.Locale = webjava.Hook(proxy), webjava.Java(), "en-AU"
			app, err := web.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(app)
			defer server.Close()
			list, err := sectest.ReadList(filepath.Join(dir, "requests", "adv-basic.txt"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := sectest.Run(server.Listener.Addr().String(), list.For(line.major))
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Exchange) != len(got) {
				t.Fatal("exchange count differs")
			}
			if err := sectest.Save(filepath.Join(os.Getenv("REVIEW_GO_RECORDS"), "adv-basic-"+line.boot+".json"), &sectest.File{Exchange: got}); err != nil {
				t.Fatal(err)
			}
			for i, w := range f.Exchange {
				g := got[i]
				if !reflect.DeepEqual(w.Request, g.Request) || w.Response.Status != g.Response.Status || !reflect.DeepEqual(comparableHeaders(w.Response.Headers), comparableHeaders(g.Response.Headers)) || !bytes.Equal(w.Response.Body, g.Response.Body) {
					t.Errorf("%s: status %d/%d, headers %v/%v, bodies equal %t", w.Request.ID, w.Response.Status, g.Response.Status, w.Response.Headers, g.Response.Headers, bytes.Equal(w.Response.Body, g.Response.Body))
				}
			}
		})
	}
}
