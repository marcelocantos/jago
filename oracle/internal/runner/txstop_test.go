// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/marcelocantos/jago/oracle/internal/deps"
	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

func TestTxWatchStopsWhileExtraTransactionIsBlocked(t *testing.T) {
	if testing.Short() {
		t.Skip("needs a live PostgreSQL server")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	runID := fmt.Sprintf("test-txwatch-%d-%d", os.Getpid(), time.Now().UnixNano())
	t.Cleanup(func() {
		if err := deps.RemoveRun(runID); err != nil {
			t.Error(err)
		}
	})
	s := &suite.Suite{}
	s.Timeouts.DatabaseStart = suite.Duration(30 * time.Second)
	pg, err := startPostgres(ctx, runID, &suite.Postgres{Image: "postgres:16", User: "probe", Password: "probe-password"}, s)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := pgwire.Listen("127.0.0.1:0", pg.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	direct, err := pg.connect(ctx, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	defer direct.Close(context.Background())
	exec := func(c *pgconn.PgConn, sql string) {
		t.Helper()
		if _, err := c.Exec(ctx, sql).ReadAll(); err != nil {
			t.Fatal(err)
		}
	}
	exec(direct, "CREATE TABLE accounts (id int PRIMARY KEY, balance int); INSERT INTO accounts VALUES (1, 100)")
	connect := func() *pgconn.PgConn {
		t.Helper()
		c, err := pgconn.Connect(ctx, connString(proxy.Addr().String(), pg.user, pg.password, "postgres"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close(context.Background()) })
		return c
	}
	outer, inner := connect(), connect()
	const read = "SELECT balance FROM accounts WHERE id = 1 FOR UPDATE"
	const write = "UPDATE accounts SET balance = 90 WHERE id = 1"
	ref := &model.Case{Steps: []model.StepInfo{{}},
		SQL: []model.Statement{{Seq: 1, SQL: read}, {Seq: 2, SQL: write}},
		Tx:  []model.Tx{{ID: 1, Statements: []int{1, 2}}}}
	r := &caseRun{c: &suite.Case{Name: "transfer"}, proxy: proxy,
		e: &env{args: &Args{Reference: map[string]*model.Case{"transfer": ref}}}}
	step := model.StepInfo{SeqStart: proxy.Seq()}
	exec(outer, "BEGIN")
	exec(outer, read)
	// A second BEGIN alone proves nothing. The pending UPDATE on that
	// connection is what establishes the extra transaction.
	exec(inner, "BEGIN")
	stepCtx, finish := r.watchTxStarts(ctx, step)
	defer func() {
		if finish != nil {
			finish()
		}
	}()
	if got := liveTxStarts(proxy.Snapshot(), step); len(got) != 1 || got["LOCK accounts"] != 1 {
		t.Fatalf("an empty transaction must not count: %v", got)
	}
	reqCtx, stop := context.WithTimeout(stepCtx, 4*time.Second)
	defer stop()
	// A real JDBC driver submits Parse, Bind, Describe and Execute
	// together. PostgreSQL can buffer their answers behind the lock.
	if _, err := inner.ExecParams(reqCtx, write, nil, nil, nil, nil).Close(); err == nil {
		t.Fatal("the outer transaction still holds the row lock")
	}
	proved := finish()
	finish = nil
	if !proved || reqCtx.Err() != context.Canceled {
		t.Fatalf("replay waited for the deadline instead of identifying the extra transaction: proved=%v, request=%v", proved, reqCtx.Err())
	}
}
