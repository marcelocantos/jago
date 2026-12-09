// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"reflect"
	"testing"
)

// The statement texts below are pgjdbc's, as the PostgreSQL server
// logged them in the recorded fixtures (rt/jdbc/testdata/fixtures):
// each case names the fixture step it was taken from.
func TestParseJDBC(t *testing.T) {
	for _, c := range []struct {
		name       string
		sql        string
		withParams bool
		returning  []string
		want       []string
	}{
		{"update-args/insert", "INSERT INTO account (id, owner, balance, active, note) VALUES (?, ?, ?, ?, ?)", true, nil,
			[]string{"INSERT INTO account (id, owner, balance, active, note) VALUES ($1, $2, $3, $4, $5)"}},
		{"update-static/trailing-semicolon", "UPDATE account SET note = 'semi' WHERE id = 2;", false, nil,
			[]string{"UPDATE account SET note = 'semi' WHERE id = 2"}},
		{"update-static/question-mark-in-literal", "UPDATE account SET note = 'why?' WHERE id = ?", true, nil,
			[]string{"UPDATE account SET note = 'why?' WHERE id = $1"}},
		{"update-static/comment-and-quotes", "UPDATE account SET note = 'it''s -- not a comment' /* ? */ WHERE id = ? -- trailing ?", true, nil,
			[]string{"UPDATE account SET note = 'it''s -- not a comment' /* ? */ WHERE id = $1 -- trailing ?"}},
		{"execute/two-statements", "INSERT INTO scratch VALUES (1, 'a'); INSERT INTO scratch VALUES (2, 'b')", false, nil,
			[]string{"INSERT INTO scratch VALUES (1, 'a')", " INSERT INTO scratch VALUES (2, 'b')"}},
		{"generated-keys/return-generated-keys", "INSERT INTO entry (account_id, amount, memo) VALUES (?, ?, ?)", true, []string{"*"},
			[]string{"INSERT INTO entry (account_id, amount, memo) VALUES ($1, $2, $3)\nRETURNING *"}},
		{"generated-keys/two-column-names", "INSERT INTO entry (account_id, amount) VALUES (?, ?)", true, []string{"id", "created_at"},
			[]string{"INSERT INTO entry (account_id, amount) VALUES ($1, $2)\nRETURNING \"id\", \"created_at\""}},
		{"generated-keys/no-rows", "UPDATE audit SET what = 'x' WHERE id = ?", true, []string{"*"},
			[]string{"UPDATE audit SET what = 'x' WHERE id = $1\nRETURNING *"}},
		{"errors/raise", "DO $$ BEGIN RAISE EXCEPTION 'custom failure' USING ERRCODE = 'P0001'; END $$", false, nil,
			[]string{"DO $$ BEGIN RAISE EXCEPTION 'custom failure' USING ERRCODE = 'P0001'; END $$"}},
		{"named-parsing/jsonb-operator", "SELECT (c_jsonb -> 'k' ->> 0) || ? FROM typed WHERE id = ?", true, nil,
			[]string{"SELECT (c_jsonb -> 'k' ->> 0) || $1 FROM typed WHERE id = $2"}},
	} {
		var got []string
		for _, n := range ParseJDBC(c.sql, c.withParams, c.returning) {
			got = append(got, n.SQL)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// The literal pgjdbc prints for a failed batch entry, from the fixture
// jdbc/batch-update-failure.
func TestLiteral(t *testing.T) {
	n := ParseJDBC("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", true, nil)[0]
	got := n.Literal([]Param{{Literal: "('1'::int4)"}, {Literal: "('dup')"}, {Literal: "('2.00'::numeric)"}})
	want := "INSERT INTO account (id, owner, balance) VALUES (('1'::int4), ('dup'), ('2.00'::numeric))"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseURL(t *testing.T) {
	u, err := ParseURL("jdbc:postgresql://db.example:6543/app%20db?user=a&ApplicationName=my+svc")
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "db.example" || u.Port != 6543 || u.Database != "app db" || u.Props["ApplicationName"] != "my svc" {
		t.Errorf("parsed %+v", u)
	}
	if u, err = ParseURL("jdbc:postgresql:app"); err != nil || u.Host != "localhost" || u.Port != 5432 || u.Database != "app" {
		t.Errorf("short form: %+v %v", u, err)
	}
	if u, err = ParseURL("jdbc:postgresql://[::1]:5433/app"); err != nil || u.Host != "::1" || u.Port != 5433 {
		t.Errorf("IPv6: %+v %v", u, err)
	}
}
