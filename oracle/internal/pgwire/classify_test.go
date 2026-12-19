// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"os"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		sql, tag string
		want     Kind
	}{
		{"INSERT INTO t VALUES ($1)", "INSERT 0 1", KindWrite},
		{"update t set a = 1", "UPDATE 3", KindWrite},
		{"DELETE FROM t", "", KindWrite},
		{"WITH x AS (DELETE FROM t RETURNING *) SELECT * FROM x", "SELECT 2", KindWrite},
		{"SELECT * FROM t WHERE id = $1 FOR UPDATE", "SELECT 1", KindLock},
		{"select * from t for no key update", "SELECT 1", KindLock},
		{"SELECT * FROM t", "SELECT 4", KindRead},
		{"SELECT 'for update' FROM t", "SELECT 1", KindRead},
		{"BEGIN", "BEGIN", KindTx},
		{"begin isolation level serializable", "BEGIN", KindTx},
		{"COMMIT", "COMMIT", KindTx},
		{"SAVEPOINT s1", "SAVEPOINT", KindTx},
		{"SET extra_float_digits = 3", "SET", KindHousekeeping},
		{"SET SESSION CHARACTERISTICS AS TRANSACTION ISOLATION LEVEL SERIALIZABLE", "SET", KindHousekeeping},
		{"SET search_path TO tenant_a", "SET", KindSession},
		{"SET application_name.custom = 'app'", "SET", KindSession},
		{"SET TRANSACTION SNAPSHOT 'snapshot'", "SET", KindSession},
		{"DISCARD ALL", "DISCARD ALL", KindSession},
		{"SET TIME ZONE 'UTC'", "SET", KindSession},
		{"set local statement_timeout = 5000", "SET", KindSession},
		{"SET application_name = 'x'", "SET", KindHousekeeping},
		{"NOTIFY ch, 'x'", "NOTIFY", KindWrite},
		{"", "", KindHousekeeping},
		{"-- ping", "", KindHousekeeping},
		{"SELECT 1", "SELECT 1", KindHousekeeping},
		{"select typname from pg_catalog.pg_type where oid = $1", "SELECT 1", KindHousekeeping},
		{"CREATE TABLE x (a int)", "CREATE TABLE", KindDDL},
		{"CALL do_it()", "CALL", KindWrite},
	}
	for _, c := range append(cases, housekeepingControls...) {
		if got := Classify(c.sql, c.tag); got != c.want {
			t.Errorf("Classify(%q, %q) = %s, want %s", c.sql, c.tag, got, c.want)
		}
	}
}

