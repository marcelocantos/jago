//go:build jagoreview

package configr2_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/jdbc"
)

func loadEnv(t *testing.T, props map[string]string, environ ...string) *config.Environment {
	t.Helper()
	dir := t.TempDir()
	var b strings.Builder
	for k, v := range props {
		b.WriteString(k + "=" + v + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "application.properties"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	env, err := config.Load(&config.Args{Dir: dir, Environ: environ})
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	return env
}

func baseProps(extra map[string]string) map[string]string {
	m := map[string]string{
		"spring.datasource.url":      "jdbc:postgresql://localhost:5432/jago",
		"spring.datasource.username": "jago",
	}
	for k, v := range extra {
		if v == "<unset>" {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	return m
}

func TestConfigAuditAllPrefixes(t *testing.T) {
	t.Run("DataSource_RelaxedAndEnvVars", func(t *testing.T) {
		cases := []struct {
			name    string
			props   map[string]string
			environ []string
		}{
			{"camel_maxPoolSize", baseProps(map[string]string{"spring.datasource.hikari.maximumPoolSize": "4"}), nil},
			{"snake_max_pool_size", baseProps(map[string]string{"spring.datasource.hikari.maximum_pool_size": "4"}), nil},
			{"env_max_pool_size", baseProps(nil), []string{"SPRING_DATASOURCE_HIKARI_MAXIMUM_POOL_SIZE=4"}},
			{"camel_connectionInitSql", baseProps(map[string]string{"spring.datasource.hikari.connectionInitSql": "SET work_mem='4MB'"}), nil},
			{"env_connection_init_sql", baseProps(nil), []string{"SPRING_DATASOURCE_HIKARI_CONNECTION_INIT_SQL=SET work_mem='4MB'"}},
			{"camel_autoCommit", baseProps(map[string]string{"spring.datasource.hikari.autoCommit": "FALSE"}), nil},
			{"env_read_only", baseProps(nil), []string{"SPRING_DATASOURCE_HIKARI_READ_ONLY=yes"}},
			{"camel_txIsolation", baseProps(map[string]string{"spring.datasource.hikari.transactionIsolation": "TRANSACTION_SERIALIZABLE"}), nil},
			{"env_tx_isolation", baseProps(nil), []string{"SPRING_DATASOURCE_HIKARI_TRANSACTION_ISOLATION=TRANSACTION_REPEATABLE_READ"}},
			{"hikari_jdbc_url_overrides_url", baseProps(map[string]string{
				"spring.datasource.url":             "jdbc:mysql://bad/db",
				"spring.datasource.hikari.jdbc-url": "jdbc:postgresql://localhost:5432/jago",
			}), nil},
			{"init_fail_timeout_neg", baseProps(map[string]string{"spring.datasource.hikari.initialization-fail-timeout": "-1"}), nil},
			{"init_fail_timeout_zero", baseProps(map[string]string{"spring.datasource.hikari.initialization-fail-timeout": "0"}), nil},
			{"init_fail_timeout_pos500", baseProps(map[string]string{"spring.datasource.hikari.initialization-fail-timeout": "500"}), nil},
			{"conn_timeout_zero", baseProps(map[string]string{"spring.datasource.hikari.connection-timeout": "0"}), nil},
			{"noeffect_name", baseProps(map[string]string{"spring.datasource.name": "mydb"}), nil},
			{"noeffect_gen_unique_name", baseProps(map[string]string{"spring.datasource.generate-unique-name": "false"}), nil},
			{"noeffect_login_timeout", baseProps(map[string]string{"spring.datasource.hikari.login-timeout": "5"}), nil},
			{"noeffect_min_idle", baseProps(map[string]string{"spring.datasource.hikari.minimum-idle": "2"}), nil},
			{"noeffect_idle_timeout", baseProps(map[string]string{"spring.datasource.hikari.idle-timeout": "60000"}), nil},
			{"noeffect_max_lifetime", baseProps(map[string]string{"spring.datasource.hikari.max-lifetime": "600000"}), nil},
			{"noeffect_keepalive_time", baseProps(map[string]string{"spring.datasource.hikari.keepalive-time": "30000"}), nil},
			{"noeffect_leak_detection", baseProps(map[string]string{"spring.datasource.hikari.leak-detection-threshold": "5000"}), nil},
			{"refused_connection_test_query", baseProps(map[string]string{"spring.datasource.hikari.connection-test-query": "SELECT 1"}), nil},
			{"refused_catalog", baseProps(map[string]string{"spring.datasource.hikari.catalog": "cat"}), nil},
			{"refused_jndi", baseProps(map[string]string{"spring.datasource.jndi-name": "java:comp/env/ds"}), nil},
			{"refused_xa", baseProps(map[string]string{"spring.datasource.xa.data-source-class-name": "org.postgresql.xa.PGXADataSource"}), nil},
			{"refused_register_mbeans_true", baseProps(map[string]string{"spring.datasource.hikari.register-mbeans": "true"}), nil},
			{"refused_allow_suspension_true", baseProps(map[string]string{"spring.datasource.hikari.allow-pool-suspension": "true"}), nil},
			{"refused_isolate_internal_true", baseProps(map[string]string{"spring.datasource.hikari.isolate-internal-queries": "true"}), nil},
			{"refused_unknown_key", baseProps(map[string]string{"spring.datasource.hikari.does-not-exist": "1"}), nil},
			// Map-valued hikari.data-source-properties via properties vs env var!
			{"dsp_prop_ApplicationName", baseProps(map[string]string{"spring.datasource.hikari.data-source-properties.ApplicationName": "svc"}), nil},
			{"dsp_prop_prepareThreshold", baseProps(map[string]string{"spring.datasource.hikari.data-source-properties.prepareThreshold": "2"}), nil},
			{"dsp_prop_reWriteBatchedInserts_true", baseProps(map[string]string{"spring.datasource.hikari.data-source-properties.reWriteBatchedInserts": "true"}), nil},
			{"dsp_camel_prepareThreshold", baseProps(map[string]string{"spring.datasource.hikari.dataSourceProperties.prepareThreshold": "2"}), nil},
			{"dsp_env_ApplicationName", baseProps(nil), []string{"SPRING_DATASOURCE_HIKARI_DATA_SOURCE_PROPERTIES_APPLICATIONNAME=svc"}},
			{"dsp_env_reWriteBatchedInserts", baseProps(nil), []string{"SPRING_DATASOURCE_HIKARI_DATA_SOURCE_PROPERTIES_REWRITEBATCHEDINSERTS=true"}},
			{"dsp_env_stringtype", baseProps(nil), []string{"SPRING_DATASOURCE_HIKARI_DATA_SOURCE_PROPERTIES_STRINGTYPE=unspecified"}},
		}
		for _, tc := range cases {
			env := loadEnv(t, tc.props, tc.environ...)
			ds, err := jdbc.NewDataSource(env)
			if ds != nil {
				ds.Close()
			}
			t.Logf("[DS] %-38s => err=%v", tc.name, err)
		}
	})

	t.Run("URL_Properties", func(t *testing.T) {
		queries := []string{
			"ApplicationName=app",
			"currentSchema=side",
			"options=-c%20work_mem=8MB",
			"ssl=true",
			"ssl=false",
			"sslmode=disable",
			"sslmode=require",
			"sslmode=verify-ca",
			"sslmode=verify-full",
			"sslrootcert=/tmp/ca.pem",
			"sslcert=/tmp/cert.pem",
			"sslkey=/tmp/key.pem",
			"connectTimeout=5",
			"loginTimeout=2.5",
			"prepareThreshold=0",
			"prepareThreshold=3",
			"prepareThreshold=-1",
			"preparedStatementCacheQueries=10",
			"preparedStatementCacheSizeMiB=5",
			"preparedStatementCacheSizeMiB=10",
			"binaryTransfer=true",
			"binaryTransfer=false",
			"binaryTransferEnable=1700",
			"binaryTransferDisable=1700",
			"stringtype=varchar",
			"stringtype=unspecified",
			"reWriteBatchedInserts=false",
			"reWriteBatchedInserts=true",
			"preferQueryMode=extended",
			"preferQueryMode=simple",
			"autosave=never",
			"autosave=conservative",
			"readOnlyMode=transaction",
			"readOnlyMode=always",
			"defaultRowFetchSize=0",
			"defaultRowFetchSize=100",
			"socketTimeout=0",
			"socketTimeout=30",
			"targetServerType=any",
			"targetServerType=primary",
			"readOnly=false",
			"readOnly=true",
			"escapeSyntaxCallMode=select",
			"escapeSyntaxCallMode=call",
			"quoteReturningIdentifiers=true",
			"quoteReturningIdentifiers=false",
			"cancelSignalTimeout=10",
			"cancelSignalTimeout=5",
			"logServerErrorDetail=true",
			"logServerErrorDetail=false",
			"gssEncMode=disable",
			"gssEncMode=require",
			"disableColumnSanitiser=false",
			"disableColumnSanitiser=true",
			"loggerLevel=OFF",
			"assumeMinServerVersion=9.1",
			"tcpKeepAlive=true",
			"tcpNoDelay=false",
			"sendBufferSize=65536",
			"receiveBufferSize=65536",
			"unknownParam=xyz",
		}
		for _, q := range queries {
			env := loadEnv(t, map[string]string{
				"spring.datasource.url":      "jdbc:postgresql://localhost:5432/jago?" + q,
				"spring.datasource.username": "jago",
			})
			ds, err := jdbc.NewDataSource(env)
			if ds != nil {
				ds.Close()
			}
			t.Logf("[URL] %-36s => err=%v", q, err)
		}
	})

	t.Run("JdbcTemplate_Keys", func(t *testing.T) {
		ds, err := jdbc.NewDataSource(loadEnv(t, baseProps(nil)))
		if err != nil {
			t.Fatal(err)
		}
		defer ds.Close()
		cases := []struct {
			name    string
			props   map[string]string
			environ []string
		}{
			{"fetch_size_kebab", map[string]string{"spring.jdbc.template.fetch-size": "50"}, nil},
			{"fetch_size_camel", map[string]string{"spring.jdbc.template.fetchSize": "50"}, nil},
			{"fetch_size_env", nil, []string{"SPRING_JDBC_TEMPLATE_FETCH_SIZE=50"}},
			{"max_rows_snake", map[string]string{"spring.jdbc.template.max_rows": "100"}, nil},
			{"query_timeout_5s", map[string]string{"spring.jdbc.template.query-timeout": "5s"}, nil},
			{"query_timeout_500ms", map[string]string{"spring.jdbc.template.query-timeout": "500ms"}, nil},
			{"query_timeout_PT2S", map[string]string{"spring.jdbc.template.query-timeout": "PT2S"}, nil},
			{"query_timeout_env", nil, []string{"SPRING_JDBC_TEMPLATE_QUERY_TIMEOUT=3s"}},
			{"ignore_warnings_true", map[string]string{"spring.jdbc.template.ignore-warnings": "true"}, nil},
			{"ignore_warnings_false", map[string]string{"spring.jdbc.template.ignore-warnings": "false"}, nil},
			{"skip_results_true", map[string]string{"spring.jdbc.template.skip-results-processing": "true"}, nil},
			{"skip_undeclared_true", map[string]string{"spring.jdbc.template.skip-undeclared-results": "true"}, nil},
			{"results_map_ci_true", map[string]string{"spring.jdbc.template.results-map-case-insensitive": "true"}, nil},
			{"unknown_template_key", map[string]string{"spring.jdbc.template.bogus": "1"}, nil},
			{"unknown_jdbc_key", map[string]string{"spring.jdbc.bogus": "1"}, nil},
		}
		for _, tc := range cases {
			tpl, err := jdbc.NewTemplateFromEnv(ds, loadEnv(t, tc.props, tc.environ...))
			if err == nil {
				t.Logf("[JDBC] %-28s => OK (fetch=%d max=%d timeout=%d)", tc.name, tpl.GetFetchSize(), tpl.GetMaxRows(), tpl.GetQueryTimeout())
			} else {
				t.Logf("[JDBC] %-28s => err=%v", tc.name, err)
			}
		}
	})

	t.Run("Transaction_And_DAO_Keys", func(t *testing.T) {
		ds, err := jdbc.NewDataSource(loadEnv(t, baseProps(nil)))
		if err != nil {
			t.Fatal(err)
		}
		defer ds.Close()
		cases := []struct {
			name    string
			props   map[string]string
			environ []string
		}{
			{"default_timeout_10", map[string]string{"spring.transaction.default-timeout": "10"}, nil},
			{"default_timeout_camel_2m", map[string]string{"spring.transaction.defaultTimeout": "2m"}, nil},
			{"default_timeout_0", map[string]string{"spring.transaction.default-timeout": "0"}, nil},
			{"default_timeout_500ms", map[string]string{"spring.transaction.default-timeout": "500ms"}, nil},
			{"default_timeout_neg2", map[string]string{"spring.transaction.default-timeout": "-2"}, nil},
			{"default_timeout_env", nil, []string{"SPRING_TRANSACTION_DEFAULT_TIMEOUT=7"}},
			{"rollback_on_commit_TRUE", map[string]string{"spring.transaction.rollback-on-commit-failure": "TRUE"}, nil},
			{"rollback_on_commit_yes", map[string]string{"spring.transaction.rollbackOnCommitFailure": "yes"}, nil},
			{"rollback_on_commit_env", nil, []string{"SPRING_TRANSACTION_ROLLBACK_ON_COMMIT_FAILURE=1"}},
			{"unknown_tx_key", map[string]string{"spring.transaction.unknown-key": "1"}, nil},
			{"jta_key", map[string]string{"spring.transaction.jta.enabled": "true"}, nil},
			// spring.dao.exceptiontranslation.enabled in relaxed spellings & unknown spring.dao.* key!
			{"dao_exact_false", map[string]string{"spring.dao.exceptiontranslation.enabled": "false"}, nil},
			{"dao_exact_bogus", map[string]string{"spring.dao.exceptiontranslation.enabled": "bogus"}, nil},
			{"dao_camel_bogus", map[string]string{"spring.dao.exceptionTranslation.enabled": "bogus"}, nil},
			{"dao_kebab_bogus", map[string]string{"spring.dao.exception-translation.enabled": "bogus"}, nil},
			{"dao_env_bogus", nil, []string{"SPRING_DAO_EXCEPTIONTRANSLATION_ENABLED=bogus"}},
			{"dao_unknown_key", map[string]string{"spring.dao.unknown-key": "true"}, nil},
		}
		for _, tc := range cases {
			tm, err := jdbc.NewTransactionManager(ds, loadEnv(t, tc.props, tc.environ...))
			if err == nil {
				t.Logf("[TX] %-28s => OK (timeout=%d rollbackOnCommit=%v)", tc.name, tm.GetDefaultTimeout(), tm.IsRollbackOnCommitFailure())
			} else {
				t.Logf("[TX] %-28s => err=%v", tc.name, err)
			}
		}
	})

	t.Run("SqlInit_Keys", func(t *testing.T) {
		ds, err := jdbc.NewDataSource(loadEnv(t, baseProps(nil)))
		if err != nil {
			t.Fatal(err)
		}
		defer ds.Close()
		cases := []struct {
			name    string
			props   map[string]string
			environ []string
		}{
			{"default_embedded", nil, nil},
			{"mode_never", map[string]string{"spring.sql.init.mode": "never"}, nil},
			{"mode_NEVER_upper", map[string]string{"spring.sql.init.mode": "NEVER"}, nil},
			{"mode_embedded", map[string]string{"spring.sql.init.mode": "embedded"}, nil},
			{"mode_always_refused", map[string]string{"spring.sql.init.mode": "always"}, nil},
			{"mode_ALWAYS_env_refused", nil, []string{"SPRING_SQL_INIT_MODE=ALWAYS"}},
			{"mode_invalid", map[string]string{"spring.sql.init.mode": "sometimes"}, nil},
			{"noeffect_schema_locations", map[string]string{"spring.sql.init.schema-locations": "classpath:schema.sql"}, nil},
			{"noeffect_camel_schemaLocations", map[string]string{"spring.sql.init.schemaLocations": "classpath:schema.sql"}, nil},
			{"noeffect_data_locations", map[string]string{"spring.sql.init.data-locations": "classpath:data.sql"}, nil},
			{"noeffect_platform", map[string]string{"spring.sql.init.platform": "postgres"}, nil},
			{"noeffect_continue_on_error", map[string]string{"spring.sql.init.continue-on-error": "true"}, nil},
			{"noeffect_separator", map[string]string{"spring.sql.init.separator": ";;"}, nil},
			{"noeffect_encoding", map[string]string{"spring.sql.init.encoding": "UTF-8"}, nil},
			{"unknown_sql_init_key", map[string]string{"spring.sql.init.bogus-key": "1"}, nil},
			{"env_unknown_sql_init_key", nil, []string{"SPRING_SQL_INIT_BOGUS_KEY=1"}},
		}
		for _, tc := range cases {
			si, err := jdbc.NewSqlInitializer(ds, loadEnv(t, tc.props, tc.environ...))
			if err == nil {
				t.Logf("[SQLINIT] %-30s => OK (mode=%s)", tc.name, si.Mode())
			} else {
				t.Logf("[SQLINIT] %-30s => err=%v", tc.name, err)
			}
		}
	})
}
