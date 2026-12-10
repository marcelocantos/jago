// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// SqlInitializer stands for the bean Spring Boot creates to run SQL
// scripts against the DataSource at start-up
// (SqlDataSourceScriptDatabaseInitializer on Boot 3,
// ApplicationDataSourceScriptDatabaseInitializer on Boot 4). Beans
// annotated @DependsOnDatabaseInitialization are created after it.
//
// Running scripts is not implemented. Boot runs them when
// spring.sql.init.mode is "always", and, with the default "embedded",
// only against an embedded database, which a PostgreSQL DataSource is
// not; so under every mode but "always" the bean does nothing, here as
// in Boot. NewSqlInitializer refuses "always" by name. Measured on the
// pilot jar: testdata/conditions/boot-4.2-pilot-init-*.json.
type SqlInitializer struct {
	java.Object
	mode string
}

// sqlInitKeys is what the pack knows below spring.sql.init. The keys
// other than mode say which scripts to run and how; they change
// nothing while no script runs.
var sqlInitKeys = &keyTable{
	prefix:      "spring.sql.init",
	implemented: []string{"mode"},
	noEffect: []string{"schema-locations", "data-locations", "platform", "username", "password",
		"continue-on-error", "separator", "encoding"},
}

// NewSqlInitializer builds the bean from spring.sql.init.*. An unknown
// key below that prefix, an unknown mode and the mode "always" are
// errors naming the key.
func NewSqlInitializer(ds *DataSource, env Properties) (*SqlInitializer, error) {
	conf, err := sqlInitKeys.bind(env)
	if err != nil {
		return nil, err
	}
	mode := "embedded"
	if v, ok := conf.get("mode"); ok && strings.TrimSpace(v) != "" {
		// Boot binds the DatabaseInitializationMode enum relaxedly.
		mode = uniform(strings.TrimSpace(v))
	}
	switch mode {
	case "never", "embedded":
	case "always":
		return nil, fmtError("spring.sql.init.mode=always: running SQL initialisation scripts is not implemented; " +
			"start the service with spring.sql.init.mode=never against an initialised database")
	default:
		v, _ := conf.get("mode")
		return nil, fmtError("spring.sql.init.mode=%s is not one of always, embedded, never", v)
	}
	s := &SqlInitializer{mode: mode}
	s.SetSelf(s)
	return s, nil
}

// Mode is the bound spring.sql.init.mode: "never" or "embedded".
func (s *SqlInitializer) Mode() string { return s.mode }
