// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sectest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
)

// Database is the PostgreSQL the database configurations authenticate
// against: the JDBC pack's harness (PostgreSQL in Docker with its
// statement log on), with the configuration's tables.
type Database struct {
	*harness.Postgres
	// dropName is the database this one made inside the shared server,
	// or "" when it owns a container of its own.
	dropName string
	onClose  []func()
}

// OnClose registers f to run when the database is closed, before it is
// dropped: a connection pool left open would reconnect to a database
// that is gone, and the failure would be logged into a later test's
// transcript.
func (db *Database) OnClose(f func()) { db.onClose = append(db.onClose, f) }

// One PostgreSQL container serves every database set a test process
// uses, one at a time. Starting a container is nearly all of what a
// database test costs (docker run, the image's initdb and restart, the
// wait for the real server: several seconds, and seven or more under
// load, a dozen times a run), and the tests that use it run one after
// another. Each use gets its own empty database inside the server, so
// what one test wrote cannot reach the next, and the statement log the
// transcripts are cut from has the same entries between the same marks
// as in a container of its own. A use that arrives while another still
// holds the server starts a container of its own, as before.
//
// Sharing is opt-in: a shared container outlives every Database that
// used it, so only a process that removes it at exit may share one. A
// process that has not called ShareServer (the fixture recorder, a
// test package without a TestMain that calls CloseShared) gets a
// container of its own for each database, which Close removes.
var shared struct {
	mu      sync.Mutex
	enabled bool
	pg      *harness.Postgres
	inUse   bool
	serial  int
}

// ShareServer lets this process's databases share one container. The
// caller must call CloseShared when it is done with them, as
// rt/security's TestMain does around m.Run.
func ShareServer() {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.enabled = true
}

// CloseShared removes the shared container and ends sharing: a database
// opened afterwards gets a container of its own. TestMain calls it when
// the run is over.
func CloseShared() {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.enabled = false
	if shared.pg != nil {
		shared.pg.Close()
		shared.pg = nil
	}
}

// DatabaseSet names the schema and data a configuration needs: the
// directory under rt/security/testdata holding schema.sql and data.sql
// ("pilot" for the pilot configurations, "adv-jdbc" for the reviewer's),
// or "" when the configuration has no database.
func DatabaseSet(profile string) string {
	switch {
	case strings.HasPrefix(profile, "pilot"):
		return "pilot"
	case profile == "adv-jdbc":
		return "adv-jdbc"
	}
	return ""
}

// StartDatabase starts PostgreSQL in a container labelled
// jago-security and loads <set>/schema.sql and data.sql from dir
// (rt/security/testdata).
func StartDatabase(ctx context.Context, dir, set string) (*Database, error) {
	harness.ExtraLabels = []string{"jago-security"}
	db, err := openDatabase(ctx)
	if err != nil {
		return nil, err
	}
	pg := db.Postgres
	conn, err := pg.Connect(ctx, "jago-security-setup")
	if err != nil {
		db.Close()
		return nil, err
	}
	defer conn.Close(ctx)
	for _, name := range []string{"schema.sql", "data.sql"} {
		sql, err := os.ReadFile(filepath.Join(dir, set, name))
		if err != nil {
			db.Close()
			return nil, err
		}
		if _, err := conn.Exec(ctx, string(sql)).ReadAll(); err != nil {
			db.Close()
			return nil, fmt.Errorf("%s/%s: %w", set, name, err)
		}
	}
	return db, nil
}

// openDatabase is an empty database: in the shared server when this
// process shares one and it is free, otherwise in a container of its
// own.
func openDatabase(ctx context.Context) (*Database, error) {
	shared.mu.Lock()
	if !shared.enabled || shared.inUse {
		shared.mu.Unlock()
		pg, err := harness.StartPostgres(ctx)
		if err != nil {
			return nil, err
		}
		return &Database{Postgres: pg}, nil
	}
	shared.inUse = true
	defer shared.mu.Unlock()
	release := func() { shared.inUse = false }
	if shared.pg == nil {
		pg, err := harness.StartPostgres(ctx)
		if err != nil {
			release()
			return nil, err
		}
		shared.pg = pg
	}
	pg := shared.pg
	setup, err := pg.Connect(ctx, "jago-security-setup")
	if err != nil {
		release()
		return nil, err
	}
	defer setup.Close(ctx)
	shared.serial++
	name := fmt.Sprintf("jago_security_%d", shared.serial)
	if _, err := setup.Exec(ctx, "CREATE DATABASE "+name).ReadAll(); err != nil {
		release()
		return nil, fmt.Errorf("create database %s: %w", name, err)
	}
	pg.Database = name
	return &Database{Postgres: pg, dropName: name}, nil
}

// Close ends this database's use of the server: its own container is
// removed, and a database in the shared server is dropped.
func (db *Database) Close() {
	for _, f := range db.onClose {
		f()
	}
	db.onClose = nil
	if db.dropName == "" {
		db.Postgres.Close()
		return
	}
	shared.mu.Lock()
	defer shared.mu.Unlock()
	pg := shared.pg
	pg.Database = "jago"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if conn, err := pg.Connect(ctx, "jago-security-setup"); err == nil {
		conn.Exec(ctx, "DROP DATABASE IF EXISTS "+db.dropName+" WITH (FORCE)").ReadAll()
		conn.Close(ctx)
	}
	db.dropName = ""
	shared.inUse = false
}

// Hooks capture, for each request, the statements the server logged
// while it ran.
func (db *Database) Hooks() *Hooks {
	return &Hooks{
		Before: func(*Request) error {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return db.Begin(ctx)
		},
		After: func(e *Exchange) error {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			transcript, err := db.End(ctx)
			if err != nil {
				return err
			}
			for _, entry := range transcript.Entries {
				if entry.Error != "" {
					return fmt.Errorf("the server logged an error: %s", entry.Error)
				}
				e.SQL = append(e.SQL, Statement{Conn: entry.Conn, SQL: entry.SQL, Parameters: entry.Parameters, Simple: entry.Simple})
			}
			return nil
		},
	}
}
