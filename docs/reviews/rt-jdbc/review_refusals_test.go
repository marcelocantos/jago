package jdbc_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
)

func loadConfigEnv(t *testing.T, props map[string]string) *config.Environment {
	t.Helper()
	var cli []string
	for k, v := range props {
		cli = append(cli, "--"+k+"="+v)
	}
	env, err := config.Load(&config.Args{Args: cli})
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	return env
}

func TestReviewRefusalsAndConfigAudit(t *testing.T) {
	base := func(extra map[string]string) map[string]string {
		m := map[string]string{
			"spring.datasource.url":      "jdbc:postgresql://localhost:5432/app",
			"spring.datasource.username": "app",
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	t.Run("RealConfigEnv_DataSourceProperties", func(t *testing.T) {
		cases := []struct {
			name  string
			props map[string]string
		}{
			{"hikari.data-source-properties.ApplicationName", base(map[string]string{"spring.datasource.hikari.data-source-properties.ApplicationName": "my-app"})},
			{"hikari.data-source-properties.currentSchema", base(map[string]string{"spring.datasource.hikari.data-source-properties.currentSchema": "myschema"})},
			{"hikari.data-source-properties.reWriteBatchedInserts=true", base(map[string]string{"spring.datasource.hikari.data-source-properties.reWriteBatchedInserts": "true"})},
			{"hikari.data-source-properties.stringtype=unspecified", base(map[string]string{"spring.datasource.hikari.data-source-properties.stringtype": "unspecified"})},
			{"hikari.data-source-properties.sslmode=disable", base(map[string]string{"spring.datasource.hikari.data-source-properties.sslmode": "disable"})},
		}
		for _, tc := range cases {
			env := loadConfigEnv(t, tc.props)
			sub := env.Sub("spring.datasource")
			ds, err := jdbc.NewDataSource(env)
			if ds != nil {
				ds.Close()
			}
			t.Logf("[RESULT] %s | Sub=%v | err=%v", tc.name, sub, err)
		}
	})

	t.Run("RealConfigEnv_URLProperties", func(t *testing.T) {
		urlCases := []string{
			"loginTimeout=5",
			"disableColumnSanitiser=true",
			"assumeMinServerVersion=14",
			"reWriteBatchedInserts=true",
			"preferQueryMode=simple",
			"autosave=always",
			"readOnlyMode=always",
			"defaultRowFetchSize=50",
			"socketTimeout=5",
			"readOnly=true",
			"targetServerType=primary",
			"logServerErrorDetail=false",
			"applicationName=lowercase-a",
			"unknownParam=1",
		}
		for _, q := range urlCases {
			env := loadConfigEnv(t, map[string]string{
				"spring.datasource.url":      "jdbc:postgresql://localhost:5432/app?" + q,
				"spring.datasource.username": "app",
			})
			ds, err := jdbc.NewDataSource(env)
			if ds != nil {
				ds.Close()
			}
			t.Logf("[URL] ?%s => err=%v", q, err)
		}
	})

	t.Run("RealConfigEnv_JdbcTemplateKeys", func(t *testing.T) {
		cases := []struct {
			key, val string
		}{
			{"spring.jdbc.template.fetch-size", "100"},
			{"spring.jdbc.template.fetchSize", "100"},
			{"spring.jdbc.template.fetch_size", "100"},
			{"spring.jdbc.template.max-rows", "50"},
			{"spring.jdbc.template.max_rows", "50"},
			{"spring.jdbc.template.query-timeout", "5"},
			{"spring.jdbc.template.query_timeout", "5"},
			{"spring.jdbc.template.ignore-warnings", "false"},
			{"spring.jdbc.template.skip-results-processing", "true"},
			{"spring.jdbc.template.skip-undeclared-results", "true"},
			{"spring.jdbc.template.results-map-case-insensitive", "true"},
			{"spring.jdbc.template.unknown-key", "1"},
			{"spring.jdbc.other-setting", "1"},
		}
		for _, tc := range cases {
			env := loadConfigEnv(t, map[string]string{tc.key: tc.val})
			_, err := jdbc.NewTemplateFromEnv(nil, env)
			t.Logf("[JDBC_ENV] %s=%s => err=%v", tc.key, tc.val, err)
		}
	})

	t.Run("RealConfigEnv_TransactionKeys", func(t *testing.T) {
		cases := []struct {
			key, val string
		}{
			{"spring.transaction.default-timeout", "5"},
			{"spring.transaction.default_timeout", "5"},
			{"spring.transaction.default-timeout", "0"},
			{"spring.transaction.default-timeout", "500ms"},
			{"spring.transaction.default-timeout", "PT2S"},
			{"spring.transaction.rollback-on-commit-failure", "true"},
			{"spring.transaction.rollback-on-commit-failure", "TRUE"},
			{"spring.transaction.rollback-on-commit-failure", "yes"},
			{"spring.transaction.rollback_on_commit_failure", "true"},
			{"spring.transaction.unknown-key", "true"},
			{"spring.transaction.jta.enabled", "true"},
			{"spring.dao.exceptiontranslation.enabled", "false"},
			{"spring.dao.exceptiontranslation.enabled", "FALSE"},
			{"spring.dao.exceptiontranslation.enabled", "no"},
		}
		for _, tc := range cases {
			env := loadConfigEnv(t, map[string]string{tc.key: tc.val})
			_, err := jdbc.NewTransactionManager(nil, env)
			t.Logf("[TX_ENV] %s=%s => err=%v", tc.key, tc.val, err)
		}
	})

	t.Run("PlainEnv_WithoutSub_SilentAccept", func(t *testing.T) {
		cases := []map[string]string{
			base(map[string]string{"spring.datasource.hikari.data-source-properties.reWriteBatchedInserts": "true"}),
			base(map[string]string{"spring.datasource.dbcp2.max-total": "20"}),
			base(map[string]string{"spring.datasource.tomcat.max-active": "20"}),
			base(map[string]string{"spring.datasource.hikari.unknown-future-knob": "1"}),
			base(map[string]string{"spring.datasource.driver-class-name": ""}),
		}
		for _, m := range cases {
			ds, err := jdbc.NewDataSource(env(m))
			if ds != nil {
				ds.Close()
			}
			t.Logf("[PLAIN_ENV] %v => err=%v", m, err)
		}
	})

	t.Run("CallTimeRefusals", func(t *testing.T) {
		catchMsg := func(fn func()) string {
			var out string
			func() {
				defer func() {
					if r := recover(); r != nil {
						if jt := java.Caught(r); jt != nil {
							out = fmt.Sprintf("%s: %s", jt.Class_().GetName(), jt.GetMessage())
						} else {
							out = fmt.Sprintf("GO_PANIC: %v", r)
						}
					}
				}()
				fn()
			}()
			if out == "" {
				return "NO_ERROR"
			}
			return out
		}

		// Unregistered bean in SimplePropertyRowMapper
		unreg := java.NewClass("com.example.UnregisteredBean", "UnregisteredBean", java.KindClass)
		t.Logf("[CALL] SimplePropertyRowMapper(unregistered) => %s", catchMsg(func() { jdbc.SimplePropertyRowMapper(unreg) }))

		// Statement.SetMaxRows(0) vs SetMaxRows(5)
		st := &jdbc.Statement{}
		t.Logf("[CALL] Statement.SetMaxRows(0) => %s", catchMsg(func() { st.SetMaxRows(0) }))
		t.Logf("[CALL] Statement.SetMaxRows(5) => %s", catchMsg(func() { st.SetMaxRows(5) }))
		t.Logf("[CALL] Statement.SetFetchSize(10) => %s", catchMsg(func() { st.SetFetchSize(10) }))
		t.Logf("[CALL] Statement.SetQueryTimeout(10) => %s", catchMsg(func() { st.SetQueryTimeout(10) }))

		// Array.GetArray
		arr := &jdbc.Array{}
		t.Logf("[CALL] Array.GetArray() => %s", catchMsg(func() { arr.GetArray() }))

		// JDBC escape syntax on Connection.PrepareStatement (without needing DB)
		con := &jdbc.Connection{}
		for _, sql := range []string{
			"SELECT {fn now()}",
			"SELECT {d '2024-01-01'}",
			"{call my_proc()}",
			"SELECT '{1,2}'::int[]",
		} {
			got := catchMsg(func() {
				if !strings.Contains(sql, "'{1,2}'") {
					con.PrepareStatement(sql)
				}
			})
			t.Logf("[CALL] PrepareStatement(%q) => %s", sql, got)
		}
	})
}
