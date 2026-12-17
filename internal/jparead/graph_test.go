// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jparead

import (
	"testing"

	"github.com/marcelocantos/jago/rt/jpa"
)

func clinicGraph() *jpa.Graph {
	text := func(p, c string) jpa.GraphAttr {
		return jpa.GraphAttr{Property: p, Column: c, Type: "java.lang.String"}
	}
	date := func(p, c string) jpa.GraphAttr {
		return jpa.GraphAttr{Property: p, Column: c, Type: "java.time.LocalDate"}
	}
	visit := jpa.GraphNode{ClassName: "x/Visit", Table: "visits", Alias: "v", ID: "id", Attrs: []jpa.GraphAttr{date("date", "visit_date"), text("description", "description")}}
	kind := &jpa.GraphNode{ClassName: "x/PetType", Table: "types", Alias: "t", ID: "id", Attrs: []jpa.GraphAttr{text("name", "name")}}
	pet := jpa.GraphNode{ClassName: "x/Pet", Table: "pets", Alias: "p", ID: "id",
		Attrs:  []jpa.GraphAttr{date("birthDate", "birth_date"), text("name", "name"), {Property: "type", Column: "type_id", Type: "x.PetType", Join: kind}},
		Plural: &jpa.GraphPlural{Property: "visits", Key: "pet_id", Order: "visit_date", Batch: 16, Element: visit}}
	return &jpa.Graph{Model: "owner", Param: "ownerId", Root: jpa.GraphNode{ClassName: "x/Owner", Table: "owners", Alias: "o", ID: "id",
		Attrs:  []jpa.GraphAttr{text("address", "address"), text("city", "city"), text("firstName", "first_name"), text("lastName", "last_name"), text("telephone", "telephone")},
		Plural: &jpa.GraphPlural{Property: "pets", Key: "owner_id", Order: "name", Batch: 16, Element: pet}}}
}

// The statements PetClinic's Hibernate 7.4.15 issues for findById.
func TestGraphSQL(t *testing.T) {
	root, one, many, err := graphSQL(clinicGraph())
	if err != nil {
		t.Fatal(err)
	}
	want := "select o1_0.id,o1_0.address,o1_0.city,o1_0.first_name,o1_0.last_name,o1_0.telephone,p1_0.owner_id,p1_0.id,p1_0.birth_date,p1_0.name,t1_0.id,t1_0.name from owners o1_0 left join pets p1_0 on o1_0.id=p1_0.owner_id left join types t1_0 on t1_0.id=p1_0.type_id where o1_0.id=? order by p1_0.name"
	if root != want {
		t.Errorf("root\n got %s\nwant %s", root, want)
	}
	visits := "select v1_0.pet_id,v1_0.id,v1_0.visit_date,v1_0.description from visits v1_0 where v1_0.pet_id"
	if one != visits+"=? order by v1_0.visit_date" || many != visits+" = any (?) order by v1_0.visit_date" {
		t.Errorf("batch\n%s\n%s", one, many)
	}
}

func TestGraphSQLRefusals(t *testing.T) {
	g := clinicGraph()
	g.Root.Plural.Element.Attrs[2].Join.Alias = "p"
	if _, _, _, err := graphSQL(g); err == nil {
		t.Error("repeated alias accepted")
	}
	g = clinicGraph()
	g.Root.Plural.Element.Plural.Element.Plural = &jpa.GraphPlural{Key: "k", Order: "o", Batch: 1}
	if _, _, _, err := graphSQL(g); err == nil {
		t.Error("third collection level accepted")
	}
	g = clinicGraph()
	g.Root.Plural.Order = "name desc"
	if _, _, _, err := graphSQL(g); err == nil {
		t.Error("unquoted order expression accepted")
	}
}
