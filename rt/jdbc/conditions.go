// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strings"

	"github.com/marcelocantos/jago/rt/wiring"
)

// The condition classes that guard Spring Boot's JDBC
// auto-configuration and are not plain annotations. Their class-path
// half is fixed by what this pack is: HikariCP and the PostgreSQL
// driver are present, and no embedded database is.

// PooledDataSourceCondition is
// DataSourceAutoConfiguration.PooledDataSourceCondition: either
// spring.datasource.type is set, or a supported connection pool is on
// the class path. HikariCP is, so it always matches.
func PooledDataSourceCondition(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
	return true, nil
}

// EmbeddedDatabaseCondition is
// DataSourceAutoConfiguration.EmbeddedDatabaseCondition: no
// spring.datasource.url, no pooled data source available, and an
// embedded database on the class path. A pooled data source is always
// available here, so it never matches; the URL check is kept because
// Boot makes it first.
func EmbeddedDatabaseCondition(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
	if url, ok := ctx.Env.Get("spring.datasource.url"); ok && strings.TrimSpace(url) != "" {
		return false, nil
	}
	if pooled, err := PooledDataSourceCondition(ctx, g); err != nil || pooled {
		return false, err
	}
	return false, nil
}

// SqlInitializationModeCondition is
// SqlInitializationAutoConfiguration.SqlInitializationModeCondition:
// it matches unless spring.sql.init.mode is "never".
func SqlInitializationModeCondition(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
	mode, ok := ctx.Env.Get("spring.sql.init.mode")
	return !(ok && strings.EqualFold(strings.TrimSpace(mode), "never")), nil
}
