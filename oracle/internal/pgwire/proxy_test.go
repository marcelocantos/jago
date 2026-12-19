// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/oracle/internal/deps"
	"github.com/marcelocantos/jago/oracle/internal/pgcat"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
)

const (
	pgUser     = "probe"
	pgPassword = "probe-password"
)

const schema = `CREATE TABLE probe (
	id int4 PRIMARY KEY, big int8, txt text, vc varchar(10), num numeric(12, 4),
	flag bool, ts timestamptz, lts timestamp, d date, u uuid, b bytea, f float8)`

// startPostgres starts a labelled PostgreSQL container for one test.
func startPostgres(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		if testing.Short() {
			t.Skip("docker not available (-short)")
		}
		t.Fatalf("this test needs docker: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	runID := fmt.Sprintf("test-%d-%d", os.Getpid(), time.Now().UnixNano())
	c, err := deps.Run(ctx, &deps.RunArgs{
		RunID: runID, Image: "postgres:16", Ports: []string{"5432/tcp"},
		Env: map[string]string{"POSTGRES_USER": pgUser, "POSTGRES_PASSWORD": pgPassword, "POSTGRES_DB": "probe"},
		Cmd: []string{"postgres", "-c", "fsync=off"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Stop() })
	addr, err := c.HostPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatal(err)
	}
	for {
		conn, err := pgconn.Connect(ctx, dsn(addr, "probe"))
		if err == nil {
			conn.Close(ctx)
			return addr
		}
		if ctx.Err() != nil {
			t.Fatalf("postgres did not start: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func dsn(addr, db string) string {
	return fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", pgUser, pgPassword, addr, db)
}

func createDB(t *testing.T, addr, name string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgconn.Connect(ctx, dsn(addr, "probe"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if err := conn.Exec(ctx, "CREATE DATABASE "+name).Close(); err != nil {
		t.Fatal(err)
	}
	c2, err := pgconn.Connect(ctx, dsn(addr, name))
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close(ctx)
	if err := c2.Exec(ctx, schema).Close(); err != nil {
		t.Fatal(err)
	}
}

// view is the driver-independent part of a proxy record: the
// transactions with their compared statements.
type view struct {
	Implicit   bool
	Outcome    string
	Isolation  string
	ReadOnly   bool
	Statements []string
}

func record(t *testing.T, p *pgwire.Proxy, addr, db string) []view {
	t.Helper()
	snap := p.Snapshot()
	for _, a := range snap.Anomalies {
		t.Errorf("anomaly: %+v", a)
	}
	ctx := context.Background()
	direct, err := pgconn.Connect(ctx, dsn(addr, db))
	if err != nil {
		t.Fatal(err)
	}
	defer direct.Close(ctx)
	catConn, err := pgconn.Connect(ctx, dsn(addr, db))
	if err != nil {
		t.Fatal(err)
	}
	defer catConn.Close(ctx)
	cat := pgcat.New(catConn)
	describe := func(sql string, declared []uint32) []uint32 {
		sd, err := direct.Prepare(ctx, "", sql, declared)
		if err != nil {
			return nil
		}
		return sd.ParamOIDs
	}
	bySeq := map[int]pgwire.Statement{}
	for _, st := range snap.Statements {
		bySeq[st.Seq] = st
	}
	var out []view
	for _, tx := range snap.Txs {
		v := view{Implicit: tx.Implicit, Outcome: tx.Outcome, Isolation: tx.Isolation, ReadOnly: tx.ReadOnly}
		for _, seq := range tx.Statements {
			st := bySeq[seq]
			k := pgwire.Classify(st.SQL, strings.Join(st.Tags, ""))
			if k == pgwire.KindTx || k == pgwire.KindHousekeeping {
				continue
			}
			canon, err := pgwire.CanonicalParams(&st, describe, cat)
			if err != nil {
				t.Errorf("statement %d: %v", st.Seq, err)
			}
			params, _ := json.Marshal(canon)
			res := strings.Join(st.Tags, ";")
			if st.ErrCode != "" {
				res = "error " + st.ErrCode
			}
			if st.Skipped {
				res = "skipped"
			}
			v.Statements = append(v.Statements, fmt.Sprintf("%s | %s | %s | %s", k, pgwire.Normalize(st.SQL), params, res))
		}
		if len(v.Statements) > 0 {
			out = append(out, v)
		}
	}
	return out
}

func numeric(t *testing.T, s string) pgtype.Numeric {
	var n pgtype.Numeric
	if err := n.Scan(s); err != nil {
		t.Fatal(err)
	}
	return n
}

func uuid(t *testing.T, s string) pgtype.UUID {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		t.Fatal(err)
	}
	return u
}

// runPgx is JdbcProbe.java written against pgx.
func runPgx(t *testing.T, url string) {
	ctx := context.Background()
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const insert = "INSERT INTO probe (id, big, txt, vc, num, flag, ts, lts, d, u, b, f) " +
		"VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)"

	// 1.
	tx, err := c.Begin(ctx)
	must(err)
	_, err = tx.Exec(ctx, insert, int32(1), int64(9000000000), "héllo", "v", numeric(t, "123.4500"), true,
		time.Date(2026, 12, 10, 10, 0, 0, 123456000, time.FixedZone("", 11*3600)),
		time.Date(2026, 12, 10, 10, 0, 0, 500000000, time.UTC),
		time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		uuid(t, "5c03e3c3-2321-4351-94aa-04a66f59ff5e"), []byte{1, 2, 3}, 1.5)
	must(err)
	_, err = tx.Exec(ctx, "UPDATE probe SET num = $1 WHERE id = $2", numeric(t, "-0.5"), int32(1))
	must(err)
	rows, err := tx.Query(ctx, "SELECT id, num FROM probe WHERE id = $1 FOR UPDATE", int32(1))
	must(err)
	rows.Close()
	must(rows.Err())
	must(tx.Commit(ctx))

	// 2.
	tx, err = c.Begin(ctx)
	must(err)
	_, err = tx.Exec(ctx, "INSERT INTO probe (id, txt) VALUES ($1, $2)", int32(2), "gone")
	must(err)
	must(tx.Rollback(ctx))

	// 3.
	tx, err = c.Begin(ctx)
	must(err)
	if _, err = tx.Exec(ctx, "INSERT INTO probe (id, txt) VALUES ($1, $2)", int32(1), "duplicate"); err == nil {
		t.Fatal("duplicate insert succeeded")
	}
	must(tx.Rollback(ctx))

	// 4.
	tx, err = c.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	must(err)
	_, err = tx.Exec(ctx, "UPDATE probe SET txt = $1 WHERE id = $2", "serial", int32(1))
	must(err)
	must(tx.Commit(ctx))

	// 5.
	for i := 10; i < 17; i++ {
		var txt any
		if i != 10 {
			txt = fmt.Sprintf("row %d", i)
		}
		_, err = c.Exec(ctx, "INSERT INTO probe (id, txt, num, u) VALUES ($1, $2, $3, $4)", int32(i), txt,
			numeric(t, fmt.Sprintf("%d.%d", i/10, i%10)), uuid(t, fmt.Sprintf("00000000-0000-4000-8000-0000000000%d", i)))
		must(err)
	}

	// 6.
	tx, err = c.Begin(ctx)
	must(err)
	b := &pgx.Batch{}
	for i := 20; i < 23; i++ {
		b.Queue("INSERT INTO probe (id, txt) VALUES ($1, $2)", int32(i), fmt.Sprintf("batch %d", i))
	}
	must(tx.SendBatch(ctx, b).Close())
	must(tx.Commit(ctx))

	// 7.
	tx, err = c.Begin(ctx)
	must(err)
	var n int64
	must(tx.QueryRow(ctx, "SELECT count(*) FROM probe WHERE id >= $1", int32(10)).Scan(&n))
	_, err = tx.Exec(ctx, "DELETE FROM probe WHERE id = $1", int32(22))
	must(err)
	must(tx.Commit(ctx))
}

func javaPath() string {
	if h := os.Getenv("JAVA_HOME"); h != "" {
		return filepath.Join(h, "bin", "java")
	}
	if p, err := exec.LookPath("java"); err == nil {
		return p
	}
	if out, err := child.Command("/usr/libexec/java_home", "-v", "21").Output(); err == nil {
		return filepath.Join(strings.TrimSpace(string(out)), "bin", "java")
	}
	return ""
}

// TestSameRecordFromPgjdbcAndPgx runs one script through pgjdbc and
// through pgx, each via its own proxy into its own database, and requires
// the two records to be the same.
func TestSameRecordFromPgjdbcAndPgx(t *testing.T) {
	jars, _ := filepath.Glob("../../fixture/ledger/build/pgjdbc/postgresql-*.jar")
	java := javaPath()
	if len(jars) == 0 || java == "" {
		if testing.Short() {
			t.Skip("pgjdbc jar or java missing (-short)")
		}
		t.Fatalf("needs the pgjdbc jar (run `make oracle-fixture`) and Java 21 (found jar=%v java=%q)", jars, java)
	}
	addr := startPostgres(t)
	createDB(t, addr, "via_jdbc")
	createDB(t, addr, "via_pgx")

	pj, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("jdbc:postgresql://127.0.0.1:%d/via_jdbc", pj.Addr().Port)
	cmd := child.Command(java, "-cp", jars[0], "testdata/JdbcProbe.java", url, pgUser, pgPassword)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pgjdbc probe: %v\n%s", err, out)
	}
	pj.Close()

	px, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	runPgx(t, dsn(fmt.Sprintf("127.0.0.1:%d", px.Addr().Port), "via_pgx"))
	px.Close()

	jdbc := record(t, pj, addr, "via_jdbc")
	gox := record(t, px, addr, "via_pgx")
	if len(jdbc) == 0 {
		t.Fatal("pgjdbc record is empty")
	}
	a, _ := json.MarshalIndent(jdbc, "", "  ")
	b, _ := json.MarshalIndent(gox, "", "  ")
	if string(a) != string(b) {
		t.Errorf("records differ\npgjdbc:\n%s\npgx:\n%s", a, b)
	}
	// The script's shape, so an empty or truncated record cannot pass.
	wantOutcomes := []string{"commit", "rollback", "rollback", "commit"}
	for i, w := range wantOutcomes {
		if i >= len(jdbc) || jdbc[i].Outcome != w {
			t.Fatalf("transaction %d: want outcome %s, record %s", i+1, w, a)
		}
	}
	if jdbc[3].Isolation != "serializable" {
		t.Errorf("transaction 4 isolation %q, want serializable", jdbc[3].Isolation)
	}
	if got := len(jdbc); got != 4+7+2 {
		t.Errorf("want 13 transactions with compared statements, got %d", got)
	}
	t.Logf("pgjdbc and pgx records agree:\n%s", a)
}
