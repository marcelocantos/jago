// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/marcelocantos/jago/oracle/internal/pgwire"
)

// TestInducedFailures checks each trigger against a real server: what the
// application sees, what the database keeps, and what the record says.
func TestInducedFailures(t *testing.T) {
	addr := startPostgres(t)
	createDB(t, addr, "induce")
	ctx := context.Background()
	direct, err := pgx.Connect(ctx, dsn(addr, "induce"))
	if err != nil {
		t.Fatal(err)
	}
	defer direct.Close(ctx)
	count := func(id int) int {
		var n int
		if err := direct.QueryRow(ctx, "SELECT count(*) FROM probe WHERE id = $1", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	p, err := pgwire.Listen("127.0.0.1:0", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	url := dsn(fmt.Sprintf("127.0.0.1:%d", p.Addr().Port), "induce")
	insert := func(id int) error {
		c, err := pgx.Connect(ctx, url)
		if err != nil {
			return err
		}
		defer c.Close(ctx)
		tx, err := c.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO probe (id) VALUES ($1)", int32(id)); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	outcomeOf := func(id int) string {
		snap := p.Snapshot()
		for _, st := range snap.Statements {
			if len(st.Params) == 1 && string(st.Params[0].Data) != "" && st.SQL == "INSERT INTO probe (id) VALUES ($1)" {
				// Binary int4.
				if b := st.Params[0].Data; len(b) == 4 && int(b[3]) == id {
					for _, tx := range snap.Txs {
						if tx.ID == st.Tx {
							return tx.Outcome
						}
					}
				}
			}
		}
		return "not recorded"
	}

	// Dropped before the commit reaches the database.
	trig := pgwire.NewTrigger(pgwire.Trigger{Moment: pgwire.BeforeCommit, Action: pgwire.ActionDrop, Table: "probe"})
	p.Arm(trig)
	if err := insert(1); err == nil {
		t.Error("drop-before-commit: the commit reported success")
	}
	if n := count(1); n != 0 {
		t.Errorf("drop-before-commit: row persisted (%d)", n)
	}
	if o := outcomeOf(1); o != pgwire.OutcomeDisconnected {
		t.Errorf("drop-before-commit: outcome %s", o)
	}

	// Committed, acknowledgement lost.
	p.Arm(pgwire.NewTrigger(pgwire.Trigger{Moment: pgwire.BeforeCommit, Action: pgwire.ActionDropAck}))
	if err := insert(2); err == nil {
		t.Error("drop-commit-ack: the commit reported success")
	}
	if n := count(2); n != 1 {
		t.Errorf("drop-commit-ack: row not persisted (%d)", n)
	}
	if o := outcomeOf(2); o != pgwire.OutcomeCommit {
		t.Errorf("drop-commit-ack: outcome %s", o)
	}

	// Held at the commit: a peer sees nothing until release.
	hold := pgwire.NewTrigger(pgwire.Trigger{Moment: pgwire.BeforeCommit, Action: pgwire.ActionHold})
	p.Arm(hold)
	done := make(chan error, 1)
	go func() { done <- insert(3) }()
	select {
	case <-hold.Fired():
	case <-time.After(10 * time.Second):
		t.Fatal("hold never fired")
	}
	if n := count(3); n != 0 {
		t.Errorf("held commit visible before release (%d)", n)
	}
	select {
	case err := <-done:
		t.Fatalf("held transaction finished early: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	hold.Release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := count(3); n != 1 {
		t.Errorf("released commit not visible (%d)", n)
	}

	// After the end of a rolled-back transaction.
	seen := make(chan string, 1)
	p.Arm(pgwire.NewTrigger(pgwire.Trigger{Moment: pgwire.AfterEnd, Action: pgwire.ActionCall, Table: "probe",
		Call: func(_ context.Context, outcome string) { seen <- fmt.Sprintf("%s rows=%d", outcome, count(4)) }}))
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := c.Begin(ctx)
	if _, err := tx.Exec(ctx, "INSERT INTO probe (id) VALUES ($1)", int32(4)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	c.Close(ctx)
	select {
	case got := <-seen:
		if got != "rollback rows=0" {
			t.Errorf("after-end observation: %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("after-end trigger never fired")
	}
	// Every observation armed for one moment runs, in the order armed,
	// while the commit waits (the fixture's transfer-ok has two at its
	// commit; the second never ran when only the first trigger fired).
	var order []string
	for _, name := range []string{"first", "second", "third"} {
		name := name
		p.Arm(pgwire.NewTrigger(pgwire.Trigger{Moment: pgwire.BeforeCommit, Action: pgwire.ActionCall, Table: "probe",
			Call: func(context.Context, string) { order = append(order, fmt.Sprintf("%s rows=%d", name, count(5))) }}))
	}
	if err := insert(5); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(order); got != "[first rows=0 second rows=0 third rows=0]" {
		t.Errorf("observations at one moment: %s", got)
	}
	for _, a := range p.Snapshot().Anomalies {
		t.Errorf("anomaly: %+v", a)
	}
}
