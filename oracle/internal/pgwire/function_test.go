// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/marcelocantos/jago/oracle/internal/pgwire"
)

// TestFunctionCallIsAnAnomaly: the function-call protocol (pgjdbc's large
// objects, fastpath) carries values outside any statement, so the proxy
// cannot record them; it must say so, making the case an error, rather
// than pass them through unrecorded (D25).
func TestFunctionCallIsAnAnomaly(t *testing.T) {
	addr := startPostgres(t)
	createDB(t, addr, "fastpath")
	ctx := context.Background()
	p, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	c, err := pgx.Connect(ctx, dsn(fmt.Sprintf("127.0.0.1:%d", p.Addr().Port), "fastpath"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	var oid uint32
	if err := c.QueryRow(ctx, "SELECT 'pg_backend_pid'::regproc::oid").Scan(&oid); err != nil {
		t.Fatal(err)
	}
	fe := c.PgConn().Frontend()
	fe.Send(&pgproto3.FunctionCall{Function: oid, ResultFormatCode: 0})
	if err := fe.Flush(); err != nil {
		t.Fatal(err)
	}
	for {
		msg, err := fe.Receive()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := msg.(*pgproto3.ReadyForQuery); ok {
			break
		}
	}
	found := false
	for _, a := range p.Snapshot().Anomalies {
		if strings.Contains(a.Message, "function-call protocol") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a function call must be an anomaly: %+v", p.Snapshot().Anomalies)
	}
}
