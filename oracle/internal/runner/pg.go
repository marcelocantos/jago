// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/marcelocantos/jago/oracle/internal/deps"
	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgcat"
	"github.com/marcelocantos/jago/oracle/internal/pgval"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// templateDB is the database every case database is copied from.
const templateDB = "jago_template"

// pgServer is the PostgreSQL container of a run.
type pgServer struct {
	c          *deps.Container
	addr       string
	user       string
	password   string
	startLimit time.Duration
}

func connString(addr, user, password, db string) string {
	host, port, _ := strings.Cut(addr, ":")
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=5",
		host, port, user, password, db)
}

func (s *pgServer) connect(ctx context.Context, db string) (*pgconn.PgConn, error) {
	return pgconn.Connect(ctx, connString(s.addr, s.user, s.password, db))
}

func startPostgres(ctx context.Context, runID string, pg *suite.Postgres, s *suite.Suite) (_ *pgServer, err error) {
	limit := time.Duration(s.Timeouts.DatabaseStart)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	defer func() {
		if err != nil && ctx.Err() != nil {
			err = fmt.Errorf("PostgreSQL startup (timeouts.databaseStart %s): %w", limit, ctx.Err())
		}
	}()
	c, err := deps.Run(ctx, &deps.RunArgs{
		RunID: runID,
		Image: pg.Image,
		Env: map[string]string{
			"POSTGRES_USER":     pg.User,
			"POSTGRES_PASSWORD": pg.Password,
			"POSTGRES_DB":       "postgres",
		},
		Ports:   []string{"5432/tcp"},
		ShmSize: "256m",
		// Durability against power loss is not under test, so fsync is
		// off; full_page_writes stays on so a crashed backend's recovery
		// cannot meet a torn page.
		Cmd: []string{"postgres", "-c", "fsync=off", "-c", "synchronous_commit=off",
			"-c", "max_connections=200", "-c", "shared_buffers=64MB",
			"-c", "log_min_messages=warning", "-c", "log_connections=off"},
	})
	if err != nil {
		return nil, err
	}
	srv := &pgServer{c: c, user: pg.User, password: pg.Password}
	srv.addr, err = c.HostPort(ctx, "5432/tcp")
	if err != nil {
		return srv, err
	}
	// The image runs a temporary server (socket only) to initialise,
	// then the real one; wait for the real one to accept a login.
	srv.startLimit = limit
	conn, err := srv.waitAccepting(ctx, "postgres")
	if err != nil {
		return srv, err
	}
	defer conn.Close(ctx)
	if err := conn.Exec(ctx, "CREATE DATABASE "+templateDB).Close(); err != nil {
		return srv, err
	}
	tc, err := srv.connect(ctx, templateDB)
	if err != nil {
		return srv, err
	}
	defer tc.Close(ctx)
	for _, f := range pg.Init {
		b, err := os.ReadFile(s.Path(f))
		if err != nil {
			return srv, err
		}
		if _, err := tc.Exec(ctx, string(b)).ReadAll(); err != nil {
			return srv, fmt.Errorf("init %s: %w", f, err)
		}
	}
	return srv, nil
}

// waitAccepting connects, waiting up to the database start bound while
// the server starts or recovers from a crash.
func (s *pgServer) waitAccepting(ctx context.Context, db string) (*pgconn.PgConn, error) {
	wctx, cancel := context.WithTimeout(ctx, s.startLimit)
	defer cancel()
	for {
		conn, err := s.connect(wctx, db)
		if err == nil {
			return conn, nil
		}
		if wctx.Err() != nil {
			return nil, fmt.Errorf("PostgreSQL did not accept connections (timeouts.databaseStart %s): %w", s.startLimit, wctx.Err())
		}
		waitContext(wctx, 200*time.Millisecond)
	}
}

// failure wraps a database error with the server's recent log, so a
// crash says what crashed.
func (s *pgServer) failure(what string, err error) error {
	return fmt.Errorf("%s: %w\n--- PostgreSQL log ---\n%s", what, err, s.c.LogsTail(context.Background(), 40))
}

// createCaseDB copies the template and runs the case's setup SQL.
func (s *pgServer) createCaseDB(ctx context.Context, name string, setup []string) error {
	conn, err := s.waitAccepting(ctx, "postgres")
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if err := conn.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, templateDB)).Close(); err != nil {
		return s.failure("creating the case database", err)
	}
	if len(setup) == 0 {
		return nil
	}
	cc, err := s.connect(ctx, name)
	if err != nil {
		return err
	}
	defer cc.Close(ctx)
	for _, q := range setup {
		if _, err := cc.Exec(ctx, q).ReadAll(); err != nil {
			return fmt.Errorf("setup %q: %w", q, err)
		}
	}
	return nil
}

