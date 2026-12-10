// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// These tests configure the packs through the real rt/config, as a
// generated service does: the keys come from an application.properties
// file and from environment variables, in the spellings Spring Boot's
// relaxed binding accepts. What each accepted key then does is held to
// fixtures recorded from Spring (jdbc/datasource-relaxed-keys,
// jdbc/review-datasource-pool-options, tx/review-default-timeout-manager);
// what is checked here is that every spelling reaches the pack and that
// nothing under the packs' prefixes is ignored silently.

func dsEnv(extra map[string]string) jdbctest.Env {
	e := jdbctest.Env{"spring.datasource.url": "jdbc:postgresql://localhost:5432/app", "spring.datasource.username": "app"}
	for k, v := range extra {
		if v == "<unset>" {
			delete(e, k)
		} else {
			e[k] = v
		}
	}
	return e
}

func expect(t *testing.T, name string, err error, wants string) {
	t.Helper()
	switch {
	case wants == "" && err != nil:
		t.Errorf("%s: refused: %v", name, err)
	case wants != "" && err == nil:
		t.Errorf("%s: accepted, want an error containing %q", name, wants)
	case wants != "" && !strings.Contains(err.Error(), wants):
		t.Errorf("%s: error %q does not contain %q", name, err, wants)
	}
}

