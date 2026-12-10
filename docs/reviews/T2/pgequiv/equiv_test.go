//go:build reviewoverlay

package pgwire_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/marcelocantos/jago/oracle/internal/pgwire"
)

// TestReviewEquivalenceGaps runs statements the shipped pgjdbc/pgx script
// does not cover and writes both records. A difference is a failure of the
// two drivers to produce one record for the same logical statement.
func TestReviewEquivalenceGaps(t *testing.T) {
	jars, _ := filepath.Glob("../../fixture/ledger/build/pgjdbc/postgresql-*.jar")
	java := javaPath()
	if len(jars) == 0 || java == "" {
		t.Fatalf("needs the pgjdbc jar and Java 21 (jar=%v java=%q)", jars, java)
	}
	probe := os.Getenv("JAGO_REVIEW_PROBE")
	if probe == "" {
		probe = "../../../docs/reviews/T2/pgequiv/ExtraProbe.java"
	}
	addr := startPostgres(t)
	createDB(t, addr, "eq_jdbc")
	createDB(t, addr, "eq_pgx")
	extra := `CREATE TABLE extra (
		id int4 PRIMARY KEY, big int8, txt text, vc varchar(40), num numeric,
		flag bool, ts timestamptz, lts timestamp, d date, u uuid, b bytea, f float8,
		ai int4[], at text[], iv interval, j jsonb)`
	for _, db := range []string{"eq_jdbc", "eq_pgx"} {
		execSQL(t, addr, db, extra)
	}

	pj, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("jdbc:postgresql://127.0.0.1:%d/eq_jdbc", pj.Addr().Port)
	cmd := exec.Command(java, "-cp", jars[0], probe, url, pgUser, pgPassword)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pgjdbc probe: %v\n%s", err, out)
	}
	pj.Close()

	px, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	runExtraPgx(t, dsn(fmt.Sprintf("127.0.0.1:%d", px.Addr().Port), "eq_pgx"))
	px.Close()

	jdbc := record(t, pj, addr, "eq_jdbc")
	gox := record(t, px, addr, "eq_pgx")
	a, _ := json.MarshalIndent(jdbc, "", "  ")
	b, _ := json.MarshalIndent(gox, "", "  ")
	outPath := os.Getenv("JAGO_REVIEW_OUT")
	if outPath == "" {
		outPath = "equiv-out.txt"
	}
	var diff strings.Builder
	fmt.Fprintf(&diff, "pgjdbc transactions %d, pgx transactions %d, equal %v\n", len(jdbc), len(gox), string(a) == string(b))
	if string(a) != string(b) {
		diff.WriteString("\n--- pgjdbc\n")
		diff.Write(a)
		diff.WriteString("\n--- pgx\n")
		diff.Write(b)
		diff.WriteString("\n")
		t.Errorf("records differ; wrote %s", outPath)
	} else {
		diff.WriteString("\n")
		diff.Write(a)
		diff.WriteString("\n")
	}
	if err := os.WriteFile(outPath, []byte(diff.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", outPath)
}

func execSQL(t *testing.T, addr, db, sql string) {
	t.Helper()
	ctx := context.Background()
	c, err := pgx.Connect(ctx, dsn(addr, db))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	if _, err := c.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
}

func runExtraPgx(t *testing.T, url string) {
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
	_, err = c.Exec(ctx, "INSERT INTO extra (id, big, txt, vc, num, flag, ts, lts, d, u, b, f, ai, at, iv, j) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)",
		int32(1), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, txt) VALUES ($1, $2)", int32(2), "héllo 😀 café — 中文 \\ ' \n")
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, num) VALUES ($1, $2)", int32(3), numeric(t, "100.00"))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, num) VALUES ($1, $2)", int32(4), numeric(t, "100"))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, num) VALUES ($1, $2)", int32(5), numeric(t, "NaN"))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, ts) VALUES ($1, $2)", int32(6),
		time.Date(2026, 12, 10, 1, 0, 0, 0, time.FixedZone("", 14*3600)))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, ts) VALUES ($1, $2)", int32(7),
		pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true})
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, lts) VALUES ($1, $2)", int32(8),
		time.Date(2026, 6, 15, 23, 30, 0, 250000000, time.UTC))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, lts) VALUES ($1, $2)", int32(9),
		pgtype.Timestamp{InfinityModifier: pgtype.Infinity, Valid: true})
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, d) VALUES ($1, $2)", int32(10),
		time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, d) VALUES ($1, $2)", int32(11),
		pgtype.Date{InfinityModifier: pgtype.Infinity, Valid: true})
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, u) VALUES ($1, $2)", int32(40), uuid(t, "6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, b, flag) VALUES ($1, $2, $3)", int32(12), []byte{}, false)
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, b, flag) VALUES ($1, $2, $3)", int32(13), []byte{0, 255, 0}, true)
	must(err)

	ints := pgtype.Array[pgtype.Int4]{
		Elements: []pgtype.Int4{{Int32: 1, Valid: true}, {}, {Int32: 3, Valid: true}},
		Dims:     []pgtype.ArrayDimension{{Length: 3, LowerBound: 1}},
		Valid:    true,
	}
	_, err = c.Exec(ctx, "INSERT INTO extra (id, ai) VALUES ($1, $2)", int32(15), ints)
	must(err)
	texts := pgtype.Array[pgtype.Text]{
		Elements: []pgtype.Text{{String: "héllo", Valid: true}, {}, {String: "😀", Valid: true}},
		Dims:     []pgtype.ArrayDimension{{Length: 3, LowerBound: 1}},
		Valid:    true,
	}
	_, err = c.Exec(ctx, "INSERT INTO extra (id, at) VALUES ($1, $2)", int32(16), texts)
	must(err)

	_, err = c.Exec(ctx, "INSERT INTO extra (id, iv) VALUES ($1, $2)", int32(17),
		pgtype.Interval{Months: 14, Days: 3, Microseconds: 4 * 3600 * 1000000, Valid: true})
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, j) VALUES ($1, $2)", int32(18),
		json.RawMessage(`{"a":1,"b":null}`))
	must(err)

	_, err = c.Exec(ctx, "INSERT INTO extra (id, f) VALUES ($1, $2)", int32(22), math.NaN())
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, f) VALUES ($1, $2)", int32(23), math.Inf(1))
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, f) VALUES ($1, $2)", int32(24), math.Inf(-1))
	must(err)

	_, err = c.Exec(ctx, "INSERT INTO extra (id, txt) VALUES ($1, $2)", int32(20), "first")
	must(err)
	_, err = c.Exec(ctx, "INSERT INTO extra (id, txt) VALUES ($1, $2)", int32(21), nil)
	must(err)

	tx, err := c.Begin(ctx)
	must(err)
	b := &pgx.Batch{}
	for i := 30; i < 33; i++ {
		b.Queue("INSERT INTO extra (id, txt) VALUES ($1, $2)", int32(i), fmt.Sprintf("batch %d", i))
	}
	must(tx.SendBatch(ctx, b).Close())
	must(tx.Commit(ctx))

	tx, err = c.Begin(ctx)
	must(err)
	_, err = tx.Exec(ctx, "DECLARE review_c CURSOR FOR SELECT id FROM extra ORDER BY id")
	must(err)
	rows, err := tx.Query(ctx, "FETCH 2 FROM review_c")
	must(err)
	rows.Close()
	must(rows.Err())
	rows, err = tx.Query(ctx, "FETCH 2 FROM review_c")
	must(err)
	rows.Close()
	must(rows.Err())
	_, err = tx.Exec(ctx, "CLOSE review_c")
	must(err)
	must(tx.Commit(ctx))

	tx, err = c.Begin(ctx)
	must(err)
	rows, err = tx.Query(ctx, "SELECT id FROM extra ORDER BY id")
	must(err)
	rows.Close()
	must(rows.Err())
	must(tx.Commit(ctx))

	cfg, err := pgx.ParseConfig(url)
	must(err)
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	c2, err := pgx.ConnectConfig(ctx, cfg)
	must(err)
	defer c2.Close(ctx)
	_, err = c2.Exec(ctx, "INSERT INTO extra (id, txt) VALUES (50, 'multi-a'); INSERT INTO extra (id, txt) VALUES (51, 'multi-b')")
	must(err)
}
