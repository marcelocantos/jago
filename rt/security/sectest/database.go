// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sectest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
)

// Database is the PostgreSQL the pilot configurations authenticate
// against: the JDBC pack's harness (PostgreSQL in Docker with its
// statement log on), with the pilot's users and roles tables.
type Database struct {
	*harness.Postgres
}

// StartDatabase starts PostgreSQL in a container labelled
// jago-security and loads testdata/pilot/schema.sql and data.sql from
// dir (rt/security/testdata).
func StartDatabase(ctx context.Context, dir string) (*Database, error) {
	harness.ExtraLabels = []string{"jago-security"}
	pg, err := harness.StartPostgres(ctx)
	if err != nil {
		return nil, err
	}
	db := &Database{pg}
	conn, err := pg.Connect(ctx, "jago-security-setup")
	if err != nil {
		db.Close()
		return nil, err
	}
	defer conn.Close(ctx)
	for _, name := range []string{"schema.sql", "data.sql"} {
		sql, err := os.ReadFile(filepath.Join(dir, "pilot", name))
		if err != nil {
			db.Close()
			return nil, err
		}
		if _, err := conn.Exec(ctx, string(sql)).ReadAll(); err != nil {
			db.Close()
			return nil, fmt.Errorf("pilot/%s: %w", name, err)
		}
	}
	return db, nil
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
