//go:build jagoreview

package security_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

func TestReviewGroups(t *testing.T) {
	const name = "pilot-review-groups"
	dir := os.Getenv("REVIEW_DATA")
	for _, line := range bootLines {
		t.Run(line.boot, func(t *testing.T) {
			f, err := sectest.Load(filepath.Join(dir, "fixtures", "boot-"+line.boot, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			db, err := sectest.StartDatabase(ctx, dir, "pilot")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			ds, err := jdbc.NewDataSource(jdbctest.Env{"spring.datasource.url": db.JDBCURL(), "spring.datasource.username": db.User, "spring.datasource.password": db.Password})
			if err != nil {
				t.Fatal(err)
			}
			defer ds.Close()
			configurations[name] = configuration{chains: func(w *world) []sfc {
				w.config.AuthenticationManagerBuilder().JdbcAuthentication().DataSource(ds).
					UsersByUsernameQuery("SELECT login, secret, active, locked, expired, stale FROM accounts WHERE login = ?").
					AuthoritiesByUsernameQuery("SELECT login, authority FROM direct_grants WHERE login = ?").
					GroupAuthoritiesByUsername("SELECT t.id, t.name, t.authority FROM teams t JOIN team_members m ON m.team_id = t.id WHERE m.login = ?")
				h := w.config.HttpSecurity()
				h.Csrf(csrfOff).AuthorizeHttpRequests(func(r *az) {
					r.RequestMatchers([]string{"/error"}).PermitAll().RequestMatchers([]string{"/api/catalogue"}).HasAuthority("CATALOGUE").AnyRequest().Authenticated()
				}).HttpBasic(func(*security.HttpBasicConfigurer) {})
				return []sfc{h.Build()}
			}}
			defer delete(configurations, name)
			app, err := buildConfiguration(name, line, db)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(app)
			defer server.Close()
			list, err := sectest.ReadList(filepath.Join(dir, "requests", name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := sectest.RunWith(server.Listener.Addr().String(), list.For(line.major), db.Hooks())
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(f.Exchange) {
				t.Fatal("exchange count differs")
			}
			if err := sectest.Save(filepath.Join(os.Getenv("REVIEW_GO_RECORDS"), name+"-"+line.boot+".json"), &sectest.File{Exchange: got}); err != nil {
				t.Fatal(err)
			}
			for i, w := range f.Exchange {
				g := got[i]
				if !reflect.DeepEqual(w.Request, g.Request) || w.Response.Status != g.Response.Status || !reflect.DeepEqual(comparableHeaders(w.Response.Headers), comparableHeaders(g.Response.Headers)) || !bytes.Equal(w.Response.Body, g.Response.Body) || !reflect.DeepEqual(w.SQL, g.SQL) {
					t.Errorf("%s: Spring %d Go %d, SQL equal %t", w.Request.ID, w.Response.Status, g.Response.Status, reflect.DeepEqual(w.SQL, g.SQL))
				}
			}
		})
	}
}
