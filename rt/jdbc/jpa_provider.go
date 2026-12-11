// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"context"

	"github.com/marcelocantos/jago/rt/java"
)

// primeJpaProvider runs the statements Hibernate's start runs on the
// one pooled connection it borrows, then returns that connection to
// the pool with its catalog cached. A later SimpleJdbcInsert on that
// connection does not ask the catalog again; a connection the
// provider never borrowed still does. Recorded as
// txjpa/jpa-provider-start and txjpa/jpa-provider-start-pool.
//
// The pool's own first connection has already sent SHOW TRANSACTION
// ISOLATION LEVEL (HikariCP's checkDefaultIsolation, inside open).
// What follows is what the provider adds, in the order each line
// recorded. Hibernate 6.6 asks the schema twice and the catalog
// between version() and those asks. Hibernate 7.4 asks the schema
// once, then the catalog, then the default isolation from
// pg_settings and from SHOW. springMajor selects the line;
// UseLibraryVersions sets it.
func primeJpaProvider(ds *DataSource) {
	th := java.NewThread(context.Background(), "jpa-provider")
	con := ds.GetConnection(th)
	defer con.CloseOn(th)
	providerQuery(con, sqlKeywords)
	providerQuery(con, "select version()")
	if springMajor >= 7 {
		providerQuery(con, "select current_schema()")
		con.catalogName()
		providerQuery(con, "SELECT setting FROM pg_catalog.pg_settings WHERE name='default_transaction_isolation'")
		con.GetTransactionIsolation()
		return
	}
	con.catalogName()
	providerQuery(con, "select current_schema()")
	providerQuery(con, "select current_schema()")
}

// providerQuery is Statement.executeQuery: an unnamed one-shot, which
// does not enter the connection's statement cache.
func providerQuery(con *Connection, sql string) {
	st := con.CreateStatement()
	defer st.Close()
	st.ExecuteQuery(sql)
}

// CachedCatalog is the database name this physical connection has
// already asked the server for. It does not query: asking would cache
// a connection the caller is only inspecting.
func (c *Connection) CachedCatalog() (string, bool) {
	if c == nil || c.pc == nil {
		return "", false
	}
	return c.pc.Catalog()
}

// ParameterStatuses is the server parameters stored on this physical
// connection at connect.
func (c *Connection) ParameterStatuses() map[string]string {
	if c == nil || c.pc == nil {
		return nil
	}
	return c.pc.ParameterStatuses()
}

// StatementCacheSummary is the physical connection's statement cache,
// "none" when it is empty.
func (c *Connection) StatementCacheSummary() string {
	if c == nil || c.pc == nil {
		return "none"
	}
	return c.pc.StatementCacheSummary()
}
