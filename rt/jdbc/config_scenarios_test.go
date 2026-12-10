// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
)

// Twin of jdbc/r3-config-keys (R3ConfigScenarios.java): the keys are
// given to the pack's constructors as a generated service gives them,
// through rt/config.

type completionLog struct{ log java.List }

func (s *completionLog) AfterCompletion(_ *java.Thread, status int32) {
	s.log.Add("afterCompletion:" + java.IntToString(status))
}

// configured builds with the pack's constructor, and turns a refusal
// into the UnsupportedOperationException the ledger expects.
func configured[T any](v T, err error) T {
	if err != nil {
		panic(java.Throw(java.NewUnsupportedOperationException("rt/jdbc: "+strings.TrimPrefix(err.Error(), "rt/jdbc: ")), ""))
	}
	return v
}

var configScenarios = map[string]jdbctest.Scenario{
	"jdbc/r3-config-keys": func(c *Ctx) {
		pg := c.Suite.Postgres()
		c.Step("rollback-on-commit-failure", func() any {
			tm := configured(jdbc.NewTransactionManager(c.DS, jdbctest.Env{"spring.transaction.rollback-on-commit-failure": "true"}.Load()))
			log := java.NewArrayList()
			if t := caught(func() {
				tx.NewTemplate(tm).Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
					tx.RegisterSynchronization(th, &completionLog{log: log})
					return java.BoxInt(c.JDBC.UpdateArgs(th, "INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", args(I(3), I(997))))
				})
				log.Add("committed")
			}); t != nil {
				log.Add(t.Class_().GetName())
			}
			log.Add("rollback-on-commit-failure=" + strconv.FormatBool(tm.IsRollbackOnCommitFailure()))
			return log
		})

		var template *jdbc.Template
		c.Step("template-settings", func() any {
			template = configured(jdbc.NewTemplateFromEnv(c.DS, jdbctest.Env{
				"spring.jdbc.template.max-rows":      "2",
				"spring.jdbc.template.fetch-size":    "3",
				"spring.jdbc.template.query-timeout": "1s",
			}.Load()))
			return java.ListOf([]any{I(template.GetMaxRows()), I(template.GetFetchSize()), I(template.GetQueryTimeout())})
		})
		c.Step("template-max-rows", func() any {
			return template.QueryForListType(c.Th, "SELECT generate_series(1, 5)", java.JDKClass("java.lang.Integer"))
		})
		c.Step("template-query-timeout", func() any {
			return template.QueryForObjectType(c.Th, "SELECT pg_sleep(3)::text", java.JDKClass("java.lang.String"))
		})

		zone, _ := time.LoadLocation(jdbctest.Zone)
		for _, timeout := range []string{"1", "0", "-1"} {
			c.Step("initialization-fail-timeout "+timeout, func() any {
				ds := configured(jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Zone: zone, Env: jdbctest.Env{
					"spring.datasource.url":                                "jdbc:postgresql://127.0.0.1:1/none",
					"spring.datasource.username":                           pg.User,
					"spring.datasource.password":                           pg.Password,
					"spring.datasource.hikari.connection-timeout":          "1000",
					"spring.datasource.hikari.initialization-fail-timeout": timeout,
					"spring.datasource.hikari.pool-name":                   "r3-init",
				}}))
				defer ds.Close()
				return jdbc.NewTemplate(ds).QueryForObjectType(c.Th, "SELECT 1", java.JDKClass("java.lang.Integer"))
			})
		}

		const session = "SELECT current_setting('search_path') || '|' || current_setting('work_mem') || '|' || " +
			"current_setting('application_name') || '|' || " +
			"(SELECT ssl::text FROM pg_stat_ssl WHERE pid = pg_backend_pid())"
		for _, params := range []string{
			"currentSchema=side&options=-c%20work_mem%3D7MB&ApplicationName=r3-app&connectTimeout=5&loginTimeout=5&sslmode=disable",
			"sslmode=prefer", "sslmode=allow", "sslmode=require"} {
			c.Step("driver-properties "+params, func() any {
				url := pg.JDBCURL()
				if strings.Contains(url, "?") {
					url += "&" + params
				} else {
					url += "?" + params
				}
				ds := configured(jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Zone: zone, Env: jdbctest.Env{
					"spring.datasource.url":                      url,
					"spring.datasource.username":                 pg.User,
					"spring.datasource.password":                 pg.Password,
					"spring.datasource.hikari.maximum-pool-size": "1",
					"spring.datasource.hikari.pool-name":         "r3-url",
				}}))
				defer ds.Close()
				return jdbc.NewTemplate(ds).QueryForObjectType(c.Th, session, java.JDKClass("java.lang.String"))
			})
		}

		c.Step("hikari-url-keys", func() any {
			url := pg.JDBCURL()
			if strings.Contains(url, "?") {
				url += "&ApplicationName=r3-hikari-url"
			} else {
				url += "?ApplicationName=r3-hikari-url"
			}
			ds := configured(jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Zone: zone, Env: jdbctest.Env{
				"spring.datasource.url":                      pg.JDBCURL(),
				"spring.datasource.username":                 "nobody",
				"spring.datasource.password":                 "wrong",
				"spring.datasource.hikari.jdbc-url":          url,
				"spring.datasource.hikari.username":          pg.User,
				"spring.datasource.hikari.password":          pg.Password,
				"spring.datasource.hikari.maximum-pool-size": "1",
				"spring.datasource.hikari.pool-name":         "r3-hikari-url",
			}}))
			defer ds.Close()
			return jdbc.NewTemplate(ds).QueryForObjectType(c.Th, "SELECT current_user || '|' || current_setting('application_name')", java.JDKClass("java.lang.String"))
		})

		c.JDBC.Update(c.Th, "UPDATE typed SET c_float8 = 100 WHERE id = 1")
		dsp := func(key string) *jdbc.DataSource {
			return configured(jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Zone: zone, Env: jdbctest.Env{
				"spring.datasource.url":                                  pg.JDBCURL(),
				"spring.datasource.username":                             pg.User,
				"spring.datasource.password":                             pg.Password,
				"spring.datasource.hikari.maximum-pool-size":             "1",
				"spring.datasource.hikari.pool-name":                     "r3-dsp",
				"spring.datasource.hikari.data-source-properties." + key: "1",
			}}))
		}
		c.Step("data-source-properties prepareThreshold", func() any {
			ds := dsp("prepareThreshold")
			defer ds.Close()
			jt := jdbc.NewTemplate(ds)
			out := java.NewArrayList()
			for i := 0; i < 3; i++ {
				out.Add(jt.QueryForObjectTypeArgs(c.Th, "SELECT c_float8 FROM typed WHERE id = ?", java.JDKClass("java.lang.String"), args(I(1))))
			}
			return out
		})
		// The pack refuses the lower-cased name when the pool is built.
		c.Step("data-source-properties preparethreshold", func() any {
			ds := dsp("preparethreshold")
			defer ds.Close()
			return nil
		})
	},
}
