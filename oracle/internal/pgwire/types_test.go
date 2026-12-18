// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/oracle/internal/pgcat"
	"github.com/marcelocantos/jago/oracle/internal/pgval"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
)

const typesSchema = `
CREATE TYPE mood AS ENUM ('happy', 'sad');
CREATE TYPE pair AS (n int4, s text);
CREATE DOMAIN posint AS int4 CHECK (VALUE > 0);
CREATE TABLE kinds (
	id int4 PRIMARY KEY,
	c_interval interval, c_tstz timestamptz, c_ts timestamp, c_date date, c_time time, c_timetz timetz,
	c_num numeric, c_float float8, c_money money, c_bit bit(3), c_varbit varbit,
	c_inet inet, c_cidr cidr, c_mac macaddr, c_mac8 macaddr8,
	c_mood mood, c_pair pair, c_posint posint, c_json json, c_jsonb jsonb, c_char char(3), c_bytea bytea,
	c_int4arr int4[], c_textarr text[], c_numarr numeric[], c_uuidarr uuid[], c_int2d int4[][], c_moodarr mood[],
	c_int4range int4range, c_numrange numrange, c_tstzrange tstzrange, c_daterange daterange,
	c_int8range int8range, c_multi int4multirange)`

// runPgxTypes is TypesProbe.java written against pgx.
func runPgxTypes(t *testing.T, url string) {
	ctx := context.Background()
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	id := 0
	one := func(column string, v any) {
		t.Helper()
		id++
		if _, err := c.Exec(ctx, "INSERT INTO kinds (id, "+column+") VALUES ($1, $2)", int32(id), v); err != nil {
			t.Fatalf("%s: %v", column, err)
		}
	}
	i4 := func(n int32) pgtype.Int4 { return pgtype.Int4{Int32: n, Valid: true} }
	date := func(s string) pgtype.Date {
		d, _ := time.Parse("2006-01-02", s)
		return pgtype.Date{Time: d, Valid: true}
	}
	tstz := func(s string) pgtype.Timestamptz {
		v, _ := time.Parse(time.RFC3339, s)
		return pgtype.Timestamptz{Time: v, Valid: true}
	}
	mac := func(s string) net.HardwareAddr { m, _ := net.ParseMAC(s); return m }

	one("c_interval", pgtype.Interval{Months: 14, Days: 3, Microseconds: 4 * 3600 * 1000000, Valid: true})
	one("c_interval", pgtype.Interval{Days: -1, Microseconds: 2*3600*1000000 + 3*60*1000000 + 500000, Valid: true})
	one("c_tstz", pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true})
	one("c_tstz", pgtype.Timestamptz{InfinityModifier: pgtype.NegativeInfinity, Valid: true})
	one("c_ts", pgtype.Timestamp{InfinityModifier: pgtype.Infinity, Valid: true})
	one("c_date", pgtype.Date{InfinityModifier: pgtype.NegativeInfinity, Valid: true})
	one("c_ts", time.Date(1969, 7, 20, 20, 17, 40, 123456000, time.UTC))
	one("c_ts", time.Date(1600, 3, 1, 0, 0, 0, 0, time.UTC))
	one("c_tstz", time.Date(1901, 12, 13, 20, 45, 52, 1000, time.UTC))
	one("c_date", time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC))
	one("c_time", pgtype.Time{Microseconds: 4*3600*1000000 + 5*60*1000000 + 6789000, Valid: true})
	one("c_timetz", "04:05:06+11")
	one("c_num", numeric(t, "123456789012345678901234567890.123456789"))
	one("c_num", numeric(t, "-0.000001"))
	one("c_num", numeric(t, "30.00"))
	one("c_float", math.Copysign(0, -1))
	one("c_float", math.NaN())
	one("c_money", "$1,234.56")
	one("c_bit", pgtype.Bits{Bytes: []byte{0xA0}, Len: 3, Valid: true})
	one("c_varbit", pgtype.Bits{Bytes: []byte{0xD2}, Len: 7, Valid: true})
	one("c_inet", netip.MustParsePrefix("192.168.0.1/24"))
	one("c_inet", netip.MustParsePrefix("::1/128"))
	one("c_cidr", netip.MustParsePrefix("10.0.0.0/8"))
	one("c_mac", mac("08:00:2b:01:02:03"))
	one("c_mac8", mac("08:00:2b:01:02:03:04:05"))
	one("c_mood", "happy")
	one("c_pair", `(1,"a b")`)
	one("c_posint", "7")
	one("c_json", json.RawMessage(`{"a":[true,null],"b":1}`))
	one("c_jsonb", map[string]any{"b": 1, "a": []any{true, nil}})
	one("c_char", "ab")
	one("c_bytea", []byte{0, 255, 0})
	one("c_int4arr", pgtype.Array[pgtype.Int4]{Elements: []pgtype.Int4{i4(1), {}, i4(3)},
		Dims: []pgtype.ArrayDimension{{Length: 3, LowerBound: 1}}, Valid: true})
	one("c_textarr", []*string{ptr(`h"i`), nil, ptr("a,b"), ptr("{x}")})
	one("c_numarr", []pgtype.Numeric{numeric(t, "1.50"), numeric(t, "-2")})
	one("c_uuidarr", []pgtype.UUID{uuid(t, "5c03e3c3-2321-4351-94aa-04a66f59ff5e")})
	one("c_int2d", [][]int32{{1, 2}, {3, 4}})
	one("c_moodarr", "{happy,sad}")
	one("c_int4range", pgtype.Range[pgtype.Int4]{Lower: i4(1), Upper: i4(4), LowerType: pgtype.Inclusive, UpperType: pgtype.Inclusive, Valid: true})
	one("c_int4range", pgtype.Range[pgtype.Int4]{Lower: i4(3), LowerType: pgtype.Inclusive, UpperType: pgtype.Unbounded, Valid: true})
	one("c_int4range", pgtype.Range[pgtype.Int4]{LowerType: pgtype.Empty, UpperType: pgtype.Empty, Valid: true})
	one("c_numrange", pgtype.Range[pgtype.Numeric]{Lower: numeric(t, "1.5"), Upper: numeric(t, "2.50"),
		LowerType: pgtype.Exclusive, UpperType: pgtype.Inclusive, Valid: true})
	one("c_tstzrange", pgtype.Range[pgtype.Timestamptz]{Lower: tstz("2026-12-10T10:00:00+11:00"), Upper: tstz("2026-12-11T00:00:00Z"),
		LowerType: pgtype.Inclusive, UpperType: pgtype.Exclusive, Valid: true})
	one("c_daterange", pgtype.Range[pgtype.Date]{Lower: date("2026-01-01"), Upper: date("2026-01-31"),
		LowerType: pgtype.Inclusive, UpperType: pgtype.Inclusive, Valid: true})
	one("c_int8range", pgtype.Range[pgtype.Int8]{Lower: pgtype.Int8{Int64: 0, Valid: true}, Upper: pgtype.Int8{Int64: 10, Valid: true},
		LowerType: pgtype.Exclusive, UpperType: pgtype.Exclusive, Valid: true})
	one("c_multi", pgtype.Multirange[pgtype.Range[pgtype.Int4]]{
		{Lower: i4(1), Upper: i4(3), LowerType: pgtype.Inclusive, UpperType: pgtype.Exclusive, Valid: true},
		{Lower: i4(5), Upper: i4(8), LowerType: pgtype.Inclusive, UpperType: pgtype.Exclusive, Valid: true},
	})

	tx, err := c.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, "SELECT id FROM kinds WHERE id <= $1 ORDER BY id", int32(40))
	if err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	c2, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close(ctx)
	if _, err := c2.Exec(ctx, "INSERT INTO kinds (id, c_char) VALUES (900, 'm1'); INSERT INTO kinds (id, c_char) VALUES (901, 'm2')"); err != nil {
		t.Fatal(err)
	}
}

