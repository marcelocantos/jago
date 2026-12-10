//go:build jagoreview

package security_test

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/marcelocantos/jago/rt/security/sectest"
)

// Run beside the pack tests to reuse the Java configurations' Go counterparts.
func TestReviewVariations(t *testing.T) {
	dir := os.Getenv("REVIEW_DATA")
	for _, line := range bootLines {
		for _, name := range []string{"adv-headers", "adv-logout"} {
			t.Run(line.boot+"/"+name, func(t *testing.T) {
				f, err := sectest.Load(filepath.Join(dir, "fixtures", "boot-"+line.boot, name+".json"))
				if err != nil {
					t.Fatal(err)
				}
				list, err := sectest.ReadList(filepath.Join(dir, "requests", name+".txt"))
				if err != nil {
					t.Fatal(err)
				}
				app, err := buildConfiguration(name, line, nil)
				if err != nil {
					t.Fatal(err)
				}
				server := httptest.NewServer(app)
				defer server.Close()
				got, err := sectest.Run(server.Listener.Addr().String(), list.For(line.major))
				if err != nil {
					t.Fatal(err)
				}
				if out := os.Getenv("REVIEW_GO_RECORDS"); out != "" {
					if err := sectest.Save(filepath.Join(out, name+"-"+line.boot+".json"), &sectest.File{Exchange: got}); err != nil {
						t.Fatal(err)
					}
				}
				if len(got) != len(f.Exchange) {
					t.Fatal("request count differs")
				}
				for i, w := range f.Exchange {
					g := got[i]
					if !reflect.DeepEqual(g.Request, w.Request) || w.Response.Status != g.Response.Status || !bytes.Equal(w.Response.Body, g.Response.Body) || !reflect.DeepEqual(comparableHeaders(w.Response.Headers), comparableHeaders(g.Response.Headers)) {
						t.Errorf("%s Spring %+v Go %+v", w.Request.ID, w.Response, g.Response)
					}
				}
				t.Logf("%d comparisons", len(got))
			})
		}
	}
}
