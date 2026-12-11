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
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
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
			for _, accept := range []string{"", "*/*", "application/yaml", "application/xml"} {
				status, header, body := get(accept)
				if status != 501 || header == "" || !strings.Contains(body, "message converter") {
					t.Errorf("Accept %q: got %d %q %q; want a named 501 for the converter", accept, status, header, body)
				}
			}
			// Spring selects JSON for these (recorded in converters.json): the
			// YAML converter is consulted for the second type only if it has
			// the better quality, which it has not.
			for _, accept := range []string{"application/json", "application/json, application/yaml", "application/json;q=0.9, application/yaml;q=0.5"} {
				if status, header, body := get(accept); status != 200 || header != "" || !strings.Contains(body, `"name":"Ada"`) {
					t.Errorf("Accept %s: got %d %q %q; want Spring's JSON", accept, status, header, body)
				}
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

// TestForeignConverterFacts: the witness's per-type answers of an
// unmodelled converter narrow what is forwarded. Absent facts forward as
// before (TestForeignConverterWithoutUpstream); a converter that cannot
// write the handler's return type no longer makes the request its own;
// one that can, for media types that do not meet the Accept header, still
// does when no acceptable type is left (the 406 lists its types), but
// not when the Accept header asks for JSON.
func TestForeignConverterFacts(t *testing.T) {
	for _, line := range []string{"3.5", "4.2"} {
		t.Run("boot-"+line, func(t *testing.T) {
			dir := filepath.Join("testdata/fixtures", "boot-"+line, "converters")
			mvc, err := web.LoadMVCDump(filepath.Join(dir, "witness-mvc.json"))
			if err != nil {
				t.Fatal(err)
			}
			returns := ""
			for _, r := range mvc.Routes {
				if len(r.Paths) == 1 && r.Paths[0] == "/rv/conv/person" {
					returns = r.Returns
				}
			}
			if returns == "" {
				t.Fatal("no route /rv/conv/person in the dump")
			}
			for _, tc := range []struct {
				name    string
				fact    web.MVCConverterType
				accept  string
				foreign bool
			}{
				{"cannot write", web.MVCConverterType{}, "application/yaml", false},
				{"writes other types, yaml asked", web.MVCConverterType{Supported: true, MediaTypes: []string{"application/x-none"}}, "application/yaml", true},
				{"writes other types, json asked", web.MVCConverterType{Supported: true, MediaTypes: []string{"application/x-none"}}, "application/json", false},
				{"writes other types, any asked", web.MVCConverterType{Supported: true, MediaTypes: []string{"application/x-none"}}, "*/*", true},
				{"writes yaml", web.MVCConverterType{Supported: true, MediaTypes: []string{"application/yaml"}}, "application/yaml", true},
			} {
				a := build(t, dir, func(cfg *web.Config) {
					for i := range cfg.Converters {
						if !cfg.Converters[i].Modelled {
							// The answer and, on the error dispatch, Boot's error body.
							cfg.Converters[i].CanWrite = map[string]web.MVCConverterType{returns: tc.fact, web.TypeErrorBody: tc.fact}
						}
					}
				})
				server := httptest.NewServer(a.app)
				req, _ := http.NewRequest("GET", server.URL+"/rv/conv/person", nil)
				req.Header.Set("Accept", tc.accept)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				server.Close()
				if got := resp.Header.Get(web.NotConvertedHeader) != ""; got != tc.foreign {
					t.Errorf("%s: forwarded = %v (status %d), want %v", tc.name, got, resp.StatusCode, tc.foreign)
				}
			}
		})
	}
}
