// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
)

// The pack reproduces the libraries of the service it replaces, and
// two generations of them differ in a few observable ways. Each
// difference is tied to the library that causes it and held to the
// fixtures of both Boot lines (rt/jdbc/README.md, "Generations").
//
// Spring Framework 6.2 (Boot 3.5) and 7.1 (Boot 4.2):
//   - SimpleJdbcInsert: 7.1 refuses declared columns that include a
//     generated key column; 6.2 builds the statement and fails later.
//   - The message of a failed String to Character conversion has two
//     spaces before "has length" in 6.2 and one in 7.1.
//   - Hibernate's start (6.6 on Boot 3.5, 7.4 on Boot 4.2) asks the
//     schema twice on 6.6 and once on 7.4, and 7.4 also reads the
//     default isolation from pg_settings and SHOW. Both cache the
//     catalog on the one connection they borrow (DECISIONS D34).
//
// pgjdbc 42.7.11 and 42.7.14:
//   - where a long batch is cut into groups sent before a Sync.

// springMajor is the Spring Framework major version reproduced.
var springMajor = 6

// LibraryVersions names the versions of the libraries the replaced
// service runs on, as its build resolved them.
type LibraryVersions struct {
	// SpringFramework is the version of spring-jdbc, such as "6.2.19".
	SpringFramework string
	// PgJDBC is the version of the PostgreSQL driver, such as
	// "42.7.11".
	PgJDBC string
}

// UseLibraryVersions selects the generation to reproduce. It is called
// once at startup, before the data source is built; without it the
// pack reproduces Spring Framework 6.2 and pgjdbc 42.7.11. A version
// with no recorded fixtures is refused by name: the pack does not
// guess which generation an unmeasured release behaves like.
func UseLibraryVersions(v *LibraryVersions) error {
	var major int
	switch {
	case strings.HasPrefix(v.SpringFramework, "6.2."):
		major = 6
	case strings.HasPrefix(v.SpringFramework, "7.1."):
		major = 7
	default:
		return fmt.Errorf("rt/jdbc: Spring Framework %s has no recorded fixtures (recorded: 6.2.x, 7.1.x)", v.SpringFramework)
	}
	var driver pgwire.Driver
	switch v.PgJDBC {
	case "42.7.11":
		driver = pgwire.PgJDBC42_7_11
	case "42.7.14":
		driver = pgwire.PgJDBC42_7_14
	default:
		return fmt.Errorf("rt/jdbc: pgjdbc %s has no recorded fixtures (recorded: 42.7.11, 42.7.14)", v.PgJDBC)
	}
	springMajor = major
	pgwire.CurrentDriver = driver
	return nil
}