// housekeepingControls hold D35's line between statements that cannot
// read or change the application's data (set aside) and every
// application read that resembles one (compared). The first block is
// what drivers send; the second, the near misses.
var housekeepingControls = []struct {
	sql, tag string
	want     Kind
}{
	{"select current_catalog", "SELECT 1", KindHousekeeping},
	{"SELECT CURRENT_CATALOG;", "SELECT 1", KindHousekeeping},
	{"select current_schema()", "SELECT 1", KindHousekeeping},
	{"SELECT current_schema", "SELECT 1", KindHousekeeping},
	{"select version()", "SELECT 1", KindHousekeeping},
	{"SHOW TRANSACTION ISOLATION LEVEL", "SHOW", KindHousekeeping},
	{"select current_setting('transaction_isolation')", "SELECT 1", KindHousekeeping},
	{"SELECT 1 AS ok", "SELECT 1", KindHousekeeping},
	{"SELECT n.nspname = ANY(current_schemas(true)), n.nspname, t.typname FROM pg_catalog.pg_type t JOIN pg_catalog.pg_namespace n ON t.typnamespace = n.oid WHERE t.oid = $1", "SELECT 1", KindHousekeeping},
	{"SELECT typinput='pg_catalog.array_in'::regproc as is_array, typtype, typname, pg_type.oid FROM pg_catalog.pg_type LEFT JOIN (select ns.oid as nspoid, ns.nspname, r.r from pg_namespace as ns join ( select s.r, (current_schemas(false))[s.r] as nspname from generate_series(1, array_upper(current_schemas(false), 1)) as s(r) ) as r using ( nspname ) ) as sp ON sp.nspoid = typnamespace WHERE typname = $1 ORDER BY sp.r, pg_type.oid DESC LIMIT 1", "SELECT 1", KindHousekeeping},
	{"select t.oid, t.typname from pg_type t left join pg_type base_type on t.typelem = base_type.oid where t.oid = any($1)", "SELECT 2", KindHousekeeping},
	{"WITH RECURSIVE sel(oid) AS (SELECT oid FROM pg_type WHERE oid = $1 UNION SELECT t.typelem FROM pg_type t JOIN sel ON sel.oid = t.oid) SELECT typname FROM pg_type JOIN sel USING (oid)", "SELECT 1", KindHousekeeping},
	{"select table_name from information_schema.tables where table_schema = 'public'", "SELECT 3", KindHousekeeping},

	{"SELECT count(*) FROM ONLY (accounts)", "SELECT 1", KindRead},
	{"WITH changed AS (UPDATE accounts SET balance = balance RETURNING id) SELECT count(*) FROM changed", "SELECT 1", KindWrite},
	{"SELECT app_fn() FROM pg_catalog.pg_class", "SELECT 1", KindRead},
	{"SELECT count(*) FROM (SELECT oid FROM pg_catalog.pg_class) c, accounts", "SELECT 1", KindRead},
	{"SELECT count(*) FROM pg_orders", "SELECT 1", KindRead},

	{"select current_catalog, balance from accounts", "SELECT 1", KindRead},
	{"select current_catalog from accounts", "SELECT 5", KindRead},
	{"select balance from accounts where tenant = current_setting('app.tenant')", "SELECT 1", KindRead},
	{"select a.*, version() from accounts a", "SELECT 5", KindRead},
	{"select * from accounts a join pg_catalog.pg_class c on c.relname = a.id", "SELECT 0", KindRead},
	{"select c.relname from pg_class c, accounts a", "SELECT 0", KindRead},
	{"WITH x AS (SELECT * FROM accounts) SELECT * FROM x", "SELECT 5", KindRead},
	{"select nextval('entries_id_seq')", "SELECT 1", KindRead},
	{"select nextval('s') from pg_class limit 1", "SELECT 1", KindRead},
	{"select set_config('search_path', 'x', false)", "SELECT 1", KindRead},
	{"select now()", "SELECT 1", KindRead},
	{"select count(*) from accounts", "SELECT 1", KindRead},
	{"select current_catalog || balance from accounts", "SELECT 1", KindRead},
	{"select (select balance from accounts where id = 'a1')", "SELECT 1", KindRead},
	{"select app_fn()", "SELECT 1", KindRead},
	{"select * into copy from pg_class", "SELECT 400", KindRead},
	{"INSERT INTO audit VALUES (version())", "INSERT 0 1", KindWrite},
	{"select * from pg_class for update", "SELECT 1", KindLock},
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"SELECT  a,\n\t b FROM t ;":           "SELECT a, b FROM t",
		"SELECT 'two  spaces'  FROM t":        "SELECT 'two  spaces' FROM t",
		"  INSERT INTO t\nVALUES ($1, $2);  ": "INSERT INTO t VALUES ($1, $2)",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsCommit(t *testing.T) {
	for s, want := range map[string]bool{"COMMIT": true, "commit;": true, "END": true, "commit work": true,
		"ROLLBACK": false, "COMMIT PREPARED 'x'": false} {
		if got := isCommit(s); got != want {
			t.Errorf("isCommit(%q) = %v", s, got)
		}
	}
}

func TestSplitStatements(t *testing.T) {
	cases := map[string][]string{
		"INSERT INTO t VALUES (1); INSERT INTO t VALUES (2)": {"INSERT INTO t VALUES (1)", "INSERT INTO t VALUES (2)"},
		"SELECT 'a;b'; SELECT 2;":                            {"SELECT 'a;b'", "SELECT 2"},
		"SELECT 'it''s;'":                                    {"SELECT 'it''s;'"},
		`SELECT E'\';'; SELECT 3`:                            {`SELECT E'\';'`, "SELECT 3"},
		`SELECT "a;b" FROM t`:                                {`SELECT "a;b" FROM t`},
		"DO $$ BEGIN PERFORM 1; END $$; SELECT 4":            {"DO $$ BEGIN PERFORM 1; END $$", "SELECT 4"},
		"DO $x$ ; $x$":                                       {"DO $x$ ; $x$"},
		"SELECT 1 -- ; trailing\n; SELECT 5":                 {"SELECT 1 -- ; trailing", "SELECT 5"},
		"/* a; /* nested; */ b; */ SELECT 6":                 {"/* a; /* nested; */ b; */ SELECT 6"},
		"SELECT $1; SELECT 7":                                {"SELECT $1", "SELECT 7"},
		" ; -- only a comment\n":                             nil,
		"":                                                   nil,
	}
	for in, want := range cases {
		got := SplitStatements(in)
		if len(got) != len(want) {
			t.Errorf("%q: %q, want %q", in, got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%q: %q, want %q", in, got, want)
			}
		}
	}
}

// TestDriverKeywordsQueryIsHousekeeping: pgjdbc's getSQLKeywords(), which
// Hibernate's start and a generated pool's start each send once per
// process (testdata holds the statement recorded from PetClinic REST on
// 17 December 2026; its SQL:2003 list includes "end-exec"). Only the
// literal array varies; whatever it holds cannot leave the quotes, so it
// cannot change what the statement reads. Anything outside the literal
// is compared.
func TestDriverKeywordsQueryIsHousekeeping(t *testing.T) {
	recorded, err := os.ReadFile("testdata/pgjdbc-sql-keywords.sql")
	if err != nil {
		t.Fatal(err)
	}
	const head = "select string_agg(word, ',') from pg_catalog.pg_get_keywords() where word <> ALL ("
	for _, c := range []struct {
		sql  string
		want Kind
	}{
		{string(recorded), KindHousekeeping},
		{head + "'{a,abs,end-exec,zone}'::text[])", KindHousekeeping},
		{head + "'{}'::text[])", KindHousekeeping},
		{head + "'{a}'::text[]) union select balance::text from accounts", KindRead},
		{head + "'{a}'::text[]) and word in (select owner from accounts)", KindRead},
		{head + "'{a}' || (select balance from accounts)::text || '{b}'::text[])", KindRead},
		{"select string_agg(balance::text, ',') from accounts where owner <> ALL ('{a}'::text[])", KindRead},
	} {
		if got := Classify(c.sql, "SELECT 1"); got != c.want {
			t.Errorf("Classify(%.120q…) = %s, want %s", c.sql, got, c.want)
		}
	}
}

// TestHousekeepingIsAnExactForm (D55): a statement is set aside only when
// it is, as PostgreSQL reads it, an empty query or one of the allowlisted
// forms. Comments and quoting are read by PostgreSQL's rules (-- to the
// end of the line whatever it holds, nested /* */, ” and E” strings,
// $tag$ bodies); a statement that hides behind a quote or a comment the
// classifier misreads is compared, as is anything batched after a driver
// question. The first two inputs are the 17 December review's.
func TestHousekeepingIsAnExactForm(t *testing.T) {
	compared := []string{
		"-- it's fine\ninsert into accounts(secret) values (1)",
		"-- it's fine\nselect secret from accounts",
		"-- it's fine\rselect secret from accounts",
		"/* it's */ select secret from accounts",
		"/* a /* it's */ b */ select secret from accounts",
		"/* a /* b */ */ insert into accounts(secret) values (1)",
		"-- $$\ninsert into accounts(secret) values (1)",
		"-- E'\\\ninsert into accounts(secret) values (1)",
		"/* \" */ select secret from accounts",
		"select current_catalog; -- it's fine\nselect secret from accounts",
		"select current_catalog; insert into accounts(secret) values (1)",
		"select current_catalog -- it's fine\n; select secret from accounts",
		"select 1; select secret from accounts",
		"/* unterminated",
		"/* a /* b */ still open",
		"set application_name = 'x', secret",
		"SET extra_float_digits = 3+4",
		"set extra_float_digits = 3 -- '\n, 4",
	}
	for _, sql := range compared {
		if got := Classify(sql, ""); got == KindHousekeeping {
			t.Errorf("Classify(%q) = housekeeping; it must be compared", sql)
		}
	}
	for _, sql := range []string{
		"-- it's fine\ninsert into accounts(secret) values (1)",
		"/* a /* b */ */ insert into accounts(secret) values (1)",
		"select current_catalog; insert into accounts(secret) values (1)",
	} {
		if got := Classify(sql, ""); got != KindWrite {
			t.Errorf("Classify(%q) = %s, want write", sql, got)
		}
	}
	for _, sql := range []string{
		"",
		" \t\n",
		"-- it's only a comment",
		"/* it's */ -- and \"another\"\n",
		"/* a /* select secret from accounts */ b */",
		"select current_catalog; select current_schema()",
		"SET application_name = 'PostgreSQL JDBC Driver'",
		"set extra_float_digits = 3",
		"SET extra_float_digits = -1",
		"SET DateStyle TO 'ISO, MDY'",
	} {
		if got := Classify(sql, ""); got != KindHousekeeping {
			t.Errorf("Classify(%q) = %s, want housekeeping", sql, got)
		}
	}
}

// TestSplitStatementsReadsLikePostgreSQL: a quote inside a comment opens
// nothing, and a comment marker inside a string closes nothing.
func TestSplitStatementsReadsLikePostgreSQL(t *testing.T) {
	cases := map[string][]string{
		"select current_catalog; -- it's fine\nselect secret from accounts": {"select current_catalog", "-- it's fine\nselect secret from accounts"},
		"select '--'; select 2":                       {"select '--'", "select 2"},
		"select '/*'; select 3":                       {"select '/*'", "select 3"},
		"select $a$ ' $a$; select 4":                  {"select $a$ ' $a$", "select 4"},
		"select x$a$; select 5":                       {"select x$a$", "select 5"},
		"SELECT 1$$;$$; SELECT 2":                     {"SELECT 1$$;$$", "SELECT 2"},
		"SELECT $1$q$;$q$; SELECT 2":                  {"SELECT $1$q$;$q$", "SELECT 2"},
		"SELECT x1$q$; SELECT 2":                      {"SELECT x1$q$", "SELECT 2"},
		`SELECT $E'\';'; SELECT 2`:                    {`SELECT $E'\';'`, "SELECT 2"},
		`SELECT x$E'\'; SELECT 2`:                     {`SELECT x$E'\'`, "SELECT 2"},
		`select "a""b;"; select 6`:                    {`select "a""b;"`, "select 6"},
		"select U&'d\\0061t;'; select 7":              {"select U&'d\\0061t;'", "select 7"},
		"select 1 -- ' ; \r; select 8":                {"select 1 -- ' ;", "select 8"},
		"-- it's\n/* \" */ select current_catalog; ;": {"-- it's\n/* \" */ select current_catalog"},
	}
	for in, want := range cases {
		got := SplitStatements(in)
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