func ptr(s string) *string { return &s }

// dumpKinds reads the table back in text, canonicalised: the state
// channel's path for these types.
func dumpKinds(t *testing.T, addr, db string) []string {
	t.Helper()
	ctx := context.Background()
	conn, err := pgconn.Connect(ctx, dsn(addr, db))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	catConn, err := pgconn.Connect(ctx, dsn(addr, db))
	if err != nil {
		t.Fatal(err)
	}
	defer catConn.Close(ctx)
	cat := pgcat.New(catConn)
	rr := conn.ExecParams(ctx, "SELECT * FROM kinds ORDER BY id", nil, nil, nil, nil)
	var out []string
	for rr.NextRow() {
		fds := rr.FieldDescriptions()
		var row []string
		for i, v := range rr.Values() {
			s, err := pgval.Decode(cat, fds[i].DataTypeOID, fds[i].Format, v, v == nil)
			if err != nil {
				t.Errorf("state dump: column %s: %v", fds[i].Name, err)
			}
			if v != nil {
				row = append(row, fds[i].Name+"="+s)
			}
		}
		out = append(out, strings.Join(row, " "))
	}
	if _, err := rr.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTypesAndShapesRecordTheSame runs every enumerated type and protocol
// shape through pgjdbc and through pgx and requires one record and one
// state dump.
func TestTypesAndShapesRecordTheSame(t *testing.T) {
	jars, _ := filepath.Glob("../../fixture/ledger/build/pgjdbc/postgresql-*.jar")
	java := javaPath()
	if len(jars) == 0 || java == "" {
		if testing.Short() {
			t.Skip("pgjdbc jar or java missing (-short)")
		}
		t.Fatalf("needs the pgjdbc jar (run `make oracle-fixture`) and Java 21 (found jar=%v java=%q)", jars, java)
	}
	addr := startPostgres(t)
	for _, db := range []string{"types_jdbc", "types_pgx"} {
		createDB(t, addr, db)
		ctx := context.Background()
		conn, err := pgconn.Connect(ctx, dsn(addr, db))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, typesSchema).ReadAll(); err != nil {
			t.Fatal(err)
		}
		conn.Close(ctx)
	}

	pj, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("jdbc:postgresql://127.0.0.1:%d/types_jdbc", pj.Addr().Port)
	cmd := child.Command(java, "-cp", jars[0], "testdata/TypesProbe.java", url, pgUser, pgPassword)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pgjdbc probe: %v\n%s", err, out)
	}
	pj.Close()

	px, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	runPgxTypes(t, dsn(fmt.Sprintf("127.0.0.1:%d", px.Addr().Port), "types_pgx"))
	px.Close()

	jdbc := record(t, pj, addr, "types_jdbc")
	gox := record(t, px, addr, "types_pgx")
	if len(jdbc) < 48 {
		t.Fatalf("pgjdbc record too short: %d transactions", len(jdbc))
	}
	for i := 0; i < len(jdbc) || i < len(gox); i++ {
		var a, b view
		if i < len(jdbc) {
			a = jdbc[i]
		}
		if i < len(gox) {
			b = gox[i]
		}
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		if string(x) != string(y) {
			t.Errorf("transaction %d differs\npgjdbc: %s\npgx:    %s", i+1, x, y)
		}
	}
	// The fetch-size read is one statement with the whole row count.
	found := false
	for _, v := range jdbc {
		for _, s := range v.Statements {
			if strings.Contains(s, "SELECT id FROM kinds") && strings.HasSuffix(s, "| SELECT 40") {
				found = true
			}
		}
	}
	if !found {
		t.Error("the fetch-size read is not one statement answering SELECT 40")
	}
	if testing.Verbose() {
		for _, v := range jdbc {
			for _, s := range v.Statements {
				t.Log(v.Outcome, s)
			}
		}
	}
	sa, sb := dumpKinds(t, addr, "types_jdbc"), dumpKinds(t, addr, "types_pgx")
	if testing.Verbose() {
		t.Log(strings.Join(sa, "\n"))
	}
	if strings.Join(sa, "\n") != strings.Join(sb, "\n") {
		t.Errorf("state dumps differ\npgjdbc:\n%s\npgx:\n%s", strings.Join(sa, "\n"), strings.Join(sb, "\n"))
	}
}
