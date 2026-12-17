// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jparead

import "testing"

func TestFindAll(t *testing.T) {
	m := Mapping{Root: "authors", RootID: "id", Fields: []string{"surname"}, Link: "credits", OwnerKey: "author", ElementKey: "book", Child: "books", ChildID: "isbn", ChildFields: []string{"title"}, Batch: 16, RootAlias: "a", RoleAlias: "b"}
	p, err := FindAll(m)
	if err != nil {
		t.Fatal(err)
	}
	const fetch = "select b1_0.author,b1_1.isbn,b1_1.title from credits b1_0 join books b1_1 on b1_1.isbn=b1_0.book where b1_0.author"
	if p.Root != "select a1_0.id,a1_0.surname from authors a1_0" || p.One != fetch+"=?" || p.Many != fetch+" = any (?)" {
		t.Fatal(p)
	}
	for _, change := range []func(*Mapping){
		func(m *Mapping) { m.Link = "" },
		func(m *Mapping) { m.Fields = []string{"a,b"} },
		func(m *Mapping) { m.ChildFields = []string{"category.name"} },
		func(m *Mapping) { m.Batch = 0 },
	} {
		invalid := m
		change(&invalid)
		if _, err := FindAll(invalid); err == nil {
			t.Errorf("accepted %+v", invalid)
		}
	}
}
