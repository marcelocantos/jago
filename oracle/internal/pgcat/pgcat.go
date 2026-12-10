// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package pgcat answers pgval's catalogue questions (what is type N?)
// from a database connection of the oracle's own.
package pgcat

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/marcelocantos/jago/oracle/internal/pgval"
)

// Catalog caches type descriptions.
type Catalog struct {
	mu      sync.Mutex
	conn    *pgconn.PgConn
	cache   map[uint32]*pgval.TypeInfo
	Timeout time.Duration
}

// New wraps a connection the caller owns.
func New(conn *pgconn.PgConn) *Catalog {
	return &Catalog{conn: conn, cache: map[uint32]*pgval.TypeInfo{}, Timeout: 10 * time.Second}
}

func (c *Catalog) rows(sql string, args ...string) ([][]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.Timeout)
	defer cancel()
	vals := make([][]byte, len(args))
	for i, a := range args {
		vals[i] = []byte(a)
	}
	rr := c.conn.ExecParams(ctx, sql, vals, nil, nil, nil)
	var out [][]string
	for rr.NextRow() {
		var row []string
		for _, v := range rr.Values() {
			row = append(row, string(v))
		}
		out = append(out, row)
	}
	_, err := rr.Close()
	return out, err
}

// Lookup describes a type.
func (c *Catalog) Lookup(oid uint32) (*pgval.TypeInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ti, ok := c.cache[oid]; ok {
		return ti, nil
	}
	id := strconv.FormatUint(uint64(oid), 10)
	rows, err := c.rows(`SELECT t.typname, t.typtype, t.typelem, t.typbasetype, t.typrelid, t.typcategory,
		coalesce((SELECT rngsubtype FROM pg_range WHERE rngtypid = t.oid), 0),
		coalesce((SELECT rngsubtype FROM pg_range WHERE rngmultitypid = t.oid), 0)
		FROM pg_type t WHERE t.oid = $1::oid`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("no type with oid %d", oid)
	}
	r := rows[0]
	u := func(s string) uint32 { n, _ := strconv.ParseUint(s, 10, 32); return uint32(n) }
	ti := &pgval.TypeInfo{OID: oid, Name: r[0], Kind: r[1][0], Base: u(r[3])}
	if r[5] == "A" {
		ti.Elem = u(r[2])
	}
	switch ti.Kind {
	case 'r':
		ti.Sub = u(r[6])
	case 'm':
		ti.Sub = u(r[7])
	case 'c':
		fields, err := c.rows(`SELECT atttypid FROM pg_attribute WHERE attrelid = $1::oid
			AND attnum > 0 AND NOT attisdropped ORDER BY attnum`, r[4])
		if err != nil {
			return nil, err
		}
		for _, f := range fields {
			ti.Fields = append(ti.Fields, u(f[0]))
		}
	}
	c.cache[oid] = ti
	return ti, nil
}