func TestDataSourceKeys(t *testing.T) {
	for _, c := range []struct {
		name    string
		env     map[string]string
		environ []string
		wants   string // "" for accepted
	}{
		{name: "minimal"},
		// The spellings relaxed binding accepts, in a properties file.
		{name: "kebab", env: map[string]string{"spring.datasource.hikari.maximum-pool-size": "3"}},
		{name: "camel", env: map[string]string{"spring.datasource.hikari.maximumPoolSize": "3"}},
		{name: "snake", env: map[string]string{"spring.datasource.hikari.maximum_pool_size": "3"}},
		{name: "upper kebab", env: map[string]string{"spring.datasource.hikari.MAXIMUM-POOL-SIZE": "3"}},
		{name: "run together", env: map[string]string{"spring.datasource.hikari.maximumpoolsize": "3"}},
		{name: "camel driver", env: map[string]string{"spring.datasource.driverClassName": "org.postgresql.Driver"}},
		{name: "camel init sql", env: map[string]string{"spring.datasource.hikari.connectionInitSql": "SET work_mem = '8MB'"}},
		// And as environment variables.
		{name: "variable", environ: []string{"SPRING_DATASOURCE_HIKARI_MAXIMUM_POOL_SIZE=3"}},
		{name: "variable run together", environ: []string{"SPRING_DATASOURCE_HIKARI_MAXIMUMPOOLSIZE=3"}},
		{name: "variable url", env: map[string]string{"spring.datasource.url": "<unset>"},
			environ: []string{"SPRING_DATASOURCE_URL=jdbc:postgresql://localhost/app"}},
		{name: "variable no effect", environ: []string{"SPRING_DATASOURCE_HIKARI_MINIMUM_IDLE=2", "SPRING_DATASOURCE_HIKARI_MAX_LIFETIME=60000"}},
		// A relaxed spelling of a key that is refused is refused too.
		{name: "camel refused", env: map[string]string{"spring.datasource.hikari.connectionTestQuery": "SELECT 1"},
			wants: "spring.datasource.hikari.connection-test-query is not supported"},
		{name: "variable refused", environ: []string{"SPRING_DATASOURCE_JNDI_NAME=java:comp/env/jdbc/app"},
			wants: "spring.datasource.jndi-name is not supported"},
		{name: "variable unknown", environ: []string{"SPRING_DATASOURCE_HIKARI_BRAND_NEW_KNOB=1"},
			wants: "spring.datasource.hikari.brand.new.knob is not supported"},
		{name: "variable bad value", environ: []string{"SPRING_DATASOURCE_HIKARI_MAXIMUM_POOL_SIZE=many"}, wants: "is not a number"},

		{name: "no effect keys", env: map[string]string{"spring.datasource.hikari.minimum-idle": "1",
			"spring.datasource.hikari.max-lifetime": "60000", "spring.datasource.hikari.idleTimeout": "1000",
			"spring.datasource.hikari.keepalive-time": "30000", "spring.datasource.hikari.leak-detection-threshold": "2000",
			"spring.datasource.hikari.login-timeout": "5", "spring.datasource.name": "x",
			"spring.datasource.generate-unique-name": "false"}},
		{name: "fail timeout", env: map[string]string{"spring.datasource.hikari.initialization-fail-timeout": "-1"}},
		{name: "booleans", env: map[string]string{"spring.datasource.hikari.auto-commit": "TRUE",
			"spring.datasource.hikari.read-only": "off", "spring.datasource.hikari.register-mbeans": "No",
			"spring.datasource.hikari.isolate-internal-queries": "0"}},
		{name: "bad boolean", env: map[string]string{"spring.datasource.hikari.auto-commit": "maybe"}, wants: "is not a boolean"},
		{name: "hex number", env: map[string]string{"spring.datasource.hikari.maximum-pool-size": "0x10"}},
		{name: "data source properties", env: map[string]string{"spring.datasource.hikari.data-source-properties.ApplicationName": "svc"}},
		{name: "data source properties camel", env: map[string]string{"spring.datasource.hikari.dataSourceProperties.ApplicationName": "svc"}},
		{name: "data source property refused", env: map[string]string{"spring.datasource.hikari.data-source-properties.reWriteBatchedInserts": "true"},
			wants: "reWriteBatchedInserts=true is not supported"},

		{name: "url properties", env: map[string]string{"spring.datasource.url": "jdbc:postgresql://db/app?ApplicationName=svc&sslmode=disable&stringtype=unspecified&loginTimeout=5&connectTimeout=3"}},
		{name: "no url", env: map[string]string{"spring.datasource.url": "<unset>"}, wants: "spring.datasource.url is not set"},
		{name: "no user", env: map[string]string{"spring.datasource.username": "<unset>"}, wants: "spring.datasource.username is not set"},
		{name: "other database", env: map[string]string{"spring.datasource.url": "jdbc:mysql://localhost/app"}, wants: "only jdbc:postgresql: URLs"},
		{name: "several hosts", env: map[string]string{"spring.datasource.url": "jdbc:postgresql://a,b/app"}, wants: "several hosts"},
		{name: "other driver", env: map[string]string{"spring.datasource.driver-class-name": "com.mysql.cj.jdbc.Driver"},
			wants: "spring.datasource.driver-class-name=com.mysql.cj.jdbc.Driver"},
		{name: "other pool", env: map[string]string{"spring.datasource.type": "org.apache.tomcat.jdbc.pool.DataSource"}, wants: "spring.datasource.type="},
		{name: "jndi", env: map[string]string{"spring.datasource.jndi-name": "java:comp/env/jdbc/app"}, wants: "spring.datasource.jndi-name is not supported"},
		{name: "xa", env: map[string]string{"spring.datasource.xa.data-source-class-name": "x"}, wants: "is not supported"},
		{name: "dbcp2", env: map[string]string{"spring.datasource.dbcp2.max-total": "5"}, wants: "spring.datasource.dbcp2.max-total is not supported"},
		{name: "tomcat", env: map[string]string{"spring.datasource.tomcat.max-active": "5"}, wants: "spring.datasource.tomcat.max-active is not supported"},
		{name: "catalog", env: map[string]string{"spring.datasource.hikari.catalog": "x"}, wants: "spring.datasource.hikari.catalog is not supported"},
		{name: "test query", env: map[string]string{"spring.datasource.hikari.connection-test-query": "SELECT 1"},
			wants: "spring.datasource.hikari.connection-test-query is not supported"},
		{name: "mbeans", env: map[string]string{"spring.datasource.hikari.register-mbeans": "true"}, wants: "register-mbeans=true is not supported"},
		{name: "isolate", env: map[string]string{"spring.datasource.hikari.isolate-internal-queries": "true"},
			wants: "isolate-internal-queries=true is not supported"},
		{name: "suspension", env: map[string]string{"spring.datasource.hikari.allow-pool-suspension": "yes"},
			wants: "allow-pool-suspension=true is not supported"},
		{name: "unknown key", env: map[string]string{"spring.datasource.hikari.brand-new-knob": "1"},
			wants: "spring.datasource.hikari.brand-new-knob is not supported"},
		{name: "unknown top key", env: map[string]string{"spring.datasource.platform": "postgres"},
			wants: "spring.datasource.platform is not supported"},
		{name: "bad pool size", env: map[string]string{"spring.datasource.hikari.maximum-pool-size": "many"}, wants: "is not a number"},
		{name: "timeout too small", env: map[string]string{"spring.datasource.hikari.connection-timeout": "100"}, wants: "cannot be less than 250"},
		{name: "bad isolation", env: map[string]string{"spring.datasource.hikari.transaction-isolation": "TRANSACTION_NONE"},
			wants: "transaction-isolation=TRANSACTION_NONE is not supported"},
	} {
		ds, err := jdbc.NewDataSource(dsEnv(c.env).Load(c.environ...))
		expect(t, c.name, err, c.wants)
		if ds != nil {
			ds.Close()
		}
	}
}

