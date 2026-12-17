// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jparead

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/jpa"
)

func TestDerivedMapping(t *testing.T) {
	r := jpa.Route{Controller: "demo/Search", Handler: "search", Path: "/lookup", Repository: "demo/Things",
		Call: "findByCodeOrderByLabelDesc(Ljava/lang/String;)Ljava/util/List;", Kind: "derived",
		Params: []jpa.Param{{Name: "q", Type: "java.lang.String"}}, Predicate: "code", Order: "label", Descending: true,
		Root: jpa.Entity{Table: "stock", Alias: "x", Columns: []jpa.Column{
			{Property: "id", Type: "java.lang.Integer", SQL: "inventory_no", JSON: "number"},
			{Property: "code", Type: "java.lang.String", SQL: "sku", JSON: "code"},
			{Property: "label", Type: "java.lang.String", SQL: "description", JSON: "title"},
		}}}
	plan, err := resolve(r)
	if err != nil {
		t.Fatal(err)
	}
	const root = "select x1_0.inventory_no,x1_0.sku,x1_0.description from stock x1_0 where x1_0.sku"
	if plan.Query != root+"=? order by x1_0.description desc" || plan.NullQuery != root+" is null order by x1_0.description desc" {
		t.Fatal(plan)
	}
	for _, spec := range []struct {
		bad    func(*jpa.Route)
		reason string
	}{
		{func(a *jpa.Route) { a.Kind = "write" }, "dispatch"},
		{func(a *jpa.Route) { a.Order = "other" }, "sort path"},
		{func(a *jpa.Route) { a.Predicate = "nested.code" }, "scalar predicate"},
		{func(a *jpa.Route) { a.Path = "/{id}" }, "fixed GET"},
		{func(a *jpa.Route) { a.Cache = "cache" }, "uncached"},
		{func(a *jpa.Route) { a.Size = true }, "collection access"},
		{func(a *jpa.Route) {
			a.Call = "findAll(Lorg/springframework/data/domain/Pageable;)Lorg/springframework/data/domain/Page;"
		}, "signature"},
	} {
		bad := r
		spec.bad(&bad)
		if _, err := resolve(bad); err == nil || !strings.Contains(err.Error(), spec.reason) {
			t.Errorf("want %q, got %v", spec.reason, err)
		}
	}
}

func TestServiceSequence(t *testing.T) {
	svc := &jpa.Service{ClassName: "demo/Lookup", Method: "count", Lookups: []int{1, 0}, Accesses: []int{0, 1}, MissingStatus: 404}
	arg := jpa.Param{Name: "a", Type: "java.lang.Integer", Required: true}
	other := arg
	other.Name = "b"
	entity := jpa.Entity{Table: "rows", Alias: "r", Columns: []jpa.Column{{Property: "id", Type: "java.lang.Integer", SQL: "id", JSON: "id"}}}
	r := jpa.Route{Controller: "demo/Search", Handler: "get", Path: "/read", Repository: "demo/Rows", Call: "findById(Ljava/lang/Object;)Ljava/util/Optional;", Kind: "id", Inside: true, Params: []jpa.Param{arg, other}, Service: svc, Root: entity, Relation: &jpa.Relation{Role: "demo.Row.links", Table: "links", Alias: "l", OwnerKey: "left_id", ElementKey: "right_id", Batch: 1, Lazy: true, Child: entity}}
	if _, err := resolve(r); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*jpa.Route){
		func(r *jpa.Route) { r.Inside = false },
		func(r *jpa.Route) { r.Service.Lookups = []int{0, 2} },
		func(r *jpa.Route) { r.Service.Accesses = []int{-1} },
		func(r *jpa.Route) { r.Service.MissingStatus = 0 },
		func(r *jpa.Route) { r.Params = []jpa.Param{arg, arg} },
		func(r *jpa.Route) { r.Relation.Batch = 4 },
	} {
		bad, service, link := r, *svc, *r.Relation
		bad.Service, bad.Relation = &service, &link
		mutate(&bad)
		if _, err := resolve(bad); err == nil {
			t.Errorf("accepted invalid service plan %+v %+v", bad, service)
		}
	}
}

func TestWitnessPredatingMVCDiscovery(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mapping.json")
	if err := os.WriteFile(file, []byte(`{"profile":"postgres","routes":{},"denied":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(nil, "unused.jar", file); err == nil || !strings.Contains(err.Error(), "regenerate") {
		t.Fatalf("expected a stale witness refusal, got %v", err)
	}
}

// A dotted literal is one segment to Spring's PathPattern, so it is a
// fixed path; dot segments are normalised away by Tomcat and never are.
func TestRoutePathDots(t *testing.T) {
	for path, want := range map[string]bool{
		"/vets.html": true, "/a/b.c.d": true, "/a/x-y_z": true,
		"/.": false, "/..": false, "/a/../b": false, "/a.": false, "/.a": false, "/a..b": false, "/a/": false, "/": false,
	} {
		if got := routePath(jpa.Route{Path: path}); got != want {
			t.Errorf("routePath(%q) = %v, want %v", path, got, want)
		}
	}
}
