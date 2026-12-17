// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
)

func TestRootRedirectMatchesTomcat(t *testing.T) {
	var rec struct {
		Redirect struct {
			ContextPath string `json:"contextPath"`
			Status      int    `json:"status"`
			Location    string `json:"location"`
			Bound       string `json:"bound"`
		} `json:"redirect"`
	}
	data, err := os.ReadFile("../jdbc/testdata/t29record/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Redirect.Bound != "127.0.0.1" {
		t.Fatalf("recording was not bound to 127.0.0.1: %+v", rec.Redirect)
	}
	if got := ServletContextPath("/petclinic/"); got != rec.Redirect.ContextPath {
		t.Fatalf("context path %q, Tomcat stored %q", got, rec.Redirect.ContextPath)
	}
	rel := true
	app := &App{cfg: Config{Boot: "4.2", RelativeRedirects: &rel}, boot4: true}
	c := &Ctx{orig: &http.Request{ProtoMajor: 1, ProtoMinor: 1}}
	w := &ServletResponse{
		app: app, header: http.Header{}, status: 200,
		req: &ServletRequest{c: c},
	}
	w.SendRedirect(rec.Redirect.ContextPath + "/swagger-ui/index.html")
	loc := w.header.Get("Location")
	if w.status != rec.Redirect.Status || loc != rec.Redirect.Location {
		t.Fatalf("status %d location %q, Tomcat %d %q", w.status, loc, rec.Redirect.Status, rec.Redirect.Location)
	}
	// A redirect to the wrong status is not the one Tomcat sent.
	if !redirectStatusFault(301, rec.Redirect.Status) {
		t.Fatal("a wrong redirect status was not caught")
	}
	if redirectStatusFault(rec.Redirect.Status, rec.Redirect.Status) {
		t.Fatal("the recorded status was reported as a fault")
	}
	if !redirectLocationFault("/elsewhere", rec.Redirect.Location) {
		t.Fatal("a redirect to the wrong location was not caught")
	}
}

func redirectStatusFault(got, recorded int) bool { return got != recorded }

func redirectLocationFault(got, recorded string) bool { return got != recorded }