// TestURLProperties: every driver property in the data source URL is
// implemented, accepted with the one value that is the pack's
// behaviour, known to change nothing observable, or refused by name.
func TestURLProperties(t *testing.T) {
	for _, c := range []struct{ query, wants string }{
		{"ApplicationName=svc", ""},
		{"currentSchema=side", ""},
		{"options=-c%20statement_timeout=1000", ""},
		{"ssl=false", ""},
		{"sslmode=disable", ""},
		{"connectTimeout=3", ""},
		{"loginTimeout=5", ""},
		{"stringtype=unspecified", ""},
		{"stringtype=varchar", ""},
		{"prepareThreshold=5", ""},
		{"loggerLevel=OFF", ""},
		{"tcpKeepAlive=true", ""},
		{"disableColumnSanitiser=false", ""},
		{"logServerErrorDetail=true", ""},
		// Refused.
		{"disableColumnSanitiser=true", "disableColumnSanitiser=true is not supported"},
		{"logServerErrorDetail=false", "logServerErrorDetail=false is not supported"},
		{"loginTimeout=soon", "loginTimeout=soon is not a number of seconds"},
		{"connectTimeout=-1", "connectTimeout=-1 is not a number of seconds"},
		{"sslmode=sometimes", "sslmode=sometimes is not supported"},
		{"reWriteBatchedInserts=true", "reWriteBatchedInserts=true is not supported"},
		{"preferQueryMode=simple", "preferQueryMode=simple is not supported"},
		{"autosave=conservative", "autosave=conservative is not supported"},
		{"defaultRowFetchSize=50", "defaultRowFetchSize=50 is not supported"},
		{"readOnly=true", "readOnly=true is not supported"},
		{"readOnlyMode=always", "readOnlyMode=always is not supported"},
		{"socketTimeout=10", "socketTimeout=10 is not supported"},
		{"targetServerType=primary", "targetServerType=primary is not supported"},
		{"escapeSyntaxCallMode=call", "escapeSyntaxCallMode=call is not supported"},
		{"quoteReturningIdentifiers=false", "quoteReturningIdentifiers=false is not supported"},
		{"sslfactory=org.postgresql.ssl.NonValidatingFactory", `"sslfactory" is not supported`},
		{"kerberosServerName=x", `"kerberosServerName" is not supported`},
		{"adaptiveFetch=true", `"adaptiveFetch" is not supported`},
		{"unknownParam=1", `"unknownParam" is not supported`},
	} {
		ds, err := jdbc.NewDataSource(dsEnv(map[string]string{"spring.datasource.url": "jdbc:postgresql://db/app?" + c.query}))
		expect(t, c.query, err, c.wants)
		if ds != nil {
			ds.Close()
		}
	}
}