// direct is the oracle's own connection to a case database, for peer
// observations, the state dump and describing statements. Calls are
// serialised.
type direct struct {
	mu      sync.Mutex
	conn    *pgconn.PgConn
	desc    map[string][]uint32
	catConn *pgconn.PgConn
	cat     *pgcat.Catalog
}

func (d *direct) close() {
	if d.conn != nil {
		d.conn.Close(context.Background())
	}
	if d.catConn != nil {
		d.catConn.Close(context.Background())
	}
}

// query runs sql with text parameters (types inferred by the server) and
// returns canonical columns and rows.
func (d *direct) query(ctx context.Context, sql string, params []any) ([]string, [][]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	vals := make([][]byte, len(params))
	for i, p := range params {
		if p == nil {
			continue
		}
		vals[i] = []byte(fmt.Sprint(p))
	}
	rr := d.conn.ExecParams(ctx, sql, vals, make([]uint32, len(params)), nil, nil)
	var rows [][]string
	for rr.NextRow() {
		fds := rr.FieldDescriptions()
		raw := rr.Values()
		row := make([]string, len(raw))
		for i, v := range raw {
			c, err := pgval.Decode(d.cat, fds[i].DataTypeOID, fds[i].Format, v, v == nil)
			if err != nil {
				rr.Close()
				return nil, nil, fmt.Errorf("column %s: %w", fds[i].Name, err)
			}
			row[i] = c
		}
		rows = append(rows, row)
	}
	fds := rr.FieldDescriptions()
	if _, err := rr.Close(); err != nil {
		return nil, nil, err
	}
	cols := make([]string, len(fds))
	for i, f := range fds {
		cols[i] = f.Name
	}
	return cols, rows, nil
}

// describe asks the server for the parameter types of a statement whose
// driver did not declare them.
func (d *direct) describe(ctx context.Context, sql string, declared []uint32) []uint32 {
	key := fmt.Sprint(declared) + "\x00" + sql
	d.mu.Lock()
	defer d.mu.Unlock()
	if v, ok := d.desc[key]; ok {
		return v
	}
	sd, err := d.conn.Prepare(ctx, "", sql, declared)
	var out []uint32
	if err == nil {
		out = sd.ParamOIDs
	}
	d.desc[key] = out
	return out
}

// dumpState reads every base table of the public schema in primary-key
// order.
func (d *direct) dumpState(ctx context.Context) (map[string]*model.Table, error) {
	_, tables, err := d.query(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`, nil)
	if err != nil {
		return nil, err
	}
	out := map[string]*model.Table{}
	for _, t := range tables {
		name := strings.TrimPrefix(t[0], "text:")
		_, pkRows, err := d.query(ctx, `SELECT a.attname FROM pg_index i
			JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
			WHERE i.indrelid = $1::regclass AND i.indisprimary
			ORDER BY array_position(i.indkey, a.attnum)`, []any{quoteIdent(name)})
		if err != nil {
			return nil, err
		}
		var pk []string
		for _, r := range pkRows {
			pk = append(pk, strings.TrimPrefix(r[0], "text:"))
		}
		order := "ORDER BY 1"
		if len(pk) > 0 {
			q := make([]string, len(pk))
			for i, c := range pk {
				q[i] = quoteIdent(c)
			}
			order = "ORDER BY " + strings.Join(q, ", ")
		}
		cols, rows, err := d.query(ctx, fmt.Sprintf("SELECT * FROM %s %s", quoteIdent(name), order), nil)
		if err != nil {
			return nil, err
		}
		if len(pk) == 0 {
			// No key: order by every column so the dump is stable.
			cols, rows, err = d.query(ctx, fmt.Sprintf("SELECT * FROM %s ORDER BY %s", quoteIdent(name), allColumns(len(cols))), nil)
			if err != nil {
				return nil, err
			}
		}
		tb := &model.Table{Columns: cols, PrimaryKey: pk, Rows: []map[string]string{}}
		for _, r := range rows {
			m := map[string]string{}
			for i, c := range cols {
				m[c] = r[i]
			}
			tb.Rows = append(tb.Rows, m)
		}
		out[name] = tb
	}
	return out, nil
}

func allColumns(n int) string {
	if n == 0 {
		return "1"
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprint(i + 1)
	}
	return strings.Join(parts, ", ")
}

func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
