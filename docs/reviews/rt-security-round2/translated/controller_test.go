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

func TestModelRequest(t *testing.T) {
	data := os.Getenv("REVIEW_DATA")
	line := "4.0"
	f, err := sectest.Load(filepath.Join(data, "fixtures", "boot-"+line, "review-model.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := security.UseVersion(f.Recorded["spring-security-web"]); err != nil {
		t.Fatal(err)
	}
	cfg, err := web.ConfigFromProperties(line, func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.JSON, err = json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Java = webjava.Java()
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	controller := New_ReviewController()
	app.Handle(&web.Route{Method: "public java.lang.String probe.ReviewController.summary()", Controller: &web.Controller{Class: "probe.ReviewController"}, Methods: []string{"GET"}, Paths: []string{"/api/review/model"}, Handler: func(c *web.Ctx) { c.Text(controller.summary(c.Thread.(*java.Thread))) }})
	server := httptest.NewServer(app)
	defer server.Close()
	if len(f.Exchange) != 1 {
		t.Fatalf("expected one Spring recording, got %d", len(f.Exchange))
	}
	want := f.Exchange[0]
	out, err := sectest.Run(server.Listener.Addr().String(), []sectest.Request{want.Request})
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("REVIEW_GO_RECORDS"); dir != "" {
		if err := sectest.Save(filepath.Join(dir, "model-"+line+".json"), &sectest.File{Exchange: out}); err != nil {
			t.Fatal(err)
		}
	}
	got := out[0].Response
	if want.Response.Status != 200 || got.Status != want.Response.Status || !reflect.DeepEqual(got.Headers, want.Response.Headers) || !bytes.Equal(got.Body, want.Response.Body) {
		t.Fatalf("Spring %+v Go %+v", want.Response, got)
	}
	t.Logf("%d %s %s", got.Status, got.Headers, got.Body)
}