func TestTransactionAndTemplateKeys(t *testing.T) {
	ds, err := jdbc.NewDataSource(dsEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	defer ds.Close()
	for _, c := range []struct {
		name    string
		env     map[string]string
		environ []string
		wants   string
		check   func(t *testing.T, timeout int32, rollback bool)
	}{
		{name: "none", check: func(t *testing.T, timeout int32, rollback bool) {
			if timeout != -1 || rollback {
				t.Errorf("defaults: timeout %d rollback %v", timeout, rollback)
			}
		}},
		{name: "seconds", env: map[string]string{"spring.transaction.default-timeout": "30"},
			check: func(t *testing.T, timeout int32, _ bool) {
				if timeout != 30 {
					t.Errorf("default-timeout=30: %d", timeout)
				}
			}},
		{name: "camel with unit", env: map[string]string{"spring.transaction.defaultTimeout": "2m"},
			check: func(t *testing.T, timeout int32, _ bool) {
				if timeout != 120 {
					t.Errorf("defaultTimeout=2m: %d", timeout)
				}
			}},
		{name: "iso", env: map[string]string{"spring.transaction.default_timeout": "PT1M30S"},
			check: func(t *testing.T, timeout int32, _ bool) {
				if timeout != 90 {
					t.Errorf("default_timeout=PT1M30S: %d", timeout)
				}
			}},
		// Whole seconds of the duration: these are a timeout of zero,
		// which is a timeout, not the absence of one.
		{name: "zero", env: map[string]string{"spring.transaction.default-timeout": "0"},
			check: func(t *testing.T, timeout int32, _ bool) {
				if timeout != 0 {
					t.Errorf("default-timeout=0: %d", timeout)
				}
			}},
		{name: "sub-second", env: map[string]string{"spring.transaction.default-timeout": "500ms"},
			check: func(t *testing.T, timeout int32, _ bool) {
				if timeout != 0 {
					t.Errorf("default-timeout=500ms: %d", timeout)
				}
			}},
		{name: "variable", environ: []string{"SPRING_TRANSACTION_DEFAULT_TIMEOUT=7", "SPRING_TRANSACTION_ROLLBACK_ON_COMMIT_FAILURE=TRUE"},
			check: func(t *testing.T, timeout int32, rollback bool) {
				if timeout != 7 || !rollback {
					t.Errorf("variables: timeout %d rollback %v", timeout, rollback)
				}
			}},
		{name: "rollback yes", env: map[string]string{"spring.transaction.rollbackOnCommitFailure": "yes"},
			check: func(t *testing.T, _ int32, rollback bool) {
				if !rollback {
					t.Error("rollbackOnCommitFailure=yes was not applied")
				}
			}},
		{name: "negative", env: map[string]string{"spring.transaction.default-timeout": "-5"}, wants: "Invalid default timeout"},
		{name: "bad duration", env: map[string]string{"spring.transaction.default-timeout": "soon"}, wants: "is not a valid duration"},
		{name: "bad boolean", env: map[string]string{"spring.transaction.rollback-on-commit-failure": "perhaps"}, wants: "is not a boolean"},
		{name: "unknown", env: map[string]string{"spring.transaction.unknown-key": "true"},
			wants: "spring.transaction.unknown-key is not supported"},
		{name: "jta", env: map[string]string{"spring.transaction.jta.enabled": "true"},
			wants: "spring.transaction.jta.enabled is not supported"},
		{name: "bad translation flag", env: map[string]string{"spring.dao.exceptiontranslation.enabled": "sometimes"}, wants: "is not a boolean"},
	} {
		tm, err := jdbc.NewTransactionManager(ds, dsEnv(c.env).Load(c.environ...))
		expect(t, c.name, err, c.wants)
		if err == nil && c.check != nil {
			c.check(t, tm.GetDefaultTimeout(), tm.IsRollbackOnCommitFailure())
		}
	}
	for _, c := range []struct {
		name  string
		env   map[string]string
		wants string
		check func(t *testing.T, tpl *jdbc.Template)
	}{
		{name: "none", check: func(t *testing.T, tpl *jdbc.Template) {
			if tpl.GetFetchSize() != -1 || tpl.GetMaxRows() != -1 || tpl.GetQueryTimeout() != -1 {
				t.Errorf("defaults: %d %d %d", tpl.GetFetchSize(), tpl.GetMaxRows(), tpl.GetQueryTimeout())
			}
		}},
		{name: "settings", env: map[string]string{"spring.jdbc.template.fetch-size": "100", "spring.jdbc.template.maxRows": "500",
			"spring.jdbc.template.query_timeout": "5s"},
			check: func(t *testing.T, tpl *jdbc.Template) {
				if tpl.GetFetchSize() != 100 || tpl.GetMaxRows() != 500 || tpl.GetQueryTimeout() != 5 {
					t.Errorf("settings: %d %d %d", tpl.GetFetchSize(), tpl.GetMaxRows(), tpl.GetQueryTimeout())
				}
			}},
		{name: "defaults spelt out", env: map[string]string{"spring.jdbc.template.ignore-warnings": "true",
			"spring.jdbc.template.skip-results-processing": "false"}},
		{name: "warnings", env: map[string]string{"spring.jdbc.template.ignore-warnings": "false"},
			wants: "spring.jdbc.template.ignore-warnings=false is not supported"},
		{name: "unknown", env: map[string]string{"spring.jdbc.template.unknown-key": "true"},
			wants: "spring.jdbc.template.unknown-key is not supported"},
		{name: "unknown group", env: map[string]string{"spring.jdbc.other": "1"}, wants: "spring.jdbc.other is not supported"},
	} {
		tpl, err := jdbc.NewTemplateFromEnv(ds, dsEnv(c.env).Load())
		expect(t, c.name, err, c.wants)
		if err == nil && c.check != nil {
			c.check(t, tpl)
		}
	}
}
