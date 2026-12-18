// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpawrite

import (
	"testing"

	"github.com/marcelocantos/jago/rt/jpa"
)

var items = jpa.Entity{ClassName: "sample/stock/Item", Table: "items", Alias: "i", Columns: []jpa.Column{
	{Property: "id", SQL: "id", JSON: "id", Type: "java.lang.Integer"},
	{Property: "name", SQL: "name", JSON: "name", Type: "java.lang.String"},
	{Property: "qty", SQL: "qty", JSON: "qty", Type: "java.lang.Long"},
}}

// The strings Hibernate 7.4 generated for the stock sample's Item, as
// its witness recorded them, and the loader the JVM sent.
func TestStatementsMatchHibernate(t *testing.T) {
	sel, insert, update, del, err := Statements(items)
	if err != nil {
		t.Fatal(err)
	}
	for got, want := range map[string]string{
		sel:    "select i1_0.id,i1_0.name,i1_0.qty from items i1_0 where i1_0.id=?",
		insert: "insert into items (name,qty) values (?,?)",
		update: "update items set name=?,qty=? where id=?",
		del:    "delete from items where id=?",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func write() jpa.Write {
	sel, insert, update, del, _ := Statements(items)
	_ = sel
	return jpa.Write{
		Method: "PATCH", Path: "/items/{id}", Entity: items,
		Mutations: jpa.Mutations{Insert: insert, Update: update, Delete: del},
		Params: []jpa.Param{{Name: "id", Type: "java.lang.Integer", Required: true, Path: true},
			{Name: "name", Type: "java.lang.String", Required: true}},
		Program: jpa.WriteProgram{Steps: []jpa.WriteStep{
			{Op: "find", Local: 0, Arg: 0, Result: -1},
			{Op: "set", Local: 0, Arg: -1, Property: "name", Value: &jpa.WriteValue{Kind: "arg", Index: 1}, Result: -1},
		}, Result: 0},
		ReturnsEntity: true,
		Failures:      map[string]int{"integrity": 409, "missing": 404},
	}
}

func TestCheck(t *testing.T) {
	w := write()
	if reason := check(&w, false); reason != "" || w.Update == "" {
		t.Fatalf("refused a valid write: %s", reason)
	}
	cases := map[string]func(w *jpa.Write) bool{
		"JPA writes are measured on Hibernate 7.4 only": func(*jpa.Write) bool { return true },
		"Hibernate's mutation SQL differs from the derivation": func(w *jpa.Write) bool {
			w.Mutations.Update = "update items set qty=?,name=? where id=?"
			return false
		},
		"identifier argument is not a required Integer": func(w *jpa.Write) bool {
			w.Params[0].Required = false
			return false
		},
		"argument type differs from name": func(w *jpa.Write) bool {
			w.Params[1].Type = "java.lang.Long"
			return false
		},
		"unhandled integrity failure": func(w *jpa.Write) bool {
			delete(w.Failures, "integrity")
			return false
		},
		"invalid program result": func(w *jpa.Write) bool {
			w.ReturnsEntity = false
			return false
		},
		"unsupported column \"Qty\"": func(w *jpa.Write) bool {
			w.Entity.Columns = append([]jpa.Column(nil), w.Entity.Columns...)
			w.Entity.Columns[2].SQL = "Qty"
			return false
		},
	}
	for want, mutate := range cases {
		w := write()
		w.Params = append([]jpa.Param(nil), w.Params...)
		w.Failures = map[string]int{"integrity": 409, "missing": 404}
		legacy := mutate(&w)
		if got := check(&w, legacy); got != want {
			t.Errorf("want refusal %q, got %q", want, got)
		}
	}
}
