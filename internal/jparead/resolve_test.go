// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jparead

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/jpa"
)

func TestDerivedMapping(t *testing.T) {
	r := jpa.Route{Controller: "demo/Search", Handler: "search", Path: "/lookup", Repository: "demo/Things",
		Call: "findByCodeOrderByLabelDesc(Ljava/lang/String;)Ljava/util/List;", Kind: "derived",
		Argument: "q", Predicate: "code", Order: "label", Descending: true,
		Root: jpa.Entity{Table: "stock", Alias: "x", Columns: []jpa.Column{
			{Property: "id", SQL: "inventory_no", JSON: "number"},
			{Property: "code", SQL: "sku", JSON: "code"},
			{Property: "label", SQL: "description", JSON: "title"},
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
