// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/web"
)

// TestForeignConverterWithoutUpstream: an application whose converters
// include ones this pack does not model starts; a request one of them may
// serve is, with no upstream, refused by name for that request (501), and
// the request it cannot serve is answered as Spring answers it.
func TestForeignConverterWithoutUpstream(t *testing.T) {
	for _, line := range []string{"3.5", "4.0"} {
		t.Run("boot-"+line, func(t *testing.T) {
			a := build(t, filepath.Join("testdata/fixtures", "boot-"+line, "converters"), nil)
			server := httptest.NewUnstartedServer(a.app)
			server.Listener = web.Listen(server.Listener)
			server.Start()
			defer server.Close()
			get := func(accept string) (int, string, string) {
				req, _ := http.NewRequest("GET", server.URL+"/rv/conv/person", nil)
				if accept != "" {
					req.Header.Set("Accept", accept)
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				return resp.StatusCode, resp.Header.Get(web.NotConvertedHeader), string(b)
			}
			for _, accept := range []string{"", "*/*", "application/yaml", "application/xml", "application/json, application/yaml"} {
				status, header, body := get(accept)
				if status != 501 || header == "" || !strings.Contains(body, "message converter") {
					t.Errorf("Accept %q: got %d %q %q; want a named 501 for the converter", accept, status, header, body)
				}
			}
			if status, header, body := get("application/json"); status != 200 || header != "" || !strings.Contains(body, `"name":"Ada"`) {
				t.Errorf("Accept application/json: got %d %q %q; want Spring's JSON", status, header, body)
			}
		})
	}
}

// TestConverterPlanNeedsTheInventory: a dump without the converter list is
// refused; one with unmodelled converters yields a plan that marks them.
func TestConverterPlanNeedsTheInventory(t *testing.T) {
	if _, err := (&web.MVCDump{}).ConverterPlan(); err == nil {
		t.Error("a dump without the inventory should be refused")
	}
	mvc, err := web.LoadMVCDump("testdata/fixtures/boot-3.5/converters/witness-mvc.json")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := mvc.ConverterPlan()
	if err != nil {
		t.Fatal(err)
	}
	foreign := map[string]bool{}
	for _, c := range plan {
		if !c.Modelled {
			foreign[c.Class[strings.LastIndex(c.Class, ".")+1:]] = true
		}
	}
	if len(foreign) != 2 || !foreign["Jaxb2RootElementHttpMessageConverter"] {
		t.Errorf("unmodelled converters in the plan: %v, want the YAML and the JAXB one", foreign)
	}
	// The older check still refuses them, for a generator that does not use the plan.
	if err := mvc.ConverterRefusal(); err == nil {
		t.Error("ConverterRefusal should name an unmodelled converter")
	}
}
