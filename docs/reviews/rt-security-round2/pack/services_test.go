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

	"github.com/marcelocantos/jago/rt/security/sectest"
)

func TestReviewServices(t *testing.T) {
	dir := os.Getenv("REVIEW_DATA")
	for _, line := range bootLines {
		for _, name := range []string{"adv-method", "adv-jdbc"} {
			t.Run(line.boot+"/"+name, func(t *testing.T) {
				f, err := sectest.Load(filepath.Join(dir, "fixtures", "boot-"+line.boot, name+".json"))
				if err != nil {
					t.Fatal(err)
				}
				list, err := sectest.ReadList(filepath.Join(dir, "requests", name+".txt"))
				if err != nil {
					t.Fatal(err)
				}
				var db *sectest.Database
				var hooks *sectest.Hooks
				if set := sectest.DatabaseSet(name); set != "" {
					ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
					defer cancel()
					db, err = sectest.StartDatabase(ctx, dir, set)
					if err != nil {
						t.Fatal(err)
					}
					defer db.Close()
					hooks = db.Hooks()
				}
				app, err := buildConfiguration(name, line, db)
				if err != nil {
					t.Fatal(err)
				}
				server := httptest.NewServer(app)
				defer server.Close()
				got, err := sectest.RunWith(server.Listener.Addr().String(), list.For(line.major), hooks)
				if err != nil {
					t.Fatal(err)
				}
				if len(f.Exchange) != len(got) {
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
}
