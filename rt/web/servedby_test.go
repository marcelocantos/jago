// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/web"
)

// TestHandlerHeaderIsOptIn: a converted handler names itself to the
// client only in an application started with Config.HandlerHeader. The
// header carries an internal method key and Spring sends none.
func TestHandlerHeaderIsOptIn(t *testing.T) {
	mapper, err := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{false, true} {
		app, err := web.New(&web.Config{JSON: mapper, HandlerHeader: on})
		if err != nil {
			t.Fatal(err)
		}
		app.Handle(&web.Route{Paths: []string{"/hello"}, Methods: []string{"GET"}, Method: "shop.Hello#hello()", Handler: func(c *web.Ctx) {
			c.ServedBy("shop.Hello#hello()")
		}})
		server := httptest.NewServer(app)
		resp, err := http.Get(server.URL + "/hello")
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		want := ""
		if on {
			want = "shop.Hello#hello()"
		}
		if got := resp.Header.Get(web.ServedByHeader); resp.StatusCode != 200 || got != want {
			t.Errorf("HandlerHeader %v: status %d, %s %q, want %q", on, resp.StatusCode, web.ServedByHeader, got, want)
		}
	}
}
